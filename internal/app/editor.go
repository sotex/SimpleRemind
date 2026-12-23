package app

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// editor is the form that makes and changes a reminder.
//
// Its fields are bound to the draft, so what the user types is what gets
// written when they save.
func (s *state) editor(cx *core.Scope) core.Node {
	return core.View{
		TestID: "editor",
		Style:  core.Style{FlexGrow: 1},
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{FlexGrow: 1},
				// The editor rebuilds wholesale as its fields change,
				// and a fresh scroll view starts at the top; start
				// where the user was instead.
				ContentOffset: core.Point{Y: s.savedEditorScroll()},
				OnScroll:      s.rememberEditorScroll,
				Children: []core.Node{
				core.View{Style: core.Style{Padding: core.All(20), Gap: 18}, Children: []core.Node{
					core.Text{ContentFunc: s.editorTitle, Style: ui.TypeHeading},

					ui.FormSection{Title: "内容", Children: []core.Node{
						ui.FormRow{
							Title:   "标题",
							Control: s.titleField(),
						},
						ui.FormRow{
							Title:   "备注",
							Control: s.noteField(),
						},
					}},

					ui.FormSection{
						Title:  "时间",
						Footer: "可以直接说一句话，或用下面的可视化控件；改完下面会列出接下来会提醒的几次。",
						Children: []core.Node{
							s.smartInputPanel(cx),
							s.ruleBuilder(cx),
						},
					},

					s.calendarConditions(cx),

					ui.FormSection{Title: "触发预览", Children: []core.Node{
						s.previewPanel(cx),
					}},

					ui.FormSection{Title: "提醒方式", Children: s.channelRows()},

					ui.FormSection{Title: "打扰强度", Children: []core.Node{
						ui.FormRow{
							Title:   "最多打扰到",
							Detail:  "提醒不会比这更打断你",
							Control: s.levelField(),
						},
					}},

					s.editorButtons(cx),
				}},
			}},
		},
	}
}

// editorTitle is what the editor is making or changing.
func (s *state) editorTitle() string {
	if s.editing.Get() == "new" {
		return "新建提醒"
	}
	return "编辑提醒"
}

// titleField is the reminder's name.
func (s *state) titleField() core.Node {
	return ui.Input{
		Value:       func() string { return s.draft.Get().Title },
		OnChange:    func(text string) { s.editDraft(func(d *domain.Reminder) { d.Title = text }) },
		Placeholder: "喝水、开会、收垃圾…",
		TestID:      "field-title",
	}
}

// noteField is the reminder's note.
func (s *state) noteField() core.Node {
	return ui.Input{
		Value:       func() string { return s.draft.Get().Note },
		OnChange:    func(text string) { s.editDraft(func(d *domain.Reminder) { d.Note = text }) },
		Placeholder: "可选",
		Multiline:   true,
		TestID:      "field-note",
	}
}

// dateField is the day the reminder fires on.
func (s *state) dateField() core.Node {
	return ui.DatePicker{
		Value: func() base.DateValue {
			at := s.draft.Get().Rule.Moment().Local()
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
				at := d.Rule.Moment().Local()
				hour, minute, second := at.Hour(), at.Minute(), at.Second()
				if at.IsZero() {
					hour, minute, second = 9, 0, 0
				}
				d.Rule.At = time.Date(v.Start.Year(), v.Start.Month(), v.Start.Day(),
					hour, minute, second, 0, time.Local).UTC()
			})
		},
		Placeholder: "选择日期",
		TestID:      "field-date",
	}
}

// timeField is the hour the reminder fires at.
func (s *state) timeField() core.Node {
	return ui.TimeField{
		HourCycle: base.HourCycle23,
		Value: func() base.TimeOfDay {
			at := s.draft.Get().Rule.Moment().Local()
			return base.TimeOfDay{Hour: at.Hour(), Minute: at.Minute(), Second: at.Second()}
		},
		OnChange: func(v base.TimeOfDay) {
			s.editDraft(func(d *domain.Reminder) {
				at := d.Rule.Moment().Local()
				year, month, day := at.Year(), at.Month(), at.Day()
				if at.IsZero() {
					year, month, day = s.now().Date()
				}
				d.Rule.At = time.Date(year, month, day, v.Hour, v.Minute, v.Second, 0, time.Local).UTC()
			})
		},
		TestID: "field-time",
	}
}

// channelRows are the ways the reminder may reach the user, one row
// each.
func (s *state) channelRows() []core.Node {
	var rows []core.Node
	for _, id := range s.profile.AvailableChannels() {
		c, ok := domain.ChannelByID(id)
		if !ok {
			continue
		}
		channel := c
		rows = append(rows, ui.FormRow{
			Title:  channel.Name,
			Detail: channel.Note,
			Control: ui.Checkbox{
				Checked:  func() bool { return s.draft.Get().HasChannel(channel.ID) },
				OnChange: func(on bool) { s.toggleChannel(channel.ID, on) },
				TestID:   "channel-" + channel.ID,
			},
		})
	}
	return rows
}

// levelField is how far the reminder may interrupt.
func (s *state) levelField() core.Node {
	options := make([]ui.Option[int], 0, len(domain.LevelNames))
	for i, name := range domain.LevelNames {
		options = append(options, ui.Option[int]{Value: i, Label: name})
	}
	return ui.Select[int]{
		Options: options,
		Value:   func() int { return int(s.draft.Get().MaxLevel) },
		OnChange: func(v int) {
			s.editDraft(func(d *domain.Reminder) { d.MaxLevel = domain.Level(v) })
		},
		TestID: "field-level",
	}
}

// editorButtons are the form's buttons.
func (s *state) editorButtons(cx *core.Scope) core.Node {
	return core.View{
		TestID: "editor-buttons",
		Style:  core.Style{Direction: core.Row, Gap: 8},
		Children: []core.Node{
			ui.Button{Text: "保存", Variant: ui.ButtonPrimary, OnPress: s.saveDraft, TestID: "save"},
			ui.Button{Text: "取消", Variant: ui.ButtonGhost, OnPress: s.cancelEdit, TestID: "cancel"},
			core.View{Style: core.Style{FlexGrow: 1}},
			ui.Button{
				Text:    "删除",
				Variant: ui.ButtonDanger,
				OnPress: func() { s.deleteReminder(s.draft.Get().ID) },
				TestID:  "delete",
			},
		},
	}
}

// editDraft changes the reminder being edited.
func (s *state) editDraft(change func(*domain.Reminder)) {
	d := s.draft.Get()
	change(&d)
	s.draft.Set(d)
}

// savedEditorScroll is where the editor's scroll view sat, when it sat
// there for the reminder now being edited; a different reminder starts
// at the top.
func (s *state) savedEditorScroll() core.Points {
	if s.editorScrollFor != s.editing.Get() {
		return 0
	}
	return s.editorScrollAt.Y
}

// rememberEditorScroll keeps the editor's scroll position for the next
// rebuild, which typing causes every few keystrokes.
func (s *state) rememberEditorScroll(ev core.ScrollEvent) {
	s.editorScrollAt = ev.Offset
	s.editorScrollFor = s.editing.Get()
}

// forgetEditorScroll drops the saved position, for the editor leaving:
// the next one, even for the same reminder, starts at the top.
func (s *state) forgetEditorScroll() {
	s.editorScrollAt = core.Point{}
	s.editorScrollFor = ""
}

// toggleChannel turns one channel on or off for the reminder being
// edited.
func (s *state) toggleChannel(id string, on bool) {
	s.editDraft(func(d *domain.Reminder) {
		if on {
			if !d.HasChannel(id) {
				d.Channels = append(d.Channels, id)
			}
			return
		}
		kept := d.Channels[:0]
		for _, c := range d.Channels {
			if c != id {
				kept = append(kept, c)
			}
		}
		d.Channels = kept
	})
}
