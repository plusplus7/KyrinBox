// Package cryptobox performs local-only encryption. It has no network or storage dependencies.
package cryptobox

import (
	"bytes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"filippo.io/age"
	"io"
	"kyrinbox/internal/aeadcore"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/sshcore"
	"unicode/utf8"
)

const MaxText = 1 << 20

func closeNative(value any) {
	if closer, ok := value.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}

func ParseIdentity(private, passphrase []byte) (age.Identity, error) {
	return sshcore.ParseIdentity(private, passphrase)
}
func ParseRecipient(public string) (age.Recipient, error) {
	return sshcore.ParseRecipient(public)
}
func SealKey(data []byte, recipient age.Recipient) ([]byte, error) {
	if len(data) > 4096 {
		return nil, errors.New("key envelope plaintext too large")
	}
	if native, ok := recipient.(interface{ Seal([]byte) ([]byte, error) }); ok {
		return native.Seal(data)
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, recipient)
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(data); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func OpenKey(data []byte, identity age.Identity) ([]byte, error) {
	if len(data) > 64<<10 {
		return nil, errors.New("envelope too large")
	}
	if native, ok := identity.(interface{ Open([]byte) ([]byte, error) }); ok {
		return native.Open(data)
	}
	r, err := age.Decrypt(bytes.NewReader(data), identity)
	if err != nil {
		return nil, errors.New("key envelope cannot be decrypted")
	}
	v, err := io.ReadAll(io.LimitReader(r, 4097))
	if err != nil || len(v) > 4096 {
		return nil, errors.New("invalid key envelope")
	}
	return v, nil
}
func aead(key []byte) (cipher.AEAD, error) { return aeadcore.New(key) }

func binding(b protocol.Body) ([]byte, error) {
	if b.Version != protocol.Version || b.ID == "" || len(b.ID) > 128 {
		return nil, errors.New("invalid body version or identifier")
	}
	if _, err := protocol.Origin(b.Instance, false); err != nil {
		return nil, err
	}
	return json.Marshal(protocol.Binding{Version: b.Version, Instance: b.Instance, ID: b.ID})
}
func digest(b protocol.Body) string {
	v, _ := json.Marshal(b)
	h := sha256.Sum256(v)
	return hex.EncodeToString(h[:])
}
func Encrypt(instance, id string, text []byte, publicKeys []string) (protocol.Body, [][]byte, error) {
	b := protocol.Body{Version: protocol.Version, Instance: instance, ID: id}
	aad, err := binding(b)
	if err != nil {
		return b, nil, err
	}
	if len(text) > MaxText || !utf8.Valid(text) || len(publicKeys) == 0 {
		return b, nil, errors.New("expected bounded UTF-8 text and recipients")
	}
	recipients := make([]age.Recipient, len(publicKeys))
	for i, p := range publicKeys {
		recipients[i], err = ParseRecipient(p)
		if err != nil {
			return b, nil, err
		}
		defer closeNative(recipients[i])
	}
	key := make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return b, nil, err
	}
	defer clear(key)
	c, _ := aead(key)
	b.Nonce = make([]byte, c.NonceSize())
	if _, err = rand.Read(b.Nonce); err != nil {
		return b, nil, err
	}
	b.Ciphertext = c.Seal(nil, b.Nonce, text, aad)
	e := protocol.Envelope{Version: b.Version, Instance: b.Instance, ID: b.ID, Digest: digest(b), Key: key}
	raw, err := json.Marshal(e)
	if err != nil {
		return b, nil, err
	}
	defer clear(raw)
	envelopes := make([][]byte, len(recipients))
	for i, r := range recipients {
		envelopes[i], err = SealKey(raw, r)
		if err != nil {
			return protocol.Body{}, nil, err
		}
	}
	return b, envelopes, nil
}
func unwrap(b protocol.Body, sealed, private, pass []byte) (protocol.Envelope, error) {
	var e protocol.Envelope
	identity, err := ParseIdentity(private, pass)
	if err != nil {
		return e, err
	}
	defer closeNative(identity)
	raw, err := OpenKey(sealed, identity)
	if err != nil {
		return e, err
	}
	defer clear(raw)
	if err = json.Unmarshal(raw, &e); err != nil {
		return e, errors.New("invalid envelope")
	}
	if e.Version != b.Version || e.Instance != b.Instance || e.ID != b.ID || e.Digest != digest(b) || len(e.Key) != 32 {
		clear(e.Key)
		return protocol.Envelope{}, errors.New("envelope binding mismatch")
	}
	return e, nil
}
func Decrypt(b protocol.Body, sealed, private, pass []byte) ([]byte, error) {
	aad, err := binding(b)
	if err != nil {
		return nil, err
	}
	if len(b.Nonce) != 12 || len(b.Ciphertext) < 16 || len(b.Ciphertext) > MaxText+16 {
		return nil, errors.New("invalid encrypted body")
	}
	e, err := unwrap(b, sealed, private, pass)
	if err != nil {
		return nil, err
	}
	defer clear(e.Key)
	c, err := aead(e.Key)
	if err != nil {
		return nil, err
	}
	if len(b.Nonce) != c.NonceSize() || len(b.Ciphertext) > MaxText+c.Overhead() {
		return nil, errors.New("invalid encrypted body")
	}
	text, err := c.Open(nil, b.Nonce, b.Ciphertext, aad)
	if err != nil {
		return nil, errors.New("body authentication failed")
	}
	if !utf8.Valid(text) {
		clear(text)
		return nil, errors.New("invalid text")
	}
	return text, nil
}
func Rewrap(b protocol.Body, sealed, private, pass []byte, newPublic string) ([]byte, error) {
	if _, err := binding(b); err != nil {
		return nil, err
	}
	if len(b.Nonce) != 12 || len(b.Ciphertext) < 16 || len(b.Ciphertext) > MaxText+16 {
		return nil, errors.New("invalid encrypted body")
	}
	e, err := unwrap(b, sealed, private, pass)
	if err != nil {
		return nil, err
	}
	defer clear(e.Key)
	r, err := ParseRecipient(newPublic)
	if err != nil {
		return nil, err
	}
	defer closeNative(r)
	raw, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	return SealKey(raw, r)
}
