package domain

import (
	"strings"
	"testing"
	"time"
)

func TestParseRRule(t *testing.T) {
	for _, expr := range []string{
		"FREQ=DAILY;COUNT=5",
		"FREQ=WEEKLY;BYDAY=MO,WE,FR",
		"FREQ=MONTHLY;BYMONTHDAY=15",
	} {
		rule, err := ParseRRule(expr)
		if err != nil {
			t.Errorf("ParseRRule(%q): %v", expr, err)
			continue
		}
		if rule.Kind != KindRRule || rule.RRuleExpr != expr {
			t.Errorf("ParseRRule(%q) = %+v", expr, rule)
		}
		if _, ok := rule.Next(time.Now()); !ok {
			t.Errorf("ParseRRule(%q): rule never fires", expr)
		}
	}
	if _, err := ParseRRule("FREQ=NOPE"); err == nil {
		t.Error("ParseRRule accepted a bad frequency")
	}
	if _, err := ParseRRule("  "); err == nil {
		t.Error("ParseRRule accepted empty text")
	}
}

func TestConvertRRuleUnfoldsSimple(t *testing.T) {
	expr := "DTSTART:20261221T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR"
	converted, err := ConvertRRule(expr)
	if err != nil {
		t.Fatal(err)
	}
	if !converted.Unfolded {
		t.Fatalf("simple weekly did not unfold: %s", converted.Note)
	}
	rule := converted.Rule
	if rule.Kind != KindWeekly || len(rule.ByWeekdays) != 3 || rule.ByWeekdays[0] != 1 || rule.ByWeekdays[1] != 3 {
		t.Errorf("weekly = %+v", rule)
	}
	if len(rule.ByTimes) != 1 || rule.ByTimes[0] != "09:00" {
		t.Errorf("weekly times = %v", rule.ByTimes)
	}
	if rule.AnchorAt == nil {
		t.Error("weekly lost its DTSTART anchor")
	}

	converted, err = ConvertRRule("FREQ=DAILY;COUNT=5")
	if err != nil {
		t.Fatal(err)
	}
	if !converted.Unfolded || converted.Rule.Kind != KindDaily || converted.Rule.Count != 5 {
		t.Errorf("daily = %+v note=%s", converted.Rule, converted.Note)
	}
}

func TestConvertRRuleKeepsComplex(t *testing.T) {
	cases := []string{
		"FREQ=MONTHLY;BYDAY=2MO",
		"FREQ=DAILY;BYSETPOS=1;BYDAY=MO,TU,WE,TH,FR",
		"FREQ=YEARLY;BYYEARDAY=100",
		"FREQ=MONTHLY;BYMONTHDAY=1,15",
	}
	for _, expr := range cases {
		converted, err := ConvertRRule(expr)
		if err != nil {
			t.Errorf("ConvertRRule(%q): %v", expr, err)
			continue
		}
		if converted.Unfolded {
			t.Errorf("ConvertRRule(%q) unfolded; want kept as RRULE", expr)
		}
		if converted.Rule.Kind != KindRRule || converted.Note == "" {
			t.Errorf("ConvertRRule(%q) = %+v", expr, converted)
		}
	}
}

func TestParseICS(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"SUMMARY:喝水提醒\r\nDTSTART:20261221T090000Z\r\n" +
		"RRULE:FREQ=DAILY;BYHOUR=9;BYMINUTE=0\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nSUMMARY:开会\\, 重要\r\nDESCRIPTION:线上\\n会议室\r\n" +
		"DTSTART;TZID=Asia/Shanghai:20261221T153000\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	events, err := ParseICS(ics)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("ParseICS found %d events", len(events))
	}
	if events[0].Summary != "喝水提醒" || events[0].Recurrence == "" {
		t.Errorf("event 0 = %+v", events[0])
	}
	if events[1].Summary != "开会, 重要" || !strings.Contains(events[1].Description, "\n") {
		t.Errorf("event 1 text = %+v", events[1])
	}
	if !events[1].HasStart || events[1].Start.IsZero() {
		t.Errorf("event 1 start = %v", events[1].Start)
	}

	first, ok := ImportICalEvent(events[0])
	if !ok || first.Rule.Kind != KindDaily {
		t.Errorf("import event 0 = %+v %v", first, ok)
	}
	second, ok := ImportICalEvent(events[1])
	if !ok || second.Rule.Kind != KindOnce || second.Title != "开会, 重要" {
		t.Errorf("import event 1 = %+v %v", second, ok)
	}
}

func TestParseRuleText(t *testing.T) {
	result, err := ParseRuleText("FREQ=WEEKLY;BYDAY=MO,FR")
	if err != nil || result.Format != "rrule" || len(result.Imports) != 1 {
		t.Errorf("rrule text = %+v %v", result, err)
	}
	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nSUMMARY:体检\nDTSTART:20261225T093000Z\nEND:VEVENT\nEND:VCALENDAR"
	result, err = ParseRuleText(ics)
	if err != nil || result.Format != "ics" || len(result.Imports) != 1 || result.Imports[0].Title != "体检" {
		t.Errorf("ics text = %+v %v", result, err)
	}
	result, err = ParseRuleText("0 9 * * 1-5")
	if err != nil || result.Format != "cron" || result.Rule.Kind != KindCron {
		t.Errorf("cron text = %+v %v", result, err)
	}
}

func TestICalAllDay(t *testing.T) {
	events, err := ParseICS("BEGIN:VEVENT\nSUMMARY:节日\nDTSTART;VALUE=DATE:20261001\nEND:VEVENT")
	if err != nil || len(events) != 1 || !events[0].AllDay {
		t.Fatalf("all-day = %+v %v", events, err)
	}
	imported, ok := ImportICalEvent(events[0])
	if !ok || imported.Rule.Kind != KindOnce || imported.Rule.At.Local().Hour() != 9 {
		t.Errorf("all-day import = %+v %v", imported, ok)
	}
}
