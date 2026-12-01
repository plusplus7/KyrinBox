package client

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHeadlessLoginReturnsOnlyInitiatingCredential(t *testing.T) {
	var startSecret string
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/login/start":
			startSecret = "poll-only"
			json.NewEncoder(w).Encode(LoginChallenge{ID: "id", PollSecret: startSecret, ApprovalCode: "ABCD", ExpiresAt: time.Now().Add(time.Minute), VerificationURI: "https://example.com/approve"})
		case "/api/v1/login/poll":
			var v struct {
				ID         string `json:"id"`
				PollSecret string `json:"poll_secret"`
			}
			json.NewDecoder(r.Body).Decode(&v)
			if v.ID != "id" || v.PollSecret != startSecret {
				t.Error("wrong poll binding")
			}
			calls++
			if calls == 1 {
				w.WriteHeader(202)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"credential": "instance-scoped", "account": "account"})
		}
	}))
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	login, err := c.StartLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	pending, err := c.PollLogin(context.Background(), login)
	if err != nil || !pending || c.Credential != "" {
		t.Fatalf("pending login: %v", err)
	}
	pending, err = c.PollLogin(context.Background(), login)
	if err != nil || pending || c.Credential != "instance-scoped" || c.Account != "account" {
		t.Fatalf("login failed: %v", err)
	}
}
func TestPossessionProofIsBoundToExactRequestAndRejectsSubstitution(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	encoded, _ := ssh.MarshalPrivateKey(private, "")
	key, err := UnlockKey(pem.EncodeToMemory(encoded), nil)
	if err != nil {
		t.Fatal(err)
	}
	var instance string
	tamper := false
	validated := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/device-challenges" {
			var v struct {
				Method     string `json:"method"`
				Path       string `json:"path"`
				BodyDigest string `json:"body_digest"`
			}
			json.NewDecoder(r.Body).Decode(&v)
			request := protocol.Request{Version: 1, Instance: instance, Account: "a", Challenge: "fresh", Method: v.Method, Path: v.Path, BodyDigest: v.BodyDigest}
			if tamper {
				request.Account = "other"
			}
			json.NewEncoder(w).Encode(request)
			return
		}
		if r.Header.Get("X-Kyrin-Fingerprint") != key.Fingerprint || r.Header.Get("X-Kyrin-Challenge") != "fresh" {
			t.Error("proof missing")
		}
		validated = true
		w.WriteHeader(204)
	}))
	defer server.Close()
	instance = server.URL
	c, _ := New(server.URL, server.Client())
	c.Account = "a"
	c.Credential = "credential"
	if _, _, err := c.signedRequest(context.Background(), key, "POST", "/api/v1/devices", []byte(`{"public_key":"test"}`)); err != nil || !validated {
		t.Fatal(err)
	}
	tamper = true
	validated = false
	if _, _, err = c.signedRequest(context.Background(), key, "POST", "/api/v1/devices", nil); err == nil || validated {
		t.Fatal("signed substituted account challenge")
	}
}
func TestClientRejectsUnpinnedInjectedOrRolledBackRoster(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	var roster trust.Roster
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(roster) }))
	defer server.Close()
	event := trust.Event{Version: 1, Instance: server.URL, Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	trust.SignEvent(&event, signer)
	roster = trust.Roster{Account: "a", Instance: server.URL, Epoch: 1, Revision: 1, Root: fp, Head: trust.EventHash(event), Devices: []trust.Device{{Fingerprint: fp, PublicKey: pub, State: "active", Epoch: 1}}, Events: []trust.Event{event}}
	c, _ := New(server.URL, server.Client())
	c.Account = "a"
	cfg := Config{}
	if _, err := c.VerifiedRoster(context.Background(), &cfg); err == nil {
		t.Fatal("server-only trust root accepted")
	}
	cfg.Pin = trust.Pin{Root: fp, Epoch: 1}
	if _, err := c.VerifiedRoster(context.Background(), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Pin.Revision = 2
	if _, err := c.VerifiedRoster(context.Background(), &cfg); err == nil {
		t.Fatal("rollback accepted")
	}
	cfg.Pin.Revision = 1
	roster.Devices[0].PublicKey = "ssh-ed25519 invalid"
	if _, err := c.VerifiedRoster(context.Background(), &cfg); err == nil {
		t.Fatal("injected key accepted")
	}
}
func TestClientPersistsObservedRevocation(t *testing.T) {
	key := fixtureKey(t, false)
	var roster trust.Roster
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(roster) }))
	defer server.Close()
	event := trust.Event{Version: 1, Instance: server.URL, Account: "a", Epoch: 1, Revision: 1, Action: "root", Fingerprint: key.Fingerprint, PublicKey: key.Public, Signer: key.Fingerprint}
	trust.SignEvent(&event, key.Signer)
	roster = trust.Roster{Account: "a", Instance: server.URL, Epoch: 1, Revision: 1, Root: key.Fingerprint, Head: trust.EventHash(event), Events: []trust.Event{event}, Devices: []trust.Device{{Fingerprint: key.Fingerprint, PublicKey: key.Public, State: "active", Epoch: 1}}}
	c, _ := New(server.URL, server.Client())
	c.Account = "a"
	cfg := Config{Pin: trust.Pin{Root: key.Fingerprint, Epoch: 1}}
	if _, e := c.VerifiedRoster(context.Background(), &cfg); e != nil {
		t.Fatal(e)
	}
	if cfg.Pin.StateDigest == "" {
		t.Fatal("administrative state not pinned")
	}
	if e := c.RevokeDevice(context.Background(), key.Fingerprint, &cfg); e != nil {
		t.Fatal(e)
	}
	if _, e := c.VerifiedRoster(context.Background(), &cfg); e == nil {
		t.Fatal("successful revocation intent was forgotten")
	}
	roster.Revision = 2
	roster.Devices[0].State = "revoked"
	if _, e := c.VerifiedRoster(context.Background(), &cfg); e != nil {
		t.Fatal(e)
	}
	if len(cfg.Pin.Revoked) != 1 {
		t.Fatal("revocation not remembered")
	}
	roster.Devices[0].State = "active"
	if _, e := c.VerifiedRoster(context.Background(), &cfg); e == nil {
		t.Fatal("observed revocation silently rolled back")
	}
}
