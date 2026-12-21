package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

func TestStoreKeepsOneFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	r := domain.Reminder{
		ID:       "r1",
		Title:    "喝水",
		Rule:     domain.RuleSpec{Kind: domain.KindOnce, At: time.Now().Add(time.Hour).Truncate(time.Second)},
		Channels: []string{"system_notification"},
		Enabled:  true,
	}
	if err := s.SaveReminder(r); err != nil {
		t.Fatalf("SaveReminder: %v", err)
	}

	// The promise of one file: nothing may appear beside the data file.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 1 || names[0] != FileName {
		t.Fatalf("the data directory holds %v, want only %s", names, FileName)
	}

	// And the reminder survives the trip through the file.
	got, err := s.GetReminder("r1")
	if err != nil {
		t.Fatalf("GetReminder: %v", err)
	}
	if got.Title != "喝水" {
		t.Errorf("title = %q, want 喝水", got.Title)
	}
	if !got.Rule.At.Equal(r.Rule.At) {
		t.Errorf("the rule's moment = %v, want %v", got.Rule.At, r.Rule.At)
	}
	if len(got.Channels) != 1 || got.Channels[0] != "system_notification" {
		t.Errorf("channels = %v, want [system_notification]", got.Channels)
	}
}

func TestStoreOpensTheSameFileAgain(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.SaveReminder(domain.Reminder{ID: "r1", Title: "开会", Enabled: true}); err != nil {
		t.Fatalf("SaveReminder: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	defer again.Close()

	list, err := again.ListReminders()
	if err != nil {
		t.Fatalf("ListReminders: %v", err)
	}
	if len(list) != 1 || list[0].Title != "开会" {
		t.Fatalf("reminders = %v, want one named 开会", list)
	}

	// The schema was not built a second time over the first.
	version, err := again.schemaVersion()
	if err != nil {
		t.Fatalf("schemaVersion: %v", err)
	}
	if version != schemaVersion {
		t.Errorf("schema version = %d, want %d", version, schemaVersion)
	}
}

func TestStoreBacksUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	dest := filepath.Join(dir, "backup", "copy.db")

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	if err := s.SaveReminder(domain.Reminder{ID: "r1", Title: "收垃圾", Enabled: true}); err != nil {
		t.Fatalf("SaveReminder: %v", err)
	}
	if err := s.Backup(dest); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	backup, err := Open(dest)
	if err != nil {
		t.Fatalf("opening the backup: %v", err)
	}
	defer backup.Close()
	list, err := backup.ListReminders()
	if err != nil {
		t.Fatalf("ListReminders: %v", err)
	}
	if len(list) != 1 || list[0].Title != "收垃圾" {
		t.Fatalf("the backup holds %v, want one named 收垃圾", list)
	}
}

func TestDSNEscapesThePath(t *testing.T) {
	dsn := DSN(`C:/Users/w/AppData/Roaming/SimpleRemind/simple-remind.db`)
	if want := "file:C:/Users/w/AppData/Roaming/SimpleRemind/simple-remind.db?"; len(dsn) < len(want) || dsn[:len(want)] != want {
		t.Errorf("DSN = %q, want it to start with %q", dsn, want)
	}
	if !contains(dsn, "journal_mode") {
		t.Errorf("DSN = %q, want it to ask for journal_mode=DELETE", dsn)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
