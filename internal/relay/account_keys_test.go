package relay

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/store"
	"kyrinbox/internal/trust"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestBrowserAddsActivePublicKeysWithoutTerminalSetup(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	account, _ := s.IdentityAccount("fixture", "owner")
	token, csrf, _ := s.NewCredential(account, true, time.Now())
	cli, _, _ := s.NewCredential(account, false, time.Now())
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	call := func(method, path string, payload any, auth, csrfToken string, cookie bool) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest(method, "https://box.test"+path, bytes.NewReader(raw))
		if cookie {
			r.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: auth})
		} else if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		r.Header.Set("X-CSRF-Token", csrfToken)
		r.Header.Set("Origin", "https://box.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	public := func() string {
		_, key, _ := ed25519.GenerateKey(rand.Reader)
		signer, _ := ssh.NewSignerFromKey(key)
		return string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	}
	first, second := public(), public()
	for _, p := range []string{first, second} {
		w := call("POST", "/api/v1/devices", map[string]string{"name": "terminal", "public_key": p}, token, csrf, true)
		if w.Code != 201 {
			t.Fatalf("browser public-key registration: %d %s", w.Code, w.Body.String())
		}
	}
	w := call("GET", "/api/v1/devices", nil, token, "", true)
	var r trust.Roster
	if json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Devices) != 2 || r.Revision != 2 {
		t.Fatalf("roster: %s", w.Body.String())
	}
	var shape map[string]any
	json.Unmarshal(w.Body.Bytes(), &shape)
	if shape["authority"] != "account" {
		t.Fatal("missing explicit account-managed authority")
	}
	if err := trust.VerifyRoster(r, trust.Pin{}); err != nil {
		t.Fatal("new account roster requires terminal confirmation", err)
	}
	for _, d := range r.Devices {
		if d.State != "active" {
			t.Fatal("registered public key not immediately active")
		}
	}
	for _, auth := range []string{cli, token} {
		w = call("POST", "/api/v1/devices", map[string]string{"name": "forbidden", "public_key": public()}, auth, csrf, false)
		if w.Code != 403 {
			t.Fatalf("bearer registration permitted: %d", w.Code)
		}
	}
	w = call("POST", "/api/v1/devices", map[string]string{"public_key": public()}, token, "", true)
	if w.Code != 403 {
		t.Fatal("registration bypasses CSRF", w.Code)
	}
	w = call("POST", "/api/v1/devices", map[string]string{"public_key": first}, token, csrf, true)
	if w.Code != 409 {
		t.Fatal("duplicate key admitted", w.Code)
	}
	for _, invalid := range []string{"-----BEGIN OPENSSH PRIVATE KEY-----\nprivate-material", first + second, "no-key", "command=\"echo test\" " + first} {
		w = call("POST", "/api/v1/devices", map[string]string{"public_key": invalid}, token, csrf, true)
		if w.Code != 400 {
			t.Fatal("invalid/private/multiple key admitted", w.Code)
		}
	}
	fp := r.Devices[0].Fingerprint
	w = call("DELETE", "/api/v1/devices/"+url.PathEscape(fp), nil, token, csrf, true)
	if w.Code != 204 {
		t.Fatal("web revocation", w.Code)
	}
	w = call("POST", "/api/v1/devices", map[string]string{"public_key": r.Devices[0].PublicKey}, token, csrf, true)
	if w.Code != 409 {
		t.Fatal("revoked fingerprint revived", w.Code)
	}
}

func TestKeyLoginHTTPAndCredentialCapabilities(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("test", "key-login")
	now := time.Now()
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	if err := s.AddAccountDevice(a, "https://box.test", pub, "one"); err != nil {
		t.Fatal(err)
	}
	h := HandlerWithConfig(s, Config{Origin: "https://box.test", Now: func() time.Time { return now }})
	call := func(path string, payload any, token string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest("POST", "https://box.test"+path, bytes.NewReader(raw))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := call("/api/v1/key-login/start", map[string]string{"fingerprint": fp}, "")
	if w.Code != 201 {
		t.Fatal("start", w.Code, w.Body.String())
	}
	var request protocol.Request
	if json.Unmarshal(w.Body.Bytes(), &request) != nil {
		t.Fatal("challenge decode")
	}
	sig, _ := trust.SignRequest(signer, request)
	w = call("/api/v1/key-login/finish", map[string]any{"fingerprint": fp, "request": request, "signature": sig}, "")
	if w.Code != 200 {
		t.Fatal("finish", w.Code, w.Body.String())
	}
	var result map[string]string
	json.Unmarshal(w.Body.Bytes(), &result)
	token := result["credential"]
	if token == "" || result["account"] != a {
		t.Fatal("credential missing")
	}
	for _, path := range []string{"/api/v1/devices", "/api/v1/devices/reset", "/api/v1/devices/" + fp + "/approve", "/api/v1/login/approve"} {
		w = call(path, map[string]string{}, token)
		if w.Code != 403 {
			t.Fatal("key credential management allowed", path, w.Code)
		}
	}
	w = call("/api/v1/entries", store.Publication{Provenance: "unsigned-account"}, token)
	if w.Code != 403 {
		t.Fatal("key credential unsigned publishing allowed", w.Code)
	}
	_, otherPrivate, _ := ed25519.GenerateKey(rand.Reader)
	otherSigner, _ := ssh.NewSignerFromKey(otherPrivate)
	otherPublic := string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey()))
	otherFP := ssh.FingerprintSHA256(otherSigner.PublicKey())
	if err := s.AddAccountDevice(a, "https://box.test", otherPublic, "other"); err != nil {
		t.Fatal(err)
	}
	challenge, _ := s.NewChallenge(a, "https://box.test", "GET", "/api/v1/entries/unavailable", trust.Digest(nil), now)
	otherSignature, _ := trust.SignRequest(otherSigner, challenge)
	req := httptest.NewRequest("GET", "https://box.test/api/v1/entries/unavailable", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Kyrin-Fingerprint", otherFP)
	req.Header.Set("X-Kyrin-Challenge", challenge.Challenge)
	req.Header.Set("X-Kyrin-Signature", base64.StdEncoding.EncodeToString(otherSignature))
	response := httptest.NewRecorder()
	h.ServeHTTP(response, req)
	if response.Code != 403 {
		t.Fatal("key credential signed as another key", response.Code)
	}
	s.RevokeDevice(a, fp)
	w = call("/api/v1/device-challenges", map[string]string{"method": "GET", "path": "/api/v1/entries/test", "body_digest": trust.Digest(nil)}, token)
	if w.Code != 401 {
		t.Fatal("revoked key credential remained valid", w.Code)
	}
}

func TestAccountAdmissionQuotaIsolationAndMutationCapabilities(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	s.SetLimits(1<<20, 1<<24, 1)
	a, _ := s.IdentityAccount("test", "owner-a")
	b, _ := s.IdentityAccount("test", "owner-b")
	now := time.Now()
	token, csrf, _ := s.NewCredential(a, true, now)
	legacy, _, _ := s.NewCredential(a, false, now)
	other, otherCSRF, _ := s.NewCredential(b, true, now)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	_, priv2, _ := ed25519.GenerateKey(rand.Reader)
	s2, _ := ssh.NewSignerFromKey(priv2)
	pub2 := string(ssh.MarshalAuthorizedKey(s2.PublicKey()))
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	call := func(method, path string, payload any, credential, csrfToken string, cookie bool) int {
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest(method, "https://box.test"+path, bytes.NewReader(raw))
		if cookie {
			r.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: credential})
		} else if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		r.Header.Set("X-CSRF-Token", csrfToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	add := map[string]string{"public_key": pub, "name": "first"}
	if got := call("POST", "/api/v1/devices", add, "", "", false); got != 401 {
		t.Fatal("anonymous admission", got)
	}
	if got := call("POST", "/api/v1/devices", add, token, csrf, true); got != 201 {
		t.Fatal("first admission", got)
	}
	if got := call("POST", "/api/v1/devices", map[string]string{"public_key": pub2}, token, csrf, true); got != 507 {
		t.Fatal("admission quota", got)
	}
	if got := call("POST", "/api/v1/devices", add, other, otherCSRF, true); got != 201 {
		t.Fatal("per-account key isolation", got)
	}
	for _, credential := range []string{token, legacy} {
		for _, method := range []string{"PATCH", "DELETE"} {
			if got := call(method, "/api/v1/devices/"+url.PathEscape(fp), map[string]string{"name": "forbidden"}, credential, csrf, false); got != 403 {
				t.Fatal("bearer management", method, got)
			}
		}
		if got := call("POST", "/api/v1/devices/reset", map[string]bool{"confirm": true}, credential, csrf, false); got != 403 {
			t.Fatal("bearer reset", got)
		}
	}
	for _, method := range []string{"PATCH", "DELETE"} {
		if got := call(method, "/api/v1/devices/"+url.PathEscape(fp), map[string]string{"name": "missing csrf"}, token, "", true); got != 403 {
			t.Fatal("management CSRF", method, got)
		}
	}
	// A legacy pending row remains pending after the new API admits a different key.
	s.SetLimits(1<<20, 1<<24, 3)
	if err := s.RegisterDevice(a, pub2, "legacy pending", false, nil); err == nil {
		t.Fatal("rootless account unexpectedly allowed legacy construction")
	}
}
