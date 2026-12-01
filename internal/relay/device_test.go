package relay

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/store"
	"kyrinbox/internal/trust"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLegacySSHRegistrationCannotBypassWebAdmission(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	b, _ := s.IdentityAccount("g", "b")
	now := time.Now()
	token, _, _ := s.NewCredential(a, false, now)
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	event := trust.Event{Version: 1, Instance: "https://box.test", Account: a, Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
	trust.SignEvent(&event, signer)
	body, _ := json.Marshal(map[string]any{"public_key": pub, "name": "first", "bootstrap": true, "event": event})
	h := HandlerWithConfig(s, Config{Origin: "https://box.test", Now: func() time.Time { return now }})
	for _, tc := range []struct {
		name, account, instance string
		age                     time.Duration
		ok                      bool
	}{{"wrong-account", b, "https://box.test", 0, false}, {"wrong-instance", a, "https://other.test", 0, false}, {"expired", a, "https://box.test", -2 * time.Minute, false}, {"valid-possession-still-forbidden", a, "https://box.test", 0, false}} {
		t.Run(tc.name, func(t *testing.T) {
			q, _ := s.NewChallenge(tc.account, tc.instance, "POST", "/api/v1/devices", trust.Digest(body), now.Add(tc.age))
			sig, _ := trust.SignRequest(signer, q)
			request := func() *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", "https://box.test/api/v1/devices", bytes.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+token)
				r.Header.Set("X-Kyrin-Fingerprint", fp)
				r.Header.Set("X-Kyrin-Challenge", q.Challenge)
				r.Header.Set("X-Kyrin-Signature", base64.StdEncoding.EncodeToString(sig))
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			w := request()
			if tc.ok {
				if w.Code != 201 {
					t.Fatal(w.Code, w.Body.String())
				}
				if request().Code != 403 {
					t.Fatal("proof replay")
				}
			} else if w.Code != 403 {
				t.Fatal("bad scope", w.Code)
			}
		})
	}
	q, _ := s.NewChallenge(a, "https://box.test", "POST", "/api/v1/devices", trust.Digest(body), now)
	sig, _ := trust.SignRequest(signer, q)
	r := httptest.NewRequest("POST", "https://box.test/api/v1/devices", bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Kyrin-Fingerprint", fp)
	r.Header.Set("X-Kyrin-Challenge", q.Challenge)
	r.Header.Set("X-Kyrin-Signature", base64.StdEncoding.EncodeToString(sig))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("legacy registration accepted", w.Code)
	}
}
