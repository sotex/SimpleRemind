// Package domain holds what the app means, apart from how it is drawn or
// kept: a reminder, the rule that times it, and the channels it reaches
// the user through. Nothing here knows of NSGo or SQLite, so one model
// serves the UI, the scheduler and the store.
package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Level is how much a channel interrupts: L0 only changes the app's
// state, L4 reaches beyond the app.
type Level int

const (
	// LevelSilent changes state only: a badge, a glow, the clipboard.
	LevelSilent Level = iota
	// LevelNotice shows without taking the focus: a notification, a toast.
	LevelNotice
	// LevelInterrupt asks to be dealt with but can be ignored.
	LevelInterrupt
	// LevelForce takes the screen: a full-screen takeover, a spoken line.
	LevelForce
	// LevelEscape reaches outside the app: a webhook, a script, mail.
	LevelEscape
)

// LevelNames are the levels' names, L0 to L4.
var LevelNames = [...]string{"L0 静默", "L1 提示", "L2 打断", "L3 强制", "L4 越界"}

// String is the level's name.
func (l Level) String() string {
	if l < 0 || int(l) >= len(LevelNames) {
		return fmt.Sprintf("L%d", int(l))
	}
	return LevelNames[l]
}

// Kind is the shape of a rule.
type Kind string

const (
	// KindOnce fires at a single moment and never again.
	KindOnce Kind = "once"
	// KindInterval fires every N units from an anchor.
	KindInterval Kind = "interval"
	// KindDaily fires at times of day.
	KindDaily Kind = "daily"
	// KindWeekly fires on weekdays.
	KindWeekly Kind = "weekly"
	// KindMonthly fires on days of the month.
	KindMonthly Kind = "monthly"
	// KindWorkday fires on working days, as a workday calendar says them.
	KindWorkday Kind = "workday"
	// KindLunarYearly fires on a date of the lunar calendar.
	KindLunarYearly Kind = "lunar_yearly"
	// KindCron follows a cron expression.
	KindCron Kind = "cron"
	// KindRRule follows an iCalendar recurrence rule.
	KindRRule Kind = "rrule"
)

// Interval is a step between triggers.
type Interval struct {
	N    int    `json:"n"`
	Unit string `json:"unit"` // minute, hour, day, week, month
}

// TimeWindow is the part of a day a rule may fire in, "HH:MM" to
// "HH:MM". It may cross midnight.
type TimeWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// CalendarFilter keeps or drops a day by what a calendar says of it.
type CalendarFilter struct {
	// Mode is include or exclude: an include keeps the days a calendar
	// names, an exclude drops them. Includes are OR, excludes are AND.
	Mode string `json:"mode"`
	// Kind is the calendar's kind: workday, lunar, custom, gregorian.
	Kind string `json:"kind"`
	// ID names the calendar when Kind is custom.
	ID string `json:"id,omitempty"`
	// Match is what the calendar is asked: workday, restday, holiday,
	// makeupWorkday, weekend, weekday, lunarDate, exactDate. A missing
	// match takes the kind's default, so rules written before this
	// field existed keep their meaning.
	Match string `json:"match,omitempty"`
	// Lunar is the date to match when Match is lunarDate.
	Lunar *LunarCond `json:"lunar,omitempty"`
	// Dates are "2006-01-02" days to match when Match is exactDate and
	// no calendar id is given. A rule can carry its own small set of
	// days without depending on a calendar in the data file.
	Dates []string `json:"dates,omitempty"`
}

// Matches says whether a filter asks about a day at all. A filter with
// no match and no kind is a leftover from a half-written rule and is
// ignored rather than quietly dropping every day.
func (f CalendarFilter) Matches() bool {
	return f.Kind != "" || f.Match != "" || f.ID != "" || len(f.Dates) > 0
}

// Label is the filter in a short phrase, for the editor's chips and
// the rule's description.
func (f CalendarFilter) Label() string {
	match := f.Match
	if match == "" {
		match = defaultMatch(f.Kind)
	}
	switch match {
	case "workday":
		return "仅工作日"
	case "restday":
		return "仅休息日"
	case "holiday":
		return "跳过节假日"
	case "makeupWorkday":
		return "仅调休补班"
	case "weekend":
		return "仅周末"
	case "weekday":
		return "仅自然工作日"
	case "lunarDate":
		if f.Lunar != nil {
			leap := ""
			if f.Lunar.Leap {
				leap = "闰"
			}
			return "农历" + leap + monthName(f.Lunar.Month) + "月" + monthDayName(f.Lunar.Day)
		}
		return "农历日期"
	case "exactDate":
		return "指定日期"
	default:
		return match
	}
}

// defaultMatch is what a kind means when the rule does not say match.
func defaultMatch(kind string) string {
	switch kind {
	case "workday":
		return "workday"
	case "lunar":
		return "lunarDate"
	case "gregorian":
		return "weekday"
	case "custom":
		return "exactDate"
	default:
		return ""
	}
}

// monthName is a lunar month in Chinese, "八".
func monthName(month int) string {
	names := [...]string{"正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}
	if month < 1 || month > len(names) {
		return fmt.Sprint(month)
	}
	return names[month-1]
}

// monthDayName is a lunar day in Chinese, "十五".
func monthDayName(day int) string {
	if day >= 1 && day <= 30 {
		small := [...]string{"初", "十", "廿", "三"}
		digit := [...]string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
		switch {
		case day == 10:
			return "初十"
		case day == 20:
			return "二十"
		case day == 30:
			return "三十"
		case day < 10:
			return small[0] + digit[day-1]
		case day < 20:
			return "十" + digit[day-11]
		case day < 30:
			return small[2] + digit[day-21]
		}
	}
	return fmt.Sprint(day)
}

// LunarCond is a date in the lunar calendar.
type LunarCond struct {
	Month int  `json:"month"`
	Day   int  `json:"day"`
	Leap  bool `json:"leap,omitempty"`
}

// RuleSpec is the rule that times a reminder. It is the only truth about
// when it fires: cron and RRULE are views of it, never its source, so a
// rule that cannot be written as either keeps its meaning here.
type RuleSpec struct {
	// Kind is the rule's shape.
	Kind Kind `json:"kind"`
	// At is when a one-time rule fires. It is kept in UTC; the app shows
	// it in the time zone of the machine.
	At time.Time `json:"at,omitempty"`
	// AnchorAt is where an interval starts counting.
	AnchorAt *time.Time `json:"anchorAt,omitempty"`
	// Interval is the step of an interval rule.
	Interval *Interval `json:"interval,omitempty"`
	// ByWeekdays are the days of the week, 1 for Monday to 7 for Sunday.
	ByWeekdays []int `json:"byWeekdays,omitempty"`
	// ByMonthDays are the days of the month.
	ByMonthDays []int `json:"byMonthDays,omitempty"`
	// ByMonths are the months of the year.
	ByMonths []int `json:"byMonths,omitempty"`
	// ByTimes are the moments of the day, "HH:MM".
	ByTimes []string `json:"byTimes,omitempty"`
	// Window is the part of the day the rule may fire in.
	Window *TimeWindow `json:"window,omitempty"`
	// CalendarFilters keep or drop days by what a calendar says.
	CalendarFilters []CalendarFilter `json:"calendarFilters,omitempty"`
	// Lunar is the lunar date of a lunar-yearly rule.
	Lunar *LunarCond `json:"lunar,omitempty"`
	// EndAt stops the rule, and Count limits how many times it fires.
	EndAt     *time.Time `json:"endAt,omitempty"`
	Count     int        `json:"count,omitempty"`
	Timezone  string     `json:"timezone,omitempty"`
	CatchUp   string     `json:"catchUp,omitempty"`
	JitterSec int        `json:"jitterSec,omitempty"`
	// CronExpr is the cron expression of a cron rule, and RRuleExpr is
	// the recurrence rule of an RRULE rule. They are the rule's own
	// wording for those two kinds, not a view of another kind.
	CronExpr  string `json:"cronExpr,omitempty"`
	RRuleExpr string `json:"rruleExpr,omitempty"`
}

// Moment is when the rule is set to fire, for the kinds that name a
// moment. A repeating rule has no single moment and returns none.
//
// It is what the scheduler waits for, and it is not the same question as
// Next: a one-time rule whose moment has passed has no next firing, but
// it is still due, and the app has to say so.
func (r RuleSpec) Moment() time.Time {
	if r.Kind == KindOnce {
		return r.At
	}
	return time.Time{}
}

// Describe is the rule in a phrase, for the list and the tray.
//
// The phrase says what the rule means, not how it is stored: a rule
// that fires every half hour inside a window says so, and a rule that
// names a working day says "工作日" rather than spelling out the
// calendar that decides it.
//
// It reads the wall clock; an app that keeps its own clock asks
// DescribeAt instead.
func (r RuleSpec) Describe() string {
	return r.DescribeAt(time.Now())
}

// DescribeAt is the rule in a phrase, with the moment the phrase is
// written at.
//
// Only a one-time rule's phrase depends on the moment: it says whether
// the rule fires today, tomorrow, or on some later day.
func (r RuleSpec) DescribeAt(now time.Time) string {
	switch r.Kind {
	case KindOnce:
		if r.At.IsZero() {
			return "未设置时间"
		}
		return "一次 · " + FormatMoment(now, r.At)
	case KindInterval:
		if r.Interval == nil {
			return "间隔"
		}
		phrase := fmt.Sprintf("每 %d %s", r.Interval.N, unitName(r.Interval.Unit))
		// A rule that counts from an anchor says when it counts from:
		// "every two days" means different days depending on where it
		// starts, and "every thirty minutes" a different phase.
		if r.AnchorAt != nil {
			anchor := r.AnchorAt.Local()
			switch r.Interval.Unit {
			case "minute", "hour":
				phrase += fmt.Sprintf("（自 %s 起）", anchor.Format("15:04"))
			default:
				phrase += fmt.Sprintf("（自 %s 起）", anchor.Format("01-02 15:04"))
			}
		}
		return phrase + r.describeWindow()
	case KindDaily:
		return "每天 " + joinTimes(r.ByTimes) + r.describeDays()
	case KindWeekly:
		return "每周" + describeWeekdays(r.ByWeekdays) + " " + joinTimes(r.ByTimes)
	case KindMonthly:
		return "每月" + describeMonthDays(r.ByMonthDays) + " " + joinTimes(r.ByTimes)
	case KindWorkday:
		return "工作日 " + joinTimes(r.ByTimes)
	case KindLunarYearly:
		if r.Lunar != nil {
			prefix := "每年农历"
			if r.Lunar.Leap {
				prefix = "每年闰农历"
			}
			return fmt.Sprintf("%s %d 月 %d 日", prefix, r.Lunar.Month, r.Lunar.Day)
		}
		return "农历"
	case KindCron:
		if expr := strings.TrimSpace(r.CronExpr); expr != "" {
			return "cron " + expr
		}
		return "cron"
	case KindRRule:
		if r.RRuleExpr != "" {
			return "重复规则 " + r.RRuleExpr
		}
		return "重复规则"
	default:
		return string(r.Kind)
	}
}

// describeWindow is the part of the day a rule fires in, in a phrase.
func (r RuleSpec) describeWindow() string {
	if r.Window == nil || r.Window.Start == "" || r.Window.End == "" {
		return ""
	}
	return fmt.Sprintf("（%s–%s）", r.Window.Start, r.Window.End)
}

// describeDays is the days of the week a rule fires on, in a phrase.
func (r RuleSpec) describeDays() string {
	if len(r.ByWeekdays) == 0 {
		return ""
	}
	return " " + describeWeekdays(r.ByWeekdays)
}

// describeWeekdays is a list of days of the week in a phrase.
func describeWeekdays(days []int) string {
	if len(days) == 0 {
		return ""
	}
	names := [...]string{"一", "二", "三", "四", "五", "六", "日"}
	var parts []string
	for _, d := range days {
		if d >= 1 && d <= 7 {
			parts = append(parts, names[d-1])
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "、")
}

// describeMonthDays is a list of days of the month in a phrase.
func describeMonthDays(days []int) string {
	if len(days) == 0 {
		return ""
	}
	var parts []string
	for _, d := range days {
		parts = append(parts, fmt.Sprint(d))
	}
	return strings.Join(parts, "、") + " 号"
}

// unitName is an interval unit's Chinese name.
func unitName(unit string) string {
	switch unit {
	case "minute":
		return "分钟"
	case "hour":
		return "小时"
	case "day":
		return "天"
	case "week":
		return "周"
	case "month":
		return "个月"
	default:
		return unit
	}
}

// joinTimes is a list of moments of the day in a phrase.
func joinTimes(times []string) string {
	if len(times) == 0 {
		return ""
	}
	return strings.Join(times, "、")
}

// Reminder is what the user set: a title, when it fires, and how it says
// so.
type Reminder struct {
	ID       string
	Title    string
	Note     string
	Category string
	Tags     []string
	// Rule is when it fires.
	Rule RuleSpec
	// Channels are how it reaches the user.
	Channels []string
	// MaxLevel caps how far it may interrupt.
	MaxLevel Level
	Enabled  bool
	// FiredAt is when the reminder last reached the user, and marks a
	// one-time reminder as done: it does not fire again.
	FiredAt time.Time
	// CreatedAt and UpdatedAt are Unix milliseconds in UTC.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Next is when the reminder fires after the given moment.
func (r Reminder) Next(after time.Time) (time.Time, bool) {
	if !r.Enabled {
		return time.Time{}, false
	}
	return r.Rule.Next(after)
}

// NextAt is when the reminder next fires, and whether it fires at all.
//
// A one-time reminder whose moment has passed has no next firing, but it
// is still owed: the app delivers it late rather than dropping it. This
// is the question the list and the tray ask, so that a reminder waiting
// to be delivered still shows a time.
func (r Reminder) NextAt(after time.Time) (time.Time, bool) {
	if !r.Enabled {
		return time.Time{}, false
	}
	if !r.Rule.IsRepeating() {
		at := r.Rule.Moment()
		if at.IsZero() {
			return time.Time{}, false
		}
		return at, true
	}
	return r.Rule.Next(after)
}

// HasChannel reports whether the reminder uses the channel.
func (r Reminder) HasChannel(id string) bool {
	for _, c := range r.Channels {
		if c == id {
			return true
		}
	}
	return false
}

// ChannelNames are the names of the reminder's channels, in the
// catalog's order.
func (r Reminder) ChannelNames() []string {
	var names []string
	for _, c := range Channels {
		if r.HasChannel(c.ID) {
			names = append(names, c.Name)
		}
	}
	return names
}

// SortReminders puts the reminders in the order the list shows them: the
// soonest first, the ones without a moment last.
func SortReminders(list []Reminder) {
	sort.SliceStable(list, func(i, j int) bool {
		a, aok := list[i].NextAt(time.Time{})
		b, bok := list[j].NextAt(time.Time{})
		switch {
		case aok && !bok:
			return true
		case !aok && bok:
			return false
		case !aok && !bok:
			return list[i].UpdatedAt.After(list[j].UpdatedAt)
		default:
			return a.Before(b)
		}
	})
}
