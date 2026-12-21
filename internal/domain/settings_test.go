package domain

import (
	"encoding/json"
	"testing"
	"time"
)

// quietAt is a moment of the day on a fixed date, for tests that care
// about the hour and not the day.
func quietAt(hour, minute int) time.Time {
	return time.Date(2026, 6, 15, hour, minute, 0, 0, time.Local)
}

func TestQuietHoursHoldTheNightAcrossMidnight(t *testing.T) {
	q := QuietHours{Enabled: true, Start: "23:00", End: "08:00"}
	for _, at := range []time.Time{
		quietAt(23, 0), quietAt(23, 30), quietAt(2, 0), quietAt(7, 59),
	} {
		if !q.InQuietHours(at) {
			t.Errorf("%02d:%02d is inside the night 23:00–08:00, want quiet", at.Hour(), at.Minute())
		}
	}
	for _, at := range []time.Time{
		quietAt(8, 0), quietAt(12, 0), quietAt(22, 59),
	} {
		if q.InQuietHours(at) {
			t.Errorf("%02d:%02d is outside the night 23:00–08:00, want awake", at.Hour(), at.Minute())
		}
	}
}

func TestQuietHoursWithinOneDay(t *testing.T) {
	q := QuietHours{Enabled: true, Start: "12:00", End: "14:00"}
	if !q.InQuietHours(quietAt(13, 0)) {
		t.Error("13:00 is inside 12:00–14:00, want quiet")
	}
	if q.InQuietHours(quietAt(11, 59)) || q.InQuietHours(quietAt(14, 0)) {
		t.Error("the hours outside 12:00–14:00 are awake, want awake")
	}
}

func TestQuietHoursOffMeansNeverQuiet(t *testing.T) {
	q := QuietHours{Enabled: false, Start: "23:00", End: "08:00"}
	if q.InQuietHours(quietAt(3, 0)) {
		t.Error("the quiet hours are off, want awake at 03:00")
	}
	q = QuietHours{Enabled: true}
	if q.InQuietHours(quietAt(3, 0)) {
		t.Error("no times set, want awake at 03:00")
	}
}

func TestTheQuieterOfTheChannelAndTheCapWins(t *testing.T) {
	s := DefaultSettings()
	ch, _ := ChannelByID("fullscreen")
	// A reminder capped at L1 through the full-screen channel delivers
	// at L1: the quieter of the two wins.
	r := Reminder{MaxLevel: LevelNotice}
	if got := s.DeliveryFor(ch, r, quietAt(10, 0)); got != Deliver {
		t.Errorf("L1 cap through an L3 channel at daytime: %v, want deliver", got)
	}
	// The same reminder at night is held: L1 is louder than silence.
	if got := s.DeliveryFor(ch, r, quietAt(23, 30)); got != Hold {
		t.Errorf("L1 cap at night: %v, want hold", got)
	}
	// A reminder allowed to force goes through the channel's own level.
	r = Reminder{MaxLevel: LevelForce}
	if got := s.DeliveryFor(ch, r, quietAt(10, 0)); got != Deliver {
		t.Errorf("L3 cap through an L3 channel at daytime: %v, want deliver", got)
	}
	if got := s.DeliveryFor(ch, r, quietAt(23, 30)); got != Hold {
		t.Errorf("L3 through an L3 channel at night: %v, want hold", got)
	}
}

func TestSilentChannelsComeThroughTheNight(t *testing.T) {
	s := DefaultSettings()
	ch, _ := ChannelByID("badge")
	r := Reminder{MaxLevel: LevelInterrupt}
	if got := s.DeliveryFor(ch, r, quietAt(3, 0)); got != Deliver {
		t.Errorf("an L0 channel at night: %v, want deliver", got)
	}
}

func TestSanitizeRepairsBrokenSettings(t *testing.T) {
	s := Settings{DefaultMaxLevel: Level(9), Quiet: QuietHours{Enabled: true, Start: "bad", End: "08:00"}}
	got := s.Sanitize()
	if got.DefaultMaxLevel != LevelInterrupt {
		t.Errorf("a level outside the scale became %v, want L2", got.DefaultMaxLevel)
	}
	// The user may be halfway through typing a time; the switch stays
	// as it is, and the hours simply do not hold while either end is
	// unreadable.
	if !got.Quiet.Enabled {
		t.Error("an unreadable time turned the quiet hours off, want the switch kept")
	}
	if got.Quiet.InQuietHours(quietAt(3, 0)) {
		t.Error("the hours cannot be read, want the night awake")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s := DefaultSettings()
	s.DefaultMaxLevel = LevelNotice
	s.Quiet.Start = "22:30"
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseSettings(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultMaxLevel != LevelNotice || got.Quiet.Start != "22:30" {
		t.Errorf("settings did not survive the round trip: %+v", got)
	}
}

func TestEscalationNeedsPermission(t *testing.T) {
	if !(Reminder{MaxLevel: LevelForce}).EscalatesTo() {
		t.Error("a reminder allowed L3 may grow into the full screen, want true")
	}
	if (Reminder{MaxLevel: LevelInterrupt}).EscalatesTo() {
		t.Error("a reminder capped at L2 may not take the screen, want false")
	}
}
