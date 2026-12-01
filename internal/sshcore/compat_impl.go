package sshcore

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rsa"
	"errors"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
)

func rawPrivate(private, pass []byte) (any, error) {
	var k any
	var e error
	if len(pass) > 0 {
		k, e = ssh.ParseRawPrivateKeyWithPassphrase(private, pass)
	} else {
		k, e = ssh.ParseRawPrivateKey(private)
	}
	if e != nil {
		return nil, errors.New("cannot unlock SSH private key")
	}
	switch v := k.(type) {
	case ed25519.PrivateKey, *ed25519.PrivateKey:
		return k, nil
	case *rsa.PrivateKey:
		if v.N.BitLen() >= 2048 {
			return k, nil
		}
	}
	return nil, errors.New("unsupported SSH key; use Ed25519 or RSA >=2048")
}
func goParseSigner(private, pass []byte) (ssh.Signer, error) {
	k, e := rawPrivate(private, pass)
	if e != nil {
		return nil, e
	}
	return ssh.NewSignerFromKey(k)
}
func goParseIdentity(private, pass []byte) (age.Identity, error) {
	k, e := rawPrivate(private, pass)
	if e != nil {
		return nil, e
	}
	switch v := k.(type) {
	case ed25519.PrivateKey:
		return agessh.NewEd25519Identity(v)
	case *ed25519.PrivateKey:
		return agessh.NewEd25519Identity(*v)
	case *rsa.PrivateKey:
		return agessh.NewRSAIdentity(v)
	}
	return nil, errors.New("unsupported identity")
}
func goParseRecipient(public string) (age.Recipient, error) {
	k, _, options, rest, e := ssh.ParseAuthorizedKey([]byte(public))
	if e != nil || len(options) > 0 || len(bytes.TrimSpace(rest)) > 0 {
		return nil, errors.New("expected one SSH public key")
	}
	switch k.Type() {
	case ssh.KeyAlgoED25519:
	case ssh.KeyAlgoRSA:
		r, ok := k.(ssh.CryptoPublicKey).CryptoPublicKey().(*rsa.PublicKey)
		if !ok || r.N.BitLen() < 2048 {
			return nil, errors.New("RSA must be at least 2048 bits")
		}
	default:
		return nil, errors.New("unsupported SSH recipient")
	}
	return agessh.ParseRecipient(public)
}
