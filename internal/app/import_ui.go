package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
	"github.com/simpleremind/app/internal/nlp"
)

// parsedRule is one reading of a pasted phrase, as the editor shows
// it. Choosing one copies its rule into the draft.
type parsedRule struct {
	Rule  domain.RuleSpec
	Label string
	Note  string
}

// smartInputPanel is the editor's quick input: type a Chinese phrase,
// a cron expression, an RRULE or paste a .ics file, and the app offers
// the rules it means. Every reading is an ordinary RuleSpec, so the
// visual builder and the preview below it work on it at once.
func (s *state) smartInputPanel(cx *core.Scope) core.Node {
	return core.View{
		TestID: "smart-input",
		Style:  core.Style{Gap: 8},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.Input{
						Value:       s.smartInput.Get,
						OnChange:    s.smartInput.Set,
						Placeholder: "说一句话，如「工作日 9-18 点每半小时」；也可粘贴 cron / RRULE / ics",
						Multiline:   true,
						TestID:      "field-smart-input",
					},
					ui.Button{
						Text:    "解析",
						Variant: ui.ButtonSecondary,
						Size:    ui.SizeSmall,
						OnPress: s.parseSmartInput,
						TestID:  "parse-smart",
					},
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				return s.smartResults(cx)
			}),
		},
	}
}

// parseSmartInput reads the input once, on the button press, and
// keeps the readings for the user to pick from.
func (s *state) parseSmartInput() {
	text := strings.TrimSpace(s.smartInput.Get())
	if text == "" {
		s.parsedRules.Set(nil)
		s.showBanner("没有可解析的内容", "先写一句提醒的话，或粘贴一段规则。", "warn")
		return
	}
	readings, note := s.readSmartInput(text)
	s.parsedRules.Set(readings)
	if len(readings) == 0 {
		s.showBanner("没读懂", note, "warn")
		return
	}
	s.showBanner("解析好了", "选一个结果，接着在下面改。", "info")
}

// readSmartInput sends Chinese phrases to the offline parser and
// expressions to the expression reader. A phrase that only names a
// rule in words is kept out of the expression path: "每 30 分钟" has
// no cron field, and the Chinese parser knows what it means.
func (s *state) readSmartInput(text string) ([]parsedRule, string) {
	// An expression or a file wins over Chinese: an .ics with a
	// Chinese summary still has to be read as a calendar file.
	upper := strings.ToUpper(text)
	expression := strings.HasPrefix(upper, "BEGIN:VCALENDAR") ||
		strings.HasPrefix(upper, "RRULE:") || strings.Contains(upper, "FREQ=") ||
		!hasChinese(text)
	if !expression {
		result := nlp.Parse(text, s.now())
		var out []parsedRule
		for _, c := range result.Candidates {
			out = append(out, parsedRule{Rule: c.Rule, Label: c.Label})
		}
		return out, result.Note
	}
	result, err := domain.ParseRuleText(text)
	if err != nil {
		return nil, err.Error()
	}
	var out []parsedRule
	for _, item := range result.Imports {
		label := item.Note
		if label == "" {
			switch result.Format {
			case "ics":
				label = "日历事件"
			case "rrule":
				label = "重复规则"
			default:
				label = "cron 表达式"
			}
			if item.Title != "" {
				label = item.Title + " · " + label
			}
		}
		out = append(out, parsedRule{Rule: item.Rule, Label: label, Note: item.EventNote})
	}
	return out, result.Note
}

// hasChinese says whether the text holds a Han character.
func hasChinese(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// smartResults are the readings found, each a button that fills the
// draft. A pasted ics file can hold several events, hence several.
func (s *state) smartResults(cx *core.Scope) core.Node {
	readings := s.parsedRules.Get()
	if len(readings) == 0 {
		return core.View{}
	}
	var rows []core.Node
	for i, item := range readings {
		index := i
		rows = append(rows, core.View{
			TestID: fmt.Sprintf("parsed-%d", index),
			Style: core.Style{
				Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
				Padding: core.Symmetric(6, 8),
			},
			Children: []core.Node{
				core.Text{Content: item.Rule.DescribeAt(s.now()), Style: ui.TypeBody},
				core.Text{Content: item.Label, Style: ui.TypeCaption},
				core.View{Style: core.Style{FlexGrow: 1}},
				ui.Button{
					Text:    "用这个",
					Variant: ui.ButtonSecondary,
					Size:    ui.SizeSmall,
					OnPress: func() { s.useParsedRule(index) },
					TestID:  fmt.Sprintf("use-parsed-%d", index),
				},
			},
		})
	}
	return core.View{TestID: "parsed-list", Style: core.Style{Gap: 4}, Children: rows}
}

// useParsedRule copies one reading into the draft. The rule is the
// fact; the kind picker and the preview read it from the draft, so
// they follow without a second path.
func (s *state) useParsedRule(index int) {
	readings := s.parsedRules.Get()
	if index < 0 || index >= len(readings) {
		return
	}
	rule := readings[index].Rule
	s.editDraft(func(d *domain.Reminder) {
		d.Rule = rule
	})
	s.showBanner("已填入规则", rule.DescribeAt(s.now()), "info")
}

// exportJSON fills the settings pane's text box with the readable
// document. The box can be copied to a file by the user; the app
// keeps its single data file and writes no second one.
func (s *state) exportJSON() {
	data, err := s.store.ExportJSON(s.now())
	if err != nil {
		s.showBanner("导出失败", err.Error(), "error")
		return
	}
	s.transferText.Set(string(data))
	s.transferStatus.Set("已导出到下面的文本框，复制保存即可。")
	s.showBanner("已导出", "文本框里是 JSON，复制保存即可。", "info")
	fmt.Println("DEBUG banner now:", s.banner.Get().Title)
}

// importJSON reads the settings pane's text box and writes what it
// says to the file. The calendars are reloaded so the rule engine
// sees the imported days at once.
func (s *state) importJSON() {
	text := strings.TrimSpace(s.transferText.Get())
	if text == "" {
		s.showBanner("没有可导入的内容", "先把 JSON 粘到文本框里。", "warn")
		return
	}
	result, err := s.store.ImportJSON([]byte(text))
	if err != nil {
		s.showBanner("导入失败", err.Error(), "error")
		return
	}
	s.reloadCalendars()
	s.reload()
	s.transferStatus.Set(fmt.Sprintf("已导入 %d 条提醒，%d 个日历，%d 个日期。",
		result.Reminders, result.Calendars, result.Days))
	s.showBanner("已导入", fmt.Sprintf("%d 条提醒，%d 个日历，%d 个日期",
		result.Reminders, result.Calendars, result.Days), "info")
}
