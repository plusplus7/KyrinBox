package relay

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccountBoundaryCSRFAndChallenge(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "one")
	token, csrf, _ := s.NewCredential(a, true, time.Now())
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	request := func(method, path, body, auth, csrfToken string, cookie bool) int {
		r := httptest.NewRequest(method, "https://box.test"+path, strings.NewReader(body))
		if cookie {
			r.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: auth})
		} else if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		r.Header.Set("X-CSRF-Token", csrfToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if request("GET", "/api/v1/devices", "", "", "", false) != 401 {
		t.Fatal("anonymous pairing")
	}
	if request("POST", "/api/v1/devices/reset", `{"confirm":true}`, token, "", true) != 403 {
		t.Fatal("CSRF")
	}
	if request("POST", "/api/v1/devices/reset", `{"confirm":true}`, token, csrf, true) != 204 {
		t.Fatal("valid session mutation")
	}
	if request("GET", "/api/v1/entries/id", "", token, "", true) != 403 {
		t.Fatal("account fetched ciphertext")
	}
}
func TestHeadlessApprovalRequiresBrowser(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "one")
	token, _, _ := s.NewCredential(a, false, time.Now())
	v, _ := s.StartLogin(time.Now())
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	r := httptest.NewRequest("POST", "https://box.test/api/v1/login/approve", strings.NewReader(`{"approval_code":"`+v.ApprovalCode+`"}`))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("headless credential self-approved login", w.Code)
	}
}
func TestExplicitQuotaAndRosterErrorStatuses(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	token, csrf, _ := s.NewCredential(a, true, time.Now())
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	post := func(path string, payload any, credential string) int {
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest("POST", "https://box.test"+path, bytes.NewReader(raw))
		if credential != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: credential})
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	body := protocol.Body{Version: 1, Instance: "https://box.test", ID: "one", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}
	v := store.Publication{Body: body, Epoch: 1, RosterRevision: 99, Envelopes: map[string][]byte{"unknown": []byte("sealed")}, Provenance: "unsigned-account"}
	if code := post("/api/v1/entries", v, token); code != 409 {
		t.Fatal("stale roster", code)
	}
	v.Body.Nonce = nil
	if code := post("/api/v1/entries", v, token); code != 400 {
		t.Fatal("invalid request", code)
	}
	rawBody, _ := json.Marshal(body)
	upload := map[string]any{"id": "one", "ciphertext": rawBody, "claim_hash": make([]byte, 32), "delete_hash": make([]byte, 32)}
	s.SetLimits(1<<20, 1, 100)
	for _, credential := range []string{"", token} {
		if code := post("/api/v1/shares", upload, credential); code != 507 {
			t.Fatal("quota status", code)
		}
	}
}
func TestOwnedSharesRemainCiphertextAndAccountOnlyCannotClaim(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	b, _ := s.IdentityAccount("g", "b")
	owner, _, _ := s.NewCredential(a, false, time.Now())
	other, _, _ := s.NewCredential(b, false, time.Now())
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	request := func(method, path string, body []byte, credential string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://box.test"+path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+credential)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	body, _ := json.Marshal(protocol.Body{Version: 1, Instance: "https://box.test", ID: "owned", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)})
	claim := sha256.Sum256([]byte("claim-secret"))
	deletion := sha256.Sum256([]byte("delete-secret"))
	upload, _ := json.Marshal(map[string]any{"id": "owned", "ciphertext": body, "claim_hash": claim[:], "delete_hash": deletion[:]})
	if w := request("POST", "/api/v1/shares", upload, owner); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	list := request("GET", "/api/v1/shares", nil, owner)
	if list.Code != 200 || !strings.Contains(list.Body.String(), "owned") || strings.Contains(list.Body.String(), "ciphertext") || strings.Contains(list.Body.String(), "hash") {
		t.Fatal("metadata disclosure", list.Body.String())
	}
	if w := request("DELETE", "/api/v1/shares/owned", nil, other); w.Code != 404 {
		t.Fatal("cross-account delete", w.Code)
	}
	if w := request("POST", "/api/v1/shares/owned/claim", nil, owner); w.Code != 404 {
		t.Fatal("account credential claimed without receipt", w.Code)
	}
	if w := request("POST", "/api/v1/shares/owned/claim", nil, "claim-secret"); w.Code != 200 {
		t.Fatal("invalid account claim consumed share", w.Code)
	}
	if w := request("GET", "/api/v1/shares", nil, owner); strings.Contains(w.Body.String(), "owned") {
		t.Fatal("consumed share still listed")
	}
}
