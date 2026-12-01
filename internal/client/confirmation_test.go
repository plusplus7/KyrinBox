package client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// Account authority must never be exported as independent device confirmation.
func TestCLIAccountManagementGivesWebGuidanceBeforeKeyAccess(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("management command contacted server") }))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "config")
	SaveConfig(path, Config{Origin: server.URL, KeyPath: "/must-not-open"})
	for _, command := range [][]string{{"device", "pair", "--key", "/must-not-open"}, {"device", "approve", "target"}, {"device", "trust-code"}, {"device", "revoke", "target"}, {"device", "rename", "target", "name"}, {"device", "reset"}} {
		var out, diag bytes.Buffer
		cli := CLI{ConfigPath: path, HTTP: server.Client(), Out: &out, Err: &diag, Prompt: func(string, bool) ([]byte, error) { t.Fatal("management accessed private key/prompt"); return nil, nil }}
		if cli.Run(context.Background(), command) == 0 || !strings.Contains(diag.String(), "web console") || out.Len() != 0 {
			t.Fatal("management guidance", command, diag.String())
		}
	}
}
