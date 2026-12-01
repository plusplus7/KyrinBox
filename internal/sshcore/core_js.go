//go:build js && wasm && !aeadcompat

package sshcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"runtime"
	"syscall/js"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"
)

const Backend = "cpp-openssl-libssh-libsodium-wasm"
const EnvelopeBackend = "cpp-openssl-age-wasm"

// The worker owns native key handles; Close and worker termination release them.
type wasmKey struct {
	handle int
	public ssh.PublicKey
}
type recipient struct{ key *wasmKey }
type identity struct{ key *wasmKey }

func invoke(op string, handle int, inputs ...[]byte) (result js.Value, err error) {
	arrays := make([]js.Value, 3)
	defer func() {
		for _, v := range arrays {
			if !v.IsUndefined() {
				v.Call("fill", 0)
			}
		}
		if recover() != nil {
			result = js.Undefined()
			err = errors.New("C++ SSH operation failed")
		}
	}()
	if js.Global().Get("kyrinSSH").Type() != js.TypeFunction {
		return js.Undefined(), errors.New("C++ SSH core unavailable")
	}
	for n := range arrays {
		var raw []byte
		if n < len(inputs) {
			raw = inputs[n]
		}
		arrays[n] = js.Global().Get("Uint8Array").New(len(raw))
		js.CopyBytesToJS(arrays[n], raw)
	}
	return js.Global().Get("kyrinSSH").Invoke(op, handle, arrays[0], arrays[1], arrays[2]), nil
}
func output(v js.Value, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if v.IsNull() || v.IsUndefined() {
		return nil, errors.New("C++ SSH operation failed")
	}
	defer v.Call("fill", 0)
	raw := make([]byte, v.Length())
	js.CopyBytesToGo(raw, v)
	return raw, nil
}
func adopt(v js.Value, err error) (*wasmKey, error) {
	if err != nil || v.IsNull() || v.IsUndefined() || v.Int() == 0 {
		return nil, errors.New("cannot parse or unlock supported SSH key")
	}
	k := &wasmKey{handle: v.Int()}
	raw, err := output(invoke("wire", k.handle))
	if err == nil {
		k.public, err = ssh.ParsePublicKey(raw)
	}
	if err != nil {
		_ = k.Close()
		return nil, err
	}
	runtime.SetFinalizer(k, func(k *wasmKey) { _ = k.Close() })
	return k, nil
}
func privateKey(private, pass []byte) (*wasmKey, error) {
	if len(private) > 1<<20 || len(pass) > 1<<20 {
		return nil, errors.New("cannot unlock SSH private key")
	}
	k, err := adopt(invoke("private", 0, private, pass))
	if err != nil {
		return nil, errors.New("cannot unlock SSH private key")
	}
	return k, nil
}
func ParseSigner(private, pass []byte) (ssh.Signer, error) {
	if bytes.IndexByte(pass, 0) >= 0 {
		return goParseSigner(private, pass)
	}
	return privateKey(private, pass)
}
func SignerBackend(s ssh.Signer) string {
	if _, ok := s.(*wasmKey); ok {
		return Backend
	}
	return "go-ssh-binary-passphrase-compatibility"
}
func (k *wasmKey) Close() error {
	runtime.SetFinalizer(k, nil)
	if k.handle == 0 {
		return nil
	}
	_, err := invoke("free", k.handle)
	k.handle = 0
	return err
}
func (k *wasmKey) PublicKey() ssh.PublicKey { return k.public }
func (k *wasmKey) Sign(r io.Reader, data []byte) (*ssh.Signature, error) {
	algorithm := k.public.Type()
	if algorithm == ssh.KeyAlgoRSA {
		algorithm = ssh.KeyAlgoRSASHA512
	}
	return k.SignWithAlgorithm(r, data, algorithm)
}
func (k *wasmKey) SignWithAlgorithm(_ io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	if k.handle == 0 || len(data) > 2<<20 || !(algorithm == ssh.KeyAlgoED25519 || algorithm == ssh.KeyAlgoRSASHA256 || algorithm == ssh.KeyAlgoRSASHA512) {
		return nil, errors.New("invalid SSH signing input")
	}
	raw, err := output(invoke("sign", k.handle, []byte(algorithm+"\x00"), data))
	runtime.KeepAlive(k)
	if err != nil {
		return nil, err
	}
	return &ssh.Signature{Format: algorithm, Blob: raw}, nil
}
func verify(public ssh.PublicKey, message []byte, signature *ssh.Signature) error {
	k, err := adopt(invoke("public", 0, ssh.MarshalAuthorizedKey(public)))
	if err != nil {
		return err
	}
	defer k.Close()
	v, err := invoke("verify", k.handle, []byte(signature.Format+"\x00"), message, signature.Blob)
	if err != nil || !v.Bool() {
		return errors.New("invalid SSH signature")
	}
	return nil
}
func ParseRecipient(public string) (age.Recipient, error) {
	if len(public) > 65536 {
		return nil, errors.New("SSH public key too large")
	}
	k, err := adopt(invoke("public", 0, []byte(public)))
	if err != nil {
		return nil, err
	}
	return &recipient{k}, nil
}
func ParseIdentity(private, pass []byte) (age.Identity, error) {
	if bytes.IndexByte(pass, 0) >= 0 {
		return goParseIdentity(private, pass)
	}
	k, err := privateKey(private, pass)
	if err != nil {
		return nil, err
	}
	return &identity{k}, nil
}
func (r *recipient) Close() error { return r.key.Close() }
func (i *identity) Close() error  { return i.key.Close() }
func fingerprint(k *wasmKey) string {
	h := sha256.Sum256(k.public.Marshal())
	return base64.RawStdEncoding.EncodeToString(h[:4])
}
func (r *recipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	if r.key.handle == 0 || len(fileKey) > 4096 {
		return nil, errors.New("invalid SSH key wrapping input")
	}
	v, err := invoke("wrap", r.key.handle, fileKey)
	runtime.KeepAlive(r.key)
	if err != nil || v.IsNull() || v.IsUndefined() {
		return nil, errors.New("native SSH key wrap failed")
	}
	body, err := output(v.Get("body"), nil)
	if err != nil {
		return nil, err
	}
	ep, err := output(v.Get("ep"), nil)
	if err != nil {
		return nil, err
	}
	args := []string{fingerprint(r.key)}
	kind := r.key.public.Type()
	if kind == ssh.KeyAlgoED25519 {
		args = append(args, base64.RawStdEncoding.EncodeToString(ep))
	}
	return []*age.Stanza{{Type: kind, Args: args, Body: body}}, nil
}
func (i *identity) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	if i.key.handle == 0 {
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
			var err error
			ep, err = base64.RawStdEncoding.Strict().DecodeString(s.Args[1])
			if err != nil || len(ep) != 32 {
				return nil, errors.New("invalid X25519 ephemeral public key")
			}
		}
		if s.Args[0] != fingerprint(i.key) {
			continue
		}
		if len(s.Body) > 8192 {
			continue
		}
		out, err := output(invoke("unwrap", i.key.handle, ep, s.Body))
		runtime.KeepAlive(i.key)
		if err == nil {
			return out, nil
		}
	}
	return nil, age.ErrIncorrectIdentity
}
func (r *recipient) Seal(data []byte) ([]byte, error) {
	if r.key.handle == 0 || len(data) > 4096 {
		return nil, errors.New("invalid key envelope plaintext")
	}
	out, err := output(invoke("seal", r.key.handle, data))
	runtime.KeepAlive(r.key)
	return out, err
}
func (i *identity) Open(data []byte) ([]byte, error) {
	if i.key.handle == 0 || len(data) > 65536 {
		return nil, errors.New("invalid key envelope ciphertext")
	}
	out, err := output(invoke("open", i.key.handle, data))
	runtime.KeepAlive(i.key)
	return out, err
}
