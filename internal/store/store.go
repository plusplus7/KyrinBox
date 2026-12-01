// Package store persists ciphertext and hashed capabilities. It never receives plaintext keys.
package store

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	_ "modernc.org/sqlite"
	"time"
)

var ErrUnavailable = errors.New("share unavailable")

type Store struct {
	db                    *sql.DB
	accountLimit          int64
	globalLimit           int64
	maxDevices            int
	textLimit             int64
	activeSharesPerSource int
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	_, err = db.Exec(`PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; PRAGMA busy_timeout=5000;
 CREATE TABLE IF NOT EXISTS schema_version(version INTEGER NOT NULL);
 INSERT INTO schema_version SELECT 3 WHERE NOT EXISTS(SELECT 1 FROM schema_version);
 CREATE TABLE IF NOT EXISTS used_share_ids(id TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS shares(id TEXT PRIMARY KEY, ciphertext BLOB NOT NULL, claim_hash BLOB NOT NULL, delete_hash BLOB NOT NULL, expires INTEGER NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	var version int
	if err = db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || (version != 2 && version != 3) {
		db.Close()
		return nil, errors.New("unsupported schema version")
	}
	if err = s.initAccounts(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func hash(v []byte) []byte    { h := sha256.Sum256(v); return h[:] }
func (s *Store) CreateShare(id string, ciphertext, claim, deleteCredential []byte, now time.Time) error {
	if id == "" || len(id) > 128 || len(ciphertext) == 0 || len(ciphertext) > 10<<20 || len(claim) == 0 || len(deleteCredential) == 0 {
		return errors.New("invalid share")
	}
	return s.CreateVerifiedShare(id, ciphertext, hash(claim), hash(deleteCredential), now)
}
func (s *Store) CreateVerifiedShare(id string, ciphertext, claimHash, deleteHash []byte, now time.Time) error {
	return s.createShare(id, ciphertext, claimHash, deleteHash, "", "", now)
}
func (s *Store) Claim(id string, credential []byte, now time.Time) ([]byte, error) {
	// DELETE RETURNING is one atomic statement. No separate read can race with deletion.
	var body []byte
	err := s.db.QueryRow(`DELETE FROM shares WHERE id=? AND claim_hash=? AND expires>? RETURNING ciphertext`, id, hash(credential), now.UnixNano()).Scan(&body)
	if err == sql.ErrNoRows {
		return nil, ErrUnavailable
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}
func (s *Store) DeleteShare(id string, credential []byte) error {
	r, err := s.db.Exec(`DELETE FROM shares WHERE id=? AND delete_hash=?`, id, hash(credential))
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrUnavailable
	}
	return nil
}
func (s *Store) Cleanup(now time.Time) error {
	_, err := s.db.Exec(`DELETE FROM shares WHERE expires<=?;DELETE FROM oauth_states WHERE expires<=?;DELETE FROM device_challenges WHERE expires<=?;DELETE FROM logins WHERE expires<=?;DELETE FROM credentials WHERE expires<=?`, now.UnixNano(), now.UnixNano(), now.UnixNano(), now.UnixNano(), now.UnixNano())
	return err
}
