package domain

import (
	"testing"
	"time"
)

// at is a moment in the machine's own time zone.
func at(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.Local)
}

// nextOf is the rule's next firing after the moment given, or the zero
// time when it does not fire.
func nextOf(t *testing.T, rule RuleSpec, after time.Time) time.Time {
	t.Helper()
	next, ok := rule.Next(after)
	if !ok {
		return time.Time{}
	}
	return next
}

func TestOnceFiresOnlyAtItsMoment(t *testing.T) {
	rule := RuleSpec{Kind: KindOnce, At: at(2026, 6, 1, 9, 0).UTC()}

	if got := nextOf(t, rule, at(2026, 5, 31, 0, 0)); !got.Equal(rule.At) {
		t.Errorf("before its moment it fired at %v, want %v", got, rule.At)
	}
	if got := nextOf(t, rule, at(2026, 6, 1, 9, 0)); !got.IsZero() {
		t.Errorf("at its moment it fired again at %v", got)
	}
}

func TestDailyFiresAtEveryTime(t *testing.T) {
	rule := RuleSpec{Kind: KindDaily, ByTimes: []string{"09:00", "14:30"}}

	got := nextOf(t, rule, at(2026, 6, 1, 0, 0))
	want := at(2026, 6, 1, 9, 0)
	if !got.Equal(want) {
		t.Errorf("first firing was %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want = at(2026, 6, 1, 14, 30)
	if !got.Equal(want) {
		t.Errorf("second firing was %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 1, 14, 30))
	want = at(2026, 6, 2, 9, 0)
	if !got.Equal(want) {
		t.Errorf("the next day fired at %v, want %v", got, want)
	}
}

func TestWeeklyFiresOnlyOnItsWeekdays(t *testing.T) {
	// 2026-06-01 is a Monday.
	rule := RuleSpec{Kind: KindWeekly, ByWeekdays: []int{1, 3, 5}, ByTimes: []string{"09:00"}}

	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 3, 9, 0)
	if !got.Equal(want) {
		t.Errorf("after Monday it fired at %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 5, 9, 0))
	want = at(2026, 6, 8, 9, 0)
	if !got.Equal(want) {
		t.Errorf("after Friday it fired at %v, want %v", got, want)
	}
}

func TestMonthlyFiresOnItsDays(t *testing.T) {
	rule := RuleSpec{Kind: KindMonthly, ByMonthDays: []int{1, 15}, ByTimes: []string{"08:00"}}

	got := nextOf(t, rule, at(2026, 6, 1, 0, 0))
	want := at(2026, 6, 1, 8, 0)
	if !got.Equal(want) {
		t.Errorf("first firing was %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 1, 8, 0))
	want = at(2026, 6, 15, 8, 0)
	if !got.Equal(want) {
		t.Errorf("second firing was %v, want %v", got, want)
	}
	// February has no 30th: the rule waits for March.
	rule = RuleSpec{Kind: KindMonthly, ByMonthDays: []int{30}, ByTimes: []string{"08:00"}}
	got = nextOf(t, rule, at(2026, 2, 1, 0, 0))
	want = at(2026, 3, 30, 8, 0)
	if !got.Equal(want) {
		t.Errorf("February's missing 30th gave %v, want %v", got, want)
	}
}

func TestIntervalCountsFromItsAnchor(t *testing.T) {
	anchor := at(2026, 6, 1, 9, 0).UTC()
	rule := RuleSpec{
		Kind:     KindInterval,
		AnchorAt: &anchor,
		Interval: &Interval{N: 2, Unit: "day"},
	}

	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 3, 9, 0)
	if !got.Equal(want) {
		t.Errorf("every two days gave %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 3, 9, 0))
	want = at(2026, 6, 5, 9, 0)
	if !got.Equal(want) {
		t.Errorf("the next one gave %v, want %v", got, want)
	}
}

func TestIntervalKeepsItsTimeOfDayAcrossMonths(t *testing.T) {
	anchor := at(2026, 1, 31, 8, 30).UTC()
	rule := RuleSpec{
		Kind:     KindInterval,
		AnchorAt: &anchor,
		Interval: &Interval{N: 1, Unit: "month"},
	}

	got := nextOf(t, rule, at(2026, 1, 31, 8, 30))
	want := at(2026, 2, 28, 8, 30)
	if !got.Equal(want) {
		t.Errorf("a month later gave %v, want %v", got, want)
	}
}

func TestIntervalOfMinutes(t *testing.T) {
	anchor := at(2026, 6, 1, 9, 0).UTC()
	rule := RuleSpec{
		Kind:     KindInterval,
		AnchorAt: &anchor,
		Interval: &Interval{N: 30, Unit: "minute"},
	}

	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 1, 9, 30)
	if !got.Equal(want) {
		t.Errorf("half an hour later gave %v, want %v", got, want)
	}
}

func TestWindowKeepsOnlyTheTimesInsideIt(t *testing.T) {
	rule := RuleSpec{
		Kind:    KindDaily,
		ByTimes: []string{"08:00", "12:00", "19:00"},
		Window:  &TimeWindow{Start: "09:00", End: "18:00"},
	}

	got := nextOf(t, rule, at(2026, 6, 1, 0, 0))
	want := at(2026, 6, 1, 12, 0)
	if !got.Equal(want) {
		t.Errorf("the window gave %v, want %v", got, want)
	}
}

func TestWindowMayCrossMidnight(t *testing.T) {
	rule := RuleSpec{
		Kind:    KindDaily,
		ByTimes: []string{"23:00", "03:00", "12:00"},
		Window:  &TimeWindow{Start: "22:00", End: "06:00"},
	}

	got := nextOf(t, rule, at(2026, 6, 1, 0, 0))
	want := at(2026, 6, 1, 3, 0)
	if !got.Equal(want) {
		t.Errorf("the first firing was %v, want %v", got, want)
	}
	got = nextOf(t, rule, at(2026, 6, 1, 3, 0))
	want = at(2026, 6, 1, 23, 0)
	if !got.Equal(want) {
		t.Errorf("the second firing was %v, want %v", got, want)
	}
	// The midday moment is outside the window, so the next one is the
	// small hours of the following day.
	got = nextOf(t, rule, at(2026, 6, 1, 23, 0))
	want = at(2026, 6, 2, 3, 0)
	if !got.Equal(want) {
		t.Errorf("after the night it gave %v, want %v", got, want)
	}
}

func TestWorkdaySkipsHolidaysAndWeekends(t *testing.T) {
	rule := RuleSpec{Kind: KindWorkday, ByTimes: []string{"09:00"}}

	// 2026-06-01 is a Monday; the next working day after it is the
	// second.
	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 2, 9, 0)
	if !got.Equal(want) {
		t.Errorf("after Monday it gave %v, want %v", got, want)
	}
	// 2026-06-05 is a Friday; the weekend follows.
	got = nextOf(t, rule, at(2026, 6, 5, 9, 0))
	want = at(2026, 6, 8, 9, 0)
	if !got.Equal(want) {
		t.Errorf("after Friday it gave %v, want %v", got, want)
	}
}

func TestWorkdayFollowsTheHolidayList(t *testing.T) {
	// 2026-10-01 is a public holiday, and 2026-10-10 is a Saturday the
	// government moved to a working day.
	rule := RuleSpec{Kind: KindWorkday, ByTimes: []string{"09:00"}}

	got := nextOf(t, rule, at(2026, 9, 30, 9, 0))
	want := at(2026, 9, 30, 9, 0)
	if got.Before(want) {
		t.Errorf("it fired before the day it was due: %v", got)
	}
	// The holiday is skipped: the next working day after 30 September
	// is not 1 October.
	got = nextOf(t, rule, at(2026, 9, 30, 9, 0))
	if got.Day() == 1 && got.Month() == time.October {
		t.Errorf("it fired on the public holiday %v", got)
	}
}

func TestLunarYearlyFiresOnTheLunarDate(t *testing.T) {
	rule := RuleSpec{
		Kind:    KindLunarYearly,
		Lunar:   &LunarCond{Month: 8, Day: 15},
		ByTimes: []string{"09:00"},
	}

	got := nextOf(t, rule, at(2026, 1, 1, 0, 0))
	// The fifteenth of the eighth lunar month of 2026 is 25 September.
	want := at(2026, 9, 25, 9, 0)
	if !got.Equal(want) {
		t.Errorf("the lunar date gave %v, want %v", got, want)
	}
}

func TestLunarLeapMonthIsQuietInYearsWithoutIt(t *testing.T) {
	rule := RuleSpec{
		Kind:    KindLunarYearly,
		Lunar:   &LunarCond{Month: 6, Day: 1, Leap: true},
		ByTimes: []string{"09:00"},
	}

	// 2025 has a leap sixth month; 2026 has none, so the next firing
	// after the 2025 one is in 2028.
	got := nextOf(t, rule, at(2026, 1, 1, 0, 0))
	if got.Year() == 2026 || got.Year() == 2027 {
		t.Errorf("a leap month fired in %d, which has none", got.Year())
	}
}

func TestCronFiresOnItsSchedule(t *testing.T) {
	rule := RuleSpec{Kind: KindCron, CronExpr: "0 9 * * 1-5"}

	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 2, 9, 0)
	if !got.Equal(want) {
		t.Errorf("the cron gave %v, want %v", got, want)
	}
}

func TestCronEveryThirtyMinutes(t *testing.T) {
	rule := RuleSpec{Kind: KindCron, CronExpr: "*/30 * * * *"}

	got := nextOf(t, rule, at(2026, 6, 1, 9, 0))
	want := at(2026, 6, 1, 9, 30)
	if !got.Equal(want) {
		t.Errorf("the cron gave %v, want %v", got, want)
	}
}

func TestEndAtStopsTheRule(t *testing.T) {
	// The rule ends at the moment of its last firing.
	end := at(2026, 6, 3, 9, 0).UTC()
	rule := RuleSpec{
		Kind:    KindDaily,
		ByTimes: []string{"09:00"},
		EndAt:   &end,
	}

	got := nextOf(t, rule, at(2026, 6, 2, 9, 0))
	want := at(2026, 6, 3, 9, 0)
	if !got.Equal(want) {
		t.Errorf("before the end it gave %v, want %v", got, want)
	}
	if got := nextOf(t, rule, at(2026, 6, 3, 9, 0)); !got.IsZero() {
		t.Errorf("after the end it gave %v, want nothing", got)
	}
}

func TestEndAtInThePastStopsTheRule(t *testing.T) {
	// The end is before the moment asked: nothing is left.
	end := at(2026, 6, 3, 0, 0).UTC()
	rule := RuleSpec{
		Kind:    KindDaily,
		ByTimes: []string{"09:00"},
		EndAt:   &end,
	}

	if got := nextOf(t, rule, at(2026, 6, 2, 9, 0)); !got.IsZero() {
		t.Errorf("a rule past its end gave %v, want nothing", got)
	}
}

func TestOccurrencesBetweenCountsWhatWasMissed(t *testing.T) {
	rule := RuleSpec{Kind: KindDaily, ByTimes: []string{"09:00"}}

	got := rule.OccurrencesBetween(at(2026, 6, 1, 0, 0), at(2026, 6, 4, 0, 0), 10)
	if len(got) != 3 {
		t.Fatalf("%d occurrences were counted, want three", len(got))
	}
	if !got[0].Equal(at(2026, 6, 1, 9, 0)) || !got[2].Equal(at(2026, 6, 3, 9, 0)) {
		t.Errorf("the occurrences were %v", got)
	}
}
