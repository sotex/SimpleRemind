package domain

import (
	"strings"
	"testing"
)

func TestCronIsReadWithItsFields(t *testing.T) {
	rule, ok, err := FromCron("0 9 * * 1-5")
	if err != nil {
		t.Fatalf("reading the expression failed: %v", err)
	}
	if !ok {
		t.Fatal("the expression did not become a structured rule")
	}
	if rule.Kind != KindWeekly {
		t.Errorf("the rule is %q, want a weekly one", rule.Kind)
	}
	if len(rule.ByWeekdays) != 5 {
		t.Errorf("it has %d weekdays, want five", len(rule.ByWeekdays))
	}
	if len(rule.ByTimes) != 1 || rule.ByTimes[0] != "09:00" {
		t.Errorf("its times are %v, want 09:00", rule.ByTimes)
	}
}

func TestCronIsReadAsDaily(t *testing.T) {
	rule, ok, err := FromCron("30 8 * * *")
	if err != nil || !ok {
		t.Fatalf("reading the expression failed: %v (ok=%v)", err, ok)
	}
	if rule.Kind != KindDaily {
		t.Errorf("the rule is %q, want a daily one", rule.Kind)
	}
	if rule.ByTimes[0] != "08:30" {
		t.Errorf("its time is %v, want 08:30", rule.ByTimes)
	}
}

func TestCronWithBothDayAndWeekdayKeepsItsOwnMeaning(t *testing.T) {
	// Cron means "either" when a day of the month and a day of the week
	// are both named; the structured rules mean "both". Such an
	// expression cannot become a structured rule.
	rule, ok, err := FromCron("0 9 1 * 1")
	if err != nil {
		t.Fatalf("reading the expression failed: %v", err)
	}
	if ok {
		t.Error("the expression became a structured rule, which would change its meaning")
	}
	if rule.Kind != KindCron || rule.CronExpr != "0 9 1 * 1" {
		t.Errorf("the rule is %q with %q, want a cron rule keeping the expression", rule.Kind, rule.CronExpr)
	}
}

func TestCronErrorPointsAtTheField(t *testing.T) {
	// The five parts are the minute, the hour, the day, the month and
	// the day of the week, so the hour is the second.
	_, err := ParseCron("0 25 * * *")
	if err == nil {
		t.Fatal("an hour of 25 was accepted")
	}
	cronErr, ok := err.(*CronError)
	if !ok {
		t.Fatalf("the error is %T, want a CronError", err)
	}
	if cronErr.Part != 2 {
		t.Errorf("the error points at part %d, want the second", cronErr.Part)
	}
	if cronErr.Field != "小时" {
		t.Errorf("the error names %q, want 小时", cronErr.Field)
	}
	if !strings.Contains(cronErr.Error(), "第 2 段") {
		t.Errorf("the message %q does not say which part", cronErr.Error())
	}
}

func TestCronErrorOnTheWrongNumberOfFields(t *testing.T) {
	_, err := ParseCron("0 9 *")
	if err == nil {
		t.Fatal("an expression of three fields was accepted")
	}
	if !strings.Contains(err.Error(), "5 段") {
		t.Errorf("the message %q does not say how many fields there should be", err.Error())
	}
}

func TestCronErrorOnAValueOutOfRange(t *testing.T) {
	_, err := ParseCron("0 9 32 * *")
	if err == nil {
		t.Fatal("a day of 32 was accepted")
	}
	if !strings.Contains(err.Error(), "第 3 段") {
		t.Errorf("the message %q does not point at the day", err.Error())
	}
}

func TestCronErrorOnAnEmptyExpression(t *testing.T) {
	if _, err := ParseCron("   "); err == nil {
		t.Fatal("an empty expression was accepted")
	}
}

func TestRuleWithNoCronSaysWhy(t *testing.T) {
	rule := RuleSpec{Kind: KindWorkday, ByTimes: []string{"09:00"}}
	out := ConvertRule(rule)
	if out.Exists {
		t.Error("a working day rule was given a cron expression")
	}
	if !strings.Contains(out.Note, "工作日") {
		t.Errorf("the note %q does not say why", out.Note)
	}
}

func TestIntervalRuleHasNoCron(t *testing.T) {
	anchor := at(2026, 6, 1, 9, 0).UTC()
	rule := RuleSpec{
		Kind:     KindInterval,
		AnchorAt: &anchor,
		Interval: &Interval{N: 2, Unit: "day"},
	}
	out := ConvertRule(rule)
	if out.Exists {
		t.Error("an interval rule was given a cron expression, which would count days within a month")
	}
	if !strings.Contains(out.Note, "锚点") {
		t.Errorf("the note %q does not say why", out.Note)
	}
}

func TestDailyRuleHasACron(t *testing.T) {
	rule := RuleSpec{Kind: KindDaily, ByTimes: []string{"09:00"}}
	out := ConvertRule(rule)
	if !out.Exists {
		t.Fatalf("a daily rule has no cron expression: %s", out.Note)
	}
	if out.Expr != "0 9 * * *" {
		t.Errorf("the expression is %q, want %q", out.Expr, "0 9 * * *")
	}
}

func TestWeeklyRuleHasACron(t *testing.T) {
	rule := RuleSpec{Kind: KindWeekly, ByWeekdays: []int{1, 3, 5}, ByTimes: []string{"09:00"}}
	out := ConvertRule(rule)
	if !out.Exists {
		t.Fatalf("a weekly rule has no cron expression: %s", out.Note)
	}
	if out.Expr != "0 9 * * 1,3,5" {
		t.Errorf("the expression is %q, want %q", out.Expr, "0 9 * * 1,3,5")
	}
}

func TestSundayBecomesZeroInCron(t *testing.T) {
	// The rule counts Sunday as seven, cron as zero.
	rule := RuleSpec{Kind: KindWeekly, ByWeekdays: []int{7}, ByTimes: []string{"09:00"}}
	out := ConvertRule(rule)
	if out.Expr != "0 9 * * 0" {
		t.Errorf("the expression is %q, want %q", out.Expr, "0 9 * * 0")
	}
}

func TestLunarRuleHasNoCron(t *testing.T) {
	rule := RuleSpec{Kind: KindLunarYearly, Lunar: &LunarCond{Month: 8, Day: 15}}
	out := ConvertRule(rule)
	if out.Exists {
		t.Error("a lunar rule was given a cron expression")
	}
	if !strings.Contains(out.Note, "农历") {
		t.Errorf("the note %q does not say why", out.Note)
	}
}

func TestCronAndRuleAgreeOnWhenTheyFire(t *testing.T) {
	// The expression and the rule it stands for must fire on the same
	// moments: this is what makes the preview trustworthy.
	rule, _, err := FromCron("0 9 * * 1-5")
	if err != nil {
		t.Fatalf("reading the expression failed: %v", err)
	}
	cronRule := RuleSpec{Kind: KindCron, CronExpr: "0 9 * * 1-5"}

	moment := at(2026, 6, 1, 0, 0)
	for i := 0; i < 20; i++ {
		a, aok := rule.Next(moment)
		b, bok := cronRule.Next(moment)
		if aok != bok {
			t.Fatalf("the rule fires %v but the expression fires %v at %v", aok, bok, moment)
		}
		if !aok {
			break
		}
		if !a.Equal(b) {
			t.Fatalf("the rule fires at %v but the expression at %v", a, b)
		}
		moment = a
	}
}
