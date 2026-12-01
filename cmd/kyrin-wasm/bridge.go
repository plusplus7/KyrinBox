// The bridge has no network or persistent storage dependencies. Imported key material
// is held only for this WASM instance until lock/navigation terminates its worker.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/aeadcore"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/receipt"
	"kyrinbox/internal/sharecrypto"
	"kyrinbox/internal/sshcore"
	"kyrinbox/internal/trust"
)

type input struct {
	Fingerprint    string                      `json:"fingerprint"`
	GrantProofs    map[string]trust.GrantProof `json:"grant_proofs"`
	Op             string                      `json:"op"`
	Private        string                      `json:"private"`
	Passphrase     string                      `json:"passphrase"`
	Body           protocol.Body               `json:"body"`
	Envelope       []byte                      `json:"envelope"`
	Text           string                      `json:"text"`
	Origin         string                      `json:"origin"`
	Receipt        string                      `json:"receipt"`
	Confirmation   string                      `json:"confirmation"`
	Ciphertext     []byte                      `json:"ciphertext"`
	Roster         trust.Roster                `json:"roster"`
	Pin            trust.Pin                   `json:"pin"`
	Request        protocol.Request            `json:"request"`
	PublicKey      string                      `json:"public_key"`
	Publication    json.RawMessage             `json:"publication"`
	Provenance     string                      `json:"provenance"`
	Epoch          int64                       `json:"epoch"`
	RosterRevision int64                       `json:"roster_revision"`
}

func trustedKey(r trust.Roster, fp string, revision int64) (ssh.PublicKey, error) {
	return trust.AdmissionKey(r, fp, revision)
}
func verifyGrant(v input, p trust.GrantProof) error {
	if e := trust.VerifyRoster(v.Roster, v.Pin); e != nil {
		return e
	}
	var scope trust.GrantManifest
	if len(p.Manifest) > 8192 || json.Unmarshal(p.Manifest, &scope) != nil {
		return errors.New("invalid historical grant")
	}
	key, e := trustedKey(v.Roster, p.Fingerprint, scope.RosterRevision)
	if e != nil {
		return e
	}
	if _, e := trust.AdmissionKey(v.Roster, v.Fingerprint, scope.RosterRevision); e != nil {
		return e
	}
	m, e := trust.VerifyGrant(key, p)
	if e != nil {
		return e
	}
	raw, _ := json.Marshal(v.Body)
	if m.Instance != v.Body.Instance || m.Account != v.Roster.Account || m.Epoch != v.Epoch || m.Epoch != v.Roster.Epoch || m.RosterRevision < v.RosterRevision || m.RosterRevision > v.Roster.Revision || m.ID != v.Body.ID || m.BodyDigest != trust.Digest(raw) || m.Fingerprint != v.Fingerprint || m.EnvelopeDigest != trust.Digest(v.Envelope) {
		return errors.New("historical grant binding mismatch")
	}
	return nil
}

type bridge struct {
	private, pass []byte
	signer        ssh.Signer
}

func (b *bridge) lock() {
	if closer, ok := b.signer.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
	clear(b.private)
	clear(b.pass)
	b.private = nil
	b.pass = nil
	b.signer = nil
}
func randomID() string {
	var v [16]byte
	if _, e := rand.Read(v[:]); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(v[:])
}
func (b *bridge) run(v input) (any, error) {
	switch v.Op {
	case "backend":
		return aeadcore.Backend, nil
	case "backends":
		return map[string]string{"body": aeadcore.Backend, "ssh": sshcore.Backend, "envelope": sshcore.EnvelopeBackend}, nil
	case "lock":
		b.lock()
		return true, nil
	case "public-key":
		key, e := trust.PublicKey(v.PublicKey)
		if e != nil {
			return nil, e
		}
		return map[string]string{"fingerprint": ssh.FingerprintSHA256(key), "public_key": string(ssh.MarshalAuthorizedKey(key))}, nil
	case "import":
		b.lock()
		private, pass := []byte(v.Private), []byte(v.Passphrase)
		defer func() { clear(private); clear(pass) }()
		identity, err := cryptobox.ParseIdentity(private, pass)
		if err != nil {
			return nil, err
		}
		if closer, ok := identity.(interface{ Close() error }); ok {
			defer closer.Close()
		}
		signer, e := sshcore.ParseSigner(private, pass)
		if e != nil {
			return nil, errors.New("cannot unlock SSH private key")
		}
		b.private = append([]byte(nil), private...)
		b.pass = append([]byte(nil), pass...)
		b.signer = signer
		return map[string]string{"fingerprint": ssh.FingerprintSHA256(signer.PublicKey()), "public_key": string(ssh.MarshalAuthorizedKey(signer.PublicKey()))}, nil
	case "decrypt":
		if b.signer == nil {
			return nil, errors.New("locked: import a matching key locally")
		}
		text, e := cryptobox.Decrypt(v.Body, v.Envelope, b.private, b.pass)
		if e != nil {
			return nil, e
		}
		defer clear(text)
		return string(text), nil
	case "grant":
		if b.signer == nil {
			return nil, errors.New("locked")
		}
		if e := trust.VerifyRoster(v.Roster, v.Pin); e != nil {
			return nil, e
		}
		if v.Body.Instance != v.Roster.Instance {
			return nil, errors.New("grant instance mismatch")
		}
		signerFP := ssh.FingerprintSHA256(b.signer.PublicKey())
		targetOK, signerOK := false, false
		for _, d := range v.Roster.Devices {
			if d.State != "active" {
				continue
			}
			if d.Fingerprint == signerFP {
				signerOK = true
			}
			if d.Fingerprint == v.Fingerprint && d.PublicKey == v.PublicKey {
				targetOK = true
			}
		}
		if !targetOK || !signerOK {
			return nil, errors.New("grant requires active trusted devices")
		}
		envelope, e := cryptobox.Rewrap(v.Body, v.Envelope, b.private, b.pass, v.PublicKey)
		if e != nil {
			return nil, e
		}
		raw, _ := json.Marshal(v.Body)
		m := trust.GrantManifest{Version: 1, Instance: v.Body.Instance, Account: v.Roster.Account, Epoch: v.Roster.Epoch, RosterRevision: v.Roster.Revision, ID: v.Body.ID, BodyDigest: trust.Digest(raw), Fingerprint: v.Fingerprint, EnvelopeDigest: trust.Digest(envelope), Signer: signerFP}
		proof, e := trust.SignGrant(b.signer, m)
		if e != nil {
			return nil, e
		}
		return map[string]any{"envelope": envelope, "proof": proof}, nil
	case "rewrap":
		if b.signer == nil {
			return nil, errors.New("locked")
		}
		return cryptobox.Rewrap(v.Body, v.Envelope, b.private, b.pass, v.PublicKey)
	case "sign":
		if b.signer == nil {
			return nil, errors.New("locked")
		}
		signature, e := trust.SignRequest(b.signer, v.Request)
		if e != nil {
			return nil, e
		}
		return map[string]string{"fingerprint": ssh.FingerprintSHA256(b.signer.PublicKey()), "signature": base64.StdEncoding.EncodeToString(signature)}, nil
	case "digest":
		return trust.Digest([]byte(v.Text)), nil
	case "confirm-devices":
		return trust.VerifyConfirmation(v.Roster, v.Confirmation, v.Pin)
	case "verify":
		if e := trust.VerifyRoster(v.Roster, v.Pin); e != nil {
			return nil, e
		}
		return trust.PinFromRoster(v.Roster), nil
	case "verify-publication":
		if e := trust.VerifyRoster(v.Roster, v.Pin); e != nil {
			return nil, e
		}
		if v.Body.Instance != v.Roster.Instance || v.Epoch != v.Roster.Epoch || v.RosterRevision < 1 || v.RosterRevision > v.Roster.Revision {
			return nil, errors.New("entry roster binding mismatch")
		}
		grant, hasGrant := v.GrantProofs[v.Fingerprint]
		if v.Fingerprint != "" {
			if _, err := trust.AdmissionKey(v.Roster, v.Fingerprint, v.RosterRevision); err != nil && !hasGrant {
				return nil, errors.New("missing authenticated historical grant")
			}
		}
		if hasGrant {
			if e := verifyGrant(v, grant); e != nil {
				return nil, e
			}
		}
		if v.Provenance == "unsigned-account" {
			if len(v.Publication) > 0 && string(v.Publication) != "null" {
				return nil, errors.New("unsigned publication carries unexpected signature")
			}
			return true, nil
		}
		if v.Provenance != "signed-device" {
			return nil, errors.New("unknown publication provenance")
		}
		var p trust.Publication
		var m trust.PublicationManifest
		if json.Unmarshal(v.Publication, &p) != nil || json.Unmarshal(p.Manifest, &m) != nil {
			return nil, errors.New("missing publication signature")
		}
		raw, _ := json.Marshal(v.Body)
		if m.Version != 1 || m.Instance != v.Body.Instance || m.Account != v.Roster.Account || m.Epoch != v.Epoch || m.RosterRevision != v.RosterRevision || m.ID != v.Body.ID || m.BodyDigest != trust.Digest(raw) {
			return nil, errors.New("publication binding mismatch")
		}
		key, e := trust.AdmissionKey(v.Roster, p.Fingerprint, m.RosterRevision)
		if e != nil {
			return nil, errors.New("untrusted publication signer")
		}
		e = trust.VerifyRequest(key, protocol.Request{Version: 1, Instance: m.Instance, Account: m.Account, Challenge: "publication", Method: "POST", Path: "/api/v1/entries", BodyDigest: trust.Digest(p.Manifest)}, p.Signature)
		if e != nil {
			return nil, errors.New("invalid publication signature")
		}
		if v.Fingerprint != "" && m.EnvelopeDigests[v.Fingerprint] != trust.Digest(v.Envelope) && !hasGrant {
			return nil, errors.New("missing authenticated historical grant")
		}
		return true, nil
	case "encrypt":
		if e := trust.VerifyRoster(v.Roster, v.Pin); e != nil {
			return nil, e
		}
		var keys, fps []string
		for _, d := range v.Roster.Devices {
			if d.State == "active" {
				keys = append(keys, d.PublicKey)
				fps = append(fps, d.Fingerprint)
			}
		}
		body, env, e := cryptobox.Encrypt(v.Roster.Instance, randomID(), []byte(v.Text), keys)
		if e != nil {
			return nil, e
		}
		envelopes := map[string][]byte{}
		for i, fp := range fps {
			envelopes[fp] = env[i]
		}
		return map[string]any{"body": body, "envelopes": envelopes, "epoch": v.Roster.Epoch, "roster_revision": v.Roster.Revision, "provenance": "unsigned-account"}, nil
	case "share-create":
		r, e := receipt.New(v.Origin)
		if e != nil {
			return nil, e
		}
		key, claim, e := r.Keys()
		if e != nil {
			return nil, e
		}
		defer clear(key)
		defer clear(claim)
		body, e := sharecrypto.Seal(r.Origin, r.ID, []byte(v.Text), key)
		if e != nil {
			return nil, e
		}
		raw, e := json.Marshal(body)
		if e != nil {
			return nil, e
		}
		bearer := base64.RawURLEncoding.EncodeToString(claim)
		claimHash := sha256.Sum256([]byte(bearer))
		var deletion [32]byte
		if _, e = rand.Read(deletion[:]); e != nil {
			return nil, e
		}
		deleteCredential := base64.RawURLEncoding.EncodeToString(deletion[:])
		deleteHash := sha256.Sum256([]byte(deleteCredential))
		return map[string]any{"receipt": r.Text(), "link": r.Link(), "delete_credential": deleteCredential, "upload": map[string]any{"id": r.ID, "ciphertext": raw, "claim_hash": claimHash[:], "delete_hash": deleteHash[:]}}, nil
	case "qr":
		r, e := receipt.Parse(v.Receipt)
		if e != nil {
			return nil, e
		}
		return r.QR()
	case "receipt":
		r, e := receipt.Parse(v.Receipt)
		if e != nil {
			return nil, e
		}
		key, claim, e := r.Keys()
		if e != nil {
			return nil, e
		}
		clear(key)
		defer clear(claim)
		return map[string]string{"origin": r.Origin, "id": r.ID, "credential": base64.RawURLEncoding.EncodeToString(claim), "text": r.Text(), "link": r.Link()}, nil
	case "share-open":
		r, e := receipt.Parse(v.Receipt)
		if e != nil {
			return nil, e
		}
		key, claim, e := r.Keys()
		if e != nil {
			return nil, e
		}
		defer clear(key)
		clear(claim)
		var body protocol.Body
		if json.Unmarshal(v.Ciphertext, &body) != nil || body.Instance != r.Origin || body.ID != r.ID {
			return nil, errors.New("share binding mismatch")
		}
		text, e := sharecrypto.Open(body, key)
		if e != nil {
			return nil, e
		}
		defer clear(text)
		return string(text), nil
	}
	return nil, errors.New("unknown local operation")
}
func (b *bridge) dispatch(raw string) string {
	var v input
	if json.Unmarshal([]byte(raw), &v) != nil {
		return `{"error":"invalid local request"}`
	}
	value, e := b.run(v)
	result := map[string]any{"value": value}
	if e != nil {
		result = map[string]any{"error": e.Error()}
	}
	out, e := json.Marshal(result)
	if e != nil {
		return `{"error":"local operation failed"}`
	}
	return string(out)
}
