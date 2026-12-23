package app

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// calendarConditions are the chips that say which days a rule may
// fire on. They write into the same CalendarFilters the engine reads,
// so a chip and a preview can never disagree.
func (s *state) calendarConditions(cx *core.Scope) core.Node {
	// The lunar-date inputs appear only when the lunar chip is on.
	// A boolean memo keeps this region from rebuilding on every
	// keystroke elsewhere in the editor: rebuilding a field drops the
	// keyboard focus out of it.
	lunarOn := core.NewMemo(cx, func() bool {
		_, ok := s.lunarFilter()
		return ok
	})
	chips := core.Dynamic(func(cx *core.Scope) core.Node {
		items := []core.Node{
			s.filterChip("仅工作日", "workday", "workday", "calcond-workday"),
			s.filterChip("跳过节假日", "exclude", "holiday", "calcond-holiday"),
			s.filterChip("仅周末", "weekend", "weekend", "calcond-weekend"),
			ui.ToggleButton{
				Text:     "农历某天",
				On:       func() bool { _, ok := s.lunarFilter(); return ok },
				OnChange: func(on bool) { s.toggleLunarFilter(on) },
				TestID:   "calcond-lunar",
			},
		}
		if lunarOn.Get() {
			items = append(items,
				ui.NumberInput{
					Value: func() float64 {
						lunar, _ := s.lunarFilter()
						return float64(lunar.Lunar.Month)
					},
					OnChange: func(v float64) {
						lunar, _ := s.lunarFilter()
						s.setLunarFilter(int(v), lunar.Lunar.Day)
					},
					Min: 1, Max: 12, Step: 1, Precision: 0,
					TestID: "calcond-lunar-month",
				},
				core.Text{Content: "月"},
				ui.NumberInput{
					Value: func() float64 {
						lunar, _ := s.lunarFilter()
						return float64(lunar.Lunar.Day)
					},
					OnChange: func(v float64) {
						lunar, _ := s.lunarFilter()
						s.setLunarFilter(lunar.Lunar.Month, int(v))
					},
					Min: 1, Max: 30, Step: 1, Precision: 0,
					TestID: "calcond-lunar-day",
				},
				core.Text{Content: "日"},
			)
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6, Wrap: core.Wrap}, Children: items}
	})

	children := []core.Node{
		chips,
		s.customCalendarField(),
		core.Text{ContentFunc: s.describeCalendarConditions, Style: ui.TypeCaption},
	}
	return ui.FormSection{
		Title:    "日历条件",
		Footer:   "“仅…”之间是或，满足其一即触发；排除条件是并且，命中任一就不触发。留空则只看时间节奏。",
		Children: children,
	}
}

// filterChip is one on/off condition. The label is the kind's own
// wording, so the chip and the rule's description agree.
func (s *state) filterChip(label, match, kind, testID string) core.Node {
	return ui.ToggleButton{
		Text: label,
		On:   func() bool { return s.hasFilter(match, kind, "") },
		OnChange: func(on bool) {
			s.toggleFilter(domain.CalendarFilter{Mode: modeOf(match), Kind: kind, Match: match}, on)
		},
		TestID: testID,
	}
}

// modeOf says whether a match keeps or drops days.
func modeOf(match string) string {
	if match == "exclude" || match == "holiday" {
		return "exclude"
	}
	return "include"
}

// filterKey identifies one condition. A chip owns one key, so turning
// it on twice cannot stack contradictory filters.
func filterKey(f domain.CalendarFilter) string {
	return f.Kind + "|" + f.Match + "|" + f.ID
}

func (s *state) hasFilter(match, kind, id string) bool {
	want := filterKey(domain.CalendarFilter{Kind: kind, Match: match, ID: id})
	for _, f := range s.draft.Get().Rule.CalendarFilters {
		if filterKey(f) == want {
			return true
		}
	}
	return false
}

// toggleFilter adds or removes one condition, keeping the rest.
func (s *state) toggleFilter(f domain.CalendarFilter, on bool) {
	s.editDraft(func(d *domain.Reminder) {
		key := filterKey(f)
		kept := make([]domain.CalendarFilter, 0, len(d.Rule.CalendarFilters)+1)
		for _, old := range d.Rule.CalendarFilters {
			if filterKey(old) != key {
				kept = append(kept, old)
			}
		}
		if on {
			kept = append(kept, f)
		}
		d.Rule.CalendarFilters = kept
	})
}

// lunarFilter is the rule's lunar-date condition, if it has one.
func (s *state) lunarFilter() (domain.CalendarFilter, bool) {
	for _, f := range s.draft.Get().Rule.CalendarFilters {
		if f.Match == "lunarDate" {
			return f, true
		}
	}
	return domain.CalendarFilter{}, false
}

func (s *state) toggleLunarFilter(on bool) {
	if !on {
		s.toggleFilter(domain.CalendarFilter{Mode: "include", Kind: "lunar", Match: "lunarDate"}, false)
		return
	}
	s.editDraft(func(d *domain.Reminder) {
		for _, f := range d.Rule.CalendarFilters {
			if f.Match == "lunarDate" {
				return
			}
		}
		d.Rule.CalendarFilters = append(d.Rule.CalendarFilters, domain.CalendarFilter{
			Mode: "include", Kind: "lunar", Match: "lunarDate",
			Lunar: &domain.LunarCond{Month: 8, Day: 15},
		})
	})
}

func (s *state) setLunarFilter(month, day int) {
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
		for i := range d.Rule.CalendarFilters {
			f := &d.Rule.CalendarFilters[i]
			if f.Match != "lunarDate" {
				continue
			}
			if f.Lunar == nil {
				f.Lunar = &domain.LunarCond{}
			}
			f.Lunar.Month = month
			f.Lunar.Day = day
		}
	})
}

// customCalendarField picks a calendar the user made. The condition
// is an include: the rule fires on the days the calendar marks.
func (s *state) customCalendarField() core.Node {
	options := []ui.Option[string]{{Value: "", Label: "不使用自定义日历"}}
	for _, c := range s.calendars.Get() {
		if c.Kind == "custom" && c.Enabled {
			options = append(options, ui.Option[string]{Value: c.ID, Label: c.Name})
		}
	}
	return ui.FormRow{
		Title:  "自定义日历",
		Detail: "只在这些日历标记的日子触发",
		Control: ui.Select[string]{
			Options: options,
			Value:   s.selectedCustomCalendar,
			OnChange: func(id string) {
				s.editDraft(func(d *domain.Reminder) {
					kept := make([]domain.CalendarFilter, 0, len(d.Rule.CalendarFilters)+1)
					for _, f := range d.Rule.CalendarFilters {
						if f.Match != "exactDate" || f.ID == "" {
							kept = append(kept, f)
						}
					}
					if id != "" {
						kept = append(kept, domain.CalendarFilter{
							Mode: "include", Kind: "custom", Match: "exactDate", ID: id,
						})
					}
					d.Rule.CalendarFilters = kept
				})
			},
			TestID: "calcond-calendar",
		},
	}
}

// selectedCustomCalendar is the calendar the draft names, if any.
func (s *state) selectedCustomCalendar() string {
	for _, f := range s.draft.Get().Rule.CalendarFilters {
		if f.Match == "exactDate" && f.ID != "" {
			return f.ID
		}
	}
	return ""
}

// describeCalendarConditions says what the chips amount to, in the
// same words the rule's own description uses.
func (s *state) describeCalendarConditions() string {
	filters := s.draft.Get().Rule.CalendarFilters
	var labels []string
	for _, f := range filters {
		if f.Matches() {
			labels = append(labels, f.Label())
		}
	}
	if len(labels) == 0 {
		return "没有日历条件"
	}
	return "条件：" + strings.Join(labels, "、")
}
