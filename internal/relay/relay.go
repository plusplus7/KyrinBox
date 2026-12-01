// Package relay provides ciphertext-only anonymous share endpoints. Account and
// inbox endpoints must be added before this is a complete KyrinBox service.
package relay

import (
	"encoding/json"
	"io"
	"kyrinbox/internal/store"
	"net"
	"net/http"
	"strings"
	"time"
)

func anonymousHandler(s *store.Store, now func() time.Time) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/shares", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			ID         string `json:"id"`
			Ciphertext []byte `json:"ciphertext"`
			ClaimHash  []byte `json:"claim_hash"`
			DeleteHash []byte `json:"delete_hash"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&v); err != nil {
			http.Error(w, "invalid upload", 400)
			return
		}
		var extra any
		if err := dec.Decode(&extra); err != io.EOF {
			http.Error(w, "invalid upload", 400)
			return
		}
		if len(v.ClaimHash) != 32 || len(v.DeleteHash) != 32 {
			http.Error(w, "invalid verifier", 400)
			return
		}
		source, _, _ := net.SplitHostPort(r.RemoteAddr)
		if source == "" {
			source = r.RemoteAddr
		}
		if err := s.CreateVerifiedShareForSource(v.ID, v.Ciphertext, v.ClaimHash, v.DeleteHash, source, now()); err != nil {
			reject(w, err, 400)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("POST /api/v1/shares/{id}/claim", func(w http.ResponseWriter, r *http.Request) {
		credential, ok := bearer(r)
		if !ok {
			http.Error(w, "unavailable", 404)
			return
		}
		body, err := s.Claim(r.PathValue("id"), []byte(credential), now())
		if err != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(body)
	})
	mux.HandleFunc("DELETE /api/v1/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		credential, ok := bearer(r)
		if !ok || s.DeleteShare(r.PathValue("id"), []byte(credential)) != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.WriteHeader(204)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if len(r.URL.RawQuery) > 0 {
			http.Error(w, "query parameters unsupported", 400)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func bearer(r *http.Request) (string, bool) {
	v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return v, ok && len(v) > 0 && len(v) <= 512 && !strings.ContainsAny(v, " \r\n")
}
