package domain

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Settings is what the app does for every reminder, apart from what a
// single reminder says: how far a new reminder may interrupt by default,
// and the part of the day the app keeps quiet in.
type Settings struct {
	// DefaultMaxLevel is the strongest a new reminder may interrupt by.
	// It is L2 (打断) unless the user says otherwise.
	DefaultMaxLevel Level `json:"defaultMaxLevel"`
	// Quiet is the part of the day the app holds its voice back in.
	Quiet QuietHours `json:"quiet"`
	// Pet is whether the desktop pet shows at all. A reminder that
	// reaches the user through the pet still delivers its other
	// channels; the pet itself waits, hidden, until it is wanted again.
	Pet bool `json:"pet"`
	// PetX and PetY are where the user dragged the pet, in desktop
	// screen points from the main screen's top left. Both zero means
	// the pet has never been dragged, and opens at the platform's
	// default spot.
	PetX float64 `json:"petX"`
	PetY float64 `json:"petY"`
}

// QuietHours is the part of the day the app keeps quiet in. It may cross
// midnight: 23:00 to 08:00 covers the night.
type QuietHours struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"` // "HH:MM"
	End     string `json:"end"`   // "HH:MM"
}

// DefaultSettings is what the app does before the user says otherwise:
// a new reminder may interrupt, and the night is quiet.
func DefaultSettings() Settings {
	return Settings{
		DefaultMaxLevel: LevelInterrupt,
		Quiet:           QuietHours{Enabled: true, Start: "23:00", End: "08:00"},
		Pet:             true,
	}
}

// Sanitize repairs a Settings read from somewhere that may not be the
// app itself: a level outside the scale becomes the default. A moment
// the app cannot read is left as it is — the quiet hours simply do
// not hold while either of their ends is unreadable, and the user may
// be halfway through typing one.
func (s Settings) Sanitize() Settings {
	if s.DefaultMaxLevel < LevelSilent || s.DefaultMaxLevel > LevelEscape {
		s.DefaultMaxLevel = LevelInterrupt
	}
	// A pet dragged impossibly far away — a position left over from a
	// monitor since unplugged, say — would strand it off screen.
	if s.PetX < -1000 || s.PetX > 10000 || s.PetY < -1000 || s.PetY > 10000 {
		s.PetX, s.PetY = 0, 0
	}
	return s
}

// InQuietHours says whether the moment is inside the quiet hours.
//
// The night crosses midnight, so 23:00 to 08:00 holds 23:30 and holds
// 02:00, but not 12:00. An end before the start is what makes it cross.
func (q QuietHours) InQuietHours(now time.Time) bool {
	if !q.Enabled || !validClock(q.Start) || !validClock(q.End) {
		return false
	}
	m := now.Hour()*60 + now.Minute()
	start, _ := parseClock(q.Start)
	end, _ := parseClock(q.End)
	if start == end {
		return false
	}
	if start < end {
		return m >= start && m < end
	}
	return m >= start || m < end
}

// Delivery is what the app does with one channel of a firing reminder.
type Delivery int

const (
	// Deliver sends the reminder through the channel now.
	Deliver Delivery = iota
	// Hold keeps the channel back: the quiet hours are on, the channel
	// interrupts more than silence allows, and the reminder is counted
	// for the summary the app gives when the night is over.
	Hold
)

// DeliveryFor says what to do with a reminder's channel at the moment.
//
// The actual strength of a reminder is the quieter of what its channel
// does and what the reminder is allowed: a reminder capped at L1 through
// the full-screen channel delivers at L1. Inside the quiet hours only
// what changes state without a sound comes through; everything louder
// is held for the summary.
func (s Settings) DeliveryFor(ch Channel, r Reminder, now time.Time) Delivery {
	level := ch.Level
	if r.MaxLevel < level {
		level = r.MaxLevel
	}
	if s.Quiet.InQuietHours(now) && level > LevelSilent {
		return Hold
	}
	return Deliver
}

// EscalatesTo says whether a reminder may grow louder when its card is
// not answered: only one allowed to take the screen may.
func (r Reminder) EscalatesTo() bool {
	return r.MaxLevel >= LevelForce
}

// ParseSettings reads settings from their JSON.
func ParseSettings(data []byte) (Settings, error) {
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, err
	}
	return s.Sanitize(), nil
}

// validClock says whether s is a moment of the day, "HH:MM".
func validClock(s string) bool {
	_, ok := parseClock(s)
	return ok
}

// parseClock reads "HH:MM" into the minute of the day it names.
func parseClock(s string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// ClockError says a moment of the day cannot be read.
type ClockError struct {
	Value string
}

func (e ClockError) Error() string {
	return fmt.Sprintf("时刻 %q 读不出来，请写成 HH:MM，如 23:00", e.Value)
}
