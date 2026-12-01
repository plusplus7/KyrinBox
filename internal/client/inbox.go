package client

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"kyrinbox/internal/cryptobox"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"net/url"
	"sort"
	"time"
)

type Entry struct {
	Body           protocol.Body               `json:"body"`
	Epoch          int64                       `json:"epoch"`
	RosterRevision int64                       `json:"roster_revision"`
	Envelopes      map[string][]byte           `json:"envelopes"`
	Provenance     string                      `json:"provenance"`
	Publication    json.RawMessage             `json:"publication,omitempty"`
	GrantProofs    map[string]trust.GrantProof `json:"grant_proofs,omitempty"`
}
type EntryMetadata struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	Size       int64     `json:"size"`
	Epoch      int64     `json:"epoch"`
	Provenance string    `json:"provenance"`
	Recipients []string  `json:"recipients"`
}

func (c *Client) BuildPublication(key *Key, roster trust.Roster, text []byte) (Entry, error) {
	var out Entry
	var recipients []trust.Device
	for _, d := range roster.Devices {
		if d.State == "active" {
			recipients = append(recipients, d)
		}
	}
	sort.Slice(recipients, func(i, j int) bool { return recipients[i].Fingerprint < recipients[j].Fingerprint })
	if len(recipients) == 0 {
		return out, errors.New("no active recipients")
	}
	public := make([]string, len(recipients))
	fingerprints := make([]string, len(recipients))
	for i, d := range recipients {
		public[i] = d.PublicKey
		fingerprints[i] = d.Fingerprint
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return out, err
	}
	body, envelopes, err := cryptobox.Encrypt(c.Origin, base64.RawURLEncoding.EncodeToString(id), text, public)
	if err != nil {
		return out, err
	}
	out = Entry{Body: body, Epoch: roster.Epoch, RosterRevision: roster.Revision, Envelopes: map[string][]byte{}, Provenance: "signed-device"}
	digests := map[string]string{}
	for i, fp := range fingerprints {
		out.Envelopes[fp] = envelopes[i]
		digests[fp] = trust.Digest(envelopes[i])
	}
	bodyJSON, _ := json.Marshal(body)
	manifest := trust.PublicationManifest{Version: 1, Instance: c.Origin, Account: c.Account, Epoch: roster.Epoch, RosterRevision: roster.Revision, ID: body.ID, BodyDigest: trust.Digest(bodyJSON), Recipients: fingerprints, EnvelopeDigests: digests}
	raw, _ := json.Marshal(manifest)
	signature, err := trust.SignRequest(key.Signer, publicationRequest(manifest, raw))
	if err != nil {
		return out, err
	}
	out.Publication, err = json.Marshal(trust.Publication{Manifest: raw, Signature: signature, Fingerprint: key.Fingerprint})
	return out, err
}
func publicationRequest(m trust.PublicationManifest, raw []byte) protocol.Request {
	return protocol.Request{Version: 1, Instance: m.Instance, Account: m.Account, Challenge: "publication", Method: "POST", Path: "/api/v1/entries", BodyDigest: trust.Digest(raw)}
}
func (c *Client) Send(ctx context.Context, cfg *Config, key *Key, text []byte) (string, error) {
	roster, err := c.VerifiedRoster(ctx, cfg)
	if err != nil {
		return "", err
	}
	entry, err := c.BuildPublication(key, roster, text)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(entry)
	_, _, err = c.signedRequest(ctx, key, "POST", "/api/v1/entries", raw)
	return entry.Body.ID, err
}
func (c *Client) List(ctx context.Context) ([]EntryMetadata, error) { return c.listEntries(ctx) }

func (c *Client) entry(ctx context.Context, cfg *Config, key *Key, id string) (Entry, trust.Roster, error) {
	var e Entry
	roster, err := c.VerifiedRoster(ctx, cfg)
	if err != nil {
		return e, roster, err
	}
	raw, _, err := c.signedRequest(ctx, key, "GET", "/api/v1/entries/"+url.PathEscape(id), nil)
	if err != nil {
		return e, roster, err
	}
	if json.Unmarshal(raw, &e) != nil || e.Body.Instance != c.Origin || e.Body.ID != id {
		return e, roster, errors.New("invalid entry binding")
	}
	if len(e.Envelopes[key.Fingerprint]) == 0 {
		return e, roster, errors.New("entry locked: this device needs an explicit historical grant")
	}
	if err = c.verifyPublication(e, roster, key.Fingerprint); err != nil {
		return Entry{}, roster, err
	}
	return e, roster, nil
}
func (c *Client) verifyPublication(e Entry, roster trust.Roster, fp string) error {
	if err := c.verifyGrant(e, roster, fp); err != nil {
		return err
	}
	if e.Provenance != "signed-device" && e.Provenance != "unsigned-account" {
		return errors.New("unknown publication provenance")
	}
	if e.Provenance == "unsigned-account" && len(e.Publication) > 0 && string(e.Publication) != "null" {
		return errors.New("unsigned publication has signature")
	}
	if len(e.Publication) == 0 || string(e.Publication) == "null" {
		if e.Provenance != "unsigned-account" {
			return errors.New("missing device publication signature")
		}
		return nil
	}
	var p trust.Publication
	var m trust.PublicationManifest
	if json.Unmarshal(e.Publication, &p) != nil || json.Unmarshal(p.Manifest, &m) != nil {
		return errors.New("invalid device publication")
	}
	bodyJSON, _ := json.Marshal(e.Body)
	if m.Version != 1 || m.Instance != c.Origin || m.Account != c.Account || m.Epoch != e.Epoch || m.ID != e.Body.ID || m.BodyDigest != trust.Digest(bodyJSON) || m.RosterRevision != e.RosterRevision {
		return errors.New("publication binding mismatch")
	}
	key, err := trust.AdmissionKey(roster, p.Fingerprint, m.RosterRevision)
	if err != nil || trust.VerifyRequest(key, publicationRequest(m, p.Manifest), p.Signature) != nil {
		return errors.New("invalid device publication signature")
	}
	if digest, ok := m.EnvelopeDigests[fp]; ok {
		if digest != trust.Digest(e.Envelopes[fp]) {
			return errors.New("publication envelope mismatch")
		}
	} else if _, ok := e.GrantProofs[fp]; !ok {
		return errors.New("historical envelope lacks signed grant")
	}
	return nil
}
func (c *Client) Receive(ctx context.Context, cfg *Config, key *Key, id string) ([]byte, error) {
	entry, _, err := c.entry(ctx, cfg, key, id)
	if err != nil {
		return nil, err
	}
	return cryptobox.Decrypt(entry.Body, entry.Envelopes[key.Fingerprint], key.Private, key.Passphrase)
}
func (c *Client) Grant(ctx context.Context, cfg *Config, key *Key, id, target string) error {
	entry, roster, err := c.entry(ctx, cfg, key, id)
	if err != nil {
		return err
	}
	var public string
	for _, d := range roster.Devices {
		if d.Fingerprint == target && d.State == "active" {
			public = d.PublicKey
		}
	}
	if public == "" {
		return errors.New("grant target must be an approved active device")
	}
	envelope, err := cryptobox.Rewrap(entry.Body, entry.Envelopes[key.Fingerprint], key.Private, key.Passphrase, public)
	if err != nil {
		return err
	}
	bodyJSON, _ := json.Marshal(entry.Body)
	proof, err := trust.SignGrant(key.Signer, trust.GrantManifest{Version: 1, Instance: c.Origin, Account: c.Account, Epoch: roster.Epoch, RosterRevision: roster.Revision, ID: id, BodyDigest: trust.Digest(bodyJSON), Fingerprint: target, EnvelopeDigest: trust.Digest(envelope), Signer: key.Fingerprint})
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(struct {
		Fingerprint    string           `json:"fingerprint"`
		Envelope       []byte           `json:"envelope"`
		Epoch          int64            `json:"epoch"`
		RosterRevision int64            `json:"roster_revision"`
		Proof          trust.GrantProof `json:"proof"`
	}{target, envelope, roster.Epoch, roster.Revision, proof})
	_, _, err = c.signedRequest(ctx, key, "POST", "/api/v1/entries/"+url.PathEscape(id)+"/grants", raw)
	return err
}
func (c *Client) Delete(ctx context.Context, id string) error {
	_, _, err := c.request(ctx, c.Origin, "DELETE", "/api/v1/entries/"+url.PathEscape(id), nil, c.Credential, nil)
	return err
}

func (c *Client) verifyGrant(e Entry, r trust.Roster, fp string) error {
	if r.Instance != c.Origin || r.Account != c.Account || e.Body.Instance != r.Instance || e.Epoch != r.Epoch || e.RosterRevision < 1 || e.RosterRevision > r.Revision {
		return errors.New("entry roster binding mismatch")
	}
	if err := trust.VerifyRoster(r, trust.Pin{Root: r.Root, Epoch: r.Epoch}); err != nil {
		return err
	}
	_, admissionErr := trust.AdmissionKey(r, fp, e.RosterRevision)
	p, ok := e.GrantProofs[fp]
	if !ok {
		if admissionErr != nil {
			return errors.New("historical envelope lacks signed grant")
		}
		return nil
	}
	if _, err := trust.AdmissionKey(r, fp, r.Revision); err != nil {
		return err
	}
	var m trust.GrantManifest
	if json.Unmarshal(p.Manifest, &m) != nil {
		return errors.New("invalid grant manifest")
	}

	k, err := trust.AdmissionKey(r, p.Fingerprint, m.RosterRevision)
	if err != nil {
		return errors.New("unapproved grant signer")
	}
	if _, err = trust.AdmissionKey(r, fp, m.RosterRevision); err != nil {
		return err
	}
	m, err = trust.VerifyGrant(k, p)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(e.Body)
	if m.Version != 1 || m.Instance != c.Origin || m.Account != c.Account || m.Epoch != e.Epoch || m.RosterRevision < e.RosterRevision || m.RosterRevision > r.Revision || m.ID != e.Body.ID || m.BodyDigest != trust.Digest(raw) || m.Fingerprint != fp || m.EnvelopeDigest != trust.Digest(e.Envelopes[fp]) {
		return errors.New("grant binding mismatch")
	}
	return nil
}
