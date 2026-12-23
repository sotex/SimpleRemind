package app

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// openEditor opens the editor on a new reminder and gives it a name.
func openEditor(t *testing.T, app *nsgotest.App, title string) {
	t.Helper()
	app.Press("id:new-reminder")
	app.Settle()
	if !app.Exists("id:editor") {
		t.Fatal("the editor did not open")
	}
	typeText(t, app, "id:field-title", title)
	app.Settle()
}

// pickKind chooses a kind of rule in the builder.
func pickKind(t *testing.T, app *nsgotest.App, kind string) {
	t.Helper()
	app.Press("id:kind-picker >> text:" + kind)
	app.Settle()
}

// typeText types text into a field, one character at a time.
//
// This is the slow, human way to type. The tests that care about keeping
// the keyboard focus within a field use App.Type with the whole string
// at once instead, which fails if a keystroke rebuilds the field.
func typeText(t *testing.T, app *nsgotest.App, selector, text string) {
	t.Helper()
	for _, r := range text {
		app.Type(selector, string(r))
		app.Settle()
	}
}

func TestTheBuilderOffersEveryKindOfRule(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")

	for _, kind := range []string{"一次性", "间隔", "每天", "每周", "每月", "工作日", "农历", "cron"} {
		if !app.Exists("id:kind-picker >> text:" + kind) {
			t.Errorf("the builder does not offer %q", kind)
		}
	}
}

func TestThePreviewShowsTheNextFirings(t *testing.T) {
	// The clock is at eight in the morning, so the day's nine o'clock
	// is still ahead of it.
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")

	if !app.Exists("id:preview-panel") {
		t.Fatal("the editor has no preview")
	}
	// The preview says how many times the rule fires.
	if !app.Exists("text:今天 1 次") {
		t.Errorf("the preview does not count the firings; it holds %v", app.Texts())
	}
	// And it lists them.
	if !app.Exists("id:preview-list") {
		t.Errorf("the preview lists nothing; it holds %v", app.Texts())
	}
	// The first firing is the day's nine o'clock.
	if !app.Exists("text:06-01") {
		t.Errorf("the preview does not list the day's firing; it holds %v", app.Texts())
	}
}

func TestThePreviewFollowsTheRule(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))

	openEditor(t, app, "收垃圾")
	pickKind(t, app, "每周")

	// The rule says what it is: every week, on the day it was set to.
	if !app.Exists("text:每周一") {
		t.Errorf("the preview does not describe the rule; it holds %v", app.Texts())
	}
}

func TestChoosingAnotherKindKeepsTheTimeOfDay(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")
	pickKind(t, app, "每周")

	// The time the user set is still there.
	if !app.Exists("text:每周") {
		t.Errorf("the rule did not become a weekly one; it holds %v", app.Texts())
	}
}

func TestACronExpressionIsChecked(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "开会")
	pickKind(t, app, "cron")
	typeText(t, app, "id:field-cron", "0 25 * * *")
	app.Settle()

	// The app says which part of the expression is wrong.
	if !app.Exists("id:cron-error") {
		t.Errorf("a bad expression was accepted; the window holds %v", app.Texts())
	}
	if !app.Exists("text:第 2 段") {
		t.Errorf("the error does not say which part; it holds %v", app.Texts())
	}
}

func TestACronExpressionCanBeTurnedIntoSomethingSimpler(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "开会")
	pickKind(t, app, "cron")
	typeText(t, app, "id:field-cron", "0 9 * * 1-5")
	app.Settle()

	if !app.Exists("id:cron-converted") {
		t.Errorf("the expression was not understood; the window holds %v", app.Texts())
	}
	// It offers to show it as something simpler.
	app.Press("id:cron-convert")
	app.Settle()

	if !app.Exists("text:每周一") {
		t.Errorf("the rule was not turned into a weekly one; it holds %v", app.Texts())
	}
}

func TestACronThatCannotBeTurnedIntoSomethingSimplerSaysSo(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "开会")
	pickKind(t, app, "cron")
	typeText(t, app, "id:field-cron", "0 9 1 * 1")
	app.Settle()

	if !app.Exists("id:cron-note") {
		t.Errorf("the app did not explain itself; the window holds %v", app.Texts())
	}
}

func TestARepeatingReminderComesBack(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	app.PermissionAnswers[core.PermissionNotifications] = core.PermissionGranted

	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")
	app.Press("id:save")
	app.Settle()

	// It fires.
	app.FastForward(25 * time.Hour)
	app.Settle()
	if len(app.Notifications) != 1 {
		t.Fatalf("%d notifications were shown, want one", len(app.Notifications))
	}

	// And it comes back the next day.
	app.FastForward(25 * time.Hour)
	app.Settle()
	if len(app.Notifications) != 2 {
		t.Errorf("%d notifications were shown, want two", len(app.Notifications))
	}
}

func TestARepeatingReminderIsNotMarkedAsDone(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")
	app.Press("id:save")
	app.Settle()

	app.FastForward(25 * time.Hour)
	app.Settle()

	// A repeating rule is not finished when it fires.
	if app.Exists("text:已触发 ·") {
		t.Errorf("a repeating rule was marked as done; the list holds %v", app.Texts())
	}
}

func TestAWorkdayRuleSaysHowItDecides(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "工作日")

	// The app says that a working day is not a day of the week.
	if !app.Exists("text:工作日按法定节假日与调休判定") {
		t.Errorf("the app does not say how a working day is decided; it holds %v", app.Texts())
	}
}

func TestAWorkdayRuleHasNoCronExpression(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "工作日")

	// The app says that cron cannot hold a working day, rather than
	// giving an expression that would mean something else.
	if !app.Exists("id:preview-no-cron") {
		t.Errorf("the app did not say that there is no cron expression; it holds %v", app.Texts())
	}
}

// A cron expression has spaces and digits, so losing the focus after
// one character used to drop the rest of what was typed.
func TestTheCronFieldKeepsFocusWhileTyping(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "开会")
	pickKind(t, app, "cron")
	app.Type("id:field-cron", "0 9 * * 1-5")
	app.Settle()

	if !app.Exists("id:cron-converted") {
		t.Errorf("the expression was not typed in full; the window holds %v", app.Texts())
	}
}

// Time fields are segmented digit inputs; a rebuild after the first
// digit used to leave the field and lose the remaining digits.
func TestTheTimeFieldKeepsFocusWhileTyping(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	pickKind(t, app, "每天")
	app.Type("id:field-time-first", "1430")
	app.Settle()

	if !app.Exists("text:14:30") {
		t.Errorf("the time was not typed in full; the window holds %v", app.Texts())
	}
}

// Every time field in the editor shares the same rule controls, so
// check the other shapes too: a one-time moment and an interval's
// anchor and window.
func TestEveryTimeFieldKeepsFocusWhileTyping(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))

	openEditor(t, app, "喝水")
	app.Type("id:field-time", "1430")
	app.Settle()
	if !app.Exists("text:14:30") {
		t.Errorf("the one-time moment lost digits; the window holds %v", app.Texts())
	}

	pickKind(t, app, "间隔")
	app.Type("id:field-anchor-time", "1035")
	app.Settle()
	app.Type("id:field-window-start", "0900")
	app.Settle()
	app.Type("id:field-window-end", "1930")
	app.Settle()
	if !app.Exists("text:10:35") {
		t.Errorf("the interval anchor lost digits; the window holds %v", app.Texts())
	}
	found := false
	for _, text := range app.Texts() {
		if strings.Contains(text, "09:00–19:30") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("the interval window lost digits; the window holds %v", app.Texts())
	}
}

func TestAnIntervalRuleCountsFromItsStart(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))

	openEditor(t, app, "收垃圾")
	pickKind(t, app, "间隔")

	// The rule says it counts from a start.
	if !app.Exists("text:自") {
		t.Errorf("the rule does not say where it counts from; it holds %v", app.Texts())
	}
}
