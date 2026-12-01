// Package hosting contains instance configuration and HTTP resource limits.
package hosting

import (
	"errors"
	"kyrinbox/internal/protocol"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Limits struct {
	RequestBytes     int64
	CreatesPerMinute int
	ClaimsPerMinute  int
}
type Config struct {
	Origin, Listen, Database  string
	Limits                    Limits
	AccountBytes, GlobalBytes int64
	MaxDevices                int
	TextBytes                 int64
	ActiveSharesPerSource     int
}

func Load(get func(string) string) (Config, error) {
	c := Config{Listen: "127.0.0.1:8080", Database: "kyrin.sqlite", Limits: Limits{10 << 20, 10, 60}, AccountBytes: 1 << 30, GlobalBytes: 10 << 30, MaxDevices: 100, TextBytes: 1 << 20, ActiveSharesPerSource: 100}
	var e error
	c.Origin, e = protocol.Origin(get("KYRIN_ORIGIN"), false)
	if e != nil {
		return c, e
	}
	if s := get("KYRIN_LISTEN"); s != "" {
		if _, _, e = net.SplitHostPort(s); e != nil {
			return c, e
		}
		c.Listen = s
	}
	if s := get("KYRIN_DATABASE"); s != "" {
		c.Database = s
	}
	for name, target := range map[string]*int64{"KYRIN_MAX_TEXT_BYTES": &c.TextBytes, "KYRIN_MAX_REQUEST_BYTES": &c.Limits.RequestBytes, "KYRIN_ACCOUNT_BYTES": &c.AccountBytes, "KYRIN_GLOBAL_BYTES": &c.GlobalBytes} {
		if s := get(name); s != "" {
			n, e := strconv.ParseInt(s, 10, 64)
			if e != nil || n <= 0 {
				return c, errors.New("invalid positive byte limit")
			}
			*target = n
		}
	}
	for name, target := range map[string]*int{"KYRIN_CREATES_PER_MINUTE": &c.Limits.CreatesPerMinute, "KYRIN_CLAIMS_PER_MINUTE": &c.Limits.ClaimsPerMinute, "KYRIN_ACTIVE_SHARES_PER_SOURCE": &c.ActiveSharesPerSource, "KYRIN_MAX_DEVICES": &c.MaxDevices} {
		if s := get(name); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil || n < 1 {
				return c, errors.New("invalid positive limit")
			}
			*target = n
		}
	}
	if c.TextBytes > 1<<20 {
		return c, errors.New("text limit exceeds supported 1 MiB")
	}
	return c, nil
}

type bucket struct {
	start time.Time
	count int
}

func Limit(next http.Handler, limits Limits, now func() time.Time) http.Handler {
	var mu sync.Mutex
	windows := map[string]bucket{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.ContentLength > limits.RequestBytes && limits.RequestBytes > 0 {
			http.Error(w, "request too large", 413)
			return
		}
		if limits.RequestBytes > 0 {
			r.Body = http.MaxBytesReader(w, r.Body, limits.RequestBytes)
		}
		limit := 0
		kind := ""
		if r.Method == "POST" && r.URL.Path == "/api/v1/shares" {
			limit = limits.CreatesPerMinute
			kind = "create"
		}
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/claim") {
			limit = limits.ClaimsPerMinute
			kind = "claim"
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/key-login/") || strings.HasPrefix(r.URL.Path, "/api/v1/login/") || strings.HasPrefix(r.URL.Path, "/api/v1/auth/") || r.URL.Path == "/api/v1/device-challenges" {
			limit = limits.ClaimsPerMinute
			kind = "auth"
		}
		if limit > 0 {
			ip, _, e := net.SplitHostPort(r.RemoteAddr)
			if e != nil {
				ip = r.RemoteAddr
			}
			key := kind + ":" + ip
			t := now()
			mu.Lock()
			b := windows[key]
			if t.Sub(b.start) >= time.Minute {
				b = bucket{start: t}
			}
			if _, exists := windows[key]; !exists && len(windows) >= 10000 {
				for k, v := range windows {
					if t.Sub(v.start) >= time.Minute {
						delete(windows, k)
					}
				}
				if len(windows) >= 10000 {
					mu.Unlock()
					http.Error(w, "rate limit exceeded", 429)
					return
				}
			}
			b.count++
			windows[key] = b
			// Bound the map: discard elapsed windows, and reject new sources when still full.
			if len(windows) > 10000 {
				for k, v := range windows {
					if t.Sub(v.start) >= time.Minute {
						delete(windows, k)
					}
				}
			}
			allowed := b.count <= limit && len(windows) <= 10000
			mu.Unlock()
			if !allowed {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "rate limit exceeded", 429)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
