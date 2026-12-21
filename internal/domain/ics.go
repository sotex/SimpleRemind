package domain

import (
	"fmt"
	"strings"
	"time"
)

// ICalEvent is one event read from an .ics file: the fields the app
// can use to make a reminder.
type ICalEvent struct {
	// Summary becomes the reminder's title.
	Summary string
	// Description becomes its note.
	Description string
	// Start is DTSTART when the event names a moment.
	Start time.Time
	// HasStart says DTSTART was present and readable.
	HasStart bool
	// Recurrence is the event's RRULE, if it has one.
	Recurrence string
	// AllDay says DTSTART was a date with no time.
	AllDay bool
}

// ParseICS reads the VEVENT blocks of an iCalendar file. It ignores
// the calendar-level properties and anything it does not understand,
// so a file from a real calendar app does not have to be pristine.
// Unfolded lines (a long line continued with a leading space) are
// joined before parsing, as RFC 5545 requires.
func ParseICS(data string) ([]ICalEvent, error) {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	data = strings.ReplaceAll(data, "\r", "\n")
	lines := unfoldICalLines(data)

	var events []ICalEvent
	inEvent := false
	for _, line := range lines {
		switch strings.ToUpper(line) {
		case "BEGIN:VEVENT":
			inEvent = true
			events = append(events, ICalEvent{})
		case "END:VEVENT":
			inEvent = false
		default:
			if !inEvent {
				continue
			}
			event := &events[len(events)-1]
			readICalLine(line, event)
		}
	}
	return events, nil
}

// unfoldICalLines joins a line that begins with a space or a tab to
// the line before it, undoing RFC 5545's line folding.
func unfoldICalLines(data string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(out) > 0 {
			out[len(out)-1] += line[1:]
			continue
		}
		out = append(out, line)
	}
	return out
}

// readICalLine reads one property of an event. Parameter prefixes
// such as "DTSTART;TZID=Asia/Shanghai:" are accepted.
func readICalLine(line string, event *ICalEvent) {
	at := strings.Index(line, ":")
	if at < 0 {
		return
	}
	name := strings.ToUpper(strings.SplitN(line[:at], ";", 2)[0])
	value := line[at+1:]
	switch name {
	case "SUMMARY":
		event.Summary = unescapeICal(value)
	case "DESCRIPTION":
		event.Description = unescapeICal(value)
	case "DTSTART":
		// A TZID parameter names the zone the value is written in.
		// The app keeps moments in UTC and shows them locally, so a
		// TZID that differs from the machine's zone is honored when
		// the value has no Z of its own.
		zone := iCalParam(line[:at], "TZID")
		start, allDay, ok := parseICalDate(value, zone)
		if ok {
			event.Start, event.HasStart, event.AllDay = start, true, allDay
		}
	case "RRULE":
		event.Recurrence = value
	}
}

// iCalParam reads a parameter's value from a property's name part.
func iCalParam(head, key string) string {
	for _, part := range strings.Split(head, ";")[1:] {
		eq := strings.Index(part, "=")
		if eq < 0 || !strings.EqualFold(part[:eq], key) {
			continue
		}
		value := part[eq+1:]
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		return value
	}
	return ""
}

// parseICalDate reads an iCalendar DATE-TIME or DATE value.
func parseICalDate(value, zone string) (time.Time, bool, bool) {
	value = strings.TrimSpace(value)
	// A date without a time: YYYYMMDD.
	if len(value) == 8 {
		at, err := time.ParseInLocation("20060102", value, time.Local)
		if err == nil {
			return at, true, true
		}
		return time.Time{}, false, false
	}
	// A floating or UTC date-time: 20261225T093000 or ...Z.
	// The return order is (moment, isAllDay, parsed).
	layout := "20060102T150405"
	if strings.HasSuffix(value, "Z") {
		at, err := time.ParseInLocation(layout, value[:len(value)-1], time.UTC)
		return at, false, err == nil
	}
	loc := time.Local
	if zone != "" {
		if named, err := time.LoadLocation(zone); err == nil {
			loc = named
		}
	}
	at, err := time.ParseInLocation(layout, value, loc)
	return at, false, err == nil
}

// unescapeICal undoes the backslash escapes iCalendar uses in text.
func unescapeICal(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '\\' && i+1 < len(text) {
			i++
			switch text[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(text[i])
			}
			continue
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

// ICalImport is one event turned into a reminder, with the words
// about whether its recurrence became a structured rule.
type ICalImport struct {
	// Title and EventNote are the event's text.
	Title     string
	EventNote string
	// Rule is the event's time rule: a once rule for a plain event,
	// an RRULE or a structured rule for a recurring one.
	Rule RuleSpec
	// Unfolded says a recurrence became a structured rule.
	Unfolded bool
	// Note says why the recurrence did not unfold, when it did not.
	Note string
}

// ImportICalEvent turns one calendar event into a reminder's fields.
// An event without a start and without a recurrence has no rule and
// is skipped by the caller.
func ImportICalEvent(event ICalEvent) (ICalImport, bool) {
	out := ICalImport{Title: event.Summary, EventNote: event.Description}
	if event.Recurrence != "" {
		converted, err := ConvertRRule(event.Recurrence)
		if err != nil {
			return ICalImport{}, false
		}
		out.Rule = converted.Rule
		out.Unfolded = converted.Unfolded
		out.Note = converted.Note
		return out, true
	}
	if !event.HasStart {
		return ICalImport{}, false
	}
	at := event.Start.UTC()
	if event.AllDay {
		// An all-day event is a reminder at nine on that morning.
		local := event.Start.Local()
		at = time.Date(local.Year(), local.Month(), local.Day(), 9, 0, 0, 0, time.Local).UTC()
	}
	out.Rule = RuleSpec{Kind: KindOnce, At: at}
	return out, true
}

// ParseRuleText reads a rule written as text: a Chinese phrase, a
// cron expression, a RRULE, or an iCalendar file. It is the single
// entry point the editor's quick input uses.
//
// The language imports live here, in the domain, so that the app only
// has to choose which reading to show the user.
func ParseRuleText(text string) (ParseResult, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ParseResult{}, fmt.Errorf("输入是空的")
	}
	switch {
	case strings.HasPrefix(strings.ToUpper(trimmed), "BEGIN:VCALENDAR"):
		events, err := ParseICS(trimmed)
		if err != nil {
			return ParseResult{}, err
		}
		result := ParseResult{Format: "ics"}
		for _, event := range events {
			imported, ok := ImportICalEvent(event)
			if !ok {
				continue
			}
			result.Imports = append(result.Imports, imported)
		}
		if len(result.Imports) == 0 {
			return result, fmt.Errorf("ics 里没有可用的事件")
		}
		return result, nil
	case strings.HasPrefix(strings.ToUpper(trimmed), "RRULE:") || strings.Contains(trimmed, "FREQ="):
		converted, err := ConvertRRule(trimmed)
		if err != nil {
			return ParseResult{}, err
		}
		return ParseResult{
			Format:   "rrule",
			Rule:     converted.Rule,
			Unfolded: converted.Unfolded,
			Note:     converted.Note,
			Imports: []ICalImport{{
				Rule: converted.Rule, Unfolded: converted.Unfolded, Note: converted.Note,
			}},
		}, nil
	default:
		rule, err := ParseCron(trimmed)
		if err != nil {
			return ParseResult{}, err
		}
		return ParseResult{Format: "cron", Rule: rule, Imports: []ICalImport{{Rule: rule}}}, nil
	}
}

// ParseResult is what a pasted piece of rule text became.
type ParseResult struct {
	// Format is ics, rrule or cron.
	Format string
	// Rule is the first reading, for a single-rule input.
	Rule RuleSpec
	// Unfolded says a recurrence became a structured rule.
	Unfolded bool
	// Note says why it did not, when it did not.
	Note string
	// Imports are all the readings, for a file that may hold several.
	Imports []ICalImport
}
