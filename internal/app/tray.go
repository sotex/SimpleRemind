package app

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/simpleremind/app/internal/domain"
)

// tray is the app's icon in the system tray, and the menu under it.
//
// The menu is built each time it opens, so what it says about the next
// reminder is true at that moment.
func (s *state) tray(app *core.Scope) {
	desktop.NewTray(app, desktop.TrayOptions{
		Tooltip: "简单提醒",
		Width:   44,
		View:    func(cx *core.Scope) core.Node { return s.trayIcon(cx) },
		Menu:    s.trayMenu,
	})
}

// trayIcon draws the bell and how many reminders are waiting.
func (s *state) trayIcon(cx *core.Scope) core.Node {
	return core.View{
		Class: "flex-row items-center justify-center gap-1 h-full",
		Children: []core.Node{
			core.Icon{SVG: lucide.Bell(), StyleFunc: func() core.Style {
				c := core.RGB(0x000000)
				if cx.Dark() {
					c = core.RGB(0xffffff)
				}
				return core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: c}
			}},
			core.Text{
				Class: "text-xs font-semibold text-black dark:text-white",
				ContentFunc: func() string {
					n := s.sched.Pending()
					if n == 0 {
						return ""
					}
					return strconv.Itoa(n)
				},
			},
		},
	}
}

// trayMenu is the menu under the tray icon.
func (s *state) trayMenu() []desktop.MenuItem {
	var items []desktop.MenuItem

	// What is next, and how long until then.
	if r, at, ok := s.sched.NextReminder(); ok {
		items = append(items,
			desktop.MenuItem{Label: "下一次：" + r.Title, Disabled: true},
			desktop.MenuItem{Label: domain.FormatMoment(s.now(), at) + " · " + domain.FormatCountdown(at, s.now()), Disabled: true},
		)
	} else {
		items = append(items, desktop.MenuItem{Label: "没有待提醒", Disabled: true})
	}
	if s.paused.Get() {
		items = append(items, desktop.MenuItem{Label: "已暂停全部提醒", Disabled: true})
	}
	items = append(items, desktop.MenuItem{Separator: true})

	// What the user does most.
	items = append(items,
		desktop.MenuItem{
			Label:    "暂停全部提醒",
			OnSelect: func() { s.setPaused(!s.paused.Get()) },
		},
		desktop.MenuItem{Label: "立即试提醒", OnSelect: s.testNext},
		desktop.MenuItem{Label: "新建提醒", Shortcut: "mod+n", OnSelect: func() {
			s.newReminder()
			s.showMainWindow()
		}},
	)
	items = append(items, desktop.MenuItem{Separator: true})
	items = append(items,
		desktop.MenuItem{Label: "打开主窗口", Shortcut: "mod+,", OnSelect: s.showMainWindow},
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: "退出", Role: desktop.MenuQuit},
	)
	return items
}
