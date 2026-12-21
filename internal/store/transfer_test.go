package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestJSONRoundTrip(t *testing.T) {
	s := openTestStore(t)
	at := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	if err := s.SaveReminder(domain.Reminder{
		ID: "r1", Title: "开会", Note: "带上材料", Tags: []string{"工作"},
		Rule: domain.RuleSpec{Kind: domain.KindOnce, At: at},
		Channels: []string{"system_notification"}, MaxLevel: 2, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReminder(domain.Reminder{
		ID: "r2", Title: "喝水",
		Rule: domain.RuleSpec{Kind: domain.KindInterval,
			Interval: &domain.Interval{N: 30, Unit: "minute"},
			ByTimes:  []string{"09:00"},
		},
		Channels: []string{"app_toast"}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCalendar(domain.Calendar{
		ID: "mine", Name: "我的日历", Kind: "custom", Source: "manual", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCalendarDates("mine", []domain.CalendarDate{
		{Date: "2026-12-25", Name: "纪念日", DayType: "event"},
		{Date: "2026-12-26", Name: "补班", DayType: "makeup_workday"},
	}); err != nil {
		t.Fatal(err)
	}

	data, err := s.ExportJSON(at)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "cronView") || !strings.Contains(text, "rule") || !strings.Contains(text, "派生视图") {
		t.Errorf("export lacks the rule/fact note: %s", text[:200])
	}
	if !strings.Contains(text, "纪念日") {
		t.Error("export lacks calendar days")
	}

	// Import into a fresh file: ids are kept and everything comes
	// back. The derived view is not the source of the rule.
	other := openTestStore(t)
	result, err := other.ImportJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if result.Reminders != 2 || result.Calendars != 1 || result.Days != 2 {
		t.Errorf("import result = %+v", result)
	}
	got, err := other.GetReminder("r1")
	if err != nil || got.Title != "开会" || got.Note != "带上材料" || len(got.Tags) != 1 {
		t.Errorf("r1 after import = %+v %v", got, err)
	}
	if !got.Rule.At.Equal(at) {
		t.Errorf("r1 moment = %v, want %v", got.Rule.At, at)
	}
	cal, err := other.GetCalendar("mine")
	if err != nil || len(cal.Days) != 2 || cal.Days[0].Name != "纪念日" {
		t.Errorf("calendar after import = %+v %v", cal, err)
	}

	// Importing again replaces rather than duplicates.
	result, err = other.ImportJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	list, err := other.ListReminders()
	if err != nil || len(list) != 2 {
		t.Errorf("after second import: %d reminders, %v", len(list), err)
	}
}

func TestImportJSONRefusesBadDocuments(t *testing.T) {
	s := openTestStore(t)
	cases := []string{
		`{`,
		`{"format":"else","version":1}`,
		`{"format":"simple-remind","version":99}`,
		`{"format":"simple-remind","version":1,"reminders":[{"id":"x","title":""}]}`,
		`{"format":"simple-remind","version":1,"calendars":[{"id":"c","name":"c","days":[{"date":"12/25"}]}]}`,
	}
	for _, data := range cases {
		if _, err := s.ImportJSON([]byte(data)); err == nil {
			t.Errorf("ImportJSON accepted %s", data)
		}
	}
	// Nothing was written by the refused documents.
	list, err := s.ListReminders()
	if err != nil || len(list) != 0 {
		t.Errorf("refused imports left %d reminders", len(list))
	}
}

func TestTransferViewIsDerived(t *testing.T) {
	s := openTestStore(t)
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	if err := s.SaveReminder(domain.Reminder{
		ID: "w", Title: "工作日提醒",
		Rule: domain.RuleSpec{Kind: domain.KindWorkday, ByTimes: []string{"09:00"}},
		Channels: []string{"app_toast"}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := s.ExportJSON(at)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "cron 只认星期几") {
		t.Errorf("workday rule should say why no cron exists: %s", string(data)[:300])
	}
}
