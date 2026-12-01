package client

import (
	"bytes"
	"context"
	"encoding/json"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHTTPSMixedDeviceHistoryGrantRetentionRevocationAndDelete(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	server := httptest.NewUnstartedServer(nil)
	origin := "https://" + server.Listener.Addr().String()
	server.Config.Handler = relay.HandlerWithConfig(db, relay.Config{Origin: origin, Now: func() time.Time { return now }})
	server.StartTLS()
	defer server.Close()
	account, err := db.IdentityAccount("google", "fixture-user")
	if err != nil {
		t.Fatal(err)
	}
	token, csrf, err := db.NewCredential(account, true, now)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := New(origin, server.Client())
	old.Account = account
	old.Credential = token
	newClient, _ := New(origin, server.Client())
	newClient.Account = account
	newClient.Credential = token
	oldKey := fixtureKey(t, false)
	newKey := fixtureKey(t, true)
	oldCfg := Config{Origin: origin, Account: account, Credential: token}
	newCfg := oldCfg
	webMutation := func(method, path string, payload any) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		req, _ := http.NewRequest(method, origin+path, bytes.NewReader(raw))
		req.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: token})
		req.Header.Set("X-CSRF-Token", csrf)
		response, e := server.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		if response.StatusCode != 201 && response.StatusCode != 204 {
			t.Fatal("web mutation", path, response.StatusCode)
		}
	}
	webMutation("POST", "/api/v1/devices", map[string]string{"public_key": oldKey.Public, "name": "ed25519 headless"})
	if err = old.AuthenticateKey(ctx, oldKey, account); err != nil {
		t.Fatal(err)
	}

	text := []byte("old-device secret: 秘密\nline two\n\n")
	historical, err := old.Send(ctx, &oldCfg, oldKey, text)
	if err != nil {
		t.Fatal("historical send", err)
	}
	webMutation("POST", "/api/v1/devices", map[string]string{"public_key": newKey.Public, "name": "RSA headless"})
	if err = newClient.AuthenticateKey(ctx, newKey, account); err != nil {
		t.Fatal(err)
	}

	if got, err := newClient.Receive(ctx, &newCfg, newKey, historical); err == nil || len(got) > 0 {
		t.Fatal("new device read ungranted history")
	}
	locked, err := newClient.List(ctx)
	if err != nil || len(locked) != 1 {
		t.Fatal("locked history hidden", err)
	}
	if err = old.Grant(ctx, &oldCfg, oldKey, historical, newKey.Fingerprint); err != nil {
		t.Fatal("grant", err)
	}
	got, err := newClient.Receive(ctx, &newCfg, newKey, historical)
	if err != nil || !bytes.Equal(got, text) {
		t.Fatalf("granted read %q: %v", got, err)
	}
	future, err := old.Send(ctx, &oldCfg, oldKey, []byte("future\n"))
	if err != nil {
		t.Fatal("future send", err)
	}
	for _, device := range []struct {
		c   *Client
		cfg *Config
		key *Key
	}{{old, &oldCfg, oldKey}, {newClient, &newCfg, newKey}} {
		for repeat := 0; repeat < 2; repeat++ {
			got, err := device.c.Receive(ctx, device.cfg, device.key, future)
			if err != nil || string(got) != "future\n" {
				t.Fatalf("mixed repeated read %q %v", got, err)
			}
		}
	}
	now = now.Add(4 * 24 * time.Hour)
	if got, err := newClient.Receive(ctx, &newCfg, newKey, historical); err != nil || !bytes.Equal(got, text) {
		t.Fatalf("permanent retained %q %v", got, err)
	}
	if err = old.Delete(ctx, historical); err != nil {
		t.Fatal(err)
	}
	if _, err = newClient.Receive(ctx, &newCfg, newKey, historical); err == nil {
		t.Fatal("global deletion failed")
	}
	if err = old.Grant(ctx, &oldCfg, oldKey, historical, newKey.Fingerprint); err == nil {
		t.Fatal("grant resurrected deleted body")
	}
	webMutation("DELETE", "/api/v1/devices/"+url.PathEscape(newKey.Fingerprint), nil)
	if got, err = newClient.Receive(ctx, &newCfg, newKey, future); err == nil || len(got) > 0 {
		t.Fatal("revoked device fetched")
	}
	last, err := old.Send(ctx, &oldCfg, oldKey, []byte("after revoke"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = newClient.Receive(ctx, &newCfg, newKey, last); err == nil {
		t.Fatal("revoked future read")
	}
	// Exercise registered command input/output against the same real HTTPS relay.
	cfgPath := filepath.Join(t.TempDir(), "client.json")
	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	os.WriteFile(keyPath, oldKey.Private, 0600)
	oldCfg.KeyPath = keyPath
	oldCfg.Fingerprint = oldKey.Fingerprint
	SaveConfig(cfgPath, oldCfg)
	var out, diag bytes.Buffer
	app := CLI{ConfigPath: cfgPath, HTTP: server.Client(), In: strings.NewReader("CLI payload\n"), Out: &out, Err: &diag}
	if app.Run(ctx, []string{"send"}) != 0 {
		t.Fatal("CLI send", diag.String())
	}
	id := strings.TrimSpace(out.String())
	out.Reset()
	diag.Reset()
	if app.Run(ctx, []string{"receive", id}) != 0 || out.String() != "CLI payload\n" {
		t.Fatal("CLI receive", out.String(), diag.String())
	}
	out.Reset()
	diag.Reset()
	if app.Run(ctx, []string{"list"}) != 0 || !strings.Contains(out.String(), "available") {
		t.Fatal("CLI list", diag.String())
	}
}
