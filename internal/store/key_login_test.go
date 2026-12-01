package store

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"kyrinbox/internal/protocol"
	"kyrinbox/internal/trust"
	"testing"
	"time"
)

func TestKeyLoginScopeReplayRevocationAndAmbiguity(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	a, _ := s.IdentityAccount("test", "a")
	b, _ := s.IdentityAccount("test", "b")
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	pub := string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	if err = s.AddAccountDevice(a, "https://box.test", pub, "one"); err != nil {
		t.Fatal(err)
	}
	request, err := s.StartKeyLogin(fp, "", "https://box.test", now)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := trust.SignRequest(signer, request)
	changed := request
	changed.Instance = "https://other.test"
	if _, _, err = s.FinishKeyLogin(fp, changed, sig, "https://box.test", now); err == nil {
		t.Fatal("scope substitution accepted")
	}
	request, err = s.StartKeyLogin(fp, a, "https://box.test", now)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ = trust.SignRequest(signer, request)
	token, account, err := s.FinishKeyLogin(fp, request, sig, "https://box.test", now)
	if err != nil || account != a {
		t.Fatal("finish", err)
	}
	p, err := s.Authenticate(token, now)
	if err != nil || p.Kind != "key" || p.Fingerprint != fp || p.Epoch != 1 {
		t.Fatal("principal scope", p, err)
	}
	if _, _, err = s.FinishKeyLogin(fp, request, sig, "https://box.test", now); err == nil {
		t.Fatal("replay accepted")
	}
	if err = s.AddAccountDevice(b, "https://box.test", pub, "two"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartKeyLogin(fp, "", "https://box.test", now); err != ErrAmbiguous {
		t.Fatal("ambiguity", err)
	}
	request, _ = s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ = trust.SignRequest(signer, request)
	if _, _, err = s.FinishKeyLogin(fp, request, sig, "https://box.test", now.Add(2*time.Minute)); err == nil {
		t.Fatal("expiry accepted")
	}
	request, _ = s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ = trust.SignRequest(signer, request)
	if err = s.RevokeDevice(a, fp); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(token, now); err == nil {
		t.Fatal("revoked credential usable")
	}
	if _, _, err = s.FinishKeyLogin(fp, request, sig, "https://box.test", now); err == nil {
		t.Fatal("revoked exchange succeeded")
	}
}

func TestKeyLoginConcurrentFinishResetAndOperationScope(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	now := time.Now()
	a, _ := s.IdentityAccount("test", "atomic")
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	s.AddAccountDevice(a, "https://box.test", string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "key")
	request, _ := s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ := trust.SignRequest(signer, request)
	results := make(chan string, 8)
	for i := 0; i < 8; i++ {
		go func() { token, _, _ := s.FinishKeyLogin(fp, request, sig, "https://box.test", now); results <- token }()
	}
	count := 0
	var token string
	for i := 0; i < 8; i++ {
		if value := <-results; value != "" {
			count++
			token = value
		}
	}
	if count != 1 {
		t.Fatal("non-atomic exchange", count)
	}
	p, err := s.Authenticate(token, now)
	if err != nil {
		t.Fatal(err)
	}
	request, _ = s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ = trust.SignRequest(signer, request)
	if err = s.ResetTrust(a); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(token, now); err == nil {
		t.Fatal("reset credential active")
	}
	if _, _, err = s.FinishKeyLogin(fp, request, sig, "https://box.test", now); err == nil {
		t.Fatal("reset challenge exchanged")
	}
	if _, _, err = s.ListEntriesPage(a, "", p); err == nil {
		t.Fatal("stale principal listed")
	}
	if err = s.DeleteEntry(a, "id", p); err == nil {
		t.Fatal("stale principal deleted")
	}
	if err = s.GrantScoped(p, "id", fp, fp, []byte("envelope"), 1, 1); err == nil {
		t.Fatal("stale principal granted")
	}
}

func TestKeyLoginRejectsAllChallengeFieldSubstitutions(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	now := time.Now()
	a, _ := s.IdentityAccount("test", "fields")
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	s.AddAccountDevice(a, "https://box.test", string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "key")
	changes := []func(*protocol.Request){func(r *protocol.Request) { r.Version = 2 }, func(r *protocol.Request) { r.Instance = "https://other.test" }, func(r *protocol.Request) { r.Account = "other" }, func(r *protocol.Request) { r.Method = "GET" }, func(r *protocol.Request) { r.Path = "/api/v1/entries" }, func(r *protocol.Request) { r.BodyDigest = trust.KeyLoginDigest(fp, 2) }, func(r *protocol.Request) { r.Challenge += "changed" }}
	for _, change := range changes {
		request, _ := s.StartKeyLogin(fp, a, "https://box.test", now)
		change(&request)
		sig, _ := trust.SignRequest(signer, request)
		if _, _, err := s.FinishKeyLogin(fp, request, sig, "https://box.test", now); err == nil {
			t.Fatal("challenge field substitution accepted")
		}
	}
	request, _ := s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ := trust.SignRequest(signer, request)
	if _, _, err := s.FinishKeyLogin("other", request, sig, "https://box.test", now); err == nil {
		t.Fatal("fingerprint substitution accepted")
	}
	request, _ = s.NewChallenge(a, "https://box.test", "POST", "/api/v1/key-login/finish", trust.KeyLoginDigest(fp, 1), now)
	sig, _ = trust.SignRequest(signer, request)
	if _, _, err := s.FinishKeyLogin(fp, request, sig, "https://box.test", now); err == nil {
		t.Fatal("ordinary operation challenge used for key login")
	}
}

func TestStaleKeyPrincipalCannotReadRosterOrIssueOperationChallenge(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("test", "race")
	now := time.Now()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	fp := ssh.FingerprintSHA256(signer.PublicKey())
	s.AddAccountDevice(a, "https://box.test", string(ssh.MarshalAuthorizedKey(signer.PublicKey())), "key")
	request, _ := s.StartKeyLogin(fp, a, "https://box.test", now)
	sig, _ := trust.SignRequest(signer, request)
	token, _, _ := s.FinishKeyLogin(fp, request, sig, "https://box.test", now)
	p, _ := s.Authenticate(token, now)
	s.RevokeDevice(a, fp)
	if _, err := s.Roster(a, "https://box.test", p); err == nil {
		t.Fatal("stale principal roster")
	}
	if _, err := s.NewChallenge(a, "https://box.test", "GET", "/api/v1/entries/test", trust.Digest(nil), now, p); err == nil {
		t.Fatal("stale principal challenge")
	}
}

func TestAccountAdmissionPreservesLegacyPendingAndSignedBytes(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("test", "mixed")
	root, _ := bootstrap(t, s, a)
	var before []byte
	s.db.QueryRow(`SELECT event FROM membership WHERE account=? AND revision=1`, a).Scan(&before)
	makePublic := func() string {
		_, p, _ := ed25519.GenerateKey(rand.Reader)
		signer, _ := ssh.NewSignerFromKey(p)
		return string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	}
	pending := makePublic()
	key, _ := trust.PublicKey(pending)
	pendingFP := ssh.FingerprintSHA256(key)
	if err := s.RegisterDevice(a, pending, "pending", false, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAccountDevice(a, "https://box.test", makePublic(), "web"); err != nil {
		t.Fatal(err)
	}
	r, err := s.Roster(a, "https://box.test")
	if err != nil {
		t.Fatal(err)
	}
	if err = trust.VerifyRoster(r, trust.Pin{Root: root, Epoch: 1}); err != nil {
		t.Fatal("mixed history", err)
	}
	for _, d := range r.Devices {
		if d.Fingerprint == pendingFP && d.State != "pending" {
			t.Fatal("legacy pending row activated")
		}
	}
	var after []byte
	s.db.QueryRow(`SELECT event FROM membership WHERE account=? AND revision=1`, a).Scan(&after)
	if !bytes.Equal(before, after) {
		t.Fatal("legacy signed event rewritten")
	}
}
