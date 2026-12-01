package relay

import (
	"context"
	"encoding/json"
	"errors"
	"kyrinbox/internal/auth"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type qqTestIdentity struct {
	fail  bool
	calls int
}

func (p *qqTestIdentity) AuthorizationURL(state, nonce, challenge string) string {
	return "https://graph.qq.com/oauth2.0/authorize?state=" + url.QueryEscape(state)
}
func (p *qqTestIdentity) Identity(ctx context.Context, code, nonce, verifier string) (auth.Identity, error) {
	p.calls++
	if p.fail {
		return auth.Identity{}, errors.New("PRIVATE-UPSTREAM-TOKEN")
	}
	return auth.Identity{Subject: "0123456789ABCDEF0123456789ABCDEF", Name: "QQ 测试用户", AvatarURL: "https://q.qlogo.cn/qqapp/test/40"}, nil
}

func TestQQCallbackProfileStateReplayAndSecretFreeFailure(t *testing.T) {
	s, e := store.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p := &qqTestIdentity{}
	h := HandlerWithConfig(s, Config{Origin: "https://box.test", Providers: map[string]auth.Provider{"qq": p}})
	start := func() (string, *http.Cookie) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "https://box.test/api/v1/auth/qq/start", nil))
		if w.Code != 302 {
			t.Fatal(w.Code)
		}
		u, _ := url.Parse(w.Header().Get("Location"))
		return u.Query().Get("state"), w.Result().Cookies()[0]
	}
	callback := func(state string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://box.test/api/v1/auth/qq/callback?code=PUBLIC-CODE&state="+url.QueryEscape(state), nil)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	state, cookie := start()
	if callback("wrong", cookie).Code != 400 || p.calls != 0 {
		t.Fatal("state forgery reached provider")
	}
	w := callback(state, cookie)
	if w.Code != 303 || w.Header().Get("Location") != "/welcome" {
		t.Fatal("QQ callback failed", w.Code)
	}
	if callback(state, cookie).Code != 400 || p.calls != 1 {
		t.Fatal("QQ state replay accepted")
	}
	var session *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-kyrin_session" {
			session = c
		}
	}
	if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe QQ session")
	}
	r := httptest.NewRequest("GET", "https://box.test/api/v1/session", nil)
	r.AddCookie(session)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var body struct {
		Account string              `json:"account"`
		Profile *store.OAuthProfile `json:"profile"`
	}
	json.Unmarshal(w.Body.Bytes(), &body)
	if body.Account == "" || body.Profile == nil || body.Profile.Name != "QQ 测试用户" {
		t.Fatal("QQ session profile missing")
	}
	p.fail = true
	state, cookie = start()
	w = callback(state, cookie)
	if w.Code != 400 || strings.Contains(w.Body.String(), "PRIVATE-UPSTREAM-TOKEN") {
		t.Fatal("unsafe provider failure")
	}
	if !strings.Contains(w.Body.String(), "QQ-PROVIDER") {
		t.Fatal("QQ failure lacks secret-free diagnostic code")
	}
	if !strings.Contains(w.Body.String(), `href="/login"`) {
		t.Fatal("QQ failure lacks safe retry link")
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-kyrin_session" && c.Value != "" {
			t.Fatal("failed exchange created session")
		}
	}
}
