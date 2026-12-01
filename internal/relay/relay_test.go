package relay

import (
	"bytes"
	"encoding/json"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestExplicitPOSTClaimOnly(t *testing.T) {
	s, e := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Now()
	if e = s.CreateShare("id", []byte("cipher"), []byte("credential"), []byte("delete"), now); e != nil {
		t.Fatal(e)
	}
	h := Handler(s)
	for _, method := range []string{"GET", "HEAD"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/shares/id/claim", nil))
		if w.Code == 200 {
			t.Fatal("preview consumed")
		}
	}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/v1/shares/id/claim", nil)
		r.Header.Set("Authorization", "Bearer credential")
		h.ServeHTTP(w, r)
		want := 200
		if i > 0 {
			want = 404
		}
		if w.Code != want {
			t.Fatalf("claim %d status %d", i, w.Code)
		}
	}
}
func TestCreateRejectsSecretFieldsAndOversize(t *testing.T) {
	s, _ := store.Open(filepath.Join(t.TempDir(), "s.db"))
	defer s.Close()
	h := Handler(s)
	for _, body := range [][]byte{[]byte(`{"plaintext":"secret"}`), bytes.Repeat([]byte("x"), 11<<20)} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/shares", bytes.NewReader(body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatal("invalid upload accepted")
		}
	}
	bodyJSON, _ := json.Marshal(map[string]any{"version": 1, "instance": "https://localhost", "id": "valid", "nonce": make([]byte, 12), "ciphertext": make([]byte, 16)})
	v := map[string]any{"id": "valid", "ciphertext": bodyJSON, "claim_hash": make([]byte, 32), "delete_hash": make([]byte, 32)}
	raw, _ := json.Marshal(v)
	r := httptest.NewRequest("POST", "/api/v1/shares", bytes.NewReader(raw))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestShareBodyBindingAndTextLimit(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	s.SetTextLimit(4)
	h := HandlerWithConfig(s, Config{Origin: "https://box.test"})
	for _, v := range []map[string]any{{"version": 1, "instance": "https://evil.test", "id": "id", "nonce": make([]byte, 12), "ciphertext": make([]byte, 20)}, {"version": 1, "instance": "https://box.test", "id": "id", "nonce": make([]byte, 12), "ciphertext": make([]byte, 21)}} {
		raw, _ := json.Marshal(v)
		upload, _ := json.Marshal(map[string]any{"id": "id", "ciphertext": raw, "claim_hash": make([]byte, 32), "delete_hash": make([]byte, 32)})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "https://box.test/api/v1/shares", bytes.NewReader(upload)))
		if w.Code < 400 {
			t.Fatal("invalid body accepted")
		}
	}
}
