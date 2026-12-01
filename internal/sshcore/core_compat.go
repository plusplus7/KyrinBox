//go:build (!cgo && !js) || (js && aeadcompat)

package sshcore

import (
	"filippo.io/age"
	"golang.org/x/crypto/ssh"
)

const Backend = "go-ssh-compatibility"
const EnvelopeBackend = "go-age-compatibility"

func verify(public ssh.PublicKey, message []byte, signature *ssh.Signature) error {
	return public.Verify(message, signature)
}

func ParseSigner(private, pass []byte) (ssh.Signer, error)     { return goParseSigner(private, pass) }
func ParseIdentity(private, pass []byte) (age.Identity, error) { return goParseIdentity(private, pass) }
func ParseRecipient(public string) (age.Recipient, error)      { return goParseRecipient(public) }
func SignerBackend(ssh.Signer) string                          { return Backend }
