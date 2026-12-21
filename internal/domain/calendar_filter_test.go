package domain

import (
	"testing"
	"time"

	"github.com/simpleremind/app/internal/calendar"
)

func onDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 9, 0, 0, 0, time.Local)
}

// The rule engine asks a filter about a day without going through a
// whole Next scan: that keeps these tests about the semantics alone.
func filterSays(t *testing.T, f CalendarFilter, day time.Time) bool {
	t.Helper()
	return (RuleSpec{}).filterMatches(f, day)
}

func TestAWorkdayMatchKnowsHolidaysAndMakeupDays(t *testing.T) {
	// 2026-01-02 is New Year's Day, a Monday off. 2026-01-04 is a
	// Sunday the government moved to a working day.
	if !filterSays(t, CalendarFilter{Mode: "include", Kind: "workday", Match: "workday"}, onDay(2026, 1, 5)) {
		t.Error("an ordinary Monday is not a workday, want workday")
	}
	if filterSays(t, CalendarFilter{Mode: "include", Kind: "workday", Match: "workday"}, onDay(2026, 1, 2)) {
		t.Error("a holiday is a workday, want rest")
	}
	if !filterSays(t, CalendarFilter{Mode: "include", Kind: "workday", Match: "restday"}, onDay(2026, 1, 2)) {
		t.Error("a holiday is not a rest day, want rest")
	}
	if filterSays(t, CalendarFilter{Mode: "include", Kind: "workday", Match: "restday"}, onDay(2026, 1, 4)) {
		t.Error("a makeup-work Sunday is a rest day, want work")
	}
}

func TestHolidayAndMakeupMatchesNeedAnOfficialName(t *testing.T) {
	holiday := CalendarFilter{Mode: "include", Kind: "workday", Match: "holiday"}
	makeup := CalendarFilter{Mode: "include", Kind: "workday", Match: "makeupWorkday"}
	if !filterSays(t, holiday, onDay(2026, 1, 2)) {
		t.Error("New Year's Day is not a holiday, want holiday")
	}
	if !filterSays(t, makeup, onDay(2026, 1, 4)) {
		t.Error("the moved Sunday is not a makeup workday, want makeup")
	}
	if filterSays(t, makeup, onDay(2026, 1, 5)) {
		t.Error("a normal Monday is a makeup workday, want not")
	}
	// A plain weekend is a rest day but not an official holiday.
	if filterSays(t, holiday, onDay(2026, 1, 11)) {
		t.Error("an ordinary Sunday is an official holiday, want not")
	}
}

func TestWeekendAndWeekdayIgnoreHolidays(t *testing.T) {
	weekend := CalendarFilter{Mode: "include", Kind: "gregorian", Match: "weekend"}
	weekday := CalendarFilter{Mode: "include", Kind: "gregorian", Match: "weekday"}
	// 1/2 is a Monday but a holiday; the natural week still calls it
	// a weekday. 1/4 is a Sunday but a workday; still a weekend.
	if !filterSays(t, weekday, onDay(2026, 1, 2)) {
		t.Error("a holiday Monday is not a natural weekday, want weekday")
	}
	if !filterSays(t, weekend, onDay(2026, 1, 4)) {
		t.Error("a makeup-work Sunday is not a natural weekend, want weekend")
	}
	if filterSays(t, weekend, onDay(2026, 1, 5)) {
		t.Error("Monday is a weekend, want not")
	}
}

func TestALunarDateMatchComparesMonthDayAndLeap(t *testing.T) {
	// Mid-Autumn 2026 falls on 2026-09-25, lunar 8/15.
	midAutumn := onDay(2026, 9, 25)
	f := CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate",
		Lunar: &LunarCond{Month: 8, Day: 15}}
	if !filterSays(t, f, midAutumn) {
		t.Error("Mid-Autumn is not lunar 8/15, want a match")
	}
	if filterSays(t, f, onDay(2026, 9, 26)) {
		t.Error("the day after Mid-Autumn is lunar 8/15, want not")
	}
	wrongDay := CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate",
		Lunar: &LunarCond{Month: 8, Day: 16}}
	if filterSays(t, wrongDay, midAutumn) {
		t.Error("lunar 8/16 matched 8/15, want not")
	}
	// 2025 has a leap sixth month; asking for the ordinary sixth
	// month must not match a day in the leap one.
	leap := CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate",
		Lunar: &LunarCond{Month: 6, Day: 1, Leap: true}}
	plain := CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate",
		Lunar: &LunarCond{Month: 6, Day: 1}}
	leapDay, ok := calendar.LunarSolar(2025, 6, 1, true)
	if !ok {
		t.Fatal("2025 has no leap sixth month, cannot test")
	}
	if !filterSays(t, leap, leapDay) {
		t.Error("a leap month day did not match the leap filter, want a match")
	}
	if filterSays(t, plain, leapDay) {
		t.Error("a leap month day matched the ordinary month, want not")
	}
}

func TestAnExactDateMatchReadsTheRuleAndTheCalendar(t *testing.T) {
	rule := CalendarFilter{Mode: "include", Kind: "custom", Match: "exactDate",
		Dates: []string{"2026-01-04"}}
	if !filterSays(t, rule, onDay(2026, 1, 4)) {
		t.Error("a date carried in the rule did not match, want a match")
	}
	if filterSays(t, rule, onDay(2026, 1, 5)) {
		t.Error("an unlisted date matched, want not")
	}

	id := "test-d filter"
	calendar.RegisterCustom(id, map[string]calendar.CustomDay{
		"2026-01-09": {Name: "动火"},
	})
	defer calendar.ForgetCustom(id)
	fromCalendar := CalendarFilter{Mode: "include", Kind: "custom", Match: "exactDate", ID: id}
	if !filterSays(t, fromCalendar, onDay(2026, 1, 9)) {
		t.Error("a date in the custom calendar did not match, want a match")
	}
	if filterSays(t, fromCalendar, onDay(2026, 1, 10)) {
		t.Error("an unmarked date matched a custom calendar, want not")
	}
}

func TestIncludesAreOrAndExcludesAreAnd(t *testing.T) {
	// A Thursday that is neither workday calendar's rest day nor
	// Mid-Autumn: the include is satisfied by the lunar date on 9/25.
	r := RuleSpec{Kind: KindDaily, ByTimes: []string{"09:00"}, CalendarFilters: []CalendarFilter{
		{Mode: "include", Kind: "workday", Match: "workday"},
		{Mode: "include", Kind: "lunar", Match: "lunarDate", Lunar: &LunarCond{Month: 8, Day: 15}},
	}}
	if !r.dayAllowed(onDay(2026, 1, 5)) {
		t.Error("a working day failed an OR of workday and Mid-Autumn, want pass")
	}
	if !r.dayAllowed(onDay(2026, 9, 25)) {
		t.Error("Mid-Autumn failed an OR with workday, want pass")
	}
	if r.dayAllowed(onDay(2026, 1, 2)) {
		t.Error("a holiday passed an OR of workday and Mid-Autumn, want drop")
	}

	r.CalendarFilters = append(r.CalendarFilters,
		CalendarFilter{Mode: "exclude", Kind: "custom", Match: "exactDate", Dates: []string{"2026-01-05"}},
		CalendarFilter{Mode: "exclude", Kind: "gregorian", Match: "weekend"},
	)
	if r.dayAllowed(onDay(2026, 1, 5)) {
		t.Error("an excluded date passed, want drop")
	}
}

func TestAFilterWithoutAMatchKeepsItsOldMeaning(t *testing.T) {
	// Rules written before Match existed used Kind alone.
	if !filterSays(t, CalendarFilter{Mode: "include", Kind: "workday"}, onDay(2026, 1, 5)) {
		t.Error("a workday filter without a match lost its meaning, want workday")
	}
	if filterSays(t, CalendarFilter{Mode: "include", Kind: "workday"}, onDay(2026, 1, 2)) {
		t.Error("a holiday passed a workday filter without a match, want drop")
	}
	if !filterSays(t, CalendarFilter{Mode: "include", Kind: "gregorian"}, onDay(2026, 1, 5)) {
		t.Error("a gregorian filter without a match lost its meaning, want weekday")
	}
}

func TestAnEmptyFilterDoesNotDropEveryDay(t *testing.T) {
	r := RuleSpec{Kind: KindDaily, CalendarFilters: []CalendarFilter{{}}}
	if !r.dayAllowed(onDay(2026, 1, 5)) {
		t.Error("a half-written filter dropped a day, want pass")
	}
	if (CalendarFilter{}).Matches() {
		t.Error("an empty filter says it matches, want not")
	}
}

func TestFilterLabelsExplainTheChip(t *testing.T) {
	checks := []struct {
		filter CalendarFilter
		want   string
	}{
		{CalendarFilter{Mode: "include", Kind: "workday"}, "仅工作日"},
		{CalendarFilter{Mode: "exclude", Kind: "workday", Match: "holiday"}, "跳过节假日"},
		{CalendarFilter{Mode: "include", Kind: "gregorian", Match: "weekend"}, "仅周末"},
		{CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate", Lunar: &LunarCond{Month: 8, Day: 15}}, "农历八月十五"},
	}
	for _, check := range checks {
		if got := check.filter.Label(); got != check.want {
			t.Errorf("the label is %q, want %q", got, check.want)
		}
	}
}
