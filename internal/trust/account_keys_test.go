package trust

import (
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"testing"
)

func TestAccountRosterAndStrictPublicInput(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	public := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	for _, bad := range []string{"junk\n" + public, "-----BEGIN PRIVATE KEY-----\nsecret\n" + public, public + public, "command=\"x\" " + public} {
		if _, err := PublicKey(bad); err == nil {
			t.Fatal("accepted extra public-key input")
		}
	}
	r := Roster{Authority: "account", Instance: "https://box.test", Account: "a", Epoch: 1}
	if err := VerifyRoster(r, Pin{}); err != nil {
		t.Fatal("empty account roster", err)
	}
	e := Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: 1, Action: "account-add", Fingerprint: fp, PublicKey: public}
	r.Events = []Event{e}
	r.Revision = 1
	r.Head = EventHash(e)
	r.Devices = []Device{{Fingerprint: fp, PublicKey: public, State: "active", Epoch: 1}}
	if err := VerifyRoster(r, Pin{}); err != nil {
		t.Fatal("account admission", err)
	}
	p := PinFromRoster(r)
	for _, change := range []func(*Roster){func(r *Roster) { r.Account = "other" }, func(r *Roster) { r.Devices = append(r.Devices, r.Devices[0]) }, func(r *Roster) { r.Devices[0].State = "pending" }, func(r *Roster) { r.Revision = 0 }} {
		copy := r
		copy.Devices = append([]Device(nil), r.Devices...)
		change(&copy)
		if VerifyRoster(copy, p) == nil {
			t.Fatal("accepted observed conflict")
		}
	}
}

func TestAccountHistoryPreservesSignedAdmissionAndObservedGaps(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(s.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
	event := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	SignEvent(&event, s)
	r := Roster{Authority: "account", Instance: event.Instance, Account: event.Account, Epoch: 1, Revision: 2, Root: fp, Head: EventHash(event), Events: []Event{event}, Devices: []Device{{Fingerprint: fp, PublicKey: pub, State: "revoked", Epoch: 1}}}
	pin := PinFromRoster(r)
	_, priv2, _ := ed25519.GenerateKey(rand.Reader)
	s2, _ := ssh.NewSignerFromKey(priv2)
	fp2 := ssh.FingerprintSHA256(s2.PublicKey())
	pub2 := string(ssh.MarshalAuthorizedKey(s2.PublicKey()))
	added := Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: 3, Previous: r.Head, Action: "account-add", Fingerprint: fp2, PublicKey: pub2}
	r.Revision = 3
	r.Head = EventHash(added)
	r.Events = append(r.Events, added)
	r.Devices = append(r.Devices, Device{Fingerprint: fp2, PublicKey: pub2, State: "active", Epoch: 1})
	if err := VerifyRoster(r, pin); err != nil {
		t.Fatal("mixed admission chain", err)
	}
	if _, err := AdmissionKey(r, fp, 1); err != nil {
		t.Fatal("legacy historical signer unavailable", err)
	}
	if _, err := AdmissionKey(r, fp2, 1); err == nil {
		t.Fatal("future recipient admitted to history")
	}
	r.Events[1].Revision = 2
	r.Events[1].Previous = EventHash(event)
	r.Head = EventHash(r.Events[1])
	if VerifyRoster(r, pin) == nil {
		t.Fatal("backdated admission accepted")
	}
}

func TestAccountRosterCannotExportIndependentConfirmation(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(s.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
	e := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	SignEvent(&e, s)
	r := Roster{Authority: "account", Instance: e.Instance, Account: e.Account, Epoch: 1, Revision: 1, Root: fp, Head: EventHash(e), Events: []Event{e}, Devices: []Device{{Fingerprint: fp, PublicKey: pub, State: "active", Epoch: 1}}}
	if _, err := ExportConfirmation(r, PinFromRoster(r), fp); err == nil {
		t.Fatal("account authority advertised as independent device approval")
	}
}

func TestAccountPinObservesPendingRowsAndRootShape(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(s.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
	r := Roster{Authority: "account", Instance: "https://box.test", Account: "a", Epoch: 1}
	pin := PinFromRoster(r)
	r.Devices = []Device{{Fingerprint: fp, PublicKey: pub, State: "pending", Epoch: 1}}
	if VerifyRoster(r, pin) == nil {
		t.Fatal("same-revision unobserved pending row admitted")
	}
	r.Devices = nil
	r.Root = fp
	if VerifyRoster(r, Pin{}) == nil {
		t.Fatal("root without signed bootstrap")
	}
}

func TestAccountRootMustMatchSignedLegacyHistory(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(s.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
	e := Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "account-add", Fingerprint: fp, PublicKey: pub}
	r := Roster{Authority: "account", Instance: e.Instance, Account: e.Account, Epoch: 1, Revision: 1, Root: fp, Head: EventHash(e), Events: []Event{e}, Devices: []Device{{Fingerprint: fp, PublicKey: pub, State: "active", Epoch: 1}}}
	if VerifyRoster(r, Pin{}) == nil {
		t.Fatal("fabricated legacy root accepted")
	}
}
