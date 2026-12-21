package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// openSettings brings the settings up in the right pane.
func openSettings(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.Press("id:open-settings")
	app.Settle()
	if !app.Exists("id:settings") {
		t.Fatal("the settings did not open")
	}
}

func TestTheSettingsPickTheDefaultStrength(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openSettings(t, app)
	app.Press("id:setting-level")
	app.Settle()
	app.Press("role:option L1 提示")
	app.Settle()

	// The settings close, and the next reminder made inherits the
	// default the user picked.
	app.Press("id:settings-close")
	app.Settle()
	app.Press("id:new-reminder")
	app.Settle()
	if !app.Exists("text:L1 提示") {
		t.Errorf("a new reminder does not take the default the settings set; the pane holds %v", app.Texts())
	}
}

func TestTheSettingsRememberWhatTheyWereGiven(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openSettings(t, app)
	app.Clear("id:setting-quiet-start")
	app.Settle()
	app.Type("id:setting-quiet-start", "22:15")
	app.Settle()

	app.Press("id:settings-close")
	app.Settle()
	openSettings(t, app)
	if got := app.Find("id:setting-quiet-start").Text; got != "22:15" {
		t.Errorf("the quiet hours start at %q after a round trip, want 22:15", got)
	}
}

func TestTheQuietHoursCanBeTurnedOff(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 22, 30, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	// The user says their night has no office hours to protect.
	openSettings(t, app)
	app.Press("id:setting-quiet")
	app.Settle()
	app.Press("id:settings-close")
	app.Settle()

	// A reminder fires at 23:30, in what would have been the night.
	makeReminder(t, app, "喝水")
	app.FastForward(61 * time.Minute)
	app.Settle()

	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown, want the reminder through", len(app.Notifications))
	}
}

func TestTheEditorKeepsItsPlaceOverTheSettings(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	// Making a reminder opens the editor; the settings do not take the
	// pane while it is up and lose the user's typing.
	app.Press("id:new-reminder")
	app.Settle()
	app.Press("id:open-settings")
	app.Settle()
	if !app.Exists("id:editor") {
		t.Error("the settings took the pane from the editor being edited")
	}
}
