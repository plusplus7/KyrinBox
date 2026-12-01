//go:build cgo && !js

package sshcore

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"testing"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/ssh"
)

type ageSealer interface{ Seal([]byte) ([]byte, error) }
type ageOpener interface{ Open([]byte) ([]byte, error) }

func TestOpenSSHRSAPEMNormalization(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	passphrase := []byte("synthetic")
	block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "compatibility probe", passphrase)
	if err != nil {
		t.Fatal(err)
	}
	private := pem.EncodeToMemory(block)
	public, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	wire := public.Marshal()
	imported, err := adopt(importOpenSSHRSAViaPEM(private, passphrase, wire))
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Close()
	if !bytes.Equal(imported.PublicKey().Marshal(), wire) {
		t.Fatal("normalization changed the public key")
	}

	otherWire := bytes.Clone(wire)
	otherWire[len(otherWire)-1] ^= 1
	for _, test := range []struct {
		name                string
		private, pass, wire []byte
	}{
		{"different public key", private, passphrase, otherWire},
		{"wrong passphrase", private, []byte("wrong"), wire},
		{"second key", bytes.Join([][]byte{private, private}, nil), passphrase, wire},
	} {
		t.Run(test.name, func(t *testing.T) {
			if unexpected, err := adopt(importOpenSSHRSAViaPEM(test.private, test.pass, test.wire)); err == nil {
				_ = unexpected.Close()
				t.Fatal("invalid normalization input accepted")
			}
		})
	}
}

func ageFixture(t *testing.T, kind string, encrypted bool) (age.Recipient, age.Identity, age.Recipient, age.Identity) {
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
	var pass []byte
	if encrypted {
		pass = []byte("fixture-pass")
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "test", pass)
	} else {
		block, err = ssh.MarshalPrivateKey(key, "test")
	}
	if err != nil {
		t.Fatal(err)
	}
	private := pem.EncodeToMemory(block)
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	public := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	nr, err := ParseRecipient(public)
	if err != nil {
		t.Fatal(err)
	}
	ni, err := ParseIdentity(private, pass)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nr.(interface{ Close() error }).Close(); _ = ni.(interface{ Close() error }).Close() })
	gr, err := agessh.ParseRecipient(public)
	if err != nil {
		t.Fatal(err)
	}
	var gi age.Identity
	if kind == "rsa" {
		gi, err = agessh.NewRSAIdentity(key.(*rsa.PrivateKey))
	} else {
		gi, err = agessh.NewEd25519Identity(key.(ed25519.PrivateKey))
	}
	if err != nil {
		t.Fatal(err)
	}
	return nr, ni, gr, gi
}
func goSeal(t *testing.T, p []byte, rs ...age.Recipient) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := age.Encrypt(&b, rs...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(p); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func nativeAge(t *testing.T, r age.Recipient, i age.Identity) (ageSealer, ageOpener) {
	t.Helper()
	s, ok := r.(ageSealer)
	if !ok {
		t.Fatal("missing native complete-age Seal backend")
	}
	o, ok := i.(ageOpener)
	if !ok {
		t.Fatal("missing native complete-age Open backend")
	}
	return s, o
}
func TestNativeAgeReferenceInterop(t *testing.T) {
	t.Logf("complete age envelope backend: %s", EnvelopeBackend)
	// Missing native full-file operations or wrong format/derivation must fail.
	for _, kind := range []string{"ed25519", "rsa"} {
		for _, encrypted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/encrypted=%v", kind, encrypted), func(t *testing.T) {
				r, i, gr, gi := ageFixture(t, kind, encrypted)
				s, o := nativeAge(t, r, i)
				for _, n := range []int{0, 32, 4096} {
					want := bytes.Repeat([]byte{0x5a}, n)
					sealed, err := s.Seal(want)
					if err != nil {
						t.Fatal(err)
					}
					reader, err := age.Decrypt(bytes.NewReader(sealed), gi)
					if err != nil {
						t.Fatal(err)
					}
					got, err := io.ReadAll(reader)
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("native Seal -> Go Open (%d): %v", n, err)
					}
					got, err = o.Open(goSeal(t, want, gr))
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("Go Seal -> native Open (%d): %v", n, err)
					}
				}
			})
		}
	}
}

type unknownRecipient struct{}

func (unknownRecipient) Wrap([]byte) ([]*age.Stanza, error) {
	return []*age.Stanza{{Type: "example.org/unknown", Args: []string{"opaque"}, Body: bytes.Repeat([]byte{7}, 96)}}, nil
}
func TestNativeAgeMultipleRecipients(t *testing.T) {
	for _, kind := range []string{"ed25519", "rsa"} {
		t.Run(kind, func(t *testing.T) {
			_, i, gr, _ := ageFixture(t, kind, false)
			_, _, other, _ := ageFixture(t, "ed25519", false)
			_, _, rsaRecipient, _ := ageFixture(t, "rsa", false)
			o, ok := i.(ageOpener)
			if !ok {
				t.Fatal("missing native complete-age Open backend")
			}
			sealed := goSeal(t, []byte("multi-recipient"), unknownRecipient{}, other, rsaRecipient, gr)
			got, err := o.Open(sealed)
			if err != nil || string(got) != "multi-recipient" {
				t.Fatalf("skipping stanzas: %v", err)
			}
		})
	}
}

// Recording the file key lets the independent Go primitives authenticate a
// malformed header. Parser checks must reject it even with a correct raw MAC.
type recordingRecipient struct {
	age.Recipient
	fileKey []byte
}

func (r *recordingRecipient) Wrap(key []byte) ([]*age.Stanza, error) {
	r.fileKey = bytes.Clone(key)
	return r.Recipient.Wrap(key)
}
func TestNativeAgeRejectsAuthenticatedNoncanonicalHeader(t *testing.T) {
	_, i, gr, _ := ageFixture(t, "ed25519", false)
	recorder := &recordingRecipient{Recipient: gr}
	sealed := goSeal(t, []byte("canonical encoding"), recorder)
	defer clear(recorder.fileKey)
	o := i.(ageOpener)
	footer := bytes.Index(sealed, []byte("\n--- ")) + 1
	end := footer + bytes.IndexByte(sealed[footer:], '\n') + 1
	header := bytes.Clone(sealed[:footer+3])
	lastBody := footer - 2
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	pos := bytes.IndexByte([]byte(alphabet), header[lastBody])
	if pos < 0 || pos%4 != 0 {
		t.Fatal("unexpected reference stanza base64")
	}
	for _, mode := range []string{"nonzero-pad-bits", "padded-body", "crlf-body", "double-space-args", "no-short-final-line"} {
		t.Run(mode, func(t *testing.T) {
			bad := bytes.Clone(header)
			switch mode {
			case "nonzero-pad-bits":
				bad[lastBody] = alphabet[pos+1]
			case "padded-body":
				bad = append(bad[:lastBody+1], append([]byte("="), bad[lastBody+1:]...)...)
			case "crlf-body":
				bad = append(bad[:lastBody+1], append([]byte("\r"), bad[lastBody+1:]...)...)
			case "double-space-args":
				bad = bytes.Replace(bad, []byte("-> ssh"), []byte("->  ssh"), 1)
			case "no-short-final-line":
				bad = append(bad[:lastBody+1], append(bytes.Repeat([]byte{'A'}, 21), bad[lastBody+1:]...)...)
			}
			macKey := make([]byte, 32)
			defer clear(macKey)
			if _, err := io.ReadFull(hkdf.New(sha256.New, recorder.fileKey, nil, []byte("header")), macKey); err != nil {
				t.Fatal(err)
			}
			mac := hmac.New(sha256.New, macKey)
			_, _ = mac.Write(bad)
			bad = append(bad, []byte(" "+base64.RawStdEncoding.EncodeToString(mac.Sum(nil))+"\n")...)
			bad = append(bad, sealed[end:]...)
			if got, err := o.Open(bad); err == nil || got != nil {
				t.Fatal("noncanonical authenticated header accepted")
			}
		})
	}
}

type malformedUnmatchedEdRecipient struct{ ephemeral string }

func (r malformedUnmatchedEdRecipient) Wrap([]byte) ([]*age.Stanza, error) {
	return []*age.Stanza{{Type: "ssh-ed25519", Args: []string{"unmatched-fingerprint", r.ephemeral}, Body: make([]byte, 32)}}, nil
}

func TestNativeAgeRejectsMalformedUnmatchedEdStanzaBeforeValidRecipient(t *testing.T) {
	_, i, gr, gi := ageFixture(t, "ed25519", false)
	o := i.(ageOpener)
	for _, tc := range []struct{ name, ephemeral string }{
		{"invalid-base64", "!!!!"},
		{"wrong-length", base64.RawStdEncoding.EncodeToString(make([]byte, 31))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Go age writes a genuine authenticated header containing the malformed
			// unmatched SSH stanza before the valid target stanza. Its identity
			// rejects the malformed ephemeral before checking the fingerprint.
			sealed := goSeal(t, []byte("must not be released"), malformedUnmatchedEdRecipient{tc.ephemeral}, gr)
			if reader, err := age.Decrypt(bytes.NewReader(sealed), gi); err == nil {
				if _, readErr := io.ReadAll(reader); readErr == nil {
					t.Fatal("Go oracle unexpectedly accepted malformed unmatched Ed stanza")
				}
			}
			if got, err := o.Open(sealed); err == nil || got != nil {
				t.Fatal("native accepted malformed unmatched Ed stanza rejected by Go oracle")
			}
		})
	}
}

func TestNativeAgeTamperAndBounds(t *testing.T) {
	r, i, gr, _ := ageFixture(t, "ed25519", false)
	s, o := nativeAge(t, r, i)
	_, wrong, _, _ := ageFixture(t, "ed25519", false)
	sealed := goSeal(t, []byte("no plaintext until complete authentication"), gr)
	if got, err := wrong.(ageOpener).Open(sealed); err == nil || got != nil {
		t.Fatal("wrong key exposed plaintext")
	}
	for n := 0; n < len(sealed); n++ {
		if got, err := o.Open(sealed[:n]); err == nil || got != nil {
			t.Fatalf("truncation %d exposed plaintext", n)
		}
	}
	for n := range sealed {
		altered := bytes.Clone(sealed)
		altered[n] ^= 1
		if got, err := o.Open(altered); err == nil || got != nil {
			t.Fatalf("tamper %d exposed plaintext", n)
		}
	}
	for _, bad := range [][]byte{append(bytes.Clone(sealed), 0), bytes.Repeat([]byte{0}, 65537), goSeal(t, bytes.Repeat([]byte{1}, 4097), gr)} {
		if got, err := o.Open(bad); err == nil || got != nil {
			t.Fatal("trailing/oversize input accepted")
		}
	}
	if got, err := s.Seal(make([]byte, 4097)); err == nil || got != nil {
		t.Fatal("oversize plaintext accepted")
	}
	for _, v := range []any{r, i} {
		_ = v.(interface{ Close() error }).Close()
	}
	if _, err := s.Seal(nil); err == nil {
		t.Fatal("closed recipient sealed")
	}
	if got, err := o.Open(sealed); err == nil || got != nil {
		t.Fatal("closed identity opened")
	}
}
