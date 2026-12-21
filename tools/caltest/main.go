package main

import (
	"fmt"
	"time"

	"github.com/simpleremind/app/internal/calendar"
)

func main() {
	for _, d := range []string{"2026-01-01", "2026-02-17", "2026-02-14", "2026-06-19", "2025-07-25", "2026-12-21"} {
		t, _ := time.Parse("2006-01-02", d)
		info := calendar.Workday(t)
		l := calendar.LunarOf(t)
		fmt.Printf("%s 工作日=%v 名称=%q 说明=%q 农历=%s\n", d, info.IsWorkday, info.Name, info.Note, l.Describe())
	}
	fmt.Println("覆盖年份:", calendar.CoveredYears())
	// 农历八月十五 -> 公历
	for y := 2026; y <= 2028; y++ {
		s, ok := calendar.LunarSolar(y, 8, 15, false)
		fmt.Printf("农历%d年八月十五 = %v (ok=%v)\n", y, s.Format("2006-01-02"), ok)
	}
	// 闰月：2025 有闰六月，2026 没有
	fmt.Println("2025闰六月:", calendar.LunarYearHasMonth(2025, 6, true))
	fmt.Println("2026闰六月:", calendar.LunarYearHasMonth(2026, 6, true))
	s, ok := calendar.LunarSolar(2025, 6, 1, true)
	fmt.Println("2025闰六月初一 =", s.Format("2006-01-02"), ok)
}
