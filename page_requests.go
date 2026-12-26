package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sternelee/clashgo/internal/clash"
)

// requestsPage shows live connections and the core's log stream.
func (a *App) requestsPage(cx *core.Scope) []core.Node {
	return []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(10, 16)}, Children: []core.Node{
			ui.Tabs[int]{
				TestID:  "requests-tabs",
				Variant: ui.TabsSegmented,
				Options: []ui.Option[int]{
					{Value: 0, Label: a.t("Connections"), TestID: "requests-connections"},
					{Value: 1, Label: a.t("Logs"), TestID: "requests-logs"},
					{Value: 2, Label: a.t("Rules"), TestID: "requests-rules"},
				},
				Value:    a.requestsTab.Get,
				OnChange: a.requestsTab.Set,
			},
		}},
		core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.Show{
				When: func() bool { return a.requestsTab.Get() == 0 },
				Then: func(cx *core.Scope) core.Node { return a.connectionsView(cx) },
				Else: func(cx *core.Scope) core.Node {
					return core.Show{
						When: func() bool { return a.requestsTab.Get() == 1 },
						Then: func(cx *core.Scope) core.Node { return a.logsView(cx) },
						Else: func(cx *core.Scope) core.Node { return a.rulesView(cx) },
					}
				},
			},
		}},
	}
}

func (a *App) connectionsView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	snap := func() clash.ConnectionSnapshot { return a.conns.Get() }
	filtered := func() []clash.Connection {
		all := filterByChain(snap().Connections, a.connChain.Get())
		if a.connSort.Get() {
			all = sortConnectionsByTraffic(all)
		}
		q := strings.ToLower(strings.TrimSpace(a.connQuery.Get()))
		if q == "" {
			return all
		}
		out := make([]clash.Connection, 0, len(all))
		for _, c := range all {
			if strings.Contains(strings.ToLower(c.Host()), q) || strings.Contains(strings.ToLower(strings.Join(c.Chains, " ")), q) {
				out = append(out, c)
			}
		}
		return out
	}
	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(4, 16)}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
					titleText(cx, a.t("Connections")),
					mutedFunc(cx, func() string {
						s := snap()
						return itoa(len(s.Connections)) + a.t("active · ↓ ") + formatBytes(s.DownloadTotal) + " · ↑ " + formatBytes(s.UploadTotal)
					}),
				}},
				ui.Button{
					Text:     a.t("Close all"),
					Label:    a.t("Close all connections"),
					Icon:     lucide.X,
					Size:     ui.SizeSmall,
					Variant:  ui.ButtonSecondary,
					TestID:   "close-all",
					Disabled: func() bool { return len(snap().Connections) == 0 },
					OnPress: func() {
						go func() {
							_ = a.eng.Client().CloseAllConnections(context.Background())
						}()
					},
				},
			),
		}},
		core.View{Style: core.Style{Padding: core.Symmetric(0, 16), Gap: 8}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					ui.Input{Value: a.connQuery.Get, OnChange: a.connQuery.Set, Placeholder: a.t("Filter connections"),
						TestID: "conn-filter"},
				}},
				ui.ToggleButton{
					Icon:     lucide.ArrowUpDown,
					TextFunc: func() string { return a.t("By traffic") },
					TestID:   "conn-sort",
					On:       func() bool { return a.connSort.Get() },
					OnChange: a.connSort.Set,
				},
			),
		}},
		core.Show{
			When: func() bool { return len(snap().Connections) > 0 },
			Then: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Horizontal:    true,
					HideIndicator: true,
					TestID:        "conn-summary",
					Style:         core.Style{FlexShrink: core.NoShrink},
					Children: []core.Node{
						core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(8, 16)}, Children: []core.Node{
							core.Each(func() []ChainSummary {
								sums := summarizeChains(snap().Connections)
								if len(sums) > 6 {
									sums = sums[:6]
								}
								return sums
							}, func(s ChainSummary) string { return s.Name },
								func(cx *core.Scope, item func() ChainSummary, _ func() int) core.Node {
									return core.Dynamic(func(cx *core.Scope) core.Node {
										sum := item()
										return ui.ToggleButton{
											TextFunc: func() string { return sum.Name + " ×" + itoa(sum.Count) },
											TestID:   "conn-chain-chip",
											On:       func() bool { return a.connChain.Get() == sum.Name },
											OnChange: func(on bool) {
												if on {
													a.connChain.Set(sum.Name)
												} else {
													a.connChain.Set("")
												}
											},
										}
									})
								}),
						}},
					},
				}
			},
		},
		core.Show{
			When: func() bool { return len(snap().Connections) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return emptyState(cx, a.t("No active connections"), a.t("Traffic through the mixed port appears here as it happens."))
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Show{
					When: func() bool { return len(filtered()) == 0 },
					Then: func(cx *core.Scope) core.Node {
						return emptyState(cx, a.t("No matching connections"), a.t("Clear the filter or choose another node."))
					},
					Else: func(cx *core.Scope) core.Node {
						return core.Scroll{
							Style: core.Style{FlexGrow: 1},
							Children: []core.Node{
								core.View{Style: core.Style{Padding: core.All(16), Gap: 8, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
									core.Each(func() []clash.Connection { return filtered() },
										func(c clash.Connection) string { return c.ID },
										func(cx *core.Scope, item func() clash.Connection, _ func() int) core.Node {
											return core.Dynamic(func(cx *core.Scope) core.Node {
												c := item()
												return core.View{
													Role:    core.RoleButton,
													TestID:  "conn-row",
													OnPress: func(core.PressEvent) { a.openConnectionDetail(c) },
													StyleFunc: func() core.Style {
														return core.Style{
															Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
															Padding: core.Symmetric(10, 12), CornerRadius: 10,
															Background: colors.Surface(), BorderWidth: 1, BorderColor: colors.Border(),
														}
													},
													Children: []core.Node{
														core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
															core.Text{Content: c.Host(), StyleFunc: func() core.Style {
																return core.Style{FontSize: 14, FontWeight: core.FontWeightMedium, Color: colors.Text()}
															}},
															muted(cx, strings.Join(c.Chains, " → ")),
														}},
														core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2}, Children: []core.Node{
															core.Text{Content: "↓ " + formatBytes(c.Download), Style: core.Style{FontSize: 12, Color: colors.Down()}},
															core.Text{Content: "↑ " + formatBytes(c.Upload), Style: core.Style{FontSize: 12, Color: colors.Up()}},
														}},
														ui.IconButton{
															Icon:    lucide.X,
															Label:   a.t("Delete ") + c.Host(),
															Variant: ui.IconButtonGhost,
															Size:    24,
															TestID:  "close-conn",
															OnPress: func() { a.closeConnection(c.ID) },
														},
													},
												}
											})
										}),
								}},
							},
						}
					},
				}
			},
		},
		a.connectionDetailDialog(cx),
	}}
}

// connectionDetailDialog shows one connection's full metadata.
func (a *App) connectionDetailDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	rows := func(c clash.Connection) []core.Node {
		out := []core.Node{}
		add := func(label, value string) {
			if value == "" {
				return
			}
			out = append(out, row(
				core.Text{Content: label, StyleFunc: func() core.Style {
					return core.Style{FontSize: 12, Width: core.Pt(96), Color: colors.Muted()}
				}},
				core.Text{Content: value, StyleFunc: func() core.Style {
					return core.Style{FlexGrow: 1, FontSize: 12, Color: colors.Text(), FontFamily: "monospace"}
				}},
			))
		}
		m := c.Metadata
		add(a.t("Host"), c.Host())
		add(a.t("Type"), joinNonEmpty(" ", m.Type, m.Network))
		add(a.t("Rule"), joinNonEmpty(" ", c.RuleType, c.Rule))
		add(a.t("Chains"), strings.Join(c.Chains, " → "))
		add(a.t("Destination"), joinNonEmpty(":", m.DestinationIP, m.DestinationPort))
		add(a.t("Source"), joinNonEmpty(":", m.SourceIP, m.SourcePort))
		add(a.t("Process"), m.ProcessPath)
		add(a.t("Upload"), formatBytes(c.Upload))
		add(a.t("Download"), formatBytes(c.Download))
		add(a.t("Started"), c.Start)
		add(a.t("ID"), c.ID)
		return out
	}
	return ui.Dialog{
		Open:    a.connDetailOpen.Get,
		OnClose: func() { a.connDetailOpen.Set(false) },
		Title:   a.t("Connection detail"),
		TestID:  "conn-detail-dialog",
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				core.Each(func() []core.Node { return rows(a.connSelected.Get()) }, func(n core.Node) string { return fmt.Sprint(n) },
					func(cx *core.Scope, item func() core.Node, _ func() int) core.Node { return item() }),
			}},
		},
		Footer: []core.Node{
			ui.Button{Text: a.t("Copy"), Label: a.t("Copy host"), Variant: ui.ButtonSecondary, TestID: "conn-detail-copy",
				OnPress: func() {
					host := a.connSelected.Get().Host()
					a.cx.SetClipboard(host)
					a.notice.Set(a.t("Copied"))
				}},
			ui.Button{Text: a.t("Close"), Label: a.t("Close"), Variant: ui.ButtonSecondary, TestID: "conn-detail-close",
				OnPress: func() { a.connDetailOpen.Set(false) }},
			ui.Button{Text: a.t("Close connection"), Label: a.t("Close connection"), Variant: ui.ButtonDanger, TestID: "conn-detail-close-conn",
				OnPress: func() {
					a.closeConnection(a.connSelected.Get().ID)
					a.connDetailOpen.Set(false)
				}},
		},
	}
}

func (a *App) closeConnection(id string) {
	go func() {
		_ = a.eng.Client().CloseConnection(context.Background(), id)
	}()
}

// filteredLogs returns the log lines the Logs view shows: at or above the
// chosen level and matching the filter text.
func (a *App) filteredLogs() []LogItem {
	all := a.logs.Get()
	level := a.settings.Get().LogFilter
	rank := map[string]int{"debug": 0, "info": 1, "warning": 2, "error": 3}
	min := rank[level]
	q := strings.ToLower(strings.TrimSpace(a.logQuery.Get()))
	out := make([]LogItem, 0, len(all))
	for _, l := range all {
		r, ok := rank[l.Type]
		if !ok {
			r = 1
		}
		if r >= min && (q == "" || strings.Contains(strings.ToLower(l.Payload), q)) {
			out = append(out, l)
		}
	}
	return out
}

func (a *App) logsView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	items := a.filteredLogs
	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(4, 16)}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
					titleText(cx, a.t("Logs")),
					mutedFunc(cx, func() string {
						return itoa(len(items())) + a.t(" lines · level ") + a.settings.Get().LogFilter
					}),
				}},
				ui.Button{
					Text:    a.t("Save"),
					Label:   a.t("Save logs"),
					Icon:    lucide.Download,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					TestID:  "save-logs",
					OnPress: a.exportLogs,
				},
				ui.Button{
					Text:    a.t("Copy"),
					Label:   a.t("Copy logs"),
					Icon:    lucide.FileText,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					TestID:  "copy-logs",
					OnPress: a.copyLogs,
				},
				ui.Button{
					Text:    a.t("Clear"),
					Label:   a.t("Clear logs"),
					Icon:    lucide.X,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					TestID:  "clear-logs",
					OnPress: a.clearLogs,
				},
			),
		}},
		core.View{Style: core.Style{Padding: core.Symmetric(0, 16), Gap: 8}, Children: []core.Node{
			ui.Tabs[string]{
				TestID:  "log-level-tabs",
				Variant: ui.TabsSegmented,
				Size:    ui.SizeSmall,
				Options: []ui.Option[string]{
					{Value: "debug", Label: "debug", TestID: "log-level-debug"},
					{Value: "info", Label: "info", TestID: "log-level-info"},
					{Value: "warning", Label: "warning", TestID: "log-level-warning"},
					{Value: "error", Label: "error", TestID: "log-level-error"},
				},
				Value:    func() string { return a.settings.Get().LogFilter },
				OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.LogFilter = v }) },
			},
			ui.Input{Value: a.logQuery.Get, OnChange: a.logQuery.Set, Placeholder: a.t("Filter logs"),
				TestID: "log-filter"},
		}},
		core.Show{
			When: func() bool { return len(items()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return emptyState(cx, a.t("No logs"), a.t("Core events at the chosen level show up here."))
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Style: core.Style{FlexGrow: 1},
					Children: []core.Node{
						core.View{Style: core.Style{Padding: core.All(16), Gap: 6, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
							core.Each(func() []LogItem { return items() },
								func(l LogItem) string { return l.Type + "|" + l.Payload },
								func(cx *core.Scope, item func() LogItem, _ func() int) core.Node {
									return core.Dynamic(func(cx *core.Scope) core.Node {
										l := item()
										return core.View{
											Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 8, Padding: core.Symmetric(6, 10), CornerRadius: 8, Background: colors.Surface()},
											Children: []core.Node{
												core.Text{Content: l.At, StyleFunc: func() core.Style {
													return core.Style{FontSize: 11, FontFamily: "monospace", Color: colors.Muted()}
												}},
												core.Text{Content: l.Payload, StyleFunc: func() core.Style {
													c := colors.Muted()
													switch l.Type {
													case "error":
														c = colors.Danger()
													case "warning":
														c = colors.Warn()
													case "info":
														c = colors.Text()
													}
													return core.Style{FontSize: 12, Color: c, FontFamily: "monospace"}
												}},
											},
										}
									})
								}),
						}},
					},
				}
			},
		},
	}}
}
