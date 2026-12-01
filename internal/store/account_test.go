package store

import (
	"testing"
	"time"
)

func TestIdentityAndSessions(t *testing.T) {
	s, e := Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a, _ := s.IdentityAccount("google", "123")
	b, _ := s.IdentityAccount("github", "123")
	again, _ := s.IdentityAccount("google", "123")
	if a == b || a != again {
		t.Fatal("unstable identity or provider merging")
	}
	token, csrf, e := s.NewCredential(a, true, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Authenticate(token, time.Now())
	if e != nil || p.Account != a || p.CSRF != csrf {
		t.Fatal("session")
	}
	s.RevokeCredential(token)
	if _, e = s.Authenticate(token, time.Now()); e == nil {
		t.Fatal("revoked session")
	}
}
func TestHeadlessAuthorizationSingleUse(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("google", "a")
	now := time.Now()
	v, e := s.StartLogin(now)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.PollLogin(v.ID, "wrong", now); e == nil {
		t.Fatal("wrong terminal")
	}
	if e = s.ApproveLogin(v.ApprovalCode, a, now); e != nil {
		t.Fatal(e)
	}
	if _, got, e := s.PollLogin(v.ID, v.PollSecret, now); e != nil || got != a {
		t.Fatal(e)
	}
	if _, _, e = s.PollLogin(v.ID, v.PollSecret, now); e == nil {
		t.Fatal("replay")
	}
}
func TestExpiringHeadlessAndDeviceChallenges(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	now := time.Now()
	v, _ := s.StartLogin(now)
	if s.ApproveLogin(v.ApprovalCode, a, now.Add(10*time.Minute)) == nil {
		t.Fatal("expired approval")
	}
	v, _ = s.StartLogin(now)
	s.ApproveLogin(v.ApprovalCode, a, now)
	if _, _, e := s.PollLogin(v.ID, v.PollSecret, now.Add(10*time.Minute)); e == nil {
		t.Fatal("expired polling")
	}
	q, _ := s.NewChallenge(a, "https://box.test", "GET", "/api/v1/entries/x", "digest", now)
	if _, e := s.ConsumeChallenge(q.Challenge, "wrong", now); e == nil {
		t.Fatal("wrong account")
	}
	if _, e := s.ConsumeChallenge(q.Challenge, a, now.Add(2*time.Minute)); e == nil {
		t.Fatal("expired challenge")
	}
	q, _ = s.NewChallenge(a, "https://box.test", "GET", "/api/v1/entries/x", "digest", now)
	if _, e := s.ConsumeChallenge(q.Challenge, a, now); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ConsumeChallenge(q.Challenge, a, now); e == nil {
		t.Fatal("challenge replay")
	}
}
