package relay

import (
	"context"
	"errors"
	"kyrinbox/internal/auth"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type mockProvider struct {
	nonce    string
	verifier string
	bad      bool
}

func (p *mockProvider) AuthorizationURL(state, nonce, challenge string) string {
	p.nonce = nonce
	return "https://provider.test/authorize?state=" + state + "&code_challenge=" + challenge
}
func (p *mockProvider) Identity(ctx context.Context, code, nonce, verifier string) (auth.Identity, error) {
	p.verifier = verifier
	if p.bad || nonce != p.nonce || code != "valid" || verifier == "" {
		return auth.Identity{}, errors.New("invalid provider proof")
	}
	return auth.Identity{Subject: "stable"}, nil
}
func TestOAuthCallbackBindingCookiesAndReplay(t *testing.T) {
	s, _ := store.Open(":memory:")
	defer s.Close()
	p := &mockProvider{}
	h := HandlerWithConfig(s, Config{Origin: "https://box.test", Providers: map[string]auth.Provider{"google": p}})
	start := httptest.NewRecorder()
	h.ServeHTTP(start, httptest.NewRequest("GET", "https://box.test/api/v1/auth/google/start", nil))
	if start.Code != 302 {
		t.Fatal(start.Code)
	}
	location, _ := url.Parse(start.Header().Get("Location"))
	state := location.Query().Get("state")
	cookie := start.Result().Cookies()[0]
	if state == "" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatal("unsafe state cookie")
	}
	callback := func(state, code, provider, cookieValue string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://box.test/api/v1/auth/"+provider+"/callback?state="+url.QueryEscape(state)+"&code="+code, nil)
		r.AddCookie(&http.Cookie{Name: "__Host-kyrin_oauth", Value: cookieValue})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, args := range [][4]string{{"wrong", "valid", "google", cookie.Value}, {state, "valid", "google", "wrong"}, {state, "valid", "github", cookie.Value}} {
		if w := callback(args[0], args[1], args[2], args[3]); w.Code < 400 {
			t.Fatal("callback forgery accepted")
		}
	}
	success := callback(state, "valid", "google", cookie.Value)
	if success.Code != 303 {
		t.Fatal(success.Code, success.Body.String())
	}
	var session *http.Cookie
	for _, v := range success.Result().Cookies() {
		if v.Name == "__Host-kyrin_session" {
			session = v
		}
	}
	if session == nil || !session.Secure || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe session cookie")
	}
	if callback(state, "valid", "google", cookie.Value).Code < 400 {
		t.Fatal("callback replay")
	}
	r := httptest.NewRequest("GET", "https://box.test/api/v1/session", nil)
	r.AddCookie(session)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"account":"`) || strings.Contains(w.Body.String(), `"account":""`) {
		t.Fatal("no account session")
	}
}
