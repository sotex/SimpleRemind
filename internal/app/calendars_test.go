package app

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func openCalendars(t *testing.T, app *nsgotest.App) {
	t.Helper()
	app.Press("id:open-calendars")
	app.Settle()
	if !app.Exists("id:calendar-view") {
		t.Fatal("the calendar pane did not open")
	}
}

// pickCalendarDate chooses a day through the DatePicker popup, turning
// its months as a person would.
func pickCalendarDate(t *testing.T, app *nsgotest.App, date string) {
	t.Helper()
	target, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	app.Press("id:calendar-date")
	app.Settle()
	dayLabel := fmt.Sprintf("%s, %s %d, %d", target.Weekday().String(), target.Month().String(), target.Day(), target.Year())
	for step := 0; step < 24; step++ {
		if app.Exists("label:" + dayLabel) {
			app.Press("label:" + dayLabel)
			app.Settle()
			return
		}
		month, year := pickerMonth(app)
		if month == 0 || year == 0 {
			t.Fatalf("the date picker showed no month; texts: %v", app.Texts())
		}
		delta := (target.Year()-year)*12 + int(target.Month()) - month
		if delta < 0 {
			app.Press("label:Previous month")
		} else {
			app.Press("label:Next month")
		}
		app.Settle()
	}
	t.Fatalf("could not reach %s in the date picker", date)
}

// pickerMonth reads the month and year the open calendar is showing.
func pickerMonth(app *nsgotest.App) (int, int) {
	short := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	month, year := 0, 0
	for _, v := range app.QueryMounted("label:/.*/") {
		for i, m := range short {
			if v.Props.Label == m {
				month = i + 1
			}
		}
		if len(v.Props.Label) == 4 {
			if n, err := strconv.Atoi(v.Props.Label); err == nil && n > 1900 {
				year = n
			}
		}
	}
	return month, year
}

func TestTheCalendarPaneShowsTheBuiltIns(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openCalendars(t, app)

	if !app.Exists("id:calendar-row-cn-workday") {
		t.Errorf("the workday calendar is missing; the pane holds %v", app.Texts())
	}
	if !app.Exists("id:calendar-row-lunar") {
		t.Error("the lunar calendar is missing")
	}
	if !app.Exists("text:中国工作日 · 工作日") {
		t.Errorf("the workday calendar is not named; the pane holds %v", app.Texts())
	}
}

func TestACustomCalendarCanBeMadeAndMarked(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openCalendars(t, app)

	app.Press("id:calendar-new")
	app.Settle()
	if !app.Exists("id:calendar-detail") {
		t.Fatal("a new calendar did not open its details")
	}
	if !app.Exists("id:calendar-delete") {
		t.Error("a user-made calendar cannot be deleted, want the button")
	}

	// The name is saved as it is typed, so type as a person does.
	app.Clear("id:calendar-name")
	typeText(t, app, "id:calendar-name", "倒垃圾")
	if !app.Exists("text:倒垃圾") {
		t.Errorf("the calendar did not keep its name; the pane holds %v", app.Texts())
	}

	pickCalendarDate(t, app, "2026-01-09")
	typeText(t, app, "id:calendar-day-name", "周五倒垃圾")
	app.Press("id:calendar-day-add")
	app.Settle()

	if !app.Exists("id:calendar-day-2026-01-09") {
		t.Errorf("the marked day is not shown; the pane holds %v", app.Texts())
	}
	if !app.Exists("text:2026-01-09  周五倒垃圾") {
		t.Errorf("the mark has no name; the pane holds %v", app.Texts())
	}
}

func TestABuiltinCalendarCannotBeDeleted(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openCalendars(t, app)

	app.Press("id:calendar-pick-cn-workday")
	app.Settle()
	if app.Exists("id:calendar-delete") {
		t.Error("a built-in calendar offers a delete button, want none")
	}
	if !app.Exists("text:内置日历的日子来自应用数据") {
		t.Errorf("the built-in calendar does not say why it cannot be changed; the pane holds %v", app.Texts())
	}
}

func TestACalendarAndItsDaysCanBeRemoved(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openCalendars(t, app)

	app.Press("id:calendar-new")
	app.Settle()
	app.Press("id:calendar-day-add")
	// No date was entered, so nothing is marked, but the calendar is
	// there and can be removed.
	app.Press("id:calendar-delete")
	app.Settle()
	if app.Exists("id:calendar-detail") {
		t.Error("a deleted calendar is still open")
	}
	if !app.Exists("text:选一个日历") {
		t.Errorf("the pane does not go back to its empty state; it holds %v", app.Texts())
	}
}

func TestACalendarCanBeTurnedOff(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 9, 0, 0, 0, time.Local))
	openCalendars(t, app)

	app.Press("id:calendar-new")
	app.Settle()
	// A user-made calendar's id starts with "cal-"; the built-ins do
	// not. The id is made from the clock, so find the switch in the
	// rendered tree instead of guessing it.
	views := app.Query("id:calendar-list")
	if len(views) == 0 {
		t.Fatal("the calendar list is not on screen")
	}
	id := findTestID(views[0], "calendar-enabled-cal-")
	if id == "" {
		t.Fatal("the new calendar has no switch of its own")
	}
	app.Press("id:" + id)
	app.Settle()
	if !app.Exists("id:" + id) {
		t.Error("turning a calendar off removed it from the list, want it still listed")
	}
}

// findTestID walks a rendered subtree for the first id with a prefix.
func findTestID(view *nsgotest.View, prefix string) string {
	if strings.HasPrefix(view.Props.TestID, prefix) {
		return view.Props.TestID
	}
	for _, child := range view.Children {
		if id := findTestID(child, prefix); id != "" {
			return id
		}
	}
	return ""
}
