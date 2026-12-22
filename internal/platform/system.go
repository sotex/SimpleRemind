package platform

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// SetLaunchAtLogin has the system start the app when the user logs in,
// or stops doing so. NSGo writes the right thing for each platform:
// the user's Run key on Windows, SMAppService or a LaunchAgent on macOS,
// and an XDG entry on Linux. A failure is logged by the platform rather
// than returned, so the settings UI reads the state back afterwards.
func SetLaunchAtLogin(cx *core.Scope, on bool) {
	desktop.SetLaunchAtLogin(cx, on)
}

// LaunchAtLogin asks whether the system starts the app at login. NSGo
// answers with what the platform knows; on Flatpak it can only report
// the last reply from this run.
func LaunchAtLogin(cx *core.Scope, done func(on bool)) {
	desktop.LaunchAtLogin(cx, done)
}

// NotificationPermissionText is the state of notification permission,
// in words for the settings UI.
func NotificationPermissionText(p core.NotificationPermission) string {
	switch p {
	case core.NotificationsGranted:
		return "已允许"
	case core.NotificationsDenied:
		return "已拒绝（需到系统设置开启）"
	case core.NotificationsUnavailable:
		return "当前环境不可用"
	default:
		return "尚未询问"
	}
}
