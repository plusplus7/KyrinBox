package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"time"

	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/store"
	"kyrinbox/internal/trust"
)

func inboxSelectionFixture(s *store.Store, origin string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Every case has its own account, key, ciphertext and session.
		account, err := s.IdentityAccount("inbox-selection", rand.Text())
		must(err)
		_, key, err := ed25519.GenerateKey(rand.Reader)
		must(err)
		signer, err := ssh.NewSignerFromKey(key)
		must(err)
		pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
		fp := ssh.FingerprintSHA256(signer.PublicKey())
		event := trust.Event{Version: 1, Instance: origin, Account: account, Epoch: 1, Revision: 1, Action: "root", Fingerprint: fp, PublicKey: pub, Signer: fp}
		must(trust.SignEvent(&event, signer))
		must(s.RegisterDevice(account, pub, "Synthetic key", true, &event))
		now := time.Now()
		for i, id := range []string{"charlie-entry", "bravo-entry", "alpha-entry"} {
			body, envelopes, err := cryptobox.Encrypt(origin, id, []byte("Synthetic plaintext for "+id+"\n世界"), []string{pub})
			must(err)
			must(s.Publish(account, store.Publication{
				Body: body, Epoch: 1, RosterRevision: 1,
				Envelopes: map[string][]byte{fp: envelopes[0]}, Provenance: "unsigned-account",
			}, now.Add(time.Duration(i)*time.Second)))
		}
		const pass = "fixture-pass"
		block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "PUBLIC TEST KEY - NEVER USE", []byte(pass))
		must(err)
		token, _, err := s.NewCredential(account, true, now)
		must(err)
		http.SetCookie(w, &http.Cookie{Name: "__Host-kyrin_session", Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
		must(json.NewEncoder(w).Encode(map[string]string{
			"account": account, "fingerprint": fp, "private": string(pem.EncodeToMemory(block)), "passphrase": pass,
		}))
	}
}
