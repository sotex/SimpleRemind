package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

func openCalendarStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestBuiltinCalendarsAreWrittenOnce(t *testing.T) {
	s := openCalendarStore(t)
	if err := s.EnsureBuiltinCalendars(); err != nil {
		t.Fatalf("EnsureBuiltinCalendars: %v", err)
	}
	if err := s.EnsureBuiltinCalendars(); err != nil {
		t.Fatalf("EnsureBuiltinCalendars twice: %v", err)
	}
	list, err := s.ListCalendars()
	if err != nil {
		t.Fatalf("ListCalendars: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("%d calendars after seeding twice, want the two built-ins", len(list))
	}
	for _, c := range list {
		if !c.IsBuiltin() {
			t.Errorf("calendar %q is not built-in, want built-in", c.ID)
		}
	}
}

func TestACustomCalendarSurvivesTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	c := domain.Calendar{
		ID: "cal-trash", Name: "倒垃圾", Kind: "custom", Source: "manual",
		Enabled: true, UpdatedAt: now,
	}
	if err := s.SaveCalendar(c); err != nil {
		t.Fatalf("SaveCalendar: %v", err)
	}
	days := []domain.CalendarDate{
		{Date: "2026-01-09", DayType: "event", Name: "倒垃圾"},
		{Date: "2026-01-02", DayType: "custom", Name: "大扫除"},
	}
	if err := s.SetCalendarDates(c.ID, days); err != nil {
		t.Fatalf("SetCalendarDates: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	defer again.Close()
	got, err := again.GetCalendar(c.ID)
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	if got.Name != "倒垃圾" || got.Kind != "custom" || !got.Enabled {
		t.Errorf("the calendar came back as %+v, want the one saved", got)
	}
	if !got.UpdatedAt.Equal(now) {
		t.Errorf("updated at = %v, want %v", got.UpdatedAt, now)
	}
	if len(got.Days) != 2 {
		t.Fatalf("%d days came back, want 2", len(got.Days))
	}
	// Sorted by date, not by the order they were written.
	if got.Days[0].Date != "2026-01-02" || got.Days[1].Date != "2026-01-09" {
		t.Errorf("days are %v, want sorted", got.Days)
	}
	if got.Days[0].DayType != "custom" {
		t.Errorf("the day type is %q, want custom", got.Days[0].DayType)
	}
}

func TestReplacingDaysLeavesNoneBehind(t *testing.T) {
	s := openCalendarStore(t)
	if err := s.SaveCalendar(domain.Calendar{ID: "cal-a", Name: "A", Kind: "custom", Enabled: true}); err != nil {
		t.Fatalf("SaveCalendar: %v", err)
	}
	if err := s.SetCalendarDates("cal-a", []domain.CalendarDate{
		{Date: "2026-01-01"}, {Date: "2026-01-02"}, {Date: "2026-01-03"},
	}); err != nil {
		t.Fatalf("SetCalendarDates: %v", err)
	}
	if err := s.SetCalendarDates("cal-a", []domain.CalendarDate{
		{Date: "2026-02-01", Name: "new"},
	}); err != nil {
		t.Fatalf("SetCalendarDates again: %v", err)
	}
	days, err := s.CalendarDates("cal-a")
	if err != nil {
		t.Fatalf("CalendarDates: %v", err)
	}
	if len(days) != 1 || days[0].Date != "2026-02-01" || days[0].DayType != "event" {
		t.Errorf("days are %v, want only the new day with a default type", days)
	}
}

func TestDeletingACalendarDeletesItsDays(t *testing.T) {
	s := openCalendarStore(t)
	if err := s.SaveCalendar(domain.Calendar{ID: "cal-b", Name: "B", Kind: "custom", Enabled: true}); err != nil {
		t.Fatalf("SaveCalendar: %v", err)
	}
	if err := s.SetCalendarDates("cal-b", []domain.CalendarDate{{Date: "2026-01-01"}}); err != nil {
		t.Fatalf("SetCalendarDates: %v", err)
	}
	if err := s.DeleteCalendar("cal-b"); err != nil {
		t.Fatalf("DeleteCalendar: %v", err)
	}
	if _, err := s.GetCalendar("cal-b"); err == nil {
		t.Error("a deleted calendar can still be read, want an error")
	}
	if err := s.SetCalendarDates("cal-b", []domain.CalendarDate{}); err != nil {
		t.Errorf("clearing days of a deleted calendar failed: %v", err)
	}
}

func TestSavingACalendarKeepsItsDays(t *testing.T) {
	s := openCalendarStore(t)
	c := domain.Calendar{ID: "cal-c", Name: "旧名", Kind: "custom", Enabled: true}
	if err := s.SaveCalendar(c); err != nil {
		t.Fatalf("SaveCalendar: %v", err)
	}
	if err := s.SetCalendarDates(c.ID, []domain.CalendarDate{{Date: "2026-01-01", Name: "mark"}}); err != nil {
		t.Fatalf("SetCalendarDates: %v", err)
	}
	c.Name = "新名"
	c.Enabled = false
	if err := s.SaveCalendar(c); err != nil {
		t.Fatalf("SaveCalendar again: %v", err)
	}
	got, err := s.GetCalendar(c.ID)
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	if got.Name != "新名" || got.Enabled {
		t.Errorf("the calendar is %+v, want the new name and disabled", got)
	}
	if len(got.Days) != 1 || got.Days[0].Name != "mark" {
		t.Errorf("saving the calendar lost its days: %v", got.Days)
	}
}
