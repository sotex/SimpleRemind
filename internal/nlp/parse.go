// Package nlp reads a reminder's time rule from a Chinese phrase, with
// no network call and no model. It produces the same RuleSpec the visual
// builder makes, so the parsed rule can be inspected and changed there
// and is scheduled by the very same calculator.
package nlp

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/simpleremind/app/internal/calendar"
	"github.com/simpleremind/app/internal/domain"
)

// Candidate is one reading of a phrase. A phrase can be ambiguous —
// "早上九点" may mean one morning or every morning — so the parser may
// offer more than one way forward.
type Candidate struct {
	Rule  domain.RuleSpec
	Label string
}

// Result is what the parser made of a phrase. Candidates are ordered
// with the most likely reading first; note explains a choice or says
// why nothing was understood.
type Result struct {
	Candidates []Candidate
	Note       string
}

var (
	reWindow      = regexp.MustCompile(`(\d{1,2}):(\d{2})\s*(?:-|~|至|到)\s*(\d{1,2}):(\d{2})`)
	reWindowWords = regexp.MustCompile(`(\d{1,2})点(半)?(?:到|至|-)(\d{1,2})点(半)?`)
	// The lunar day and month parts accept either a Chinese numeral
	// or a short run of Arabic digits, but not both mixed: a greedy
	// "十五12" would swallow a following "12:00" as part of the day.
	reLunar     = regexp.MustCompile(`(闰)?农历(闰)?([正一二两三四五六七八九十冬腊]+|\d{1,2})月([初十廿三一二两三四五六七八九十]+|\d{1,2})日?`)
	reDate      = regexp.MustCompile(`(\d{4})[-/](\d{1,2})[-/](\d{1,2})`)
	reMonthDate = regexp.MustCompile(`(\d{1,2})月(\d{1,2})[日号]`)
	reInterval  = regexp.MustCompile(`每(?:隔)?(半|[\d一二两三四五六七八九十]+)(分钟|小时|天|日|周|个月|月)`)
	reWeekRange = regexp.MustCompile(`周([一二三四五六日天])(?:到|至|-)周?([一二三四五六日天])`)
	// The weekday run is Chinese-only, or one Arabic digit. A class
	// of [一二三四五六日天1-7]+ would read the "15" of "15:30" as
	// weekdays one and five.
	reWeekdays = regexp.MustCompile(`(?:每)?(?:周|星期)([一二三四五六日天]+|[1-7])`)
	reMonthDay = regexp.MustCompile(`每(?:月)?([\d一二两三四五六七八九十]+)[日号]`)
	reClock       = regexp.MustCompile(`(\d{1,2}):(\d{2})`)
	reHour        = regexp.MustCompile(`(早上|上午|中午|下午|晚上|夜里|凌晨)?([\d一二两三四五六七八九十]{1,3})点(半|[\d一二两三四五六七八九十]{1,3}分?)?`)
)

// Parse reads a phrase and returns the rules it could mean.
func Parse(text string, now time.Time) Result {
	work := normalize(text)
	if work == "" {
		return Result{Note: "写一句想提醒自己的话，比如「工作日早上九点喝水」"}
	}
	p := &parser{now: now, text: work}
	p.parse()
	if len(p.rules) == 0 {
		return Result{Note: "没读懂这句话。试试「每 30 分钟」「工作日 9 点」「每周三 15:30」或「农历八月十五」"}
	}
	return Result{Candidates: p.rules, Note: p.note}
}

// normalize makes the text easier to match: full-width digits and
// punctuation become half-width, and spaces go away, so that "每 30 分钟"
// and "每30分钟" read the same.
func normalize(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r >= '０' && r <= '９':
			b.WriteRune(r - '０' + '0')
		case r == '：':
			b.WriteByte(':')
		case r == '，':
			b.WriteByte(',')
		case r == '／':
			b.WriteByte('/')
		case r == '～' || r == '—':
			b.WriteByte('-')
		case unicode.IsSpace(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// parser holds the pieces found in one phrase, and the rules they make.
type parser struct {
	now  time.Time
	text string
	note string
	// rule is the rule being assembled.
	rule domain.RuleSpec
	// times are all the moments of the day the phrase names.
	times []string
	// at is a named moment: "明天", "12月25日" or an absolute date.
	at time.Time
	// hasAt says the phrase really named a day, rather than leaving
	// at at its zero value.
	hasAt bool
	// day words and repeat words the phrase used, remembered until
	// compose decides which kind of rule they make.
	keywordWorkday bool
	keywordWeekend bool
	keywordMonthEnd bool
	keywordDaily   bool
	keywordWeekly  bool
	// rules are the readings, the most likely first.
	rules []Candidate
}

// parse pulls the pieces out of the phrase in a fixed order and puts
// them together. The order matters: a lunar date has to be read before
// a plain "8月15", and a window before either of its clock times.
func (p *parser) parse() {
	p.parseLunar()
	p.parseNamedDay()
	p.parseWindow()
	p.parseInterval()
	p.parseDays()
	p.parseKeywords()
	p.parseTimes()
	p.compose()
}

// take removes a matched piece from the text, so that a later matcher
// cannot read it a second time.
func (p *parser) take(match string) {
	p.text = strings.Replace(p.text, match, "", 1)
}

// parseLunar reads "农历八月十五" and "闰农历六月初一".
func (p *parser) parseLunar() {
	match := reLunar.FindStringSubmatch(p.text)
	if match == nil {
		return
	}
	month, ok := lunarMonthWord(match[3])
	if !ok || month < 1 || month > 12 {
		return
	}
	day, ok := lunarDayWord(match[4])
	if !ok || day < 1 || day > 30 {
		return
	}
	p.rule.Kind = domain.KindLunarYearly
	p.rule.Lunar = &domain.LunarCond{Month: month, Day: day, Leap: match[1] == "闰" || match[2] == "闰"}
	p.take(match[0])
}

// lunarDayWord reads a lunar day: 初一 is 1, 十五 is 15, 廿三 is 23.
func lunarDayWord(text string) (int, bool) {
	if strings.HasPrefix(text, "初") {
		return number(strings.TrimPrefix(text, "初"))
	}
	if strings.HasPrefix(text, "廿") {
		n, ok := number(strings.TrimPrefix(text, "廿"))
		return n + 20, ok
	}
	return number(text)
}

// parseNamedDay reads "今天", "明天", "后天", "2026-12-25" and
// "12月25日". A named day makes the rule a one-time reminder.
func (p *parser) parseNamedDay() {
	now := p.now.Local()
	switch {
	case strings.Contains(p.text, "今天"):
		p.at = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		p.take("今天")
	case strings.Contains(p.text, "大后天"):
		p.at = midnight(now).AddDate(0, 0, 3)
		p.take("大后天")
	case strings.Contains(p.text, "后天"):
		p.at = midnight(now).AddDate(0, 0, 2)
		p.take("后天")
	case strings.Contains(p.text, "明天"):
		p.at = midnight(now).AddDate(0, 0, 1)
		p.take("明天")
	}
	if match := reDate.FindStringSubmatch(p.text); match != nil {
		year, _ := number(match[1])
		month, _ := number(match[2])
		day, _ := number(match[3])
		if year >= 1970 && month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			p.at = time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
			p.hasAt = true
			p.take(match[0])
		}
		return
	}
	if match := reMonthDate.FindStringSubmatch(p.text); match != nil {
		month, _ := number(match[1])
		day, _ := number(match[2])
		if month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			year := now.Year()
			at := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
			if at.Before(midnight(now)) {
				at = at.AddDate(1, 0, 0)
			}
			p.at = at
			p.take(match[0])
		}
	}
	p.hasAt = !p.at.IsZero()
}

// midnight is the start of the day the moment falls in.
func midnight(at time.Time) time.Time {
	local := at.Local()
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)
}

// parseWindow reads "9:00-18:00" and "9点到6点". A window crosses
// midnight when its end is earlier than its start, which the rule
// engine already understands.
func (p *parser) parseWindow() {
	if match := reWindow.FindStringSubmatch(p.text); match != nil {
		startHour, _ := number(match[1])
		startMinute, _ := number(match[2])
		endHour, _ := number(match[3])
		endMinute, _ := number(match[4])
		if validHourMinute(startHour, startMinute) && validHourMinute(endHour, endMinute) {
			p.rule.Window = &domain.TimeWindow{
				Start: fmt.Sprintf("%02d:%02d", startHour, startMinute),
				End:   fmt.Sprintf("%02d:%02d", endHour, endMinute),
			}
			p.take(match[0])
			return
		}
	}
	if match := reWindowWords.FindStringSubmatch(p.text); match != nil {
		startHour, _ := number(match[1])
		endHour, _ := number(match[3])
		startMinute, endMinute := 0, 0
		if match[2] == "半" {
			startMinute = 30
		}
		if match[4] == "半" {
			endMinute = 30
		}
		if validHourMinute(startHour, startMinute) && validHourMinute(endHour, endMinute) {
			p.rule.Window = &domain.TimeWindow{
				Start: fmt.Sprintf("%02d:%02d", startHour, startMinute),
				End:   fmt.Sprintf("%02d:%02d", endHour, endMinute),
			}
			p.take(match[0])
		}
	}
}

// parseInterval reads "每 30 分钟", "每隔两天", "每半小时" and the
// bare "每小时" / "每分钟". An interval counts from an anchor, which
// compose fills in with the named day or the current moment.
func (p *parser) parseInterval() {
	if match := reInterval.FindStringSubmatch(p.text); match != nil {
		n, ok := number(match[1])
		unit := intervalUnit(match[2])
		// "半小时" is thirty minutes, not thirty hours. Spoken
		// Chinese halves the hour, so it halves the unit too.
		if match[1] == "半" {
			n, ok, unit = 30, true, "minute"
		}
		if ok && n > 0 && unit != "" {
			p.rule.Interval = &domain.Interval{N: n, Unit: unit}
			p.take(match[0])
			return
		}
	}
	bare := []struct {
		word string
		unit string
	}{
		{"每分钟", "minute"}, {"每小时", "hour"}, {"每天", "day"},
		{"每日", "day"}, {"每周", "week"}, {"每月", "month"},
	}
	for _, item := range bare {
		if item.unit == "day" || item.unit == "week" || item.unit == "month" {
			// 每天 / 每周 / 每月 name a calendar day rather than a
			// bare interval: "每天九点" is a daily rule, not a step
			// from an anchor.
			continue
		}
		if strings.Contains(p.text, item.word) {
			p.rule.Interval = &domain.Interval{N: 1, Unit: item.unit}
			p.take(item.word)
			return
		}
	}
}

// intervalUnit maps the words people use to the engine's unit names.
// "月" after a number means months when it follows 每 N.
func intervalUnit(word string) string {
	switch word {
	case "分钟", "分":
		return "minute"
	case "小时", "时":
		return "hour"
	case "天", "日":
		return "day"
	case "周":
		return "week"
	case "个月", "月":
		return "month"
	}
	return ""
}

// parseDays reads weekdays and a day of the month. It keeps them on
// the rule for compose to turn into a weekly or monthly rule.
func (p *parser) parseDays() {
	if match := reWeekRange.FindStringSubmatch(p.text); match != nil {
		from, okFrom := weekdayNumber(match[1])
		to, okTo := weekdayNumber(match[2])
		if okFrom && okTo {
			for d := from; d <= to; d++ {
				p.rule.ByWeekdays = append(p.rule.ByWeekdays, d)
			}
			p.take(match[0])
		}
	}
	if match := reWeekdays.FindStringSubmatch(p.text); match != nil && len(p.rule.ByWeekdays) == 0 {
		if days, ok := weekdayList(match[1]); ok {
			p.rule.ByWeekdays = days
			p.take(match[0])
		}
	}
	if match := reMonthDay.FindStringSubmatch(p.text); match != nil {
		if day, ok := number(match[1]); ok && day >= 1 && day <= 31 {
			p.rule.ByMonthDays = []int{day}
			p.take(match[0])
		}
	}
}

// weekdayNumber reads one weekday, where 一 is Monday and 日 / 天
// is Sunday (7 in the rule).
func weekdayNumber(text string) (int, bool) {
	if n, err := numberInt(text); err && n >= 1 && n <= 7 {
		return n, true
	}
	switch text {
	case "一":
		return 1, true
	case "二":
		return 2, true
	case "三":
		return 3, true
	case "四":
		return 4, true
	case "五":
		return 5, true
	case "六":
		return 6, true
	case "日", "天":
		return 7, true
	}
	return 0, false
}

// weekdayList reads a run of weekdays such as "一三五".
func weekdayList(text string) ([]int, bool) {
	var out []int
	seen := map[int]bool{}
	for _, r := range text {
		d, ok := weekdayNumber(string(r))
		if !ok || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, false
	}
	sort.Ints(out)
	return out, true
}

// parseKeywords picks up the calendar words and the day-of-week
// words. They are kept as filters so that an interval such as
// "工作日每半小时" still knows which days to fire on.
func (p *parser) parseKeywords() {
	workday := strings.Contains(p.text, "工作日") || strings.Contains(p.text, "上班日")
	weekend := strings.Contains(p.text, "周末") || strings.Contains(p.text, "双休")
	skipHoliday := strings.Contains(p.text, "跳过节假日") || strings.Contains(p.text, "法定节假日除外")
	makeup := strings.Contains(p.text, "调休上班") || strings.Contains(p.text, "调休补班")

	// "工作日" may be the rule itself (compose chooses KindWorkday)
	// or a filter on another rule. compose decides; here we only
	// remember what was said.
	p.keywordWorkday = workday
	p.keywordWeekend = weekend

	if skipHoliday {
		p.rule.CalendarFilters = append(p.rule.CalendarFilters, domain.CalendarFilter{
			Mode: "exclude", Kind: "workday", Match: "holiday",
		})
		p.take("跳过节假日")
		p.take("法定节假日除外")
	}
	if makeup {
		p.rule.CalendarFilters = append(p.rule.CalendarFilters, domain.CalendarFilter{
			Mode: "include", Kind: "workday", Match: "makeupWorkday",
		})
		p.take("调休上班")
		p.take("调休补班")
	}
	p.keywordMonthEnd = strings.Contains(p.text, "月底") || strings.Contains(p.text, "月末")
	if p.keywordMonthEnd {
		p.take("月底")
		p.take("月末")
	}
	p.keywordDaily = strings.Contains(p.text, "每天") || strings.Contains(p.text, "每日")
	if p.keywordDaily {
		p.take("每天")
		p.take("每日")
	}
	// "每周" with no weekday named falls back to Monday, so that
	// "每周更新一次" still makes a rule.
	p.keywordWeekly = strings.Contains(p.text, "每周")
	if p.keywordWeekly {
		p.take("每周")
	}
}

// parseTimes reads the moments of the day: "15:30", "早上九点",
// "下午3点半". A named day's time is folded into at once; otherwise
// the times are kept for a repeating rule.
func (p *parser) parseTimes() {
	if match := reClock.FindStringSubmatch(p.text); match != nil {
		hour, _ := number(match[1])
		minute, _ := number(match[2])
		if validHourMinute(hour, minute) {
			p.addTime(hour, minute)
			p.take(match[0])
		}
	}
	for _, match := range reHour.FindAllStringSubmatch(p.text, -1) {
		hour, ok := number(match[2])
		if !ok || hour < 1 || hour > 12 {
			continue
		}
		minute, ok := minuteWord(match[3])
		if !ok || minute < 0 || minute > 59 {
			continue
		}
		if (match[1] == "下午" || match[1] == "晚上" || match[1] == "夜里") && hour < 12 {
			hour += 12
		}
		if hour == 12 && (match[1] == "凌晨" || match[1] == "早上") {
			hour = 0
		}
		p.addTime(hour, minute)
		p.take(match[0])
	}
	sort.Strings(p.times)
}

// addTime keeps a moment of the day, once.
func (p *parser) addTime(hour, minute int) {
	text := fmt.Sprintf("%02d:%02d", hour, minute)
	for _, t := range p.times {
		if t == text {
			return
		}
	}
	p.times = append(p.times, text)
}

// compose turns the pieces into one or two readings of the phrase.
func (p *parser) compose() {
	rule := p.rule
	rule.ByTimes = append([]string(nil), p.times...)

	switch {
	case rule.Kind == domain.KindLunarYearly:
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "每年这一天提醒")

	case p.hasAt:
		rule.Kind = domain.KindOnce
		first := p.firstMoment(rule.ByTimes)
		if len(rule.ByTimes) == 0 {
			first = p.at.Add(9 * time.Hour)
		}
		rule.At = first.UTC()
		rule.ByTimes = nil
		p.add(rule, "只提醒这一次")

	case rule.Interval != nil:
		rule.Kind = domain.KindInterval
		rule.ByTimes = nil
		anchor := p.now.UTC().Truncate(time.Minute)
		if p.hasAt {
			anchor = p.at.UTC()
		}
		if len(p.times) > 0 {
			anchor = atOnDay(p.atOrToday(), p.times[0]).UTC()
		}
		rule.AnchorAt = &anchor
		if p.keywordWorkday || p.keywordWeekend {
			rule.CalendarFilters = append(rule.CalendarFilters, p.dayFilter())
		}
		p.add(rule, "从这个时刻起按间隔提醒")

	case len(rule.ByWeekdays) > 0:
		rule.Kind = domain.KindWeekly
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "每周这几天提醒")

	case p.keywordWeekly:
		// "每周" on its own is a one-week step from today, leaving
		// the phase to the anchor rather than assuming a weekday.
		rule.Kind = domain.KindInterval
		rule.ByTimes = nil
		anchor := p.now.UTC().Truncate(time.Minute)
		rule.AnchorAt = &anchor
		rule.Interval = &domain.Interval{N: 1, Unit: "week"}
		p.add(rule, "每过一周提醒")

	case len(rule.ByMonthDays) > 0:
		rule.Kind = domain.KindMonthly
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "每月这一天提醒")

	case p.keywordDaily:
		rule.Kind = domain.KindDaily
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "每天提醒")

	case p.keywordWorkday:
		rule.Kind = domain.KindWorkday
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "工作日提醒（含调休，按节假日日历）")

	case p.keywordWeekend:
		rule.Kind = domain.KindWeekly
		rule.ByWeekdays = []int{6, 7}
		if len(rule.ByTimes) == 0 {
			rule.ByTimes = []string{"09:00"}
		}
		p.add(rule, "每周六、周日提醒")

	case p.keywordMonthEnd:
		// The interval engine clamps a month end: 1/31 + one month
		// becomes 2/28. Anchoring on the last day of this month
		// therefore means "the last day of every month".
		rule.Kind = domain.KindInterval
		rule.ByTimes = nil
		last := endOfMonth(p.now.Local())
		anchor := atOnDay(last, "09:00").UTC()
		rule.AnchorAt = &anchor
		rule.Interval = &domain.Interval{N: 1, Unit: "month"}
		p.add(rule, "每月最后一天提醒")

	case len(rule.ByTimes) > 0:
		// "早上九点" with no day and no repeat word: the next
		// working day is the least surprising reading.
		day := nextWorkday(p.now, clockMinutes(rule.ByTimes[0]))
		rule.Kind = domain.KindOnce
		rule.At = day.UTC()
		rule.ByTimes = nil
		p.add(rule, "下一个工作日的这个时刻，只提醒一次")
		// A phrase without a repeat word can also mean every day;
		// offer that as a second reading.
		every := domain.RuleSpec{Kind: domain.KindDaily, ByTimes: append([]string(nil), p.times...)}
		p.add(every, "或者每天这个时刻提醒")
	}
}

// dayFilter is the calendar filter a day word puts on an interval.
func (p *parser) dayFilter() domain.CalendarFilter {
	if p.keywordWeekend {
		return domain.CalendarFilter{Mode: "include", Kind: "gregorian", Match: "weekend"}
	}
	return domain.CalendarFilter{Mode: "include", Kind: "workday", Match: "workday"}
}

// add keeps a reading, with the phrase the UI shows beside it.
func (p *parser) add(rule domain.RuleSpec, label string) {
	p.rules = append(p.rules, Candidate{Rule: rule, Label: label})
}

// atOrToday is the named day, or today when the phrase named none.
func (p *parser) atOrToday() time.Time {
	if p.hasAt {
		return p.at
	}
	return midnight(p.now)
}

// firstMoment puts a list of day times on a named day. The first one
// that is still in the future wins; if they have all passed, the day
// moves forward one. "now" comes from the caller's clock, never from
// the machine's, so the same phrase is parsed the same way in a test.
func (p *parser) firstMoment(times []string) time.Time {
	day := p.at
	if len(times) == 0 {
		return day
	}
	base := midnight(day)
	for _, text := range times {
		candidate := atOnDay(base, text)
		if candidate.After(p.now) {
			return candidate
		}
	}
	return atOnDay(base.AddDate(0, 0, 1), times[0])
}

// atOnDay puts "HH:MM" on a day.
func atOnDay(day time.Time, text string) time.Time {
	minutes := clockMinutes(text)
	local := day.Local()
	return time.Date(local.Year(), local.Month(), local.Day(), minutes/60, minutes%60, 0, 0, time.Local)
}

// clockMinutes reads "HH:MM" as minutes after midnight.
func clockMinutes(text string) int {
	parts := strings.Split(text, ":")
	if len(parts) != 2 {
		return 9 * 60
	}
	hour, _ := number(parts[0])
	minute, _ := number(parts[1])
	return hour*60 + minute
}

// validHourMinute says whether a clock reading is possible.
func validHourMinute(hour, minute int) bool {
	return hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59
}

// endOfMonth is the last day of the month the moment falls in.
func endOfMonth(at time.Time) time.Time {
	local := at.Local()
	first := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, time.Local)
	return first.AddDate(0, 1, -1)
}

// nextWorkday is the first working day after now, at the given minute.
func nextWorkday(now time.Time, minuteOfDay int) time.Time {
	day := midnight(now)
	for i := 1; i <= 14; i++ {
		candidate := day.AddDate(0, 0, i)
		if calendar.IsWorkday(candidate) {
			return atOnDay(candidate, fmt.Sprintf("%02d:%02d", minuteOfDay/60, minuteOfDay%60))
		}
	}
	return atOnDay(day.AddDate(0, 0, 1), fmt.Sprintf("%02d:%02d", minuteOfDay/60, minuteOfDay%60))
}

// numberInt is number for plain Arabic digits, used where a Chinese
// digit would not do.
func numberInt(text string) (int, bool) {
	n, err := strconv.Atoi(text)
	return n, err == nil
}
