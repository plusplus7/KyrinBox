// Package trust verifies SSH possession and pinned membership history in native and WASM clients.
package trust

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/sshcore"
	"sort"
	"strconv"
	"strings"
)

type Device struct {
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
	Name        string `json:"name"`
	State       string `json:"state"`
	Epoch       int64  `json:"epoch"`
}
type Event struct {
	Version     int    `json:"version"`
	Instance    string `json:"instance"`
	Account     string `json:"account"`
	Epoch       int64  `json:"epoch"`
	Revision    int64  `json:"revision"`
	Previous    string `json:"previous"`
	Action      string `json:"action"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
	Signer      string `json:"signer"`
	Signature   []byte `json:"signature,omitempty"`
}
type Roster struct {
	Authority string   `json:"authority,omitempty"`
	Account   string   `json:"account"`
	Instance  string   `json:"instance"`
	Epoch     int64    `json:"epoch"`
	Revision  int64    `json:"revision"`
	Root      string   `json:"root"`
	Head      string   `json:"head"`
	Devices   []Device `json:"devices"`
	Events    []Event  `json:"events"`
}
type Pin struct {
	Authority   string   `json:"authority,omitempty"`
	Account     string   `json:"account,omitempty"`
	Instance    string   `json:"instance,omitempty"`
	Root        string   `json:"root"`
	Epoch       int64    `json:"epoch"`
	Revision    int64    `json:"revision"`
	Head        string   `json:"head"`
	StateDigest string   `json:"state_digest,omitempty"`
	Revoked     []string `json:"revoked,omitempty"`
}

func PublicKey(raw string) (ssh.PublicKey, error) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "\r\n") || !(strings.HasPrefix(raw, "ssh-ed25519 ") || strings.HasPrefix(raw, "ssh-rsa ") || strings.HasPrefix(raw, "ssh-ed25519\t") || strings.HasPrefix(raw, "ssh-rsa\t")) {
		return nil, errors.New("invalid SSH key")
	}
	k, _, opts, rest, e := ssh.ParseAuthorizedKey([]byte(raw))
	if e != nil || len(opts) > 0 || len(bytes.TrimSpace(rest)) > 0 {
		return nil, errors.New("invalid SSH key")
	}
	switch k.Type() {
	case ssh.KeyAlgoED25519:
	case ssh.KeyAlgoRSA:
		p := k.(ssh.CryptoPublicKey).CryptoPublicKey().(*rsa.PublicKey)
		if p.N.BitLen() < 2048 {
			return nil, errors.New("RSA key too small")
		}
	default:
		return nil, errors.New("unsupported SSH key")
	}
	return k, nil
}
func Digest(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func sign(s ssh.Signer, ns string, b []byte) ([]byte, error) {
	if a, ok := s.(ssh.AlgorithmSigner); ok && s.PublicKey().Type() == ssh.KeyAlgoRSA {
		v, e := a.SignWithAlgorithm(rand.Reader, append([]byte(ns+"\n"), b...), ssh.KeyAlgoRSASHA512)
		if e != nil {
			return nil, e
		}
		return ssh.Marshal(v), nil
	}
	v, e := s.Sign(rand.Reader, append([]byte(ns+"\n"), b...))
	if e != nil {
		return nil, e
	}
	return ssh.Marshal(v), nil
}
func verify(k ssh.PublicKey, ns string, b, sig []byte) error {
	var v ssh.Signature
	if ssh.Unmarshal(sig, &v) != nil || v.Format == ssh.KeyAlgoRSA {
		return errors.New("invalid signature")
	}
	return sshcore.Verify(k, append([]byte(ns+"\n"), b...), &v)
}
func SignRequest(s ssh.Signer, r protocol.Request) ([]byte, error) {
	b, e := r.Canonical()
	if e != nil {
		return nil, e
	}
	return sign(s, protocol.SignatureNamespace, b)
}
func VerifyRequest(k ssh.PublicKey, r protocol.Request, sig []byte) error {
	b, e := r.Canonical()
	if e != nil {
		return e
	}
	return verify(k, protocol.SignatureNamespace, b, sig)
}
func (e Event) Canonical() ([]byte, error) {
	e.Signature = nil
	if e.Version != 1 || e.Account == "" || e.Epoch < 1 || e.Revision < 1 {
		return nil, errors.New("invalid membership event")
	}
	if _, err := protocol.Origin(e.Instance, false); err != nil {
		return nil, err
	}
	return json.Marshal(e)
}
func SignEvent(e *Event, s ssh.Signer) error {
	b, err := e.Canonical()
	if err != nil {
		return err
	}
	e.Signature, err = sign(s, "kyrinbox/membership/v1", b)
	return err
}
func VerifyEvent(e Event, k ssh.PublicKey) error {
	b, err := e.Canonical()
	if err != nil {
		return err
	}
	return verify(k, "kyrinbox/membership/v1", b, e.Signature)
}
func EventHash(e Event) string { b, _ := json.Marshal(e); return Digest(b) }
func VerifyRoster(r Roster, p Pin) error {
	if r.Account == "" || r.Epoch < 1 || r.Revision < 0 || (r.Authority != "" && r.Authority != "account") {
		return errors.New("invalid roster scope")
	}
	if _, err := protocol.Origin(r.Instance, false); err != nil {
		return err
	}
	account := r.Authority == "account"
	if r.Root != "" && (len(r.Events) == 0 || r.Events[0].Action != "root" || r.Events[0].Fingerprint != r.Root) {
		return errors.New("legacy root lacks signed bootstrap")
	}
	if p.Account != "" && p.Account != r.Account || p.Instance != "" && p.Instance != r.Instance || p.Authority != "" && p.Authority != r.Authority {
		return errors.New("observed roster scope changed")
	}
	if (!account && (len(r.Events) == 0 || r.Root == "" || r.Root != p.Root || r.Epoch != p.Epoch)) || (account && p.Epoch != 0 && (r.Epoch != p.Epoch || r.Root != p.Root)) || r.Revision < p.Revision {
		return errors.New("trust root changed or observed rollback")
	}
	knownRevoked := map[string]bool{}
	for _, fp := range p.Revoked {
		knownRevoked[fp] = true
	}
	if p.StateDigest != "" && r.Revision == p.Revision && (r.Head != p.Head || PinFromRoster(r).StateDigest != p.StateDigest) {
		return errors.New("observed membership state changed")
	}
	keys := map[string]ssh.PublicKey{}
	head := ""
	var last int64
	observed := p.Revision == 0
	for i, e := range r.Events {
		if e.Account != r.Account || e.Instance != r.Instance || e.Epoch != r.Epoch || e.Previous != head || e.Revision <= last || e.Revision > r.Revision {
			return errors.New("invalid membership chain")
		}
		k, err := PublicKey(e.PublicKey)
		if err != nil || ssh.FingerprintSHA256(k) != e.Fingerprint {
			return errors.New("changed fingerprint")
		}
		if e.Action == "account-add" && account {
			if e.Version != 1 || e.Signer != "" || len(e.Signature) != 0 || (observed && e.Revision <= p.Revision) {
				return errors.New("invalid account admission")
			}
		} else if i == 0 {
			if e.Action != "root" || e.Signer != r.Root || e.Fingerprint != r.Root || e.Revision != 1 {
				return errors.New("invalid bootstrap")
			}
			if VerifyEvent(e, k) != nil {
				return errors.New("invalid root signature")
			}
		} else {
			if observed && e.Revision <= p.Revision {
				return errors.New("membership append backdated into observed history")
			}
			if observed && knownRevoked[e.Signer] {
				return errors.New("observed revoked signer added member")
			}
			old, ok := keys[e.Signer]
			if !ok || e.Action != "add" || VerifyEvent(e, old) != nil {
				return errors.New("unapproved member")
			}
		}
		if _, exists := keys[e.Fingerprint]; exists {
			return errors.New("duplicate member")
		}
		keys[e.Fingerprint] = k
		head = EventHash(e)
		last = e.Revision
		if e.Revision <= p.Revision && head == p.Head {
			observed = true
		}
	}
	if head != r.Head || !observed {
		return errors.New("membership fork")
	}
	for fp := range knownRevoked {
		found := false
		for _, d := range r.Devices {
			if d.Fingerprint == fp && d.State == "revoked" {
				found = true
			}
		}
		if !found {
			return errors.New("observed revocation omitted")
		}
	}
	seen := map[string]bool{}
	for _, d := range r.Devices {
		if seen[d.Fingerprint] || d.Epoch != r.Epoch || (d.State != "active" && d.State != "pending" && d.State != "revoked") {
			return errors.New("invalid roster device")
		}
		seen[d.Fingerprint] = true
		key, err := PublicKey(d.PublicKey)
		if err != nil || ssh.FingerprintSHA256(key) != d.Fingerprint {
			return errors.New("changed device fingerprint")
		}
		if d.State == "active" && knownRevoked[d.Fingerprint] {
			return errors.New("observed revoked member revived")
		}
		if d.State != "active" {
			continue
		}
		k, ok := keys[d.Fingerprint]
		v, err := PublicKey(d.PublicKey)
		if !ok || err != nil || !bytes.Equal(k.Marshal(), v.Marshal()) || d.Epoch != r.Epoch {
			return errors.New("unapproved active key")
		}
	}
	for fp := range keys {
		if !seen[fp] {
			return errors.New("admitted device omitted")
		}
	}
	if len(r.Events) == 0 && (r.Head != "" || r.Root != "" || r.Revision != 0) {
		return errors.New("invalid empty roster")
	}
	return nil
}

// AdmissionKey resolves immutable admission history after roster validation.
func AdmissionKey(r Roster, fp string, revision int64) (ssh.PublicKey, error) {
	if revision < 1 || revision > r.Revision {
		return nil, errors.New("invalid admission revision")
	}
	for _, e := range r.Events {
		if e.Fingerprint == fp && e.Epoch == r.Epoch && e.Revision <= revision {
			return PublicKey(e.PublicKey)
		}
	}
	return nil, errors.New("key was not admitted at revision")
}

type PublicationManifest struct {
	Version         int               `json:"version"`
	Instance        string            `json:"instance"`
	Account         string            `json:"account"`
	Epoch           int64             `json:"epoch"`
	RosterRevision  int64             `json:"roster_revision"`
	ID              string            `json:"id"`
	BodyDigest      string            `json:"body_digest"`
	Recipients      []string          `json:"recipients"`
	EnvelopeDigests map[string]string `json:"envelope_digests"`
}
type Publication struct {
	Manifest    []byte `json:"manifest"`
	Signature   []byte `json:"signature"`
	Fingerprint string `json:"fingerprint"`
}

func PinFromRoster(r Roster) Pin {
	type state struct {
		Fingerprint string
		PublicKey   string
		State       string
		Epoch       int64
	}
	states := []state{}
	revoked := []string{}
	for _, d := range r.Devices {
		states = append(states, state{d.Fingerprint, d.PublicKey, d.State, d.Epoch})
		if d.State == "revoked" {
			revoked = append(revoked, d.Fingerprint)
		}
	}
	sort.Slice(states, func(i, j int) bool { return states[i].Fingerprint < states[j].Fingerprint })
	sort.Strings(revoked)
	raw, _ := json.Marshal(states)
	return Pin{Authority: r.Authority, Account: r.Account, Instance: r.Instance, Root: r.Root, Epoch: r.Epoch, Revision: r.Revision, Head: r.Head, StateDigest: Digest(raw), Revoked: revoked}
}

type GrantManifest struct {
	Version        int    `json:"version"`
	Instance       string `json:"instance"`
	Account        string `json:"account"`
	Epoch          int64  `json:"epoch"`
	RosterRevision int64  `json:"roster_revision"`
	ID             string `json:"id"`
	BodyDigest     string `json:"body_digest"`
	Fingerprint    string `json:"fingerprint"`
	EnvelopeDigest string `json:"envelope_digest"`
	Signer         string `json:"signer"`
}
type GrantProof struct {
	Manifest    []byte `json:"manifest"`
	Signature   []byte `json:"signature"`
	Fingerprint string `json:"fingerprint"`
}

func grantRequest(m GrantManifest, raw []byte) protocol.Request {
	return protocol.Request{Version: 1, Instance: m.Instance, Account: m.Account, Challenge: "grant", Method: "POST", Path: "/api/v1/entries/" + m.ID + "/grants", BodyDigest: Digest(raw)}
}
func SignGrant(s ssh.Signer, m GrantManifest) (GrantProof, error) {
	if m.Signer != ssh.FingerprintSHA256(s.PublicKey()) {
		return GrantProof{}, errors.New("grant signer mismatch")
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return GrantProof{}, e
	}
	sig, e := SignRequest(s, grantRequest(m, raw))
	return GrantProof{Manifest: raw, Signature: sig, Fingerprint: m.Signer}, e
}
func VerifyGrant(k ssh.PublicKey, p GrantProof) (GrantManifest, error) {
	var m GrantManifest
	if len(p.Manifest) > 8192 || json.Unmarshal(p.Manifest, &m) != nil || m.Version != 1 || m.Epoch < 1 || m.RosterRevision < 1 || m.Fingerprint == "" || m.EnvelopeDigest == "" || m.Signer != p.Fingerprint || p.Fingerprint != ssh.FingerprintSHA256(k) {
		return m, errors.New("invalid historical grant")
	}
	return m, VerifyRequest(k, grantRequest(m, p.Manifest), p.Signature)
}

// KeyLoginDigest binds the separate login purpose, key identity and trust epoch.
func KeyLoginDigest(fp string, epoch int64) string {
	return Digest([]byte("kyrinbox/key-login/v1\n" + fp + "\n" + strconv.FormatInt(epoch, 10)))
}
