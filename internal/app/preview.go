package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/simpleremind/app/internal/calendar"
	"github.com/simpleremind/app/internal/domain"
)

// previewPanel is what the rule will do: the times ahead, how many there
// are, and what to notice about them.
//
// The times come from the rule itself, so what is shown here is what
// will actually happen.
func (s *state) previewPanel(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		rule := s.draft.Get().Rule
		preview := rule.Preview(s.now(), 10)

		return core.View{
			TestID: "preview-panel",
			Style:  core.Style{Gap: 10},
			Children: []core.Node{
				s.previewSummary(cx, preview),
				s.previewList(cx, preview),
				s.previewWarnings(cx, preview),
				s.previewExpression(cx, rule),
			},
		}
	})
}

// previewSummary is the head of the preview: what the rule says of
// itself, and how often it fires.
func (s *state) previewSummary(cx *core.Scope, preview domain.Preview) core.Node {
	colors := ui.ColorsOf(cx)
	rule := s.draft.Get().Rule
	parts := []string{
		fmt.Sprintf("今天 %d 次", preview.Today),
		fmt.Sprintf("本周 %d 次", preview.ThisWeek),
		fmt.Sprintf("本月 %d 次", preview.ThisMonth),
	}
	return core.View{
		TestID: "preview-summary",
		Style:  core.Style{Gap: 4},
		Children: []core.Node{
			core.Text{Content: rule.DescribeAt(s.now()), Style: ui.TypeTitle},
			core.Text{Content: strings.Join(parts, " · "), StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

// previewList is the next firings, soonest first.
func (s *state) previewList(cx *core.Scope, preview domain.Preview) core.Node {
	if len(preview.Items) == 0 {
		return core.View{
			TestID: "preview-empty",
			Style:  core.Style{Padding: core.All(12)},
			Children: []core.Node{
				core.Text{Content: "这条规则不会触发", Style: ui.TypeBody},
			},
		}
	}
	var rows []core.Node
	for i, item := range preview.Items {
		rows = append(rows, s.previewRow(cx, item, i == 0))
	}
	return core.View{
		TestID: "preview-list",
		Style:  core.Style{Gap: 2},
		Children: []core.Node{
			core.Text{Content: "接下来", Style: ui.TypeCaption},
			core.View{
				Style:    core.Style{Gap: 0},
				Children: rows,
			},
		},
	}
}

// previewRow is one firing in the list.
func (s *state) previewRow(cx *core.Scope, item domain.PreviewItem, first bool) core.Node {
	colors := ui.ColorsOf(cx)
	local := item.At.Local()
	parts := []string{
		local.Format("01-02"),
		calendar.WeekdayShort(local),
		local.Format("15:04"),
	}
	if item.Lunar != "" {
		parts = append(parts, item.Lunar)
	}
	if item.DayNote != "" && item.DayNote != "工作日" && item.DayNote != "休息日" {
		parts = append(parts, item.DayNote)
	}
	parts = append(parts, item.CalendarNotes...)
	parts = append(parts, domain.FormatCountdown(item.At, s.now()))

	return core.View{
		TestID: fmt.Sprintf("preview-item-%d", previewIndex(item)),
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Symmetric(6, 8),
		},
		Children: []core.Node{
			core.Text{Content: strings.Join(parts, " · "), Style: ui.TypeBody},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				if len(item.Warnings) == 0 {
					return core.View{}
				}
				return core.Text{
					Content: item.Warnings[0],
					StyleFunc: func() core.Style {
						return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
					},
				}
			}),
		},
	}
}

// previewIndex is a stable number for a firing, so that a test can find
// it again.
func previewIndex(item domain.PreviewItem) int {
	return int(item.At.Unix() / 60)
}

// previewWarnings are the things to notice about the rule.
func (s *state) previewWarnings(cx *core.Scope, preview domain.Preview) core.Node {
	if len(preview.Warnings) == 0 {
		return core.View{}
	}
	colors := ui.ColorsOf(cx)
	var rows []core.Node
	for _, text := range preview.Warnings {
		rows = append(rows, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6},
			Children: []core.Node{
				core.Icon{SVGFunc: lucide.CircleAlert, StyleFunc: func() core.Style {
					return core.Style{Color: colors.Muted(), FontSize: 14}
				}},
				core.Text{Content: text, StyleFunc: func() core.Style {
					return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
				}},
			},
		})
	}
	return core.View{
		TestID:   "preview-warnings",
		Style:    core.Style{Gap: 4},
		Children: rows,
	}
}

// previewExpression is the rule's cron expression, when it has one.
//
// When it does not, the app says why rather than leaving the user to
// wonder: an expression that meant something else would be worse than
// none.
func (s *state) previewExpression(cx *core.Scope, rule domain.RuleSpec) core.Node {
	colors := ui.ColorsOf(cx)
	converted := domain.ConvertRule(rule)
	if !converted.Exists {
		return core.View{
			TestID: "preview-no-cron",
			Style:  core.Style{Gap: 4},
			Children: []core.Node{
				core.Text{Content: converted.Note, StyleFunc: func() core.Style {
					return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
				}},
			},
		}
	}
	return core.View{
		TestID: "preview-cron",
		Style:  core.Style{Gap: 4},
		Children: []core.Node{
			core.Text{Content: "cron：" + converted.Expr, StyleFunc: func() core.Style {
				return ui.TypeCaption.Merge(core.Style{Color: colors.Muted()})
			}},
		},
	}
}

// previewOf is the preview of a rule that is not being edited, for the
// detail panel.
func (s *state) previewOf(cx *core.Scope, rule domain.RuleSpec) core.Node {
	preview := rule.Preview(s.now(), 5)
	var rows []core.Node
	for _, item := range preview.Items {
		local := item.At.Local()
		rows = append(rows, core.Text{
			Content: fmt.Sprintf("%s %s · %s", local.Format("01-02 15:04"),
				calendar.WeekdayShort(local), domain.FormatCountdown(item.At, s.now())),
			Style: ui.TypeBody,
		})
	}
	if len(rows) == 0 {
		rows = append(rows, core.Text{Content: "这条规则不会触发", Style: ui.TypeBody})
	}
	return core.View{
		TestID: "detail-preview",
		Style:  core.Style{Gap: 4},
		Children: append([]core.Node{
			core.Text{Content: "接下来", Style: ui.TypeCaption},
		}, rows...),
	}
}

// previewTime is the moment a reminder next fires, in a phrase.
func previewTime(rule domain.RuleSpec, now time.Time) string {
	at, ok := rule.Next(now)
	if !ok {
		return "不再触发"
	}
	return domain.FormatMoment(now, at)
}
