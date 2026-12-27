package main

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sternelee/clashgo/internal/clash"
)

// ---- Rules ----

// rulesView lists the core's routing rules, fetched when the tab is shown.
func (a *App) rulesView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	filtered := func() []clash.Rule {
		all := a.rules.Get()
		if t := a.ruleType.Get(); t != "" {
			byType := make([]clash.Rule, 0, len(all))
			for _, r := range all {
				if r.Type == t {
					byType = append(byType, r)
				}
			}
			all = byType
		}
		q := strings.ToLower(strings.TrimSpace(a.ruleQuery.Get()))
		if q == "" {
			return all
		}
		out := make([]clash.Rule, 0, len(all))
		for _, r := range all {
			if strings.Contains(strings.ToLower(r.Payload), q) || strings.Contains(strings.ToLower(r.Proxy), q) || strings.Contains(strings.ToLower(r.Type), q) {
				out = append(out, r)
			}
		}
		return out
	}
	cx.Effect(func() {
		if a.requestsTab.Get() != 2 {
			return
		}
		go func() {
			rules, err := a.eng.Client().Rules(context.Background())
			a.cx.Post(func() {
				if err != nil {
					a.errText.Set(err.Error())
					return
				}
				a.rules.Set(rules)
			})
		}()
	})
	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(4, 16)}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				return itoa(len(a.rules.Get())) + a.t("rules · evaluated top to bottom")
			}, StyleFunc: func() core.Style {
				return core.Style{FontSize: 13, Color: colors.Muted()}
			}},
		}},
		core.View{Style: core.Style{Padding: core.Symmetric(0, 16)}, Children: []core.Node{
			ui.Input{Value: a.ruleQuery.Get, OnChange: a.ruleQuery.Set, Placeholder: a.t("Filter rules"),
				TestID: "rule-filter"},
		}},
		core.Show{
			When: func() bool { return len(a.rules.Get()) > 0 },
			Then: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Horizontal:    true,
					HideIndicator: true,
					TestID:        "rule-type-chips",
					Style:         core.Style{FlexShrink: core.NoShrink},
					Children: []core.Node{
						core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(8, 16)}, Children: []core.Node{
							core.Each(func() []string { return ruleTypes(a.rules.Get()) },
								func(t string) string { return t },
								func(cx *core.Scope, item func() string, _ func() int) core.Node {
									return core.Dynamic(func(cx *core.Scope) core.Node {
										typ := item()
										return ui.ToggleButton{
											TextFunc: func() string { return typ },
											TestID:   "rule-type-chip",
											On:       func() bool { return a.ruleType.Get() == typ },
											OnChange: func(on bool) {
												if on {
													a.ruleType.Set(typ)
												} else {
													a.ruleType.Set("")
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
			When: func() bool { return len(a.rules.Get()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return emptyState(cx, a.t("No rules"), a.t("The active profile defines no routing rules."))
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Style: core.Style{FlexGrow: 1},
					Children: []core.Node{
						core.View{Style: core.Style{Padding: core.All(16), Gap: 6, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
							core.Each(func() []clash.Rule { return filtered() },
								func(r clash.Rule) string { return itoa(r.Size) + "|" + r.Type + "|" + r.Payload + "|" + r.Proxy },
								func(cx *core.Scope, item func() clash.Rule, _ func() int) core.Node {
									return core.Dynamic(func(cx *core.Scope) core.Node {
										r := item()
										return core.View{
											StyleFunc: func() core.Style {
												return core.Style{
													Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
													Padding: core.Symmetric(10, 12), CornerRadius: 12,
													Background: colors.Surface(),
												}
											},
											Children: []core.Node{
												core.Text{Content: r.Type, StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, FontWeight: core.FontWeightSemibold, Color: colors.Accent()}
												}},
												core.Text{Content: r.Payload, StyleFunc: func() core.Style {
													return core.Style{FlexGrow: 1, FontSize: 13, Color: colors.Text()}
												}},
												ui.Spacer{},
												core.Text{TestID: "rule-hits", ContentFunc: func() string {
													return itoa(int(r.Hits())) + a.t(" hits")
												}, StyleFunc: func() core.Style {
													return core.Style{FontSize: 11, Color: colors.Muted()}
												}},
												core.Text{Content: r.Proxy, StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, Color: colors.Muted()}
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

// ---- Providers ----

// providersView lists the proxy providers and offers an update per provider.
func (a *App) providersView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	refresh := func() {
		go func() {
			providers, err := a.eng.Client().Providers(context.Background())
			a.cx.Post(func() {
				if err != nil {
					return
				}
				items := make([]clash.ProviderInfo, 0, len(providers))
				for _, p := range providers {
					if p.Vehicle != "" && p.Name == "default" {
						continue
					}
					items = append(items, p)
				}
				a.providers.Set(items)
			})
		}()
	}
	cx.Effect(func() {
		if a.tab.Get() != 5 {
			return
		}
		refresh()
		a.refreshRuleProviders()
	})
	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{
		card(cx,
			row(
				titleText(cx, a.t("Proxy providers")),
				ui.Spacer{},
				ui.IconButton{Icon: lucide.RefreshCw, Label: a.t("Refresh providers"), Variant: ui.IconButtonGhost,
					TestID: "providers-refresh", OnPress: refresh},
			),
			core.Show{
				When: func() bool { return len(a.providers.Get()) == 0 },
				Then: func(cx *core.Scope) core.Node {
					return muted(cx, a.t("No proxy providers in the active profile."))
				},
				Else: func(cx *core.Scope) core.Node {
					return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
						core.Each(func() []clash.ProviderInfo { return a.providers.Get() },
							func(p clash.ProviderInfo) string { return p.Name },
							func(cx *core.Scope, item func() clash.ProviderInfo, _ func() int) core.Node {
								return core.Dynamic(func(cx *core.Scope) core.Node {
									p := item()
									return row(
										core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
											core.Text{Content: p.Name, StyleFunc: func() core.Style {
												return core.Style{FontSize: 14, FontWeight: core.FontWeightMedium, Color: colors.Text()}
											}},
											mutedFunc(cx, func() string {
												up := "never updated"
												if !p.UpdatedAt.IsZero() && p.UpdatedAt.Year() > 1 {
													up = "updated " + p.UpdatedAt.Format("2006-01-02 15:04")
												}
												return itoa(len(p.Proxies)) + " nodes · " + p.Vehicle + " · " + up
											}),
										}},
										ui.Button{
											Text:    a.t("Update"),
											Label:   a.t("Update ") + p.Name,
											Icon:    lucide.RefreshCw,
											Size:    ui.SizeSmall,
											Variant: ui.ButtonSecondary,
											TestID:  "provider-update-" + p.Name,
											OnPress: func() {
												go func() {
													_ = a.eng.Client().UpdateProvider(context.Background(), p.Name)
													a.cx.Post(func() {
														// delay the re-list a moment so the update lands
														go func() {
															time.Sleep(300 * time.Millisecond)
															providers, err := a.eng.Client().Providers(context.Background())
															a.cx.Post(func() {
																if err != nil {
																	return
																}
																items := make([]clash.ProviderInfo, 0, len(providers))
																for _, p := range providers {
																	if p.Name == "default" {
																		continue
																	}
																	items = append(items, p)
																}
																a.providers.Set(items)
															})
														}()
													})
												}()
											},
										},
									)
								})
							}),
					}}
				},
			},
		),
	}}
}

// ruleProvidersView lists the rule providers with an update per provider.
func (a *App) ruleProvidersView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return card(cx,
		row(
			titleText(cx, a.t("Rule providers")),
			ui.Spacer{},
			ui.IconButton{Icon: lucide.RefreshCw, Label: a.t("Refresh rule providers"), Variant: ui.IconButtonGhost,
				TestID: "rule-providers-refresh", OnPress: a.refreshRuleProviders},
		),
		core.Show{
			When: func() bool { return len(a.ruleProviders.Get()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return muted(cx, a.t("No rule providers in the active profile."))
			},
			Else: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
					core.Each(func() []clash.RuleProviderInfo { return a.ruleProviders.Get() },
						func(p clash.RuleProviderInfo) string { return p.Name },
						func(cx *core.Scope, item func() clash.RuleProviderInfo, _ func() int) core.Node {
							return core.Dynamic(func(cx *core.Scope) core.Node {
								p := item()
								return row(
									core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
										core.Text{Content: p.Name, StyleFunc: func() core.Style {
											return core.Style{FontSize: 14, FontWeight: core.FontWeightMedium, Color: colors.Text()}
										}},
										mutedFunc(cx, func() string {
											up := a.t("never updated")
											if !p.UpdatedAt.IsZero() && p.UpdatedAt.Year() > 1 {
												up = a.t("updated ") + p.UpdatedAt.Format("2006-01-02 15:04")
											}
											return itoa(p.RuleCount) + a.t(" rules · ") + p.Behavior + " · " + up
										}),
									}},
									ui.Button{
										Text:    a.t("Update"),
										Label:   a.t("Update ") + p.Name,
										Icon:    lucide.RefreshCw,
										Size:    ui.SizeSmall,
										Variant: ui.ButtonSecondary,
										TestID:  "rule-provider-update-" + p.Name,
										OnPress: func() { a.updateRuleProvider(p.Name) },
									},
								)
							})
						}),
				}}
			},
		},
	)
}

// ruleTypes returns the distinct rule types present, most common first, then
// alphabetically; at most 8 chips are offered.
func ruleTypes(rules []clash.Rule) []string {
	counts := map[string]int{}
	for _, r := range rules {
		if r.Type != "" {
			counts[r.Type]++
		}
	}
	out := make([]string, 0, len(counts))
	for t := range counts {
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if counts[out[i]] != counts[out[j]] {
			return counts[out[i]] > counts[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}
