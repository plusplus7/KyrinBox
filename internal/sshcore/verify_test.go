package sshcore

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Reference signatures come from Go SSH, independently of the verifier backend.
// These cases catch accepting altered messages, algorithm confusion and missing
// signature/input bounds at the native ABI boundary.
func TestVerifySSHSignatureInteropAndRejection(t *testing.T) {
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, algorithm string
		key             any
	}{
		{"ed25519", ssh.KeyAlgoED25519, ed},
		{"rsa512", ssh.KeyAlgoRSASHA512, r},
		{"rsa256", ssh.KeyAlgoRSASHA256, r},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signer, err := ssh.NewSignerFromKey(tc.key)
			if err != nil {
				t.Fatal(err)
			}
			message := []byte("kyrinbox/request/v1\n消息\n")
			sig, err := signer.(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, message, tc.algorithm)
			if err != nil {
				t.Fatal(err)
			}
			if err = Verify(signer.PublicKey(), message, sig); err != nil {
				t.Fatal(err)
			}
			for _, length := range []int{0, 2 << 20} {
				boundary := make([]byte, length)
				boundarySig, err := signer.(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, boundary, tc.algorithm)
				if err != nil {
					t.Fatal(err)
				}
				if err = Verify(signer.PublicKey(), boundary, boundarySig); err != nil {
					t.Fatal(err)
				}
			}
			bad := append([]byte(nil), sig.Blob...)
			bad[0] ^= 1
			for _, invalid := range []*ssh.Signature{
				nil, {Format: sig.Format}, {Format: sig.Format, Blob: bad},
				{Format: ssh.KeyAlgoRSA, Blob: sig.Blob},
				{Format: "ssh-ed25519\x00ignored", Blob: sig.Blob},
				{Format: sig.Format, Blob: bytes.Repeat([]byte{1}, 16385)},
			} {
				if Verify(signer.PublicKey(), message, invalid) == nil {
					t.Fatal("invalid signature accepted")
				}
			}
			if Verify(signer.PublicKey(), append(message, '!'), sig) == nil {
				t.Fatal("changed message accepted")
			}
			if Verify(nil, message, sig) == nil {
				t.Fatal("nil key accepted")
			}
			if Verify(signer.PublicKey(), make([]byte, (2<<20)+1), sig) == nil {
				t.Fatal("oversized message accepted")
			}
			_, other, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			wrong, err := ssh.NewSignerFromKey(other)
			if err != nil {
				t.Fatal(err)
			}
			if Verify(wrong.PublicKey(), message, sig) == nil {
				t.Fatal("wrong key accepted")
			}
		})
	}
}

func TestVerifyRejectsWeakRSA(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	message := []byte("weak-key-fixture")
	sig, err := signer.(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, message, ssh.KeyAlgoRSASHA512)
	if err != nil {
		t.Fatal(err)
	}
	if Verify(signer.PublicKey(), message, sig) == nil {
		t.Fatal("RSA below 2048 bits accepted")
	}
}

// The fixture contains only a public key and a Go-generated RSA/SHA-256
// signature with leading zero octets omitted, preserving Go SSH compatibility.
//
//go:embed testdata/short-rsa.json
var shortRSAFixture []byte

func TestVerifyShortRSASignature(t *testing.T) {
	raw := shortRSAFixture
	var fixture struct {
		PublicKey string `json:"public_key"`
		Message   string `json:"message"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	public, _, _, _, err := ssh.ParseAuthorizedKey([]byte(fixture.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	blob, err := base64.StdEncoding.DecodeString(fixture.Signature)
	if err != nil {
		t.Fatal(err)
	}
	if len(blob) >= 256 || len(blob) == 0 {
		t.Fatal("fixture is not a shortened RSA-2048 signature")
	}
	signature := &ssh.Signature{Format: ssh.KeyAlgoRSASHA256, Blob: blob}
	if err = public.Verify([]byte(fixture.Message), signature); err != nil {
		t.Fatal("Go reference rejected fixture:", err)
	}
	if err = Verify(public, []byte(fixture.Message), signature); err != nil {
		t.Fatal(err)
	}
	signature.Blob[0] ^= 1
	if Verify(public, []byte(fixture.Message), signature) == nil {
		t.Fatal("changed short signature accepted")
	}
}
