package app

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/simpleremind/app/internal/domain"
	"github.com/simpleremind/app/internal/platform"
	"github.com/simpleremind/app/internal/store"
)

// settingsKey is the row the settings live under in the one file.
const settingsKey = "settings"

// loadSettings reads the settings, falling back to the defaults when
// the file has none yet or the ones it has cannot be read.
func (s *state) loadSettings() {
	s.settings.Set(domain.DefaultSettings())
	raw, ok, err := s.store.GetSetting(settingsKey)
	if err != nil || !ok {
		return
	}
	parsed, err := domain.ParseSettings([]byte(raw))
	if err != nil {
		return
	}
	s.settings.Set(parsed)
}

// saveSettings writes the settings and tells the windows.
func (s *state) saveSettings(next domain.Settings) {
	next = next.Sanitize()
	s.settings.Set(next)
	if data, err := json.Marshal(next); err == nil {
		if err := s.store.SetSetting(settingsKey, string(data)); err != nil {
			s.showBanner("保存设置失败", err.Error(), "error")
		}
	}
}

// inQuietHours says whether the moment is inside the quiet hours.
func (s *state) inQuietHours(now time.Time) bool {
	return s.settings.Get().Quiet.InQuietHours(now)
}

// missedFiring is a firing the quiet hours held back.
type missedFiring struct {
	Title string
	At    time.Time
}

// watchQuietHours keeps an eye on the quiet hours: when the night ends,
// it says what was held back in one line, so the user does not have to
// wonder what they missed.
//
// It runs on the app's clock, once a tick.
func (s *state) watchQuietHours(now time.Time) {
	quiet := s.inQuietHours(now)
	was := s.wasQuiet
	s.wasQuiet = quiet
	// The pet sleeps through the night and wakes when it is over.
	if s.petPanel != nil && s.petPanel.Visible() {
		mood := s.petMood.Get()
		switch {
		case quiet && mood.Mood != "sleep":
			s.petMood.Set(petMood{Mood: "sleep"})
		case !quiet && mood.Mood == "sleep":
			s.petMood.Set(petMood{Mood: "idle"})
		}
	}
	if was && !quiet && len(s.held) > 0 {
		s.summarizeMissed()
	}
}

// holdFiring writes a firing down for the summary, and records that it
// was held rather than delivered.
func (s *state) holdFiring(r domain.Reminder, at, now time.Time) {
	s.held = append(s.held, missedFiring{Title: r.Title, At: at})
	s.recordOccurrenceIn(r, at, now, store.StatusSkipped, "held")
}

// summarizeMissed says what the night held back, in one line.
func (s *state) summarizeMissed() {
	n := len(s.held)
	var titles []string
	for _, m := range s.held {
		titles = append(titles, m.Title)
	}
	s.held = nil
	summary := "你错过了 " + strconv.Itoa(n) + " 条提醒：" + strings.Join(titles, "、")
	s.askPermission()
	if err := platform.ShowNotification(s.app, platform.Notification{
		ID:    "missed-summary",
		Title: "勿扰时段结束了",
		Body:  summary,
	}); err != nil {
		s.showBanner("通知没有发出", err.Error(), "error")
	}
	s.showBanner("勿扰时段结束了", summary, "info")
}

// recordOccurrenceIn writes one firing's record, saying which channel
// carried it.
func (s *state) recordOccurrenceIn(r domain.Reminder, at, now time.Time, status store.Status, channel string) {
	if channel == "" {
		channel = "system_notification"
	}
	if err := s.store.RecordOccurrence(store.Occurrence{
		ID:          s.newID(),
		ReminderID:  r.ID,
		ScheduledAt: at,
		FiredAt:     now,
		Status:      status,
		Channel:     channel,
	}); err != nil {
		s.showBanner("记录失败", err.Error(), "error")
	}
}
