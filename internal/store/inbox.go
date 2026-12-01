package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"sort"
	"time"
)

type Publication struct {
	Body           protocol.Body               `json:"body"`
	Epoch          int64                       `json:"epoch"`
	RosterRevision int64                       `json:"roster_revision"`
	Envelopes      map[string][]byte           `json:"envelopes"`
	Provenance     string                      `json:"provenance"`
	Publication    json.RawMessage             `json:"publication,omitempty"`
	GrantProofs    map[string]trust.GrantProof `json:"grant_proofs,omitempty"`
}
type EntryMeta struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	Size       int       `json:"size"`
	Epoch      int64     `json:"epoch"`
	Provenance string    `json:"provenance"`
	Recipients []string  `json:"recipients"`
}

func (s *Store) SetLimits(accountBytes, globalBytes int64, maxDevices int) {
	s.accountLimit = accountBytes
	s.globalLimit = globalBytes
	s.maxDevices = maxDevices
}
func (s *Store) deviceLimit() int {
	if s.maxDevices > 0 {
		return s.maxDevices
	}
	return 100
}
func (s *Store) Publish(account string, v Publication, now time.Time, principals ...Principal) error {
	if v.Body.Version != 1 || v.Body.ID == "" || len(v.Body.ID) > 128 || len(v.Body.Nonce) != 12 || len(v.Body.Ciphertext) < 16 || int64(len(v.Body.Ciphertext)) > s.TextLimit()+16 || len(v.Envelopes) == 0 || len(v.Envelopes) > s.deviceLimit() || len(v.Publication) > 128<<10 || len(v.GrantProofs) > 0 {
		return errors.New("invalid encrypted publication")
	}
	if _, e := protocol.Origin(v.Body.Instance, false); e != nil {
		return e
	}
	if v.Provenance != "unsigned-account" && v.Provenance != "signed-device" {
		return errors.New("invalid provenance")
	}
	if v.Provenance == "unsigned-account" && len(v.Publication) > 0 && string(v.Publication) != "null" {
		return errors.New("unsigned publication has signature")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, p := range principals {
		if p.Account != account {
			return ErrUnavailable
		}
		if e = activePrincipal(tx, p); e != nil {
			return e
		}
		if p.Kind == "key" {
			var proof trust.Publication
			if v.Provenance != "signed-device" || json.Unmarshal(v.Publication, &proof) != nil || proof.Fingerprint != p.Fingerprint {
				return ErrUnavailable
			}
		}
	}
	var epoch, revision int64
	if e = tx.QueryRow(`SELECT epoch,revision FROM accounts WHERE id=?`, account).Scan(&epoch, &revision); e != nil {
		return e
	}
	if epoch != v.Epoch || revision != v.RosterRevision {
		return ErrConflict
	}
	rows, e := tx.Query(`SELECT fingerprint FROM devices WHERE account=? AND epoch=? AND state='active'`, account, epoch)
	if e != nil {
		return e
	}
	recipients := []string{}
	for rows.Next() {
		var fp string
		if e = rows.Scan(&fp); e != nil {
			rows.Close()
			return e
		}
		recipients = append(recipients, fp)
	}
	rows.Close()
	if len(recipients) == 0 || len(recipients) != len(v.Envelopes) {
		return errors.New("exact active recipient coverage required")
	}
	for _, fp := range recipients {
		if len(v.Envelopes[fp]) == 0 || len(v.Envelopes[fp]) > 64<<10 {
			return errors.New("invalid recipient envelope")
		}
	}
	raw, e := json.Marshal(v.Body)
	if e != nil {
		return e
	}
	if v.Provenance == "signed-device" {
		if e = validatePublication(tx, account, v, raw, recipients); e != nil {
			return e
		}
	}
	size := int64(len(raw) + len(v.Publication) + len(v.Body.ID) + 128)
	for _, b := range v.Envelopes {
		size += int64(len(b))
	}
	if e = s.capacity(tx, account, size); e != nil {
		return e
	}
	if _, e = tx.Exec(`INSERT INTO entry_ids VALUES(?,?)`, account, v.Body.ID); e != nil {
		return ErrConflict
	}
	if _, e = tx.Exec(`INSERT INTO entries VALUES(?,?,?,?,?,?,?,?)`, account, v.Body.ID, raw, epoch, revision, v.Provenance, []byte(v.Publication), now.UnixNano()); e != nil {
		return e
	}
	for fp, b := range v.Envelopes {
		if _, e = tx.Exec(`INSERT INTO envelopes(account,id,fingerprint,envelope) VALUES(?,?,?,?)`, account, v.Body.ID, fp, b); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func validatePublication(tx *sql.Tx, account string, v Publication, raw []byte, recipients []string) error {
	var p trust.Publication
	var m trust.PublicationManifest
	if strictJSON(v.Publication, &p) != nil || len(p.Manifest) > 64<<10 || strictJSON(p.Manifest, &m) != nil {
		return errors.New("invalid publication proof")
	}
	sort.Strings(recipients)
	if m.Version != 1 || m.Instance != v.Body.Instance || m.Account != account || m.Epoch != v.Epoch || m.RosterRevision != v.RosterRevision || m.ID != v.Body.ID || m.BodyDigest != trust.Digest(raw) || len(m.Recipients) != len(recipients) {
		return errors.New("publication binding mismatch")
	}
	for i, fp := range recipients {
		if m.Recipients[i] != fp || m.EnvelopeDigests[fp] != trust.Digest(v.Envelopes[fp]) {
			return errors.New("publication recipients mismatch")
		}
	}
	var pub string
	if e := tx.QueryRow(`SELECT public_key FROM devices WHERE account=? AND fingerprint=? AND epoch=? AND state='active'`, account, p.Fingerprint, v.Epoch).Scan(&pub); e != nil {
		return e
	}
	k, e := trust.PublicKey(pub)
	if e != nil {
		return e
	}
	return trust.VerifyRequest(k, protocol.Request{Version: 1, Instance: m.Instance, Account: account, Challenge: "publication", Method: "POST", Path: "/api/v1/entries", BodyDigest: trust.Digest(p.Manifest)}, p.Signature)
}
func (s *Store) ListEntries(account string) ([]EntryMeta, error) {
	list := []EntryMeta{}
	rows, e := s.db.Query(`SELECT id,created,length(body),epoch,provenance FROM entries WHERE account=? ORDER BY created DESC,id`, account)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var v EntryMeta
		var ts int64
		if e = rows.Scan(&v.ID, &ts, &v.Size, &v.Epoch, &v.Provenance); e != nil {
			rows.Close()
			return nil, e
		}
		v.CreatedAt = time.Unix(0, ts)
		list = append(list, v)
	}
	rows.Close()
	for i := range list {
		list[i].Recipients = []string{}
		rows, e = s.db.Query(`SELECT fingerprint FROM envelopes WHERE account=? AND id=? ORDER BY fingerprint`, account, list[i].ID)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var fp string
			if e = rows.Scan(&fp); e != nil {
				rows.Close()
				return nil, e
			}
			list[i].Recipients = append(list[i].Recipients, fp)
		}
		rows.Close()
	}
	return list, nil
}
func (s *Store) ReadEntry(account, id, fp string) (Publication, error) {
	v := Publication{}
	if _, e := s.Device(account, fp); e != nil {
		return v, ErrUnavailable
	}
	var raw, env, publication, grantRaw []byte
	e := s.db.QueryRow(`SELECT e.body,e.epoch,e.revision,e.provenance,COALESCE(e.publication,'null'),v.envelope,COALESCE(v.grant_proof,'null') FROM entries e JOIN envelopes v ON v.account=e.account AND v.id=e.id WHERE e.account=? AND e.id=? AND v.fingerprint=? AND EXISTS(SELECT 1 FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.account=e.account AND d.fingerprint=v.fingerprint AND d.state='active')`, account, id, fp).Scan(&raw, &v.Epoch, &v.RosterRevision, &v.Provenance, &publication, &env, &grantRaw)
	if e != nil {
		return v, e
	}
	v.Publication = json.RawMessage(publication)
	e = json.Unmarshal(raw, &v.Body)
	v.Envelopes = map[string][]byte{fp: env}
	if string(grantRaw) != "null" {
		var proof trust.GrantProof
		if e = json.Unmarshal(grantRaw, &proof); e != nil {
			return v, e
		}
		v.GrantProofs = map[string]trust.GrantProof{fp: proof}
	}
	return v, e
}
func (s *Store) Grant(account, id, signer, target string, envelope []byte, epoch, revision int64, proofs ...trust.GrantProof) error {
	return s.GrantScoped(Principal{Account: account}, id, signer, target, envelope, epoch, revision, proofs...)
}
func (s *Store) GrantScoped(p Principal, id, signer, target string, envelope []byte, epoch, revision int64, proofs ...trust.GrantProof) error {
	account := p.Account
	if p.Kind == "key" && p.Fingerprint != signer {
		return ErrUnavailable
	}
	if len(envelope) == 0 || len(envelope) > 64<<10 {
		return errors.New("invalid envelope")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = activePrincipal(tx, p); e != nil {
		return e
	}
	var currentEpoch, currentRevision int64
	if e = tx.QueryRow(`SELECT epoch,revision FROM accounts WHERE id=?`, account).Scan(&currentEpoch, &currentRevision); e != nil {
		return e
	}
	if epoch != currentEpoch || revision != currentRevision {
		return ErrConflict
	}
	var n int
	if e = tx.QueryRow(`SELECT count(*) FROM devices WHERE account=? AND epoch=? AND state='active' AND fingerprint IN (?,?)`, account, epoch, signer, target).Scan(&n); e != nil {
		return e
	}
	want := 2
	if signer == target {
		want = 1
	}
	if n != want {
		return ErrUnavailable
	}
	var entryEpoch int64
	var bodyRaw []byte
	if e = tx.QueryRow(`SELECT e.epoch,e.body FROM entries e JOIN envelopes v ON v.account=e.account AND v.id=e.id WHERE e.account=? AND e.id=? AND v.fingerprint=?`, account, id, signer).Scan(&entryEpoch, &bodyRaw); e != nil || entryEpoch != epoch {
		return ErrUnavailable
	}
	if len(proofs) != 1 {
		return errors.New("signed grant required")
	}
	proof := proofs[0]
	var pub string
	if e = tx.QueryRow(`SELECT public_key FROM devices WHERE account=? AND fingerprint=? AND epoch=? AND state='active'`, account, signer, epoch).Scan(&pub); e != nil {
		return ErrUnavailable
	}
	key, e := trust.PublicKey(pub)
	if e != nil {
		return e
	}
	m, e := trust.VerifyGrant(key, proof)
	var body protocol.Body
	if e != nil || json.Unmarshal(bodyRaw, &body) != nil || m.Instance != body.Instance || m.Account != account || m.Epoch != epoch || m.RosterRevision != revision || m.ID != id || m.BodyDigest != trust.Digest(bodyRaw) || m.Fingerprint != target || m.Signer != signer || m.EnvelopeDigest != trust.Digest(envelope) {
		return errors.New("invalid grant binding")
	}
	proofRaw, _ := json.Marshal(proof)
	if e = s.capacity(tx, account, int64(len(envelope)+len(proofRaw))); e != nil {
		return e
	}
	if _, e = tx.Exec(`INSERT INTO envelopes(account,id,fingerprint,envelope,grant_proof) VALUES(?,?,?,?,?)`, account, id, target, envelope, proofRaw); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) DeleteEntry(account, id string, principals ...Principal) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, p := range principals {
		if p.Account != account {
			return ErrUnavailable
		}
		if e = activePrincipal(tx, p); e != nil {
			return e
		}
	}
	v, e := tx.Exec(`DELETE FROM entries WHERE account=? AND id=?`, account, id)
	if e = changed(v, e); e != nil {
		return e
	}
	return tx.Commit()
}

type ShareMeta struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Size      int       `json:"size"`
}

func (s *Store) OwnShare(id, account string, now time.Time) error {
	_, e := s.db.Exec(`INSERT INTO share_owners VALUES(?,?,?)`, id, account, now.UnixNano())
	return e
}
func (s *Store) ListShares(account string) ([]ShareMeta, error) {
	out := []ShareMeta{}
	rows, e := s.db.Query(`SELECT s.id,o.created,s.expires,length(s.ciphertext) FROM shares s JOIN share_owners o ON o.id=s.id WHERE o.account=?`, account)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v ShareMeta
		var c, x int64
		if e = rows.Scan(&v.ID, &c, &x, &v.Size); e != nil {
			return nil, e
		}
		v.CreatedAt = time.Unix(0, c)
		v.ExpiresAt = time.Unix(0, x)
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) DeleteOwnedShare(id, account string) error {
	v, e := s.db.Exec(`DELETE FROM shares WHERE id=? AND EXISTS(SELECT 1 FROM share_owners WHERE id=? AND account=?)`, id, id, account)
	return changed(v, e)
}
func (s *Store) CreateOwnedShare(id string, ciphertext, claimHash, deleteHash []byte, account string, now time.Time) error {
	return s.createShare(id, ciphertext, claimHash, deleteHash, account, "", now)
}

func strictJSON(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("invalid JSON")
	}
	return nil
}
