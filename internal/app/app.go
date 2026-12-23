package app

import (
	"path/filepath"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/simpleremind/app/internal/platform"
	"github.com/simpleremind/app/internal/store"
)

// Run starts the app.
func Run() {
	// 160 + 420 + 540: the sidebar, the list and the detail pane's
	// default widths, so the middle column starts at 420 points.
	nsgo.Run(App, nsgo.WindowSize(1120, 700))
}

// App opens the app's window, its tray icon and its clock. NSGo calls it
// once, in the app's own scope, which every window shares.
func App(app *core.Scope) {
	// Closing the window leaves the app in its tray rather than ending
	// it: the app ends when the user says so.
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)

	st, err := newState(app)
	if err != nil {
		showStartupError(app, err)
		return
	}

	st.tray(app)
	st.shortcuts(app)
	platform.OnNotificationAction(app, st.onNotificationAction)
	platform.OnNotificationPress(app, st.onNotificationPress)
	nsgo.SetMainView(app, st.root)
	st.keepTheWindow()
	st.start(app)
	st.tidy()

	// The app is ending: let go of the file, so that it may be copied.
	app.Cleanup(func() { st.store.Close() })
}

// storePath is where the app keeps its one file of data.
func storePath(app *core.Scope) string {
	return filepath.Join(platform.DataDir(app), store.FileName)
}

// shortcuts binds the keys the app answers to, and the one that works
// while another app has the focus.
func (s *state) shortcuts(app *core.Scope) {
	// Alt-Space opens and hides the window from anywhere.
	platform.RegisterHotKey(app, "alt+space", s.toggleMainWindow)
}

// keepTheWindow hides the main window instead of closing it, so that the
// tray can bring it back.
func (s *state) keepTheWindow() {
	w := s.app.MainWindow()
	if w == nil {
		return
	}
	w.OnClosing(s.app, func(e *core.WindowClosing) {
		e.Cancel()
		w.Hide()
	})
}

// showMainWindow brings the window up.
func (s *state) showMainWindow() {
	if w := s.app.MainWindow(); w != nil {
		w.Show()
		w.Focus()
	}
}

// toggleMainWindow brings the window up, or puts it away when it is up.
func (s *state) toggleMainWindow() {
	w := s.app.MainWindow()
	if w == nil {
		return
	}
	if w.Visible() {
		w.Hide()
		return
	}
	w.Show()
	w.Focus()
}

// start runs the app's clock: every second it asks the scheduler what is
// due, and it fires what it is told.
func (s *state) start(cx *core.Scope) {
	var arm func()
	arm = func() {
		cx.AfterFunc(time.Second, func() {
			s.tick(s.now())
			arm()
		})
	}
	arm()
}

// tidy clears out what the app no longer keeps: the occurrences older
// than a month, since the app shows no history.
func (s *state) tidy() {
	if err := s.store.CleanupOccurrences(s.now().AddDate(0, 0, -30)); err != nil {
		s.showBanner("清理失败", err.Error(), "error")
	}
}

// showStartupError says the app cannot start, in a window of its own.
func showStartupError(app *core.Scope, err error) {
	desktop.OpenWindow(app, desktop.WindowOptions{Title: "简单提醒 · 无法启动", Width: 560, Height: 240},
		func(cx *core.Scope) core.Node {
			return core.View{TestID: "startup-error", Style: core.Style{Padding: core.All(24), Gap: 12}, Children: []core.Node{
				core.Text{Content: "简单提醒无法启动", Role: core.RoleHeader},
				core.Text{Content: err.Error()},
				core.Text{Content: "数据文件在：" + storePath(app)},
			}}
		})
}
