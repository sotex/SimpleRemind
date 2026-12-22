package platform

import "github.com/nsgo-dev/nsgo/core"

// Profile is the platform the app is running on, as far as the app cares.
//
// It is a plain value, not a live scope: the app detects one at startup
// and the tests build one by hand. That is what makes the tier rules
// below testable without a desktop.
type Profile struct {
	OS            core.OS
	DisplayServer string // "x11" or "wayland" on Linux, "" elsewhere

	// The capabilities NSGo reports. They are recorded for the UI and
	// for diagnostics, but they do NOT decide which channels are
	// available: a headless harness reports every one of them false even
	// on a platform where the channel works, so the tier rules use the
	// OS and display server instead.
	CanPlaceWindows          bool
	CanFullScreen            bool
	CanTransparentWindows    bool
	CanNotificationActions   bool
	CanScheduleNotifications bool
	CanSetWindowLevel        bool
}

// Detect reads the platform from NSGo's environment.
func Detect(cx *core.Scope) Profile {
	env := cx.Env()
	return Profile{
		OS:                       env.OS(),
		DisplayServer:            env.DisplayServer(),
		CanPlaceWindows:          env.CanPlaceWindows(),
		CanFullScreen:            env.CanFullScreen(),
		CanTransparentWindows:    env.CanMakeWindowsTransparent(),
		CanNotificationActions:   env.CanNotificationActions(),
		CanScheduleNotifications: env.CanScheduleNotifications(),
		CanSetWindowLevel:        env.CanSetWindowLevel(),
	}
}

// allChannels are the eight channels this build can actually draw. The
// rest of the catalog is a plan, not a feature.
var allChannels = []string{
	"system_notification",
	"notification_actions",
	"app_toast",
	"desktop_card",
	"desktop_pet",
	"hud",
	"fullscreen",
	"badge",
}

// waylandChannels are what survives a compositor that places toplevels
// itself: notifications and the in-app surfaces stay, while the ones
// that need precise placement, click-through transparency or a top
// layer over other windows fall back to a notification.
var waylandChannels = []string{
	"system_notification",
	"notification_actions",
	"app_toast",
	"desktop_card",
	"badge",
}

// minimalChannels are the channels offered where the platform is not
// one of the desktop tiers at all.
var minimalChannels = []string{
	"system_notification",
	"app_toast",
	"badge",
}

// AvailableChannels is the tier matrix from the design: Windows and
// macOS get everything, Linux gets everything on X11 and drops the
// window-dependent channels on Wayland, and anything else gets the
// safe minimum. A returned slice is a copy, so a caller cannot change
// the app's list for everyone else.
func (p Profile) AvailableChannels() []string {
	var src []string
	switch p.OS {
	case core.OSWindows, core.OSMacOS:
		src = allChannels
	case core.OSLinux:
		if p.DisplayServer == "wayland" {
			src = waylandChannels
		} else {
			src = allChannels
		}
	default:
		src = minimalChannels
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// Supports says whether a channel is available on this platform.
func (p Profile) Supports(id string) bool {
	for _, channel := range p.AvailableChannels() {
		if channel == id {
			return true
		}
	}
	return false
}

// FallbackChannel is where a channel goes when this platform cannot
// deliver it. A reminder the user asked for must still reach them, so a
// window that cannot be placed or made transparent becomes a plain
// notification. Every tier has the system notification.
func (p Profile) FallbackChannel(id string) string {
	if p.Supports(id) {
		return id
	}
	return "system_notification"
}

// ResolveChannels maps a reminder's channels onto the ones this
// platform can actually deliver. Unavailable channels fall back to a
// notification, duplicates collapse, and the original order is kept so
// the strongest channel the user chose is still the first to deliver.
func (p Profile) ResolveChannels(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		resolved := p.FallbackChannel(id)
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		out = append(out, resolved)
	}
	return out
}

// Tier is the support level the platform promises, for the settings UI.
func (p Profile) Tier() string {
	switch p.OS {
	case core.OSWindows:
		return "Tier 1"
	case core.OSMacOS:
		return "Tier 2"
	case core.OSLinux:
		return "Tier 3"
	default:
		return "兼容模式"
	}
}

// IsWayland says the Linux display is a compositor that owns window
// placement. The settings UI uses it to explain why some channels are
// missing.
func (p Profile) IsWayland() bool {
	return p.OS == core.OSLinux && p.DisplayServer == "wayland"
}

// AvailableChannels is the default list for callers that have no
// platform scope. Prefer Detect(cx).AvailableChannels() in the app.
func AvailableChannels() []string {
	return Profile{OS: core.OSWindows}.AvailableChannels()
}
