package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/sshcore"
	"kyrinbox/internal/trust"
	"strconv"
	"strings"
	"time"
)

type LoginChallenge struct {
	ID              string    `json:"id"`
	PollSecret      string    `json:"poll_secret"`
	ApprovalCode    string    `json:"approval_code"`
	ExpiresAt       time.Time `json:"expires_at"`
	VerificationURI string    `json:"verification_uri"`
}

func (c *Client) StartLogin(ctx context.Context) (LoginChallenge, error) {
	var v LoginChallenge
	b, _, err := c.request(ctx, c.Origin, "POST", "/api/v1/login/start", []byte(`{}`), "", nil)
	if err != nil {
		return v, err
	}
	if json.Unmarshal(b, &v) != nil || v.ID == "" || v.PollSecret == "" || v.ApprovalCode == "" || v.ExpiresAt.Before(time.Now()) {
		return v, errors.New("invalid login challenge")
	}
	return v, nil
}
func (c *Client) PollLogin(ctx context.Context, v LoginChallenge) (bool, error) {
	if !time.Now().Before(v.ExpiresAt) {
		return false, errors.New("login challenge expired")
	}
	body, _ := json.Marshal(struct {
		ID         string `json:"id"`
		PollSecret string `json:"poll_secret"`
	}{v.ID, v.PollSecret})
	b, status, err := c.request(ctx, c.Origin, "POST", "/api/v1/login/poll", body, "", nil)
	if err != nil {
		return false, err
	}
	if status == 202 {
		return true, nil
	}
	var result struct {
		Credential string `json:"credential"`
		Account    string `json:"account"`
	}
	if json.Unmarshal(b, &result) != nil || result.Credential == "" || result.Account == "" {
		return false, errors.New("invalid login authorization")
	}
	c.Credential = result.Credential
	c.CredentialKind = "legacy"
	c.Account = result.Account
	return false, nil
}

type Key struct {
	Private     []byte
	Passphrase  []byte
	Signer      ssh.Signer
	Fingerprint string
	Public      string
}

func UnlockKey(private, pass []byte) (*Key, error) {
	signer, err := sshcore.ParseSigner(private, pass)
	if err != nil {
		return nil, errors.New("cannot unlock SSH private key")
	}
	return &Key{Private: private, Passphrase: pass, Signer: signer, Fingerprint: ssh.FingerprintSHA256(signer.PublicKey()), Public: string(ssh.MarshalAuthorizedKey(signer.PublicKey()))}, nil
}
func (k *Key) Clear() {
	clear(k.Private)
	clear(k.Passphrase)
	if closer, ok := k.Signer.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
	k.Signer = nil
}
func (c *Client) signedRequest(ctx context.Context, key *Key, method, path string, body []byte) ([]byte, int, error) {
	if c.Account == "" || c.Credential == "" {
		return nil, 0, errors.New("login required")
	}
	digest := trust.Digest(body)
	scope, _ := json.Marshal(struct {
		Method     string `json:"method"`
		Path       string `json:"path"`
		BodyDigest string `json:"body_digest"`
	}{method, path, digest})
	raw, _, err := c.request(ctx, c.Origin, "POST", "/api/v1/device-challenges", scope, c.Credential, nil)
	if err != nil {
		return nil, 0, err
	}
	var challenge protocol.Request
	if json.Unmarshal(raw, &challenge) != nil || challenge.Version != 1 || challenge.Instance != c.Origin || challenge.Account != c.Account || challenge.Method != method || challenge.Path != path || challenge.BodyDigest != digest || challenge.Challenge == "" {
		return nil, 0, errors.New("server returned an incorrectly scoped SSH challenge")
	}
	signature, err := trust.SignRequest(key.Signer, challenge)
	if err != nil {
		return nil, 0, err
	}
	return c.request(ctx, c.Origin, method, path, body, c.Credential, map[string]string{"X-Kyrin-Fingerprint": key.Fingerprint, "X-Kyrin-Challenge": challenge.Challenge, "X-Kyrin-Signature": base64.StdEncoding.EncodeToString(signature)})
}
func (c *Client) roster(ctx context.Context) (trust.Roster, error) {
	var roster trust.Roster
	b, _, err := c.request(ctx, c.Origin, "GET", "/api/v1/devices", nil, c.Credential, nil)
	if err != nil {
		return roster, err
	}
	if json.Unmarshal(b, &roster) != nil || roster.Instance != c.Origin || roster.Account != c.Account {
		return roster, errors.New("invalid account roster")
	}
	return roster, nil
}
func (c *Client) VerifiedRoster(ctx context.Context, cfg *Config) (trust.Roster, error) {
	roster, err := c.roster(ctx)
	if err != nil {
		return roster, err
	}
	if err = trust.VerifyRoster(roster, cfg.Pin); err != nil {
		return trust.Roster{}, err
	}
	cfg.Pin = trust.PinFromRoster(roster)
	return roster, nil
}

// AuthenticateKey proves possession of a previously web-admitted key; it never registers one.
func (c *Client) AuthenticateKey(ctx context.Context, key *Key, account string) error {
	raw, _ := json.Marshal(map[string]string{"fingerprint": key.Fingerprint, "account": account})
	response, status, err := c.request(ctx, c.Origin, "POST", "/api/v1/key-login/start", raw, "", nil)
	if err != nil {
		if status == 409 {
			return errors.New("key is registered in multiple accounts; select --account ACCOUNT")
		}
		return err
	}
	var request protocol.Request
	if json.Unmarshal(response, &request) != nil {
		return errors.New("invalid key-login challenge")
	}
	epochText, nonce, ok := strings.Cut(request.Challenge, ".")
	epoch, parseErr := strconv.ParseInt(epochText, 10, 64)
	if !ok || nonce == "" || parseErr != nil || epoch < 1 || request.Version != 1 || request.Instance != c.Origin || request.Account == "" || account != "" && request.Account != account || request.Method != "POST" || request.Path != "/api/v1/key-login/finish" || request.BodyDigest != trust.KeyLoginDigest(key.Fingerprint, epoch) {
		return errors.New("incorrectly scoped key-login challenge")
	}
	signature, err := trust.SignRequest(key.Signer, request)
	if err != nil {
		return err
	}
	raw, _ = json.Marshal(map[string]any{"fingerprint": key.Fingerprint, "request": request, "signature": signature})
	response, _, err = c.request(ctx, c.Origin, "POST", "/api/v1/key-login/finish", raw, "", nil)
	if err != nil {
		return err
	}
	var result struct {
		Credential string `json:"credential"`
		Account    string `json:"account"`
	}
	if json.Unmarshal(response, &result) != nil || result.Credential == "" || result.Account != request.Account {
		return errors.New("invalid key-login authorization")
	}
	c.Account = result.Account
	c.Credential = result.Credential
	c.CredentialKind = "key"
	return nil
}
