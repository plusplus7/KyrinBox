package store

import (
	"database/sql"
	"errors"
	"kyrinbox/internal/protocol"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupDirectorySyncFailureCanRetry(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE schema_version(version INTEGER); INSERT INTO schema_version VALUES(2)"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "snapshot.sqlite")
	syncErr := errors.New("injected directory sync failure")
	syncCalls := 0
	err = backupDatabase(db, path, func(parent *os.File) error {
		syncCalls++
		if parent.Name() != dir {
			t.Fatalf("sync targeted %q, want %q", parent.Name(), dir)
		}
		if syncCalls == 1 {
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("directory sync ran before final link: %v", err)
			}
			return syncErr
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cleanup sync ran before removing failed output: %v", err)
		}
		return parent.Sync()
	})
	if !errors.Is(err, syncErr) || syncCalls != 2 {
		t.Fatalf("backup failed to report sync error and sync cleanup: %v, calls=%d", err, syncCalls)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("sync failure left output: %v, err=%v", entries, err)
	}
	if err := backupDatabase(db, path, (*os.File).Sync); err != nil {
		t.Fatal("retry failed", err)
	}
	preserved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := backupDatabase(db, path, func(*os.File) error {
		t.Fatal("attempted to sync after an existing destination")
		return nil
	}); err == nil {
		t.Fatal("backup accepted existing destination")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(preserved) {
		t.Fatalf("existing destination changed: %v", err)
	}
}

func TestBackupSyncFailurePreservesReplacement(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE schema_version(version INTEGER); INSERT INTO schema_version VALUES(2)"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "snapshot.sqlite")
	syncErr := errors.New("injected directory sync failure")
	err = backupDatabase(db, path, func(*os.File) error {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
			t.Fatal(err)
		}
		return syncErr
	})
	if !errors.Is(err, syncErr) {
		t.Fatalf("backup failed to report sync error: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
		t.Fatalf("replacement was lost: %q, %v", got, err)
	}
}

func TestRestoreInvalidatesAllPreRestoreShares(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(filepath.Join(dir, "live.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Now()
	if e = s.CreateShare("share", []byte("cipher"), []byte("claim"), []byte("delete"), now); e != nil {
		t.Fatal(e)
	}
	account, e := s.IdentityAccount("github", "backup-user")
	if e != nil {
		t.Fatal(e)
	}
	fp, _ := bootstrap(t, s, account)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "permanent", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("sealed")}, Provenance: "unsigned-account"}
	if e = s.Publish(account, v, now); e != nil {
		t.Fatal(e)
	}
	backup := filepath.Join(dir, "backup.db")
	if e = s.Backup(backup); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(dir, "restored.db")
	if e = Restore(backup, dest); e != nil {
		t.Fatal(e)
	}
	r, e := Open(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if entries, e := r.ListEntries(account); e != nil || len(entries) != 1 {
		t.Fatal("permanent entry not preserved", e)
	}
	if _, e = r.Claim("share", []byte("claim"), now); e == nil {
		t.Fatal("restored consumed-share state resurrected")
	}
	if e = r.CreateShare("share", []byte("cipher"), []byte("claim"), []byte("delete"), now); e == nil {
		t.Fatal("restored tombstone missing")
	}
	if e = Restore(backup, dest); e == nil {
		t.Fatal("overwrote existing database")
	}
	info, e := os.Stat(dest)
	if e != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe backup permissions")
	}
}
