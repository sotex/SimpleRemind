package nlp

import (
	"testing"
	"time"

	"github.com/simpleremind/app/internal/domain"
)

// fixedNow is a Wednesday noon. Tests parse against it, so "明天"
// and "下一个工作日" are predictable.
func fixedNow() time.Time {
	return time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
}

func first(t *testing.T, text string) domain.RuleSpec {
	t.Helper()
	result := Parse(text, fixedNow())
	if len(result.Candidates) == 0 {
		t.Fatalf("Parse(%q) found no rule: %s", text, result.Note)
	}
	return result.Candidates[0].Rule
}

func TestNumber(t *testing.T) {
	cases := []struct {
		text string
		want int
		ok   bool
	}{
		{"15", 15, true}, {"十五", 15, true}, {"二十", 20, true},
		{"二十三", 23, true}, {"十", 10, true}, {"二", 2, true},
		{"半", 0, false}, {"", 0, false},
	}
	for _, c := range cases {
		got, ok := number(c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("number(%q) = %d,%v; want %d,%v", c.text, got, ok, c.want, c.ok)
		}
	}
	if got, ok := minuteWord("半"); got != 30 || !ok {
		t.Errorf("minuteWord(半) = %d,%v; want 30,true", got, ok)
	}
	if got, ok := lunarMonthWord("正"); got != 1 || !ok {
		t.Errorf("lunarMonthWord(正) = %d,%v; want 1,true", got, ok)
	}
}

func TestIntervals(t *testing.T) {
	cases := []struct {
		text string
		n    int
		unit string
	}{
		{"每 30 分钟提醒喝水", 30, "minute"},
		{"每隔两天收垃圾", 2, "day"},
		{"每半小时", 30, "minute"},
		{"每小时", 1, "hour"},
		{"每分钟", 1, "minute"},
		{"每周更新一次", 1, "week"},
	}
	for _, c := range cases {
		r := first(t, c.text)
		if r.Kind != domain.KindInterval || r.Interval == nil {
			t.Errorf("%q: kind=%s interval=%v; want interval", c.text, r.Kind, r.Interval)
			continue
		}
		if r.Interval.N != c.n || r.Interval.Unit != c.unit {
			t.Errorf("%q: interval=%+v; want %d %s", c.text, *r.Interval, c.n, c.unit)
		}
		if r.AnchorAt == nil {
			t.Errorf("%q: interval has no anchor", c.text)
		}
	}
}

func TestWorkdayWindow(t *testing.T) {
	r := first(t, "工作日 9:00-18:00 每30分钟")
	if r.Kind != domain.KindInterval || r.Interval.N != 30 || r.Interval.Unit != "minute" {
		t.Fatalf("workday window: %+v", r)
	}
	if r.Window == nil || r.Window.Start != "09:00" || r.Window.End != "18:00" {
		t.Errorf("workday window: window=%+v", r.Window)
	}
	if len(r.CalendarFilters) != 1 || r.CalendarFilters[0].Match != "workday" {
		t.Errorf("workday window: filters=%+v", r.CalendarFilters)
	}
}

func TestDailyWeeklyMonthly(t *testing.T) {
	r := first(t, "每天 9:00 吃药")
	if r.Kind != domain.KindDaily || len(r.ByTimes) != 1 || r.ByTimes[0] != "09:00" {
		t.Errorf("每天: %+v", r)
	}
	r = first(t, "每周三 15:30 开会")
	if r.Kind != domain.KindWeekly || len(r.ByWeekdays) != 1 || r.ByWeekdays[0] != 3 || r.ByTimes[0] != "15:30" {
		t.Errorf("每周三: %+v", r)
	}
	r = first(t, "每周一三五 9点")
	if r.Kind != domain.KindWeekly || len(r.ByWeekdays) != 3 {
		t.Errorf("每周一三五: %+v", r)
	}
	r = first(t, "每月 1 号 10:00")
	if r.Kind != domain.KindMonthly || len(r.ByMonthDays) != 1 || r.ByMonthDays[0] != 1 {
		t.Errorf("每月1号: %+v", r)
	}
	r = first(t, "周末 10点")
	if r.Kind != domain.KindWeekly || len(r.ByWeekdays) != 2 || r.ByWeekdays[0] != 6 {
		t.Errorf("周末: %+v", r)
	}
}

func TestLunar(t *testing.T) {
	cases := []struct {
		text  string
		month int
		day   int
		leap  bool
	}{
		{"农历八月十五", 8, 15, false},
		{"农历正月初一", 1, 1, false},
		{"农历闰六月初一", 6, 1, true},
		{"每年农历八月十五 12:00", 8, 15, false},
	}
	for _, c := range cases {
		r := first(t, c.text)
		if r.Kind != domain.KindLunarYearly || r.Lunar == nil {
			t.Errorf("%q: %+v", c.text, r)
			continue
		}
		if r.Lunar.Month != c.month || r.Lunar.Day != c.day || r.Lunar.Leap != c.leap {
			t.Errorf("%q: lunar=%+v; want %d/%d leap=%v", c.text, *r.Lunar, c.month, c.day, c.leap)
		}
		if len(r.ByTimes) == 0 {
			t.Errorf("%q: lunar rule has no time", c.text)
		}
	}
}

func TestOnce(t *testing.T) {
	r := first(t, "明天下午三点开会")
	if r.Kind != domain.KindOnce || r.At.IsZero() {
		t.Fatalf("明天下午三点: %+v", r)
	}
	local := r.At.Local()
	if local.Year() != 2026 || local.Month() != 12 || local.Day() != 24 || local.Hour() != 15 {
		t.Errorf("明天下午三点: at=%v", local)
	}
	r = first(t, "2026-12-25 09:30 体检")
	if r.Kind != domain.KindOnce || r.At.Local().Day() != 25 || r.At.Local().Hour() != 9 || r.At.Local().Minute() != 30 {
		t.Errorf("绝对日期: %+v", r)
	}
	r = first(t, "早上九点喝水")
	if r.Kind != domain.KindOnce || r.At.Local().Hour() != 9 {
		t.Errorf("早上九点: %+v", r)
	}
	result := Parse("早上九点", fixedNow())
	if len(result.Candidates) != 2 {
		t.Errorf("早上九点: want two readings, got %d", len(result.Candidates))
	}
}

func TestDayFiltersAndBoundaries(t *testing.T) {
	r := first(t, "工作日 9点 跳过节假日")
	if len(r.CalendarFilters) < 1 {
		t.Fatalf("skip holiday: %+v", r)
	}
	found := false
	for _, f := range r.CalendarFilters {
		if f.Mode == "exclude" && f.Match == "holiday" {
			found = true
		}
	}
	if !found {
		t.Errorf("skip holiday: filters=%+v", r.CalendarFilters)
	}
	r = first(t, "工作日调休上班 9点")
	found = false
	for _, f := range r.CalendarFilters {
		if f.Match == "makeupWorkday" {
			found = true
		}
	}
	if !found {
		t.Errorf("makeup: filters=%+v", r.CalendarFilters)
	}
	r = first(t, "月底 18:00 结算")
	if r.Kind != domain.KindInterval || r.Interval.Unit != "month" || r.AnchorAt == nil {
		t.Errorf("月底: %+v", r)
	}
}

func TestNoMatchAndEmpty(t *testing.T) {
	if result := Parse("", fixedNow()); len(result.Candidates) != 0 || result.Note == "" {
		t.Errorf("empty: %+v", result)
	}
	if result := Parse("随便写点什么", fixedNow()); len(result.Candidates) != 0 || result.Note == "" {
		t.Errorf("nonsense: %+v", result)
	}
}

func TestParsedRulesCanBePreviewed(t *testing.T) {
	// Every parsed rule must be previewable: the parser produces the
	// same structure the builder does, and Next is the one calculator.
	phrases := []string{
		"每 30 分钟", "工作日 9:00-18:00 每30分钟", "每天 9点",
		"每周三 15:30", "每月 1 号", "农历八月十五", "月底 18:00",
		"明天下午三点", "周末 10点",
	}
	for _, text := range phrases {
		r := first(t, text)
		if _, ok := r.Next(fixedNow()); !ok && r.Kind != domain.KindOnce {
			t.Errorf("%q: rule never fires", text)
		}
	}
}
