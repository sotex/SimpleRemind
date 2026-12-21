package domain

import (
	"time"
)

// nextInterval fires every step from an anchor.
//
// The anchor is the rule's first moment and the step's origin: an
// interval of two days from the 21st fires on the 21st, the 23rd, the
// 25th. The engine walks forward from the anchor rather than counting
// from the moment asked, so a rule's fire days do not shift when the
// machine was asleep.
func (r RuleSpec) nextInterval(after time.Time) (time.Time, bool) {
	if r.AnchorAt == nil || r.Interval == nil || r.Interval.N <= 0 {
		return time.Time{}, false
	}
	anchor := r.AnchorAt.In(r.Location())
	step := r.Interval.N

	// The number of steps from the anchor to just past the moment asked.
	// Months and years are not a fixed number of days, so they are
	// counted in calendar units instead.
	offset := stepsBetween(anchor, after.In(r.Location()), r.Interval.Unit, step)
	// One step before, so that a moment exactly on a step is not missed.
	if offset > 0 {
		offset--
	}

	for i := 0; i < maxStepScan; i++ {
		at := addSteps(anchor, r.Interval.Unit, step, offset+i)
		if !at.After(after) {
			continue
		}
		if !r.dayAllowed(at) {
			// A day the rule skips costs a step, not the rule.
			continue
		}
		if !r.windowAllows(at) {
			continue
		}
		if r.pastEnd(at) {
			return time.Time{}, false
		}
		return at, true
	}
	return time.Time{}, false
}

// stepsBetween is how many steps of the given size lie between two
// moments, counted from the anchor.
func stepsBetween(anchor time.Time, after time.Time, unit string, step int) int {
	if !after.After(anchor) {
		return 0
	}
	switch unit {
	case "minute":
		return int(after.Sub(anchor) / (time.Duration(step) * time.Minute))
	case "hour":
		return int(after.Sub(anchor) / (time.Duration(step) * time.Hour))
	case "day":
		days := calendarDaysBetween(anchor, after)
		return days / step
	case "week":
		days := calendarDaysBetween(anchor, after)
		return days / (step * 7)
	case "month":
		months := (after.Year()-anchor.Year())*12 + int(after.Month()) - int(anchor.Month())
		return months / step
	default:
		return 0
	}
}

// addSteps is the moment that many steps after the anchor.
//
// Days and months are added in the calendar, not by a fixed number of
// seconds, so a step keeps its time of day across a change of daylight
// saving.
//
// A month added to the 31st of a month lands on the last day of the
// next one when there is no 31st: counting a month from the 31st of
// January gives the 28th of February, not the 3rd of March.
func addSteps(anchor time.Time, unit string, step int, count int) time.Time {
	switch unit {
	case "minute":
		return anchor.Add(time.Duration(step*count) * time.Minute)
	case "hour":
		return anchor.Add(time.Duration(step*count) * time.Hour)
	case "day":
		return anchor.AddDate(0, 0, step*count)
	case "week":
		return anchor.AddDate(0, 0, step*7*count)
	case "month":
		return addMonths(anchor, step*count)
	default:
		return anchor
	}
}

// addMonths is the moment that many months after the anchor, keeping to
// the last day of the month when the day does not exist.
func addMonths(anchor time.Time, count int) time.Time {
	year := anchor.Year()
	month := int(anchor.Month()) - 1 + count
	year += month / 12
	month = month % 12
	if month < 0 {
		month += 12
		year--
	}
	day := anchor.Day()
	// The last day of the month the anchor lands in.
	last := daysInMonth(year, time.Month(month+1))
	if day > last {
		day = last
	}
	return time.Date(year, time.Month(month+1), day, anchor.Hour(), anchor.Minute(),
		anchor.Second(), anchor.Nanosecond(), anchor.Location())
}

// daysInMonth is how many days the month has.
func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()
}

// calendarDaysBetween is how many days lie between two moments, by the
// calendar rather than by the clock.
func calendarDaysBetween(from time.Time, to time.Time) int {
	f := from.Local()
	t := to.Local()
	fy, fm, fd := f.Date()
	ty, tm, td := t.Date()
	fromDay := time.Date(fy, fm, fd, 0, 0, 0, 0, f.Location())
	toDay := time.Date(ty, tm, td, 0, 0, 0, 0, t.Location())
	return int(toDay.Sub(fromDay).Hours() / 24)
}
