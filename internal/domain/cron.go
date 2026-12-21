package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/teambition/rrule-go"
)

// CronExpr is a cron expression, as the user writes it.
type CronExpr = string

// CronFields are the five parts of a cron expression, each as the set of
// values it allows and whether it is a plain list.
type cronFields struct {
	Minute []int
	Hour   []int
	Dom    []int
	Month  []int
	Dow    []int
	// Star says the field was written as "*", which cron treats
	// differently from an explicit list of every value.
	MinuteStar bool
	HourStar   bool
	DomStar    bool
	MonthStar  bool
	DowStar    bool
}

// cronFieldNames are the five fields' names, in the order they come.
var cronFieldNames = [...]string{"分钟", "小时", "日", "月", "星期"}

// cronFieldRanges are the five fields' ranges.
var cronFieldRanges = [...]struct{ min, max int }{
	{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6},
}

// CronError says what is wrong with a cron expression, and where.
//
// The part is named so that the user is told which of the five pieces
// to look at, rather than being handed a message about the whole
// expression.
type CronError struct {
	// Part is the field's number, 1 to 5.
	Part int
	// Field is the field's name.
	Field string
	// Value is the piece that is wrong.
	Value string
	// Reason says why it is wrong.
	Reason string
}

// Error is the message the user reads.
func (e *CronError) Error() string {
	return fmt.Sprintf("第 %d 段（%s）%q %s", e.Part, e.Field, e.Value, e.Reason)
}

// ParseCron reads a cron expression and says what it means.
//
// It returns the rule the expression stands for. An expression that the
// structured rules cannot hold keeps its own meaning: the rule comes
// back as a cron rule, and the expression is kept as it was written.
//
// An expression that names a day of the month and a day of the week
// together is one the structured rules cannot hold: cron means "either",
// while the structured rules mean "both". Such an expression keeps its
// own meaning too, rather than being turned into something that fires
// on different days.
func ParseCron(expr string) (RuleSpec, error) {
	if _, err := parseCronFields(expr); err != nil {
		return RuleSpec{}, err
	}
	return RuleSpec{
		Kind:     KindCron,
		CronExpr: strings.TrimSpace(expr),
	}, nil
}

// parseCronFields reads the five fields of an expression and checks each
// of them.
func parseCronFields(expr string) (cronFields, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return cronFields{}, &CronError{Part: 1, Field: "分钟", Value: "", Reason: "表达式是空的"}
	}
	// A descriptor is a whole expression in one word: "@daily" and the
	// like. It has no fields to check.
	if strings.HasPrefix(trimmed, "@") {
		if _, err := cron.ParseStandard(trimmed); err != nil {
			return cronFields{}, &CronError{Part: 1, Field: "分钟", Value: trimmed, Reason: err.Error()}
		}
		return cronFields{}, nil
	}

	parts := strings.Fields(trimmed)
	if len(parts) != 5 {
		return cronFields{}, &CronError{
			Part:   len(parts) + 1,
			Field:  "表达式",
			Value:  trimmed,
			Reason: fmt.Sprintf("需要 5 段（分钟 小时 日 月 星期），实际 %d 段", len(parts)),
		}
	}

	var out cronFields
	targets := []*[]int{&out.Minute, &out.Hour, &out.Dom, &out.Month, &out.Dow}
	stars := []*bool{&out.MinuteStar, &out.HourStar, &out.DomStar, &out.MonthStar, &out.DowStar}
	for i, part := range parts {
		values, star, err := parseCronField(part, cronFieldRanges[i].min, cronFieldRanges[i].max)
		if err != nil {
			return cronFields{}, &CronError{
				Part:   i + 1,
				Field:  cronFieldNames[i],
				Value:  part,
				Reason: err.Error(),
			}
		}
		*targets[i] = values
		*stars[i] = star
	}
	return out, nil
}

// parseCronField reads one field: the values it allows, and whether it
// was written as "*".
func parseCronField(field string, min int, max int) ([]int, bool, error) {
	if field == "*" {
		all := make([]int, 0, max-min+1)
		for v := min; v <= max; v++ {
			all = append(all, v)
		}
		return all, true, nil
	}
	if field == "?" {
		all := make([]int, 0, max-min+1)
		for v := min; v <= max; v++ {
			all = append(all, v)
		}
		return all, true, nil
	}

	seen := map[int]bool{}
	var values []int
	for _, item := range strings.Split(field, ",") {
		part, err := parseCronItem(item, min, max)
		if err != nil {
			return nil, false, err
		}
		for _, v := range part {
			if seen[v] {
				continue
			}
			seen[v] = true
			values = append(values, v)
		}
	}
	sort.Ints(values)
	return values, false, nil
}

// parseCronItem reads one piece of a field: a number, a range, or a
// number with a step.
func parseCronItem(item string, min int, max int) ([]int, error) {
	item = strings.TrimSpace(item)
	if item == "" {
		return nil, fmt.Errorf("是空的")
	}

	step := 1
	if at := strings.Index(item, "/"); at >= 0 {
		text := item[at+1:]
		item = item[:at]
		n, err := strconv.Atoi(text)
		if err != nil {
			return nil, fmt.Errorf("的步长 %q 不是数字", text)
		}
		if n <= 0 {
			return nil, fmt.Errorf("的步长 %d 不是正数", n)
		}
		step = n
	}

	start, end := min, max
	if item != "*" && item != "" {
		if dash := strings.Index(item, "-"); dash >= 0 {
			lo, err := strconv.Atoi(strings.TrimSpace(item[:dash]))
			if err != nil {
				return nil, fmt.Errorf("的范围起点 %q 不是数字", item[:dash])
			}
			hi, err := strconv.Atoi(strings.TrimSpace(item[dash+1:]))
			if err != nil {
				return nil, fmt.Errorf("的范围终点 %q 不是数字", item[dash+1:])
			}
			if lo < min || lo > max {
				return nil, fmt.Errorf("的范围起点 %d 超出范围 %d–%d", lo, min, max)
			}
			if hi < min || hi > max {
				return nil, fmt.Errorf("的范围终点 %d 超出范围 %d–%d", hi, min, max)
			}
			if lo > hi {
				return nil, fmt.Errorf("的范围起点 %d 大于终点 %d", lo, hi)
			}
			start, end = lo, hi
		} else {
			n, err := strconv.Atoi(item)
			if err != nil {
				return nil, fmt.Errorf("的值 %q 不是数字", item)
			}
			if n < min || n > max {
				return nil, fmt.Errorf("的值 %d 超出范围 %d–%d", n, min, max)
			}
			start, end = n, n
		}
	}

	var out []int
	for v := start; v <= end; v += step {
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有允许的值")
	}
	return out, nil
}

// ToCron is the cron expression that means the same thing as the rule,
// and whether there is one.
//
// A rule that cron cannot hold has no expression: a rule that asks for
// a working day cannot be a cron expression, because cron does not know
// which days are working days; a rule that fires every two days from an
// anchor cannot be one either, because cron counts days within a month
// rather than from an anchor.
//
// The expression is not given when it would mean something else, even
// something close. An expression the user pastes elsewhere must fire on
// exactly the days this rule fires on.
func (r RuleSpec) ToCron() (string, bool) {
	if r.CronExpr != "" {
		return r.CronExpr, true
	}
	times := r.clockTimes()
	if len(times) == 0 {
		return "", false
	}
	// Cron's minute and hour fields are separate, so a rule that fires
	// at different minutes of different hours has no expression.
	minutes := map[int]bool{}
	hours := map[int]bool{}
	for _, t := range times {
		minutes[t%60] = true
		hours[t/60] = true
	}
	if len(minutes) != 1 {
		return "", false
	}
	minute := sortedKeys(minutes)[0]
	hoursList := sortedKeys(hours)

	// A working day is not a day of the week: a holiday falls in the
	// middle of a week and a Sunday may yet be a working day.
	if r.Kind == KindWorkday || len(r.CalendarFilters) > 0 {
		return "", false
	}
	if r.Kind == KindLunarYearly {
		return "", false
	}
	if r.Interval != nil {
		// A cron expression counts days within a month, so an interval
		// that counts days from an anchor has no expression.
		if r.Interval.Unit == "minute" || r.Interval.Unit == "hour" {
			if r.Interval.N > 1 && len(hoursList) == 1 {
				return fmt.Sprintf("%d %d * * *", minute, hoursList[0]), true
			}
		}
		return "", false
	}
	if r.Window != nil {
		return "", false
	}

	dom := "*"
	month := "*"
	dow := "*"
	switch r.Kind {
	case KindWeekly:
		if len(r.ByWeekdays) == 0 {
			return "", false
		}
		var nums []string
		for _, d := range r.ByWeekdays {
			// The rule counts Monday as 1 and Sunday as 7; cron counts
			// Sunday as 0 and Monday as 1.
			nums = append(nums, strconv.Itoa(cronWeekday(d)))
		}
		dow = strings.Join(nums, ",")
	case KindMonthly:
		if len(r.ByMonthDays) == 0 {
			return "", false
		}
		var nums []string
		for _, d := range r.ByMonthDays {
			nums = append(nums, strconv.Itoa(d))
		}
		dom = strings.Join(nums, ",")
	case KindDaily:
		if len(r.ByWeekdays) > 0 {
			var nums []string
			for _, d := range r.ByWeekdays {
				nums = append(nums, strconv.Itoa(cronWeekday(d)))
			}
			dow = strings.Join(nums, ",")
		}
		if len(r.ByMonthDays) > 0 {
			var nums []string
			for _, d := range r.ByMonthDays {
				nums = append(nums, strconv.Itoa(d))
			}
			dom = strings.Join(nums, ",")
		}
	default:
		return "", false
	}
	if len(r.ByMonths) > 0 {
		var nums []string
		for _, m := range r.ByMonths {
			nums = append(nums, strconv.Itoa(m))
		}
		month = strings.Join(nums, ",")
	}

	hourField := strconv.Itoa(hoursList[0])
	if len(hoursList) > 1 {
		var nums []string
		for _, h := range hoursList {
			nums = append(nums, strconv.Itoa(h))
		}
		hourField = strings.Join(nums, ",")
	}
	return fmt.Sprintf("%d %s %s %s %s", minute, hourField, dom, month, dow), true
}

// cronWeekday turns the rule's day of the week into cron's: Monday is 1
// in both, but Sunday is 7 in the rule and 0 in cron.
func cronWeekday(weekday int) int {
	if weekday == 7 {
		return 0
	}
	return weekday
}

// sortedKeys are a set's numbers, smallest first.
func sortedKeys(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// nextCron is when the cron expression fires after the moment asked.
func (r RuleSpec) nextCron(after time.Time) (time.Time, bool) {
	expr := strings.TrimSpace(r.CronExpr)
	if expr == "" {
		return time.Time{}, false
	}
	schedule, err := cron.ParseStandard(expr)
	if err != nil {
		return time.Time{}, false
	}
	at := schedule.Next(after.In(r.Location()))
	if at.IsZero() {
		return time.Time{}, false
	}
	return at, true
}

// nextRRule is when the recurrence rule fires after the moment asked.
func (r RuleSpec) nextRRule(after time.Time) (time.Time, bool) {
	expr := strings.TrimSpace(r.RRuleExpr)
	if expr == "" {
		return time.Time{}, false
	}
	option, err := rrule.StrToROptionInLocation(expr, r.Location())
	if err != nil {
		return time.Time{}, false
	}
	if option.Dtstart.IsZero() {
		option.Dtstart = after
	}
	rule, err := rrule.NewRRule(*option)
	if err != nil {
		return time.Time{}, false
	}
	at := rule.After(after.In(r.Location()), true)
	if at.IsZero() {
		return time.Time{}, false
	}
	return at, true
}
