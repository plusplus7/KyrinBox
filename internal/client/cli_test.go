package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"kyrinbox/internal/receipt"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIPipedShareClaimKeepsStdoutClean(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	server := shareServer(s)
	defer server.Close()
	config := filepath.Join(t.TempDir(), "config.json")
	var stdout, stderr bytes.Buffer
	app := CLI{In: strings.NewReader("秘密\nnewlines\n\n"), Out: &stdout, Err: &stderr, HTTP: server.Client(), ConfigPath: config, Prompt: func(label string, secret bool) ([]byte, error) { t.Fatal("unexpected prompt"); return nil, nil }}
	if code := app.Run(context.Background(), []string{"--server", server.URL, "share"}); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	r := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(r, "kyrin1 ") {
		t.Fatalf("receipt stdout polluted: %q", r)
	}
	stdout.Reset()
	stderr.Reset()
	app.In = strings.NewReader("payload must not be consumed")
	app.Prompt = func(label string, secret bool) ([]byte, error) {
		if !secret {
			t.Fatal("receipt echoed")
		}
		return []byte(r), nil
	}
	if code := app.Run(context.Background(), []string{"--server", server.URL, "claim"}); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if stdout.String() != "秘密\nnewlines\n\n" {
		t.Fatalf("stdout=%q", stdout.String())
	}
}
func TestCLIExplicitFileAndInvalidInputNeverPublishes(t *testing.T) {
	s, _ := store.Open(filepath.Join(t.TempDir(), "test.db"))
	defer s.Close()
	server := shareServer(s)
	defer server.Close()
	file := filepath.Join(t.TempDir(), "input.txt")
	os.WriteFile(file, []byte("file text\n"), 0600)
	var out, diag bytes.Buffer
	app := CLI{In: strings.NewReader("wrong stdin"), Out: &out, Err: &diag, HTTP: server.Client(), ConfigPath: filepath.Join(t.TempDir(), "cfg")}
	if app.Run(context.Background(), []string{"--server", server.URL, "share", "--file", file}) != 0 {
		t.Fatal(diag.String())
	}
	r := out.String()
	c, _ := New(server.URL, server.Client())
	text, err := c.Claim(context.Background(), r, nil)
	if err != nil || string(text) != "file text\n" {
		t.Fatalf("%q %v", text, err)
	}
	out.Reset()
	app.In = bytes.NewReader([]byte{0xff})
	if app.Run(context.Background(), []string{"--server", server.URL, "share"}) == 0 || out.Len() != 0 {
		t.Fatal("invalid UTF8 succeeded")
	}
}
func TestConfigDoesNotExposeCredentialAndIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	cfg := Config{Origin: "https://example.com", Credential: "very secret", Account: "owner"}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode %v", info.Mode())
	}
	loaded, err := LoadConfig(path)
	if err != nil || loaded.Credential != cfg.Credential {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	app := CLI{In: strings.NewReader(""), Out: &out, Err: &diag, ConfigPath: path}
	if app.Run(context.Background(), []string{"config", "show"}) != 0 {
		t.Fatal(diag.String())
	}
	if strings.Contains(out.String(), "very secret") {
		t.Fatal("credential exposed")
	}
}
func TestOutputFileIsNeverSilentlyOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output")
	os.WriteFile(path, []byte("existing"), 0600)
	if err := writeOutput(nil, path, []byte("new")); err == nil {
		t.Fatal("overwrote output")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "existing" {
		t.Fatal("file changed")
	}
}
func TestCLILoginSavesCredentialWithoutPrintingIt(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/login/start" {
			json.NewEncoder(w).Encode(LoginChallenge{ID: "id", PollSecret: "poll", ApprovalCode: "ABCD", VerificationURI: "https://example.com/approve", ExpiresAt: time.Now().Add(time.Minute)})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"credential": "private-credential", "account": "owner"})
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "config")
	var out, diag bytes.Buffer
	app := CLI{ConfigPath: path, Out: &out, Err: &diag, HTTP: server.Client()}
	if app.Run(context.Background(), []string{"--server", server.URL, "login"}) != 0 {
		t.Fatal(diag.String())
	}
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Credential != "private-credential" || cfg.Origin != server.URL {
		t.Fatal("login not saved", err)
	}
	if strings.Contains(out.String()+diag.String(), "private-credential") || strings.Contains(out.String()+diag.String(), "poll") {
		t.Fatal("secret printed")
	}
}
func TestClaimExistingOutputDoesNotConsumeShare(t *testing.T) {
	s, _ := store.Open(filepath.Join(t.TempDir(), "shares.db"))
	defer s.Close()
	server := shareServer(s)
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	shared, err := c.Share(context.Background(), []byte("preserved"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "output")
	os.WriteFile(path, []byte("existing"), 0600)
	var out, diag bytes.Buffer
	app := CLI{HTTP: server.Client(), ConfigPath: filepath.Join(t.TempDir(), "config"), Out: &out, Err: &diag, Prompt: func(string, bool) ([]byte, error) { return []byte(shared.Receipt.Text()), nil }}
	if app.Run(context.Background(), []string{"--server", server.URL, "claim", "--output", path}) == 0 {
		t.Fatal("overwrote output")
	}
	text, err := c.Claim(context.Background(), shared.Receipt.Text(), nil)
	if err != nil || string(text) != "preserved" {
		t.Fatal("share consumed before output opened", err)
	}
}
func TestShareSavesQRAndDeletionCredentialThenCancels(t *testing.T) {
	s, _ := store.Open(filepath.Join(t.TempDir(), "shares.db"))
	defer s.Close()
	server := shareServer(s)
	defer server.Close()
	dir := t.TempDir()
	qr := filepath.Join(dir, "receipt.png")
	del := filepath.Join(dir, "delete.secret")
	var out, diag bytes.Buffer
	app := CLI{HTTP: server.Client(), ConfigPath: filepath.Join(dir, "config"), In: strings.NewReader("text"), Out: &out, Err: &diag}
	if app.Run(context.Background(), []string{"--server", server.URL, "share", "--qr", qr, "--delete-secret-file", del}) != 0 {
		t.Fatal(diag.String())
	}
	image, err := os.ReadFile(qr)
	if err != nil || !bytes.HasPrefix(image, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("missing QR PNG", err)
	}
	r, err := receipt.Parse(out.String())
	if err != nil {
		t.Fatal(err)
	}
	if app.Run(context.Background(), []string{"--server", server.URL, "delete", "--share", r.ID, "--delete-secret-file", del}) != 0 {
		t.Fatal(diag.String())
	}
	c, _ := New(server.URL, server.Client())
	if _, err = c.Claim(context.Background(), r.Text(), nil); err == nil {
		t.Fatal("cancelled share remains")
	}
}
func TestReceiveFlagsAcceptLeadingDashOpaqueID(t *testing.T) {
	f := flags("receive", io.Discard)
	key := f.String("key", "", "key")
	args := []string{"--key", "private.key", "-AAAAAAAAAAAAAAAAAAAAA"}
	if e := parseEntryFlags(f, args); e != nil {
		t.Fatal(e)
	}
	if *key != "private.key" || len(f.Args()) != 1 || f.Arg(0) != "-AAAAAAAAAAAAAAAAAAAAA" {
		t.Fatal("opaque ID parsed as flag")
	}
}
func TestHelpExitsSuccessfullyWithoutNetwork(t *testing.T) {
	var out, diagnostics bytes.Buffer
	cli := CLI{ConfigPath: filepath.Join(t.TempDir(), "cfg.json"), Out: &out, Err: &diagnostics}
	if code := cli.Run(context.Background(), []string{"--help"}); code != 0 {
		t.Fatal("help failed", code)
	}
	if out.Len() != 0 || !strings.Contains(diagnostics.String(), "Usage") {
		t.Fatal("help output missing")
	}
}
