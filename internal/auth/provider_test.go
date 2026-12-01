package auth

import (
	"context"
	"encoding/json"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGitHubStableSubject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"access_token":"transient","token_type":"bearer"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer transient" {
			t.Error("missing bearer")
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 42, "email": "same@example.test"})
	}))
	defer srv.Close()
	p := &GitHubProvider{Config: oauth2.Config{ClientID: "id", ClientSecret: "secret", RedirectURL: "https://box.test/api/v1/auth/github/callback", Endpoint: oauth2.Endpoint{AuthURL: srv.URL + "/authorize", TokenURL: srv.URL + "/token"}}, UserURL: srv.URL + "/user"}
	id, e := p.Identity(context.Background(), "code", "nonce", "verifier")
	if e != nil || id.Subject != "42" {
		t.Fatal(id, e)
	}
}
