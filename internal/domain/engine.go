package domain

import (
	"sort"
	"strings"
	"time"

	"github.com/simpleremind/app/internal/calendar"
)

// The limits on how far the engine looks. They keep a rule that can
// never fire — "every 31st of February" — from searching forever.
const (
	// maxDayScan is how many days the engine looks at for a rule that
	// fires on certain days of the year.
	maxDayScan = 800
	// maxStepScan is how many steps the engine takes for an interval
	// rule before it gives up.
	maxStepScan = 200000
)

// IsRepeating says whether the rule fires more than once.
//
// A one-time rule is done when it has fired; a repeating one comes back.
func (r RuleSpec) IsRepeating() bool {
	switch r.Kind {
	case KindOnce:
		return false
	case KindCron, KindRRule:
		return true
	default:
		return true
	}
}

// Location is the time zone the rule is written in.
//
// Every moment a rule names is a wall-clock moment in this zone: "every
// day at nine" means nine in the morning wherever the machine is, and
// nine in the morning still after a change of zone.
func (r RuleSpec) Location() *time.Location {
	if r.Timezone == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(r.Timezone)
	if err != nil {
		return time.Local
	}
	return loc
}

// Next is when the rule fires after the given moment, and whether it
// fires at all.
//
// Every kind answers it the same way, so what the preview shows and what
// the scheduler waits for cannot disagree.
func (r RuleSpec) Next(after time.Time) (time.Time, bool) {
	switch r.Kind {
	case KindOnce:
		if r.At.IsZero() || !r.At.After(after) {
			return time.Time{}, false
		}
		return r.At, true
	case KindCron:
		return r.nextCron(after)
	case KindRRule:
		return r.nextRRule(after)
	case KindLunarYearly:
		return r.nextLunar(after)
	case KindInterval:
		return r.nextInterval(after)
	case KindDaily, KindWeekly, KindMonthly, KindWorkday:
		return r.nextByDay(after)
	default:
		return time.Time{}, false
	}
}

// OccurrencesBetween are the moments the rule fires between two moments,
// soonest first, up to a limit.
//
// It is how the app counts what it missed while the machine was asleep.
func (r RuleSpec) OccurrencesBetween(from time.Time, to time.Time, limit int) []time.Time {
	if limit <= 0 {
		return nil
	}
	var out []time.Time
	cursor := from
	for i := 0; i < limit; i++ {
		next, ok := r.Next(cursor)
		if !ok || next.After(to) {
			break
		}
		out = append(out, next)
		cursor = next
	}
	return out
}

// nextByDay fires on certain days of the year, at certain times of the
// day. It is the engine behind the daily, weekly, monthly and working
// day kinds, which differ only in which days they accept.
func (r RuleSpec) nextByDay(after time.Time) (time.Time, bool) {
	loc := r.Location()
	moment := after.In(loc)
	day := time.Date(moment.Year(), moment.Month(), moment.Day(), 0, 0, 0, 0, loc)

	times := r.clockTimes()
	if len(times) == 0 {
		times = []int{9 * 60}
	}

	for i := 0; i < maxDayScan; i++ {
		d := day.AddDate(0, 0, i)
		if !r.dayAllowed(d) {
			continue
		}
		for _, minutes := range times {
			cand := time.Date(d.Year(), d.Month(), d.Day(), minutes/60, minutes%60, 0, 0, loc)
			if !cand.After(after) {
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

// dayAllowed says whether the rule may fire on that day.
func (r RuleSpec) dayAllowed(day time.Time) bool {
	local := day.Local()

	if len(r.ByWeekdays) > 0 && !hasInt(r.ByWeekdays, isoWeekday(local)) {
		return false
	}
	if len(r.ByMonthDays) > 0 && !hasInt(r.ByMonthDays, local.Day()) {
		return false
	}
	if len(r.ByMonths) > 0 && !hasInt(r.ByMonths, int(local.Month())) {
		return false
	}
	if r.Kind == KindWorkday && !calendar.IsWorkday(local) {
		return false
	}

	// An include filter keeps the days a calendar names: the day must
	// match at least one of them. An exclude filter drops the days it
	// names.
	var included, matched bool
	for _, f := range r.CalendarFilters {
		if f.Mode != "include" || !f.Matches() {
			continue
		}
		included = true
		if r.filterMatches(f, local) {
			matched = true
			break
		}
	}
	if included && !matched {
		return false
	}
	for _, f := range r.CalendarFilters {
		if f.Mode == "exclude" && f.Matches() && r.filterMatches(f, local) {
			return false
		}
	}
	return true
}

// filterMatches says whether a day satisfies one calendar filter.
//
// The match says the question, not the calendar: "restday" asks the
// workday calendar, "weekend" asks the plain week, "lunarDate" asks
// the lunar calendar, and "exactDate" asks a calendar the user made
// (or a set of dates carried in the rule itself).
func (r RuleSpec) filterMatches(f CalendarFilter, day time.Time) bool {
	match := f.Match
	if match == "" {
		match = defaultMatch(f.Kind)
	}
	switch match {
	case "workday":
		return calendar.IsWorkday(day)
	case "restday":
		return !calendar.IsWorkday(day)
	case "holiday":
		// A named day off: a bare weekend is not a holiday.
		info := calendar.Workday(day)
		return info.HasData && info.Name != "" && !info.IsWorkday
	case "makeupWorkday":
		// A rest day the government moved to a working day.
		info := calendar.Workday(day)
		return info.Name != "" && info.IsWorkday
	case "weekend":
		weekday := day.Local().Weekday()
		return weekday == time.Saturday || weekday == time.Sunday
	case "weekday":
		weekday := day.Local().Weekday()
		return weekday != time.Saturday && weekday != time.Sunday
	case "lunarDate":
		lunar := calendar.LunarOf(day)
		if lunar.Month == 0 {
			return false
		}
		if f.Lunar == nil {
			return true
		}
		return lunar.Month == f.Lunar.Month && lunar.Day == f.Lunar.Day && lunar.Leap == f.Lunar.Leap
	case "exactDate":
		key := day.Local().Format("2006-01-02")
		if f.ID != "" {
			if _, ok := calendar.CustomOf(f.ID, day); ok {
				return true
			}
		}
		return hasString(f.Dates, key)
	default:
		return false
	}
}

// hasString says whether a list holds a string.
func hasString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// windowAllows says whether a moment falls in the rule's window.
//
// The window is a part of the day, from a start to an end. It may cross
// midnight, so a window from 22:00 to 06:00 holds the small hours.
func (r RuleSpec) windowAllows(at time.Time) bool {
	if r.Window == nil {
		return true
	}
	start, okStart := clockMinutes(r.Window.Start)
	end, okEnd := clockMinutes(r.Window.End)
	if !okStart || !okEnd {
		return true
	}
	local := at.Local()
	minutes := local.Hour()*60 + local.Minute()
	if start <= end {
		return minutes >= start && minutes <= end
	}
	return minutes >= start || minutes <= end
}

// pastEnd says whether a moment is past the rule's end.
func (r RuleSpec) pastEnd(at time.Time) bool {
	return r.EndAt != nil && at.After(*r.EndAt)
}

// clockTimes are the rule's moments of the day, in minutes after
// midnight, sorted.
func (r RuleSpec) clockTimes() []int {
	var out []int
	seen := map[int]bool{}
	for _, text := range r.ByTimes {
		minutes, ok := clockMinutes(text)
		if !ok || seen[minutes] {
			continue
		}
		seen[minutes] = true
		out = append(out, minutes)
	}
	sort.Ints(out)
	return out
}

// clockMinutes is a "HH:MM" as minutes after midnight.
func clockMinutes(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	parts := strings.Split(text, ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, minute := 0, 0
	for i, part := range parts {
		value := 0
		if part == "" {
			return 0, false
		}
		for _, c := range part {
			if c < '0' || c > '9' {
				return 0, false
			}
			value = value*10 + int(c-'0')
		}
		if i == 0 {
			hour = value
		} else {
			minute = value
		}
	}
	if hour > 23 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

// isoWeekday is the day of the week as 1 for Monday to 7 for Sunday.
func isoWeekday(day time.Time) int {
	w := int(day.Weekday())
	if w == 0 {
		return 7
	}
	return w
}

// hasInt says whether the list holds the number.
func hasInt(list []int, want int) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
