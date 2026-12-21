package domain

import (
	"fmt"
	"sort"
	"strings"
)

// FromCron turns a cron expression into the rule it stands for.
//
// An expression that the structured rules can hold becomes one of them,
// so that the user can see it and change it. An expression they cannot
// hold — one that names a day of the month and a day of the week
// together, where cron means "either" — keeps its own meaning as a
// cron rule.
//
// The second return value says whether the expression became a
// structured rule. When it did not, the rule is a cron rule and the
// expression is kept as it was written.
func FromCron(expr string) (RuleSpec, bool, error) {
	fields, err := parseCronFields(expr)
	if err != nil {
		return RuleSpec{}, false, err
	}
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" || strings.HasPrefix(trimmed, "@") {
		// A descriptor is one word for a whole schedule; there is
		// nothing to unfold.
		return RuleSpec{Kind: KindCron, CronExpr: trimmed}, false, nil
	}

	// Cron means "either" when a day of the month and a day of the
	// week are both named. The structured rules mean "both", so such
	// an expression cannot become one of them.
	if !fields.DomStar && !fields.DowStar {
		return RuleSpec{Kind: KindCron, CronExpr: trimmed}, false, nil
	}

	times, ok := cronTimes(fields)
	if !ok {
		return RuleSpec{Kind: KindCron, CronExpr: trimmed}, false, nil
	}

	rule := RuleSpec{ByTimes: times}

	switch {
	case !fields.DomStar:
		rule.Kind = KindMonthly
		rule.ByMonthDays = fields.Dom
		if !fields.MonthStar {
			rule.ByMonths = fields.Month
		}
	case !fields.DowStar:
		rule.Kind = KindWeekly
		rule.ByWeekdays = fromCronWeekdays(fields.Dow)
	default:
		rule.Kind = KindDaily
	}
	return rule, true, nil
}

// cronTimes are the moments of the day a cron expression fires at.
//
// Cron's minute and hour fields are separate, so an expression that
// fires at several minutes of several hours has a set of moments that
// the simple kinds can hold only when the minutes and the hours cross
// fully. "0,30 9-17" fires at every half hour from nine to seventeen,
// and that is what it gives back.
func cronTimes(fields cronFields) ([]string, bool) {
	if len(fields.Minute) == 0 || len(fields.Hour) == 0 {
		return nil, false
	}
	var out []string
	for _, h := range fields.Hour {
		for _, m := range fields.Minute {
			out = append(out, fmt.Sprintf("%02d:%02d", h, m))
		}
	}
	sort.Strings(out)
	return out, true
}

// fromCronWeekdays turns cron's days of the week into the rule's:
// cron counts Sunday as 0, the rule counts it as 7.
func fromCronWeekdays(dow []int) []int {
	out := make([]int, 0, len(dow))
	for _, d := range dow {
		if d == 0 {
			out = append(out, 7)
			continue
		}
		out = append(out, d)
	}
	sort.Ints(out)
	return out
}

// CronToRule is a cron expression turned into a rule, and the words to
// show the user about it.
type CronToRule struct {
	// Rule is what the expression means.
	Rule RuleSpec
	// Unfolded says the expression became a structured rule.
	Unfolded bool
	// Note says why it did not, when it did not.
	Note string
}

// ConvertCron reads a cron expression and says what it means.
func ConvertCron(expr string) (CronToRule, error) {
	rule, unfolded, err := FromCron(expr)
	if err != nil {
		return CronToRule{}, err
	}
	out := CronToRule{Rule: rule, Unfolded: unfolded}
	if !unfolded {
		switch {
		case strings.HasPrefix(strings.TrimSpace(expr), "@"):
			out.Note = "这个简写保持 cron 的原样"
		default:
			out.Note = "cron 同时限定「日」和「星期」时取两者之一，结构化规则表达不了，保持 cron 原样"
		}
	}
	return out, nil
}

// RuleToCron is the cron expression of a rule, and the words to show the
// user about it.
type RuleToCron struct {
	// Expr is the expression, when there is one.
	Expr string
	// Exists says there is one.
	Exists bool
	// Note says why there is not, when there is not.
	Note string
}

// ConvertRule says what cron expression stands for a rule.
//
// A rule that cron cannot hold has no expression, and says why: a
// working day is not a day of the week, and an interval that counts from
// an anchor is not a step within a month.
func ConvertRule(rule RuleSpec) RuleToCron {
	if expr, ok := rule.ToCron(); ok {
		return RuleToCron{Expr: expr, Exists: true}
	}
	note := "这条规则没有等价的 cron 表达式"
	switch rule.Kind {
	case KindWorkday:
		note = "工作日按法定节假日与调休判定，cron 只认星期几，无法无损表达"
	case KindLunarYearly:
		note = "农历规则没有等价的 cron 表达式"
	case KindInterval:
		note = "按间隔计数的规则依赖起始锚点，cron 的「日」是每月几号，无法无损表达"
	case KindOnce:
		note = "一次性提醒没有 cron 表达式"
	}
	if len(rule.CalendarFilters) > 0 {
		note = "这条规则带日历条件，cron 无法无损表达"
	}
	return RuleToCron{Note: note}
}
