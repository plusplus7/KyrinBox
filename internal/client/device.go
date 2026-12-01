package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
)

func (c *Client) Pair(ctx context.Context, cfg *Config, key *Key, name string, bootstrap bool, root string, epoch int64) error {
	return errors.New("add the SSH public key in the web console; terminal registration is unavailable")
}
func (c *Client) Approve(ctx context.Context, cfg *Config, key *Key, fingerprint string) error {
	return errors.New("manage public keys in the web console; terminal approval is unavailable")
}
func (c *Client) RevokeDevice(ctx context.Context, fingerprint string, configs ...*Config) error {
	_, _, err := c.request(ctx, c.Origin, "DELETE", "/api/v1/devices/"+url.PathEscape(fingerprint), nil, c.Credential, nil)
	if err == nil {
		for _, cfg := range configs {
			if cfg != nil {
				found := false
				for _, fp := range cfg.Pin.Revoked {
					if fp == fingerprint {
						found = true
					}
				}
				if !found {
					cfg.Pin.Revoked = append(cfg.Pin.Revoked, fingerprint)
				}
			}
		}
	}
	return err
}
func (c *Client) RenameDevice(ctx context.Context, fingerprint, name string) error {
	raw, _ := json.Marshal(struct {
		Name string `json:"name"`
	}{name})
	_, _, err := c.request(ctx, c.Origin, "PATCH", "/api/v1/devices/"+url.PathEscape(fingerprint), raw, c.Credential, nil)
	return err
}
func (c *Client) ResetDevices(ctx context.Context) error {
	_, _, err := c.request(ctx, c.Origin, "POST", "/api/v1/devices/reset", []byte(`{"confirm":true}`), c.Credential, nil)
	return err
}
