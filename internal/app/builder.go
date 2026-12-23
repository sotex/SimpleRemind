package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// The kinds of rule the builder offers, in the order they are shown.
var ruleKinds = []domain.Kind{
	domain.KindOnce,
	domain.KindInterval,
	domain.KindDaily,
	domain.KindWeekly,
	domain.KindMonthly,
	domain.KindWorkday,
	domain.KindLunarYearly,
	domain.KindCron,
}

// kindName is a kind's name in the picker.
func kindName(kind domain.Kind) string {
	switch kind {
	case domain.KindOnce:
		return "一次性"
	case domain.KindInterval:
		return "间隔"
	case domain.KindDaily:
		return "每天"
	case domain.KindWeekly:
		return "每周"
	case domain.KindMonthly:
		return "每月"
	case domain.KindWorkday:
		return "工作日"
	case domain.KindLunarYearly:
		return "农历"
	case domain.KindCron:
		return "cron"
	default:
		return string(kind)
	}
}

// ruleBuilder is the part of the editor that says when the reminder
// fires.
//
// It is built from the kind of rule: a different set of controls for
// each kind, and the same preview below them all.
func (s *state) ruleBuilder(cx *core.Scope) core.Node {
	// Only a change of kind needs to replace the controls. Tracking the
	// whole draft here would rebuild every time and cron field on each
	// keystroke and drop the keyboard focus out of the field.
	kind := core.NewMemo(cx, func() domain.Kind { return s.draft.Get().Rule.Kind })
	return core.View{
		TestID: "rule-builder",
		Style:  core.Style{Gap: 14},
		Children: []core.Node{
			s.kindPicker(),
			core.Dynamic(func(cx *core.Scope) core.Node {
				return s.kindControls(cx, kind.Get())
			}),
		},
	}
}

// kindPicker is the segmented control that says what kind of rule this
// is.
func (s *state) kindPicker() core.Node {
	options := make([]ui.Option[domain.Kind], 0, len(ruleKinds))
	for _, kind := range ruleKinds {
		options = append(options, ui.Option[domain.Kind]{
			Value: kind,
			Label: kindName(kind),
		})
	}
	return ui.Tabs[domain.Kind]{
		Variant: ui.TabsSegmented,
		Options: options,
		Value:   func() domain.Kind { return s.draft.Get().Rule.Kind },
		OnChange: func(kind domain.Kind) {
			s.editDraft(func(d *domain.Reminder) {
				d.Rule = s.switchKind(d.Rule, kind)
			})
		},
		TestID: "kind-picker",
	}
}

// switchKind changes a rule's kind, keeping what still makes sense.
//
// A rule that was daily at nine and becomes weekly keeps its time of
// day and gains the days it fires on. A rule that becomes an interval
// needs an anchor, so it is given the moment it was set to fire.
func (s *state) switchKind(rule domain.RuleSpec, kind domain.Kind) domain.RuleSpec {
	if rule.Kind == kind {
		return rule
	}
	// The times of the day survive a change of kind: they are what the
	// user has already said.
	times := rule.ByTimes
	weekdays := rule.ByWeekdays
	monthDays := rule.ByMonthDays

	next := domain.RuleSpec{Kind: kind}
	next.ByTimes = times
	next.ByWeekdays = weekdays
	next.ByMonthDays = monthDays
	next.Window = rule.Window
	next.EndAt = rule.EndAt
	next.Count = rule.Count
	next.Timezone = rule.Timezone
	next.CatchUp = rule.CatchUp
	next.JitterSec = rule.JitterSec
	next.CalendarFilters = rule.CalendarFilters
	next.Lunar = rule.Lunar
	next.CronExpr = rule.CronExpr
	next.RRuleExpr = rule.RRuleExpr

	switch kind {
	case domain.KindOnce:
		// A one-time rule fires at a moment, not at a time of the day.
		next.ByTimes = nil
		next.At = s.draft.Get().Rule.At
		if next.At.IsZero() {
			next.At = s.now().Add(time.Hour).Truncate(time.Minute).UTC()
		}
	case domain.KindInterval:
		next.ByTimes = nil
		next.AnchorAt = s.anchorFor(rule)
		if next.Interval == nil {
			next.Interval = &domain.Interval{N: 30, Unit: "minute"}
		}
	case domain.KindDaily:
		if len(next.ByTimes) == 0 {
			next.ByTimes = []string{"09:00"}
		}
	case domain.KindWeekly:
		if len(next.ByTimes) == 0 {
			next.ByTimes = []string{"09:00"}
		}
		if len(next.ByWeekdays) == 0 {
			next.ByWeekdays = []int{1}
		}
	case domain.KindMonthly:
		if len(next.ByTimes) == 0 {
			next.ByTimes = []string{"09:00"}
		}
		if len(next.ByMonthDays) == 0 {
			next.ByMonthDays = []int{1}
		}
	case domain.KindWorkday:
		if len(next.ByTimes) == 0 {
			next.ByTimes = []string{"09:00"}
		}
	case domain.KindLunarYearly:
		if next.Lunar == nil {
			next.Lunar = &domain.LunarCond{Month: 8, Day: 15}
		}
		if len(next.ByTimes) == 0 {
			next.ByTimes = []string{"09:00"}
		}
	case domain.KindCron:
		// The expression starts empty: an expression the user did not
		// write would only get in the way of the one they are about to.
		next.CronExpr = ""
	}
	return next
}

// anchorFor is the moment an interval rule counts from: the moment the
// rule was set to fire, or the time of day it had.
func (s *state) anchorFor(rule domain.RuleSpec) *time.Time {
	if rule.AnchorAt != nil {
		return rule.AnchorAt
	}
	if !rule.At.IsZero() {
		at := rule.At
		return &at
	}
	now := s.now().Truncate(time.Minute)
	return &now
}

// kindControls are the controls for the rule's kind.
func (s *state) kindControls(cx *core.Scope, kind domain.Kind) core.Node {
	switch kind {
	case domain.KindOnce:
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.FormRow{Title: "日期", Control: s.dateField()},
			ui.FormRow{Title: "时刻", Control: s.timeField()},
		}}
	case domain.KindInterval:
		return s.intervalControls()
	case domain.KindDaily, domain.KindWorkday:
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.FormRow{Title: "时刻", Control: s.timesField(cx)},
		}}
	case domain.KindWeekly:
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.FormRow{Title: "星期", Control: s.weekdaysField()},
			ui.FormRow{Title: "时刻", Control: s.timesField(cx)},
		}}
	case domain.KindMonthly:
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.FormRow{Title: "几号", Control: s.monthDaysField()},
			ui.FormRow{Title: "时刻", Control: s.timesField(cx)},
		}}
	case domain.KindLunarYearly:
		return s.lunarControls(cx)
	case domain.KindCron:
		return s.cronControls()
	default:
		return core.Text{Content: "暂不支持的规则类型"}
	}
}

// intervalControls are the controls of an interval rule: how big a step,
// and where the count starts.
func (s *state) intervalControls() core.Node {
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		ui.FormRow{
			Title:  "间隔",
			Detail: "每隔多久提醒一次",
			Control: core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.NumberInput{
						Value:     func() float64 { return float64(s.intervalN()) },
						OnChange:  func(v float64) { s.setIntervalN(int(v)) },
						Min:       1,
						Max:       999,
						Step:      1,
						Precision: 0,
						TestID:    "field-interval-n",
					},
					ui.Select[string]{
						Options: []ui.Option[string]{
							{Value: "minute", Label: "分钟"},
							{Value: "hour", Label: "小时"},
							{Value: "day", Label: "天"},
							{Value: "week", Label: "周"},
							{Value: "month", Label: "个月"},
						},
						Value:    func() string { return s.intervalUnit() },
						OnChange: func(unit string) { s.setIntervalUnit(unit) },
						TestID:   "field-interval-unit",
					},
				},
			},
		},
		ui.FormRow{
			Title:   "起始",
			Detail:  "从这个时刻开始算",
			Control: s.anchorField(),
		},
		ui.FormRow{
			Title:   "时段",
			Detail:  "只在此时段内提醒，留空表示全天",
			Control: s.windowField(),
		},
	}}
}

// intervalN is the rule's step size.
func (s *state) intervalN() int {
	rule := s.draft.Get().Rule
	if rule.Interval == nil {
		return 30
	}
	return rule.Interval.N
}

// intervalUnit is the rule's step unit.
func (s *state) intervalUnit() string {
	rule := s.draft.Get().Rule
	if rule.Interval == nil {
		return "minute"
	}
	return rule.Interval.Unit
}

// setIntervalN changes the rule's step size.
func (s *state) setIntervalN(n int) {
	if n < 1 {
		n = 1
	}
	s.editDraft(func(d *domain.Reminder) {
		if d.Rule.Interval == nil {
			d.Rule.Interval = &domain.Interval{N: n, Unit: "minute"}
			return
		}
		d.Rule.Interval = &domain.Interval{N: n, Unit: d.Rule.Interval.Unit}
	})
}

// setIntervalUnit changes the rule's step unit.
func (s *state) setIntervalUnit(unit string) {
	s.editDraft(func(d *domain.Reminder) {
		if d.Rule.Interval == nil {
			d.Rule.Interval = &domain.Interval{N: 30, Unit: unit}
			return
		}
		d.Rule.Interval = &domain.Interval{N: d.Rule.Interval.N, Unit: unit}
	})
}

// anchorField is the moment an interval rule counts from.
func (s *state) anchorField() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			ui.DatePicker{
				Value: func() base.DateValue {
					at := s.anchor()
					if at.IsZero() {
						return base.DateValue{}
					}
					return base.DateValue{Start: base.NewDate(at.Year(), at.Month(), at.Day(), base.TimeOfDay{})}
				},
				OnChange: func(v base.DateValue) {
					if !v.IsSet() {
						return
					}
					s.editDraft(func(d *domain.Reminder) {
						at := s.anchor()
						hour, minute := at.Hour(), at.Minute()
						if at.IsZero() {
							hour, minute = 9, 0
						}
						next := time.Date(v.Start.Year(), v.Start.Month(), v.Start.Day(),
							hour, minute, 0, 0, time.Local).UTC()
						d.Rule.AnchorAt = &next
					})
				},
				Placeholder: "选择日期",
				TestID:      "field-anchor-date",
			},
			ui.TimeField{
				HourCycle: base.HourCycle23,
				Value: func() base.TimeOfDay {
					at := s.anchor()
					return base.TimeOfDay{Hour: at.Hour(), Minute: at.Minute()}
				},
				OnChange: func(v base.TimeOfDay) {
					s.editDraft(func(d *domain.Reminder) {
						at := s.anchor()
						year, month, day := at.Year(), at.Month(), at.Day()
						if at.IsZero() {
							year, month, day = s.now().Date()
						}
						next := time.Date(year, month, day, v.Hour, v.Minute, 0, 0, time.Local).UTC()
						d.Rule.AnchorAt = &next
					})
				},
				TestID: "field-anchor-time",
			},
		},
	}
}

// anchor is the moment an interval rule counts from.
func (s *state) anchor() time.Time {
	rule := s.draft.Get().Rule
	if rule.AnchorAt == nil {
		return time.Time{}
	}
	return rule.AnchorAt.Local()
}

// windowField is the part of the day a rule fires in.
func (s *state) windowField() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			ui.TimeField{
				HourCycle: base.HourCycle23,
				Value: func() base.TimeOfDay {
					minutes, ok := parseClock(s.windowStart())
					if !ok {
						return base.TimeOfDay{Hour: 9}
					}
					return base.TimeOfDay{Hour: minutes / 60, Minute: minutes % 60}
				},
				OnChange: func(v base.TimeOfDay) {
					s.setWindow(v.Hour, v.Minute, s.windowEnd())
				},
				TestID: "field-window-start",
			},
			core.Text{Content: "至"},
			ui.TimeField{
				HourCycle: base.HourCycle23,
				Value: func() base.TimeOfDay {
					minutes, ok := parseClock(s.windowEnd())
					if !ok {
						return base.TimeOfDay{Hour: 18}
					}
					return base.TimeOfDay{Hour: minutes / 60, Minute: minutes % 60}
				},
				OnChange: func(v base.TimeOfDay) {
					s.setWindowEnd(v.Hour, v.Minute)
				},
				TestID: "field-window-end",
			},
			ui.Button{
				Text:    "清除",
				Variant: ui.ButtonGhost,
				Size:    ui.SizeSmall,
				OnPress: func() {
					s.editDraft(func(d *domain.Reminder) { d.Rule.Window = nil })
				},
				TestID: "clear-window",
			},
		},
	}
}

// windowStart is the rule's window start, "HH:MM".
func (s *state) windowStart() string {
	w := s.draft.Get().Rule.Window
	if w == nil {
		return ""
	}
	return w.Start
}

// windowEnd is the rule's window end, "HH:MM".
func (s *state) windowEnd() string {
	w := s.draft.Get().Rule.Window
	if w == nil {
		return ""
	}
	return w.End
}

// setWindow changes the part of the day the rule fires in.
//
// It is given the start as an hour and a minute and the end as the
// clock it already had, so that changing one end leaves the other
// alone.
func (s *state) setWindow(startHour, startMinute int, end string) {
	s.editDraft(func(d *domain.Reminder) {
		if end == "" {
			end = "18:00"
		}
		d.Rule.Window = &domain.TimeWindow{Start: formatClock(startHour, startMinute), End: end}
	})
}

// setWindowEnd changes the end of the day's window, leaving its start alone.
func (s *state) setWindowEnd(hour, minute int) {
	s.editDraft(func(d *domain.Reminder) {
		start := "09:00"
		if d.Rule.Window != nil && d.Rule.Window.Start != "" {
			start = d.Rule.Window.Start
		}
		d.Rule.Window = &domain.TimeWindow{Start: start, End: formatClock(hour, minute)}
	})
}

// weekdaysField is the days of the week a rule fires on.
func (s *state) weekdaysField() core.Node {
	names := [...]string{"一", "二", "三", "四", "五", "六", "日"}
	var buttons []core.Node
	for i := 1; i <= 7; i++ {
		day := i
		buttons = append(buttons, ui.ToggleButton{
			Text: names[day-1],
			On:   func() bool { return s.hasWeekday(day) },
			OnChange: func(on bool) {
				s.editDraft(func(d *domain.Reminder) {
					d.Rule.ByWeekdays = toggleInt(d.Rule.ByWeekdays, day, on)
				})
			},
			TestID: "weekday-" + strconv.Itoa(day),
		})
	}
	return core.View{
		Style:    core.Style{Direction: core.Row, Gap: 4},
		Children: buttons,
	}
}

// hasWeekday says whether the rule fires on that day of the week.
func (s *state) hasWeekday(day int) bool {
	for _, d := range s.draft.Get().Rule.ByWeekdays {
		if d == day {
			return true
		}
	}
	return false
}

// toggleInt adds a number to a list or takes it out.
func toggleInt(list []int, want int, on bool) []int {
	if on {
		for _, v := range list {
			if v == want {
				return list
			}
		}
		return append(list, want)
	}
	out := list[:0]
	for _, v := range list {
		if v != want {
			out = append(out, v)
		}
	}
	return out
}

// monthDaysField is the days of the month a rule fires on.
func (s *state) monthDaysField() core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{
			ui.NumberInput{
				Value:     func() float64 { return float64(s.monthDay()) },
				OnChange:  func(v float64) { s.setMonthDay(int(v)) },
				Min:       1,
				Max:       31,
				Step:      1,
				Precision: 0,
				TestID:    "field-month-day",
			},
			core.Text{Content: "号"},
		},
	}
}

// monthDay is the day of the month the rule fires on.
func (s *state) monthDay() int {
	days := s.draft.Get().Rule.ByMonthDays
	if len(days) == 0 {
		return 1
	}
	return days[0]
}

// setMonthDay changes the day of the month the rule fires on.
func (s *state) setMonthDay(day int) {
	if day < 1 {
		day = 1
	}
	if day > 31 {
		day = 31
	}
	s.editDraft(func(d *domain.Reminder) {
		d.Rule.ByMonthDays = []int{day}
	})
}

// lunarControls are the controls of a lunar rule.
func (s *state) lunarControls(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		ui.FormRow{
			Title:  "农历日期",
			Detail: "每年这一天提醒",
			Control: core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.NumberInput{
						Value:     func() float64 { return float64(s.lunarMonth()) },
						OnChange:  func(v float64) { s.setLunar(int(v), s.lunarDay(), s.lunarLeap()) },
						Min:       1,
						Max:       12,
						Step:      1,
						Precision: 0,
						TestID:    "field-lunar-month",
					},
					core.Text{Content: "月"},
					ui.NumberInput{
						Value:     func() float64 { return float64(s.lunarDay()) },
						OnChange:  func(v float64) { s.setLunar(s.lunarMonth(), int(v), s.lunarLeap()) },
						Min:       1,
						Max:       30,
						Step:      1,
						Precision: 0,
						TestID:    "field-lunar-day",
					},
					core.Text{Content: "日"},
					ui.Checkbox{
						Checked:  func() bool { return s.lunarLeap() },
						OnChange: func(on bool) { s.setLunar(s.lunarMonth(), s.lunarDay(), on) },
						Label:    "闰月",
						TestID:   "field-lunar-leap",
					},
				},
			},
		},
		ui.FormRow{Title: "时刻", Control: s.timesField(cx)},
	}}
}

// lunarMonth is the rule's lunar month.
func (s *state) lunarMonth() int {
	l := s.draft.Get().Rule.Lunar
	if l == nil {
		return 8
	}
	return l.Month
}

// lunarDay is the rule's lunar day.
func (s *state) lunarDay() int {
	l := s.draft.Get().Rule.Lunar
	if l == nil {
		return 15
	}
	return l.Day
}

// lunarLeap says whether the rule names a leap month.
func (s *state) lunarLeap() bool {
	l := s.draft.Get().Rule.Lunar
	if l == nil {
		return false
	}
	return l.Leap
}

// setLunar changes the lunar date the rule fires on.
func (s *state) setLunar(month, day int, leap bool) {
	if month < 1 {
		month = 1
	}
	if month > 12 {
		month = 12
	}
	if day < 1 {
		day = 1
	}
	if day > 30 {
		day = 30
	}
	s.editDraft(func(d *domain.Reminder) {
		d.Rule.Lunar = &domain.LunarCond{Month: month, Day: day, Leap: leap}
	})
}

// cronControls are the controls of a cron rule.
func (s *state) cronControls() core.Node {
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		ui.FormRow{
			Title:  "cron 表达式",
			Detail: "分 时 日 月 星期",
			Control: ui.Input{
				Value:       func() string { return s.draft.Get().Rule.CronExpr },
				OnChange:    func(text string) { s.setCron(text) },
				Placeholder: "0 9 * * 1-5",
				TestID:      "field-cron",
			},
		},
		core.Dynamic(func(cx *core.Scope) core.Node {
			return s.cronFeedback(cx)
		}),
	}}
}

// setCron changes the rule's cron expression, and tells the user at once
// whether it means anything.
//
// The expression is kept as it was typed. A cron expression is written with
// spaces in it, and trimming the text as it is typed would swallow the
// spaces: the field would refuse the very characters the expression needs.
func (s *state) setCron(text string) {
	s.editDraft(func(d *domain.Reminder) {
		d.Rule.Kind = domain.KindCron
		d.Rule.CronExpr = text
	})
}

// cronFeedback is what the app says about the cron expression: whether
// it is understood, and whether it can be shown as something simpler.
func (s *state) cronFeedback(cx *core.Scope) core.Node {
	expr := strings.TrimSpace(s.draft.Get().Rule.CronExpr)
	if expr == "" {
		return core.Text{Content: "输入一个 cron 表达式。", Style: ui.TypeCaption}
	}
	converted, err := domain.ConvertCron(expr)
	if err != nil {
		return core.View{
			TestID: "cron-error",
			Style:  core.Style{Gap: 4},
			Children: []core.Node{
				core.Text{Content: err.Error(), StyleFunc: func() core.Style {
					return ui.TypeBody.Merge(core.Style{Color: ui.ColorsOf(cx).Danger()})
				}},
			},
		}
	}
	if !converted.Unfolded {
		return core.View{
			TestID: "cron-note",
			Style:  core.Style{Gap: 4},
			Children: []core.Node{
				core.Text{Content: converted.Note, Style: ui.TypeCaption},
				core.View{
					Style: core.Style{Direction: core.Row, Gap: 8},
					Children: []core.Node{
						ui.Button{
							Text:    "按这个表达式提醒",
							Variant: ui.ButtonPrimary,
							Size:    ui.SizeSmall,
							OnPress: func() {
								s.editDraft(func(d *domain.Reminder) { d.Rule.CronExpr = expr })
							},
							TestID: "cron-keep",
						},
					},
				},
			},
		}
	}
	return core.View{
		TestID: "cron-converted",
		Style:  core.Style{Gap: 4},
		Children: []core.Node{
			core.Text{Content: "可以转成：" + converted.Rule.DescribeAt(s.now()), Style: ui.TypeCaption},
			ui.Button{
				Text:    "转成可视化",
				Variant: ui.ButtonSecondary,
				Size:    ui.SizeSmall,
				OnPress: func() {
					s.editDraft(func(d *domain.Reminder) {
						d.Rule = s.switchKind(d.Rule, converted.Rule.Kind)
						d.Rule.ByTimes = converted.Rule.ByTimes
						d.Rule.ByWeekdays = converted.Rule.ByWeekdays
						d.Rule.ByMonthDays = converted.Rule.ByMonthDays
						d.Rule.ByMonths = converted.Rule.ByMonths
					})
				},
				TestID: "cron-convert",
			},
		},
	}
}

// timesField is the time of day a rule fires at.
//
// It shows the rule's times and lets the user change the first one; a
// rule that fires at several times of the day is written out below.
func (s *state) timesField(cx *core.Scope) core.Node {
	// Only adding or removing a time changes which rows exist. A memo on
	// the count keeps editing one time from rebuilding its own field.
	count := core.NewMemo(cx, func() int { return len(s.draft.Get().Rule.ByTimes) })
	return core.View{
		Style: core.Style{Gap: 6},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.TimeField{
						HourCycle: base.HourCycle23,
						Value:     s.timeAt(0),
						OnChange: func(v base.TimeOfDay) {
							s.setTime(0, v.Hour, v.Minute)
						},
						TestID: "field-time-first",
					},
					ui.Button{
						Text:    "再加一个时刻",
						Variant: ui.ButtonGhost,
						Size:    ui.SizeSmall,
						OnPress: func() { s.addTime() },
						TestID:  "add-time",
					},
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				_ = count.Get()
				return s.extraTimes(core.Untracked(cx, func() []string {
					return s.draft.Get().Rule.ByTimes
				}))
			}),
		},
	}
}

// timeAt reads one of the rule's times of the day, so a field follows
// changes made elsewhere without holding on to a stale snapshot.
func (s *state) timeAt(index int) func() base.TimeOfDay {
	return func() base.TimeOfDay {
		times := s.draft.Get().Rule.ByTimes
		if index >= len(times) {
			return base.TimeOfDay{Hour: 9}
		}
		minutes, ok := parseClock(times[index])
		if !ok {
			return base.TimeOfDay{Hour: 9}
		}
		return base.TimeOfDay{Hour: minutes / 60, Minute: minutes % 60}
	}
}

// extraTimes are the rule's other times of the day, each one removable.
func (s *state) extraTimes(times []string) core.Node {
	if len(times) <= 1 {
		return core.View{}
	}
	var rows []core.Node
	for i := 1; i < len(times); i++ {
		index := i
		if _, ok := parseClock(times[index]); !ok {
			continue
		}
		rows = append(rows, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			Children: []core.Node{
				ui.TimeField{
					HourCycle: base.HourCycle23,
					Value:     s.timeAt(index),
					OnChange: func(v base.TimeOfDay) {
						s.setTime(index, v.Hour, v.Minute)
					},
					TestID: "field-time-" + strconv.Itoa(index),
				},
				ui.IconButton{
					Icon:    lucide.X,
					Label:   "删除这个时刻",
					OnPress: func() { s.removeTime(index) },
					TestID:  "remove-time-" + strconv.Itoa(index),
				},
			},
		})
	}
	return core.View{Style: core.Style{Gap: 6}, Children: rows}
}

// setTime changes one of the rule's times of the day.
func (s *state) setTime(index, hour, minute int) {
	s.editDraft(func(d *domain.Reminder) {
		times := append([]string(nil), d.Rule.ByTimes...)
		for len(times) <= index {
			times = append(times, "09:00")
		}
		times[index] = formatClock(hour, minute)
		d.Rule.ByTimes = times
	})
}

// addTime gives the rule another time of the day.
func (s *state) addTime() {
	s.editDraft(func(d *domain.Reminder) {
		times := append([]string(nil), d.Rule.ByTimes...)
		if len(times) == 0 {
			times = []string{"09:00"}
		}
		times = append(times, "18:00")
		d.Rule.ByTimes = times
	})
}

// removeTime takes one of the rule's times of the day away.
func (s *state) removeTime(index int) {
	s.editDraft(func(d *domain.Reminder) {
		times := append([]string(nil), d.Rule.ByTimes...)
		if index < 0 || index >= len(times) {
			return
		}
		d.Rule.ByTimes = append(times[:index], times[index+1:]...)
	})
}

// parseClock is a "HH:MM" as minutes after midnight.
func parseClock(text string) (int, bool) {
	parts := strings.Split(text, ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, false
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

// formatClock is minutes after midnight as a "HH:MM".
func formatClock(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}
