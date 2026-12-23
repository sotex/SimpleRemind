package app

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/simpleremind/app/internal/domain"
)

// trayIconPNG is the app's own icon, shrunk to the tray's size by
// tools/mkicon, so the tray draws the bell the user knows from the
// desktop and taskbar instead of a vector twin of it.
//
//go:embed tray/icon.png
var trayIconPNG []byte

// tray is the app's icon in the system tray, and the menu under it.
//
// The icon is the app's own PNG rather than a drawn view: the tray
// rasterizes a view the moment it mounts, before any bitmap inside it
// has decoded, so an Image in the view came out blank; a vector icon
// drew fine, but the app's bell is what the user knows. What is
// waiting shows on the taskbar badge and in the window, not here.
//
// The menu is built each time it opens, so what it says about the next
// reminder is true at that moment.
func (s *state) tray(app *core.Scope) {
	desktop.NewTray(app, desktop.TrayOptions{
		Tooltip: "简单提醒",
		Icon:    trayIconPNG,
		Menu:    s.trayMenu,
	})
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
