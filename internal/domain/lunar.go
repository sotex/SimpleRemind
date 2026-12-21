package domain

import (
	"time"

	"github.com/simpleremind/app/internal/calendar"
)

// nextLunar fires on a date of the lunar calendar, once a year.
//
// A leap month exists only in some years: 2025 has a leap sixth month,
// 2026 has none. A rule that names one is quiet in the years that have
// no such month, and says so in the preview.
func (r RuleSpec) nextLunar(after time.Time) (time.Time, bool) {
	if r.Lunar == nil || r.Lunar.Month < 1 || r.Lunar.Month > 12 || r.Lunar.Day < 1 {
		return time.Time{}, false
	}
	loc := r.Location()
	moment := after.In(loc)

	// The lunar year and the solar year do not line up: the lunar new
	// year falls in the middle of the solar year, so a lunar date in
	// January may belong to the lunar year before.
	startYear := moment.Year() - 1
	for y := startYear; y <= startYear+4; y++ {
		day, ok := calendar.LunarSolar(y, r.Lunar.Month, r.Lunar.Day, r.Lunar.Leap)
		if !ok {
			continue
		}
		at := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
		for _, minutes := range r.lunarTimes() {
			cand := at.Add(time.Duration(minutes) * time.Minute)
			if !cand.After(after) {
				continue
			}
			if !r.dayAllowed(cand) {
				continue
			}
			if !r.windowAllows(cand) {
				continue
			}
			if r.pastEnd(cand) {
				return time.Time{}, false
			}
			return cand, true
		}
	}
	return time.Time{}, false
}

// lunarTimes are the moments of the day a lunar rule fires at.
func (r RuleSpec) lunarTimes() []int {
	times := r.clockTimes()
	if len(times) == 0 {
		return []int{9 * 60}
	}
	return times
}

// LunarMissing reports whether the lunar year has no such month, which
// is why a leap-month rule is quiet in some years.
func (r RuleSpec) LunarMissing(year int) bool {
	if r.Lunar == nil {
		return false
	}
	return !calendar.LunarYearHasMonth(year, r.Lunar.Month, r.Lunar.Leap)
}
