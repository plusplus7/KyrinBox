package store

import (
	"bytes"
	"database/sql"
	"kyrinbox/internal/protocol"
	"path/filepath"
	"testing"
	"time"
)

func TestSchemaTwoMigrationPreservesHistoricalBytesAndBlocksOldBinaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.IdentityAccount("test", "migration")
	fp, _ := bootstrap(t, s, a)
	v := Publication{Body: protocol.Body{Version: 1, Instance: "https://box.test", ID: "preserve", Nonce: make([]byte, 12), Ciphertext: make([]byte, 16)}, Epoch: 1, RosterRevision: 1, Envelopes: map[string][]byte{fp: []byte("envelope")}, Provenance: "unsigned-account"}
	if err = s.Publish(a, v, time.Now()); err != nil {
		t.Fatal(err)
	}
	var beforeEvent, beforeBody []byte
	s.db.QueryRow(`SELECT event FROM membership WHERE account=?`, a).Scan(&beforeEvent)
	s.db.QueryRow(`SELECT body FROM entries WHERE account=?`, a).Scan(&beforeBody)
	// Emulate the previous binary's database; no derived credentials existed in v2.
	if _, err = s.db.Exec(`DROP TABLE key_credentials;DROP TABLE key_login_challenges;UPDATE schema_version SET version=2`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal("migration", err)
	}
	defer s.Close()
	var version int
	if err = s.db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 3 {
		t.Fatal("old binary would still admit database", version, err)
	}
	var afterEvent, afterBody []byte
	s.db.QueryRow(`SELECT event FROM membership WHERE account=?`, a).Scan(&afterEvent)
	s.db.QueryRow(`SELECT body FROM entries WHERE account=?`, a).Scan(&afterBody)
	if !bytes.Equal(beforeEvent, afterEvent) || !bytes.Equal(beforeBody, afterBody) {
		t.Fatal("migration rewrote signed/ciphertext bytes")
	}
	if rows, err := s.db.Query(`SELECT fingerprint,epoch FROM key_credentials`); err != nil {
		t.Fatal("new scope schema", err)
	} else {
		rows.Close()
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if err = s.Backup(backup); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "restored")
	if err = Restore(backup, restored); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", restored)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.QueryRow(`SELECT version FROM schema_version`).Scan(&version); err != nil || version != 3 {
		t.Fatal("restore loses downgrade fence", version, err)
	}
}
