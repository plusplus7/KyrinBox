package store

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"strings"
	"sync"
	"testing"
	"time"
)

func bootstrap(t *testing.T, s *Store, a string) (string, trust.Event) {
	fp, event, _ := bootstrapSigned(t, s, a)
	return fp, event
}
func bootstrapSigned(t *testing.T, s *Store, a string) (string, trust.Event, ssh.Signer) {
	t.Helper()
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(k)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	e := trust.Event{Version: 1, Instance: "https://box.test", Account: a, Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	trust.SignEvent(&e, signer)
	if err := s.RegisterDevice(a, pub, "first", true, &e); err != nil {
		t.Fatal(err)
	}
	return fp, e, signer
}
func TestInboxLifecycle(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	b, _ := s.IdentityAccount("g", "b")
	fp, _ := bootstrap(t, s, a)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "one", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "unsigned-account"}
	if e := s.Publish(a, v, time.Now()); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReadEntry(b, "one", fp); e == nil {
		t.Fatal("cross-account")
	}
	for i := 0; i < 2; i++ {
		if _, e := s.ReadEntry(a, "one", fp); e != nil {
			t.Fatal(e)
		}
	}
	v.Body.ID = "stale"
	v.RosterRevision = 0
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("stale roster")
	}
	if e := s.DeleteEntry(a, "one"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReadEntry(a, "one", fp); e == nil {
		t.Fatal("deleted read")
	}
	v.Body.ID = "one"
	v.RosterRevision = 1
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("resurrection")
	}
	if s.Grant(a, "one", fp, fp, []byte("sealed"), 1, 1) == nil {
		t.Fatal("deleted grant")
	}
}
func TestRevocationAndResetLockHistory(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	fp, _ := bootstrap(t, s, a)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "history", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "unsigned-account"}
	if e := s.Publish(a, v, time.Now().Add(-100*time.Hour)); e != nil {
		t.Fatal(e)
	}
	s.Cleanup(time.Now())
	if _, e := s.ReadEntry(a, "history", fp); e != nil {
		t.Fatal("inbox expired", e)
	}
	if e := s.RevokeDevice(a, fp); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReadEntry(a, "history", fp); e == nil {
		t.Fatal("revoked device read")
	}
	v.Body.ID = "new"
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("stale revision")
	}
	if e := s.ResetTrust(a); e != nil {
		t.Fatal(e)
	}
	r, _ := s.Roster(a, "https://box.test")
	if r.Epoch != 2 || r.Root != "" || r.Revision != 0 {
		t.Fatal(r)
	}
	list, _ := s.ListEntries(a)
	if len(list) != 1 {
		t.Fatal("reset lost ciphertext")
	}
}
func TestSignedPublicationRejectsTampering(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	event := trust.Event{Version: 1, Instance: "https://box.test", Account: a, Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	trust.SignEvent(&event, signer)
	if e := s.RegisterDevice(a, pub, "first", true, &event); e != nil {
		t.Fatal(e)
	}
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "signed", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "signed-device"}
	raw, _ := json.Marshal(v.Body)
	m := trust.PublicationManifest{Version: 1, Instance: v.Body.Instance, Account: a, Epoch: 1, RosterRevision: 1, ID: v.Body.ID, BodyDigest: trust.Digest(raw), Recipients: []string{fp}, EnvelopeDigests: map[string]string{fp: trust.Digest(v.Envelopes[fp])}}
	manifest, _ := json.Marshal(m)
	sig, _ := trust.SignRequest(signer, protocol.Request{Version: 1, Instance: m.Instance, Account: a, Challenge: "publication", Method: "POST", Path: "/api/v1/entries", BodyDigest: trust.Digest(manifest)})
	v.Publication, _ = json.Marshal(trust.Publication{Manifest: manifest, Signature: sig, Fingerprint: fp})
	v.Envelopes[fp] = []byte("changed")
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("swapped envelope accepted")
	}
	v.Envelopes[fp] = []byte("sealed")
	v.Body.Ciphertext[0] = 1
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("changed body accepted")
	}
	v.Body.Ciphertext[0] = 0
	original := append([]byte(nil), v.Publication...)
	var padded map[string]any
	json.Unmarshal(v.Publication, &padded)
	padded["padding"] = strings.Repeat("x", 10000)
	v.Publication, _ = json.Marshal(padded)
	if s.Publish(a, v, time.Now()) == nil {
		t.Fatal("unknown publication padding accepted")
	}
	v.Publication = original
	if e := s.Publish(a, v, time.Now()); e != nil {
		t.Fatal(e)
	}
}
func TestHistoricalGrantSelectionAndDeleteRace(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	_, oldKey, _ := ed25519.GenerateKey(rand.Reader)
	old, _ := ssh.NewSignerFromKey(oldKey)
	oldFP := ssh.FingerprintSHA256(old.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(old.PublicKey()))
	root := trust.Event{Version: 1, Instance: "https://box.test", Account: a, Epoch: 1, Revision: 1, Action: "root", Fingerprint: oldFP, PublicKey: pub, Signer: oldFP}
	trust.SignEvent(&root, old)
	s.RegisterDevice(a, pub, "old", true, &root)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "selected", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{oldFP: []byte("old-sealed")}, Provenance: "unsigned-account"}
	s.Publish(a, v, time.Now())
	v.Body.ID = "unselected"
	s.Publish(a, v, time.Now())
	_, newKey, _ := ed25519.GenerateKey(rand.Reader)
	newSigner, _ := ssh.NewSignerFromKey(newKey)
	newFP := ssh.FingerprintSHA256(newSigner.PublicKey())
	newPub := string(ssh.MarshalAuthorizedKey(newSigner.PublicKey()))
	if e := s.RegisterDevice(a, newPub, "new", false, nil); e != nil {
		t.Fatal(e)
	}
	if s.Grant(a, "selected", oldFP, newFP, []byte("new-sealed"), 1, 1) == nil {
		t.Fatal("grant to pending device")
	}
	event := trust.Event{Version: 1, Instance: "https://box.test", Account: a, Epoch: 1, Revision: 2, Previous: trust.EventHash(root), Action: "add", Fingerprint: newFP, PublicKey: newPub, Signer: oldFP}
	trust.SignEvent(&event, newSigner)
	if s.ApproveDevice(a, newFP, oldFP, root.Instance, event) == nil {
		t.Fatal("self-approval")
	}
	trust.SignEvent(&event, old)
	if e := s.ApproveDevice(a, newFP, oldFP, root.Instance, event); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ReadEntry(a, "selected", newFP); e == nil {
		t.Fatal("history auto-granted")
	}
	before, _ := s.ReadEntry(a, "selected", oldFP)
	if e := s.Grant(a, "selected", oldFP, newFP, []byte("new-sealed"), 1, 2, testGrant(t, a, "selected", old, newFP, []byte("new-sealed"), before.Body, 2)); e != nil {
		t.Fatal(e)
	}
	after, e := s.ReadEntry(a, "selected", newFP)
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := after.GrantProofs[newFP]; !ok {
		t.Fatal("grant proof not persisted/returned")
	}
	rawBefore, _ := json.Marshal(before.Body)
	rawAfter, _ := json.Marshal(after.Body)
	if string(rawBefore) != string(rawAfter) {
		t.Fatal("grant changed body")
	}
	if _, e = s.ReadEntry(a, "unselected", newFP); e == nil {
		t.Fatal("unselected history unlocked")
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.Grant(a, "unselected", oldFP, newFP, []byte("new-sealed"), 1, 2, testGrant(t, a, "unselected", old, newFP, []byte("new-sealed"), v.Body, 2))
	}()
	go func() { defer wg.Done(); s.DeleteEntry(a, "unselected") }()
	wg.Wait()
	if _, e = s.ReadEntry(a, "unselected", oldFP); e == nil {
		t.Fatal("grant/delete resurrected body")
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM envelopes WHERE account=? AND id='unselected'`, a).Scan(&n)
	if n != 0 {
		t.Fatal("orphaned envelope")
	}
}
func TestMetadataCursorPagination(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	b, _ := s.IdentityAccount("g", "b")
	fp, _ := bootstrap(t, s, a)
	for i := 0; i < 105; i++ {
		v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: fmt.Sprintf("entry-%03d", i), Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "unsigned-account"}
		if e := s.Publish(a, v, time.Now()); e != nil {
			t.Fatal(e)
		}
	}
	first, next, e := s.ListEntriesPage(a, "")
	if e != nil || len(first) != 100 || next == "" {
		t.Fatal(len(first), next, e)
	}
	last, end, e := s.ListEntriesPage(a, next)
	if e != nil || len(last) != 5 || end != "" {
		t.Fatal(len(last), end, e)
	}
	if first[99].ID == last[0].ID {
		t.Fatal("duplicate cursor item")
	}
	if _, _, e = s.ListEntriesPage(b, next); e == nil {
		t.Fatal("cross-account cursor")
	}
}

func testGrant(t *testing.T, account, id string, signer ssh.Signer, target string, envelope []byte, body protocol.Body, revision int64) trust.GrantProof {
	t.Helper()
	raw, _ := json.Marshal(body)
	p, e := trust.SignGrant(signer, trust.GrantManifest{Version: 1, Instance: body.Instance, Account: account, Epoch: 1, RosterRevision: revision, ID: id, BodyDigest: trust.Digest(raw), Fingerprint: target, EnvelopeDigest: trust.Digest(envelope), Signer: ssh.FingerprintSHA256(signer.PublicKey())})
	if e != nil {
		t.Fatal(e)
	}
	return p
}
