package store

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// OAuthProfile is bounded account display metadata, scoped to a browser session.
// It is not used as an identity key and contains no provider access token.
type OAuthProfile struct {
	Provider  string `json:"provider"`
	Name      string `json:"nickname"`
	AvatarURL string `json:"avatar_url"`
}

func (s *Store) NewOAuthCredential(account, provider, name, avatar string, now time.Time) (string, string, error) {
	u, err := url.Parse(avatar)
	if provider != "qq" || strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 200 || err != nil || len(avatar) > 2048 || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || (u.Host != "q.qlogo.cn" && u.Host != "qzapp.qlogo.cn" && u.Host != "thirdqq.qlogo.cn") {
		return "", "", errors.New("invalid browser profile")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	token, csrf := Secret(), Secret()
	if _, err = tx.Exec(`INSERT INTO credentials VALUES(?,?,?,?,?)`, hash([]byte(token)), account, csrf, true, now.Add(30*24*time.Hour).UnixNano()); err != nil {
		return "", "", err
	}
	if _, err = tx.Exec(`INSERT INTO credential_profiles VALUES(?,?,?,?)`, hash([]byte(token)), provider, name, avatar); err != nil {
		return "", "", err
	}
	return token, csrf, tx.Commit()
}
