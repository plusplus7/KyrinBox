package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"
)

func Secret() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func (s *Store) initAccounts() error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.Exec(`CREATE TABLE IF NOT EXISTS accounts(id TEXT PRIMARY KEY,epoch INTEGER NOT NULL DEFAULT 1,revision INTEGER NOT NULL DEFAULT 0,root TEXT NOT NULL DEFAULT '',head TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS identities(provider TEXT NOT NULL,subject TEXT NOT NULL,account TEXT NOT NULL REFERENCES accounts(id),PRIMARY KEY(provider,subject));
CREATE TABLE IF NOT EXISTS credentials(hash BLOB PRIMARY KEY,account TEXT NOT NULL REFERENCES accounts(id),csrf TEXT NOT NULL,browser INTEGER NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS credential_profiles(hash BLOB PRIMARY KEY REFERENCES credentials(hash) ON DELETE CASCADE,provider TEXT NOT NULL,name TEXT NOT NULL,avatar_url TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS key_credentials(hash BLOB PRIMARY KEY REFERENCES credentials(hash) ON DELETE CASCADE,fingerprint TEXT NOT NULL,epoch INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS logins(id TEXT PRIMARY KEY,poll_hash BLOB NOT NULL,approval_hash BLOB NOT NULL UNIQUE,account TEXT,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS oauth_states(hash BLOB PRIMARY KEY,provider TEXT NOT NULL,nonce TEXT NOT NULL,verifier TEXT NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS devices(account TEXT NOT NULL REFERENCES accounts(id),fingerprint TEXT NOT NULL,public_key TEXT NOT NULL,name TEXT NOT NULL,state TEXT NOT NULL,epoch INTEGER NOT NULL,PRIMARY KEY(account,fingerprint));
CREATE TABLE IF NOT EXISTS membership(account TEXT NOT NULL REFERENCES accounts(id),epoch INTEGER NOT NULL,revision INTEGER NOT NULL,event BLOB NOT NULL,PRIMARY KEY(account,epoch,revision));
CREATE TABLE IF NOT EXISTS key_login_challenges(id TEXT PRIMARY KEY,account TEXT NOT NULL REFERENCES accounts(id),request BLOB NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS device_challenges(id TEXT PRIMARY KEY,account TEXT NOT NULL REFERENCES accounts(id),request BLOB NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS entry_ids(account TEXT NOT NULL REFERENCES accounts(id),id TEXT NOT NULL,PRIMARY KEY(account,id));
CREATE TABLE IF NOT EXISTS entries(account TEXT NOT NULL REFERENCES accounts(id),id TEXT NOT NULL,body BLOB NOT NULL,epoch INTEGER NOT NULL,revision INTEGER NOT NULL,provenance TEXT NOT NULL,publication BLOB,created INTEGER NOT NULL,PRIMARY KEY(account,id));
CREATE TABLE IF NOT EXISTS envelopes(account TEXT NOT NULL,id TEXT NOT NULL,fingerprint TEXT NOT NULL,envelope BLOB NOT NULL,grant_proof BLOB,PRIMARY KEY(account,id,fingerprint),FOREIGN KEY(account,id) REFERENCES entries(account,id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS share_sources(id TEXT PRIMARY KEY,source TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS share_owners(id TEXT PRIMARY KEY,account TEXT NOT NULL REFERENCES accounts(id),created INTEGER NOT NULL);`)
	if e != nil {
		return e
	}
	rows, e := tx.Query(`PRAGMA table_info(envelopes)`)
	if e != nil {
		return e
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, kind string
		var defaultValue any
		if e = rows.Scan(&cid, &name, &kind, &notnull, &defaultValue, &pk); e != nil {
			rows.Close()
			return e
		}
		if name == "grant_proof" {
			found = true
		}
	}
	rows.Close()
	if !found {
		_, e = tx.Exec(`ALTER TABLE envelopes ADD COLUMN grant_proof BLOB`)
	}
	if e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE schema_version SET version=3`); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) IdentityAccount(provider, subject string) (string, error) {
	if provider == "" || subject == "" {
		return "", errors.New("invalid identity")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	var id string
	e = tx.QueryRow(`SELECT account FROM identities WHERE provider=? AND subject=?`, provider, subject).Scan(&id)
	if e == nil {
		return id, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return "", e
	}
	id = Secret()
	if _, e = tx.Exec(`INSERT INTO accounts(id) VALUES(?)`, id); e != nil {
		return "", e
	}
	if _, e = tx.Exec(`INSERT INTO identities VALUES(?,?,?)`, provider, subject, id); e != nil {
		return "", e
	}
	return id, tx.Commit()
}

type Principal struct {
	Profile     *OAuthProfile `json:"profile,omitempty"`
	Kind        string        `json:"-"`
	Fingerprint string        `json:"-"`
	Epoch       int64         `json:"-"`
	Account     string        `json:"account"`
	CSRF        string        `json:"csrf_token"`
	Browser     bool          `json:"-"`
}

func (s *Store) NewCredential(account string, browser bool, now time.Time) (string, string, error) {
	token, csrf := Secret(), Secret()
	_, e := s.db.Exec(`INSERT INTO credentials VALUES(?,?,?,?,?)`, hash([]byte(token)), account, csrf, browser, now.Add(30*24*time.Hour).UnixNano())
	return token, csrf, e
}
func (s *Store) Authenticate(token string, now time.Time) (Principal, error) {
	var p Principal
	e := s.db.QueryRow(`SELECT c.account,c.csrf,c.browser,CASE WHEN k.hash IS NOT NULL THEN 'key' WHEN c.browser=1 THEN 'browser' ELSE 'legacy' END,COALESCE(k.fingerprint,''),COALESCE(k.epoch,0) FROM credentials c LEFT JOIN key_credentials k ON k.hash=c.hash WHERE c.hash=? AND c.expires>? AND (k.hash IS NULL OR EXISTS(SELECT 1 FROM devices d JOIN accounts a ON a.id=d.account AND a.epoch=d.epoch WHERE d.account=c.account AND d.fingerprint=k.fingerprint AND d.epoch=k.epoch AND d.state='active'))`, hash([]byte(token)), now.UnixNano()).Scan(&p.Account, &p.CSRF, &p.Browser, &p.Kind, &p.Fingerprint, &p.Epoch)
	if e == nil && p.Browser {
		profile := &OAuthProfile{}
		profileErr := s.db.QueryRow(`SELECT provider,name,avatar_url FROM credential_profiles WHERE hash=?`, hash([]byte(token))).Scan(&profile.Provider, &profile.Name, &profile.AvatarURL)
		if profileErr == nil {
			p.Profile = profile
		} else if profileErr != sql.ErrNoRows {
			return Principal{}, profileErr
		}
	}
	return p, e
}
func (s *Store) RevokeCredential(token string) error {
	_, e := s.db.Exec(`DELETE FROM credentials WHERE hash=?`, hash([]byte(token)))
	return e
}

type Login struct {
	ID              string    `json:"id"`
	PollSecret      string    `json:"poll_secret"`
	ApprovalCode    string    `json:"approval_code"`
	ExpiresAt       time.Time `json:"expires_at"`
	VerificationURI string    `json:"verification_uri"`
}

func (s *Store) StartLogin(now time.Time) (Login, error) {
	v := Login{ID: Secret(), PollSecret: Secret(), ApprovalCode: Secret(), ExpiresAt: now.Add(10 * time.Minute)}
	_, e := s.db.Exec(`INSERT INTO logins(id,poll_hash,approval_hash,expires) VALUES(?,?,?,?)`, v.ID, hash([]byte(v.PollSecret)), hash([]byte(v.ApprovalCode)), v.ExpiresAt.UnixNano())
	return v, e
}
func (s *Store) ApproveLogin(code, account string, now time.Time) error {
	v, e := s.db.Exec(`UPDATE logins SET account=? WHERE approval_hash=? AND expires>? AND account IS NULL`, account, hash([]byte(code)), now.UnixNano())
	if e != nil {
		return e
	}
	n, _ := v.RowsAffected()
	if n != 1 {
		return ErrUnavailable
	}
	return nil
}

var ErrPending = errors.New("pending")

func (s *Store) PollLogin(id, secret string, now time.Time) (string, string, error) {
	tx, e := s.db.Begin()
	if e != nil {
		return "", "", e
	}
	defer tx.Rollback()
	var a sql.NullString
	if e = tx.QueryRow(`SELECT account FROM logins WHERE id=? AND poll_hash=? AND expires>?`, id, hash([]byte(secret)), now.UnixNano()).Scan(&a); e != nil {
		return "", "", ErrUnavailable
	}
	if !a.Valid {
		return "", "", ErrPending
	}
	token, csrf := Secret(), Secret()
	if _, e = tx.Exec(`DELETE FROM logins WHERE id=?`, id); e != nil {
		return "", "", e
	}
	if _, e = tx.Exec(`INSERT INTO credentials VALUES(?,?,?,?,?)`, hash([]byte(token)), a.String, csrf, false, now.Add(30*24*time.Hour).UnixNano()); e != nil {
		return "", "", e
	}
	return token, a.String, tx.Commit()
}
func (s *Store) SaveOAuth(state, provider, nonce, verifier string, now time.Time) error {
	_, e := s.db.Exec(`INSERT INTO oauth_states VALUES(?,?,?,?,?)`, hash([]byte(state)), provider, nonce, verifier, now.Add(10*time.Minute).UnixNano())
	return e
}
func (s *Store) ConsumeOAuth(state, provider string, now time.Time) (string, string, error) {
	var nonce, verifier string
	e := s.db.QueryRow(`DELETE FROM oauth_states WHERE hash=? AND provider=? AND expires>? RETURNING nonce,verifier`, hash([]byte(state)), provider, now.UnixNano()).Scan(&nonce, &verifier)
	return nonce, verifier, e
}
