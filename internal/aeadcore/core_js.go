//go:build js && wasm && !aeadcompat

package aeadcore

import (
	"crypto/cipher"
	"errors"
	"syscall/js"
)

const Backend = "cpp-openssl-wasm"

type core struct{ key [32]byte }

func New(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("expected AES-256 key")
	}
	if js.Global().Get("kyrinAEAD").Type() != js.TypeFunction {
		return nil, errors.New("C++ WASM core unavailable")
	}
	a := &core{}
	copy(a.key[:], key)
	return a, nil
}
func (*core) NonceSize() int { return 12 }
func (*core) Overhead() int  { return 16 }
func jsBytes(b []byte) js.Value {
	v := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(v, b)
	return v
}
func (a *core) crypt(encrypt bool, nonce, input, aad []byte) (out []byte, err error) {
	if len(nonce) != 12 || len(aad) > 4096 || (encrypt && len(input) > 1<<20) || (!encrypt && (len(input) < 16 || len(input) > 1<<20+16)) {
		return nil, errors.New("invalid AEAD input")
	}
	key, n, i, ad := jsBytes(a.key[:]), jsBytes(nonce), jsBytes(input), jsBytes(aad)
	defer func() {
		for _, v := range []js.Value{key, n, i, ad} {
			v.Call("fill", 0)
		}
		if recover() != nil {
			clear(out)
			out = nil
			err = errors.New("AEAD operation failed")
		}
	}()
	result := js.Global().Get("kyrinAEAD").Invoke(encrypt, key, n, i, ad)
	if result.IsNull() || result.IsUndefined() {
		return nil, errors.New("AEAD operation failed")
	}
	defer result.Call("fill", 0)
	out = make([]byte, result.Length())
	js.CopyBytesToGo(out, result)
	return out, nil
}
func (a *core) Seal(dst, nonce, input, aad []byte) []byte {
	out, e := a.crypt(true, nonce, input, aad)
	if e != nil {
		panic(e)
	}
	defer clear(out)
	return append(dst, out...)
}
func (a *core) Open(dst, nonce, input, aad []byte) ([]byte, error) {
	out, e := a.crypt(false, nonce, input, aad)
	if e != nil {
		return nil, e
	}
	defer clear(out)
	return append(dst, out...), nil
}
