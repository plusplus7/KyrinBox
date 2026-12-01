package client

import (
	"bytes"
	"context"
	"encoding/json"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDirectCLIKeyWithoutLoginOrPair(t *testing.T) {
	db, _ := store.Open(":memory:")
	defer db.Close()
	a, _ := db.IdentityAccount("test", "direct")
	server := httptest.NewUnstartedServer(nil)
	origin := "https://" + server.Listener.Addr().String()
	server.Config.Handler = relay.HandlerWithConfig(db, relay.Config{Origin: origin})
	server.StartTLS()
	defer server.Close()
	key := fixtureKey(t, false)
	defer key.Clear()
	if err := db.AddAccountDevice(a, origin, key.Public, "web-added"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "key")
	os.WriteFile(path, key.Private, 0600)
	cfg := filepath.Join(t.TempDir(), "config")
	var out, diag bytes.Buffer
	cli := CLI{ConfigPath: cfg, HTTP: server.Client(), In: strings.NewReader("direct secret\n"), Out: &out, Err: &diag}
	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		diag.Reset()
		if cli.Run(context.Background(), append([]string{"--server", origin}, args...)) != 0 {
			t.Fatal(args, diag.String())
		}
		return strings.TrimSpace(out.String())
	}
	id := run("send", "--key", path)
	loaded, err := LoadConfig(cfg)
	if err != nil || loaded.Account != a || loaded.Fingerprint != key.Fingerprint || loaded.Pin.Authority != "account" {
		t.Fatal("direct config", loaded, err)
	}
	mode, _ := os.Stat(cfg)
	if mode.Mode().Perm() != 0600 {
		t.Fatal("config permissions")
	}
	if got := run("receive", id); got != "direct secret" {
		t.Fatal("round trip", got)
	}
	os.Remove(cfg)
	if got := run("list", "--key", path); !strings.Contains(got, id) {
		t.Fatal("fresh list", got)
	}
	run("device", "list", "--key", path)
	cli.In = strings.NewReader("anonymous after terminal authentication\n")
	receipt := run("share")
	receiptPath := filepath.Join(t.TempDir(), "receipt")
	os.WriteFile(receiptPath, []byte(receipt), 0600)
	if got := run("claim", "--receipt-file", receiptPath); got != "anonymous after terminal authentication" {
		t.Fatal("share/claim with cached key credential", got)
	}
	run("delete", "--key", path, id)
	os.Remove(cfg)
	diag.Reset()
	if cli.Run(context.Background(), []string{"--server", origin, "device", "pair", "--key", "/must-not-open"}) == 0 || !strings.Contains(diag.String(), "web console") {
		t.Fatal("pair guidance", diag.String())
	}
}

func TestKeyLoginAmbiguityRequiresExplicitAccountAndConfigIsolation(t *testing.T) {
	db, _ := store.Open(":memory:")
	defer db.Close()
	a, _ := db.IdentityAccount("test", "a")
	b, _ := db.IdentityAccount("test", "b")
	server := httptest.NewUnstartedServer(nil)
	origin := "https://" + server.Listener.Addr().String()
	server.Config.Handler = relay.HandlerWithConfig(db, relay.Config{Origin: origin})
	server.StartTLS()
	defer server.Close()
	key := fixtureKey(t, false)
	other := fixtureKey(t, false)
	defer key.Clear()
	defer other.Clear()
	for _, account := range []string{a, b} {
		if err := db.AddAccountDevice(account, origin, key.Public, "same key"); err != nil {
			t.Fatal(err)
		}
	}
	db.AddAccountDevice(b, origin, other.Public, "other key")
	path := filepath.Join(t.TempDir(), "key")
	os.WriteFile(path, key.Private, 0600)
	otherPath := filepath.Join(t.TempDir(), "other-key")
	os.WriteFile(otherPath, other.Private, 0600)
	cfgPath := filepath.Join(t.TempDir(), "config")
	var out, diag bytes.Buffer
	cli := CLI{ConfigPath: cfgPath, HTTP: server.Client(), Out: &out, Err: &diag}
	if cli.Run(context.Background(), []string{"--server", origin, "list", "--key", path}) == 0 || !strings.Contains(diag.String(), "--account") {
		t.Fatal("missing actionable ambiguity", diag.String())
	}
	for _, account := range []string{a, b} {
		diag.Reset()
		if cli.Run(context.Background(), []string{"--server", origin, "device", "list", "--key", path, "--account", account}) != 0 {
			t.Fatal(diag.String())
		}
		cfg, _ := LoadConfig(cfgPath)
		if cfg.Account != account || cfg.Pin.Account != account {
			t.Fatal("account scope reused", cfg)
		}
	}
	diag.Reset()
	if cli.Run(context.Background(), []string{"--server", origin, "list", "--key", otherPath}) != 0 {
		t.Fatal("key switch", diag.String())
	}
	cfg, _ := LoadConfig(cfgPath)
	if cfg.Fingerprint != other.Fingerprint || cfg.Account != b || cfg.Pin.Revision != 2 || cfg.Pin.Account != b {
		t.Fatal("same-account observations lost on key switch", cfg)
	}
}

func TestKeySwitchRetainsObservedAccountRoster(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	account, _ := db.IdentityAccount("test", "key-switch-observation")
	server := httptest.NewUnstartedServer(nil)
	origin := "https://" + server.Listener.Addr().String()
	first, second := fixtureKey(t, false), fixtureKey(t, false)
	defer first.Clear()
	defer second.Clear()
	for _, key := range []*Key{first, second} {
		if err := db.AddAccountDevice(account, origin, key.Public, "web-added"); err != nil {
			t.Fatal(err)
		}
	}
	stale, err := db.Roster(account, origin)
	if err != nil {
		t.Fatal(err)
	}
	// Preserve a valid earlier snapshot, then observe a newer revision.
	third := fixtureKey(t, false)
	defer third.Clear()
	if err := db.AddAccountDevice(account, origin, third.Public, "later"); err != nil {
		t.Fatal(err)
	}
	var replay atomic.Bool
	handler := relay.HandlerWithConfig(db, relay.Config{Origin: origin})
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if replay.Load() && r.Method == "GET" && r.URL.Path == "/api/v1/devices" {
			json.NewEncoder(w).Encode(stale)
			return
		}
		handler.ServeHTTP(w, r)
	})
	server.StartTLS()
	defer server.Close()
	keyPaths := []string{filepath.Join(t.TempDir(), "first"), filepath.Join(t.TempDir(), "second")}
	for index, key := range []*Key{first, second} {
		if err := os.WriteFile(keyPaths[index], key.Private, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, diag bytes.Buffer
	cli := CLI{ConfigPath: filepath.Join(t.TempDir(), "config"), HTTP: server.Client(), Out: &out, Err: &diag}
	if cli.Run(context.Background(), []string{"--server", origin, "device", "list", "--key", keyPaths[0]}) != 0 {
		t.Fatal(diag.String())
	}
	replay.Store(true)
	diag.Reset()
	out.Reset()
	if cli.Run(context.Background(), []string{"--server", origin, "device", "list", "--key", keyPaths[1]}) == 0 || !strings.Contains(diag.String(), "rollback") {
		t.Fatal("same-account key switch accepted an observed rollback", diag.String())
	}
	if out.Len() != 0 {
		t.Fatal("conflicting roster was displayed")
	}
}
