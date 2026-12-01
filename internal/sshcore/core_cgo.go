//go:build cgo && !js

// Package sshcore adapts native SSH primitives to existing SSH and age wire APIs.
// Complete bounded age key envelopes execute in the shared C++ kernel.
package sshcore

/*
#cgo pkg-config: libcrypto libssh libsodium
#cgo CXXFLAGS: -std=c++17 -Wall -Wextra -Werror
#cgo darwin LDFLAGS: -lc++
#cgo linux LDFLAGS: -lstdc++
#include <stdlib.h>
#include "kernel.h"
*/
import "C"
import (
	"bytes"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"runtime"
	"sync"
	"unsafe"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"
)

const Backend = "cpp-openssl-libssh-libsodium"

func verify(public ssh.PublicKey, message []byte, signature *ssh.Signature) error {
	encoded := ssh.MarshalAuthorizedKey(public)
	key, err := adopt(C.kyrin_ssh_public(ptr(encoded), C.size_t(len(encoded))))
	if err != nil {
		return errors.New("invalid SSH verification key")
	}
	defer key.Close()
	algorithm := C.CString(signature.Format)
	defer C.free(unsafe.Pointer(algorithm))
	if C.kyrin_ssh_verify(key.handle, algorithm, ptr(message), C.size_t(len(message)), ptr(signature.Blob), C.size_t(len(signature.Blob))) != 1 {
		return errors.New("invalid SSH signature")
	}
	runtime.KeepAlive(key)
	return nil
}

type nativeKey struct {
	mu     sync.Mutex
	handle unsafe.Pointer
	public ssh.PublicKey
}

func ptr(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&b[0]))
}
func adopt(p unsafe.Pointer) (*nativeKey, error) {
	if p == nil {
		return nil, errors.New("cannot parse or unlock supported SSH key")
	}
	wire := make([]byte, 16384)
	var n C.size_t
	if C.kyrin_ssh_wire(p, ptr(wire), C.size_t(len(wire)), &n) != 1 {
		C.kyrin_ssh_free(p)
		return nil, errors.New("invalid SSH public key")
	}
	public, e := ssh.ParsePublicKey(wire[:int(n)])
	if e != nil {
		C.kyrin_ssh_free(p)
		return nil, e
	}
	k := &nativeKey{handle: p, public: public}
	runtime.SetFinalizer(k, func(k *nativeKey) { _ = k.Close() })
	return k, nil
}
func privateKey(private, pass []byte) (*nativeKey, error) {
	var rsaWire [4096]byte
	var n C.size_t
	handle := C.kyrin_ssh_private_native(ptr(private), C.size_t(len(private)), ptr(pass), C.size_t(len(pass)),
		ptr(rsaWire[:]), C.size_t(len(rsaWire)), &n)
	if handle == nil && n != 0 {
		handle = importOpenSSHRSAViaPEM(private, pass, rsaWire[:n])
	}
	k, err := adopt(handle)
	if err != nil {
		return nil, errors.New("cannot unlock SSH private key")
	}
	return k, nil
}

// Older libssh can import OpenSSH RSA keys but cannot export them for EVP.
// Normalize only a single bounded OpenSSH RSA block, then use the native path.
func importOpenSSHRSAViaPEM(private, pass, rsaWire []byte) unsafe.Pointer {
	marker := []byte("-----BEGIN OPENSSH PRIVATE KEY-----")
	if len(private) > 1<<20 || len(pass) > 1<<20 ||
		!bytes.HasPrefix(private, marker) || bytes.Count(private, marker) != 1 {
		return nil
	}
	block, rest := pem.Decode(private)
	if block == nil {
		return nil
	}
	defer clear(block.Bytes)
	if block.Type != "OPENSSH PRIVATE KEY" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil
	}
	raw, err := rawPrivate(private, pass)
	key, ok := raw.(*rsa.PrivateKey)
	if ok {
		defer clearTemporaryRSAKey(key)
	}
	if err != nil || !ok {
		return nil
	}
	public, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil || !bytes.Equal(public.Marshal(), rsaWire) {
		return nil
	}
	der := x509.MarshalPKCS1PrivateKey(key)
	defer clear(der)
	normalized := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: der})
	defer clear(normalized)
	return C.kyrin_ssh_private(ptr(normalized), C.size_t(len(normalized)), nil, 0)
}

// clearTemporaryRSAKey wipes accessible private limbs of a key owned only by
// the normalization path. Parser and standard-library internal copies are
// outside its reach.
func clearTemporaryRSAKey(key *rsa.PrivateKey) {
	clearWords := func(value *big.Int) {
		if value != nil {
			words := value.Bits()
			clear(words[:cap(words)])
		}
	}
	clearWords(key.D)
	for _, prime := range key.Primes {
		clearWords(prime)
	}
	clearWords(key.Precomputed.Dp)
	clearWords(key.Precomputed.Dq)
	clearWords(key.Precomputed.Qinv)
	for _, crt := range key.Precomputed.CRTValues {
		clearWords(crt.Exp)
		clearWords(crt.Coeff)
		clearWords(crt.R)
	}
}

func ParseSigner(private, pass []byte) (ssh.Signer, error) {
	if bytes.IndexByte(pass, 0) >= 0 {
		return goParseSigner(private, pass)
	}
	return privateKey(private, pass)
}
func SignerBackend(s ssh.Signer) string {
	if _, ok := s.(*nativeKey); ok {
		return Backend
	}
	return "go-ssh-binary-passphrase-compatibility"
}

// Close releases native private-key storage promptly and is safe to call repeatedly.
func (k *nativeKey) Close() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	runtime.SetFinalizer(k, nil)
	if k.handle != nil {
		C.kyrin_ssh_free(k.handle)
		k.handle = nil
	}
	return nil
}

func (k *nativeKey) PublicKey() ssh.PublicKey { return k.public }
func (k *nativeKey) Sign(r io.Reader, data []byte) (*ssh.Signature, error) {
	alg := k.public.Type()
	if alg == ssh.KeyAlgoRSA {
		alg = ssh.KeyAlgoRSASHA512
	}
	return k.SignWithAlgorithm(r, data, alg)
}
func (k *nativeKey) SignWithAlgorithm(_ io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.handle == nil {
		return nil, errors.New("SSH key is closed")
	}

	if len(data) > 2<<20 {
		return nil, errors.New("SSH message too large")
	}
	a := C.CString(algorithm)
	defer C.free(unsafe.Pointer(a))
	out := make([]byte, 16384)
	var n C.size_t
	ok := C.kyrin_ssh_sign(k.handle, a, ptr(data), C.size_t(len(data)), ptr(out), C.size_t(len(out)), &n)
	runtime.KeepAlive(k)
	if ok != 1 {
		return nil, errors.New("native SSH signature failed")
	}
	return &ssh.Signature{Format: algorithm, Blob: out[:int(n)]}, nil
}
func ParseRecipient(public string) (age.Recipient, error) {
	k, e := adopt(C.kyrin_ssh_public(ptr([]byte(public)), C.size_t(len(public))))
	if e != nil {
		return nil, e
	}
	return &recipient{k}, nil
}
func ParseIdentity(private, pass []byte) (age.Identity, error) {
	if bytes.IndexByte(pass, 0) >= 0 {
		return goParseIdentity(private, pass)
	}
	k, e := privateKey(private, pass)
	if e != nil {
		return nil, e
	}
	return &identity{k}, nil
}

type recipient struct{ key *nativeKey }
type identity struct{ key *nativeKey }

func (r *recipient) Close() error { return r.key.Close() }
func (i *identity) Close() error  { return i.key.Close() }

func fingerprint(k *nativeKey) string {
	h := sha256.Sum256(k.public.Marshal())
	return base64.RawStdEncoding.EncodeToString(h[:4])
}
func (r *recipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	r.key.mu.Lock()
	defer r.key.mu.Unlock()
	if r.key.handle == nil {
		return nil, errors.New("SSH recipient is closed")
	}
	if len(fileKey) > 4096 {
		return nil, errors.New("file key too large")
	}
	out := make([]byte, 8192)
	ep := make([]byte, 32)
	var n C.size_t
	ok := C.kyrin_ssh_wrap(r.key.handle, ptr(fileKey), C.size_t(len(fileKey)), ptr(out), C.size_t(len(out)), &n, ptr(ep), 32)
	runtime.KeepAlive(r.key)
	if ok != 1 {
		return nil, errors.New("native SSH key wrap failed")
	}
	args := []string{fingerprint(r.key)}
	kind := r.key.public.Type()
	if kind == ssh.KeyAlgoED25519 {
		args = append(args, base64.RawStdEncoding.EncodeToString(ep))
	}
	return []*age.Stanza{{Type: kind, Args: args, Body: out[:int(n)]}}, nil
}
func (i *identity) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	i.key.mu.Lock()
	defer i.key.mu.Unlock()
	if i.key.handle == nil {
		return nil, errors.New("SSH identity is closed")
	}
	kind := i.key.public.Type()
	for _, s := range stanzas {
		if s.Type != kind {
			continue
		}
		argc := 1
		if kind == ssh.KeyAlgoED25519 {
			argc = 2
		}
		if len(s.Args) != argc {
			return nil, errors.New("invalid SSH age recipient block")
		}
		var ep []byte
		if argc == 2 {
			var e error
			ep, e = base64.RawStdEncoding.Strict().DecodeString(s.Args[1])
			if e != nil || len(ep) != 32 {
				return nil, errors.New("invalid X25519 ephemeral public key")
			}
		}
		if s.Args[0] != fingerprint(i.key) {
			continue
		}
		if len(s.Body) > 8192 {
			continue
		}
		out := make([]byte, 8192)
		var n C.size_t
		ok := C.kyrin_ssh_unwrap(i.key.handle, ptr(ep), C.size_t(len(ep)), ptr(s.Body), C.size_t(len(s.Body)), ptr(out), C.size_t(len(out)), &n)
		runtime.KeepAlive(i.key)
		if ok != 1 {
			clear(out)
			continue
		}
		return out[:int(n)], nil
	}
	return nil, age.ErrIncorrectIdentity
}
