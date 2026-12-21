package app

import (
	"strings"

	"github.com/simpleremind/app/internal/domain"
)

// validateRule says what is missing from a rule, and nothing when the
// rule is ready to fire.
//
// The message is what the user reads under the editor, so it says what
// to do rather than what is wrong.
func validateRule(rule domain.RuleSpec) string {
	switch rule.Kind {
	case domain.KindOnce:
		if rule.At.IsZero() {
			return "选一个日期和时刻。"
		}
		return ""
	case domain.KindInterval:
		if rule.Interval == nil || rule.Interval.N <= 0 {
			return "选一个间隔。"
		}
		if rule.AnchorAt == nil {
			return "选一个起始时刻。"
		}
		return ""
	case domain.KindDaily, domain.KindWeekly, domain.KindMonthly, domain.KindWorkday:
		if len(rule.ByTimes) == 0 {
			return "选一个时刻。"
		}
		if rule.Kind == domain.KindWeekly && len(rule.ByWeekdays) == 0 {
			return "选一个星期几。"
		}
		if rule.Kind == domain.KindMonthly && len(rule.ByMonthDays) == 0 {
			return "选一个几号。"
		}
		return ""
	case domain.KindLunarYearly:
		if rule.Lunar == nil {
			return "选一个农历日期。"
		}
		if len(rule.ByTimes) == 0 {
			return "选一个时刻。"
		}
		return ""
	case domain.KindCron:
		expr := strings.TrimSpace(rule.CronExpr)
		if expr == "" {
			return "输入一个 cron 表达式。"
		}
		if _, err := domain.ParseCron(expr); err != nil {
			return err.Error()
		}
		return ""
	case domain.KindRRule:
		if strings.TrimSpace(rule.RRuleExpr) == "" {
			return "输入一个重复规则。"
		}
		return ""
	default:
		return ""
	}
}
