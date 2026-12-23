package app

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// root is the main window: the filters at the left, the reminders in the
// middle, and the selected one's detail or editor at the right.
func (s *state) root(cx *core.Scope) core.Node {
	// Touch screens get controls sized for a finger, and small windows
	// their own forms.
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto})
	colors := ui.ColorsOf(cx)

	// The keys the window answers to.
	cx.OnKeyWith("mod+n", core.KeyOptions{YieldsToMenu: true}, func() {
		s.newReminder()
		s.showMainWindow()
	})
	cx.OnKeyWith("mod+t", core.KeyOptions{YieldsToMenu: true}, s.testNext)
	cx.OnKeyWith("mod+,", core.KeyOptions{YieldsToMenu: true}, s.showMainWindow)

	return core.View{
		TestID: "root",
		Style:  core.Style{FlexGrow: 1, Background: colors.Background(), Color: colors.Text()},
		Children: []core.Node{
			ui.SidebarShell{
				Variant:       ui.SidebarShellPlain,
				Sidebar:       []core.Node{s.sidebar(cx)},
				SidebarFooter: []core.Node{s.sidebarFooter(cx)},
				// 160 / 420 / 540 across the window's 1120 default
				// width: the list column takes what is left.
				DefaultWidth: 160,
				MinWidth:     160,
				// The banner lives above the list, not above the whole
				// window: at the very top it sat where the settings'
				// and editor's close buttons are, and both its own
				// close button and the layout shift it caused made
				// those buttons unusable while a notice was up.
				Content:   []core.Node{s.bannerBar(cx), s.listPane(cx)},
				Right:     []core.Node{s.rightPane(cx)},
				RightOpen: func() bool { return true },
				// RightWidth stays unset on purpose: a set width pins the
				// pane and its drag handle only reports, never moves. With
				// it unset the shell keeps the width itself and the handle
				// works; these three are the default and the bounds.
				RightDefaultWidth: 540,
				RightMinWidth:     320,
				RightMaxWidth:     560,
				Header:            []core.Node{s.header(cx)},
				Actions:           []core.Node{s.newButton(cx)},
			},
		},
	}
}

// header is the title above the list.
func (s *state) header(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "header",
		Style:  core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
		Children: []core.Node{
			core.Text{Content: "简单提醒", Style: ui.TypeHeading},
			core.Text{ContentFunc: s.headerSubtitle, StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

// headerSubtitle is what is waiting and what is held back.
func (s *state) headerSubtitle() string {
	pending := s.sched.Pending()
	paused := s.paused.Get()
	switch {
	case paused:
		return "已暂停全部提醒"
	case pending == 0:
		return "没有待提醒"
	default:
		return strconv.Itoa(pending) + " 条待提醒"
	}
}

// newButton makes a reminder.
func (s *state) newButton(cx *core.Scope) core.Node {
	return ui.Button{
		Text:    "新建提醒",
		Icon:    lucide.Plus,
		OnPress: s.newReminder,
		TestID:  "new-reminder",
	}
}

// sidebar is the list of filters.
func (s *state) sidebar(cx *core.Scope) core.Node {
	return ui.Sidebar{
		TestID: "sidebar",
		Sections: []ui.SidebarSection{{
			Title: "提醒",
			Items: []ui.SidebarItem{
				s.sidebarItem(cx, filterAll, "全部", lucide.ListTodo),
				s.sidebarItem(cx, filterEnabled, "已启用", lucide.Check),
				s.sidebarItem(cx, filterPaused, "已暂停", lucide.Pause),
				s.sidebarItem(cx, filterFired, "已触发", lucide.CircleAlert),
			},
		}},
		Selected: s.filter.Get,
		OnSelect: s.filter.Set,
	}
}

// sidebarItem is one filter, with how many reminders it holds.
func (s *state) sidebarItem(cx *core.Scope, id, label string, icon func() *core.SVG) ui.SidebarItem {
	colors := ui.ColorsOf(cx)
	return ui.SidebarItem{
		ID:   id,
		Text: label,
		Icon: icon,
		Trailing: core.Text{
			ContentFunc: func() string { return strconv.Itoa(s.counts()[id]) },
			StyleFunc: func() core.Style {
				return core.Style{FontSize: 11, Color: colors.Muted()}
			},
		},
	}
}

// sidebarFooter holds the app's one switch that touches everything,
// and the door to the settings.
func (s *state) sidebarFooter(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "sidebar-footer",
		Style:  core.Style{Padding: core.All(12), Gap: 10},
		Children: []core.Node{
			// ui.Switch's Label is only for assistive technology, so the
			// switch needs a visible caption next to it.
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					core.Text{Content: "全暂停", StyleFunc: func() core.Style {
						return ui.TypeLabel.Merge(core.Style{Color: colors.Text(), FlexShrink: core.Shrink(1)})
					}},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Switch{
						Checked:  s.paused.Get,
						OnChange: s.setPaused,
						Label:    "全暂停",
						TestID:   "pause-all",
					},
				},
			},
			ui.Button{
				Text:    "日历",
				Icon:    lucide.Calendar,
				Variant: ui.ButtonGhost,
				OnPress: s.toggleCalendars,
				TestID:  "open-calendars",
			},
			ui.Button{
				Text:    "设置",
				Icon:    lucide.Settings,
				Variant: ui.ButtonGhost,
				OnPress: s.toggleSettings,
				TestID:  "open-settings",
			},
		},
	}
}

// bannerBar is the notice across the top of the window.
func (s *state) bannerBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool { return s.banner.Get().Title != "" },
		Then: func(cx *core.Scope) core.Node {
			b := s.banner.Get()
			tone := colors.Info()
			switch b.Tone {
			case "warn":
				tone = colors.Warn()
			case "error":
				tone = colors.Danger()
			}
			return core.View{
				TestID: "banner",
				Style: core.Style{
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
					Padding: core.Symmetric(8, 16),
				},
				StyleFunc: func() core.Style {
					return core.Style{Background: ui.Alpha(tone, 0.14)}
				},
				Children: []core.Node{
					core.Icon{SVG: lucide.CircleAlert(), StyleFunc: func() core.Style {
						return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: tone}
					}},
					core.Text{Content: b.Title, Style: ui.TypeLabel},
					core.Text{Content: b.Body, StyleFunc: func() core.Style {
						return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
					}},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.IconButton{
						Icon:    lucide.X,
						Label:   "关闭",
						OnPress: s.clearBanner,
						TestID:  "banner-close",
					},
				},
			}
		},
	}
}
