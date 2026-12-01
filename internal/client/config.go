package client

import (
	"encoding/json"
	"errors"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"os"
	"path/filepath"
)

type Config struct {
	CredentialKind string    `json:"credential_kind,omitempty"`
	Origin         string    `json:"origin"`
	Credential     string    `json:"credential,omitempty"`
	Account        string    `json:"account,omitempty"`
	KeyPath        string    `json:"key_path,omitempty"`
	Fingerprint    string    `json:"fingerprint,omitempty"`
	Pin            trust.Pin `json:"pin"`
}

func DefaultConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "kyrinbox", "config.json"), nil
}
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, errors.New("cannot read configuration")
	}
	if json.Unmarshal(b, &c) != nil {
		return c, errors.New("invalid configuration")
	}
	if c.Origin != "" {
		if _, err = protocol.Origin(c.Origin, false); err != nil {
			return Config{}, err
		}
	}
	return c, nil
}
func SaveConfig(path string, c Config) error {
	if _, err := protocol.Origin(c.Origin, false); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".kyrin-config-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
