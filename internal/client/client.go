// Package client implements outbound HTTPS client operations; private keys stay local.
package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/receipt"
	"kyrinbox/internal/sharecrypto"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"
)

type Client struct {
	CredentialKind string
	Origin         string
	HTTP           *http.Client
	Credential     string
	Account        string
}

func New(origin string, transport *http.Client) (*Client, error) {
	origin, err := protocol.Origin(origin, false)
	if err != nil {
		return nil, err
	}
	var h http.Client
	if transport != nil {
		h = *transport
	} else {
		h = http.Client{Timeout: 30 * time.Second}
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }
	return &Client{Origin: origin, HTTP: &h}, nil
}
func (c *Client) request(ctx context.Context, origin, method, path string, body []byte, credential string, headers map[string]string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, errors.New("invalid request")
	}
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, errors.New("HTTPS request failed")
	}
	defer response.Body.Close()
	value, err := io.ReadAll(io.LimitReader(response.Body, (10<<20)+1))
	if err != nil || len(value) > 10<<20 {
		return nil, response.StatusCode, errors.New("incomplete or oversized response")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, response.StatusCode, fmt.Errorf("request rejected (HTTP %d)", response.StatusCode)
	}
	return value, response.StatusCode, nil
}

type Shared struct {
	Receipt          receipt.Receipt
	DeleteCredential string
}

func (c *Client) Share(ctx context.Context, text []byte) (Shared, error) {
	if len(text) > cryptobox.MaxText || !utf8.Valid(text) {
		return Shared{}, errors.New("expected UTF-8 text at most 1 MiB")
	}
	r, err := receipt.New(c.Origin)
	if err != nil {
		return Shared{}, err
	}
	key, claim, err := r.Keys()
	if err != nil {
		return Shared{}, err
	}
	defer clear(key)
	defer clear(claim)
	body, err := sharecrypto.Seal(r.Origin, r.ID, text, key)
	if err != nil {
		return Shared{}, err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Shared{}, err
	}
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		return Shared{}, err
	}
	deleteCredential := base64.RawURLEncoding.EncodeToString(token)
	claimCredential := base64.RawURLEncoding.EncodeToString(claim)
	claimHash := sha256.Sum256([]byte(claimCredential))
	deleteHash := sha256.Sum256([]byte(deleteCredential))
	payload, _ := json.Marshal(struct {
		ID         string `json:"id"`
		Ciphertext []byte `json:"ciphertext"`
		ClaimHash  []byte `json:"claim_hash"`
		DeleteHash []byte `json:"delete_hash"`
	}{r.ID, raw, claimHash[:], deleteHash[:]})
	credential := c.Credential
	if c.CredentialKind == "key" {
		credential = ""
	}
	_, _, err = c.request(ctx, c.Origin, "POST", "/api/v1/shares", payload, credential, nil)
	if err != nil {
		return Shared{}, err
	}
	return Shared{r, deleteCredential}, nil
}
func (c *Client) Claim(ctx context.Context, value string, confirm func(string) bool) ([]byte, error) {
	r, err := receipt.Parse(value)
	if err != nil {
		return nil, err
	}
	if r.Origin != c.Origin && (confirm == nil || !confirm(r.Origin)) {
		return nil, errors.New("receipt origin requires confirmation")
	}
	key, claim, err := r.Keys()
	if err != nil {
		return nil, err
	}
	defer clear(key)
	defer clear(claim)
	raw, _, err := c.request(ctx, r.Origin, "POST", "/api/v1/shares/"+r.ID+"/claim", nil, base64.RawURLEncoding.EncodeToString(claim), nil)
	if err != nil {
		return nil, fmt.Errorf("claim failed; interrupted delivery may be unrecoverable; do not automatically retry: %w", err)
	}
	var body protocol.Body
	if json.Unmarshal(raw, &body) != nil || body.Instance != r.Origin || body.ID != r.ID {
		return nil, errors.New("invalid share body binding")
	}
	return sharecrypto.Open(body, key)
}

func (c *Client) DeleteShare(ctx context.Context, id, credential string) error {
	_, _, err := c.request(ctx, c.Origin, "DELETE", "/api/v1/shares/"+url.PathEscape(id), nil, credential, nil)
	return err
}
