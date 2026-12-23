package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// startApp runs the app in the test's harness, with a clock the test
// moves by hand.
//
// The harness needs the app's platform named: without one it runs
// headless in no window at all, where the channels' cards, banners,
// pet and full screen cannot come up. The app is a Windows app, so the
// tests say Windows.
func startApp(t *testing.T, start time.Time) (*nsgotest.App, *core.ManualClock) {
	t.Helper()
	clock := core.NewManualClock(start)
	app := nsgotest.StartApp(t, App, nsgotest.Clock(clock),
		nsgotest.Environment(core.Environment{OS: core.OSWindows}))
	// The window is a desktop's size: the app shows its three columns
	// side by side, and a narrow window would show one at a time.
	app.Resize(1200, 800)
	app.Settle()
	return app, clock
}

// makeReminder makes a reminder through the window and gives it a name.
func makeReminder(t *testing.T, app *nsgotest.App, title string) {
	t.Helper()
	app.Press("id:new-reminder")
	app.Settle()
	if !app.Exists("id:editor") {
		t.Fatal("the editor did not open")
	}
	typeText(t, app, "id:field-title", title)
	app.Settle()
	app.Press("id:save")
	app.Settle()
}

func TestTheWindowOpensEmpty(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	if !app.Exists("id:sidebar") {
		t.Fatal("the window has no sidebar")
	}
	if !app.Exists("id:list-pane") {
		t.Fatal("the window has no list")
	}
	if !app.Exists("text:这里还没有提醒") {
		t.Errorf("the list does not say it is empty; it holds %v", app.Texts())
	}
}

func TestTheWindowMakesAReminder(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminder(t, app, "喝水")

	if app.Exists("id:editor") {
		t.Error("the editor stayed open after saving")
	}
	if !app.Exists("text:喝水") {
		t.Errorf("the list does not show the reminder; it holds %v", app.Texts())
	}
	// The reminder is in the list, and the list says when it fires.
	if !app.Exists("text:今天 10:00") {
		t.Errorf("the list does not say when it fires; it holds %v", app.Texts())
	}
}

func TestAReminderFiresWhenItsTimeComes(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminder(t, app, "喝水")
	if app.Exists("text:已触发 ·") {
		t.Fatal("the reminder fired before its time")
	}

	// The clock reaches the reminder's hour.
	app.FastForward(61 * time.Minute)
	app.Settle()

	if !app.Exists("text:已触发 ·") {
		t.Errorf("the reminder did not fire; the list holds %v", app.Texts())
	}
}

func TestAPausedReminderDoesNotFire(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	if !app.Exists("text:全暂停") {
		t.Errorf("the pause switch has no visible label; the window holds %v", app.Texts())
	}
	makeReminder(t, app, "喝水")

	// The app's one switch holds every reminder back.
	app.Press("id:pause-all")
	app.Settle()

	app.FastForward(61 * time.Minute)
	app.Settle()

	if app.Exists("text:已触发 ·") {
		t.Error("a paused reminder fired")
	}
}

func TestAReminderShowsASystemNotification(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	// The system lets the app show notifications.
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	makeReminder(t, app, "喝水")
	app.FastForward(61 * time.Minute)
	app.Settle()

	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown, want one", len(app.Notifications))
	}
	n := app.Notifications[0]
	if n.Title != "喝水" {
		t.Errorf("the notification says %q, want 喝水", n.Title)
	}
	// The notification carries the buttons that put it off and end it.
	if len(n.Actions) != 2 {
		t.Fatalf("the notification has %d buttons, want two", len(n.Actions))
	}
	if n.Actions[0].ID != "snooze" || n.Actions[1].ID != "done" {
		t.Errorf("the notification's buttons are %q and %q, want snooze and done",
			n.Actions[0].ID, n.Actions[1].ID)
	}
}

func TestANotificationButtonPutsTheReminderOff(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	makeReminder(t, app, "喝水")
	app.FastForward(61 * time.Minute)
	app.Settle()

	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown, want one", len(app.Notifications))
	}
	id := app.Notifications[0].ID

	// The user puts the reminder off.
	app.ChooseNotificationAction(id, "snooze", "")
	app.Settle()

	// It is no longer fired, and it is due again ten minutes later.
	if app.Exists("text:已触发 ·") {
		t.Error("the reminder is still marked as fired")
	}
	app.FastForward(11 * time.Minute)
	app.Settle()
	if !app.Exists("text:已触发 ·") {
		t.Errorf("the put-off reminder did not fire again; the list holds %v", app.Texts())
	}
}

func TestATestFireShowsTheReminderWithoutEndingIt(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	makeReminder(t, app, "喝水")

	// The row's "试提醒" button shows what the reminder looks like.
	app.Press("id:list-pane >> text:试提醒")
	app.Settle()

	if !app.Exists("id:banner") {
		t.Errorf("the test fire showed nothing; the window holds %v", app.Texts())
	}
	if app.Exists("text:已触发 ·") {
		t.Error("the test fire ended the reminder")
	}
}

func TestDoneEndsAOneTimeReminderButOnlyAnswersARepeatingOne(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	// A one-time reminder: 完成 is the end of it.
	// A new reminder reaches the user by a notification with the
	// actions on it already, so none of the channels need naming.
	makeReminder(t, app, "取快递")
	app.FastForward(61 * time.Minute)
	app.Settle()
	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown, want one", len(app.Notifications))
	}
	app.ChooseNotificationAction(app.Notifications[0].ID, "done", "")
	app.Settle()
	// Choosing an answer takes the notification away; a finished
	// one-time rule never speaks again.
	app.FastForward(24 * time.Hour)
	app.Settle()
	if len(app.Notifications) != 0 {
		t.Errorf("the finished one-time reminder fired again; %d notifications are up", len(app.Notifications))
	}

	// A repeating rule: 完成 answers this round of it only.
	app.Notifications = nil
	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")
	app.Press("id:save")
	app.Settle()
	// A daily rule saved at nine fires at nine the next morning.
	app.FastForward(24*time.Hour + time.Second)
	app.Settle()
	if len(app.Notifications) != 1 {
		t.Fatalf("the daily reminder did not fire; %d notifications are up", len(app.Notifications))
	}
	app.ChooseNotificationAction(app.Notifications[0].ID, "done", "")
	app.Settle()
	// The round is answered, the rule is not: it fires the next
	// morning again.
	app.FastForward(24*time.Hour + time.Second)
	app.Settle()
	if len(app.Notifications) != 1 {
		t.Errorf("the daily rule did not fire the next day after its round was answered; %d notifications are up", len(app.Notifications))
	}
}
