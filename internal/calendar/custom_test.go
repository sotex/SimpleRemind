package calendar

import (
	"testing"
	"time"
)

func TestACustomCalendarAnswersForItsMarkedDays(t *testing.T) {
	id := "test-m marked"
	RegisterCustom(id, map[string]CustomDay{
		"2026-01-04": {DayType: "event", Name: "收垃圾"},
	})
	defer ForgetCustom(id)

	got, ok := CustomOf(id, time.Date(2026, 1, 4, 20, 0, 0, 0, time.Local))
	if !ok {
		t.Fatal("a marked day says nothing, want the mark")
	}
	if got.Name != "收垃圾" {
		t.Errorf("the mark is %q, want 收垃圾", got.Name)
	}
	if _, ok := CustomOf(id, time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local)); ok {
		t.Error("an unmarked day says something, want nothing")
	}
	// The time of day does not matter: a calendar marks days.
	if _, ok := CustomOf(id, time.Date(2026, 1, 4, 0, 0, 0, 0, time.Local)); !ok {
		t.Error("midnight does not match a marked day, want a match")
	}
}

func TestRegisteringACalendarAgainReplacesIt(t *testing.T) {
	id := "test-m replaces"
	RegisterCustom(id, map[string]CustomDay{"2026-01-04": {Name: "old"}})
	RegisterCustom(id, map[string]CustomDay{"2026-01-05": {Name: "new"}})
	defer ForgetCustom(id)

	if _, ok := CustomOf(id, time.Date(2026, 1, 4, 0, 0, 0, 0, time.Local)); ok {
		t.Error("the old mark survived a re-registration, want it gone")
	}
	if got, ok := CustomOf(id, time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local)); !ok || got.Name != "new" {
		t.Errorf("the new mark is %v, want new", got)
	}
}

func TestAnEmptyCalendarIsForgotten(t *testing.T) {
	id := "test-m empty"
	RegisterCustom(id, map[string]CustomDay{"2026-01-04": {Name: "one"}})
	if len(CustomIDs()) == 0 {
		t.Fatal("no calendar is registered, want one")
	}
	RegisterCustom(id, nil)
	for _, listed := range CustomIDs() {
		if listed == id {
			t.Fatal("an empty calendar is still registered, want it gone")
		}
	}
	if _, ok := CustomOf(id, time.Date(2026, 1, 4, 0, 0, 0, 0, time.Local)); ok {
		t.Error("a forgotten calendar still answers, want nothing")
	}
}

func TestAnUnknownCalendarSaysNothing(t *testing.T) {
	if _, ok := CustomOf("test-m never", time.Date(2026, 1, 4, 0, 0, 0, 0, time.Local)); ok {
		t.Error("a calendar that was never registered answers, want nothing")
	}
	if _, ok := CustomOf("", time.Date(2026, 1, 4, 0, 0, 0, 0, time.Local)); ok {
		t.Error("an empty id answers, want nothing")
	}
}
