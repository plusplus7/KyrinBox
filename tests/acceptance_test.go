package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"kyrinbox/internal/client"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNearLimitCiphertextOnlySingleRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.db")
	s, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	var mu sync.Mutex
	var requests [][]byte
	counts := map[string]int{}
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	var app http.Handler
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			t.Error(e)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		mu.Lock()
		requests = append(requests, raw)
		counts[r.Method+" "+r.URL.Path]++
		mu.Unlock()
		app.ServeHTTP(w, r)
	}))
	ts.StartTLS()
	defer ts.Close()
	app = relay.HandlerWithConfig(s, relay.Config{Origin: ts.URL})
	c, e := client.New(ts.URL, ts.Client())
	if e != nil {
		t.Fatal(e)
	}
	plaintext := bytes.Repeat([]byte("CONFIDENTIAL-HEADLESS-TEXT-"), 44000)[:1<<20]
	start := time.Now()
	shared, e := c.Share(context.Background(), plaintext)
	if e != nil {
		t.Fatal(e)
	}
	// The sender has no remaining connection or process requirement.
	receiver, e := client.New(ts.URL, ts.Client())
	if e != nil {
		t.Fatal(e)
	}
	got, e := receiver.Claim(context.Background(), shared.Receipt.Text(), nil)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatal("text changed")
	}
	elapsed := time.Since(start)
	key, _, e := shared.Receipt.Keys()
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	secret := strings.Join(shared.Receipt.Words, "-")
	mu.Lock()
	defer mu.Unlock()
	if counts["POST /api/v1/shares"] != 1 || counts["POST /api/v1/shares/"+shared.Receipt.ID+"/claim"] != 1 {
		t.Fatal("more than one body transfer", counts)
	}
	paths, e := filepath.Glob(path + "*")
	if e != nil {
		t.Fatal(e)
	}
	var rawDB []byte
	for _, p := range paths {
		v, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		rawDB = append(rawDB, v...)
	}
	for _, raw := range append(requests, rawDB, logs.Bytes()) {
		for _, sensitive := range [][]byte{[]byte("CONFIDENTIAL-HEADLESS-TEXT-"), []byte(secret), key, []byte(base64.StdEncoding.EncodeToString(key))} {
			if bytes.Contains(raw, sensitive) {
				t.Fatal("plaintext, receipt or decryption key reached server")
			}
		}
	}
	hash := sha256.Sum256(got)
	t.Logf("round trip bytes=%d elapsed=%s throughput=%.2f MiB/s digest=%x", len(plaintext), elapsed, float64(len(plaintext))/(1<<20)/elapsed.Seconds(), hash)
}
