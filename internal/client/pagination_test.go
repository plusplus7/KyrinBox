package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListFollowsMetadataPagesAndRejectsCycles(t *testing.T) {
	calls := 0
	cycle := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer account-secret" {
			t.Error("credential missing")
		}
		if r.Header.Get("X-Kyrin-Cursor") == "" {
			w.Header().Set("X-Kyrin-Next-Cursor", "opaque-next")
			w.Write([]byte(`[{"id":"first"}]`))
		} else {
			if cycle {
				w.Header().Set("X-Kyrin-Next-Cursor", "opaque-next")
			}
			w.Write([]byte(`[{"id":"second"}]`))
		}
	}))
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	c.Credential = "account-secret"
	entries, e := c.List(context.Background())
	if e != nil || len(entries) != 2 || entries[0].ID != "first" || entries[1].ID != "second" || calls != 2 {
		t.Fatalf("pagination incomplete %v %v", entries, e)
	}
	cycle = true
	if _, e = c.List(context.Background()); e == nil {
		t.Fatal("cyclic pagination accepted")
	}
}
