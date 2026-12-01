package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"os"
	"testing"
)

func TestBridgeConfirmsPublicCheckpointWithoutPrivateKey(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	s, _ := ssh.NewSignerFromKey(key)
	fp := ssh.FingerprintSHA256(s.PublicKey())
	e := trust.Event{Version: 1, Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: string(ssh.MarshalAuthorizedKey(s.PublicKey())), Signer: fp}
	if err := trust.SignEvent(&e, s); err != nil {
		t.Fatal(err)
	}
	r := trust.Roster{Instance: e.Instance, Account: e.Account, Epoch: 1, Revision: 1, Root: fp, Head: trust.EventHash(e), Events: []trust.Event{e}, Devices: []trust.Device{{Fingerprint: fp, PublicKey: e.PublicKey, State: "active", Epoch: 1}}}
	code, err := trust.ExportConfirmation(r, trust.PinFromRoster(r), fp)
	if err != nil {
		t.Fatal(err)
	}
	b := &bridge{}
	got, err := b.run(input{Op: "confirm-devices", Confirmation: code, Roster: r})
	if err != nil || got.(trust.Pin).Root != fp {
		t.Fatalf("%v %v", got, err)
	}
	if _, err = b.run(input{Op: "confirm-devices", Confirmation: "bad", Roster: r}); err == nil {
		t.Fatal("bad code accepted")
	}
	if b.signer != nil || len(b.private) != 0 {
		t.Fatal("confirmation required private identity")
	}
}

func TestBridgeImportDecryptLock(t *testing.T) {
	raw, e := os.ReadFile("../../internal/cryptobox/testdata/interop.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Private  []byte
		Envelope []byte
		Body     protocol.Body
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	b := &bridge{}
	if _, e = b.run(input{Op: "decrypt", Body: f.Body, Envelope: f.Envelope}); e == nil {
		t.Fatal("locked decryption succeeded")
	}
	if _, e = b.run(input{Op: "import", Private: string(f.Private)}); e != nil {
		t.Fatal(e)
	}
	got, e := b.run(input{Op: "decrypt", Body: f.Body, Envelope: f.Envelope})
	if e != nil || got != "native to WASM\n原样文本\n" {
		t.Fatalf("decrypt: %v %v", got, e)
	}
	if _, e = b.run(input{Op: "import", Private: "not a key"}); e == nil {
		t.Fatal("bad import accepted")
	}
	if _, e = b.run(input{Op: "decrypt", Body: f.Body, Envelope: f.Envelope}); e == nil {
		t.Fatal("failed import retained previous identity")
	}
	if _, e = b.run(input{Op: "import", Private: string(f.Private)}); e != nil {
		t.Fatal(e)
	}
	if _, e = b.run(input{Op: "lock"}); e != nil {
		t.Fatal(e)
	}
	if _, e = b.run(input{Op: "decrypt", Body: f.Body, Envelope: f.Envelope}); e == nil {
		t.Fatal("lock retained identity")
	}
}

func TestUnsignedPublicationCannotCarrySignature(t *testing.T) {
	b := &bridge{}
	if _, e := b.run(input{Op: "verify-publication", Provenance: "unsigned-account"}); e == nil {
		t.Fatal("unscoped unsigned entry accepted")
	}
	if _, e := b.run(input{Op: "verify-publication", Provenance: "unsigned-account", Publication: json.RawMessage(`{"manifest":"bad"}`)}); e == nil {
		t.Fatal("unsigned signature accepted")
	}
	if _, e := b.run(input{Op: "verify-publication", Provenance: "signed-device"}); e == nil {
		t.Fatal("missing signature accepted")
	}
}

func TestBridgeVerifiesPublicationAndNativeDecryptsAccountUpload(t *testing.T) {
	raw, e := os.ReadFile("../../internal/cryptobox/testdata/interop.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Private  []byte
		Envelope []byte
		Body     protocol.Body
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	signer, e := ssh.ParsePrivateKey(f.Private)
	if e != nil {
		t.Fatal(e)
	}
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	public := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	event := trust.Event{Version: 1, Instance: f.Body.Instance, Account: "account", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: public, Signer: fp}
	if e = trust.SignEvent(&event, signer); e != nil {
		t.Fatal(e)
	}
	r := trust.Roster{Account: "account", Instance: f.Body.Instance, Epoch: 1, Revision: 1, Root: fp, Head: trust.EventHash(event), Events: []trust.Event{event}, Devices: []trust.Device{{Fingerprint: fp, PublicKey: public, State: "active", Epoch: 1}}}
	pin := trust.Pin{Root: fp, Epoch: 1}
	b := &bridge{}
	uploaded, e := b.run(input{Op: "encrypt", Roster: r, Pin: pin, Text: "browser to native\n原样\n"})
	if e != nil {
		t.Fatal(e)
	}
	upload := uploaded.(map[string]any)
	body := upload["body"].(protocol.Body)
	envelope := upload["envelopes"].(map[string][]byte)[fp]
	text, e := cryptobox.Decrypt(body, envelope, f.Private, nil)
	if e != nil || string(text) != "browser to native\n原样\n" {
		t.Fatalf("native open: %q %v", text, e)
	}
	bodyBytes, _ := json.Marshal(body)
	m := trust.PublicationManifest{Version: 1, Instance: body.Instance, Account: r.Account, Epoch: 1, RosterRevision: 1, ID: body.ID, BodyDigest: trust.Digest(bodyBytes), Recipients: []string{fp}, EnvelopeDigests: map[string]string{fp: trust.Digest(envelope)}}
	manifest, _ := json.Marshal(m)
	sig, e := trust.SignRequest(signer, protocol.Request{Version: 1, Instance: body.Instance, Account: r.Account, Challenge: "publication", Method: "POST", Path: "/api/v1/entries", BodyDigest: trust.Digest(manifest)})
	if e != nil {
		t.Fatal(e)
	}
	proof, _ := json.Marshal(trust.Publication{Manifest: manifest, Signature: sig, Fingerprint: fp})
	in := input{Op: "verify-publication", Body: body, Roster: r, Pin: pin, Epoch: 1, RosterRevision: 1, Provenance: "signed-device", Publication: proof}
	if _, e = b.run(in); e != nil {
		t.Fatal(e)
	}
	in.Body.ID = "swapped"
	if _, e = b.run(in); e == nil {
		t.Fatal("swapped signed body accepted")
	}
	in.Body = body
	sig[0] ^= 1
	proof, _ = json.Marshal(trust.Publication{Manifest: manifest, Signature: sig, Fingerprint: fp})
	in.Publication = proof
	if _, e = b.run(in); e == nil {
		t.Fatal("invalid signature accepted")
	}
}

func TestBridgeHistoricalGrantProofBindsTargetAndBody(t *testing.T) {
	raw, e := os.ReadFile("../../internal/cryptobox/testdata/interop.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Private  []byte
		Envelope []byte
		Body     protocol.Body
	}
	json.Unmarshal(raw, &f)
	signer, e := ssh.ParsePrivateKey(f.Private)
	if e != nil {
		t.Fatal(e)
	}
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	public := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	event := trust.Event{Version: 1, Instance: f.Body.Instance, Account: "account", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: public, Signer: fp}
	trust.SignEvent(&event, signer)
	r := trust.Roster{Account: "account", Instance: f.Body.Instance, Epoch: 1, Revision: 1, Root: fp, Head: trust.EventHash(event), Events: []trust.Event{event}, Devices: []trust.Device{{Fingerprint: fp, PublicKey: public, State: "active", Epoch: 1}}}
	pin := trust.Pin{Root: fp, Epoch: 1}
	b := &bridge{}
	b.run(input{Op: "import", Private: string(f.Private)})
	value, e := b.run(input{Op: "grant", Body: f.Body, Envelope: f.Envelope, PublicKey: public, Fingerprint: fp, Roster: r, Pin: pin})
	if e != nil {
		t.Fatal(e)
	}
	grant := value.(map[string]any)
	proof := grant["proof"].(trust.GrantProof)
	envelope := grant["envelope"].([]byte)
	m, e := trust.VerifyGrant(signer.PublicKey(), proof)
	if e != nil || m.Fingerprint != fp || m.ID != f.Body.ID || m.EnvelopeDigest != trust.Digest(envelope) {
		t.Fatal("incorrect grant binding", e)
	}
	in := input{Op: "verify-publication", Body: f.Body, Envelope: envelope, Fingerprint: fp, Roster: r, Pin: pin, Epoch: 1, RosterRevision: 1, Provenance: "unsigned-account", GrantProofs: map[string]trust.GrantProof{fp: proof}}
	if _, e = b.run(in); e != nil {
		t.Fatal(e)
	}
	in.Body.ID = "swapped"
	if _, e = b.run(in); e == nil {
		t.Fatal("swapped grant body accepted")
	}
	in.Body = f.Body
	_, futurePrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	futureSigner, _ := ssh.NewSignerFromKey(futurePrivate)
	futureFP := ssh.FingerprintSHA256(futureSigner.PublicKey())
	futurePublic := string(ssh.MarshalAuthorizedKey(futureSigner.PublicKey()))
	addition := trust.Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: 2, Previous: r.Head, Action: "add", Fingerprint: futureFP, PublicKey: futurePublic, Signer: fp}
	trust.SignEvent(&addition, signer)
	r.Revision = 2
	r.Head = trust.EventHash(addition)
	r.Events = append(r.Events, addition)
	r.Devices = append(r.Devices, trust.Device{Fingerprint: futureFP, PublicKey: futurePublic, State: "active", Epoch: 1})
	m.Signer = futureFP
	m.RosterRevision = 1
	futureProof, err := trust.SignGrant(futureSigner, m)
	if err != nil {
		t.Fatal(err)
	}
	in.Roster = r
	in.RosterRevision = 2
	if _, e = b.run(in); e == nil {
		t.Fatal("grant backdated before entry revision accepted")
	}
	in.RosterRevision = 1
	in.GrantProofs = map[string]trust.GrantProof{fp: futureProof}
	if _, e = b.run(in); e == nil {
		t.Fatal("future signer backdated grant accepted")
	}

}

func TestAccountPublicKeyAndHistoricalAdmission(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	public := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	b := &bridge{}
	value, e := b.run(input{Op: "public-key", PublicKey: public})
	if e != nil || value.(map[string]string)["fingerprint"] != fp {
		t.Fatal("public-only parse", value, e)
	}
	r := trust.Roster{Authority: "account", Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 2}
	event := trust.Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: 2, Action: "account-add", Fingerprint: fp, PublicKey: public}
	r.Events = []trust.Event{event}
	r.Head = trust.EventHash(event)
	r.Devices = []trust.Device{{Fingerprint: fp, PublicKey: public, State: "active", Epoch: 1}}
	v := input{Op: "verify-publication", Body: protocol.Body{Instance: r.Instance, ID: "old"}, Epoch: 1, RosterRevision: 1, Roster: r, Provenance: "unsigned-account", Fingerprint: fp, Envelope: []byte("forged")}
	if _, e = b.run(v); e == nil {
		t.Fatal("unsigned historical envelope accepted without grant")
	}
	v.RosterRevision = 2
	if _, e = b.run(v); e != nil {
		t.Fatal("original recipient rejected", e)
	}
	v.RosterRevision = 3
	if _, e = b.run(v); e == nil {
		t.Fatal("future revision accepted")
	}
}
