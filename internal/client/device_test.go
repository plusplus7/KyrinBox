package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTerminalPairAndApproveRequireWebWithoutNetwork(t *testing.T) {
	count := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; t.Error("terminal registration used network") }))
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	cfg := Config{}
	for _, err := range []error{c.Pair(context.Background(), &cfg, nil, "terminal", true, "", 0), c.Pair(context.Background(), &cfg, nil, "terminal", false, "", 0), c.Approve(context.Background(), &cfg, nil, "target")} {
		if err == nil || !strings.Contains(err.Error(), "web console") {
			t.Fatal("missing browser guidance", err)
		}
	}
	if count != 0 || cfg.Fingerprint != "" || cfg.Pin.Epoch != 0 {
		t.Fatal("registration mutated config")
	}
}
