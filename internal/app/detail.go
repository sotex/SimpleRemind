package app

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/domain"
)

// detail shows the selected reminder: what it says, when it fires, and
// how it reaches the user.
func (s *state) detail(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		r, ok := s.selectedReminder()
		if !ok {
			return s.emptyDetail(cx)
		}
		colors := ui.ColorsOf(cx)
		at, hasAt := r.NextAt(s.now())
		var children []core.Node
		children = append(children, core.Text{Content: r.Title, Style: ui.TypeHeading})
		if r.Note != "" {
			children = append(children, core.Text{Content: r.Note, StyleFunc: func() core.Style {
				return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
			}})
		}
		children = append(children,
			ui.FormSection{Title: "时间", Children: []core.Node{
				ui.FormRow{Title: "规则", Detail: r.Rule.DescribeAt(s.now())},
				ui.FormRow{Title: "什么时候", Detail: func() string {
					if !hasAt {
						return "不再触发"
					}
					return domain.FormatMoment(s.now(), at)
				}()},
				ui.FormRow{Title: "还有多久", DetailFunc: func() string {
					if !hasAt {
						return "不再触发"
					}
					return domain.FormatCountdown(at, s.now())
				}},
			}},
			ui.FormSection{Title: "接下来", Children: []core.Node{
				s.previewOf(cx, r.Rule),
			}},
			ui.FormSection{Title: "怎么提醒", Children: []core.Node{
				ui.FormRow{Title: "提醒方式", Detail: s.channelSummary(r)},
				ui.FormRow{Title: "最多打扰到", Detail: r.MaxLevel.String()},
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
				ui.Button{Text: "编辑", Icon: lucide.Pencil, OnPress: func() { s.edit(r.ID) }, TestID: "edit"},
				ui.Button{Text: "试提醒", Icon: lucide.Play, Variant: ui.ButtonGhost, OnPress: func() { s.fire(r, s.firesAt(r, s.now()), true) }, TestID: "test"},
				ui.Button{Text: "推迟 10 分钟", Variant: ui.ButtonGhost, OnPress: func() { s.snooze(r.ID, 10*time.Minute) }, TestID: "snooze"},
			}},
		)
		return core.View{
			TestID: "detail",
			Style:  core.Style{FlexGrow: 1},
			Children: []core.Node{
				core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					core.View{Style: core.Style{Padding: core.All(20), Gap: 18}, Children: children},
				}},
			},
		}
	})
}

// emptyDetail says nothing is selected.
func (s *state) emptyDetail(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "empty-detail",
		Style:  core.Style{FlexGrow: 1, Padding: core.All(24), Gap: 8, AlignItems: core.AlignStart},
		Children: []core.Node{
			core.Text{Content: "还没有选中提醒", Style: ui.TypeTitle},
			core.Text{Content: "在左边选一条，或者新建一条。", StyleFunc: func() core.Style {
				return ui.TypeBody.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

// channelSummary is the reminder's channels in a phrase.
func (s *state) channelSummary(r domain.Reminder) string {
	names := r.ChannelNames()
	if len(names) == 0 {
		return "还没有选提醒方式"
	}
	out := ""
	for i, n := range names {
		if i > 0 {
			out += "、"
		}
		out += n
	}
	return out
}
