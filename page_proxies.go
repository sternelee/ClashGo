package main

import (
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sternelee/clashgo/internal/clash"
)

// proxiesPage shows the proxy groups as tabs and the nodes of the selected
// group as a list the user selects from.
func (a *App) proxiesPage(cx *core.Scope) []core.Node {
	groups := func() []string { return orderedGroups(proxyGroups(a.proxies.Get()), a.pinned.Get()) }
	current := func() string {
		gs := groups()
		cur := a.group.Get()
		for _, g := range gs {
			if g == cur {
				return g
			}
		}
		if len(gs) > 0 {
			return gs[0]
		}
		return ""
	}

	return []core.Node{
		core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			// Group chips
			core.Show{
				When: func() bool { return len(groups()) > 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.Scroll{
						Horizontal:    true,
						HideIndicator: true,
						Style:         core.Style{FlexShrink: core.NoShrink},
						Children: []core.Node{
							core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(10, 16)}, Children: []core.Node{
								core.Each(func() []string { return groups() }, func(g string) string { return g },
									func(cx *core.Scope, item func() string, _ func() int) core.Node {
										return ui.ToggleButton{
											TextFunc: item,
											TestID:   "group-tab",
											On:       func() bool { return current() == item() },
											OnChange: func(on bool) {
												if on {
													a.group.Set(item())
													a.nodeType.Set("")
													a.nodeQuery.Set("")
												}
											},
										}
									}),
							}},
						},
					}
				},
			},
			// Selected group header + node rows
			core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					g := current()
					if g == "" {
						if len(a.proxies.Get()) == 0 {
							return emptyState(cx, a.t("No proxies yet"), a.t("Apply a profile that defines proxies and groups."))
						}
						return emptyState(cx, a.t("No proxy groups"), a.t("The current profile defines no selector or url-test groups."))
					}
					return a.groupView(cx, g)
				}),
			}},
		}},
	}
}

// filteredGroupNames is groupNames narrowed by the node filter text,
// case-insensitive on the node name.
func (a *App) filteredGroupNames(g string) []string {
	names := a.groupNames(g)
	if typ := a.nodeType.Get(); typ != "" {
		all := a.proxies.Get()
		byType := make([]string, 0, len(names))
		for _, n := range names {
			if p, ok := all[n]; ok && p.Type == typ {
				byType = append(byType, n)
			}
		}
		names = byType
	}
	q := strings.ToLower(strings.TrimSpace(a.nodeQuery.Get()))
	if q == "" {
		return names
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.Contains(strings.ToLower(n), q) {
			out = append(out, n)
		}
	}
	return out
}

// nodeTypes returns the distinct proxy types among names, most common first,
// then alphabetically; at most 6 chips.
func nodeTypes(names []string, proxies map[string]clash.Proxy) []string {
	counts := map[string]int{}
	for _, n := range names {
		if p, ok := proxies[n]; ok && p.Type != "" {
			counts[p.Type]++
		}
	}
	out := make([]string, 0, len(counts))
	for typ := range counts {
		out = append(out, typ)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if counts[out[i]] != counts[out[j]] {
			return counts[out[i]] > counts[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// groupNames returns the group's node names in display order: the group's
// own order, or ascending delay when sorting by delay is on.
func (a *App) groupNames(g string) []string {
	grp, ok := a.proxies.Get()[g]
	if !ok {
		return nil
	}
	names := append([]string(nil), grp.All...)
	if a.sortByDelay.Get() {
		all := a.proxies.Get()
		sort.SliceStable(names, func(i, j int) bool {
			di, dj := all[names[i]].Delay(), all[names[j]].Delay()
			if di == 0 {
				di = 1 << 30
			}
			if dj == 0 {
				dj = 1 << 30
			}
			return di < dj
		})
	}
	return orderedGroups(names, a.favorites.Get())
}

func (a *App) groupView(cx *core.Scope, g string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(4, 16), Gap: 2}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
					titleText(cx, g),
					mutedFunc(cx, func() string {
						p := a.proxies.Get()[g]
						return p.Type + a.t(" · now ") + p.Now
					}),
				}},
				ui.ToggleButton{
					TextFunc: func() string {
						if a.sortByDelay.Get() {
							return a.t("Sort by delay")
						}
						return a.t("Default order")
					},
					Icon:     lucide.List,
					TestID:   "sort-delay",
					On:       func() bool { return a.sortByDelay.Get() },
					OnChange: func(on bool) { a.sortByDelay.Set(on) },
				},
				ui.IconButton{
					Icon: func() *core.SVG {
						if isGroupPinned(a.pinned.Get(), g) {
							return lucide.PinOff()
						}
						return lucide.Pin()
					},
					LabelFunc: func() string {
						if isGroupPinned(a.pinned.Get(), g) {
							return a.t("Unpin group ") + g
						}
						return a.t("Pin group ") + g
					},
					Variant: ui.IconButtonGhost,
					Size:    28,
					TestID:  "pin-group",
					OnPress: func() { a.togglePinGroup(g) },
				},
				ui.IconButton{
					Icon:    lucide.Zap,
					Label:   a.t("Test all groups"),
					Variant: ui.IconButtonGhost,
					Size:    28,
					TestID:  "test-all",
					OnPress: a.testAllGroups,
				},
				ui.IconButton{
					Icon:    lucide.Zap,
					Label:   a.t("Test group ") + g,
					Variant: ui.IconButtonGhost,
					Size:    28,
					TestID:  "test-group",
					OnPress: func() { a.testGroup(g) },
				},
			),
		}},
		core.Show{
			When: func() bool { return len(nodeTypes(a.groupNames(g), a.proxies.Get())) > 1 },
			Then: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Horizontal:    true,
					HideIndicator: true,
					TestID:        "node-type-chips",
					Style:         core.Style{FlexShrink: core.NoShrink},
					Children: []core.Node{
						core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(6, 16)}, Children: []core.Node{
							core.Each(func() []string { return nodeTypes(a.groupNames(g), a.proxies.Get()) },
								func(t string) string { return t },
								func(cx *core.Scope, item func() string, _ func() int) core.Node {
									return core.Dynamic(func(cx *core.Scope) core.Node {
										typ := item()
										return ui.ToggleButton{
											TextFunc: func() string { return typ },
											TestID:   "node-type-chip",
											On:       func() bool { return a.nodeType.Get() == typ },
											OnChange: func(on bool) {
												if on {
													a.nodeType.Set(typ)
												} else {
													a.nodeType.Set("")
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
		core.View{Style: core.Style{Padding: core.Symmetric(0, 16)}, Children: []core.Node{
			ui.Input{Value: a.nodeQuery.Get, OnChange: a.nodeQuery.Set, Placeholder: a.t("Filter nodes"),
				TestID: "node-filter"},
		}},
		core.Scroll{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{
				core.View{Style: core.Style{Padding: core.All(16), Gap: 8, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
					core.Show{
						When: func() bool { return len(a.filteredGroupNames(g)) == 0 },
						Then: func(cx *core.Scope) core.Node {
							return muted(cx, a.t("No matching nodes"))
						},
					},
					core.Each(func() []string { return a.filteredGroupNames(g) },
						func(name string) string { return name },
						func(cx *core.Scope, item func() string, _ func() int) core.Node {
							name := item()
							return core.View{
								Role:    core.RoleButton,
								TestID:  "proxy-" + name,
								OnPress: func(core.PressEvent) { a.selectProxy(g, name) },
								StyleFunc: func() core.Style {
									selected := a.proxies.Get()[g].Now == name
									s := core.Style{
										Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
										Padding: core.Symmetric(12, 14), CornerRadius: 16,
										BorderCurve: core.BorderCurveContinuous,
										Background:  colors.Surface(),
										Shadows: []core.BoxShadow{{
											Offset: core.Point{X: 0, Y: 1}, Blur: 6, Color: core.RGBA(0x000000, 0.04),
										}},
									}
									if selected {
										s.Background = tint(colors.Accent(), 0.13)
										s.Shadows = nil
									}
									return s
								},
								Children: []core.Node{
									core.View{StyleFunc: func() core.Style {
										c := colors.Border()
										if a.proxies.Get()[g].Now == name {
											c = colors.Accent()
										}
										return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: c}
									}},
									core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
										core.Text{Content: name, StyleFunc: func() core.Style {
											return core.Style{FontSize: 14, FontWeight: core.FontWeightMedium, Color: colors.Text()}
										}},
										mutedFunc(cx, func() string {
											p, ok := a.proxies.Get()[name]
											if !ok {
												return ""
											}
											return p.Type
										}),
									}},
									ui.Spacer{},
									ui.IconButton{
										Icon: lucide.Star,
										LabelFunc: func() string {
											if isGroupPinned(a.favorites.Get(), name) {
												return a.t("Unfavorite ") + name
											}
											return a.t("Favorite ") + name
										},
										Variant: ui.IconButtonGhost,
										Size:    24,
										Tint: func() core.Color {
											if isGroupPinned(a.favorites.Get(), name) {
												return colors.Accent()
											}
											return colors.Muted()
										},
										TestID:  "fav-node",
										OnPress: func() { a.toggleFavoriteNode(name) },
									},
									ui.IconButton{
										Icon:     lucide.Zap,
										Label:    a.t("Test group") + " " + name,
										Variant:  ui.IconButtonGhost,
										Size:     24,
										TestID:   "test-node-" + name,
										Disabled: func() bool { return a.testing.Get()[name] },
										OnPress:  func() { a.testNode(name) },
									},
									core.Show{
										When: func() bool { return a.testing.Get()[name] },
										Then: func(cx *core.Scope) core.Node {
											return ui.Spinner{Size: 14, Label: a.t("testing ") + name}
										},
									},
									core.Show{
										When: func() bool { return !a.testing.Get()[name] },
										Then: func(cx *core.Scope) core.Node {
											return ui.Badge{
												TestID: "delay-" + name,
												TextFunc: func() string {
													p, ok := a.proxies.Get()[name]
													if !ok || p.Delay() == 0 {
														return a.t("n/a")
													}
													return itoa(p.Delay()) + a.t(" ms")
												},
												VariantFunc: func() ui.BadgeVariant {
													p := a.proxies.Get()[name]
													d := p.Delay()
													switch {
													case d > 0 && d < 200:
														return ui.BadgeSuccess
													case d >= 200 && d < 500:
														return ui.BadgeWarn
													case d >= 500:
														return ui.BadgeDanger
													}
													return ui.BadgeNeutral
												},
											}
										},
									},
								},
							}
						}),
				}},
			},
		},
	}}
}

// emptyState is a centered placeholder.
func emptyState(cx *core.Scope, title, detail string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6, Padding: core.All(32)}, Children: []core.Node{
		core.Text{Content: title, StyleFunc: func() core.Style {
			return core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
		}},
		core.Text{Content: detail, StyleFunc: func() core.Style {
			return core.Style{FontSize: 13, Color: colors.Muted(), TextAlign: core.TextAlignCenter}
		}},
	}}
}
