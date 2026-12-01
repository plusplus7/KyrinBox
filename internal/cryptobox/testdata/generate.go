// Run from the repository root. Generates PUBLIC TEST-ONLY private key material.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"os"
)

func main() {
	_, key, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	block, e := ssh.MarshalPrivateKey(key, "PUBLIC TEST FIXTURE - NEVER USE")
	must(e)
	signer, e := ssh.NewSignerFromKey(key)
	must(e)
	body, envelopes, e := cryptobox.Encrypt("https://clip.example", "interop", []byte("native to WASM\n原样文本\n"), []string{string(ssh.MarshalAuthorizedKey(signer.PublicKey()))})
	must(e)
	v := struct {
		Private  []byte
		Envelope []byte
		Body     protocol.Body
	}{pem.EncodeToMemory(block), envelopes[0], body}
	raw, e := json.MarshalIndent(v, "", "  ")
	must(e)
	must(os.WriteFile("internal/cryptobox/testdata/interop.json", raw, 0644))
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
