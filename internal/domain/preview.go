package domain

import (
	"fmt"
	"time"

	"github.com/simpleremind/app/internal/calendar"
)

// PreviewItem is one of the times a rule will fire.
type PreviewItem struct {
	// At is the moment it fires.
	At time.Time
	// DayNote is what the calendar says of the day: "工作日",
	// "国庆节", "春节（调休上班）".
	DayNote string
	// Lunar is the lunar date of the day.
	Lunar string
	// CalendarNotes are the marks the user's calendars put on the
	// day, "收垃圾" and the like.
	CalendarNotes []string
	// IsWeekend says the day is a Saturday or a Sunday.
	IsWeekend bool
	// Warnings are things to notice about this firing.
	Warnings []string
}

// Preview is what a rule will do: the times ahead, how many there are,
// and what to notice about them.
type Preview struct {
	// Items are the next firings, soonest first.
	Items []PreviewItem
	// Today is how many times the rule fires today.
	Today int
	// ThisWeek is how many times it fires this week.
	ThisWeek int
	// ThisMonth is how many times it fires this month.
	ThisMonth int
	// Warnings are things to notice about the rule as a whole.
	Warnings []string
	// Cron is the cron expression the rule stands for, when there is
	// one.
	Cron string
}

// Preview is what the rule will do after the moment given.
//
// The preview and the scheduler ask the rule the same question, so the
// times shown here are the times that will actually fire.
func (r RuleSpec) Preview(now time.Time, count int) Preview {
	if count <= 0 {
		count = 10
	}
	p := Preview{}
	if expr, ok := r.ToCron(); ok {
		p.Cron = expr
	}

	// The next firings come from the rule itself, so they cannot
	// disagree with what the scheduler waits for.
	cursor := now
	for i := 0; i < count; i++ {
		at, ok := r.Next(cursor)
		if !ok {
			break
		}
		p.Items = append(p.Items, r.item(at))
		cursor = at
	}

	// The counts look further ahead than the list, so that a rule that
	// fires every half hour is not counted as firing twice a day.
	horizon := now.AddDate(0, 1, 0)
	cursor = now
	for i := 0; i < 2000; i++ {
		at, ok := r.Next(cursor)
		if !ok || at.After(horizon) {
			break
		}
		cursor = at
		local := at.Local()
		if isSameDay(local, now) {
			p.Today++
		}
		if inSameWeek(local, now) {
			p.ThisWeek++
		}
		if inSameMonth(local, now) {
			p.ThisMonth++
		}
	}

	p.Warnings = r.warnings(now, p.Items)
	return p
}

// item is what the rule says about one of its firings.
func (r RuleSpec) item(at time.Time) PreviewItem {
	local := at.Local()
	info := calendar.Workday(local)
	lunar := calendar.LunarOf(local)
	item := PreviewItem{
		At:        at,
		DayNote:   calendar.Describe(local),
		Lunar:     lunar.Describe(),
		IsWeekend: local.Weekday() == time.Saturday || local.Weekday() == time.Sunday,
	}
	// A custom calendar marks a day by name. The preview says so,
	// because the user should see why a rule fired on that day.
	for _, f := range r.CalendarFilters {
		if f.Mode != "include" || f.ID == "" {
			continue
		}
		if mark, ok := calendar.CustomOf(f.ID, local); ok && mark.Name != "" {
			item.CalendarNotes = append(item.CalendarNotes, mark.Name)
		}
	}
	hour := local.Hour()
	switch {
	case hour >= 23 || hour < 5:
		item.Warnings = append(item.Warnings, "深夜时段")
	case hour == 12:
		item.Warnings = append(item.Warnings, "午休时段")
	}
	if item.IsWeekend && r.Kind != KindWorkday {
		item.Warnings = append(item.Warnings, "落在周末")
	}
	if info.HasData && info.Name != "" && info.IsWorkday && local.Weekday() == time.Sunday {
		item.Warnings = append(item.Warnings, "调休上班日")
	}
	return item
}

// warnings are the things to notice about the rule as a whole.
func (r RuleSpec) warnings(now time.Time, items []PreviewItem) []string {
	var out []string
	if len(items) == 0 {
		out = append(out, "这条规则不会触发")
		return out
	}
	if r.Kind == KindLunarYearly && r.Lunar != nil && r.Lunar.Leap {
		year := now.Year()
		missing := []int{}
		for y := year; y <= year+3; y++ {
			if r.LunarMissing(y) {
				missing = append(missing, y)
			}
		}
		if len(missing) > 0 {
			out = append(out, fmt.Sprintf("农历闰%d月只在部分年份存在，%v 年没有", r.Lunar.Month, missing))
		}
	}
	if r.Kind == KindWorkday {
		out = append(out, "工作日按法定节假日与调休判定，不只是周一到周五")
	}
	if r.Count > 0 {
		out = append(out, fmt.Sprintf("最多触发 %d 次", r.Count))
	}
	return out
}

// isSameDay says whether two moments fall on the same day.
func isSameDay(a time.Time, b time.Time) bool {
	a, b = a.Local(), b.Local()
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// inSameWeek says whether two moments fall in the same week, weeks
// starting on Monday.
func inSameWeek(a time.Time, b time.Time) bool {
	a, b = a.Local(), b.Local()
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	weekA := startOfWeek(time.Date(ay, am, ad, 0, 0, 0, 0, a.Location()))
	weekB := startOfWeek(time.Date(by, bm, bd, 0, 0, 0, 0, b.Location()))
	return weekA.Equal(weekB)
}

// startOfWeek is the Monday of the week the moment falls in.
func startOfWeek(t time.Time) time.Time {
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return t.AddDate(0, 0, -(weekday - 1))
}

// inSameMonth says whether two moments fall in the same month.
func inSameMonth(a time.Time, b time.Time) bool {
	a, b = a.Local(), b.Local()
	return a.Year() == b.Year() && a.Month() == b.Month()
}
