package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// ParseRRule reads an iCalendar recurrence rule and returns the rule
// it stands for. The expression is kept on the rule: an RRULE is a
// source of a rule, like cron, and it is what the engine computes from.
func ParseRRule(expr string) (RuleSpec, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return RuleSpec{}, fmt.Errorf("rrule: expression is empty")
	}
	option, err := rrule.StrToROptionInLocation(expr, time.Local)
	if err != nil {
		return RuleSpec{}, fmt.Errorf("rrule: %w", err)
	}
	if _, err := rrule.NewRRule(*option); err != nil {
		return RuleSpec{}, fmt.Errorf("rrule: %w", err)
	}
	return RuleSpec{Kind: KindRRule, RRuleExpr: expr}, nil
}

// RRuleToRule is an RRULE turned into a rule, and the words to show
// the user about it.
type RRuleToRule struct {
	// Rule is what the expression means: a structured rule when it
	// could be unfolded, otherwise an RRULE rule holding the text.
	Rule RuleSpec
	// Unfolded says the expression became a structured rule.
	Unfolded bool
	// Note says why it did not, when it did not.
	Note string
}

// ConvertRRule reads an RRULE and says what it means, the same way
// ConvertCron does for cron: a simple expression becomes something
// the visual builder can show, and one that cannot be held without
// losing meaning keeps its own wording.
func ConvertRRule(expr string) (RRuleToRule, error) {
	rule, err := ParseRRule(expr)
	if err != nil {
		return RRuleToRule{}, err
	}
	option, err := rrule.StrToROptionInLocation(strings.TrimSpace(expr), time.Local)
	if err != nil {
		return RRuleToRule{}, err
	}
	structured, ok := unfoldRRule(option)
	if !ok {
		return RRuleToRule{Rule: rule, Note: rRuleNote(option)}, nil
	}
	return RRuleToRule{Rule: structured, Unfolded: true}, nil
}

// unfoldRRule turns the expressions the structured rules can hold
// without losing any meaning into those rules.
//
// Only the plain cases are unfolded. Anything that names a set of
// instances rather than a simple repetition — an ordinal weekday
// such as "2MO", a BYSETPOS, a BYYEARDAY, several BYMONTHDAYs with
// a weekday — keeps its RRULE wording, because the structured rules
// would fire on different days.
func unfoldRRule(o *rrule.ROption) (RuleSpec, bool) {
	if len(o.Bysetpos) > 0 || len(o.Byyearday) > 0 || len(o.Byweekno) > 0 ||
		len(o.Byeaster) > 0 || len(o.Byhour) > 0 && len(o.Byminute) == 0 {
		return RuleSpec{}, false
	}
	// BYDAY with an ordinal ("the second Monday") is not a plain
	// weekday list.
	for _, wd := range o.Byweekday {
		if wd.N() != 0 {
			return RuleSpec{}, false
		}
	}
	rule := RuleSpec{}
	rule.ByTimes = rRuleTimes(o)
	if len(o.Bymonth) > 0 {
		rule.ByMonths = append([]int(nil), o.Bymonth...)
		sort.Ints(rule.ByMonths)
	}
	if o.Count > 0 {
		rule.Count = o.Count
	}
	if !o.Until.IsZero() {
		until := o.Until.UTC()
		rule.EndAt = &until
	}
	if !o.Dtstart.IsZero() {
		// DTSTART is the anchor the structured rules count from:
		// without it, a weekly rule would not know which week it
		// starts in.
		anchor := o.Dtstart.UTC()
		rule.AnchorAt = &anchor
	}

	interval := o.Interval
	if interval <= 0 {
		interval = 1
	}
	switch o.Freq {
	case rrule.HOURLY:
		if len(o.Bymonthday) > 0 || len(o.Byweekday) > 0 || len(o.Bymonth) > 0 {
			return RuleSpec{}, false
		}
		rule.Kind = KindInterval
		rule.Interval = &Interval{N: interval, Unit: "hour"}
		rule.ByTimes = nil
	case rrule.MINUTELY:
		if len(o.Bymonthday) > 0 || len(o.Byweekday) > 0 || len(o.Bymonth) > 0 {
			return RuleSpec{}, false
		}
		rule.Kind = KindInterval
		rule.Interval = &Interval{N: interval, Unit: "minute"}
		rule.ByTimes = nil
	case rrule.DAILY:
		if len(o.Bymonthday) > 0 || len(o.Byweekday) > 0 {
			return RuleSpec{}, false
		}
		if interval == 1 {
			rule.Kind = KindDaily
		} else {
			rule.Kind = KindInterval
			rule.Interval = &Interval{N: interval, Unit: "day"}
			rule.ByTimes = nil
		}
	case rrule.WEEKLY:
		if len(o.Bymonthday) > 0 {
			return RuleSpec{}, false
		}
		if len(o.Byweekday) == 0 {
			return RuleSpec{}, false
		}
		rule.Kind = KindWeekly
		rule.ByWeekdays = rRuleWeekdays(o.Byweekday)
	case rrule.MONTHLY:
		if len(o.Byweekday) > 0 {
			return RuleSpec{}, false
		}
		if len(o.Bymonthday) == 0 || len(o.Bymonthday) > 1 {
			return RuleSpec{}, false
		}
		rule.Kind = KindMonthly
		rule.ByMonthDays = []int{o.Bymonthday[0]}
	case rrule.YEARLY:
		// A yearly rule with a month and a single month day is the
		// same as a monthly rule limited to that month.
		if len(o.Bymonth) != 1 || len(o.Bymonthday) != 1 || len(o.Byweekday) > 0 {
			return RuleSpec{}, false
		}
		rule.Kind = KindMonthly
		rule.ByMonthDays = []int{o.Bymonthday[0]}
	default:
		return RuleSpec{}, false
	}
	if len(rule.ByTimes) == 0 && rule.Kind != KindInterval {
		if o.Dtstart.IsZero() {
			rule.ByTimes = []string{"09:00"}
		} else {
			local := o.Dtstart.Local()
			rule.ByTimes = []string{fmt.Sprintf("%02d:%02d", local.Hour(), local.Minute())}
		}
	}
	return rule, true
}

// rRuleTimes are the moments of the day an RRULE names, when they
// cross fully as minutes and hours.
func rRuleTimes(o *rrule.ROption) []string {
	hours, minutes := o.Byhour, o.Byminute
	if len(hours) == 0 && !o.Dtstart.IsZero() {
		local := o.Dtstart.Local()
		return []string{fmt.Sprintf("%02d:%02d", local.Hour(), local.Minute())}
	}
	if len(hours) == 0 || len(minutes) == 0 {
		return nil
	}
	sort.Ints(hours)
	sort.Ints(minutes)
	var out []string
	for _, h := range hours {
		for _, m := range minutes {
			if h < 0 || h > 23 || m < 0 || m > 59 {
				return nil
			}
			out = append(out, fmt.Sprintf("%02d:%02d", h, m))
		}
	}
	return out
}

// rRuleWeekdays maps rrule's Monday-zero weekdays to the rule's
// Monday-one weekdays.
func rRuleWeekdays(days []rrule.Weekday) []int {
	out := make([]int, 0, len(days))
	for _, d := range days {
		day := d.Day() + 1
		if day < 1 || day > 7 {
			continue
		}
		out = append(out, day)
	}
	sort.Ints(out)
	return out
}

// rRuleNote says why an RRULE could not become a structured rule.
func rRuleNote(o *rrule.ROption) string {
	switch {
	case len(o.Byweekday) > 0:
		ordinal := false
		for _, wd := range o.Byweekday {
			if wd.N() != 0 {
				ordinal = true
			}
		}
		if ordinal {
			return "这个规则用「第几个星期几」定位，结构化规则没有这种表达，保持 RRULE 原样"
		}
		return "这个规则同时限定了星期和其它日历条件，转成结构化规则会改变触发的日子，保持 RRULE 原样"
	case len(o.Bysetpos) > 0:
		return "这个规则用了第几个实例的定位（BYSETPOS），结构化规则表达不了，保持 RRULE 原样"
	case len(o.Byyearday) > 0, len(o.Byweekno) > 0:
		return "这个规则按一年中的第几天或第几周定位，结构化规则表达不了，保持 RRULE 原样"
	default:
		return "这个规则的结构比可视化规则复杂，保持 RRULE 原样以免改变触发时刻"
	}
}
