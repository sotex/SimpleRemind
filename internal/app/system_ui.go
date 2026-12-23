package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"github.com/simpleremind/app/internal/platform"
)

// setLaunchAtLogin turns the platform's login entry on or off, then
// reads the state back: NSGo may refuse a registration (a macOS app
// outside its bundle, a policy-locked Windows machine), and the truth
// is what the platform reports afterwards, not what was asked for.
func (s *state) setLaunchAtLogin(on bool) {
	platform.SetLaunchAtLogin(s.app, on)
	platform.LaunchAtLogin(s.app, func(actual bool) {
		s.launchAtLogin.Set(actual)
		if on && !actual {
			s.showBanner("无法设置开机自启", "系统拒绝了注册，请到系统设置里手动开启。", "warn")
		}
	})
}

// refreshNotificationState asks the platform again for the current
// notification permission, after a self-test or a settings visit.
func (s *state) refreshNotificationState() {
	platform.NotificationPermission(s.app, func(p core.NotificationPermission) {
		s.notificationState.Set(platform.NotificationPermissionText(p))
	})
}

// selfTestNotification sends a real notification and refreshes the
// permission state, so the user can see at once whether reminders will
// reach them. It asks for permission first when the platform has not
// been asked yet. The result shows right here in the panel, not in the
// top banner: the banner sits over the settings' close button, and a
// notice there left the settings impossible to leave.
func (s *state) selfTestNotification() {
	s.askPermission()
	if err := platform.ShowNotification(s.app, platform.Notification{
		ID:    "self-test",
		Title: "简单提醒 · 通知自检",
		Body:  "如果你看到了这条，提醒就能正常送达。",
	}); err != nil {
		s.selftestStatus.Set("自检失败：" + err.Error())
		return
	}
	s.selftestStatus.Set("已发出一条自检通知，到系统通知里找找它。")
	s.diag("selftest sent")
	s.refreshNotificationState()
}
