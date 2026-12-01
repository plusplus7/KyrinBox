package auth

import (
	"context"
	"errors"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestQQAuthorizationAndAppBoundIdentity(t *testing.T) {
	p, err := QQ("1000000000", "PRIVATE-TEST-KEY", "https://box.test/api/v1/auth/qq/callback")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(p.AuthorizationURL("state-fixture", "unused-nonce", "unused-pkce"))
	if u.Scheme != "https" || u.Host != "graph.qq.com" || u.Path != "/oauth2.0/authorize" || u.Query().Get("client_id") != "1000000000" || u.Query().Get("state") != "state-fixture" || u.Query().Get("redirect_uri") != "https://box.test/api/v1/auth/qq/callback" || u.Query().Get("response_type") != "code" || u.Query().Get("scope") != "get_user_info" || strings.Contains(u.String(), "PRIVATE-TEST-KEY") {
		t.Fatal("incorrect QQ authorization parameters")
	}
	for _, tc := range []struct {
		name, token, me, profile string
		wantError                bool
	}{
		{"success", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":0,"nickname":"测试麒麟","figureurl_qq_1":"http://q.qlogo.cn/qqapp/1000000000/ABC/40"}`, false},
		{"quoted-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":"3600"}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":0,"nickname":"测试麒麟","figureurl_qq_1":"http://q.qlogo.cn/qqapp/1000000000/ABC/40"}`, false},
		{"fractional-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":3.5}`, "", "", true},
		{"quoted-fractional-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":"3.5"}`, "", "", true},
		{"overflow-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":"9223372036854775808"}`, "", "", true},
		{"negative-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":"-1"}`, "", "", true},
		{"boolean-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":true}`, "", "", true},
		{"null-expiry", `{"access_token":"TOKEN-FIXTURE","expires_in":null}`, "", "", true},
		{"token-error", `{"error":100013,"error_description":"PRIVATE-TEST-KEY"}`, "", "", true},
		{"empty-token", `{}`, "", "", true},
		{"expired-token", `{"access_token":"TOKEN-FIXTURE","expires_in":0}`, "", "", true},
		{"malformed-token", `callback({});`, "", "", true},
		{"oversized-token", strings.Repeat("x", 65537), "", "", true},
		{"wrong-app", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"other","openid":"0123456789ABCDEF0123456789ABCDEF"}`, "", true},
		{"missing-openid", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000"}`, "", true},
		{"invalid-openid", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000","openid":"invalid"}`, "", true},
		{"userinfo-error", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":1002,"msg":"TOKEN-FIXTURE"}`, true},
		{"userinfo-missing-ret", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"nickname":"name"}`, true},
		{"unsafe-avatar", `{"access_token":"TOKEN-FIXTURE","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":0,"nickname":"name","figureurl_qq_1":"https://evil.test/avatar"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.Method != "GET" {
					t.Error("QQ contract requires GET")
				}
				q := r.URL.Query()
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/token":
					if q.Get("fmt") != "json" || q.Get("grant_type") != "authorization_code" || q.Get("client_id") != "1000000000" || q.Get("client_secret") != "PRIVATE-TEST-KEY" || q.Get("code") != "CODE-FIXTURE" || q.Get("redirect_uri") != "https://box.test/api/v1/auth/qq/callback" {
						t.Error("token contract mismatch")
					}
					w.Write([]byte(tc.token))
				case "/me":
					if q.Get("fmt") != "json" || q.Get("access_token") != "TOKEN-FIXTURE" {
						t.Error("OpenID contract mismatch")
					}
					w.Write([]byte(tc.me))
				case "/user":
					if q.Get("access_token") != "TOKEN-FIXTURE" || q.Get("oauth_consumer_key") != "1000000000" || q.Get("openid") != "0123456789ABCDEF0123456789ABCDEF" {
						t.Error("profile contract mismatch")
					}
					w.Write([]byte(tc.profile))
				default:
					t.Error("unexpected provider call")
					w.WriteHeader(501)
				}
			}))
			defer srv.Close()
			provider, _ := QQ("1000000000", "PRIVATE-TEST-KEY", "https://box.test/api/v1/auth/qq/callback")
			provider.TokenURL, provider.OpenIDURL, provider.UserInfoURL = srv.URL+"/token", srv.URL+"/me", srv.URL+"/user"
			ctx := context.WithValue(context.Background(), oauth2.HTTPClient, srv.Client())
			identity, err := provider.Identity(ctx, "CODE-FIXTURE", "", "")
			if (err != nil) != tc.wantError {
				t.Fatalf("want error %v, got %v", tc.wantError, err)
			}
			if err != nil && (strings.Contains(err.Error(), "PRIVATE-TEST-KEY") || strings.Contains(err.Error(), "TOKEN-FIXTURE") || strings.Contains(err.Error(), "CODE-FIXTURE")) {
				t.Fatal("provider secrets in diagnostic")
			}
			if !tc.wantError && (identity.Subject != "0123456789ABCDEF0123456789ABCDEF" || identity.Name != "测试麒麟" || identity.AvatarURL != "https://q.qlogo.cn/qqapp/1000000000/ABC/40" || requests != 3) {
				t.Fatal("incorrect stable QQ identity/profile")
			}
		})
	}
}

func TestQQRejectsRedirectsCancellationAndIncompleteConfiguration(t *testing.T) {
	for _, values := range [][3]string{{"", "key", "https://box.test/cb"}, {"id", "", "https://box.test/cb"}, {"1000000000", "key", "http://box.test/cb"}} {
		if _, err := QQ(values[0], values[1], values[2]); err == nil {
			t.Fatal("accepted incomplete/unsafe QQ configuration")
		}
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "https://leak.test/", 302) }))
	defer srv.Close()
	p, _ := QQ("1000000000", "PRIVATE-TEST-KEY", "https://box.test/cb")
	p.TokenURL = srv.URL
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, srv.Client())
	if _, err := p.Identity(ctx, "code", "", ""); err == nil {
		t.Fatal("credential-bearing redirect followed")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := p.Identity(ctx, "code", "", ""); err == nil {
		t.Fatal("cancelled exchange accepted")
	}
}

// Distinguishes integration failures without retaining provider URLs or bodies.
func TestQQFailureDiagnosticsAreBoundedAndSecretFree(t *testing.T) {
	for _, tc := range []struct{ name, token, me, profile, want string }{
		{"token-denied", `{"error":100009,"error_description":"PRIVATE-CODE-TOKEN-KEY"}`, ``, ``, "QQ-TOKEN-UPSTREAM-100009"},
		{"token-format", `{"access_token":"PRIVATE-CODE-TOKEN-KEY","expires_in":true}`, ``, ``, "QQ-TOKEN-RESPONSE"},
		{"openid-denied", `{"access_token":"PRIVATE-CODE-TOKEN-KEY","expires_in":3600}`, `{"error":100013,"error_description":"PRIVATE-CODE-TOKEN-KEY"}`, ``, "QQ-OPENID-UPSTREAM-100013"},
		{"wrong-app", `{"access_token":"PRIVATE-CODE-TOKEN-KEY","expires_in":3600}`, `{"client_id":"other","openid":"0123456789ABCDEF0123456789ABCDEF"}`, ``, "QQ-OPENID-IDENTITY"},
		{"profile-denied", `{"access_token":"PRIVATE-CODE-TOKEN-KEY","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":100031,"msg":"PRIVATE-CODE-TOKEN-KEY"}`, "QQ-PROFILE-UPSTREAM-100031"},
		{"avatar-rejected", `{"access_token":"PRIVATE-CODE-TOKEN-KEY","expires_in":3600}`, `{"client_id":"1000000000","openid":"0123456789ABCDEF0123456789ABCDEF"}`, `{"ret":0,"nickname":"name","figureurl_qq_1":"https://evil.test/PRIVATE-CODE-TOKEN-KEY"}`, "QQ-PROFILE-AVATAR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/token":
					w.Write([]byte(tc.token))
				case "/me":
					w.Write([]byte(tc.me))
				case "/user":
					w.Write([]byte(tc.profile))
				default:
					w.WriteHeader(501)
				}
			}))
			defer srv.Close()
			p, _ := QQ("1000000000", "PRIVATE-CODE-TOKEN-KEY", "https://box.test/cb")
			p.TokenURL, p.OpenIDURL, p.UserInfoURL = srv.URL+"/token", srv.URL+"/me", srv.URL+"/user"
			_, err := p.Identity(context.Background(), "PUBLIC-CODE", "", "")
			if err == nil || QQDiagnosticCode(err) != tc.want || strings.Contains(err.Error(), "PRIVATE-CODE-TOKEN-KEY") {
				t.Fatalf("unsafe or insufficient diagnostic: %v", err)
			}
		})
	}
	if QQDiagnosticCode(errors.New("PRIVATE-CODE-TOKEN-KEY")) != "QQ-PROVIDER" {
		t.Fatal("unknown error reflected")
	}
}
