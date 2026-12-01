// Package sharecrypto encrypts receipt shares locally, without network access.
package sharecrypto

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"kyrinbox/internal/aeadcore"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"unicode/utf8"
)

func binding(b protocol.Body) ([]byte, error) {
	if b.Version != protocol.Version || b.ID == "" || len(b.ID) > 128 {
		return nil, errors.New("invalid share binding")
	}
	if _, err := protocol.Origin(b.Instance, false); err != nil {
		return nil, err
	}
	return json.Marshal(protocol.Binding{Version: b.Version, Instance: b.Instance, ID: b.ID})
}
func aead(key []byte) (cipher.AEAD, error) { return aeadcore.New(key) }

func Seal(origin, id string, text, key []byte) (protocol.Body, error) {
	b := protocol.Body{Version: protocol.Version, Instance: origin, ID: id}
	aad, err := binding(b)
	if err != nil {
		return b, err
	}
	if len(text) > cryptobox.MaxText || !utf8.Valid(text) {
		return b, errors.New("expected bounded UTF-8 text")
	}
	a, err := aead(key)
	if err != nil {
		return b, err
	}
	b.Nonce = make([]byte, a.NonceSize())
	if _, err = rand.Read(b.Nonce); err != nil {
		return b, err
	}
	b.Ciphertext = a.Seal(nil, b.Nonce, text, aad)
	return b, nil
}
func Open(b protocol.Body, key []byte) ([]byte, error) {
	aad, err := binding(b)
	if err != nil {
		return nil, err
	}
	a, err := aead(key)
	if err != nil {
		return nil, err
	}
	if len(b.Nonce) != a.NonceSize() || len(b.Ciphertext) < a.Overhead() || len(b.Ciphertext) > cryptobox.MaxText+a.Overhead() {
		return nil, errors.New("invalid encrypted body")
	}
	text, err := a.Open(nil, b.Nonce, b.Ciphertext, aad)
	if err != nil {
		return nil, errors.New("share authentication failed")
	}
	if !utf8.Valid(text) {
		clear(text)
		return nil, errors.New("invalid UTF-8 text")
	}
	return text, nil
}
