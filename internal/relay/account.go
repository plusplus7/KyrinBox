package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"kyrinbox/internal/auth"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/store"
	"kyrinbox/internal/trust"
	"net/http"
	"sort"
	"strings"
	"time"
)

type Config struct {
	Origin          string
	Providers       map[string]auth.Provider
	QQMarkAvailable bool
	Now             func() time.Time
}
type principalKey struct{}
type credentialKey struct{}
type browserCookieKey struct{}

func Handler(s *store.Store) http.Handler {
	return HandlerWithConfig(s, Config{Origin: "https://localhost"})
}
func HandlerWithConfig(s *store.Store, c Config) http.Handler {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Origin == "" {
		c.Origin = "https://localhost"
	}
	mux := http.NewServeMux()
	anonymous := anonymousHandler(s, c.Now)
	write := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		d.DisallowUnknownFields()
		if d.Decode(v) != nil {
			http.Error(w, "invalid request", 400)
			return false
		}
		var x any
		if d.Decode(&x) != io.EOF {
			http.Error(w, "invalid request", 400)
			return false
		}
		return true
	}
	principal := func(r *http.Request) store.Principal {
		p, _ := r.Context().Value(principalKey{}).(store.Principal)
		return p
	}
	require := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if principal(r).Account == "" {
				http.Error(w, "authentication required", 401)
				return
			}
			next(w, r)
		}
	}
	browserOnly := func(next http.HandlerFunc) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) {
			cookie, _ := r.Context().Value(browserCookieKey{}).(bool)
			if !cookie || !principal(r).Browser {
				http.Error(w, "browser session required", 403)
				return
			}
			next(w, r)
		})
	}
	proof := func(r *http.Request, public string) (string, error) {
		p := principal(r)
		fp := r.Header.Get("X-Kyrin-Fingerprint")
		if p.Kind == "key" && fp != p.Fingerprint {
			return "", errors.New("credential key mismatch")
		}
		if fp == "" {
			return "", errors.New("device proof required")
		}
		if public == "" {
			d, e := s.Device(p.Account, fp)
			if e != nil {
				return "", e
			}
			public = d.PublicKey
		}
		key, e := trust.PublicKey(public)
		if e != nil || ssh.FingerprintSHA256(key) != fp {
			return "", errors.New("wrong fingerprint")
		}
		if r.Body == nil {
			r.Body = http.NoBody
		}
		raw, e := io.ReadAll(io.LimitReader(r.Body, (10<<20)+1))
		if e != nil || len(raw) > 10<<20 {
			return "", errors.New("invalid body")
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		v, e := s.ConsumeChallenge(r.Header.Get("X-Kyrin-Challenge"), p.Account, c.Now())
		if e != nil {
			return "", e
		}
		if v.Instance != c.Origin || v.Method != r.Method || v.Path != r.URL.EscapedPath() && v.Path != r.URL.Path || v.BodyDigest != trust.Digest(raw) {
			return "", errors.New("challenge scope mismatch")
		}
		sig, e := base64.StdEncoding.DecodeString(r.Header.Get("X-Kyrin-Signature"))
		if e != nil {
			return "", e
		}
		if e = trust.VerifyRequest(key, v, sig); e != nil {
			return "", e
		}
		return fp, nil
	}
	mux.HandleFunc("GET /api/v1/session", func(w http.ResponseWriter, r *http.Request) {
		providers := []string{}
		for k := range c.Providers {
			providers = append(providers, k)
		}
		sort.Strings(providers)
		p := principal(r)
		body := map[string]any{"account": p.Account, "csrf_token": p.CSRF, "providers": providers}
		if _, qq := c.Providers["qq"]; qq && c.QQMarkAvailable {
			body["qq_mark_available"] = true
		}
		if p.Profile != nil {
			body["profile"] = p.Profile
		}
		write(w, 200, body)
	})
	mux.HandleFunc("POST /api/v1/logout", require(func(w http.ResponseWriter, r *http.Request) {
		token, _ := r.Context().Value(credentialKey{}).(string)
		s.RevokeCredential(token)
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_session", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/v1/auth/{provider}/start", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("provider")
		p, ok := c.Providers[name]
		if !ok {
			http.Error(w, "provider disabled", 404)
			return
		}
		state, nonce, verifier := store.Secret(), store.Secret(), store.Secret()
		if s.SaveOAuth(state, name, nonce, verifier, c.Now()) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_oauth", Value: state, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600})
		digest := sha256.Sum256([]byte(verifier))
		http.Redirect(w, r, p.AuthorizationURL(state, nonce, base64.RawURLEncoding.EncodeToString(digest[:])), 302)
	})
	mux.HandleFunc("GET /api/v1/auth/{provider}/callback", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("provider")
		fail := func(reason, diagnostic string) {
			if name != "qq" {
				http.Error(w, reason, 400)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>QQ 登录未完成</title><h1>QQ 登录未完成</h1><p>授权已取消、过期或暂时不可用，请返回登录页重试。</p><p>诊断代码：%s</p><a href="/login">返回登录页 / Try again</a></html>`, diagnostic)
		}
		p, ok := c.Providers[name]
		state := r.URL.Query().Get("state")
		cookie, e := r.Cookie("__Host-kyrin_oauth")
		if !ok || r.URL.Query().Get("code") == "" {
			fail("invalid callback", "QQ-CALLBACK")
			return
		}
		if e != nil || state == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
			fail("invalid callback", "QQ-COOKIE")
			return
		}
		nonce, verifier, e := s.ConsumeOAuth(state, name, c.Now())
		if e != nil {
			fail("invalid callback", "QQ-STATE")
			return
		}
		identity, e := p.Identity(r.Context(), r.URL.Query().Get("code"), nonce, verifier)
		if e != nil || identity.Subject == "" {
			fail("provider verification failed", auth.QQDiagnosticCode(e))
			return
		}
		account, e := s.IdentityAccount(name, identity.Subject)
		if e != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		var token string
		if name == "qq" {
			token, _, e = s.NewOAuthCredential(account, "qq", identity.Name, identity.AvatarURL, c.Now())
		} else {
			token, _, e = s.NewCredential(account, true, c.Now())
		}
		if e != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_session", Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 86400})
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_oauth", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		if name == "qq" {
			http.Redirect(w, r, "/welcome", 303)
		} else {
			http.Redirect(w, r, "/", 303)
		}
	})
	mux.HandleFunc("POST /api/v1/key-login/start", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Fingerprint string `json:"fingerprint"`
			Account     string `json:"account"`
		}
		if !decode(w, r, &v) {
			return
		}
		request, e := s.StartKeyLogin(v.Fingerprint, v.Account, c.Origin, c.Now())
		if e != nil {
			if errors.Is(e, store.ErrAmbiguous) {
				http.Error(w, "key matches multiple accounts; select --account", 409)
			} else {
				reject(w, e, 400)
			}
			return
		}
		write(w, 201, request)
	})
	mux.HandleFunc("POST /api/v1/key-login/finish", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Fingerprint string           `json:"fingerprint"`
			Request     protocol.Request `json:"request"`
			Signature   []byte           `json:"signature"`
		}
		if !decode(w, r, &v) {
			return
		}
		token, account, e := s.FinishKeyLogin(v.Fingerprint, v.Request, v.Signature, c.Origin, c.Now())
		if e != nil {
			http.Error(w, "key authentication denied", 403)
			return
		}
		write(w, 200, map[string]string{"credential": token, "account": account})
	})
	mux.HandleFunc("POST /api/v1/login/start", func(w http.ResponseWriter, r *http.Request) {
		v, e := s.StartLogin(c.Now())
		if e != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		v.VerificationURI = c.Origin + "/#login=" + v.ApprovalCode
		write(w, 201, v)
	})
	mux.HandleFunc("POST /api/v1/login/poll", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			ID         string `json:"id"`
			PollSecret string `json:"poll_secret"`
		}
		if !decode(w, r, &v) {
			return
		}
		token, a, e := s.PollLogin(v.ID, v.PollSecret, c.Now())
		if e == store.ErrPending {
			w.WriteHeader(202)
			return
		}
		if e != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		write(w, 200, map[string]string{"credential": token, "account": a})
	})
	mux.HandleFunc("POST /api/v1/login/approve", browserOnly(func(w http.ResponseWriter, r *http.Request) {
		if !principal(r).Browser {
			http.Error(w, "browser approval required", 403)
			return
		}
		var v struct {
			ApprovalCode string `json:"approval_code"`
		}
		if !decode(w, r, &v) {
			return
		}
		if s.ApproveLogin(v.ApprovalCode, principal(r).Account, c.Now()) != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /api/v1/device-challenges", require(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Method     string `json:"method"`
			Path       string `json:"path"`
			BodyDigest string `json:"body_digest"`
		}
		if !decode(w, r, &v) {
			return
		}
		x, e := s.NewChallenge(principal(r).Account, c.Origin, v.Method, v.Path, v.BodyDigest, c.Now(), principal(r))
		if e != nil {
			http.Error(w, "invalid challenge", 400)
			return
		}
		write(w, 201, x)
	}))
	mux.HandleFunc("GET /api/v1/devices", require(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Roster(principal(r).Account, c.Origin, principal(r))
		if e != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		write(w, 200, v)
	}))
	mux.HandleFunc("POST /api/v1/devices", browserOnly(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			PublicKey string `json:"public_key"`
			Name      string `json:"name"`
		}
		if !decode(w, r, &v) {
			return
		}
		if e := s.AddAccountDevice(principal(r).Account, c.Origin, v.PublicKey, v.Name); e != nil {
			reject(w, e, 400)
			return
		}
		w.WriteHeader(201)
	}))
	mux.HandleFunc("POST /api/v1/devices/{fingerprint}/approve", require(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "add public keys in the web console", 403) }))
	mux.HandleFunc("PATCH /api/v1/devices/{fingerprint}", browserOnly(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Name string `json:"name"`
		}
		if !decode(w, r, &v) {
			return
		}
		if s.RenameDevice(principal(r).Account, r.PathValue("fingerprint"), v.Name) != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("DELETE /api/v1/devices/{fingerprint}", browserOnly(func(w http.ResponseWriter, r *http.Request) {
		if s.RevokeDevice(principal(r).Account, r.PathValue("fingerprint")) != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /api/v1/devices/reset", browserOnly(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Confirm bool `json:"confirm"`
		}
		if !decode(w, r, &v) {
			return
		}
		if !v.Confirm {
			http.Error(w, "explicit confirmation required", 400)
			return
		}
		if s.ResetTrust(principal(r).Account) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/v1/entries", require(func(w http.ResponseWriter, r *http.Request) {
		v, next, e := s.ListEntriesPage(principal(r).Account, r.Header.Get("X-Kyrin-Cursor"), principal(r))
		if next != "" {
			w.Header().Set("X-Kyrin-Next-Cursor", next)
		}
		if e != nil {
			http.Error(w, "invalid cursor or unavailable", 400)
			return
		}
		write(w, 200, v)
	}))
	mux.HandleFunc("POST /api/v1/entries", require(func(w http.ResponseWriter, r *http.Request) {
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
		if e != nil {
			http.Error(w, "invalid upload", 400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		var v store.Publication
		if !decode(w, r, &v) {
			return
		}
		if v.Provenance == "unsigned-account" {
			cookie, _ := r.Context().Value(browserCookieKey{}).(bool)
			if !cookie || !principal(r).Browser {
				http.Error(w, "browser session required for account publication", 403)
				return
			}
		}
		if v.Body.Instance != c.Origin {
			http.Error(w, "wrong instance", 400)
			return
		}
		if v.Provenance == "signed-device" {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			fp, proofErr := proof(r, "")
			var publication trust.Publication
			if proofErr != nil || json.Unmarshal(v.Publication, &publication) != nil || publication.Fingerprint != fp {
				http.Error(w, "device proof denied", 403)
				return
			}
		}
		if e = s.Publish(principal(r).Account, v, c.Now(), principal(r)); e != nil {
			reject(w, e, 400)
			return
		}
		w.WriteHeader(201)
	}))
	mux.HandleFunc("GET /api/v1/entries/{id}", require(func(w http.ResponseWriter, r *http.Request) {
		fp, e := proof(r, "")
		if e != nil {
			http.Error(w, "device proof denied", 403)
			return
		}
		v, e := s.ReadEntry(principal(r).Account, r.PathValue("id"), fp)
		if e != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		write(w, 200, v)
	}))
	mux.HandleFunc("POST /api/v1/entries/{id}/grants", require(func(w http.ResponseWriter, r *http.Request) {
		fp, e := proof(r, "")
		if e != nil {
			http.Error(w, "device proof denied", 403)
			return
		}
		var v struct {
			Fingerprint    string           `json:"fingerprint"`
			Proof          trust.GrantProof `json:"proof"`
			Envelope       []byte           `json:"envelope"`
			Epoch          int64            `json:"epoch"`
			RosterRevision int64            `json:"roster_revision"`
		}
		if !decode(w, r, &v) {
			return
		}
		if e := s.GrantScoped(principal(r), r.PathValue("id"), fp, v.Fingerprint, v.Envelope, v.Epoch, v.RosterRevision, v.Proof); e != nil {
			reject(w, e, 400)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("DELETE /api/v1/entries/{id}", require(func(w http.ResponseWriter, r *http.Request) {
		if s.DeleteEntry(principal(r).Account, r.PathValue("id"), principal(r)) != nil {
			http.Error(w, "unavailable", 404)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("GET /api/v1/shares", require(func(w http.ResponseWriter, r *http.Request) {
		v, next, e := s.ListSharesPage(principal(r).Account, r.Header.Get("X-Kyrin-Cursor"))
		if next != "" {
			w.Header().Set("X-Kyrin-Next-Cursor", next)
		}
		if e != nil {
			http.Error(w, "invalid cursor or unavailable", 400)
			return
		}
		write(w, 200, v)
	}))
	mux.HandleFunc("POST /api/v1/shares", func(w http.ResponseWriter, r *http.Request) {
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
		if e != nil {
			http.Error(w, "invalid upload", 400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))

		var v struct {
			ID         string `json:"id"`
			Ciphertext []byte `json:"ciphertext"`
			ClaimHash  []byte `json:"claim_hash"`
			DeleteHash []byte `json:"delete_hash"`
		}
		if !decode(w, r, &v) {
			return
		}
		var body protocol.Body
		if json.Unmarshal(v.Ciphertext, &body) != nil || body.Version != 1 || body.Instance != c.Origin || body.ID != v.ID || len(body.Nonce) != 12 || len(body.Ciphertext) < 16 || int64(len(body.Ciphertext)) > s.TextLimit()+16 {
			http.Error(w, "invalid encrypted body", 400)
			return
		}
		if principal(r).Account == "" {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			anonymous.ServeHTTP(w, r)
			return
		}
		if e := s.CreateOwnedShare(v.ID, v.Ciphertext, v.ClaimHash, v.DeleteHash, principal(r).Account, c.Now()); e != nil {
			reject(w, e, 400)
			return
		}
		w.WriteHeader(201)
	})
	mux.HandleFunc("DELETE /api/v1/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		if p := principal(r); p.Account != "" {
			if s.DeleteOwnedShare(r.PathValue("id"), p.Account) != nil {
				http.Error(w, "unavailable", 404)
				return
			}
			w.WriteHeader(204)
			return
		}
		anonymous.ServeHTTP(w, r)
	})
	mux.Handle("/", anonymous)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.RawQuery != "" && !strings.HasSuffix(r.URL.Path, "/callback") {
			http.Error(w, "query unsupported", 400)
			return
		}
		var token string
		cookieAuth := false
		if v, ok := bearer(r); ok {
			token = v
		} else if v, e := r.Cookie("__Host-kyrin_session"); e == nil {
			token = v.Value
			cookieAuth = true
		}
		if token != "" {
			p, e := s.Authenticate(token, c.Now())
			if e == nil {
				if cookieAuth && r.Method != "GET" && r.Method != "HEAD" {
					if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(p.CSRF)) != 1 || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != c.Origin {
						http.Error(w, "CSRF denied", 403)
						return
					}
				}
				r = r.WithContext(context.WithValue(context.WithValue(context.WithValue(r.Context(), principalKey{}, p), credentialKey{}, token), browserCookieKey{}, cookieAuth))
			}
		}
		if p := principal(r); p.Kind == "key" {
			allowed := r.URL.Path == "/api/v1/devices" && r.Method == "GET" || r.URL.Path == "/api/v1/device-challenges" || r.URL.Path == "/api/v1/logout" || strings.HasPrefix(r.URL.Path, "/api/v1/entries")
			if !allowed {
				http.Error(w, "key credential cannot manage account", 403)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func reject(w http.ResponseWriter, err error, fallback int) {
	switch {
	case errors.Is(err, store.ErrCapacity):
		http.Error(w, "quota exceeded", 507)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, "roster conflict or identifier already used", 409)
	case errors.Is(err, store.ErrUnavailable):
		http.Error(w, "unavailable", 404)
	default:
		http.Error(w, "invalid request", fallback)
	}
}
