package main

import (
	"database/sql"
	"encoding/json"
	"kyrinbox/internal/hosting"
	"kyrinbox/internal/store"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestQQConfigurationEnablesRealAuthorizationStart(t *testing.T) {
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, _ := hosting.Load(func(k string) string {
		if k == "KYRIN_ORIGIN" {
			return "https://box.test"
		}
		return ""
	})
	get := func(k string) string {
		switch k {
		case "KYRIN_QQ_CLIENT_ID":
			return "1000000000"
		case "KYRIN_QQ_CLIENT_SECRET":
			return "PRIVATE-TEST-KEY"
		}
		return ""
	}
	h, err := application(s, c, get)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "https://box.test/api/v1/session", nil))
	var session struct {
		Providers []string `json:"providers"`
	}
	json.Unmarshal(w.Body.Bytes(), &session)
	if len(session.Providers) != 1 || session.Providers[0] != "qq" {
		t.Fatal("QQ not enabled")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "https://box.test/api/v1/auth/qq/start", nil))
	u, _ := url.Parse(w.Header().Get("Location"))
	if w.Code != 302 || u.Host != "graph.qq.com" || u.Query().Get("client_id") != "1000000000" || u.Query().Get("state") == "" || u.Query().Get("redirect_uri") != "https://box.test/api/v1/auth/qq/callback" {
		t.Fatal("QQ did not redirect to real provider")
	}
	if _, err = application(s, c, func(k string) string {
		if k == "KYRIN_QQ_CLIENT_ID" {
			return "1000000000"
		}
		return ""
	}); err == nil {
		t.Fatal("incomplete QQ configuration accepted")
	}
}

func TestAnonymousOnlyInstanceStartsWithoutOAuth(t *testing.T) {
	s, e := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	c, e := hosting.Load(func(k string) string {
		if k == "KYRIN_ORIGIN" {
			return "https://clip.example"
		}
		return ""
	})
	if e != nil {
		t.Fatal(e)
	}
	h, e := application(s, c, func(string) string { return "" })
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("GET", "/api/v1/entries", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("anonymous account access", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/receive", nil))
	if w.Code != 200 {
		t.Fatal("landing page", w.Code)
	}
}
func TestBackupMissingDatabaseDoesNotCreateOne(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	e := run([]string{"backup", filepath.Join(dir, "snapshot.db")}, func(k string) string {
		if k == "KYRIN_DATABASE" {
			return missing
		}
		return ""
	})
	if e == nil {
		t.Fatal("backed up nonexistent database")
	}
	if _, e = os.Stat(missing); !os.IsNotExist(e) {
		t.Fatal("created nonexistent live database")
	}
}

func TestBackupKeepsSchemaTwoAndCopiesCommittedWAL(t *testing.T) {
	source, db := schemaTwoBackupFixture(t)
	snapshot := filepath.Join(t.TempDir(), "snapshot #1%.db")
	if err := runBackup(source, snapshot); err != nil {
		t.Fatal(err)
	}
	assertSchemaTwo(t, db)
	checkpointPath := filepath.Join(t.TempDir(), "main-file-only.db")
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(checkpointPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = openBackupTestDB(t, checkpointPath).QueryRow("SELECT count(*) FROM fixture").Scan(&count); err != nil || count != 0 {
		t.Fatalf("fixture data was not WAL-only: count=%d, err=%v", count, err)
	}
	info, err := os.Stat(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("snapshot permissions = %o", info.Mode().Perm())
	}
	saved := openBackupTestDB(t, snapshot)
	assertSchemaTwo(t, saved)
	var payload, integrity, journal string
	if err = saved.QueryRow("PRAGMA journal_mode").Scan(&journal); err != nil || journal != "delete" {
		t.Fatalf("published snapshot journal mode = %q, err=%v", journal, err)
	}
	if err = saved.QueryRow("SELECT hex(payload) FROM fixture").Scan(&payload); err != nil || payload != "00A5FF" {
		t.Fatalf("WAL payload = %q, err=%v", payload, err)
	}
	if err = saved.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("snapshot integrity = %q, err=%v", integrity, err)
	}
}

func TestBackupFailureLeavesSchemaTwoAndCanRetry(t *testing.T) {
	source, db := schemaTwoBackupFixture(t)
	dir := filepath.Join(t.TempDir(), "snapshots")
	snapshot := filepath.Join(dir, "snapshot.db")
	if err := runBackup(source, snapshot); err == nil {
		t.Fatal("backup succeeded with missing destination directory")
	}
	assertSchemaTwo(t, db)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA ignore_check_constraints=ON; UPDATE fixture SET status=0; PRAGMA ignore_check_constraints=OFF"); err != nil {
		t.Fatal(err)
	}
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity == "ok" {
		t.Fatalf("fixture integrity failure not reproduced: %q, %v", integrity, err)
	}
	if err := runBackup(source, snapshot); err == nil || !strings.Contains(err.Error(), "integrity check") {
		t.Fatalf("backup did not reject failed integrity check: %v", err)
	}
	assertSchemaTwo(t, db)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("backup failure left output: %v, err=%v", entries, err)
	}
	if _, err := db.Exec("UPDATE fixture SET status=1"); err != nil {
		t.Fatal(err)
	}
	if err := runBackup(source, snapshot); err != nil {
		t.Fatal("retry failed", err)
	}
	assertSchemaTwo(t, db)
	assertSchemaTwo(t, openBackupTestDB(t, snapshot))
	if err := runBackup(source, snapshot); err == nil {
		t.Fatal("overwrote existing snapshot")
	}
}

func TestBackupRejectsForeignKeyViolationsBeforePublication(t *testing.T) {
	source, db := schemaTwoBackupFixture(t)
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "snapshot.db")
	if _, err := db.Exec(`
		PRAGMA foreign_keys=OFF;
		CREATE TABLE parent(id INTEGER PRIMARY KEY);
		CREATE TABLE child(parent_id INTEGER REFERENCES parent(id));
		INSERT INTO child VALUES(42);`); err != nil {
		t.Fatal(err)
	}
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity check should pass with only an orphaned child: %q, %v", integrity, err)
	}
	if err := runBackup(source, snapshot); err == nil || !strings.Contains(err.Error(), "foreign key check") {
		t.Fatalf("backup did not reject orphaned child: %v", err)
	}
	assertSchemaTwo(t, db)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed backup left output: %v, err=%v", entries, err)
	}
	if _, err := db.Exec("INSERT INTO parent VALUES(42)"); err != nil {
		t.Fatal(err)
	}
	if err := runBackup(source, snapshot); err != nil {
		t.Fatal("retry failed", err)
	}
	assertSchemaTwo(t, db)
	saved := openBackupTestDB(t, snapshot)
	assertSchemaTwo(t, saved)
	var parentID int
	if err := saved.QueryRow("SELECT child.parent_id FROM child JOIN parent ON child.parent_id=parent.id").Scan(&parentID); err != nil || parentID != 42 {
		t.Fatalf("snapshot lost repaired relationship: %d, %v", parentID, err)
	}
}

func TestBackupRejectsForeignKeyCheckError(t *testing.T) {
	source, db := schemaTwoBackupFixture(t)
	dir := t.TempDir()
	if _, err := db.Exec(`
		PRAGMA foreign_keys=OFF;
		CREATE TABLE parent(id INTEGER);
		CREATE TABLE child(parent_id INTEGER REFERENCES parent(id));`); err != nil {
		t.Fatal(err)
	}
	if err := runBackup(source, filepath.Join(dir, "snapshot.db")); err == nil || !strings.Contains(err.Error(), "foreign key mismatch") {
		t.Fatalf("backup did not report the invalid foreign key definition: %v", err)
	}
	assertSchemaTwo(t, db)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed backup left output: %v, err=%v", entries, err)
	}
}

func schemaTwoBackupFixture(t *testing.T) (string, *sql.DB) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source #1%.db")
	db := openBackupTestDB(t, source)
	if _, err := db.Exec(`
		PRAGMA journal_mode=WAL;
		PRAGMA wal_autocheckpoint=0;
		CREATE TABLE schema_version(version INTEGER NOT NULL);
		INSERT INTO schema_version VALUES(2);
		CREATE TABLE fixture(payload BLOB, status INT CHECK(status = 1));
		PRAGMA wal_checkpoint(TRUNCATE);
		INSERT INTO fixture VALUES(x'00a5ff', 1);`); err != nil {
		t.Fatal(err)
	}
	return source, db
}

func openBackupTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	return db
}

func assertSchemaTwo(t *testing.T, db *sql.DB) {
	t.Helper()
	var version int
	if err := db.QueryRow("SELECT version FROM schema_version").Scan(&version); err != nil || version != 2 {
		t.Fatalf("schema = %d, err=%v", version, err)
	}
}

func runBackup(source, snapshot string) error {
	return run([]string{"backup", snapshot}, func(key string) string {
		if key == "KYRIN_DATABASE" {
			return source
		}
		return ""
	})
}

func TestQQMarkUnavailableKeepsProviderBehavior(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s, err := store.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		readImageConfig := false
		get := func(k string) string {
			switch k {
			case "KYRIN_ORIGIN":
				return "https://box.test"
			case "KYRIN_QQ_LOGIN_IMAGE":
				readImageConfig = true
				return filepath.Join(t.TempDir(), "missing.png")
			case "KYRIN_QQ_CLIENT_ID":
				if enabled {
					return "1000000000"
				}
			case "KYRIN_QQ_CLIENT_SECRET":
				if enabled {
					return "synthetic-key"
				}
			}
			return ""
		}
		c, err := hosting.Load(get)
		if err != nil {
			t.Fatal(err)
		}
		h, err := application(s, c, get)
		if err != nil {
			t.Fatal(err)
		}
		if readImageConfig != enabled {
			t.Fatal("asset configuration should only be read when QQ is enabled")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "https://box.test/api/v1/session", nil))
		var body struct {
			Providers []string `json:"providers"`
			Mark      bool     `json:"qq_mark_available"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Mark ||
			(len(body.Providers) == 1 && body.Providers[0] == "qq") != enabled {
			t.Fatal("unexpected session capabilities")
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "https://box.test/site-assets/qq-login.png", nil))
		if w.Code != 404 || strings.Contains(w.Body.String(), "missing.png") {
			t.Fatal("unavailable image should return a generic 404")
		}
	}
}
