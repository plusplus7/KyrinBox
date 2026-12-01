package sshcore

import (
	"crypto/rsa"
	"errors"

	"golang.org/x/crypto/ssh"
)

// Verify checks supported SSH signatures without exposing transport or key
// contents in errors. Native builds use EVP; compatibility builds use Go SSH.
func Verify(key ssh.PublicKey, message []byte, signature *ssh.Signature) error {
	if key == nil || signature == nil || len(message) > 2<<20 || len(signature.Blob) == 0 || len(signature.Blob) > 16384 {
		return errors.New("invalid SSH signature")
	}
	switch key.Type() {
	case ssh.KeyAlgoED25519:
		if signature.Format != ssh.KeyAlgoED25519 {
			return errors.New("invalid SSH signature algorithm")
		}
	case ssh.KeyAlgoRSA:
		public, ok := key.(ssh.CryptoPublicKey)
		if !ok {
			return errors.New("invalid RSA verification key")
		}
		rsaKey, ok := public.CryptoPublicKey().(*rsa.PublicKey)
		if !ok || rsaKey == nil || rsaKey.N == nil || rsaKey.N.BitLen() < 2048 {
			return errors.New("RSA must be at least 2048 bits")
		}
		if signature.Format != ssh.KeyAlgoRSASHA256 && signature.Format != ssh.KeyAlgoRSASHA512 {
			return errors.New("invalid SSH signature algorithm")
		}
	default:
		return errors.New("unsupported SSH verification key")
	}
	return verify(key, message, signature)
}
