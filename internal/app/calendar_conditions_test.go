package app

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCalendarConditionChipsWriteTheRule(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openEditor(t, app, "喝水")

	app.Press("id:calcond-workday")
	app.Settle()
	if !app.Exists("text:条件：仅工作日") {
		t.Errorf("the workday chip did not write the rule; the pane holds %v", app.Texts())
	}
	app.Press("id:calcond-holiday")
	app.Settle()
	if !app.Exists("text:跳过节假日") {
		t.Errorf("the holiday chip did not write the rule; the pane holds %v", app.Texts())
	}
	// Turning a chip off takes its condition with it.
	app.Press("id:calcond-workday")
	app.Settle()
	if app.Exists("text:条件：仅工作日") {
		t.Errorf("a chip that was turned off kept its condition; the pane holds %v", app.Texts())
	}
	if !app.Exists("text:跳过节假日") {
		t.Error("turning one chip off took another condition with it")
	}
}

func TestALunarChipNamesItsDay(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openEditor(t, app, "中秋")

	app.Press("id:calcond-lunar")
	app.Settle()
	if !app.Exists("id:calcond-lunar-month") || !app.Exists("id:calcond-lunar-day") {
		t.Fatal("the lunar chip has no month and day fields")
	}
	if !app.Exists("text:农历八月十五") {
		t.Errorf("the lunar chip does not say which day it means; the pane holds %v", app.Texts())
	}
	app.Press("id:calcond-lunar")
	app.Settle()
	if app.Exists("id:calcond-lunar-month") {
		t.Error("the lunar fields stayed after the chip was turned off")
	}
}

// makeMarkedCalendar makes a calendar through the window and marks a
// day in it. Everything the rule engine needs is registered on the way.
func makeMarkedCalendar(t *testing.T, app *nsgotest.App, name, date, mark string) {
	t.Helper()
	openCalendars(t, app)
	app.Press("id:calendar-new")
	app.Settle()
	app.Clear("id:calendar-name")
	typeText(t, app, "id:calendar-name", name)
	typeText(t, app, "id:calendar-date-text", date)
	typeText(t, app, "id:calendar-day-name", mark)
	app.Press("id:calendar-day-add")
	app.Settle()
	// Back to the reminders; the calendar stays in the rule engine.
	app.Press("id:open-calendars")
	app.Settle()
}

func pickCustomCalendar(t *testing.T, app *nsgotest.App, name string) {
	t.Helper()
	app.Press("id:calcond-calendar")
	app.Settle()
	app.Press("role:option " + name)
	app.Settle()
}

func TestThePreviewNamesTheCustomCalendarDay(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	makeMarkedCalendar(t, app, "倒垃圾日历", "2026-06-03", "收垃圾日")

	openEditor(t, app, "收垃圾")
	pickKind(t, app, "每天")
	pickCustomCalendar(t, app, "倒垃圾日历")

	if !app.Exists("text:条件：指定日期") {
		t.Errorf("the custom calendar did not become a condition; the pane holds %v", app.Texts())
	}
	if !app.Exists("text:收垃圾日") {
		t.Errorf("the preview does not name the marked day; it holds %v", app.Texts())
	}
}

func TestACustomCalendarDecidesWhenARuleFires(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	makeMarkedCalendar(t, app, "倒垃圾日历", "2026-06-03", "收垃圾日")

	openEditor(t, app, "收垃圾")
	pickKind(t, app, "每天")
	pickCustomCalendar(t, app, "倒垃圾日历")
	app.Press("id:save")
	app.Settle()

	// The rule is daily, but the calendar only marks the third.
	app.FastForward(25 * time.Hour) // 06-02 10:00
	app.Settle()
	if len(app.Notifications) != 0 {
		t.Errorf("%d notifications came on an unmarked day, want none", len(app.Notifications))
	}
	app.FastForward(24 * time.Hour) // 06-03 10:00
	app.Settle()
	if len(app.Notifications) != 1 {
		t.Errorf("%d notifications came on the marked day, want one", len(app.Notifications))
	}
}
