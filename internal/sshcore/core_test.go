package sshcore

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
	"testing"
)

func TestUnwrapRejectsMalformedUnmatchedEdStanza(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "public test fixture")
	if err != nil {
		t.Fatal(err)
	}
	private := pem.EncodeToMemory(block)
	s, _ := ssh.NewSignerFromKey(key)
	r, err := ParseRecipient(string(ssh.MarshalAuthorizedKey(s.PublicKey())))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if c, ok := r.(interface{ Close() error }); ok {
			_ = c.Close()
		}
	}()
	i, err := ParseIdentity(private, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if c, ok := i.(interface{ Close() error }); ok {
			_ = c.Close()
		}
	}()
	valid, err := r.Wrap([]byte("0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	reference, err := agessh.NewEd25519Identity(key)
	if err != nil {
		t.Fatal(err)
	}
	for _, ephemeral := range []string{"!", "AA"} {
		stanzas := append([]*age.Stanza{{Type: "ssh-ed25519", Args: []string{"unmatched", ephemeral}, Body: []byte("ignored")}}, valid...)
		if _, err := reference.Unwrap(stanzas); err == nil {
			t.Fatal("invalid oracle fixture")
		}
		if got, err := i.Unwrap(stanzas); err == nil || len(got) != 0 {
			t.Fatal("malformed unmatched stanza accepted")
		}
	}
}

func TestNativeSSHInterop(t *testing.T) {
	for _, kind := range []string{"ed25519", "rsa"} {
		var key any
		if kind == "rsa" {
			k, e := rsa.GenerateKey(rand.Reader, 2048)
			if e != nil {
				t.Fatal(e)
			}
			key = k
		} else {
			_, k, e := ed25519.GenerateKey(rand.Reader)
			if e != nil {
				t.Fatal(e)
			}
			key = k
		}
		oldSigner, e := ssh.NewSignerFromKey(key)
		if e != nil {
			t.Fatal(e)
		}
		public := string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey()))
		for _, encrypted := range []bool{false, true} {
			t.Run(kind+map[bool]string{true: "/encrypted", false: "/plain"}[encrypted], func(t *testing.T) {
				var block *pem.Block
				var pass []byte
				var err error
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
				signer, err := ParseSigner(private, pass)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(signer.PublicKey().Marshal(), oldSigner.PublicKey().Marshal()) {
					t.Fatal("public key changed")
				}
				message := []byte("kyrinbox/request/v1\ncanonical payload")
				algorithm := ssh.KeyAlgoED25519
				if kind == "rsa" {
					algorithm = ssh.KeyAlgoRSASHA512
				}
				nativeSig, err := signer.(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, message, algorithm)
				if err != nil {
					t.Fatal(err)
				}
				if err = oldSigner.PublicKey().Verify(message, nativeSig); err != nil {
					t.Fatal(err)
				}
				oldSig, err := oldSigner.(ssh.AlgorithmSigner).SignWithAlgorithm(rand.Reader, message, algorithm)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(ssh.Marshal(nativeSig), ssh.Marshal(oldSig)) {
					t.Fatal("deterministic signature encoding changed")
				}
				recipient, err := ParseRecipient(public)
				if err != nil {
					t.Fatal(err)
				}
				identity, err := ParseIdentity(private, pass)
				if err != nil {
					t.Fatal(err)
				}
				oldRecipient, err := agessh.ParseRecipient(public)
				if err != nil {
					t.Fatal(err)
				}
				oldIdentity, err := agessh.ParseIdentity(private)
				if encrypted {
					raw, er := ssh.ParseRawPrivateKeyWithPassphrase(private, pass)
					if er != nil {
						t.Fatal(er)
					}
					switch k := raw.(type) {
					case *rsa.PrivateKey:
						oldIdentity, err = agessh.NewRSAIdentity(k)
					case *ed25519.PrivateKey:
						oldIdentity, err = agessh.NewEd25519Identity(*k)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				fileKey := []byte("0123456789abcdef")
				stanzas, err := recipient.Wrap(fileKey)
				if err != nil {
					t.Fatal(err)
				}
				got, err := oldIdentity.Unwrap(stanzas)
				if err != nil || !bytes.Equal(got, fileKey) {
					t.Fatalf("native wrap -> Go unwrap: %v", err)
				}
				stanzas, err = oldRecipient.Wrap(fileKey)
				if err != nil {
					t.Fatal(err)
				}
				got, err = identity.Unwrap(stanzas)
				if err != nil || !bytes.Equal(got, fileKey) {
					t.Fatalf("Go wrap -> native unwrap: %v", err)
				}
				stanzas[0].Body[0] ^= 1
				if _, err = identity.Unwrap(stanzas); err == nil {
					t.Fatal("corrupt stanza accepted")
				}
				if encrypted {
					if _, err = ParseSigner(private, []byte("wrong")); err == nil || err.Error() != "cannot unlock SSH private key" {
						t.Fatalf("wrong password must return stable unlock error: %v", err)
					}
					if _, err = ParseIdentity(private, []byte("wrong")); err == nil || err.Error() != "cannot unlock SSH private key" {
						t.Fatalf("wrong identity password must return stable unlock error: %v", err)
					}
				}
			})
		}
	}
}

func TestPEMCompatibility(t *testing.T) {
	_, ed, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	rsaKey, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name  string
		key   any
		pkcs1 bool
	}{{"ed25519-pkcs8", ed, false}, {"rsa-pkcs8", rsaKey, false}, {"rsa-pkcs1", rsaKey, true}} {
		t.Run(tc.name, func(t *testing.T) {
			var der []byte
			kind := "PRIVATE KEY"
			if tc.pkcs1 {
				der = x509.MarshalPKCS1PrivateKey(rsaKey)
				kind = "RSA PRIVATE KEY"
			} else {
				var e error
				der, e = x509.MarshalPKCS8PrivateKey(tc.key)
				if e != nil {
					t.Fatal(e)
				}
			}
			raw := pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
			old, e := ssh.ParsePrivateKey(raw)
			if e != nil {
				t.Fatal(e)
			}
			got, e := ParseSigner(raw, nil)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(old.PublicKey().Marshal(), got.PublicKey().Marshal()) {
				t.Fatal("PEM public key changed")
			}
		})
	}
}

func TestInvalidKeysRejected(t *testing.T) {
	weak, e := rsa.GenerateKey(rand.Reader, 1024)
	if e != nil {
		t.Fatal(e)
	}
	ecdsaKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	for _, key := range []any{weak, ecdsaKey} {
		s, e := ssh.NewSignerFromKey(key)
		if e != nil {
			t.Fatal(e)
		}
		public := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
		if _, e = ParseRecipient(public); e == nil {
			t.Fatal("unsupported recipient accepted")
		}
		b, e := ssh.MarshalPrivateKey(key, "")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = ParseSigner(pem.EncodeToMemory(b), nil); e == nil {
			t.Fatal("unsupported identity accepted")
		}
	}
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	s, _ := ssh.NewSignerFromKey(key)
	public := string(ssh.MarshalAuthorizedKey(s.PublicKey()))
	for _, bad := range []string{"restrict " + public, public + public, "ssh-ed25519 !!!!", public + "ssh-rsa bad"} {
		if _, e = ParseRecipient(bad); e == nil {
			t.Fatal("malformed/multiple key accepted")
		}
	}
}

func TestBinaryPassphraseCompatibility(t *testing.T) {
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	pass := []byte{'a', 0, 'b'}
	b, e := ssh.MarshalPrivateKeyWithPassphrase(key, "binary", pass)
	if e != nil {
		t.Fatal(e)
	}
	private := pem.EncodeToMemory(b)
	old, e := ssh.ParsePrivateKeyWithPassphrase(private, pass)
	if e != nil {
		t.Fatal(e)
	}
	got, e := ParseSigner(private, pass)
	if e != nil {
		t.Fatal(e)
	}
	message := []byte("binary passphrase interoperability")
	sig, e := got.Sign(rand.Reader, message)
	if e != nil {
		t.Fatal(e)
	}
	if e = old.PublicKey().Verify(message, sig); e != nil {
		t.Fatal(e)
	}
	identity, e := ParseIdentity(private, pass)
	if e != nil {
		t.Fatal(e)
	}
	recipient, e := agessh.ParseRecipient(string(ssh.MarshalAuthorizedKey(old.PublicKey())))
	if e != nil {
		t.Fatal(e)
	}
	stanzas, e := recipient.Wrap([]byte("0123456789abcdef"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = identity.Unwrap(stanzas); e != nil {
		t.Fatal(e)
	}
	for _, wrong := range [][]byte{[]byte("a"), {'a', 0, 'c'}} {
		if _, e = ParseSigner(private, wrong); e == nil {
			t.Fatal("truncated/incorrect binary pass accepted")
		}
		if _, e = ParseIdentity(private, wrong); e == nil {
			t.Fatal("wrong binary identity pass accepted")
		}
	}
}

func TestNativeSignerClose(t *testing.T) {
	if Backend == "go-ssh-compatibility" {
		t.Skip("native lifecycle")
	}
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	b, e := ssh.MarshalPrivateKey(key, "")
	if e != nil {
		t.Fatal(e)
	}
	s, e := ParseSigner(pem.EncodeToMemory(b), nil)
	if e != nil {
		t.Fatal(e)
	}
	if SignerBackend(s) != Backend {
		t.Fatal("unexpected signer backend")
	}
	closer, ok := s.(interface{ Close() error })
	if !ok {
		t.Fatal("missing native close")
	}
	if e = closer.Close(); e != nil {
		t.Fatal(e)
	}
	if e = closer.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Sign(rand.Reader, []byte("closed")); e == nil {
		t.Fatal("closed key signed")
	}
}

func TestLegacyEncryptedRSAPEMCompatibility(t *testing.T) {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	pass := []byte("legacy-pem-pass")
	block, e := x509.EncryptPEMBlock(rand.Reader, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key), pass, x509.PEMCipherAES256)
	if e != nil {
		t.Fatal(e)
	}
	private := pem.EncodeToMemory(block)
	old, e := ssh.ParsePrivateKeyWithPassphrase(private, pass)
	if e != nil {
		t.Fatal(e)
	}
	got, e := ParseSigner(private, pass)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(old.PublicKey().Marshal(), got.PublicKey().Marshal()) {
		t.Fatal("legacy PEM changed public key")
	}
	if _, e = ParseSigner(private, []byte("wrong")); e == nil {
		t.Fatal("wrong legacy PEM password accepted")
	}
}

func TestNativeEnvelopeClose(t *testing.T) {
	if Backend == "go-ssh-compatibility" {
		t.Skip("native lifecycle")
	}
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	b, e := ssh.MarshalPrivateKey(key, "")
	if e != nil {
		t.Fatal(e)
	}
	s, e := ssh.NewSignerFromKey(key)
	if e != nil {
		t.Fatal(e)
	}
	r, e := ParseRecipient(string(ssh.MarshalAuthorizedKey(s.PublicKey())))
	if e != nil {
		t.Fatal(e)
	}
	i, e := ParseIdentity(pem.EncodeToMemory(b), nil)
	if e != nil {
		t.Fatal(e)
	}
	stanzas, e := r.Wrap([]byte("0123456789abcdef"))
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []any{r, i} {
		closer, ok := value.(interface{ Close() error })
		if !ok {
			t.Fatal("missing native envelope Close")
		}
		if e = closer.Close(); e != nil {
			t.Fatal(e)
		}
		if e = closer.Close(); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = r.Wrap([]byte("0123456789abcdef")); e == nil {
		t.Fatal("closed recipient wrapped")
	}
	if _, e = i.Unwrap(stanzas); e == nil {
		t.Fatal("closed identity unwrapped")
	}
}
