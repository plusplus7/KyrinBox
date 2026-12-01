package client

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fixtureKey(t *testing.T, rsaKey bool) *Key {
	t.Helper()
	var raw any
	if rsaKey {
		k, e := rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			t.Fatal(e)
		}
		raw = k
	} else {
		_, k, _ := ed25519.GenerateKey(rand.Reader)
		raw = k
	}
	block, err := ssh.MarshalPrivateKey(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	key, err := UnlockKey(pem.EncodeToMemory(block), nil)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// Removing signature/binding validation would release plaintext from a forged signed publication.
func TestReceiveVerifiesPublicationAndBodyBeforeOutput(t *testing.T) {
	key := fixtureKey(t, false)
	var entry Entry
	var roster trust.Roster
	var instance string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/devices":
			json.NewEncoder(w).Encode(roster)
		case "/api/v1/device-challenges":
			var v struct {
				Method     string `json:"method"`
				Path       string `json:"path"`
				BodyDigest string `json:"body_digest"`
			}
			json.NewDecoder(r.Body).Decode(&v)
			json.NewEncoder(w).Encode(protocol.Request{Version: 1, Instance: instance, Account: "a", Challenge: "fresh", Method: v.Method, Path: v.Path, BodyDigest: v.BodyDigest})
		default:
			json.NewEncoder(w).Encode(entry)
		}
	}))
	defer server.Close()
	instance = server.URL
	root := trust.Event{Version: 1, Instance: instance, Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: key.Fingerprint, PublicKey: key.Public, Signer: key.Fingerprint}
	trust.SignEvent(&root, key.Signer)
	roster = trust.Roster{Account: "a", Instance: instance, Epoch: 1, Revision: 1, Root: key.Fingerprint, Head: trust.EventHash(root), Devices: []trust.Device{{Fingerprint: key.Fingerprint, PublicKey: key.Public, State: "active", Epoch: 1}}, Events: []trust.Event{root}}
	c, _ := New(instance, server.Client())
	c.Account = "a"
	c.Credential = "token"
	cfg := Config{Pin: trust.Pin{Root: key.Fingerprint, Epoch: 1}}
	built, err := c.BuildPublication(key, roster, []byte("secret\n"))
	if err != nil {
		t.Fatal(err)
	}
	entry = Entry{Body: built.Body, Epoch: built.Epoch, RosterRevision: built.RosterRevision, Envelopes: built.Envelopes, Provenance: built.Provenance, Publication: built.Publication}
	text, err := c.Receive(context.Background(), &cfg, key, entry.Body.ID)
	if err != nil || string(text) != "secret\n" {
		t.Fatalf("%q %v", text, err)
	}
	var publication trust.Publication
	json.Unmarshal(entry.Publication, &publication)
	publication.Signature[0] ^= 1
	entry.Publication, _ = json.Marshal(publication)
	if text, err = c.Receive(context.Background(), &cfg, key, entry.Body.ID); err == nil || len(text) > 0 {
		t.Fatal("forged sender signature released text")
	}
	entry.Provenance = "unsigned-account"
	entry.Publication = nil
	entry.Body.Ciphertext[0] ^= 1
	if text, err = c.Receive(context.Background(), &cfg, key, entry.Body.ID); err == nil || len(text) > 0 {
		t.Fatal("unauthenticated text released")
	}
}
func TestRejectFutureSignerAndUnknownProvenance(t *testing.T) {
	old := fixtureKey(t, false)
	future := fixtureKey(t, false)
	r := trust.Roster{Account: "a", Instance: "https://box.test", Epoch: 1, Revision: 1, Devices: []trust.Device{{Fingerprint: old.Fingerprint, PublicKey: old.Public, State: "active", Epoch: 1}}, Events: []trust.Event{{Fingerprint: old.Fingerprint, PublicKey: old.Public, Epoch: 1, Revision: 1}, {Fingerprint: future.Fingerprint, PublicKey: future.Public, Epoch: 1, Revision: 2}}}
	c, _ := New(r.Instance, nil)
	c.Account = "a"
	forged, e := c.BuildPublication(future, r, []byte("forged history"))
	if e != nil {
		t.Fatal(e)
	}
	if e = c.verifyPublication(forged, r, old.Fingerprint); e == nil {
		t.Fatal("future signer authenticated historical publication")
	}
	valid, e := c.BuildPublication(old, r, []byte("real"))
	if e != nil {
		t.Fatal(e)
	}
	valid.Provenance = "unknown"
	if e = c.verifyPublication(valid, r, old.Fingerprint); e == nil {
		t.Fatal("unknown provenance accepted")
	}
}

func TestUnsignedHistoryRequiresAdmissionOrSignedGrant(t *testing.T) {
	old := fixtureKey(t, false)
	newKey := fixtureKey(t, false)
	r := trust.Roster{Authority: "account", Instance: "https://box.test", Account: "a", Epoch: 1, Revision: 2}
	for i, k := range []*Key{old, newKey} {
		event := trust.Event{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, Revision: int64(i + 1), Previous: r.Head, Action: "account-add", Fingerprint: k.Fingerprint, PublicKey: k.Public}
		r.Head = trust.EventHash(event)
		r.Events = append(r.Events, event)
		r.Devices = append(r.Devices, trust.Device{Fingerprint: k.Fingerprint, PublicKey: k.Public, State: "active", Epoch: 1})
	}
	c, _ := New(r.Instance, nil)
	c.Account = r.Account
	e := Entry{Body: protocol.Body{Version: 1, Instance: r.Instance, ID: "entry"}, Epoch: 1, RosterRevision: 1, Provenance: "unsigned-account", Envelopes: map[string][]byte{newKey.Fingerprint: []byte("envelope")}}
	if c.verifyGrant(e, r, newKey.Fingerprint) == nil {
		t.Fatal("unsigned historical envelope accepted without grant")
	}
	raw, _ := json.Marshal(e.Body)
	proof, err := trust.SignGrant(old.Signer, trust.GrantManifest{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, RosterRevision: 2, ID: e.Body.ID, BodyDigest: trust.Digest(raw), Fingerprint: newKey.Fingerprint, EnvelopeDigest: trust.Digest(e.Envelopes[newKey.Fingerprint]), Signer: old.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	e.GrantProofs = map[string]trust.GrantProof{newKey.Fingerprint: proof}
	if err = c.verifyGrant(e, r, newKey.Fingerprint); err != nil {
		t.Fatal("valid historical grant", err)
	}
	e.Epoch = 2
	if c.verifyGrant(e, r, newKey.Fingerprint) == nil {
		t.Fatal("grant bridged epoch")
	}
	e.Epoch = 1
	e.RosterRevision = 2
	e.Envelopes[old.Fingerprint] = []byte("original")
	backdated, _ := trust.SignGrant(old.Signer, trust.GrantManifest{Version: 1, Instance: r.Instance, Account: r.Account, Epoch: 1, RosterRevision: 1, ID: e.Body.ID, BodyDigest: trust.Digest(raw), Fingerprint: old.Fingerprint, EnvelopeDigest: trust.Digest(e.Envelopes[old.Fingerprint]), Signer: old.Fingerprint})
	e.GrantProofs = map[string]trust.GrantProof{old.Fingerprint: backdated}
	if c.verifyGrant(e, r, old.Fingerprint) == nil {
		t.Fatal("grant predates entry publication")
	}
}
