package store

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPersistentAtomicClaimsAndExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	if err = s.CreateShare("one", []byte("encrypted"), []byte("claim-secret"), []byte("delete-secret"), now); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Claim("one", []byte("bad"), now); err == nil {
		t.Fatal("bad credential accepted")
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.Claim("one", []byte("claim-secret"), now)
			if e == nil {
				if string(v) != "encrypted" {
					t.Error("wrong payload")
				}
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("claim successes", successes.Load())
	}
	if err = s.CreateShare("two", []byte("cipher"), []byte("claim"), []byte("delete"), now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Claim("two", []byte("claim"), now.Add(72*time.Hour)); err == nil {
		t.Fatal("expired claim accepted")
	}
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("claim-secret")) || bytes.Contains(raw, []byte("delete-secret")) {
		t.Fatal("raw credentials persisted")
	}
}
func TestCancellationAndCleanup(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "s.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Unix(1000, 0)
	if e = s.CreateShare("one", []byte("cipher"), []byte("claim"), []byte("delete"), now); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteShare("one", []byte("wrong")); e == nil {
		t.Fatal("wrong deletion credential")
	}
	if e = s.DeleteShare("one", []byte("delete")); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Claim("one", []byte("claim"), now); e == nil {
		t.Fatal("cancelled share claimed")
	}
	if e = s.CreateShare("two", []byte("cipher"), []byte("claim"), []byte("delete"), now); e != nil {
		t.Fatal(e)
	}
	if e = s.Cleanup(now.Add(72 * time.Hour)); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM shares").Scan(&n); e != nil || n != 0 {
		t.Fatal("cleanup", n, e)
	}
}
func TestConsumedIdentifierCannotBeRecreated(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "s.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Now()
	for _, id := range []string{"claimed", "cancelled", "expired"} {
		if e = s.CreateShare(id, []byte("cipher"), []byte("claim"), []byte("delete"), now); e != nil {
			t.Fatal(e)
		}
		switch id {
		case "claimed":
			_, e = s.Claim(id, []byte("claim"), now)
		case "cancelled":
			e = s.DeleteShare(id, []byte("delete"))
		case "expired":
			e = s.Cleanup(now.Add(72 * time.Hour))
		}
		if e != nil {
			t.Fatal(e)
		}
		if e = s.CreateShare(id, []byte("cipher"), []byte("claim"), []byte("delete"), now); e == nil {
			t.Fatal("resurrected", id)
		}
	}
}
func TestRejectPreTombstoneSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`CREATE TABLE schema_version(version INTEGER NOT NULL);INSERT INTO schema_version VALUES(1);`)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e := Open(path)
	if e == nil {
		s.Close()
		t.Fatal("unsafe old schema accepted")
	}
}
