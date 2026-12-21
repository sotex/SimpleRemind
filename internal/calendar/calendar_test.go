package calendar

import (
	"testing"
	"time"
)

// on is a date in the machine's own time zone.
func on(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.Local)
}

func TestAWeekdayIsAWorkingDay(t *testing.T) {
	// 2026-06-01 is a Monday, and the lists have nothing to say about it.
	info := Workday(on(2026, 6, 1))
	if !info.IsWorkday {
		t.Errorf("a plain Monday is not a working day: %+v", info)
	}
	if info.Note != "" {
		t.Errorf("a plain Monday has a note: %q", info.Note)
	}
	if !info.HasData {
		t.Error("the list has no opinion about 2026")
	}
}

func TestAWeekendIsNotAWorkingDay(t *testing.T) {
	// 2026-06-06 is a Saturday.
	if info := Workday(on(2026, 6, 6)); info.IsWorkday {
		t.Errorf("a plain Saturday is a working day: %+v", info)
	}
}

func TestAHolidayInTheMiddleOfAWeekIsNotAWorkingDay(t *testing.T) {
	// 2026-01-01 is a Thursday, and the first day of the year is the
	// first day of the holiday.
	info := Workday(on(2026, 1, 1))
	if info.IsWorkday {
		t.Errorf("a holiday is a working day: %+v", info)
	}
	if info.Name == "" {
		t.Error("the holiday has no name")
	}
}

func TestADayMovedToAWorkingDayIsAWorkingDay(t *testing.T) {
	// 2025-01-26 is a Sunday that the government moved to a working day
	// for the Spring Festival. A working day is not "Monday to Friday".
	info := Workday(on(2025, 1, 26))
	if !info.IsWorkday {
		t.Errorf("a day moved to a working day is not a working day: %+v", info)
	}
	if info.Note == "" {
		t.Error("the moved day does not say why it is a working day")
	}
}

func TestAMovedDayIsStillNotAWeekend(t *testing.T) {
	// The moved day is a Sunday all the same: the calendar says what
	// day of the week it is, and the list says whether people work.
	if got := WeekdayShort(on(2025, 1, 26)); got != "日" {
		t.Errorf("2025-01-26 is a %q, want 日", got)
	}
}

func TestAYearPastTheListsFallsBackToPlainWeeks(t *testing.T) {
	// 2030 is beyond the built-in lists.
	info := Workday(on(2030, 6, 3))
	if info.HasData {
		t.Error("the list claims to know 2030")
	}
	// 2030-06-03 is a Monday.
	if !info.IsWorkday {
		t.Errorf("a Monday in 2030 is not a working day: %+v", info)
	}
}

func TestTheCoveredYearsAreListed(t *testing.T) {
	years := CoveredYears()
	if len(years) == 0 {
		t.Fatal("the lists cover no years")
	}
	for i := 1; i < len(years); i++ {
		if years[i-1] >= years[i] {
			t.Fatalf("the covered years are not in order: %v", years)
		}
	}
}

func TestTheLunarDateIsRead(t *testing.T) {
	// 2026-09-25 is the Mid-Autumn Festival: the fifteenth of the
	// eighth lunar month.
	l := LunarOf(on(2026, 9, 25))
	if l.Month != 8 || l.Day != 15 {
		t.Errorf("2026-09-25 is %s, want the fifteenth of the eighth month", l.Describe())
	}
	if l.Leap {
		t.Error("the eighth month is not a leap month")
	}
}

func TestALeapMonthIsMarked(t *testing.T) {
	// 2025 has a leap sixth month, and 2025-08-01 falls in it.
	l := LunarOf(on(2025, 8, 1))
	if !l.Leap {
		t.Errorf("2025-08-01 is %s, want a leap month", l.Describe())
	}
	if l.Month != 6 {
		t.Errorf("the leap month is %d, want six", l.Month)
	}
}

func TestAYearWithoutALeapMonthHasNone(t *testing.T) {
	// 2026 has no leap month at all.
	if LunarYearHasMonth(2026, 6, true) {
		t.Error("2026 has a leap sixth month")
	}
	if !LunarYearHasMonth(2026, 6, false) {
		t.Error("2026 has no sixth month")
	}
	// 2025 has one.
	if !LunarYearHasMonth(2025, 6, true) {
		t.Error("2025 has no leap sixth month")
	}
}

func TestALunarDateIsTurnedBackIntoASolarDate(t *testing.T) {
	solar, ok := LunarSolar(2026, 8, 15, false)
	if !ok {
		t.Fatal("the lunar year 2026 has no eighth month")
	}
	if solar.Year() != 2026 || solar.Month() != 9 || solar.Day() != 25 {
		t.Errorf("the fifteenth of the eighth month of 2026 is %s, want 2026-09-25", solar.Format("2006-01-02"))
	}
}

func TestALunarDateThatDoesNotExistIsRefused(t *testing.T) {
	// 2026 has no leap month, so a leap sixth month of 2026 is nothing.
	if _, ok := LunarSolar(2026, 6, 1, true); ok {
		t.Error("a leap month of 2026 was found")
	}
	// A lunar month has 29 or 30 days, never 31.
	if _, ok := LunarSolar(2026, 8, 31, false); ok {
		t.Error("a thirty-first day of a lunar month was found")
	}
}

func TestTheDayIsDescribedInAPhrase(t *testing.T) {
	if got := Describe(on(2026, 6, 1)); got != "工作日" {
		t.Errorf("a plain Monday is described as %q, want 工作日", got)
	}
	if got := Describe(on(2026, 6, 6)); got != "休息日" {
		t.Errorf("a plain Saturday is described as %q, want 休息日", got)
	}
	// A holiday says which one it is.
	if got := Describe(on(2026, 1, 1)); got == "工作日" || got == "休息日" {
		t.Errorf("a holiday is described as %q", got)
	}
}
