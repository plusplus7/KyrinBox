package hosting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLimitsDoNotTrustForwardedIP(t *testing.T) {
	now := time.Now()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) })
	h := Limit(next, Limits{RequestBytes: 10, CreatesPerMinute: 1, ClaimsPerMinute: 2}, func() time.Time { return now })
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/api/v1/shares", strings.NewReader("data"))
		r.RemoteAddr = "192.0.2.1:1234"
		r.Header.Set("X-Forwarded-For", string(rune('a'+i)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		want := 201
		if i == 1 {
			want = 429
		}
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	now = now.Add(time.Minute)
	r := httptest.NewRequest("POST", "/api/v1/shares", strings.NewReader("data"))
	r.RemoteAddr = "192.0.2.1:1"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal("window did not reset")
	}
}
func TestConfigRejectsUnsafeOriginAndLimits(t *testing.T) {
	for _, env := range []map[string]string{{"KYRIN_ORIGIN": "http://example.com"}, {"KYRIN_ORIGIN": "https://example.com", "KYRIN_MAX_REQUEST_BYTES": "-1"}, {"KYRIN_ORIGIN": "https://:443"}} {
		if _, e := Load(func(k string) string { return env[k] }); e == nil {
			t.Fatal("unsafe config accepted")
		}
	}
}
func TestConfigurableTextAndSourceLimits(t *testing.T) {
	env := map[string]string{"KYRIN_ORIGIN": "https://clip.example", "KYRIN_MAX_TEXT_BYTES": "2048", "KYRIN_ACTIVE_SHARES_PER_SOURCE": "3"}
	c, e := Load(func(k string) string { return env[k] })
	if e != nil || c.TextBytes != 2048 || c.ActiveSharesPerSource != 3 {
		t.Fatal("configurable text limits", e)
	}
	env["KYRIN_MAX_TEXT_BYTES"] = "1048577"
	if _, e := Load(func(k string) string { return env[k] }); e == nil {
		t.Fatal("accepted beyond hard crypto bound")
	}
}
func TestHeadlessAndAuthChallengesAreRateLimited(t *testing.T) {
	h := Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }), Limits{RequestBytes: 100, CreatesPerMinute: 1, ClaimsPerMinute: 1}, time.Now)
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/login/start", nil))
		want := 201
		if i == 1 {
			want = 429
		}
		if w.Code != want {
			t.Fatalf("auth not rate limited: %d", w.Code)
		}
	}
}

func TestKeyLoginStartAndFinishShareAuthenticationBucket(t *testing.T) {
	h := Limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }), Limits{RequestBytes: 100, ClaimsPerMinute: 2}, time.Now)
	for i, path := range []string{"/api/v1/key-login/start", "/api/v1/key-login/finish", "/api/v1/key-login/start"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
		want := 201
		if i == 2 {
			want = 429
		}
		if w.Code != want {
			t.Fatal("key-login auth bucket", path, w.Code)
		}
	}
}
