package app

import (
	"testing"
	"time"
)

func TestSmartInputParsesChinese(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))

	app.Press("id:new-reminder")
	app.Settle()
	if !app.Exists("id:field-smart-input") {
		t.Fatal("the editor has no smart input")
	}

	typeText(t, app, "id:field-smart-input", "每天 9 点")
	app.Press("id:parse-smart")
	app.Settle()

	if !app.Exists("id:parsed-list") {
		t.Fatalf("the phrase produced no candidates; window: %v", app.Texts())
	}
	if !app.Exists("id:use-parsed-0") {
		t.Fatal("the first candidate has no button")
	}
	app.Press("id:use-parsed-0")
	app.Settle()

	// The parsed rule is now the draft, and the preview reads it.
	if !app.Exists("text:每天 09:00") {
		t.Errorf("the preview does not describe the parsed rule; window: %v", app.Texts())
	}
}

func TestSmartInputParsesCron(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	openEditor(t, app, "喝水")

	typeText(t, app, "id:field-smart-input", "0 9 * * 1-5")
	app.Press("id:parse-smart")
	app.Settle()

	if !app.Exists("id:parsed-list") {
		t.Fatalf("the cron produced no candidates; window: %v", app.Texts())
	}
	app.Press("id:use-parsed-0")
	app.Settle()
	if !app.Exists("text:cron 0 9 * * 1-5") {
		t.Errorf("the preview does not describe the cron; window: %v", app.Texts())
	}
}

func TestSmartInputParsesRRULE(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	openEditor(t, app, "开会")

	typeText(t, app, "id:field-smart-input", "FREQ=WEEKLY;BYDAY=MO,FR")
	app.Press("id:parse-smart")
	app.Settle()

	if !app.Exists("id:parsed-list") {
		t.Fatalf("the RRULE produced no candidates; window: %v", app.Texts())
	}
	app.Press("id:use-parsed-0")
	app.Settle()
	// A simple RRULE unfolds into a weekly rule the builder can show.
	if !app.Exists("text:每周") {
		t.Errorf("the RRULE did not become a weekly rule; window: %v", app.Texts())
	}
}

func TestSmartInputParsesICS(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	openEditor(t, app, "体检")

	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nSUMMARY:体检\nDTSTART:20260605T093000Z\nEND:VEVENT\nEND:VCALENDAR"
	for _, r := range ics {
		app.Type("id:field-smart-input", string(r))
		app.Settle()
	}
	app.Press("id:parse-smart")
	app.Settle()

	if !app.Exists("id:parsed-list") {
		t.Fatalf("the ics produced no candidates; window: %v", app.Texts())
	}
	app.Press("id:use-parsed-0")
	app.Settle()
	if !app.Exists("text:一次") {
		t.Errorf("the ics event did not become a one-time rule; window: %v", app.Texts())
	}
}

func TestSmartInputReportsNonsense(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	openEditor(t, app, "无意义")

	typeText(t, app, "id:field-smart-input", "随便聊聊")
	app.Press("id:parse-smart")
	app.Settle()

	if app.Exists("id:parsed-list") {
		t.Errorf("nonsense produced candidates; window: %v", app.Texts())
	}
	if !app.Exists("id:banner") {
		t.Error("nonsense produced no explanation")
	}
}

func TestJSONExportAndImport(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	makeReminder(t, app, "喝水")

	app.Press("id:open-settings")
	app.Settle()
	if !app.Exists("id:transfer-panel") {
		t.Fatalf("the settings have no transfer panel; window: %v", app.Texts())
	}
	app.Press("id:export-json")
	app.Settle()
	if !app.Exists("text:已导出到下面的文本框") {
		t.Fatalf("the export did not report success; window: %v", app.Texts())
	}
}

func TestJSONImportRestoresReminder(t *testing.T) {
	app, _ := startApp(t, time.Date(2026, 6, 1, 8, 0, 0, 0, time.Local))
	makeReminder(t, app, "喝水")
	app.Press("id:open-settings")
	app.Settle()
	app.Press("id:export-json")
	app.Settle()

	// Import the JSON the export left in the box. The same document
	// is idempotent: one reminder in, one reminder out.
	app.Press("id:import-json")
	app.Settle()

	if !app.Exists("text:已导入 1 条提醒") {
		t.Errorf("the import did not report success; window: %v", app.Texts())
	}
}
