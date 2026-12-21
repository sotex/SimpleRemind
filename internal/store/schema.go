package store

import (
	"fmt"
	"strconv"

	"gorm.io/gorm"
)

// schemaVersion is the version of the schema the file is at.
const schemaVersion = 1

// migrations are the steps from an empty file to the current schema, in
// order. Each runs once, in a transaction, and records its version, so
// a file of any earlier version moves forward one step at a time.
var migrations = []struct {
	version int
	stmts   []string
}{
	{version: 1, stmts: []string{
		`CREATE TABLE IF NOT EXISTS reminders (
			id            TEXT    PRIMARY KEY,
			title         TEXT    NOT NULL,
			note          TEXT    NOT NULL DEFAULT '',
			category      TEXT    NOT NULL DEFAULT '',
			tags          TEXT    NOT NULL DEFAULT '',
			rule_json     TEXT    NOT NULL,
			channels_json TEXT    NOT NULL,
			max_level     INTEGER NOT NULL DEFAULT 2,
			enabled       INTEGER NOT NULL DEFAULT 1,
			fired_at      INTEGER NOT NULL DEFAULT 0,
			created_at    INTEGER NOT NULL,
			updated_at    INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_reminders_enabled ON reminders(enabled)`,
		`CREATE TABLE IF NOT EXISTS occurrences (
			id           TEXT    PRIMARY KEY,
			reminder_id  TEXT    NOT NULL,
			scheduled_at INTEGER NOT NULL,
			fired_at     INTEGER NOT NULL DEFAULT 0,
			status       TEXT    NOT NULL,
			channel      TEXT    NOT NULL DEFAULT '',
			responded_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_occurrences_reminder ON occurrences(reminder_id)`,
		`CREATE INDEX IF NOT EXISTS idx_occurrences_scheduled ON occurrences(scheduled_at)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS app_meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS calendars (
			id           TEXT    PRIMARY KEY,
			name         TEXT    NOT NULL,
			kind         TEXT    NOT NULL,
			region       TEXT    NOT NULL DEFAULT '',
			source       TEXT    NOT NULL DEFAULT 'builtin',
			enabled      INTEGER NOT NULL DEFAULT 1,
			data_version TEXT    NOT NULL DEFAULT '',
			updated_at   INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS calendar_dates (
			calendar_id TEXT NOT NULL,
			date        TEXT NOT NULL,
			day_type    TEXT NOT NULL,
			name        TEXT NOT NULL DEFAULT '',
			note        TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (calendar_id, date)
		)`,
	}},
}

// migrate brings the file's schema to the current version.
func (s *Store) migrate() error {
	have, err := s.schemaVersion()
	if err != nil {
		return err
	}
	for _, m := range migrations {
		if have >= m.version {
			continue
		}
		err := s.db.Transaction(func(tx *gorm.DB) error {
			for _, stmt := range m.stmts {
				if err := tx.Exec(stmt).Error; err != nil {
					return fmt.Errorf("store: schema v%d: %w", m.version, err)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := s.SetMeta("schema_version", strconv.Itoa(m.version)); err != nil {
			return err
		}
		have = m.version
	}
	return nil
}

// schemaVersion is the version the file's schema is at, 0 for a file
// that has no schema yet.
func (s *Store) schemaVersion() (int, error) {
	value, found, err := s.GetMeta("schema_version")
	if err != nil {
		if IsMissingTable(err) {
			return 0, nil
		}
		return 0, err
	}
	if !found {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("store: schema version %q: %w", value, err)
	}
	return n, nil
}
