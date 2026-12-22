package app

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// startAppOn runs the app on a named platform, so the tier rules can be
// exercised through the real window instead of only as pure functions.
func startAppOn(t *testing.T, start time.Time, env core.Environment) *nsgotest.App {
	t.Helper()
	clock := core.NewManualClock(start)
	app := nsgotest.StartApp(t, App, nsgotest.Clock(clock), nsgotest.Environment(env))
	app.Resize(1200, 800)
	app.Settle()
	return app
}

func TestSettingsShowSystemPanel(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.Press("id:open-settings")
	app.Settle()

	if !app.Exists("id:system-panel") {
		t.Fatalf("the settings have no system panel; window: %v", app.Texts())
	}
	if !app.Exists("id:setting-launch") {
		t.Errorf("no login switch; window: %v", app.Texts())
	}
	if !app.Exists("id:notification-selftest") {
		t.Errorf("no notification self-test; window: %v", app.Texts())
	}
	if !app.Exists("text:Tier 1") {
		t.Errorf("the tier is not shown; window: %v", app.Texts())
	}
}

func TestEditorChannelsDropOnWayland(t *testing.T) {
	wayland := startAppOn(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local),
		core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, DisplayServer: "wayland"})
	windows, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	wayland.Press("id:new-reminder")
	wayland.Settle()
	windows.Press("id:new-reminder")
	windows.Settle()

	for _, tc := range []struct {
		app   *nsgotest.App
		id    string
		want  bool
		where string
	}{
		{wayland, "id:channel-fullscreen", false, "Wayland"},
		{wayland, "id:channel-hud", false, "Wayland"},
		{wayland, "id:channel-desktop_card", true, "Wayland"},
		{wayland, "id:channel-system_notification", true, "Wayland"},
		{windows, "id:channel-fullscreen", true, "Windows"},
		{windows, "id:channel-hud", true, "Windows"},
	} {
		got := tc.app.Exists(tc.id)
		if got != tc.want {
			t.Errorf("%s: %s present = %v, want %v", tc.where, tc.id, got, tc.want)
		}
	}
}

func TestWaylandSettingsExplainFallback(t *testing.T) {
	app := startAppOn(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local),
		core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, DisplayServer: "wayland"})
	app.Press("id:open-settings")
	app.Settle()

	if !app.Exists("text:Tier 3") {
		t.Errorf("the tier is not shown; window: %v", app.Texts())
	}
	found := false
	for _, text := range app.Texts() {
		if strings.Contains(text, "Wayland") {
			found = true
		}
	}
	if !found {
		t.Errorf("the Wayland fallback is not explained; window: %v", app.Texts())
	}
}

func TestNotificationSelfTestSends(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.Press("id:open-settings")
	app.Settle()
	app.Press("id:notification-selftest")
	app.Settle()

	// The result shows in the panel, not across the top of the window.
	if !app.Exists("text:已发出一条自检通知，到系统通知里找找它。") {
		t.Errorf("the self-test gave no feedback; window: %v", app.Texts())
	}
}

// The self-test must never put a notice across the top of the window:
// the banner sat where the settings' close button is, and left the
// settings impossible to leave. Its result now shows in the panel,
// and the settings keep working.
func TestSettingsStayUsableAfterSelfTest(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.Press("id:open-settings")
	app.Settle()
	app.Press("id:notification-selftest")
	app.Settle()

	if !app.Exists("text:已发出一条自检通知，到系统通知里找找它。") {
		t.Errorf("the self-test did not report in the panel; window: %v", app.Texts())
	}
	app.Press("id:settings-close")
	app.Settle()
	if app.Exists("id:settings") {
		t.Errorf("the settings would not close after a self-test; window: %v", app.Texts())
	}
}
