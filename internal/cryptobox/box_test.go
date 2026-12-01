package cryptobox

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"testing"
)

func keyFixture(t *testing.T, kind string, encrypted bool) ([]byte, string) {
	t.Helper()
	var key any
	var err error
	if kind == "rsa" {
		key, err = rsa.GenerateKey(rand.Reader, 2048)
	} else {
		_, key, err = ed25519.GenerateKey(rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if encrypted {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "test", []byte("fixture-pass"))
	} else {
		block, err = ssh.MarshalPrivateKey(key, "test")
	}
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(block), string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
}
func TestSSHEnvelopeRoundTrip(t *testing.T) {
	for _, kind := range []string{"ed25519", "rsa"} {
		for _, encrypted := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "-plain", true: "-encrypted"}[encrypted], func(t *testing.T) {
				private, public := keyFixture(t, kind, encrypted)
				pass := []byte(nil)
				if encrypted {
					pass = []byte("fixture-pass")
				}
				identity, err := ParseIdentity(private, pass)
				if err != nil {
					t.Fatal(err)
				}
				recipient, err := ParseRecipient(public)
				if err != nil {
					t.Fatal(err)
				}
				sealed, err := SealKey([]byte("01234567890123456789012345678901"), recipient)
				if err != nil {
					t.Fatal(err)
				}
				got, err := OpenKey(sealed, identity)
				if err != nil || string(got) != "01234567890123456789012345678901" {
					t.Fatalf("decrypt: %v", err)
				}
				if encrypted {
					if _, err := ParseIdentity(private, []byte("wrong")); err == nil {
						t.Fatal("wrong passphrase accepted")
					}
				}
			})
		}
	}
}
func TestUnsupportedSSHKeysRejected(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	if _, err := ParseRecipient(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))); err == nil {
		t.Fatal("ECDSA accepted")
	}
	key2, _ := rsa.GenerateKey(rand.Reader, 1024)
	signer2, _ := ssh.NewSignerFromKey(key2)
	if _, err := ParseRecipient(string(ssh.MarshalAuthorizedKey(signer2.PublicKey()))); err == nil {
		t.Fatal("weak RSA accepted")
	}
	block, _ := ssh.MarshalPrivateKey(key, "test")
	if _, err := ParseIdentity(pem.EncodeToMemory(block), nil); err == nil {
		t.Fatal("unsupported identity accepted")
	}
}
func TestBodyBindingsAndHistoricalGrant(t *testing.T) {
	old, oldpub := keyFixture(t, "ed25519", false)
	newkey, newpub := keyFixture(t, "rsa", false)
	body, envelopes, err := Encrypt("https://clip.example", "entry-1", []byte("hello\n世界\n"), []string{oldpub})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(body, envelopes[0], newkey, nil); err == nil {
		t.Fatal("new device read history")
	}
	got, err := Decrypt(body, envelopes[0], old, nil)
	if err != nil || string(got) != "hello\n世界\n" {
		t.Fatal("round trip", err)
	}
	grant, err := Rewrap(body, envelopes[0], old, nil, newpub)
	if err != nil {
		t.Fatal(err)
	}
	got, err = Decrypt(body, grant, newkey, nil)
	if err != nil || string(got) != "hello\n世界\n" {
		t.Fatal("grant", err)
	}
	altered := body
	altered.ID = "entry-2"
	if got, err = Decrypt(altered, grant, newkey, nil); err == nil || len(got) > 0 {
		t.Fatal("ID substitution")
	}
	altered = body
	altered.Instance = "https://other.example"
	if got, err = Decrypt(altered, grant, newkey, nil); err == nil || len(got) > 0 {
		t.Fatal("instance substitution")
	}
	altered = body
	altered.Ciphertext = bytes.Clone(body.Ciphertext)
	altered.Ciphertext[0] ^= 1
	if got, err = Decrypt(altered, grant, newkey, nil); err == nil || len(got) > 0 {
		t.Fatal("corruption exposed plaintext")
	}
	altered = body
	altered.Ciphertext = altered.Ciphertext[:3]
	if got, err = Decrypt(altered, grant, newkey, nil); err == nil || len(got) > 0 {
		t.Fatal("truncation exposed plaintext")
	}
	_, other, err := Encrypt("https://clip.example", "entry-2", []byte("other"), []string{oldpub})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Decrypt(body, other[0], old, nil); err == nil {
		t.Fatal("swapped envelope")
	}
}

func TestRejectUnboundedMetadataAndBodyBeforeKeyParsing(t *testing.T) {
	_, pub := keyFixture(t, "ed25519", false)
	if _, _, err := Encrypt("https://clip.example", string(bytes.Repeat([]byte("x"), 5000)), []byte("text"), []string{pub}); err == nil {
		t.Fatal("oversized metadata produced undecryptable entry")
	}
	b := protocol.Body{Version: 1, Instance: "https://clip.example", ID: "id", Nonce: make([]byte, 12), Ciphertext: make([]byte, MaxText+17)}
	if _, err := Rewrap(b, nil, nil, nil, pub); err == nil || err.Error() != "invalid encrypted body" {
		t.Fatalf("body limit not enforced before key parsing: %v", err)
	}
}

//go:embed testdata/interop.json
var interopFixture []byte

func TestNativeWASMFixture(t *testing.T) {
	raw := interopFixture
	var f struct {
		Private  []byte
		Envelope []byte
		Body     protocol.Body
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	got, err := Decrypt(f.Body, f.Envelope, f.Private, nil)
	if err != nil || string(got) != "native to WASM\n原样文本\n" {
		t.Fatalf("interop: %s %v", got, err)
	}
}
