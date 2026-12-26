package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// cardRadius is the corner radius shared by the app's cards and rows.
const cardRadius core.Points = 22

// card is a rounded surface card holding children: no border, a soft shadow
// and generous padding, the grouped look the screens share.
func card(cx *core.Scope, children ...core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Background:   colors.Surface(),
				CornerRadius: cardRadius,
				BorderCurve:  core.BorderCurveContinuous,
				Padding:      core.All(16),
				Gap:          12,
				Shadows: []core.BoxShadow{{
					Offset: core.Point{X: 0, Y: 2},
					Blur:   10,
					Color:  core.RGBA(0x000000, 0.05),
				}},
			}
		},
		Children: children,
	}
}

// sectionTitle is a small muted heading above a group of rows.
func sectionTitle(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{
		Content: text,
		Style:   core.Style{FontSize: 13, FontWeight: core.FontWeightMedium, Color: colors.Muted()},
	}
}

// row is a horizontal row with spacing and vertical centering.
func row(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: children}
}

// column is a vertical stack.
func column(gap core.Points, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Column, Gap: gap}, Children: children}
}

// muted is small secondary text following the theme.
func muted(cx *core.Scope, content string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{Content: content, Style: core.Style{FontSize: 12, Color: colors.Muted()}}
}

func mutedFunc(cx *core.Scope, fn func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{ContentFunc: fn, StyleFunc: func() core.Style {
		return core.Style{FontSize: 12, Color: colors.Muted()}
	}}
}

func titleText(cx *core.Scope, content string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{Content: content, Style: core.Style{FontSize: 15, FontWeight: core.FontWeightMedium, Color: colors.Text()}}
}

func titleFunc(cx *core.Scope, fn func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{ContentFunc: fn, StyleFunc: func() core.Style {
		return core.Style{FontSize: 15, FontWeight: core.FontWeightMedium, Color: colors.Text()}
	}}
}

// formatBytes renders a byte count compactly.
func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// formatSpeed renders bytes per second.
func formatSpeed(n int64) string {
	return formatBytes(n) + "/s"
}

func itoa(n int) string { return strconv.Itoa(n) }

// delayBadge colours a measured delay: green when fast, amber when middling,
// red when slow or failed.
func delayBadge(cx *core.Scope, delay int, failed bool) core.Node {
	colors := ui.ColorsOf(cx)
	text := "n/a"
	if failed {
		text = "timeout"
	} else if delay > 0 {
		text = strconv.Itoa(delay) + " ms"
	}
	color := colors.Muted()
	switch {
	case failed:
		color = colors.Danger()
	case delay > 0 && delay < 200:
		color = colors.Up()
	case delay > 0 && delay < 500:
		color = colors.Warn()
	case delay > 0:
		color = colors.Danger()
	}
	return core.Text{Content: text, StyleFunc: func() core.Style {
		return core.Style{FontSize: 12, FontWeight: core.FontWeightMedium, Color: color}
	}}
}

// clamp01 bounds v to [0,1].
func clamp01(v float64) float64 {
	if v < 0 || math.IsNaN(v) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// joinNonEmpty joins the non-empty strings.
func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// noticeBanner shows a transient success message, if any.
func (a *App) noticeBanner(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool { return a.notice.Get() != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.View{StyleFunc: func() core.Style {
				return core.Style{Background: colors.Surface(), CornerRadius: 10, Padding: core.All(12),
					BorderWidth: 1, BorderColor: colors.Border()}
			}, Children: []core.Node{
				core.Text{TestID: "notice-text", ContentFunc: a.notice.Get, StyleFunc: func() core.Style {
					return core.Style{FontSize: 12, Color: colors.Text()}
				}},
			}}
		},
	}
}

// dashCardTitle names a dashboard card in the interface language.
func (a *App) dashCardTitle(card string) string {
	switch card {
	case "mode":
		return a.t("Outbound mode")
	case "traffic":
		return a.t("Traffic")
	case "memory":
		return a.t("Memory")
	case "overview":
		return a.t("Overview")
	}
	return card
}
