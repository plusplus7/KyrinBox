package cryptobox

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"testing"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/sshcore"
)

// Preserve real native full-file operations but make falling back to the stanza
// API observable: a dispatch regression would return these errors.
type fullFileRecipient struct {
	age.Recipient
	seal func([]byte) ([]byte, error)
}

func (r fullFileRecipient) Wrap([]byte) ([]*age.Stanza, error) {
	return nil, errors.New("unexpected Go age stanza encryption")
}
func (r fullFileRecipient) Seal(p []byte) ([]byte, error) { return r.seal(p) }

type fullFileIdentity struct {
	age.Identity
	open func([]byte) ([]byte, error)
}

func (i fullFileIdentity) Unwrap([]*age.Stanza) ([]byte, error) {
	return nil, errors.New("unexpected Go age stanza decryption")
}
func (i fullFileIdentity) Open(p []byte) ([]byte, error) { return i.open(p) }
func TestKeyEnvelopeUsesNativeFullFileOperations(t *testing.T) {
	if sshcore.Backend == "go-ssh-compatibility" {
		t.Skip("native full-file dispatch")
	}
	private, public := keyFixture(t, "ed25519", true)
	r, err := ParseRecipient(public)
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(r)
	i, err := ParseIdentity(private, []byte("fixture-pass"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(i)
	s, ok := r.(interface{ Seal([]byte) ([]byte, error) })
	if !ok {
		t.Fatal("native full-file Seal absent")
	}
	o, ok := i.(interface{ Open([]byte) ([]byte, error) })
	if !ok {
		t.Fatal("native full-file Open absent")
	}
	sealed, err := SealKey([]byte("native dispatch"), fullFileRecipient{r, s.Seal})
	if err != nil {
		t.Fatal(err)
	}
	got, err := OpenKey(sealed, fullFileIdentity{i, o.Open})
	if err != nil || string(got) != "native dispatch" {
		t.Fatalf("native dispatch: %v", err)
	}
}
func TestKeyEnvelopeBinaryPassphraseFallback(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pass := []byte{'a', 0, 'b'}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "test", pass)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	i, err := ParseIdentity(pem.EncodeToMemory(block), pass)
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(i)
	r, err := ParseRecipient(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(r)
	sealed, err := SealKey([]byte("binary passphrase"), r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OpenKey(sealed, i)
	if err != nil || string(got) != "binary passphrase" {
		t.Fatalf("fallback interoperability: %v", err)
	}
}
func TestKeyEnvelopeBounds(t *testing.T) {
	private, public := keyFixture(t, "ed25519", false)
	r, err := ParseRecipient(public)
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(r)
	i, err := ParseIdentity(private, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeNative(i)
	if got, err := SealKey(bytes.Repeat([]byte{1}, 4097), r); err == nil || got != nil {
		t.Fatal("oversized plaintext accepted")
	}
	if got, err := OpenKey(make([]byte, 65537), i); err == nil || got != nil {
		t.Fatal("oversized ciphertext accepted")
	}
}
