package main

import (
	"encoding/json"
	"fmt"
	"html"
	"kyrinbox/internal/auth"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
)

// Real QQ adapter against disposable HTTP responses; never part of a release.
func qqFixture(s *store.Store, origin string) (http.Handler, http.HandlerFunc, func()) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if r.URL.Query().Get("code") != "PUBLIC-QQ-CODE" {
				json.NewEncoder(w).Encode(map[string]any{"error": 100014})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "PUBLIC-QQ-TOKEN", "expires_in": "3600"})
		case "/me":
			json.NewEncoder(w).Encode(map[string]string{"client_id": "1000000000", "openid": "0123456789ABCDEF0123456789ABCDEF"})
		case "/user":
			json.NewEncoder(w).Encode(map[string]any{"ret": 0, "nickname": "<QQ 测试用户>", "figureurl_qq_1": "http://q.qlogo.cn/qqapp/1000000000/FIXTURE/40"})
		default:
			w.WriteHeader(501)
		}
	}))
	p, err := auth.QQ("1000000000", "PUBLIC-QQ-APP-KEY", origin+"/api/v1/auth/qq/callback")
	must(err)
	p.AuthorizeURL = origin + "/test/qq-authorize"
	p.TokenURL, p.OpenIDURL, p.UserInfoURL = upstream.URL+"/token", upstream.URL+"/me", upstream.URL+"/user"
	h := relay.HandlerWithConfig(s, relay.Config{Origin: origin, Providers: map[string]auth.Provider{"qq": p}})
	show := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="en"><title>Public QQ provider fixture</title><form method="GET" action="/api/v1/auth/qq/callback"><input type="hidden" name="state" value="%s"><input type="hidden" name="code" value="PUBLIC-QQ-CODE"><button>Authorize public QQ fixture</button></form></html>`, html.EscapeString(r.URL.Query().Get("state")))
	}
	return h, show, upstream.Close
}
