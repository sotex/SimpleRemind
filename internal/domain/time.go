package domain

import (
	"fmt"
	"time"
)

// FormatMoment is a moment in a phrase a person reads at a glance: today
// and tomorrow by name, the rest by date.
func FormatMoment(now, t time.Time) string {
	if t.IsZero() {
		return "未设置"
	}
	local := t.Local()
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, local.Location())
	switch day.Sub(today).Hours() / 24 {
	case 0:
		return "今天 " + local.Format("15:04")
	case 1:
		return "明天 " + local.Format("15:04")
	case -1:
		return "昨天 " + local.Format("15:04")
	default:
		if local.Year() == now.Year() {
			return local.Format("01-02 15:04")
		}
		return local.Format("2006-01-02 15:04")
	}
}

// FormatCountdown is how long until a moment, in a phrase: "2 小时后",
// "10 分钟后", "已过期".
func FormatCountdown(t time.Time, now time.Time) string {
	if t.IsZero() {
		return "未设置"
	}
	d := t.Sub(now)
	if d <= 0 {
		return "已过期"
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒后", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟后", int(d.Minutes()))
	case d < 24*time.Hour:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("%d 小时后", h)
		}
		return fmt.Sprintf("%d 小时 %d 分后", h, m)
	default:
		return fmt.Sprintf("%d 天后", int(d.Hours()/24))
	}
}
