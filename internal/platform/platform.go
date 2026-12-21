// Package platform is where the app meets the desktop.
//
// Every NSGo call the app makes goes through this package, so that
// NSGo's changing API touches one place and the rest of the app stays
// about the app.
package platform

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// DataDir is where the app keeps its data: one file, on every platform.
func DataDir(cx *core.Scope) string { return cx.DataDir() }

// Now is the current moment, as the app's clock has it.
func Now(cx *core.Scope) time.Time { return cx.WallTime() }

// SystemWakes is how many times the machine has woken from sleep since
// the app started. The scheduler compares it with the last count to
// know that time passed while the app was asleep.
func SystemWakes(cx *core.Scope) int { return desktop.SystemWakes(cx) }

// SetBadge puts a count on the app's icon in the task bar.
func SetBadge(cx *core.Scope, count int) { cx.SetBadge(count) }

// AvailableChannels are the channels this build can actually deliver.
// The rest of the catalog waits for its turn.
func AvailableChannels() []string {
	return []string{
		"system_notification",
		"notification_actions",
		"app_toast",
		"badge",
	}
}

// RegisterHotKey binds a shortcut that works while another app has the
// focus, and says whether the platform took it. Another app may hold
// the same shortcut, and the app then carries on without it.
func RegisterHotKey(cx *core.Scope, key string, fn func()) bool {
	h := desktop.RegisterHotKey(cx, key, fn)
	if h == nil {
		return false
	}
	switch h.State() {
	case core.HotKeyRegistered:
		return true
	case core.HotKeyPending:
		// The platform has not answered yet; it will say so later, and
		// the app does not wait for it.
		return true
	default:
		return false
	}
}
