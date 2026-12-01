//go:build (!cgo && !js) || (js && aeadcompat)

// Compatibility adapter for explicit reference WASM tests and non-cgo cross builds.
package aeadcore

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

const Backend = "go-compat"

type compat struct{ cipher.AEAD }

func New(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("expected AES-256 key")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	return &compat{a}, nil
}
func (a *compat) Seal(dst, nonce, input, aad []byte) []byte {
	if len(input) > 1<<20 || len(aad) > 4096 {
		panic("invalid AEAD input")
	}
	out := a.AEAD.Seal(nil, nonce, input, aad)
	defer clear(out)
	return append(dst, out...)
}
func (a *compat) Open(dst, nonce, input, aad []byte) ([]byte, error) {
	if len(nonce) != 12 || len(input) < 16 || len(input) > 1<<20+16 || len(aad) > 4096 {
		return nil, errors.New("invalid AEAD input")
	}
	out, e := a.AEAD.Open(nil, nonce, input, aad)
	if e != nil {
		return nil, e
	}
	defer clear(out)
	return append(dst, out...), nil
}
