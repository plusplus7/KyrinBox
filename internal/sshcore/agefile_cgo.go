//go:build cgo && !js

package sshcore

/*
#include "agefile.h"
*/
import "C"
import (
	"errors"
	"runtime"
)

const EnvelopeBackend = "cpp-openssl-age"

// Seal creates a complete age v1 envelope using the native kernel. This bounded
// API is for application key envelopes (at most 4096 bytes), not arbitrary files.
func (r *recipient) Seal(data []byte) ([]byte, error) {
	if len(data) > 4096 {
		return nil, errors.New("key envelope plaintext too large")
	}
	r.key.mu.Lock()
	defer r.key.mu.Unlock()
	out := make([]byte, 65536)
	var n C.size_t
	ok := C.kyrin_age_seal(r.key.handle, ptr(data), C.size_t(len(data)), ptr(out), C.size_t(len(out)), &n)
	runtime.KeepAlive(r.key)
	if ok != 1 {
		return nil, errors.New("native age envelope encryption failed")
	}
	return out[:int(n)], nil
}

// Open authenticates the complete age header and single final payload chunk
// before releasing at most 4096 plaintext bytes. Ciphertexts are capped at 64 KiB.
func (i *identity) Open(data []byte) ([]byte, error) {
	if len(data) > 65536 {
		return nil, errors.New("envelope too large")
	}
	i.key.mu.Lock()
	defer i.key.mu.Unlock()
	out := make([]byte, 4096)
	var n C.size_t
	ok := C.kyrin_age_open(i.key.handle, ptr(data), C.size_t(len(data)), ptr(out), C.size_t(len(out)), &n)
	runtime.KeepAlive(i.key)
	if ok != 1 {
		clear(out)
		return nil, errors.New("native age envelope authentication failed")
	}
	return out[:int(n)], nil
}
