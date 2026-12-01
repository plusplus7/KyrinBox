// Package protocol defines versioned wire data. Never include private keys or receipt words in server requests.
package protocol

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const Version = 1
const SignatureNamespace = "kyrinbox/request/v1"

type Request struct {
	Version    int    `json:"version"`
	Instance   string `json:"instance"`
	Account    string `json:"account"`
	Challenge  string `json:"challenge"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	BodyDigest string `json:"body_digest"`
}

func (r Request) Canonical() ([]byte, error) {
	if r.Version != Version || r.Account == "" || r.Challenge == "" || r.Method == "" || !strings.HasPrefix(r.Path, "/api/v1/") || r.BodyDigest == "" {
		return nil, errors.New("invalid request scope")
	}
	if _, err := Origin(r.Instance, false); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}
func Origin(raw string, development bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Host == "" || u.Hostname() == "" || len(raw) > 512 || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.Opaque != "" || u.ForceQuery {
		return "", errors.New("invalid instance origin")
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return "", errors.New("invalid origin port")
		}
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if !development || u.Scheme != "http" || !(u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
			return "", errors.New("HTTPS required")
		}
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

type Body struct {
	Version    int    `json:"version"`
	Instance   string `json:"instance"`
	ID         string `json:"id"`
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ciphertext"`
}
type Binding struct {
	Version  int    `json:"version"`
	Instance string `json:"instance"`
	ID       string `json:"id"`
}
type Envelope struct {
	Version  int    `json:"version"`
	Instance string `json:"instance"`
	ID       string `json:"id"`
	Digest   string `json:"digest"`
	Key      []byte `json:"key"`
}
