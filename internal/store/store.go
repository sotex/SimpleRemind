// Package store keeps everything the app knows in one SQLite file, so
// that copying that file is copying the whole of the app's state.
package store

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// FileName is the name of the app's one data file.
const FileName = "simple-remind.db"

// Store is the app's data, in one file.
type Store struct {
	db   *gorm.DB
	path string
}

// DSN is the SQLite URI for a path.
//
// Windows keeps its drive letter as it is and a UNC path whole, so the
// path goes through url.URL's escaping rather than being pasted in.
//
// The pragmas matter: journal_mode=DELETE leaves no -wal or -shm file
// beside the data file, which is the whole point of keeping one file;
// busy_timeout waits rather than failing when the file is locked.
func DSN(path string) string {
	u := &url.URL{Path: filepath.ToSlash(path)}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(DELETE)")
	q.Add("_pragma", "foreign_keys(1)")
	return "file:" + u.EscapedPath() + "?" + q.Encode()
}

// Open opens the store at the path, creating the file and its schema
// when they are not there yet.
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("store: making %s: %w", dir, err)
		}
	}
	db, err := gorm.Open(gormlite.Open(DSN(path)), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("store: opening %s: %w", path, err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("store: opening %s: %w", path, err)
	}
	// One connection: the app writes little and often, and the file is
	// held by whoever writes it, so a second connection would only wait.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	s := &Store{db: db, path: path}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path is where the store's file is.
func (s *Store) Path() string { return s.path }

// DB is the store's database handle, for the few places that need it.
func (s *Store) DB() *gorm.DB { return s.db }

// Close closes the file.
func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Backup writes a copy of the data to dest.
//
// It is SQLite's own VACUUM INTO rather than a copy of the file: the
// running app holds the file open, and a copy of it would be a copy of
// a half-written page.
func (s *Store) Backup(dest string) error {
	if dir := filepath.Dir(dest); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("store: making %s: %w", dir, err)
		}
	}
	// VACUUM INTO takes the destination as a SQL literal.
	if err := s.db.Exec("VACUUM INTO ?", dest).Error; err != nil {
		return fmt.Errorf("store: backing up to %s: %w", dest, err)
	}
	return nil
}

// IsMissingTable reports whether an error is SQLite's "no such table",
// which a fresh file gives before the schema is there.
func IsMissingTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no such table")
}

// unixMilli is a time as the file keeps it: Unix milliseconds in UTC.
func unixMilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UTC().UnixMilli()
}

// fromUnixMilli is a time as the file keeps it, in the machine's zone.
func fromUnixMilli(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).Local()
}
