package trust

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func confirmationRoster(t *testing.T) Roster {
	t.Helper()
	r := Roster{Instance: "https://box.test", Account: "owner", Epoch: 1, Revision: 2}
	var first ssh.Signer
	for i := 0; i < 2; i++ {
		_, k, _ := ed25519.GenerateKey(rand.Reader)
		s, _ := ssh.NewSignerFromKey(k)
		fp := ssh.FingerprintSHA256(s.PublicKey())
		pub := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
		e := Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: int64(i + 1), Previous: r.Head, Fingerprint: fp, PublicKey: pub, Action: "add", Signer: r.Root}
		if i == 0 {
			first = s
			r.Root = fp
			e.Signer = fp
			e.Action = "root"
		}
		if err := SignEvent(&e, first); err != nil {
			t.Fatal(err)
		}
		r.Events = append(r.Events, e)
		r.Head = EventHash(e)
		r.Devices = append(r.Devices, Device{Fingerprint: fp, PublicKey: pub, State: "active", Epoch: 1})
	}
	return r
}

// Trusting only the server roster or requiring the original key breaks this flow.
func TestConfirmationFromPeerAfterOriginalRevocation(t *testing.T) {
	r := confirmationRoster(t)
	r.Revision++
	r.Devices[0].State = "revoked"
	p := PinFromRoster(r)
	code, err := ExportConfirmation(r, p, r.Devices[1].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	got, err := VerifyConfirmation(r, code, Pin{})
	if err != nil || got.StateDigest != p.StateDigest || len(got.Revoked) != 1 {
		t.Fatalf("pin=%+v err=%v", got, err)
	}
	if _, err = ExportConfirmation(r, p, r.Root); err == nil {
		t.Fatal("revoked exporter accepted")
	}
	if _, err = ExportConfirmation(r, Pin{}, r.Devices[1].Fingerprint); err == nil {
		t.Fatal("untrusted export accepted")
	}
}

func TestConfirmationScopeAndObservedState(t *testing.T) {
	r := confirmationRoster(t)
	p := PinFromRoster(r)
	code, err := ExportConfirmation(r, p, r.Devices[1].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Roster){
		func(r *Roster) { r.Account = "other" },
		func(r *Roster) { r.Instance = "https://other.test" },
		func(r *Roster) { r.Devices[1].State = "revoked"; r.Revision++ },
		func(r *Roster) { r.Devices[1].PublicKey = r.Devices[0].PublicKey },
	} {
		b := r
		b.Devices = append([]Device(nil), r.Devices...)
		mutate(&b)
		if _, err := VerifyConfirmation(b, code, Pin{}); err == nil {
			t.Fatal("changed scope/key/exporter accepted")
		}
	}
	newer := r
	newer.Revision++
	newer.Devices = append([]Device(nil), r.Devices...)
	newer.Devices[0].State = "revoked"
	if _, err := VerifyConfirmation(r, code, PinFromRoster(newer)); err == nil {
		t.Fatal("code erased observed revocation/rollback")
	}
	newCode, err := ExportConfirmation(newer, PinFromRoster(newer), newer.Devices[1].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyConfirmation(newer, newCode, p); err != nil {
		t.Fatal("forward observation rejected", err)
	}
}

func TestConfirmationRejectsMalformedAndIncomplete(t *testing.T) {
	r := confirmationRoster(t)
	code, err := ExportConfirmation(r, PinFromRoster(r), r.Devices[1].Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Fields(code)
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var v map[string]any
	json.Unmarshal(raw, &v)
	encode := func(v any) string {
		b, _ := json.Marshal(v)
		return parts[0] + " " + base64.RawURLEncoding.EncodeToString(b)
	}
	for _, bad := range []string{"", "kyrin-trust2 aaa", code + " extra", strings.Repeat("x", 65537), parts[0] + " !!!"} {
		if _, err := VerifyConfirmation(r, bad, Pin{}); err == nil {
			t.Fatal("malformed confirmation accepted")
		}
	}
	for _, field := range []string{"root", "epoch", "revision", "head", "state_digest"} {
		var copy map[string]any
		json.Unmarshal(raw, &copy)
		delete(copy["pin"].(map[string]any), field)
		if _, err := VerifyConfirmation(r, encode(copy), Pin{}); err == nil {
			t.Fatalf("missing %s accepted", field)
		}
	}
	v["unknown"] = "ignored?"
	if _, err := VerifyConfirmation(r, encode(v), Pin{}); err == nil {
		t.Fatal("unknown field accepted")
	}
}
