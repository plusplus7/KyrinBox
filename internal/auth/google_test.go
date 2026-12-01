package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	jose "github.com/go-jose/go-jose/v4"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGoogleOIDCValidation(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	var token string
	var origin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": origin, "authorization_endpoint": origin + "/auth", "token_endpoint": origin + "/token", "jwks_uri": origin + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/jwks":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "one", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			if r.FormValue("redirect_uri") != "https://box.test/api/v1/auth/google/callback" || r.FormValue("code_verifier") != "verifier" {
				t.Error("callback or PKCE verifier binding lost")
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "transient", "token_type": "bearer", "id_token": token})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	origin = srv.URL
	p, e := google(context.Background(), "client", "secret", "https://box.test/api/v1/auth/google/callback", origin)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, issuer, aud, nonce string
		signing                  *rsa.PrivateKey
		expired, ok              bool
	}{{"success", origin, "client", "nonce", key, false, true}, {"issuer", origin + "/other", "client", "nonce", key, false, false}, {"audience", origin, "other", "nonce", key, false, false}, {"nonce", origin, "client", "wrong", key, false, false}, {"signature", origin, "client", "nonce", other, false, false}, {"expiry", origin, "client", "nonce", key, true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			exp := time.Now().Add(time.Hour)
			if tc.expired {
				exp = time.Now().Add(-time.Hour)
			}
			claims, _ := json.Marshal(map[string]any{"iss": tc.issuer, "aud": tc.aud, "sub": "stable-google-subject", "nonce": tc.nonce, "iat": time.Now().Unix(), "exp": exp.Unix()})
			signer, e := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: tc.signing}, (&jose.SignerOptions{}).WithHeader("kid", "one"))
			if e != nil {
				t.Fatal(e)
			}
			signed, _ := signer.Sign(claims)
			token, _ = signed.CompactSerialize()
			id, e := p.Identity(context.Background(), "code", "nonce", "verifier")
			if tc.ok {
				if e != nil || id.Subject != "stable-google-subject" {
					t.Fatal(id, e)
				}
			} else if e == nil {
				t.Fatal("forged provider identity accepted")
			}
		})
	}
}
