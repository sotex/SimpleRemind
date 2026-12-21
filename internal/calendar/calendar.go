// Package calendar knows what a day is: whether it is a working day, what
// the lunar calendar calls it, and which days the government moved.
//
// The app asks these questions when it works out when a reminder should
// fire. The answers come from data, not from arithmetic: a workday is
// not "Monday to Friday" but "whatever the calendar says", because a
// holiday falls in the middle of a week and a Sunday may yet be a day
// people work.
package calendar

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

//go:embed data/*.json
var data embed.FS

// holidayFile is one year's official holiday list.
type holidayFile struct {
	Year int `json:"year"`
	Days []struct {
		Name     string `json:"name"`
		Date     string `json:"date"`
		IsOffDay bool   `json:"isOffDay"`
	} `json:"days"`
}

// day is one day the official list has an opinion about.
type day struct {
	// name is the holiday's name, "国庆节" and the like.
	name string
	// offDay says the day is a holiday: a day off.
	offDay bool
}

// holidayDays are the days the official lists mention, by date.
var holidayDays = map[string]day{}

// coveredYears are the years the built-in lists cover.
var coveredYears = map[int]bool{}

func init() {
	entries, err := data.ReadDir("data")
	if err != nil {
		return
	}
	for _, entry := range entries {
		raw, err := data.ReadFile("data/" + entry.Name())
		if err != nil {
			continue
		}
		var file holidayFile
		if err := json.Unmarshal(raw, &file); err != nil {
			continue
		}
		coveredYears[file.Year] = true
		for _, d := range file.Days {
			holidayDays[d.Date] = day{name: d.Name, offDay: d.IsOffDay}
		}
	}
}

// Kind is a kind of calendar.
type Kind string

const (
	// KindGregorian is the plain solar calendar: days are just days.
	KindGregorian Kind = "gregorian"
	// KindWorkday is the working calendar: it knows which days people
	// work and which they do not.
	KindWorkday Kind = "workday"
	// KindLunar is the Chinese lunar calendar.
	KindLunar Kind = "lunar"
	// KindCustom is a calendar of the user's own.
	KindCustom Kind = "custom"
)

// Info is what a calendar says of one day.
type Info struct {
	// Date is the day, at midnight.
	Date time.Time
	// IsWorkday says people work on it.
	IsWorkday bool
	// Name is the holiday's name, when the day is a holiday.
	Name string
	// Note says why the day is unusual: a holiday, or a day that was
	// meant to be a rest day but is a working day all the same.
	Note string
	// HasData says the built-in lists have an opinion about this year.
	// Years past them fall back to the plain rule of Monday to Friday.
	HasData bool
}

// Workday says whether the day is a working day.
//
// The order matters, and it is the reverse of what it looks like: a day
// the government moved to a working day is a working day even though it
// is a Sunday, and a day in a holiday is a day off even though it is a
// Monday.
func Workday(day time.Time) Info {
	d := startOfDay(day)
	key := d.Format("2006-01-02")
	info := Info{Date: d}

	if known, ok := holidayDays[key]; ok {
		info.HasData = true
		info.Name = known.name
		if known.offDay {
			info.IsWorkday = false
			info.Note = known.name
			return info
		}
		// A rest day moved to a working one.
		info.IsWorkday = true
		info.Note = known.name + "（调休上班）"
		return info
	}

	info.HasData = coveredYears[d.Year()]
	switch d.Weekday() {
	case time.Saturday, time.Sunday:
		info.IsWorkday = false
	default:
		info.IsWorkday = true
	}
	return info
}

// IsWorkday says whether the day is a working day.
func IsWorkday(day time.Time) bool { return Workday(day).IsWorkday }

// CoveredYears are the years the built-in holiday lists cover.
func CoveredYears() []int {
	years := make([]int, 0, len(coveredYears))
	for y := range coveredYears {
		years = append(years, y)
	}
	sort.Ints(years)
	return years
}

// Holidays are the days the official lists mention, by date, sorted.
func Holidays() map[string]Info {
	out := make(map[string]Info, len(holidayDays))
	for key, d := range holidayDays {
		at, err := time.ParseInLocation("2006-01-02", key, time.Local)
		if err != nil {
			continue
		}
		out[key] = Info{
			Date:      at,
			IsWorkday: !d.offDay,
			Name:      d.name,
			Note:      d.name,
			HasData:   true,
		}
	}
	return out
}

// startOfDay is the day at midnight, in the machine's own time zone.
func startOfDay(t time.Time) time.Time {
	local := t.Local()
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
}

// Describe is the day in a phrase, for a list or a preview.
func Describe(day time.Time) string {
	info := Workday(day)
	switch {
	case info.Note != "":
		return info.Note
	case !info.IsWorkday:
		return "休息日"
	default:
		return "工作日"
	}
}

// WeekdayName is the day of the week in Chinese, "星期一".
func WeekdayName(day time.Time) string {
	names := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	return names[int(day.Local().Weekday())]
}

// WeekdayShort is the day of the week in one character, "一".
func WeekdayShort(day time.Time) string {
	// The name is Chinese: its characters are more than one byte each, so
	// the one that is wanted is counted in characters, not in bytes.
	runes := []rune(WeekdayName(day))
	if len(runes) < 3 {
		return ""
	}
	return string(runes[2])
}

// LunarDate is the lunar calendar's date.
type LunarDate struct {
	// Year is the lunar year.
	Year int
	// Month is the lunar month. A leap month is negative.
	Month int
	// Day is the lunar day.
	Day int
	// Leap says the month is a leap month.
	Leap bool
	// Name is the date in Chinese, "八月十五".
	Name string
}

// LunarOf is the lunar calendar's date for the day.
func LunarOf(day time.Time) LunarDate {
	l := lunarOfDate(day)
	if l == nil {
		return LunarDate{}
	}
	month := l.GetMonth()
	leap := month < 0
	if leap {
		month = -month
	}
	return LunarDate{
		Year:  l.GetYear(),
		Month: month,
		Day:   l.GetDay(),
		Leap:  leap,
		Name:  l.GetMonthInChinese() + l.GetDayInChinese(),
	}
}

// Describe is the lunar date in a phrase, "农历八月十五".
func (l LunarDate) Describe() string {
	if l.Month == 0 {
		return ""
	}
	prefix := "农历"
	if l.Leap {
		prefix = "闰农历"
	}
	return prefix + l.Name
}

// Format is the lunar date as numbers, "2026-8-15".
func (l LunarDate) Format() string {
	if l.Month == 0 {
		return ""
	}
	leap := ""
	if l.Leap {
		leap = "闰"
	}
	return fmt.Sprintf("%d-%s%s-%d", l.Year, leap, chineseMonth(l.Month), l.Day)
}

// chineseMonth is the lunar month's number in Chinese, "八".
func chineseMonth(month int) string {
	names := [...]string{"正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}
	if month < 1 || month > 12 {
		return fmt.Sprint(month)
	}
	return names[month-1]
}
