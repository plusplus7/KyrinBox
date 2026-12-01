// A local TLS integration fixture. Never included in the KyrinBox server binary.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"kyrinbox/internal/trust"
	console "kyrinbox/web"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	s, e := store.Open(":memory:")
	must(e)
	defer s.Close()
	port := os.Getenv("KYRIN_TEST_PORT")
	if port == "" {
		port = "9443"
	}
	address := net.JoinHostPort("127.0.0.1", port)
	origin := "https://" + address
	account, e := s.IdentityAccount("fixture", "browser")
	must(e)
	keys := []any{}
	_, ed, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	rsaKey, e := rsa.GenerateKey(rand.Reader, 2048)
	must(e)
	keys = append(keys, ed, rsaKey)
	fixtures := []map[string]string{}
	publicKeys := []string{}
	fingerprints := []string{}
	previous := ""
	publish := func(id, text string) {
		body, env, e := cryptobox.Encrypt(origin, id, []byte(text), publicKeys)
		must(e)
		envelopes := map[string][]byte{}
		for i, fp := range fingerprints {
			envelopes[fp] = env[i]
		}
		must(s.Publish(account, store.Publication{Body: body, Epoch: 1, RosterRevision: int64(len(publicKeys)), Envelopes: envelopes, Provenance: "unsigned-account"}, time.Now()))
	}
	var old ssh.Signer
	for i, key := range keys {
		signer, e := ssh.NewSignerFromKey(key)
		must(e)
		if i == 0 {
			old = signer
		}
		fp := ssh.FingerprintSHA256(signer.PublicKey())
		pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
		block, e := ssh.MarshalPrivateKeyWithPassphrase(key, "PUBLIC TEST KEY - NEVER USE", []byte("fixture-pass"))
		must(e)
		fixtures = append(fixtures, map[string]string{"private": string(pem.EncodeToMemory(block)), "public": pub, "fingerprint": fp, "passphrase": "fixture-pass"})
		event := trust.Event{Version: 1, Instance: origin, Account: account, Epoch: 1, Revision: int64(i + 1), Previous: previous, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fingerprintsOr(fp, fingerprints)}
		if i == 0 {
			must(trust.SignEvent(&event, signer))
			must(s.RegisterDevice(account, pub, "Old Ed25519", true, &event))
		} else {
			event.Action = "add"
			must(trust.SignEvent(&event, old))
			must(s.RegisterDevice(account, pub, "New RSA", false, nil))
			must(s.ApproveDevice(account, fp, fingerprints[0], origin, event))
		}
		previous = trust.EventHash(event)
		publicKeys = append(publicKeys, pub)
		fingerprints = append(fingerprints, fp)
		if i == 0 {
			publish("locked-history", "old history fixture\n")
		}
	}
	publish("fixture-entry", "native encrypted browser preview\n世界\n")
	publish("swap-entry", "unintended body B\n")
	for i := 0; i < 105; i++ {
		publish(fmt.Sprintf("page-%03d", i), "pagination encrypted fixture")
	}
	handler := relay.HandlerWithConfig(s, relay.Config{Origin: origin})
	static := console.Handler()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /test/inbox-selection", inboxSelectionFixture(s, origin))
	mux.HandleFunc("GET /test/core-vectors.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, `importScripts("/assets/kyrin-core.js");
const ready = createKyrinCore({ locateFile: name => "/assets/" + name });
onmessage = async ({data}) => {
 try {
  const core = await ready;
  const result = core.kyrinAEAD(data.encrypt, data.key, data.nonce, data.input, data.aad);
  postMessage({ result });
 } catch (e) { postMessage({ error: String(e) }); }
};`)
	})
	mux.HandleFunc("GET /test/login", func(w http.ResponseWriter, r *http.Request) {
		selectedAccount := account
		if name := r.URL.Query().Get("account"); name != "" {
			var err error
			selectedAccount, err = s.IdentityAccount("fixture", name)
			must(err)
		}
		token, _, err := s.NewCredential(selectedAccount, true, time.Now())
		must(err)
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_session", Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /test/fixture", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": fixtures, "root": fingerprints[0], "account": account})
	})
	// Simulate the independent trusted terminal channel, never a production API.
	mux.HandleFunc("GET /test/confirmation", func(w http.ResponseWriter, r *http.Request) {
		roster, err := s.Roster(account, origin)
		must(err)
		exporter := r.URL.Query().Get("exporter")
		if exporter == "" {
			exporter = fingerprints[0]
		}
		code, err := trust.ExportConfirmation(roster, trust.PinFromRoster(roster), exporter)
		if err != nil {
			http.Error(w, "inactive test exporter", 400)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"code": code})
	})
	mux.HandleFunc("GET /test/swapped-entry", func(w http.ResponseWriter, r *http.Request) {
		entry, err := s.ReadEntry(account, "swap-entry", fingerprints[0])
		must(err)
		json.NewEncoder(w).Encode(entry)
	})
	qqHandler, qqAuthorize, closeQQ := qqFixture(s, origin)
	defer closeQQ()
	mux.HandleFunc("GET /test/qq-authorize", qqAuthorize)
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, e := r.Cookie("__Host-fixture_qq"); e == nil && c.Value == "1" {
			qqHandler.ServeHTTP(w, r)
		} else {
			handler.ServeHTTP(w, r)
		}
	}))
	mux.Handle("/", static)
	server := httptest.NewUnstartedServer(mux)
	server.Listener.Close()
	server.Listener, e = net.Listen("tcp", address)
	must(e)
	server.StartTLS()
	mux.HandleFunc("GET /test/cert", func(w http.ResponseWriter, r *http.Request) {
		w.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	})
	defer server.Close()
	fmt.Println("Browser integration fixture ready")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig
}
func fingerprintsOr(fallback string, values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return fallback
}
