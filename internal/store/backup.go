package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
)

// Backup writes a validated SQLite snapshot. The destination must not exist.
func (s *Store) Backup(path string) error {
	return backupDatabase(s.db, path, (*os.File).Sync)
}

// BackupDatabase snapshots an existing database without initializing or migrating it.
func BackupDatabase(source, destination string) error {
	uri, err := databaseFileURI(source, "ro")
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return err
	}
	defer db.Close()
	return backupDatabase(db, destination, (*os.File).Sync)
}

func backupDatabase(db *sql.DB, path string, syncDirectory func(*os.File) error) error {
	if _, e := os.Lstat(path); e == nil {
		return errors.New("backup destination already exists")
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	// Keep the database and any SQLite sidecars private until validation passes.
	dir, err := os.MkdirTemp(filepath.Dir(path), ".kyrin-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, "snapshot.sqlite")
	file, err := os.OpenFile(staged, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	uri, err := databaseFileURI(staged, "rw")
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open backup source: %w", err)
	}
	defer conn.Close()
	// Use the SQLite backup API, as the offline sqlite3 .backup command does.
	if err := conn.Raw(func(driverConn any) error {
		backup, err := driverConn.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		}).NewBackup(uri)
		if err != nil {
			return err
		}
		more, stepErr := backup.Step(-1)
		if more {
			stepErr = errors.New("backup did not finish")
		}
		return errors.Join(stepErr, backup.Finish())
	}); err != nil {
		return fmt.Errorf("copy SQLite backup: %w", err)
	}
	// Check the writable staged copy so SQLite includes CHECK constraints.
	snapshot, err := sql.Open("sqlite", uri)
	if err != nil {
		return err
	}
	if err := errors.Join(validateBackup(snapshot), snapshot.Close()); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open backup destination directory: %w", err)
	}
	defer parent.Close()
	// Like Restore, publish atomically without replacing an existing destination.
	if err := os.Link(staged, path); err != nil {
		return err
	}
	if err := syncDirectory(parent); err != nil {
		syncErr := fmt.Errorf("sync backup destination directory: %w", err)
		if err := removeBackupLink(staged, path); err != nil {
			return errors.Join(syncErr, fmt.Errorf("remove backup after sync failure: %w", err))
		}
		if err := syncDirectory(parent); err != nil {
			return errors.Join(syncErr, fmt.Errorf("sync backup removal: %w", err))
		}
		return syncErr
	}
	return nil
}

func removeBackupLink(staged, path string) error {
	stagedInfo, err := os.Stat(staged)
	if err != nil {
		return err
	}
	destInfo, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(stagedInfo, destInfo) {
		return errors.New("backup destination changed during publication")
	}
	return os.Remove(path)
}

func validateBackup(snapshot *sql.DB) error {
	// Publish a standalone database regardless of the source journal mode.
	var journal string
	if err := snapshot.QueryRow(`PRAGMA journal_mode=DELETE`).Scan(&journal); err != nil || journal != "delete" {
		return errors.Join(errors.New("backup could not switch to rollback journal mode"), err)
	}
	var result string
	if err := snapshot.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return fmt.Errorf("backup integrity check: %w", err)
	}
	if result != "ok" {
		return errors.New("backup integrity check failed")
	}
	rows, err := snapshot.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("backup foreign key check: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("backup foreign key check found a violation")
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("backup foreign key check: %w", err)
	}
	return nil
}

func databaseFileURI(path, mode string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path = filepath.ToSlash(absolute)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // Windows drive path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}
	return uri.String(), nil
}

// Restore creates a fresh destination and conservatively invalidates all
// pre-restore one-time shares. Permanent entries and used IDs remain intact.
// Stop the serving process before invoking this operation.
func Restore(backup, destination string) error {
	if _, e := os.Lstat(destination); e == nil {
		return errors.New("restore destination already exists")
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	in, e := os.Open(backup)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.CreateTemp(filepath.Dir(destination), ".kyrin-restore-*")
	if e != nil {
		return e
	}
	tmp := out.Name()
	defer os.Remove(tmp)
	if _, e = io.Copy(out, in); e != nil {
		out.Close()
		return e
	}
	if e = out.Sync(); e != nil {
		out.Close()
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	s, e := Open(tmp)
	if e != nil {
		return e
	}
	if _, e = s.db.Exec(`DELETE FROM shares`); e != nil {
		s.Close()
		return e
	}
	if _, e = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); e != nil {
		s.Close()
		return e
	}
	if e = s.Close(); e != nil {
		return e
	}
	// Link atomically refuses an existing destination even if it appeared after
	// the initial check; both files are on the destination filesystem.
	if e = os.Link(tmp, destination); e != nil {
		return e
	}
	return nil
}
