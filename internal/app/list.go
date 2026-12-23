package app

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// listPane is the list of reminders in the middle of the window.
func (s *state) listPane(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		list := s.visible()
		var rows []core.Node
		for _, r := range list {
			rows = append(rows, s.row(cx, r))
		}
		if len(rows) == 0 {
			rows = append(rows, s.emptyList(cx))
		}
		return core.View{
			TestID: "list-pane",
			Style:  core.Style{FlexGrow: 1},
			Children: []core.Node{
				core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					core.View{Style: core.Style{Padding: core.All(16), Gap: 8}, Children: rows},
				}},
			},
		}
	})
}

// emptyList says there is nothing here, and what to do about it.
func (s *state) emptyList(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "empty-list",
		Style:  core.Style{Padding: core.All(32), Gap: 10, AlignItems: core.AlignStart},
		Children: []core.Node{
			core.Text{Content: "这里还没有提醒", Style: ui.TypeTitle},
			core.Text{Content: "点右上角的「新建提醒」，或者按 Ctrl+N。", StyleFunc: func() core.Style {
				return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

// row is one reminder in the list.
func (s *state) row(cx *core.Scope, r domain.Reminder) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "row-" + r.ID,
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
			Padding: core.Symmetric(10, 12), CornerRadius: 10,
		},
		StyleFunc: func() core.Style {
			if s.selected.Get() == r.ID {
				// Selection is the palette's color for a chosen row:
				// readable under both appearances. AccentFill is the
				// buttons' solid accent, dark and heavy as a row's
				// ground.
				return core.Style{Background: colors.Now().Selection}
			}
			return core.Style{}
		},
		OnPress: func(core.PressEvent) {
			s.selected.Set(r.ID)
			s.editing.Set("")
		},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, Gap: 3}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return r.Title }, Style: ui.TypeTitle},
				core.Text{ContentFunc: func() string { return s.rowSubtitle(r) }, StyleFunc: func() core.Style {
					return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
				}},
			}},
			ui.Switch{
				Checked:  func() bool { return r.Enabled },
				OnChange: func(on bool) { s.toggle(r.ID, on) },
				Label:    r.Title,
				TestID:   "toggle-" + r.ID,
			},
			ui.Button{
				Text:    "试提醒",
				Variant: ui.ButtonGhost,
				Size:    ui.SizeSmall,
				OnPress: func() { s.fire(r, s.firesAt(r, s.now()), true) },
				TestID:  "test-" + r.ID,
			},
			ui.IconButton{
				Icon:    lucide.Trash,
				Label:   "删除",
				OnPress: func() { s.deleteReminder(r.ID) },
				TestID:  "delete-" + r.ID,
			},
		},
	}
}

// rowSubtitle is the line under a reminder's title: when it fires, and
// how it says so.
func (s *state) rowSubtitle(r domain.Reminder) string {
	now := s.now()
	at, ok := r.NextAt(now)
	moment := "未设置时间"
	if ok {
		moment = domain.FormatMoment(now, at)
	}
	parts := []string{moment}
	if !r.Rule.IsRepeating() && !r.FiredAt.IsZero() {
		parts = append(parts, "已触发")
	} else if !r.Enabled {
		parts = append(parts, "已暂停")
	} else if !ok {
		parts = append(parts, "不再触发")
	}
	if names := r.ChannelNames(); len(names) > 0 {
		parts = append(parts, names[0])
	}
	return strings.Join(parts, " · ")
}

// rightPane is the panel at the end of the window: the editor when a
// reminder is being made or changed, and the detail of the selected one
// otherwise.
func (s *state) rightPane(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch {
		case s.settingsOpen.Get():
			s.diag("rightPane: settings")
			return s.settingsView(cx)
		case s.calendarOpen.Get():
			s.diag("rightPane: calendars")
			return s.calendarView(cx)
		case s.editing.Get() != "":
			s.diag("rightPane: editor %q", s.editing.Get())
			// The editor's controls read the draft. If those reads were
			// tracked by this region, every keystroke would tear down and
			// rebuild the whole pane, taking the keyboard focus out of
			// the field being typed into. The editor's own smaller
			// regions handle the changes they need to show.
			return core.Untracked(cx, func() core.Node { return s.editor(cx) })
		default:
			s.diag("rightPane: detail")
			return s.detail(cx)
		}
	})
}

// testNext fires the soonest reminder, to show what one looks like.
func (s *state) testNext() {
	list := s.all()
	if len(list) == 0 {
		s.showBanner("没有提醒可试", "先新建一条提醒。", "warn")
		return
	}
	now := s.now()
	soonest, soonestAt := list[0], time.Time{}
	if at, ok := list[0].NextAt(now); ok {
		soonestAt = at
	}
	for _, r := range list {
		at, ok := r.NextAt(now)
		if !ok {
			continue
		}
		if soonestAt.IsZero() || at.Before(soonestAt) {
			soonest, soonestAt = r, at
		}
	}
	s.fire(soonest, soonestAt, true)
}
