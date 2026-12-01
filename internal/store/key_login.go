package store

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"time"
)

var ErrAmbiguous = errors.New("key belongs to multiple accounts; select --account")

func (s *Store) StartKeyLogin(fp, account, instance string, now time.Time) (protocol.Request, error) {
	var request protocol.Request
	if fp == "" || len(fp) > 200 || len(account) > 200 {
		return request, ErrUnavailable
	}
	tx, e := s.db.Begin()
	if e != nil {
		return request, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`DELETE FROM key_login_challenges WHERE expires<=?`, now.UnixNano()); e != nil {
		return request, e
	}
	rows, e := tx.Query(`SELECT d.account,d.epoch FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.fingerprint=? AND d.state='active' AND (?='' OR d.account=?) LIMIT 2`, fp, account, account)
	if e != nil {
		return request, e
	}
	count := 0
	var selected string
	var epoch int64
	for rows.Next() {
		if e = rows.Scan(&selected, &epoch); e != nil {
			rows.Close()
			return request, e
		}
		count++
	}
	rows.Close()
	if count == 0 {
		return request, ErrUnavailable
	}
	if count > 1 {
		return request, ErrAmbiguous
	}
	var outstanding int
	if e = tx.QueryRow(`SELECT count(*) FROM key_login_challenges`).Scan(&outstanding); e != nil {
		return request, e
	}
	if outstanding >= 10000 {
		return request, ErrCapacity
	}
	request = protocol.Request{Version: 1, Instance: instance, Account: selected, Challenge: fmt.Sprintf("%d.%s", epoch, Secret()), Method: "POST", Path: "/api/v1/key-login/finish", BodyDigest: trust.KeyLoginDigest(fp, epoch)}
	raw, e := request.Canonical()
	if e != nil {
		return request, e
	}
	if _, e = tx.Exec(`INSERT INTO key_login_challenges VALUES(?,?,?,?)`, request.Challenge, selected, raw, now.Add(2*time.Minute).UnixNano()); e != nil {
		return request, e
	}
	return request, tx.Commit()
}
func (s *Store) FinishKeyLogin(fp string, request protocol.Request, signature []byte, instance string, now time.Time) (string, string, error) {
	if len(signature) > 16384 {
		return "", "", ErrUnavailable
	}
	tx, e := s.db.Begin()
	if e != nil {
		return "", "", e
	}
	defer tx.Rollback()
	var stored []byte
	if e = tx.QueryRow(`DELETE FROM key_login_challenges WHERE id=? AND account=? AND expires>? RETURNING request`, request.Challenge, request.Account, now.UnixNano()).Scan(&stored); e != nil {
		return "", "", ErrUnavailable
	}
	raw, e := request.Canonical()
	if e != nil || !bytes.Equal(raw, stored) || request.Instance != instance || request.Method != "POST" || request.Path != "/api/v1/key-login/finish" {
		tx.Commit()
		return "", "", ErrUnavailable
	}
	var pub string
	var epoch int64
	if e = tx.QueryRow(`SELECT d.public_key,d.epoch FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.account=? AND d.fingerprint=? AND d.state='active'`, request.Account, fp).Scan(&pub, &epoch); e != nil {
		tx.Commit()
		return "", "", ErrUnavailable
	}
	key, e := trust.PublicKey(pub)
	if e != nil || request.BodyDigest != trust.KeyLoginDigest(fp, epoch) || trust.VerifyRequest(key, request, signature) != nil {
		tx.Commit()
		return "", "", ErrUnavailable
	}
	token := Secret()
	if _, e = tx.Exec(`INSERT INTO credentials VALUES(?,?,?,?,?)`, hash([]byte(token)), request.Account, "", false, now.Add(30*24*time.Hour).UnixNano()); e != nil {
		return "", "", e
	}
	if _, e = tx.Exec(`INSERT INTO key_credentials VALUES(?,?,?)`, hash([]byte(token)), fp, epoch); e != nil {
		return "", "", e
	}
	return token, request.Account, tx.Commit()
}

// activePrincipal is checked within data transactions so a preceding revocation wins.
func activePrincipal(tx *sql.Tx, p Principal) error {
	if p.Kind != "key" {
		return nil
	}
	var n int
	e := tx.QueryRow(`SELECT count(*) FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.account=? AND d.fingerprint=? AND d.epoch=? AND d.state='active'`, p.Account, p.Fingerprint, p.Epoch).Scan(&n)
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrUnavailable
	}
	return nil
}
