//go:build cgo && !js

package aeadcore

/*
#cgo pkg-config: libcrypto
#cgo CXXFLAGS: -std=c++17 -Wall -Wextra -Werror
#cgo linux LDFLAGS: -lstdc++
#cgo windows LDFLAGS: -lstdc++
#include "kernel.h"
*/
import "C"
import (
	"crypto/cipher"
	"errors"
	"unsafe"
)

const Backend = "cpp-openssl"

type core struct{ key [32]byte }

func New(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("expected AES-256 key")
	}
	v := &core{}
	copy(v.key[:], key)
	return v, nil
}
func (*core) NonceSize() int { return 12 }
func (*core) Overhead() int  { return 16 }
func ptr(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}
func (a *core) crypt(encrypt bool, nonce, input, aad []byte) ([]byte, error) {
	if len(nonce) != 12 || len(aad) > 4096 || len(input) > 1<<20+16 || (!encrypt && len(input) < 16) {
		return nil, errors.New("invalid AEAD input")
	}
	mode := C.int(0)
	size := len(input) - 16
	if encrypt {
		mode = 1
		size = len(input) + 16
	}
	out := make([]byte, size+16)
	var written C.size_t
	ok := C.kyrin_aes256gcm(mode, ptr(a.key[:]), 32, ptr(nonce), C.size_t(len(nonce)), ptr(aad), C.size_t(len(aad)), ptr(input), C.size_t(len(input)), ptr(out), C.size_t(size), &written)
	if ok != 1 {
		clear(out)
		return nil, errors.New("AEAD operation failed")
	}
	return out[:int(written)], nil
}
func (a *core) Seal(dst, nonce, plain, aad []byte) []byte {
	out, e := a.crypt(true, nonce, plain, aad)
	if e != nil {
		panic(e)
	}
	defer clear(out)
	return append(dst, out...)
}
func (a *core) Open(dst, nonce, sealed, aad []byte) ([]byte, error) {
	out, e := a.crypt(false, nonce, sealed, aad)
	if e != nil {
		return nil, e
	}
	defer clear(out)
	return append(dst, out...), nil
}
