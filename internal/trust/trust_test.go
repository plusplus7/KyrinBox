package trust

import (
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"testing"
)

func TestSignedChainAndPinning(t *testing.T) {
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(k)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	e := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: string(ssh.MarshalAuthorizedKey(signer.PublicKey())), Signer: fp}
	if err := SignEvent(&e, signer); err != nil {
		t.Fatal(err)
	}
	r := Roster{Account: "a", Instance: e.Instance, Epoch: 1, Revision: 1, Root: fp, Head: EventHash(e), Events: []Event{e}, Devices: []Device{{Fingerprint: fp, PublicKey: e.PublicKey, State: "active", Epoch: 1}}}
	if err := VerifyRoster(r, Pin{Root: fp, Epoch: 1}); err != nil {
		t.Fatal(err)
	}
	if VerifyRoster(r, Pin{Root: fp, Epoch: 1, Revision: 2}) == nil {
		t.Fatal("rollback accepted")
	}
	r.Devices[0].PublicKey = "attacker"
	if VerifyRoster(r, Pin{Root: fp, Epoch: 1}) == nil {
		t.Fatal("key injection accepted")
	}
}
func TestRequestScope(t *testing.T) {
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(k)
	r := protocol.Request{Version: 1, Instance: "https://box.test", Account: "a", Challenge: "n", Method: "POST", Path: "/api/v1/devices", BodyDigest: "x"}
	sig, err := SignRequest(s, r)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyRequest(s.PublicKey(), r, sig) != nil {
		t.Fatal("signature failed")
	}
	r.Account = "b"
	if VerifyRequest(s.PublicKey(), r, sig) == nil {
		t.Fatal("scope accepted")
	}
}
func TestAdministrativeRevisionPin(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	e := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: string(ssh.MarshalAuthorizedKey(signer.PublicKey())), Signer: fp}
	SignEvent(&e, signer)
	r := Roster{Account: "a", Instance: e.Instance, Epoch: 1, Revision: 2, Root: fp, Head: EventHash(e), Events: []Event{e}, Devices: []Device{{Fingerprint: fp, PublicKey: e.PublicKey, State: "active", Epoch: 1}}}
	if err := VerifyRoster(r, Pin{Root: fp, Epoch: 1, Revision: 2, Head: r.Head}); err != nil {
		t.Fatal("administrative roster revision fork", err)
	}
}
func TestRosterRejectsRevisionBelowSignedHistory(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	event := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: string(ssh.MarshalAuthorizedKey(signer.PublicKey())), Signer: fp}
	SignEvent(&event, signer)
	r := Roster{Account: "a", Instance: event.Instance, Epoch: 1, Revision: 0, Root: fp, Head: EventHash(event), Events: []Event{event}}
	if VerifyRoster(r, Pin{Root: fp, Epoch: 1}) == nil {
		t.Fatal("signed event beyond roster revision accepted")
	}
	r.Revision = 1
	r.Events = nil
	r.Head = ""
	if VerifyRoster(r, Pin{Root: fp, Epoch: 1}) == nil {
		t.Fatal("missing signed bootstrap accepted")
	}
}
func TestPinRejectsObservedRevival(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	e := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: string(ssh.MarshalAuthorizedKey(signer.PublicKey())), Signer: fp}
	SignEvent(&e, signer)
	r := Roster{Account: "a", Instance: e.Instance, Epoch: 1, Revision: 2, Root: fp, Head: EventHash(e), Events: []Event{e}, Devices: []Device{{Fingerprint: fp, PublicKey: e.PublicKey, State: "revoked", Epoch: 1}}}
	pin := PinFromRoster(r)
	r.Devices[0].State = "active"
	if VerifyRoster(r, pin) == nil {
		t.Fatal("observed revoked key revived")
	}
}
func TestGrantSignatureBindsEnvelope(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(key)
	m := GrantManifest{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, RosterRevision: 2, ID: "entry", BodyDigest: "body", Fingerprint: "target", EnvelopeDigest: "sealed", Signer: ssh.FingerprintSHA256(s.PublicKey())}
	p, e := SignGrant(s, m)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = VerifyGrant(s.PublicKey(), p); e != nil {
		t.Fatal(e)
	}
	p.Manifest[0] ^= 1
	if _, e = VerifyGrant(s.PublicKey(), p); e == nil {
		t.Fatal("changed grant accepted")
	}
}
func TestPinRejectsBackdatedAppend(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	old, _ := ssh.NewSignerFromKey(key)
	oldFP := ssh.FingerprintSHA256(old.PublicKey())
	root := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: oldFP, PublicKey: string(ssh.MarshalAuthorizedKey(old.PublicKey())), Signer: oldFP}
	SignEvent(&root, old)
	r := Roster{Account: "a", Instance: root.Instance, Epoch: 1, Revision: 2, Root: oldFP, Head: EventHash(root), Events: []Event{root}, Devices: []Device{{Fingerprint: oldFP, PublicKey: root.PublicKey, State: "active", Epoch: 1}}}
	pin := PinFromRoster(r)
	_, newKey, _ := ed25519.GenerateKey(rand.Reader)
	newSigner, _ := ssh.NewSignerFromKey(newKey)
	newFP := ssh.FingerprintSHA256(newSigner.PublicKey())
	event := Event{Version: 1, Instance: root.Instance, Account: "a", Epoch: 1, Revision: 2, Previous: r.Head, Action: "add", Fingerprint: newFP, PublicKey: string(ssh.MarshalAuthorizedKey(newSigner.PublicKey())), Signer: oldFP}
	SignEvent(&event, old)
	r.Events = append(r.Events, event)
	r.Head = EventHash(event)
	r.Devices = append(r.Devices, Device{Fingerprint: newFP, PublicKey: event.PublicKey, State: "active", Epoch: 1})
	r.Revision = 3
	if VerifyRoster(r, pin) == nil {
		t.Fatal("new append backdated into observed administrative revision")
	}
}
