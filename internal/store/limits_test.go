package store

import (
	"errors"
	"kyrinbox/internal/protocol"
	"testing"
	"time"
)

func TestTombstoneAndSourceCapacity(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	s.SetLimits(1<<20, 300, 100)
	now := time.Now()
	if e := s.CreateVerifiedShareForSource("first", []byte("body"), hash([]byte("claim")), hash([]byte("delete")), "ip", now); e != nil {
		t.Fatal(e)
	}
	s.DeleteShare("first", []byte("delete"))
	if e := s.CreateVerifiedShareForSource("second", []byte("body"), hash([]byte("claim")), hash([]byte("delete")), "ip", now); e != nil {
		t.Fatal(e)
	}
	s.DeleteShare("second", []byte("delete"))
	if e := s.CreateVerifiedShareForSource("third", []byte("body"), hash([]byte("claim")), hash([]byte("delete")), "ip", now); e == nil {
		t.Fatal("unbounded used IDs")
	}
}
func TestGrantCannotBypassCapacity(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	a, _ := s.IdentityAccount("g", "a")
	fp, event, signer := bootstrapSigned(t, s, a)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "entry", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "unsigned-account"}
	if e := s.Publish(a, v, time.Now()); e != nil {
		t.Fatal(e)
	}
	s.db.Exec(`INSERT INTO devices VALUES(?,?,?,?,?,?)`, a, "new", event.PublicKey, "new", "active", 1)
	s.SetLimits(1, 1<<20, 100)
	if e := s.Grant(a, "entry", fp, "new", []byte("new-sealed"), 1, 1, testGrant(t, a, "entry", signer, "new", []byte("new-sealed"), v.Body, 1)); !errors.Is(e, ErrCapacity) {
		t.Fatal("grant bypassed account capacity", e)
	}
	s.SetLimits(1<<20, 1, 100)
	if e := s.Grant(a, "entry", fp, "new", []byte("new-sealed"), 1, 1, testGrant(t, a, "entry", signer, "new", []byte("new-sealed"), v.Body, 1)); !errors.Is(e, ErrCapacity) {
		t.Fatal("grant bypassed global capacity", e)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM envelopes WHERE fingerprint='new'`).Scan(&n)
	if n != 0 {
		t.Fatal("rejected grant persisted")
	}
}
