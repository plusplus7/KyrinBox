package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/oauth2"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// QQProvider implements the documented server-side GET/JSON QQ Connect flow.
// Endpoints are replaceable by local tests, never by incoming user input.
type QQProvider struct {
	AuthorizeURL, TokenURL, OpenIDURL, UserInfoURL string
	id, secret, callback                           string
}

var qqID = regexp.MustCompile(`^[0-9]+$`)
var qqOpenID = regexp.MustCompile(`^[A-Fa-f0-9]{32}$`)

// Only fixed stages/categories and bounded numeric vendor codes cross the
// diagnostic boundary. Never retain an upstream body, URL or transport error.
type qqFailure struct {
	stage, kind string
	code        int
}

func (e *qqFailure) Error() string { return QQDiagnosticCode(e) }

func QQDiagnosticCode(err error) string {
	var e *qqFailure
	if !errors.As(err, &e) || e == nil {
		return "QQ-PROVIDER"
	}
	switch e.stage {
	case "TOKEN", "OPENID", "PROFILE":
	default:
		return "QQ-PROVIDER"
	}
	switch e.kind {
	case "NETWORK", "TIMEOUT", "REDIRECT", "RESPONSE", "UPSTREAM", "IDENTITY", "DATA", "AVATAR":
	default:
		return "QQ-PROVIDER"
	}
	code := "QQ-" + e.stage + "-" + e.kind
	if e.kind == "UPSTREAM" && e.code > 0 && e.code <= 999999999 {
		code += fmt.Sprintf("-%d", e.code)
	}
	return code
}

func qqStageError(stage string, err error) error {
	var e *qqFailure
	if errors.As(err, &e) {
		return &qqFailure{stage: stage, kind: e.kind, code: e.code}
	}
	return &qqFailure{stage: stage, kind: "RESPONSE"}
}

func qqUpstreamCode(raw json.RawMessage) int {
	var n int
	if json.Unmarshal(raw, &n) != nil || n <= 0 || n > 999999999 {
		return 0
	}
	return n
}

func QQ(id, secret, callback string) (*QQProvider, error) {
	u, err := url.Parse(callback)
	if !qqID.MatchString(id) || secret == "" || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid QQ configuration")
	}
	return &QQProvider{AuthorizeURL: "https://graph.qq.com/oauth2.0/authorize", TokenURL: "https://graph.qq.com/oauth2.0/token", OpenIDURL: "https://graph.qq.com/oauth2.0/me", UserInfoURL: "https://graph.qq.com/user/get_user_info", id: id, secret: secret, callback: callback}, nil
}

func (p *QQProvider) AuthorizationURL(state, nonce, challenge string) string {
	u, _ := url.Parse(p.AuthorizeURL)
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.id)
	q.Set("redirect_uri", p.callback)
	q.Set("state", state)
	q.Set("scope", "get_user_info")
	u.RawQuery = q.Encode()
	return u.String()
}

func qqJSON(ctx context.Context, endpoint string, query url.Values, target any) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("QQ endpoint unavailable")
	}
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return errors.New("QQ request unavailable")
	}
	req.Header.Set("Accept", "application/json")
	base, _ := ctx.Value(oauth2.HTTPClient).(*http.Client)
	if base == nil {
		base = http.DefaultClient
	}
	client := *base
	client.Timeout = 15 * time.Second
	redirected := false
	client.CheckRedirect = func(*http.Request, []*http.Request) error { redirected = true; return errors.New("QQ redirect denied") }
	response, err := client.Do(req)
	if err != nil {
		kind := "NETWORK"
		if redirected {
			kind = "REDIRECT"
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			kind = "TIMEOUT"
		}
		return &qqFailure{kind: kind}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || response.StatusCode != http.StatusOK || len(body) > 65536 || json.Unmarshal(body, target) != nil {
		return &qqFailure{kind: "RESPONSE"}
	}
	return nil
}

// QQAvatarURL bounds display URLs to Tencent's QQ avatar service. Older QQ
// responses use HTTP; use the same host/path over HTTPS, never server-fetch it.
func QQAvatarURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.User != nil || u.Port() != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("invalid QQ avatar")
	}
	host := strings.ToLower(u.Hostname())
	if host != "q.qlogo.cn" && host != "qzapp.qlogo.cn" && host != "thirdqq.qlogo.cn" {
		return "", errors.New("invalid QQ avatar")
	}
	u.Scheme = "https"
	return u.String(), nil
}

func (p *QQProvider) Identity(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if code == "" || len(code) > 4096 {
		return Identity{}, errors.New("invalid QQ authorization code")
	}
	var token struct {
		AccessToken string `json:"access_token"`
		// Providers may encode OAuth expiry as a number or a quoted number.
		// json.Number accepts both without float rounding; Int64 below still
		// rejects fractions, overflow, missing values and expired tokens.
		ExpiresIn json.Number     `json:"expires_in"`
		Error     json.RawMessage `json:"error"`
	}
	err := qqJSON(ctx, p.TokenURL, url.Values{"grant_type": {"authorization_code"}, "client_id": {p.id}, "client_secret": {p.secret}, "code": {code}, "redirect_uri": {p.callback}, "fmt": {"json"}}, &token)
	if err != nil {
		return Identity{}, qqStageError("TOKEN", err)
	}
	if len(token.Error) > 0 {
		return Identity{}, &qqFailure{stage: "TOKEN", kind: "UPSTREAM", code: qqUpstreamCode(token.Error)}
	}
	expires, expiryErr := token.ExpiresIn.Int64()
	if token.AccessToken == "" || len(token.AccessToken) > 4096 || expiryErr != nil || expires <= 0 {
		return Identity{}, &qqFailure{stage: "TOKEN", kind: "DATA"}
	}
	var me struct {
		ClientID string          `json:"client_id"`
		OpenID   string          `json:"openid"`
		Error    json.RawMessage `json:"error"`
	}
	err = qqJSON(ctx, p.OpenIDURL, url.Values{"access_token": {token.AccessToken}, "fmt": {"json"}}, &me)
	if err != nil {
		return Identity{}, qqStageError("OPENID", err)
	}
	if len(me.Error) > 0 {
		return Identity{}, &qqFailure{stage: "OPENID", kind: "UPSTREAM", code: qqUpstreamCode(me.Error)}
	}
	if me.ClientID != p.id || !qqOpenID.MatchString(me.OpenID) {
		return Identity{}, &qqFailure{stage: "OPENID", kind: "IDENTITY"}
	}
	var profile struct {
		Ret         *int   `json:"ret"`
		Name        string `json:"nickname"`
		Avatar100   string `json:"figureurl_qq_2"`
		Avatar40    string `json:"figureurl_qq_1"`
		QzoneAvatar string `json:"figureurl_2"`
	}
	err = qqJSON(ctx, p.UserInfoURL, url.Values{"access_token": {token.AccessToken}, "oauth_consumer_key": {p.id}, "openid": {me.OpenID}}, &profile)
	if err != nil {
		return Identity{}, qqStageError("PROFILE", err)
	}
	if profile.Ret != nil && *profile.Ret != 0 {
		return Identity{}, &qqFailure{stage: "PROFILE", kind: "UPSTREAM", code: *profile.Ret}
	}
	if profile.Ret == nil || strings.TrimSpace(profile.Name) == "" || !utf8.ValidString(profile.Name) || utf8.RuneCountInString(profile.Name) > 200 {
		return Identity{}, &qqFailure{stage: "PROFILE", kind: "DATA"}
	}
	avatar := profile.Avatar100
	if avatar == "" {
		avatar = profile.Avatar40
	}
	if avatar == "" {
		avatar = profile.QzoneAvatar
	}
	avatar, err = QQAvatarURL(avatar)
	if err != nil {
		return Identity{}, &qqFailure{stage: "PROFILE", kind: "AVATAR"}
	}
	return Identity{Subject: me.OpenID, Name: profile.Name, AvatarURL: avatar}, nil
}
