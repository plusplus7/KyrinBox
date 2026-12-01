package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"time"
)

var ErrConflict = errors.New("roster conflict")

func (s *Store) Roster(account, instance string, principals ...Principal) (trust.Roster, error) {
	tx, e := s.db.Begin()
	if e != nil {
		return trust.Roster{}, e
	}
	defer tx.Rollback()
	for _, p := range principals {
		if p.Account != account {
			return trust.Roster{}, ErrUnavailable
		}
		if e = activePrincipal(tx, p); e != nil {
			return trust.Roster{}, e
		}
	}
	r := trust.Roster{Authority: "account", Account: account, Instance: instance, Devices: []trust.Device{}, Events: []trust.Event{}}
	e = tx.QueryRow(`SELECT epoch,revision,root,head FROM accounts WHERE id=?`, account).Scan(&r.Epoch, &r.Revision, &r.Root, &r.Head)
	if e != nil {
		return r, e
	}
	rows, e := tx.Query(`SELECT fingerprint,public_key,name,state,epoch FROM devices WHERE account=? AND epoch=? ORDER BY fingerprint`, account, r.Epoch)
	if e != nil {
		return r, e
	}
	for rows.Next() {
		var d trust.Device
		if e = rows.Scan(&d.Fingerprint, &d.PublicKey, &d.Name, &d.State, &d.Epoch); e != nil {
			rows.Close()
			return r, e
		}
		r.Devices = append(r.Devices, d)
	}
	rows.Close()
	rows, e = tx.Query(`SELECT event FROM membership WHERE account=? AND epoch=? ORDER BY revision`, account, r.Epoch)
	if e != nil {
		return r, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v trust.Event
		if e = rows.Scan(&raw); e != nil {
			return r, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return r, e
		}
		r.Events = append(r.Events, v)
	}
	if e = rows.Err(); e != nil {
		return r, e
	}
	rows.Close()
	return r, tx.Commit()
}

// AddAccountDevice admits a browser-selected key without changing legacy signed events.
func (s *Store) AddAccountDevice(account, instance, pub, name string) error {
	key, e := trust.PublicKey(pub)
	if e != nil {
		return e
	}
	if len(name) > 200 {
		return errors.New("invalid name")
	}
	pub = string(ssh.MarshalAuthorizedKey(key))
	fp := ssh.FingerprintSHA256(key)
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var epoch, revision int64
	var head string
	if e = tx.QueryRow(`SELECT epoch,revision,head FROM accounts WHERE id=?`, account).Scan(&epoch, &revision, &head); e != nil {
		return e
	}
	var n int
	if e = tx.QueryRow(`SELECT count(*) FROM devices WHERE account=? AND fingerprint=?`, account, fp).Scan(&n); e != nil {
		return e
	}
	if n != 0 {
		return ErrConflict
	}
	if e = tx.QueryRow(`SELECT count(*) FROM devices WHERE account=? AND epoch=? AND state IN ('active','pending')`, account, epoch).Scan(&n); e != nil {
		return e
	}
	if n >= s.deviceLimit() {
		return ErrCapacity
	}
	event := trust.Event{Version: 1, Instance: instance, Account: account, Epoch: epoch, Revision: revision + 1, Previous: head, Action: "account-add", Fingerprint: fp, PublicKey: pub}
	if _, e = event.Canonical(); e != nil {
		return e
	}
	raw, _ := json.Marshal(event)
	if _, e = tx.Exec(`INSERT INTO devices VALUES(?,?,?,?,?,?)`, account, fp, pub, name, "active", epoch); e != nil {
		return ErrConflict
	}
	if _, e = tx.Exec(`INSERT INTO membership VALUES(?,?,?,?)`, account, epoch, event.Revision, raw); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE accounts SET revision=?,head=? WHERE id=?`, event.Revision, trust.EventHash(event), account); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) RegisterDevice(account, pub, name string, bootstrap bool, event *trust.Event) error {
	k, e := trust.PublicKey(pub)
	if e != nil {
		return e
	}
	if len(name) > 200 {
		return errors.New("invalid name")
	}
	fp := ssh.FingerprintSHA256(k)
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var epoch, revision int64
	var root, head string
	if e = tx.QueryRow(`SELECT epoch,revision,root,head FROM accounts WHERE id=?`, account).Scan(&epoch, &revision, &root, &head); e != nil {
		return e
	}
	var n int
	if e = tx.QueryRow(`SELECT count(*) FROM devices WHERE account=? AND epoch=? AND state IN ('active','pending')`, account, epoch).Scan(&n); e != nil {
		return e
	}
	if n >= s.deviceLimit() {
		return ErrCapacity
	}
	state := "pending"
	if root == "" {
		if !bootstrap || event == nil || event.Action != "root" || event.Account != account || event.Epoch != epoch || event.Revision != 1 || event.Previous != "" || event.Fingerprint != fp || event.Signer != fp || event.PublicKey != pub || trust.VerifyEvent(*event, k) != nil {
			return errors.New("explicit valid bootstrap required")
		}
		state = "active"
		raw, _ := json.Marshal(event)
		if _, e = tx.Exec(`INSERT INTO membership VALUES(?,?,?,?)`, account, epoch, 1, raw); e != nil {
			return e
		}
		if _, e = tx.Exec(`UPDATE accounts SET revision=1,root=?,head=? WHERE id=?`, fp, trust.EventHash(*event), account); e != nil {
			return e
		}
	} else if bootstrap {
		return ErrConflict
	}
	if _, e = tx.Exec(`INSERT INTO devices VALUES(?,?,?,?,?,?)`, account, fp, pub, name, state, epoch); e != nil {
		return ErrConflict
	}
	return tx.Commit()
}
func (s *Store) ApproveDevice(account, target, signer, instance string, event trust.Event) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var epoch, revision int64
	var head string
	if e = tx.QueryRow(`SELECT epoch,revision,head FROM accounts WHERE id=?`, account).Scan(&epoch, &revision, &head); e != nil {
		return e
	}
	var pub, signerPub string
	if e = tx.QueryRow(`SELECT public_key FROM devices WHERE account=? AND fingerprint=? AND state='pending' AND epoch=?`, account, target, epoch).Scan(&pub); e != nil {
		return e
	}
	if e = tx.QueryRow(`SELECT public_key FROM devices WHERE account=? AND fingerprint=? AND state='active' AND epoch=?`, account, signer, epoch).Scan(&signerPub); e != nil {
		return e
	}
	key, e := trust.PublicKey(signerPub)
	if e != nil {
		return e
	}
	if event.Version != 1 || event.Instance != instance || event.Account != account || event.Epoch != epoch || event.Revision != revision+1 || event.Previous != head || event.Action != "add" || event.Fingerprint != target || event.PublicKey != pub || event.Signer != signer || trust.VerifyEvent(event, key) != nil {
		return errors.New("invalid membership approval")
	}
	raw, _ := json.Marshal(event)
	if _, e = tx.Exec(`INSERT INTO membership VALUES(?,?,?,?)`, account, epoch, event.Revision, raw); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE devices SET state='active' WHERE account=? AND fingerprint=?`, account, target); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE accounts SET revision=?,head=? WHERE id=?`, event.Revision, trust.EventHash(event), account); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Device(account, fp string) (trust.Device, error) {
	var d trust.Device
	e := s.db.QueryRow(`SELECT d.fingerprint,d.public_key,d.name,d.state,d.epoch FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.account=? AND d.fingerprint=? AND d.state='active'`, account, fp).Scan(&d.Fingerprint, &d.PublicKey, &d.Name, &d.State, &d.Epoch)
	return d, e
}
func (s *Store) RenameDevice(account, fp, name string) error {
	if len(name) > 200 {
		return errors.New("name too long")
	}
	v, e := s.db.Exec(`UPDATE devices SET name=? WHERE account=? AND fingerprint=?`, name, account, fp)
	return changed(v, e)
}
func changed(v sql.Result, e error) error {
	if e != nil {
		return e
	}
	n, e := v.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrUnavailable
	}
	return nil
}
func (s *Store) RevokeDevice(account, fp string) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := tx.Exec(`UPDATE devices SET state='revoked' WHERE account=? AND fingerprint=? AND state!='revoked'`, account, fp)
	if e = changed(v, e); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE accounts SET revision=revision+1 WHERE id=?`, account); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) ResetTrust(account string) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`UPDATE devices SET state='revoked' WHERE account=?`, account); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE accounts SET epoch=epoch+1,revision=0,root='',head='' WHERE id=?`, account); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) NewChallenge(account, instance, method, path, digest string, now time.Time, principals ...Principal) (protocol.Request, error) {
	v := protocol.Request{Version: 1, Instance: instance, Account: account, Challenge: Secret(), Method: method, Path: path, BodyDigest: digest}
	raw, e := v.Canonical()
	if e != nil {
		return v, e
	}
	tx, e := s.db.Begin()
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	for _, p := range principals {
		if p.Account != account {
			return v, ErrUnavailable
		}
		if e = activePrincipal(tx, p); e != nil {
			return v, e
		}
	}
	_, e = tx.Exec(`INSERT INTO device_challenges VALUES(?,?,?,?)`, v.Challenge, account, raw, now.Add(2*time.Minute).UnixNano())
	if e != nil {
		return v, e
	}
	return v, tx.Commit()
}
func (s *Store) ConsumeChallenge(id, account string, now time.Time) (protocol.Request, error) {
	var raw []byte
	var v protocol.Request
	e := s.db.QueryRow(`DELETE FROM device_challenges WHERE id=? AND account=? AND expires>? RETURNING request`, id, account, now.UnixNano()).Scan(&raw)
	if e != nil {
		return v, ErrUnavailable
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}
