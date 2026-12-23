package app

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// toggleSettings opens the settings, or closes them.
func (s *state) toggleSettings() {
	s.diag("toggleSettings: editing=%q open=%v", s.editing.Get(), s.settingsOpen.Get())
	if s.editing.Get() != "" {
		// The editor keeps its draft; the settings take the pane only
		// when nothing is being edited.
		return
	}
	s.settingsOpen.Set(!s.settingsOpen.Get())
	s.diag("toggleSettings -> open=%v", s.settingsOpen.Get())
}

// settingsView is the app's settings: how far a new reminder may
// interrupt by default, and the part of the day the app keeps quiet
// in. Every change is saved as it is made, the way the reminders are.
func (s *state) settingsView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)

	levels := make([]ui.Option[int], 0, len(domain.LevelNames))
	for i, name := range domain.LevelNames {
		levels = append(levels, ui.Option[int]{Value: i, Label: name})
	}

	return core.View{
		TestID: "settings",
		Style:  core.Style{Padding: core.All(20), Gap: 14, FlexGrow: 1},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					core.Icon{SVG: lucide.Settings(), StyleFunc: func() core.Style {
						return core.Style{Width: core.Pt(18), Height: core.Pt(18), Color: colors.Muted()}
					}},
					core.Text{Content: "设置", Role: core.RoleHeader, Style: ui.TypeHeading},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.IconButton{Icon: lucide.X, Label: "关闭设置", OnPress: s.toggleSettings, TestID: "settings-close"},
				},
			},
			ui.FormRow{
				Title:  "新提醒的默认强度",
				Detail: "新建的提醒最多打扰到这里；单条提醒还可以自己收紧。",
				Control: ui.Select[int]{
					Options:  levels,
					Value:    func() int { return int(s.settings.Get().DefaultMaxLevel) },
					OnChange: func(v int) { s.saveSettingsWith(func(st *domain.Settings) { st.DefaultMaxLevel = domain.Level(v) }) },
					TestID:   "setting-level",
				},
			},
			ui.FormRow{
				Title:  "勿扰时段",
				Detail: "这段时间里只有静默的提醒照常，其余的都攒着；时段一过，一次性告诉你错过了什么。",
				Control: ui.Switch{
					Checked: func() bool { return s.settings.Get().Quiet.Enabled },
					OnChange: func(on bool) {
						s.saveSettingsWith(func(st *domain.Settings) { st.Quiet.Enabled = on })
					},
					TestID: "setting-quiet",
				},
			},
			core.Show{
				When: func() bool { return s.settings.Get().Quiet.Enabled },
				Then: func(cx *core.Scope) core.Node {
					colors := ui.ColorsOf(cx)
					return core.View{
						Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignCenter},
						Children: []core.Node{
							s.quietField(cx, "setting-quiet-start", "从", func() string { return s.settings.Get().Quiet.Start },
								func(v string) { s.saveSettingsWith(func(st *domain.Settings) { st.Quiet.Start = v }) }, base.TimeOfDay{Hour: 23}),
							core.Text{Content: "到", StyleFunc: func() core.Style {
								return core.Style{Color: colors.Muted()}
							}},
							s.quietField(cx, "setting-quiet-end", "", func() string { return s.settings.Get().Quiet.End },
								func(v string) { s.saveSettingsWith(func(st *domain.Settings) { st.Quiet.End = v }) }, base.TimeOfDay{Hour: 8}),
						},
					}
				},
			},
			core.Text{
				Content:   "时段可以跨过零点：从 23:00 到 08:00，管的是整个夜里。",
				StyleFunc: func() core.Style { return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()}) },
			},
			s.systemPanel(cx),
			core.View{
				TestID: "transfer-panel",
				Style:  core.Style{Gap: 8, Margin: core.Symmetric(8, 0)},
				Children: []core.Node{
					core.Text{Content: "导入和导出", Style: ui.TypeLabel},
					core.Text{
						Content:   "JSON 便于阅读和手工修改；完整备份请用数据文件的 VACUUM INTO 导出。规则是事实，cron / RRULE 只是派生视图。",
						StyleFunc: func() core.Style { return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()}) },
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: 8},
						Children: []core.Node{
							ui.Button{
								Text: "导出 JSON", Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
								OnPress: s.exportJSON, TestID: "export-json",
							},
							ui.Button{
								Text: "导入 JSON", Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
								OnPress: s.importJSON, TestID: "import-json",
							},
						},
					},
					core.Text{
						ContentFunc: s.transferStatus.Get,
						StyleFunc: func() core.Style {
							return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
						},
					},
					ui.Input{
						Value:       s.transferText.Get,
						OnChange:    s.transferText.Set,
						Placeholder: "导出的 JSON 会出现在这里；导入时把 JSON 粘到这里。",
						Multiline:   true,
						TestID:      "field-transfer",
					},
				},
			},
		},
	}
}

// systemPanel is the platform part of the settings: whether the app
// starts at login, whether notifications can reach the user, and a
// button to prove it. It also says which tier the app is on and why a
// channel may be missing from the editor.
func (s *state) systemPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	p := s.profile
	var notes []string
	notes = append(notes, "当前平台："+p.Tier())
	if p.IsWayland() {
		notes = append(notes, "Wayland 由合成器摆放窗口，置顶横幅与全屏接管不可用，会退回为通知。")
	}
	return core.View{
		TestID: "system-panel",
		Style:  core.Style{Gap: 10, Margin: core.Symmetric(8, 0)},
		Children: []core.Node{
			core.Text{Content: "系统与通知", Style: ui.TypeLabel},
			ui.FormRow{
				Title:  "开机自启",
				Detail: "默认关闭；开启后由系统在这个用户登录时启动应用。",
				Control: ui.Switch{
					Checked:  s.launchAtLogin.Get,
					OnChange: s.setLaunchAtLogin,
					TestID:   "setting-launch",
				},
			},
			ui.FormRow{
				Title:  "桌面宠物提醒",
				Detail: "提醒触发时宠物跑出来提醒，可点右上角 × 关掉这一次，下次提醒仍会出现；关掉开关则改用系统通知。",
				Control: ui.Switch{
					Checked:  func() bool { return s.settings.Get().Pet },
					OnChange: s.setPet,
					TestID:   "setting-pet",
				},
			},
			ui.FormRow{
				Title:  "通知权限",
				Detail: "系统通知渠道需要它；自检会发出一条真实通知。",
				Control: core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
					Children: []core.Node{
						core.Text{
							ContentFunc: s.notificationState.Get,
							StyleFunc: func() core.Style {
								return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
							},
						},
						ui.Button{
							Text: "通知自检", Variant: ui.ButtonSecondary, Size: ui.SizeSmall,
							OnPress: s.selfTestNotification, TestID: "notification-selftest",
						},
					},
				},
			},
			core.Show{
				When: func() bool { return s.selftestStatus.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{
						ContentFunc: s.selftestStatus.Get,
						StyleFunc: func() core.Style {
							return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
						},
					}
				},
			},
			core.Text{
				ContentFunc: func() string {
					out := notes[0]
					for _, n := range notes[1:] {
						out += " " + n
					}
					return out
				},
				StyleFunc: func() core.Style {
					return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
				},
			},
		},
	}
}

// quietField is one end of the quiet hours, picked as a clock time.
// The settings store it as "HH:MM"; an unreadable value falls back to
// the default for that end until the user picks a time.
func (s *state) quietField(cx *core.Scope, testID, label string, get func() string, set func(string), fallback base.TimeOfDay) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
		Children: []core.Node{
			core.Text{Content: label, StyleFunc: func() core.Style {
				return core.Style{Color: colors.Muted()}
			}},
			ui.TimeField{
				HourCycle: base.HourCycle23,
				Value: func() base.TimeOfDay {
					at, err := time.Parse("15:04", get())
					if err != nil {
						return fallback
					}
					return base.TimeOfDay{Hour: at.Hour(), Minute: at.Minute()}
				},
				OnChange: func(v base.TimeOfDay) {
					set(fmt.Sprintf("%02d:%02d", v.Hour, v.Minute))
				},
				Style:  core.Style{Width: core.Pt(96)},
				TestID: testID,
			},
		},
	}
}

// saveSettingsWith changes the settings in one place and writes them.
func (s *state) saveSettingsWith(change func(*domain.Settings)) {
	st := s.settings.Get()
	change(&st)
	s.saveSettings(st)
}
