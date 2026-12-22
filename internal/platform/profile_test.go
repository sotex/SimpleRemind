package platform

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func has(list []string, id string) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

func TestTierChannels(t *testing.T) {
	cases := []struct {
		name       string
		profile    Profile
		wantCount  int
		wantHas    []string
		wantAbsent []string
	}{
		{
			name:      "windows has every channel",
			profile:   Profile{OS: core.OSWindows},
			wantCount: len(allChannels),
			wantHas:   []string{"fullscreen", "hud", "desktop_pet", "desktop_card"},
		},
		{
			name:      "macos has every channel",
			profile:   Profile{OS: core.OSMacOS},
			wantCount: len(allChannels),
			wantHas:   []string{"fullscreen", "hud", "desktop_pet"},
		},
		{
			name:      "linux on x11 has every channel",
			profile:   Profile{OS: core.OSLinux, DisplayServer: "x11"},
			wantCount: len(allChannels),
			wantHas:   []string{"fullscreen", "hud", "desktop_pet"},
		},
		{
			name:      "linux on wayland drops window channels",
			profile:   Profile{OS: core.OSLinux, DisplayServer: "wayland"},
			wantCount: len(waylandChannels),
			wantHas:   []string{"system_notification", "app_toast", "desktop_card", "badge"},
			wantAbsent: []string{"fullscreen", "hud", "desktop_pet"},
		},
		{
			name:      "an unknown platform gets the safe minimum",
			profile:   Profile{OS: core.OS("web")},
			wantCount: len(minimalChannels),
			wantHas:   []string{"system_notification", "app_toast", "badge"},
			wantAbsent: []string{"fullscreen", "hud", "desktop_pet", "notification_actions"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.profile.AvailableChannels()
			if len(got) != tc.wantCount {
				t.Errorf("got %d channels (%v), want %d", len(got), got, tc.wantCount)
			}
			for _, id := range tc.wantHas {
				if !has(got, id) {
					t.Errorf("missing %q in %v", id, got)
				}
			}
			for _, id := range tc.wantAbsent {
				if has(got, id) {
					t.Errorf("unexpected %q in %v", id, got)
				}
			}
		})
	}
}

func TestCapabilitiesDoNotDecideChannels(t *testing.T) {
	// A headless harness reports every capability false. A Windows
	// profile with no capabilities must still offer all channels, or
	// the tier promise would break in tests and web builds.
	p := Profile{OS: core.OSWindows}
	if len(p.AvailableChannels()) != len(allChannels) {
		t.Fatalf("capabilities changed the channel list: %v", p.AvailableChannels())
	}
}

func TestResolveChannelsFallsBackAndDeduplicates(t *testing.T) {
	wayland := Profile{OS: core.OSLinux, DisplayServer: "wayland"}
	got := wayland.ResolveChannels([]string{"fullscreen", "hud", "desktop_card", "system_notification"})
	want := []string{"system_notification", "desktop_card"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestResolveChannelsKeepsWindowsOrder(t *testing.T) {
	win := Profile{OS: core.OSWindows}
	in := []string{"desktop_pet", "system_notification", "desktop_pet"}
	got := win.ResolveChannels(in)
	want := []string{"desktop_pet", "system_notification"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTierAndWayland(t *testing.T) {
	cases := []struct {
		p        Profile
		tier     string
		wayland  bool
	}{
		{Profile{OS: core.OSWindows}, "Tier 1", false},
		{Profile{OS: core.OSMacOS}, "Tier 2", false},
		{Profile{OS: core.OSLinux, DisplayServer: "x11"}, "Tier 3", false},
		{Profile{OS: core.OSLinux, DisplayServer: "wayland"}, "Tier 3", true},
		{Profile{OS: core.OS("web")}, "兼容模式", false},
	}
	for _, tc := range cases {
		if got := tc.p.Tier(); got != tc.tier {
			t.Errorf("tier = %q, want %q", got, tc.tier)
		}
		if got := tc.p.IsWayland(); got != tc.wayland {
			t.Errorf("IsWayland = %v, want %v", got, tc.wayland)
		}
	}
}

func TestNotificationPermissionText(t *testing.T) {
	cases := map[core.NotificationPermission]string{
		core.NotificationsGranted:     "已允许",
		core.NotificationsDenied:      "已拒绝（需到系统设置开启）",
		core.NotificationsUnavailable: "当前环境不可用",
		core.NotificationsNotAsked:    "尚未询问",
	}
	for p, want := range cases {
		if got := NotificationPermissionText(p); got != want {
			t.Errorf("permission %v = %q, want %q", p, got, want)
		}
	}
}
