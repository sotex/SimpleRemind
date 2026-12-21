package calendar

import (
	"sort"
	"sync"
	"time"
)

// CustomDay is one date in a calendar the user made.
//
// A custom calendar is a set of marked days: a birthday, a garbage day,
// a trip. The app keeps it in the single data file and registers it here
// so the rule engine can ask about it without knowing anything about
// the store.
type CustomDay struct {
	// DayType is what kind of mark it is: event, holiday, or custom.
	DayType string
	// Name is what the day is called, "收垃圾".
	Name string
	// Note is the user's own note for the day.
	Note string
}

// customMu guards the registered calendars. The app registers on load
// and on edit, and the rule engine reads on every preview, so both
// sides may be running at once.
var customMu sync.RWMutex

// customDays maps a calendar id to its marked days, by "2006-01-02".
var customDays = map[string]map[string]CustomDay{}

// RegisterCustom puts a calendar's days in, replacing any earlier set.
// Calling it with no days forgets the calendar.
func RegisterCustom(id string, days map[string]CustomDay) {
	customMu.Lock()
	defer customMu.Unlock()
	if len(days) == 0 {
		delete(customDays, id)
		return
	}
	copy := make(map[string]CustomDay, len(days))
	for key, day := range days {
		copy[key] = day
	}
	customDays[id] = copy
}

// ForgetCustom takes a calendar out of the engine.
func ForgetCustom(id string) { RegisterCustom(id, nil) }

// CustomOf is what a user's calendar says of a day, if anything.
func CustomOf(id string, day time.Time) (CustomDay, bool) {
	if id == "" {
		return CustomDay{}, false
	}
	customMu.RLock()
	defer customMu.RUnlock()
	calendar, ok := customDays[id]
	if !ok {
		return CustomDay{}, false
	}
	entry, ok := calendar[day.Local().Format("2006-01-02")]
	return entry, ok
}

// CustomIDs are the ids of the calendars currently registered, sorted.
func CustomIDs() []string {
	customMu.RLock()
	defer customMu.RUnlock()
	ids := make([]string, 0, len(customDays))
	for id := range customDays {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
