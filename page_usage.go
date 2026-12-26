package main

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// usagePage shows traffic recorded per day with its totals for today, the
// last week and the last 30 days.
func (a *App) usagePage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	barColor := colors.Accent()
	upColor := colors.Up()
	downColor := colors.Down()
	return []core.Node{
		core.Scroll{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{core.View{Style: core.Style{Padding: core.All(16), Gap: 14, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
				row(
					titleText(cx, a.t("Traffic usage")),
					ui.Spacer{},
					ui.Button{Text: a.t("Export CSV"), Label: a.t("Export usage CSV"), Icon: lucide.Download,
						Size: ui.SizeSmall, Variant: ui.ButtonSecondary, TestID: "usage-export", OnPress: a.exportUsage},
					ui.Button{Text: a.t("Clear history"), Label: a.t("Clear usage history"), Icon: lucide.X,
						Size: ui.SizeSmall, Variant: ui.ButtonSecondary, TestID: "usage-clear", OnPress: a.clearUsage},
				),
				card(cx,
					core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{
						usageStat(a, cx, a.t("Today"), func() DayUsage { d := a.todayUsage(); return d }, "usage-today"),
						usageStat(a, cx, a.t("Last 7 days"), func() DayUsage {
							return usageFromSum(a.usageLastDays(7))
						}, "usage-week"),
						usageStat(a, cx, a.t("Last 30 days"), func() DayUsage {
							return usageFromSum(a.usageLastDays(30))
						}, "usage-month"),
					}},
				),
				card(cx,
					sectionTitle(cx, a.t("By day")),
					core.Canvas{
						TestID: "usage-chart",
						Label:  a.t("By day"),
						Style:  core.Style{Height: core.Pt(140), Width: core.Pct(100)},
						OnPress: func(ev core.PressEvent) {
							days := a.usageLastDays(14)
							if len(days) == 0 || a.usageSlot <= 0 {
								return
							}
							if date := pickUsageDay(days, a.usageSlot, float32(ev.Position.X)); date != "" {
								a.usagePicked.Set(date)
							}
						},
						Draw: func(d *core.Drawing, size core.Size) {
							days := a.usageLastDays(14)
							w, h := float32(size.Width), float32(size.Height)
							d.SetFillColor(colors.Inset())
							d.BeginPath().RoundRect(0, 0, w, h, 8).Fill()
							var maxV int64 = 1
							for _, day := range days {
								if t := day.Total(); t > maxV {
									maxV = t
								}
							}
							n := len(days)
							if n == 0 {
								return
							}
							const labelH float32 = 14
							slot := w / float32(n)
							a.usageSlot = slot
							barW := slot * 0.55
							for i, day := range days {
								total := day.Total()
								bh := float32(float64(total)/float64(maxV)) * (h - labelH - 8)
								x := float32(i)*slot + (slot-barW)/2
								y := h - labelH - 4 - bh
								if total == 0 {
									// baseline tick for a day with no traffic
									d.SetFillColor(colors.Border())
									d.BeginPath().RoundRect(x, h-labelH-4, barW, 3, 1.5).Fill()
									continue
								}
								downPart := float32(0)
								if total > 0 {
									downPart = bh * float32(float64(day.Down)/float64(total))
								}
								upPart := bh - downPart
								d.SetFillColor(downColor)
								d.BeginPath().RoundRect(x, y, barW, downPart, 2).Fill()
								if upPart > 0.5 {
									d.SetFillColor(upColor)
									d.BeginPath().RoundRect(x, y+downPart, barW, upPart, 2).Fill()
								}
								d.SetFillColor(barColor)
							}
							// Date labels under a few of the bars (first, last and
							// two in between) and the scale's peak in the corner.
							font := core.Font{Size: 9}
							d.SetFillColor(colors.Muted())
							d.SetTextAlign(core.TextAlignCenter)
							d.SetTextBaseline(core.BaselineMiddle)
							labelY := h - labelH/2 - 1
							for _, i := range usageAxisIndexes(n) {
								date := days[i].Date
								if len(date) >= 10 {
									date = date[5:]
								}
								d.FillText(date, float32(i)*slot+slot/2, labelY, font)
							}
							d.SetTextAlign(core.TextAlignStart)
							d.FillText(formatBytes(maxV), 6, 10, font)
							d.SetTextAlign(core.TextAlignStart)
						},
					},
					row(
						usageLegend(cx, downColor, a.t("Download")),
						usageLegend(cx, upColor, a.t("Upload")),
						ui.Spacer{},
						mutedFunc(cx, func() string {
							if picked := a.usagePicked.Get(); picked != "" {
								for _, day := range a.usageLastDays(14) {
									if day.Date == picked {
										return a.t("Picked ") + picked + " · ↓ " + formatBytes(day.Down) + " ↑ " + formatBytes(day.Up)
									}
								}
							}
							return a.t("Tap a bar to read its traffic")
						}),
					),
				),
				core.Show{
					When: func() bool { return len(a.usage.Get().Profiles) > 0 },
					Then: func(cx *core.Scope) core.Node {
						return card(cx,
							sectionTitle(cx, a.t("By profile")),
							core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
								core.Each(func() []ProfileUsageRow {
									names := map[string]string{}
									for _, p := range a.profiles.Get() {
										names[p.ID] = p.Name
									}
									return usageByProfile(a.usage.Get(), names, a.t("Default"))
								}, func(r ProfileUsageRow) string { return r.ID },
									func(cx *core.Scope, item func() ProfileUsageRow, _ func() int) core.Node {
										return core.Dynamic(func(cx *core.Scope) core.Node {
											r := item()
											return row(
												core.Text{TestID: "usage-profile", Content: r.Name, StyleFunc: func() core.Style {
													return core.Style{FlexGrow: 1, FontSize: 13, Color: colors.Text()}
												}},
												core.Text{Content: "↓ " + formatBytes(r.Usage.Down), StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, Color: colors.Down()}
												}},
												core.Text{Content: "↑ " + formatBytes(r.Usage.Up), StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, Color: colors.Up()}
												}},
												core.Text{Content: formatBytes(r.Usage.Total()), StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, FontWeight: core.FontWeightMedium, Color: colors.Text()}
												}},
											)
										})
									}),
							}},
						)
					},
				},
				core.Show{
					When: func() bool { return len(a.usage.Get().Days) == 0 },
					Then: func(cx *core.Scope) core.Node {
						return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(12)}, Children: []core.Node{
							muted(cx, a.t("No traffic recorded yet")),
							muted(cx, a.t("Traffic the core carries is recorded here by day.")),
						}}
					},
				},
				core.Each(func() []DayUsage {
					days := a.usage.Get().Days
					// newest first
					out := make([]DayUsage, len(days))
					for i := range days {
						out[i] = days[len(days)-1-i]
					}
					return out
				}, func(d DayUsage) string { return d.Date },
					func(cx *core.Scope, item func() DayUsage, _ func() int) core.Node {
						return core.Dynamic(func(cx *core.Scope) core.Node {
							d := item()
							return card(cx,
								row(
									core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
										titleText(cx, d.Date),
										mutedFunc(cx, func() string {
											return a.t("Total") + " " + formatBytes(d.Total())
										}),
									}},
									core.Text{Content: "↓ " + formatBytes(d.Down), StyleFunc: func() core.Style {
										return core.Style{FontSize: 12, Color: colors.Down()}
									}},
									core.Text{Content: "↑ " + formatBytes(d.Up), StyleFunc: func() core.Style {
										return core.Style{FontSize: 12, Color: colors.Up()}
									}},
								),
							)
						})
					}),
			}}},
		},
	}
}

func usageStat(a *App, cx *core.Scope, label string, value func() DayUsage, testID string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
		muted(cx, label),
		core.Text{TestID: testID, ContentFunc: func() string { return formatBytes(value().Total()) },
			StyleFunc: func() core.Style {
				return core.Style{FontSize: 22, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
			}},
		mutedFunc(cx, func() string {
			d := value()
			return "↓ " + formatBytes(d.Down) + "  ↑ " + formatBytes(d.Up)
		}),
	}}
}

func usageLegend(cx *core.Scope, color core.Color, label string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: color}
		}},
		core.Text{Content: label, StyleFunc: func() core.Style {
			return core.Style{FontSize: 12, Color: colors.Muted()}
		}},
	}}
}

// usageAxisIndexes picks the bar indexes that get a date label: the first,
// the last and up to two evenly spaced between them.
func usageAxisIndexes(n int) []int {
	if n <= 0 {
		return nil
	}
	if n <= 4 {
		out := make([]int, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, i)
		}
		return out
	}
	picks := []int{0, n / 3, (2 * n) / 3, n - 1}
	out := make([]int, 0, len(picks))
	seen := map[int]bool{}
	for _, i := range picks {
		if !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	return out
}

// todayUsage returns today's recorded block.
func (a *App) todayUsage() DayUsage {
	days := a.usageLastDays(1)
	if len(days) == 0 {
		return DayUsage{}
	}
	return days[0]
}

// usageFromSum folds a slice of days into one pseudo-day.
func usageFromSum(days []DayUsage) DayUsage {
	var d DayUsage
	for _, x := range days {
		d.Up += x.Up
		d.Down += x.Down
	}
	return d
}

var _ = strconv.Itoa

// pickUsageDay maps a tap at x on the usage chart to the date of the bar under
// it, with slot the width one bar occupies.
func pickUsageDay(days []DayUsage, slot, x float32) string {
	if len(days) == 0 || slot <= 0 || x < 0 {
		return ""
	}
	idx := int(x / slot)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(days) {
		idx = len(days) - 1
	}
	return days[idx].Date
}
