package tests

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/client"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// isolatedTransport simulates a private device's outbound firewall. Each virtual
// network owns an independent connection pool and can reach only the relay. It
// does not claim to emulate a real operating-system NAT or network namespace.
func isolatedTransport(ts *httptest.Server, denied *atomic.Int32) *http.Client {
	transport := ts.Client().Transport.(*http.Transport).Clone()
	allowed := ts.Listener.Addr().String()
	dial := net.Dialer{Timeout: time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != allowed {
			denied.Add(1)
			return nil, errors.New("isolated network denies peer address")
		}
		return dial.DialContext(ctx, network, address)
	}
	return &http.Client{Transport: transport, Timeout: 5 * time.Second}
}
func isolatedKey(t *testing.T) *client.Key {
	t.Helper()
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	block, e := ssh.MarshalPrivateKey(key, "public test only")
	if e != nil {
		t.Fatal(e)
	}
	v, e := client.UnlockKey(pem.EncodeToMemory(block), nil)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestOutboundOnlyIsolatedNetworks(t *testing.T) {
	ctx := context.Background()
	s, e := store.Open(filepath.Join(t.TempDir(), "relay.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var app http.Handler
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { app.ServeHTTP(w, r) }))
	defer ts.Close()
	app = relay.HandlerWithConfig(s, relay.Config{Origin: ts.URL})
	var deniedA, deniedB atomic.Int32
	aHTTP, bHTTP := isolatedTransport(ts, &deniedA), isolatedTransport(ts, &deniedB)
	for i, h := range []*http.Client{aHTTP, bHTTP} {
		if _, e = h.Get([]string{"https://10.20.0.2/", "https://10.10.0.2/"}[i]); e == nil {
			t.Fatal("virtual peer reachable")
		}
	}
	if deniedA.Load() != 1 || deniedB.Load() != 1 {
		t.Fatal("network simulator did not enforce isolation")
	}
	sender, _ := client.New(ts.URL, aHTTP)
	share, e := sender.Share(ctx, []byte("offline sender through relay"))
	if e != nil {
		t.Fatal(e)
	}
	sender = nil
	aHTTP.CloseIdleConnections()
	receiver, _ := client.New(ts.URL, bHTTP)
	text, e := receiver.Claim(ctx, share.Receipt.Text(), nil)
	if e != nil || string(text) != "offline sender through relay" {
		t.Fatal("asynchronous isolated delivery", e)
	}
	var anonOut, anonErr bytes.Buffer
	anon := &client.CLI{HTTP: aHTTP, ConfigPath: filepath.Join(t.TempDir(), "anonymous.json"), In: strings.NewReader("CLI offline sender"), Out: &anonOut, Err: &anonErr}
	if code := anon.Run(ctx, []string{"--server", ts.URL, "share"}); code != 0 {
		t.Fatal(e)
	}
	receiptFile := filepath.Join(t.TempDir(), "receipt.secret")
	if e = os.WriteFile(receiptFile, bytes.TrimSpace(anonOut.Bytes()), 0600); e != nil {
		t.Fatal(e)
	}
	anon = nil
	aHTTP.CloseIdleConnections()
	var anonReceived bytes.Buffer
	claimCLI := &client.CLI{HTTP: bHTTP, ConfigPath: filepath.Join(t.TempDir(), "receiver.json"), Out: &anonReceived, Err: &anonErr}
	if code := claimCLI.Run(ctx, []string{"--server", ts.URL, "claim", "--receipt-file", receiptFile}); code != 0 || anonReceived.String() != "CLI offline sender" {
		t.Fatal("isolated CLI receipt", e)
	}
	account, e := s.IdentityAccount("github", "isolated-user")
	if e != nil {
		t.Fatal(e)
	}
	token, csrf, e := s.NewCredential(account, true, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	ka, kb := isolatedKey(t), isolatedKey(t)
	defer ka.Clear()
	defer kb.Clear()
	// Public keys are admitted by a browser session; neither isolated terminal pairs or logs in.
	for _, key := range []*client.Key{ka, kb} {
		raw, _ := json.Marshal(map[string]string{"public_key": key.Public, "name": "isolated terminal"})
		request, _ := http.NewRequest("POST", ts.URL+"/api/v1/devices", bytes.NewReader(raw))
		request.AddCookie(&http.Cookie{Name: "__Host-kyrin_session", Value: token})
		request.Header.Set("X-CSRF-Token", csrf)
		response, err := aHTTP.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 201 {
			t.Fatal("browser admission", response.StatusCode)
		}
	}
	dir := t.TempDir()
	keyA, keyB := filepath.Join(dir, "a.key"), filepath.Join(dir, "b.key")
	if e = os.WriteFile(keyA, ka.Private, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(keyB, kb.Private, 0600); e != nil {
		t.Fatal(e)
	}
	ca := client.Config{Origin: ts.URL, KeyPath: keyA}
	cb := client.Config{Origin: ts.URL, KeyPath: keyB}
	cfgA, cfgB := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	if e = client.SaveConfig(cfgA, ca); e != nil {
		t.Fatal(e)
	}
	if e = client.SaveConfig(cfgB, cb); e != nil {
		t.Fatal(e)
	}
	var sent, received, diagnostics bytes.Buffer
	sendCLI := &client.CLI{HTTP: aHTTP, ConfigPath: cfgA, In: strings.NewReader("permanent via relay"), Out: &sent, Err: &diagnostics}
	if code := sendCLI.Run(ctx, []string{"send"}); code != 0 {
		t.Fatal(diagnostics.String())
	}
	id := strings.TrimSpace(sent.String())
	sendCLI = nil
	aHTTP.CloseIdleConnections()
	receiveCLI := &client.CLI{HTTP: bHTTP, ConfigPath: cfgB, Out: &received, Err: &diagnostics}
	if code := receiveCLI.Run(ctx, []string{"receive", id}); code != 0 || received.String() != "permanent via relay" {
		t.Fatal("registered isolated CLI delivery", diagnostics.String())
	}

}
