package app

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/calendar"
	"github.com/simpleremind/app/internal/domain"
)

// toggleCalendars opens or closes the calendar pane. The editor keeps
// its draft: a half-written rule must not be lost to a look at the
// calendars.
func (s *state) toggleCalendars() {
	if s.editing.Get() != "" {
		return
	}
	s.settingsOpen.Set(false)
	s.calendarOpen.Set(!s.calendarOpen.Get())
}

// reloadCalendars reads the calendars and makes their days visible to
// the rule engine. A change here is a change to when rules fire, so
// the two are updated together.
func (s *state) reloadCalendars() {
	list, err := s.store.ListCalendars()
	if err != nil {
		s.showBanner("读取日历失败", err.Error(), "error")
		return
	}
	s.calendars.Set(list)
	s.registerCustomCalendars()
}

// registerCustomCalendars hands the user's calendars to the engine.
// A disabled calendar is registered with no days, so a rule that
// names it quietly stops matching instead of keeping stale dates.
func (s *state) registerCustomCalendars() {
	for _, c := range s.calendars.Get() {
		if c.Kind != "custom" {
			continue
		}
		days := map[string]calendar.CustomDay{}
		if c.Enabled {
			for _, d := range c.Days {
				days[d.Date] = calendar.CustomDay{DayType: d.DayType, Name: d.Name, Note: d.Note}
			}
		}
		calendar.RegisterCustom(c.ID, days)
	}
}

// selectedCalendarData is the calendar open in the pane.
func (s *state) selectedCalendarData() (domain.Calendar, bool) {
	for _, c := range s.calendars.Get() {
		if c.ID == s.selectedCalendar.Get() {
			return c, true
		}
	}
	return domain.Calendar{}, false
}

// changeSelectedCalendar saves one change to the open calendar.
func (s *state) changeSelectedCalendar(change func(*domain.Calendar)) {
	c, ok := s.selectedCalendarData()
	if !ok {
		return
	}
	change(&c)
	c.UpdatedAt = s.now()
	if err := s.store.SaveCalendar(c); err != nil {
		s.showBanner("保存日历失败", err.Error(), "error")
		return
	}
	s.reloadCalendars()
}

// newCustomCalendar makes a calendar the user can mark days in.
func (s *state) newCustomCalendar() {
	c := domain.Calendar{
		ID:        "cal-" + s.newID(),
		Name:      "新日历",
		Kind:      "custom",
		Source:    "manual",
		Enabled:   true,
		UpdatedAt: s.now(),
	}
	if err := s.store.SaveCalendar(c); err != nil {
		s.showBanner("新建日历失败", err.Error(), "error")
		return
	}
	s.selectedCalendar.Set(c.ID)
	s.newCalendarDate.Set("")
	s.newCalendarLabel.Set("")
	s.reloadCalendars()
}

// deleteSelectedCalendar removes a calendar and its days. The built-in
// calendars are part of the app and cannot be removed.
func (s *state) deleteSelectedCalendar() {
	c, ok := s.selectedCalendarData()
	if !ok || c.IsBuiltin() {
		return
	}
	if err := s.store.DeleteCalendar(c.ID); err != nil {
		s.showBanner("删除日历失败", err.Error(), "error")
		return
	}
	calendar.ForgetCustom(c.ID)
	s.selectedCalendar.Set("")
	s.reloadCalendars()
}

// addCalendarDay marks a day in the open calendar.
func (s *state) addCalendarDay() {
	date := s.newCalendarDate.Get()
	label := s.newCalendarLabel.Get()
	if date == "" {
		return
	}
	if label == "" {
		label = "标记"
	}
	c, ok := s.selectedCalendarData()
	if !ok || c.IsBuiltin() {
		return
	}
	days := append(append([]domain.CalendarDate{}, c.Days...), domain.CalendarDate{
		Date: date, DayType: "event", Name: label,
	})
	if err := s.store.SetCalendarDates(c.ID, days); err != nil {
		s.showBanner("保存日期失败", err.Error(), "error")
		return
	}
	s.newCalendarDate.Set("")
	s.newCalendarLabel.Set("")
	s.reloadCalendars()
}

// removeCalendarDay takes one mark out of the open calendar.
func (s *state) removeCalendarDay(date string) {
	c, ok := s.selectedCalendarData()
	if !ok || c.IsBuiltin() {
		return
	}
	days := make([]domain.CalendarDate, 0, len(c.Days))
	for _, d := range c.Days {
		if d.Date != date {
			days = append(days, d)
		}
	}
	if err := s.store.SetCalendarDates(c.ID, days); err != nil {
		s.showBanner("删除日期失败", err.Error(), "error")
		return
	}
	s.reloadCalendars()
}

// calendarView is the calendar pane: what is available, and the days
// of the one selected.
func (s *state) calendarView(cx *core.Scope) core.Node {
	return core.View{
		TestID: "calendar-view",
		Style:  core.Style{FlexGrow: 1, Gap: 14, Padding: core.All(20)},
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
				core.Text{Content: "日历", Style: ui.TypeHeading},
				core.Text{Content: "规则里的“日历条件”用这里的日历判定。自定义日历的日期一改，预览和提醒立刻跟着变。", Style: ui.TypeCaption},
			}},
			ui.Button{Text: "新建自定义日历", Icon: lucide.CalendarPlus, OnPress: s.newCustomCalendar, TestID: "calendar-new"},
			s.calendarList(cx),
			core.Dynamic(func(cx *core.Scope) core.Node { return s.calendarDetail(cx) }),
		},
	}
}

// calendarList is every calendar, with a switch and a row that opens
// its days.
func (s *state) calendarList(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	list := s.calendars.Get()
	if len(list) == 0 {
		return core.Text{Content: "还没有日历", Style: ui.TypeCaption}
	}
	var rows []core.Node
	for _, c := range list {
		calendar := c
		rows = append(rows, core.View{
			TestID: "calendar-row-" + calendar.ID,
			StyleFunc: func() core.Style {
				style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(8, 10)}
				if calendar.ID == s.selectedCalendar.Get() {
					style.Background = colors.Surface()
				}
				return style
			},
			Children: []core.Node{
				ui.ToggleButton{
					Text: calendar.Name + " · " + calendarKindName(calendar.Kind) + " · " + strconv.Itoa(calendar.DateCount()) + " 天",
					On:   func() bool { return s.selectedCalendar.Get() == calendar.ID },
					OnChange: func(on bool) {
						if on {
							s.selectedCalendar.Set(calendar.ID)
						}
					},
					TestID: "calendar-pick-" + calendar.ID,
				},
				core.View{Style: core.Style{FlexGrow: 1}},
				ui.Switch{
					Checked:  func() bool { return s.isCalendarEnabled(calendar.ID) },
					OnChange: func(on bool) { s.setCalendarEnabled(calendar.ID, on) },
					TestID:   "calendar-enabled-" + calendar.ID,
				},
			},
		})
	}
	return core.View{
		TestID: "calendar-list",
		Style:  core.Style{Gap: 2},
		Children: []core.Node{
			core.Text{Content: "可用的日历", Style: ui.TypeCaption},
			core.View{Style: core.Style{Gap: 0}, Children: rows},
		},
	}
}

// calendarDetail is the open calendar's days and the controls to
// change them. Built-in days live in the app's data, so they are
// shown but cannot be edited here.
func (s *state) calendarDetail(cx *core.Scope) core.Node {
	c, ok := s.selectedCalendarData()
	if !ok {
		return core.Text{Content: "选一个日历，看它记了哪些日子。", Style: ui.TypeCaption}
	}
	children := []core.Node{
		ui.FormSection{Title: "日历", Children: []core.Node{
			ui.FormRow{
				Title: "名称",
				Control: ui.Input{
					Value:       func() string { return s.selectedCalendarName() },
					OnChange:    func(text string) { s.setCalendarName(text) },
					Placeholder: "日历名称",
					TestID:      "calendar-name",
				},
			},
		}},
	}
	if c.IsBuiltin() {
		children = append(children, core.Text{
			Content: "内置日历的日子来自应用数据，不能在这里改。",
			Style:   ui.TypeCaption,
		})
	} else {
		children = append(children, s.calendarDayEditor(cx)...)
		children = append(children, ui.Button{
			Text:    "删除这个日历",
			Icon:    lucide.Trash,
			Variant: ui.ButtonDanger,
			OnPress: s.deleteSelectedCalendar,
			TestID:  "calendar-delete",
		})
	}
	return core.View{
		TestID:   "calendar-detail",
		Style:    core.Style{Gap: 10},
		Children: children,
	}
}

// calendarDayEditor is the day picker and the marks already made.
func (s *state) calendarDayEditor(cx *core.Scope) []core.Node {
	c, _ := s.selectedCalendarData()
	days := append([]domain.CalendarDate{}, c.Days...)
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })

	var marks []core.Node
	for _, d := range days {
		day := d
		marks = append(marks, core.View{
			TestID: "calendar-day-" + day.Date,
			Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(6, 8)},
			Children: []core.Node{
				core.Text{Content: day.Date + "  " + day.Name, Style: ui.TypeBody},
				ui.Button{Text: "删", Variant: ui.ButtonGhost, OnPress: func() { s.removeCalendarDay(day.Date) },
					TestID: "calendar-day-remove-" + day.Date},
			},
		})
	}
	return []core.Node{
		ui.FormSection{Title: "标记的日子", Children: []core.Node{
			ui.FormRow{
				Title: "日期",
				Control: ui.Input{
					Value:       s.newCalendarDate.Get,
					OnChange:    s.newCalendarDate.Set,
					Placeholder: "2026-01-09",
					TestID:      "calendar-date-text",
				},
			},
			ui.FormRow{
				Title: "或从日历选",
				Control: ui.DatePicker{
					Value: func() base.DateValue {
						text := s.newCalendarDate.Get()
						at, err := time.ParseInLocation("2006-01-02", text, time.Local)
						if err != nil || text == "" {
							return base.DateValue{}
						}
						return base.DateValue{Start: base.NewDate(at.Year(), at.Month(), at.Day(), base.TimeOfDay{})}
					},
					OnChange: func(v base.DateValue) {
						if !v.IsSet() {
							return
						}
						s.newCalendarDate.Set(fmt.Sprintf("%04d-%02d-%02d", v.Start.Year(), v.Start.Month(), v.Start.Day()))
					},
					Placeholder: "选择日期",
					TestID:      "calendar-date",
				},
			},
			ui.FormRow{
				Title: "叫什么",
				Control: ui.Input{
					Value:       s.newCalendarLabel.Get,
					OnChange:    s.newCalendarLabel.Set,
					Placeholder: "收垃圾、生日…",
					TestID:      "calendar-day-name",
				},
			},
			ui.Button{Text: "加上这一天", OnPress: s.addCalendarDay, TestID: "calendar-day-add"},
		}},
		core.View{TestID: "calendar-days", Style: core.Style{Gap: 2}, Children: marks},
	}
}

func (s *state) isCalendarEnabled(id string) bool {
	for _, c := range s.calendars.Get() {
		if c.ID == id {
			return c.Enabled
		}
	}
	return false
}

func (s *state) setCalendarEnabled(id string, on bool) {
	s.changeSelectedCalendarTo(id, func(c *domain.Calendar) { c.Enabled = on })
}

func (s *state) selectedCalendarName() string {
	c, ok := s.selectedCalendarData()
	if !ok {
		return ""
	}
	return c.Name
}

func (s *state) setCalendarName(name string) {
	s.changeSelectedCalendar(func(c *domain.Calendar) { c.Name = name })
}

// changeSelectedCalendarTo saves a change to a named calendar, which
// may not be the one the pane currently shows.
func (s *state) changeSelectedCalendarTo(id string, change func(*domain.Calendar)) {
	for _, c := range s.calendars.Get() {
		if c.ID != id {
			continue
		}
		c.UpdatedAt = s.now()
		change(&c)
		if err := s.store.SaveCalendar(c); err != nil {
			s.showBanner("保存日历失败", err.Error(), "error")
			return
		}
		s.reloadCalendars()
		return
	}
}

// calendarKindName is the calendar's kind in Chinese.
func calendarKindName(kind string) string {
	switch kind {
	case "gregorian":
		return "公历"
	case "workday":
		return "工作日"
	case "lunar":
		return "农历"
	case "custom":
		return "自定义"
	default:
		return kind
	}
}
