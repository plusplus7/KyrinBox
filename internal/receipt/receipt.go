// Package receipt implements high-entropy offline sharing receipts. Words are
// independent random selections, not BIP39 mnemonics or human passwords.
package receipt

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"golang.org/x/crypto/hkdf"
	"io"
	"kyrinbox/internal/protocol"
	"net/url"
	"strings"
)

//go:embed english.txt
var wordList string
var words = strings.Fields(wordList)

type Receipt struct {
	Origin string
	ID     string
	Words  []string
}

func New(origin string) (Receipt, error) {
	origin, err := protocol.Origin(origin, false)
	if err != nil {
		return Receipt{}, err
	}
	r := Receipt{Origin: origin, Words: make([]string, 12)}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return r, err
	}
	r.ID = base64.RawURLEncoding.EncodeToString(id[:])
	for i := range r.Words {
		var b [2]byte
		if _, err = rand.Read(b[:]); err != nil {
			return Receipt{}, err
		}
		r.Words[i] = words[binary.BigEndian.Uint16(b[:])&2047]
	}
	return r, nil
}
func (r Receipt) Text() string {
	return "kyrin1 " + r.Origin + " " + r.ID + " " + strings.Join(r.Words, "-")
}
func (r Receipt) Link() string { return r.Origin + "/receive#" + url.PathEscape(r.Text()) }
func Parse(value string) (Receipt, error) {
	var linkOrigin string
	if strings.HasPrefix(value, "https://") {
		u, err := url.Parse(value)
		if err != nil || u.RawQuery != "" || u.User != nil || u.Path != "/receive" || u.Fragment == "" {
			return Receipt{}, errors.New("invalid receipt link")
		}
		linkOrigin = "https://" + u.Host
		value = u.Fragment
	}
	parts := strings.Fields(value)
	if len(parts) != 4 || parts[0] != "kyrin1" {
		return Receipt{}, errors.New("invalid receipt format")
	}
	origin, err := protocol.Origin(parts[1], false)
	if err != nil {
		return Receipt{}, err
	}
	if linkOrigin != "" && linkOrigin != origin {
		return Receipt{}, errors.New("receipt origin mismatch")
	}
	r := Receipt{Origin: origin, ID: parts[2], Words: strings.Split(parts[3], "-")}
	if err = r.validate(); err != nil {
		return Receipt{}, err
	}
	return r, nil
}
func (r Receipt) validate() error {
	if _, err := protocol.Origin(r.Origin, false); err != nil {
		return err
	}
	id, err := base64.RawURLEncoding.DecodeString(r.ID)
	if err != nil || len(id) != 16 || base64.RawURLEncoding.EncodeToString(id) != r.ID {
		return errors.New("invalid share identifier")
	}
	if len(r.Words) != 12 {
		return errors.New("expected 12 random words")
	}
	for _, w := range r.Words {
		found := false
		for _, known := range words {
			if w == known {
				found = true
				break
			}
		}
		if !found {
			return errors.New("unknown receipt word")
		}
	}
	return nil
}
func (r Receipt) Keys() ([]byte, []byte, error) {
	if err := r.validate(); err != nil {
		return nil, nil, err
	}
	derive := func(label string) []byte {
		k := make([]byte, 32)
		reader := hkdf.New(sha256.New, []byte(strings.Join(r.Words, "-")), []byte(r.Origin+"\n"+r.ID), []byte("kyrinbox/share/v1/"+label))
		_, _ = io.ReadFull(reader, k)
		return k
	}
	return derive("content"), derive("claim"), nil
}
