package client

import (
	"bytes"
	"context"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineSenderRoundTripAndConsumedClaim(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "shares.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	server := shareServer(s)
	defer server.Close()
	sender, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	text := []byte("秘密\nline two\n\n")
	shared, err := sender.Share(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	sender = nil // receipt alone is enough after sender exits
	receiver, _ := New(server.URL, server.Client())
	actual, err := receiver.Claim(context.Background(), shared.Receipt.Text(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, text) {
		t.Fatalf("text changed: %q", actual)
	}
	if _, err = receiver.Claim(context.Background(), shared.Receipt.Link(), nil); err == nil {
		t.Fatal("consumed share released again")
	}
}

func TestShareRejectsInvalidTextBeforeRequest(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++ }))
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	for _, text := range [][]byte{{0xff}, bytes.Repeat([]byte("a"), (1<<20)+1)} {
		if _, err := c.Share(context.Background(), text); err == nil {
			t.Fatal("invalid text accepted")
		}
	}
	if requests != 0 {
		t.Fatal("invalid text published")
	}
}

func TestClaimRefusesForeignOriginAndRedirectWithoutCredentialLeak(t *testing.T) {
	hits := 0
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer target.Close()
	foreign := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL+"/steal", 307) }))
	defer foreign.Close()
	// Use a successful upload response to obtain a locally generated receipt.
	upload := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
	}))
	defer upload.Close()
	c, _ := New(upload.URL, upload.Client())
	shared, err := c.Share(context.Background(), []byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	shared.Receipt.Origin = foreign.URL
	if _, err = c.Claim(context.Background(), shared.Receipt.Text(), nil); err == nil {
		t.Fatal("unconfirmed origin accepted")
	}
	if _, err = c.Claim(context.Background(), shared.Receipt.Text(), func(origin string) bool { return true }); err == nil {
		t.Fatal("redirect followed")
	}
	if hits != 0 {
		t.Fatal("credential reached redirect target")
	}
}

func TestClaimMakesOneAttemptOnInterruptedResponse(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/shares" {
			w.WriteHeader(201)
			return
		}
		calls++
		w.Header().Set("Content-Length", "200")
		w.Write([]byte("short"))
	}))
	defer server.Close()
	c, _ := New(server.URL, server.Client())
	shared, err := c.Share(context.Background(), []byte("test"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Claim(context.Background(), shared.Receipt.Text(), nil)
	if err == nil || !strings.Contains(err.Error(), "unrecoverable") {
		t.Fatalf("missing interruption warning: %v", err)
	}
	if calls != 1 {
		t.Fatalf("retried claim %d times", calls)
	}
}

func shareServer(s *store.Store) *httptest.Server {
	server := httptest.NewUnstartedServer(nil)
	origin := "https://" + server.Listener.Addr().String()
	server.Config.Handler = relay.HandlerWithConfig(s, relay.Config{Origin: origin})
	server.StartTLS()
	return server
}
