package trust

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"kyrinbox/internal/protocol"
)

const MaxConfirmationBytes = 64 * 1024
const confirmationPrefix = "kyrin-trust1"

// A confirmation is a public checkpoint, not a secret or a self-authenticating
// credential. Obtain it directly from an already trusted paired terminal.
type confirmation struct {
	Version  int    `json:"version"`
	Instance string `json:"instance"`
	Account  string `json:"account"`
	Exporter string `json:"exporter"`
	Pin      Pin    `json:"pin"`
}

func activeExporter(r Roster, fp string) bool {
	for _, d := range r.Devices {
		if d.Fingerprint == fp && d.State == "active" && d.Epoch == r.Epoch {
			return true
		}
	}
	return false
}

func ExportConfirmation(r Roster, previous Pin, exporter string) (string, error) {
	if r.Authority == "account" {
		return "", errors.New("account-managed keys do not have independent device confirmation")
	}
	if err := VerifyRoster(r, previous); err != nil {
		return "", err
	}
	if !activeExporter(r, exporter) {
		return "", errors.New("confirmation requires an active paired device")
	}
	v := confirmation{Version: 1, Instance: r.Instance, Account: r.Account, Exporter: exporter, Pin: PinFromRoster(r)}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	code := confirmationPrefix + " " + base64.RawURLEncoding.EncodeToString(raw)
	if len(code) > MaxConfirmationBytes {
		return "", errors.New("device confirmation is too large")
	}
	return code, nil
}

func VerifyConfirmation(r Roster, code string, previous Pin) (Pin, error) {
	if r.Authority == "account" {
		return Pin{}, errors.New("account-managed keys use account authority")
	}
	invalid := errors.New("invalid device confirmation code")
	if len(code) > MaxConfirmationBytes {
		return Pin{}, invalid
	}
	parts := strings.Fields(code)
	if len(parts) != 2 || parts[0] != confirmationPrefix {
		return Pin{}, invalid
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil {
		return Pin{}, invalid
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	var v confirmation
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		return Pin{}, invalid
	}
	origin, err := protocol.Origin(v.Instance, false)
	if err != nil || origin != v.Instance || v.Version != 1 || v.Account == "" || v.Exporter == "" || v.Pin.Root == "" || v.Pin.Epoch < 1 || v.Pin.Revision < 1 || len(v.Pin.Head) != 64 || len(v.Pin.StateDigest) != 64 {
		return Pin{}, invalid
	}
	if v.Instance != r.Instance || v.Account != r.Account {
		return Pin{}, errors.New("device confirmation belongs to another account or server")
	}
	// A second confirmation must not erase any observation from this context.
	if previous.Root != "" {
		if err := VerifyRoster(r, previous); err != nil {
			return Pin{}, err
		}
	}
	if err := VerifyRoster(r, v.Pin); err != nil {
		return Pin{}, err
	}
	if !activeExporter(r, v.Exporter) {
		return Pin{}, errors.New("confirmation device is no longer active; use another paired device")
	}
	return PinFromRoster(r), nil
}
