package client

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"time"
)

func (a *CLI) loadKey(path string) (*Key, error) {
	if path == "" {
		return nil, errors.New("select a supported SSH private key with --key")
	}
	raw, err := readBoundedFile(path, 1<<20)
	if err != nil {
		return nil, err
	}
	var pass []byte
	_, parseErr := ssh.ParseRawPrivateKey(raw)
	var missing *ssh.PassphraseMissingError
	if errors.As(parseErr, &missing) {
		pass, err = a.Prompt("Existing SSH key passphrase", true)
		if err != nil {
			clear(raw)
			return nil, err
		}
	}
	key, err := UnlockKey(raw, pass)
	if err != nil {
		clear(raw)
		clear(pass)
	}
	return key, err
}
func (a *CLI) accountCommand(ctx context.Context, c *Client, cfg *Config, args []string) (result error) {
	command := args[0]
	if command == "login" {
		if len(args) != 1 {
			return errors.New("usage: login")
		}
		challenge, err := c.StartLogin(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(a.Err, "Open %s on any browser and approve code %s. Expires %s.\n", challenge.VerificationURI, challenge.ApprovalCode, challenge.ExpiresAt.Format(time.RFC3339))
		for {
			pending, err := c.PollLogin(ctx, challenge)
			if err != nil {
				return err
			}
			if !pending {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		if cfg.Origin != c.Origin || cfg.Account != c.Account {
			*cfg = Config{Origin: c.Origin}
		}
		cfg.Credential = c.Credential
		cfg.CredentialKind = c.CredentialKind
		cfg.Account = c.Account
		return SaveConfig(a.ConfigPath, *cfg)
	}
	if command == "device" && (len(args) < 2 || args[1] != "list") {
		return errors.New("manage public keys in the web console; add the SSH public key there, then use send/list/receive/grant/delete with --key")
	}
	if command == "logout" {
		if len(args) != 1 {
			return errors.New("usage: logout")
		}
		if c.Credential == "" {
			return errors.New("no saved credential")
		}
		if _, _, err := c.request(ctx, c.Origin, "POST", "/api/v1/logout", []byte(`{}`), c.Credential, nil); err != nil {
			return err
		}
		cfg.Credential = ""
		return SaveConfig(a.ConfigPath, *cfg)
	}
	switch command {
	case "send", "receive", "grant", "list", "delete", "device":
	default:
		return errors.New("unknown command")
	}
	f := flags(command, a.Err)
	defaultKey := ""
	if cfg.Origin == c.Origin {
		defaultKey = cfg.KeyPath
	}
	keyPath := f.String("key", defaultKey, "supported SSH private key path")
	account := f.String("account", "", "account selection when this key is registered in multiple accounts")
	file := f.String("file", "", "UTF-8 input file (send)")
	output := f.String("output", "", "new plaintext output file (receive)")
	operands := args[1:]
	if command == "device" {
		operands = args[2:]
	}
	if err := parseEntryFlags(f, operands); err != nil {
		return err
	}
	rest := f.Args()
	want := 0
	switch command {
	case "receive", "delete":
		want = 1
	case "grant":
		want = 2
	}
	if len(rest) != want {
		return errors.New("usage: send/list/device list [--key PATH] [--account ACCOUNT] | receive/delete ENTRY_ID | grant ENTRY_ID FINGERPRINT")
	}
	key, err := a.loadKey(*keyPath)
	if err != nil {
		return err
	}
	defer key.Clear()
	hint := *account
	if hint == "" && cfg.Origin == c.Origin && cfg.Fingerprint == key.Fingerprint {
		hint = cfg.Account
	}
	c.Credential = ""
	c.Account = ""
	if err = c.AuthenticateKey(ctx, key, hint); err != nil {
		return err
	}
	if cfg.Origin != c.Origin || cfg.Account != c.Account {
		*cfg = Config{Origin: c.Origin}
	}
	cfg.Origin = c.Origin
	cfg.Account = c.Account
	cfg.Credential = c.Credential
	cfg.CredentialKind = c.CredentialKind
	cfg.Fingerprint = key.Fingerprint
	cfg.KeyPath = *keyPath
	defer func() {
		if err := SaveConfig(a.ConfigPath, *cfg); result == nil {
			result = err
		}
	}()
	switch command {
	case "device":
		return a.deviceCommand(ctx, c, cfg, []string{"list"})
	case "list":
		entries, err := c.List(ctx)
		if err != nil {
			return err
		}
		for _, e := range entries {
			state := "locked"
			for _, fp := range e.Recipients {
				if fp == key.Fingerprint {
					state = "available"
				}
			}
			fmt.Fprintf(a.Out, "%s\t%s\t%d\t%s\t%s\n", e.ID, state, e.Size, e.CreatedAt.Format(time.RFC3339), e.Provenance)
		}
		return nil
	case "delete":
		return c.Delete(ctx, rest[0])
	case "send":
		text, err := a.input(*file)
		if err != nil {
			return err
		}
		defer clear(text)
		id, err := c.Send(ctx, cfg, key, text)
		if err == nil {
			fmt.Fprintln(a.Out, id)
		}
		return err
	case "receive":
		text, err := c.Receive(ctx, cfg, key, rest[0])
		if err != nil {
			return err
		}
		defer clear(text)
		return writeOutput(a.Out, *output, text)
	case "grant":
		return c.Grant(ctx, cfg, key, rest[0], rest[1])
	}
	return errors.New("unknown command")
}

func (a *CLI) deviceCommand(ctx context.Context, c *Client, cfg *Config, args []string) error {
	if len(args) != 1 || args[0] != "list" {
		return errors.New("manage public keys in the web console")
	}
	roster, err := c.VerifiedRoster(ctx, cfg)
	if err != nil {
		return err
	}
	if roster.Authority == "account" {
		fmt.Fprintf(a.Err, "Account-managed public keys; epoch %d; roster valid\n", roster.Epoch)
	} else {
		fmt.Fprintf(a.Err, "Root %s epoch %d; signed membership verified\n", roster.Root, roster.Epoch)
	}
	for _, d := range roster.Devices {
		fmt.Fprintf(a.Out, "%s\t%s\t%s\n", d.Fingerprint, d.State, d.Name)
	}
	return nil
}
