package store

import (
	"database/sql"
	"errors"
	"time"
)

var ErrCapacity = errors.New("quota exceeded")

func (s *Store) capacity(tx *sql.Tx, account string, additional int64) error {
	var global, owned int64
	e := tx.QueryRow(`SELECT (SELECT COALESCE(SUM(length(body)+COALESCE(length(publication),0)),0) FROM entries)+(SELECT COALESCE(SUM(length(envelope)+COALESCE(length(grant_proof),0)),0) FROM envelopes)+(SELECT COALESCE(SUM(length(ciphertext)),0) FROM shares)+(SELECT COALESCE(SUM(length(id)+128),0) FROM used_share_ids)+(SELECT COALESCE(SUM(length(id)+128),0) FROM entry_ids)`).Scan(&global)
	if e != nil {
		return e
	}
	limit := s.globalLimit
	if limit <= 0 {
		limit = 10 << 30
	}
	if global+additional > limit {
		return ErrCapacity
	}
	if account == "" {
		return nil
	}
	e = tx.QueryRow(`SELECT (SELECT COALESCE(SUM(length(body)+COALESCE(length(publication),0)),0) FROM entries WHERE account=?)+(SELECT COALESCE(SUM(length(envelope)+COALESCE(length(grant_proof),0)),0) FROM envelopes WHERE account=?)+(SELECT COALESCE(SUM(length(s.ciphertext)),0) FROM shares s JOIN share_owners o ON o.id=s.id WHERE o.account=?)+(SELECT COALESCE(SUM(length(id)+128),0) FROM entry_ids WHERE account=?)`, account, account, account, account).Scan(&owned)
	if e != nil {
		return e
	}
	limit = s.accountLimit
	if limit <= 0 {
		limit = 1 << 30
	}
	if owned+additional > limit {
		return ErrCapacity
	}
	return nil
}
func (s *Store) CreateVerifiedShareForSource(id string, ciphertext, claimHash, deleteHash []byte, source string, now time.Time) error {
	return s.createShare(id, ciphertext, claimHash, deleteHash, "", source, now)
}
func (s *Store) createShare(id string, ciphertext, claimHash, deleteHash []byte, account, source string, now time.Time) error {
	if id == "" || len(id) > 128 || len(ciphertext) == 0 || len(ciphertext) > 10<<20 || len(claimHash) != 32 || len(deleteHash) != 32 || len(source) > 200 {
		return errors.New("invalid share")
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.capacity(tx, account, int64(len(ciphertext)+len(id)+128)); e != nil {
		return e
	}
	if source != "" {
		var n int
		if e = tx.QueryRow(`SELECT count(*) FROM share_sources t JOIN shares s ON s.id=t.id WHERE t.source=? AND s.expires>?`, source, now.UnixNano()).Scan(&n); e != nil {
			return e
		}
		limit := s.activeSharesPerSource
		if limit <= 0 {
			limit = 100
		}
		if n >= limit {
			return ErrCapacity
		}
	}
	if _, e = tx.Exec(`INSERT INTO used_share_ids VALUES(?)`, id); e != nil {
		return ErrConflict
	}
	if _, e = tx.Exec(`INSERT INTO shares VALUES(?,?,?,?,?)`, id, ciphertext, claimHash, deleteHash, now.Add(72*time.Hour).UnixNano()); e != nil {
		return e
	}
	if source != "" {
		if _, e = tx.Exec(`INSERT INTO share_sources VALUES(?,?)`, id, source); e != nil {
			return e
		}
	}
	if account != "" {
		if _, e = tx.Exec(`INSERT INTO share_owners VALUES(?,?,?)`, id, account, now.UnixNano()); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) SetActiveSharesPerSource(n int) {
	if n > 0 {
		s.activeSharesPerSource = n
	}
}
func (s *Store) SetTextLimit(n int64) {
	if n > 0 && n <= 1<<20 {
		s.textLimit = n
	}
}
func (s *Store) TextLimit() int64 {
	if s.textLimit > 0 {
		return s.textLimit
	}
	return 1 << 20
}
