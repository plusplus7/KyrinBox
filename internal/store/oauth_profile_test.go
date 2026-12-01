package store

import (
	"testing"
	"time"
)

func TestOAuthProfileBelongsToBrowserCredentialAndClearsWithIt(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _ := s.IdentityAccount("qq", "app-bound-subject")
	now := time.Now()
	token, _, err := s.NewOAuthCredential(a, "qq", "测试麒麟", "https://q.qlogo.cn/qqapp/test/40", now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(token, now)
	if err != nil || p.Profile == nil || p.Profile.Provider != "qq" || p.Profile.Name != "测试麒麟" || p.Profile.AvatarURL != "https://q.qlogo.cn/qqapp/test/40" {
		t.Fatal("browser profile unavailable")
	}
	for _, browser := range []bool{true, false} {
		other, _, _ := s.NewCredential(a, browser, now)
		p, e := s.Authenticate(other, now)
		if e != nil || p.Profile != nil {
			t.Fatal("profile leaked to a separate credential")
		}
	}
	if _, err = s.Authenticate(token, now.Add(31*24*time.Hour)); err == nil {
		t.Fatal("expired profile credential accepted")
	}
	if err = s.RevokeCredential(token); err != nil {
		t.Fatal(err)
	}
	var profiles int
	if err = s.db.QueryRow(`SELECT count(*) FROM credential_profiles`).Scan(&profiles); err != nil || profiles != 0 {
		t.Fatal("logout retained profile")
	}
	for _, avatar := range []string{"http://q.qlogo.cn/a", "https://evil.test/a", "javascript:alert(1)", "https://q.qlogo.cn:443/a"} {
		if _, _, err = s.NewOAuthCredential(a, "qq", "name", avatar, now); err == nil {
			t.Fatal("unsafe stored profile")
		}
	}
}
