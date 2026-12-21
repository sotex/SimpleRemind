package calendar

import (
	"time"

	"github.com/6tail/lunar-go/calendar"
)

// lunarOfDate is the lunar calendar's reading of the day, or nothing when
// the day is outside the range the library knows.
func lunarOfDate(day time.Time) *calendar.Lunar {
	local := day.Local()
	at := time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, local.Location())
	// The library panics on years it has no tables for.
	defer func() { _ = recover() }()
	return calendar.NewLunarFromDate(at)
}

// LunarYearHasMonth says whether the lunar year has the month, and
// whether it is a leap month.
//
// A leap month exists only in some years: 2025 has a leap sixth month,
// 2026 has none. A rule that names a leap month fires in the years that
// have it, and is quiet in the others.
func LunarYearHasMonth(lunarYear int, month int, leap bool) bool {
	ly := lunarYearTable(lunarYear)
	if ly == nil {
		return false
	}
	if leap {
		return ly.GetLeapMonth() == month
	}
	return ly.GetMonth(month) != nil
}

// lunarYearTable is the lunar year's table, or nothing when there is none.
func lunarYearTable(lunarYear int) *calendar.LunarYear {
	defer func() { _ = recover() }()
	return calendar.NewLunarYear(lunarYear)
}

// LunarSolar is the solar date of a lunar date in the given lunar year.
//
// It reports nothing when the lunar year has no such month, or no such
// day: a leap month that year does not exist, and a lunar month may have
// only 29 days.
func LunarSolar(lunarYear int, month int, day int, leap bool) (time.Time, bool) {
	if !LunarYearHasMonth(lunarYear, month, leap) {
		return time.Time{}, false
	}
	lunarMonth := month
	if leap {
		lunarMonth = -month
	}
	l := lunarOfYmd(lunarYear, lunarMonth, day)
	if l == nil {
		return time.Time{}, false
	}
	s := l.GetSolar()
	if s == nil {
		return time.Time{}, false
	}
	return time.Date(s.GetYear(), time.Month(s.GetMonth()), s.GetDay(), 0, 0, 0, 0, time.Local), true
}

// lunarOfYmd is the lunar date, or nothing when there is none.
//
// A leap month is a negative number, the way the library counts them.
func lunarOfYmd(lunarYear int, lunarMonth int, lunarDay int) *calendar.Lunar {
	defer func() { _ = recover() }()
	if lunarDay < 1 {
		return nil
	}
	return calendar.NewLunarFromYmd(lunarYear, lunarMonth, lunarDay)
}
