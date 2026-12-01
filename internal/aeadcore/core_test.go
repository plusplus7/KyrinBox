package aeadcore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func TestNISTAES256GCMEmptyMessage(t *testing.T) {
	a, e := New(make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	got := a.Seal(nil, make([]byte, 12), nil, nil)
	if hex.EncodeToString(got) != "530f8afbc74536b9a963b4f1c4cb738b" {
		t.Fatalf("NIST mismatch %x", got)
	}
	plain, e := a.Open(nil, make([]byte, 12), got, nil)
	if e != nil || len(plain) != 0 {
		t.Fatal(e)
	}
}
func TestDifferentialBoundariesAndAuthenticateBeforeOutput(t *testing.T) {
	for _, n := range []int{0, 1, 15, 16, 17, 1024, 1 << 20} {
		key, nonce, aad := make([]byte, 32), make([]byte, 12), []byte("binding:instance+id")
		rand.Read(key)
		rand.Read(nonce)
		plain := make([]byte, n)
		rand.Read(plain)
		a, e := New(key)
		if e != nil {
			t.Fatal(e)
		}
		block, _ := aes.NewCipher(key)
		oracle, _ := cipher.NewGCM(block)
		sealed := a.Seal(nil, nonce, plain, aad)
		if !bytes.Equal(sealed, oracle.Seal(nil, nonce, plain, aad)) {
			t.Fatal("ciphertext incompatible", n)
		}
		opened, e := a.Open(nil, nonce, sealed, aad)
		if e != nil || !bytes.Equal(opened, plain) {
			t.Fatal("decrypt", n, e)
		}
		sealed[len(sealed)-1] ^= 1
		dst := bytes.Repeat([]byte{0x77}, n+32)
		before := bytes.Clone(dst)
		if v, e := a.Open(dst[:2], nonce, sealed, aad); e == nil || v != nil || !bytes.Equal(dst, before) {
			t.Fatal("unauthenticated output mutated destination", n)
		}
	}
}
func TestRejectInvalidKeyAndNonce(t *testing.T) {
	if _, e := New(make([]byte, 16)); e == nil {
		t.Fatal("non256 key accepted")
	}
	a, _ := New(make([]byte, 32))
	if _, e := a.Open(nil, nil, make([]byte, 16), nil); e == nil {
		t.Fatal("invalid nonce accepted")
	}
}
