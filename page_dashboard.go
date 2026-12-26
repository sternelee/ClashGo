package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sternelee/clashgo/internal/clash"
)

// dashboard is the app's home: core status, outbound mode, running toggle,
// traffic and quick numbers.
func (a *App) dashboard(cx *core.Scope) []core.Node {
	return []core.Node{
		core.Scroll{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{core.View{Style: core.Style{Padding: core.All(16), Gap: 14, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
				a.dashboardStatus(cx),
				core.Dynamic(func(cx *core.Scope) core.Node {
					order := dashOrder(a.settings.Get().DashOrder)
					nodes := make([]core.Node, 0, len(order))
					for _, name := range order {
						card := name
						nodes = append(nodes, core.Show{
							When: func() bool { return a.dashboardCardShown(card) },
							Then: func(cx *core.Scope) core.Node { return a.dashboardCard(cx, card) },
						})
					}
					return core.View{Style: core.Style{Gap: 14}, Children: nodes}
				}),
				a.errorBanner(cx),
				a.noticeBanner(cx),
			}}},
		},
	}
}

// dashboardCardShown reports whether the named card is switched on.
func (a *App) dashboardCardShown(name string) bool {
	st := a.settings.Get()
	switch name {
	case "mode":
		return st.ShowModeCard
	case "traffic":
		return st.ShowTrafficCard
	case "memory":
		return st.ShowMemoryCard
	case "overview":
		return st.ShowOverviewCard
	}
	return false
}

// dashboardCard builds the named card.
func (a *App) dashboardCard(cx *core.Scope, name string) core.Node {
	switch name {
	case "mode":
		return a.dashboardMode(cx)
	case "traffic":
		return a.dashboardTraffic(cx)
	case "memory":
		return a.dashboardMemory(cx)
	case "overview":
		return a.dashboardStats(cx)
	}
	return core.View{}
}

func (a *App) dashboardStatus(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	statusText := func() string {
		if a.busy.Get() {
			return a.t("Applying…")
		}
		if a.running.Get() {
			return a.t("Running")
		}
		return a.t("Stopped")
	}
	statusColor := func() core.Color {
		if a.running.Get() {
			return colors.Up()
		}
		return colors.Muted()
	}
	activeName := func() string {
		id := a.activeID.Get()
		for _, p := range a.profiles.Get() {
			if p.Name != "" && p.ID == id {
				return p.Name
			}
		}
		return a.t("Default")
	}
	// One toggle button that reads Start while stopped and Stop while running,
	// the way FlClash's single switch does.
	toggle := func() core.Node {
		if a.running.Get() {
			return ui.Button{
				Text: a.t("Stop"), Label: a.t("Stop core"), Icon: lucide.Square,
				Variant: ui.ButtonSecondary, Disabled: a.busy.Get,
				TestID: "core-toggle", OnPress: a.toggleRunning,
			}
		}
		return ui.Button{
			Text: a.t("Start"), Label: a.t("Start core"), Icon: lucide.Play,
			Variant: ui.ButtonPrimary, Disabled: a.busy.Get,
			TestID: "core-toggle", OnPress: a.toggleRunning,
		}
	}
	// The group and node pickers, each on its own line so they fit a phone's
	// width; hidden while the profile defines no groups.
	pickers := core.Show{
		When: func() bool { return len(proxyGroups(a.proxies.Get())) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				row(
					core.Text{Content: a.t("Group"), StyleFunc: func() core.Style {
						return core.Style{Width: core.Pt(44), FontSize: 12, Color: colors.Muted()}
					}},
					core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node {
							gs := proxyGroups(a.proxies.Get())
							opts := make([]ui.Option[string], 0, len(gs))
							for _, name := range gs {
								opts = append(opts, ui.Option[string]{Value: name, Label: name})
							}
							return ui.Select[string]{
								Label: a.t("Group"), Options: opts, Value: a.dashGroup, OnChange: a.dashGroupSel.Set,
								TestID: "quick-group", Style: core.Style{Width: core.Pct(100)},
							}
						}),
					}},
				),
				row(
					core.Text{Content: a.t("Node"), StyleFunc: func() core.Style {
						return core.Style{Width: core.Pt(44), FontSize: 12, Color: colors.Muted()}
					}},
					core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node {
							g := a.dashGroup()
							all := a.proxies.Get()
							grp := all[g]
							opts := make([]ui.Option[string], 0, len(grp.All))
							for _, n := range grp.All {
								label := n
								if p, ok := all[n]; ok && p.Delay() > 0 {
									label = n + " · " + itoa(p.Delay()) + " ms"
								}
								opts = append(opts, ui.Option[string]{Value: n, Label: label})
							}
							return ui.Select[string]{
								Label: a.t("Node"), Options: opts,
								Value:    func() string { return a.proxies.Get()[g].Now },
								OnChange: func(v string) { a.selectProxy(g, v) },
								TestID:   "quick-node", Style: core.Style{Width: core.Pct(100)},
							}
						}),
					}},
				),
			}}
		},
	}
	return card(cx,
		row(
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: statusColor()}
			}},
			core.Text{ContentFunc: statusText, StyleFunc: func() core.Style {
				return core.Style{FontSize: 22, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
			}},
			ui.Spacer{},
			core.Dynamic(func(cx *core.Scope) core.Node { return toggle() }),
		),
		row(
			ui.Button{Text: a.t("Restart core"), Label: a.t("Restart core"), Icon: lucide.RefreshCw, Size: ui.SizeSmall,
				Variant: ui.ButtonSecondary, TestID: "quick-restart", OnPress: a.restartCore},
			ui.Button{Text: a.t("Flush DNS cache"), Label: a.t("Flush DNS cache"), Icon: lucide.Zap, Size: ui.SizeSmall,
				Variant: ui.ButtonSecondary, TestID: "quick-flush-dns", OnPress: a.flushDNS},
			ui.Spacer{},
		),
		pickers,
		core.Show{
			When: func() bool { return a.activeNodeText() != "" },
			Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "active-node", ContentFunc: a.activeNodeText, StyleFunc: func() core.Style {
					return core.Style{FontSize: 12, Color: colors.Muted()}
				}}
			},
		},
		row(
			core.Text{Content: a.t("Profile"), StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(44), FontSize: 12, Color: colors.Muted()}
			}},
			core.Text{TestID: "active-profile", ContentFunc: activeName, StyleFunc: func() core.Style {
				return core.Style{FlexGrow: 1, FontSize: 13, Color: colors.Text()}
			}},
			core.Text{ContentFunc: func() string {
				if v := a.version.Get(); v != "" {
					return "mihomo " + v
				}
				return ""
			}, StyleFunc: func() core.Style {
				return core.Style{FontSize: 12, Color: colors.Muted()}
			}},
		),
	)
}

// activeNodeText names the node the dashboard's selected group currently uses.
func (a *App) activeNodeText() string {
	g := a.dashGroup()
	if g == "" {
		return ""
	}
	p := a.proxies.Get()[g]
	if p.Now == "" {
		return ""
	}
	return g + " → " + p.Now
}

func (a *App) dashboardMode(cx *core.Scope) core.Node {
	mode := func() string {
		m := a.settings.Get().Mode
		if m == "" {
			return "rule"
		}
		return m
	}
	setMode := func(m string) { a.setMode(m) }
	return card(cx,
		sectionTitle(cx, a.t("Outbound mode")),
		ui.Tabs[string]{
			TestID:  "mode-tabs",
			Variant: ui.TabsSegmented,
			Options: []ui.Option[string]{
				{Value: "rule", Label: a.t("Rule"), TestID: "mode-rule"},
				{Value: "global", Label: a.t("Global"), TestID: "mode-global"},
				{Value: "direct", Label: a.t("Direct"), TestID: "mode-direct"},
			},
			Value:    mode,
			OnChange: setMode,
		},
		mutedFunc(cx, func() string {
			switch mode() {
			case "global":
				return a.t("All traffic goes through the selected node in GLOBAL.")
			case "direct":
				return a.t("All traffic goes out directly.")
			default:
				return a.t("Traffic follows the profile's rules.")
			}
		}),
	)
}

func (a *App) dashboardTraffic(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return card(cx,
		sectionTitle(cx, a.t("Traffic")),
		row(
			core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
				muted(cx, a.t("Download")),
				core.Text{TestID: "down-speed", ContentFunc: func() string { return formatSpeed(a.traffic.Get().Down) },
					StyleFunc: func() core.Style {
						return core.Style{FontSize: 30, FontWeight: core.FontWeightBold, Color: colors.Down()}
					}},
				mutedFunc(cx, func() string { return a.t("total ") + formatBytes(a.traffic.Get().DownTotal) }),
			}},
			core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
				muted(cx, a.t("Upload")),
				core.Text{TestID: "up-speed", ContentFunc: func() string { return formatSpeed(a.traffic.Get().Up) },
					StyleFunc: func() core.Style {
						return core.Style{FontSize: 30, FontWeight: core.FontWeightBold, Color: colors.Up()}
					}},
				mutedFunc(cx, func() string { return a.t("total ") + formatBytes(a.traffic.Get().UpTotal) }),
			}},
		),
		core.Canvas{
			TestID: "traffic-chart",
			Style:  core.Style{Height: core.Pt(120), Width: core.Pct(100)},
			Label:  a.t("Traffic history"),
			Draw: func(d *core.Drawing, size core.Size) {
				st := a.traffic.Get()
				d.SetFillColor(colors.Inset())
				d.BeginPath().RoundRect(0, 0, float32(size.Width), float32(size.Height), 8).Fill()
				n := len(st.History)
				if n < 2 {
					return
				}
				var maxV float64 = 1
				for _, p := range st.History {
					if float64(p.Down) > maxV {
						maxV = float64(p.Down)
					}
					if float64(p.Up) > maxV {
						maxV = float64(p.Up)
					}
				}
				w, h := float32(size.Width), float32(size.Height)
				step := w / float32(60-1)
				base := float32(59)
				if n < 60 {
					base = float32(n - 1)
				}
				line := func(get func(TrafficPoint) int64, color core.Color) {
					d.SetStrokeColor(color).SetLineWidth(2)
					d.BeginPath()
					for i, p := range st.History {
						x := (float32(i) + (60 - float32(n))) * step
						y := h - float32(clamp01(float64(get(p))/maxV))*h*0.9 - 4
						if i == 0 {
							d.MoveTo(x, y)
						} else {
							d.LineTo(x, y)
						}
					}
					d.Stroke()
				}
				line(func(p TrafficPoint) int64 { return p.Down }, colors.Down())
				line(func(p TrafficPoint) int64 { return p.Up }, colors.Up())
				_ = base
			},
		},
	)
}

// dashboardMemory shows the core's memory use and its recent history.
func (a *App) dashboardMemory(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return card(cx,
		row(
			sectionTitle(cx, a.t("Memory")),
			ui.Spacer{},
			core.Text{TestID: "memory-value", ContentFunc: func() string {
				return formatBytes(int64(a.memory.Get().InUse))
			}, StyleFunc: func() core.Style {
				return core.Style{FontSize: 13, FontWeight: core.FontWeightMedium, Color: colors.Text()}
			}},
		),
		core.Canvas{
			TestID: "memory-chart",
			Label:  a.t("Memory history"),
			Style:  core.Style{Height: core.Pt(70), Width: core.Pct(100)},
			Draw: func(d *core.Drawing, size core.Size) {
				st := a.memory.Get()
				w, h := float32(size.Width), float32(size.Height)
				d.SetFillColor(colors.Inset())
				d.BeginPath().RoundRect(0, 0, w, h, 8).Fill()
				n := len(st.History)
				if n < 2 {
					return
				}
				var maxV uint64 = 1
				for _, v := range st.History {
					if v > maxV {
						maxV = v
					}
				}
				step := w / float32(60-1)
				d.SetStrokeColor(colors.Accent()).SetLineWidth(2)
				d.BeginPath()
				for i, v := range st.History {
					x := (float32(i) + (60 - float32(n))) * step
					y := h - float32(clamp01(float64(v)/float64(maxV)))*h*0.85 - 4
					if i == 0 {
						d.MoveTo(x, y)
					} else {
						d.LineTo(x, y)
					}
				}
				d.Stroke()
			},
		},
	)
}

func (a *App) dashboardStats(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	stat := func(label string, value func() string, testID string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
			muted(cx, label),
			core.Text{TestID: testID, ContentFunc: value,
				StyleFunc: func() core.Style {
					return core.Style{FontSize: 22, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
				}},
		}}
	}
	return card(cx,
		sectionTitle(cx, a.t("Overview")),
		row(
			stat(a.t("Connections"), func() string { return itoa(len(a.conns.Get().Connections)) }, "stat-conns"),
			stat(a.t("Memory"), func() string { return formatBytes(a.conns.Get().Memory) }, "stat-memory"),
			stat(a.t("Downloaded"), func() string { return formatBytes(a.traffic.Get().DownTotal) }, "stat-down"),
			stat(a.t("Uploaded"), func() string { return formatBytes(a.traffic.Get().UpTotal) }, "stat-up"),
		),
		row(
			stat(a.t("Groups"), func() string { return itoa(len(proxyGroups(a.proxies.Get()))) }, "stat-groups"),
			stat(a.t("Nodes"), func() string { return itoa(nodeCount(a.proxies.Get())) }, "stat-nodes"),
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{Style: core.Style{FlexGrow: 1}},
		),
	)
}

// errorBanner shows the last error, if any.
func (a *App) errorBanner(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool { return a.errText.Get() != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.View{StyleFunc: func() core.Style {
				return core.Style{Background: colors.Surface(), CornerRadius: 10, Padding: core.All(12),
					BorderWidth: 1, BorderColor: colors.Danger()}
			}, Children: []core.Node{
				core.Text{TestID: "error-text", ContentFunc: a.errText.Get, StyleFunc: func() core.Style {
					return core.Style{FontSize: 12, Color: colors.Danger()}
				}},
			}}
		},
	}
}

// nodeCount counts the proxy nodes (not groups) the core reports, leaving out
// the built-in outbounds.
func nodeCount(proxies map[string]clash.Proxy) int {
	n := 0
	for _, p := range proxies {
		if len(p.All) > 0 {
			continue
		}
		switch p.Type {
		case "Direct", "Reject", "RejectDrop", "Compatible", "Pass", "Dns":
			continue
		}
		n++
	}
	return n
}
