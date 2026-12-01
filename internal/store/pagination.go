package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"kyrinbox/internal/trust"
	"time"
)

type cursor struct {
	Account string `json:"account"`
	Kind    string `json:"kind"`
	ID      string `json:"id"`
}

func encodeCursor(account, kind, id string) string {
	b, _ := json.Marshal(cursor{trust.Digest([]byte(account)), kind, id})
	return base64.RawURLEncoding.EncodeToString(b)
}
func decodeCursor(account, kind, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if len(value) > 1024 {
		return "", errors.New("invalid cursor")
	}
	raw, e := base64.RawURLEncoding.DecodeString(value)
	if e != nil {
		return "", e
	}
	var c cursor
	if json.Unmarshal(raw, &c) != nil || c.Account != trust.Digest([]byte(account)) || c.Kind != kind || len(c.ID) == 0 || len(c.ID) > 128 {
		return "", errors.New("invalid cursor")
	}
	return c.ID, nil
}
func (s *Store) ListEntriesPage(account, value string, principals ...Principal) ([]EntryMeta, string, error) {
	tx, e := s.db.Begin()
	if e != nil {
		return nil, "", e
	}
	defer tx.Rollback()
	for _, p := range principals {
		if p.Account != account {
			return nil, "", ErrUnavailable
		}
		if e = activePrincipal(tx, p); e != nil {
			return nil, "", e
		}
	}
	last, e := decodeCursor(account, "entries", value)
	if e != nil {
		return nil, "", e
	}
	rows, e := tx.Query(`SELECT id,created,length(body),epoch,provenance FROM entries WHERE account=? AND id>? ORDER BY id LIMIT 101`, account, last)
	if e != nil {
		return nil, "", e
	}
	out := []EntryMeta{}
	for rows.Next() {
		var v EntryMeta
		var ts int64
		if e = rows.Scan(&v.ID, &ts, &v.Size, &v.Epoch, &v.Provenance); e != nil {
			rows.Close()
			return nil, "", e
		}
		v.CreatedAt = time.Unix(0, ts)
		out = append(out, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, "", e
	}
	next := ""
	if len(out) > 100 {
		out = out[:100]
		next = encodeCursor(account, "entries", out[99].ID)
	}
	for i := range out {
		out[i].Recipients = []string{}
		rows, e = tx.Query(`SELECT fingerprint FROM envelopes WHERE account=? AND id=? ORDER BY fingerprint`, account, out[i].ID)
		if e != nil {
			return nil, "", e
		}
		for rows.Next() {
			var fp string
			if e = rows.Scan(&fp); e != nil {
				rows.Close()
				return nil, "", e
			}
			out[i].Recipients = append(out[i].Recipients, fp)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, "", e
		}
	}
	return out, next, tx.Commit()
}
func (s *Store) ListSharesPage(account, value string) ([]ShareMeta, string, error) {
	last, e := decodeCursor(account, "shares", value)
	if e != nil {
		return nil, "", e
	}
	rows, e := s.db.Query(`SELECT s.id,o.created,s.expires,length(s.ciphertext) FROM shares s JOIN share_owners o ON o.id=s.id WHERE o.account=? AND s.id>? ORDER BY s.id LIMIT 101`, account, last)
	if e != nil {
		return nil, "", e
	}
	defer rows.Close()
	out := []ShareMeta{}
	for rows.Next() {
		var v ShareMeta
		var c, x int64
		if e = rows.Scan(&v.ID, &c, &x, &v.Size); e != nil {
			return nil, "", e
		}
		v.CreatedAt = time.Unix(0, c)
		v.ExpiresAt = time.Unix(0, x)
		out = append(out, v)
	}
	next := ""
	if len(out) > 100 {
		out = out[:100]
		next = encodeCursor(account, "shares", out[99].ID)
	}
	return out, next, rows.Err()
}
