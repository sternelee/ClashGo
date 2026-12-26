package main

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sternelee/clashgo/internal/profile"
)

// profilesPage lists the profiles, marks the active one, and lets the user
// add a subscription URL or a custom profile.
func (a *App) profilesPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	return []core.Node{
		core.Scroll{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{core.View{Style: core.Style{Padding: core.All(16), Gap: 14, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
				row(
					titleText(cx, a.t("Profiles")),
					ui.Spacer{},
					core.Show{
						When: func() bool { return len(a.selectedProfiles.Get()) > 0 },
						Then: func(cx *core.Scope) core.Node {
							return row(
								core.Text{TestID: "selected-count", ContentFunc: func() string {
									return itoa(len(a.selectedProfiles.Get())) + a.t(" selected")
								}, StyleFunc: func() core.Style {
									return core.Style{FontSize: 12, Color: colors.Muted()}
								}},
								ui.IconButton{Icon: lucide.RefreshCw, Label: a.t("Update selected"), Variant: ui.IconButtonGhost,
									Size: 28, TestID: "update-selected", OnPress: a.updateSelectedProfiles},
								ui.IconButton{Icon: lucide.X, Label: a.t("Delete selected"), Variant: ui.IconButtonGhost,
									Size: 28, Tint: func() core.Color { return colors.Danger() },
									TestID: "delete-selected", OnPress: a.deleteSelectedProfiles},
							)
						},
					},
				),
				core.Show{
					When: func() bool { return len(a.selectedProfiles.Get()) == 0 },
					Then: func(cx *core.Scope) core.Node {
						return core.Scroll{
							Horizontal:    true,
							HideIndicator: true,
							Style:         core.Style{FlexShrink: core.NoShrink},
							Children: []core.Node{
								core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
									ui.Button{Text: a.t("New custom"), Label: a.t("New custom profile"), Icon: lucide.Plus, Size: ui.SizeSmall,
										Variant: ui.ButtonSecondary, TestID: "add-custom", OnPress: a.addCustomProfile},
									ui.Button{Text: a.t("Add file"), Label: a.t("Import file"), Icon: lucide.Upload, Size: ui.SizeSmall,
										Variant: ui.ButtonSecondary, TestID: "import-file", OnPress: a.addProfileFromFile},
									ui.Button{Text: a.t("Update all"), Label: a.t("Update all subscriptions"), Icon: lucide.RefreshCw, Size: ui.SizeSmall,
										Variant: ui.ButtonSecondary, TestID: "update-all", OnPress: a.updateAllProfiles},
									ui.Button{Text: a.t("Add URL"), Label: a.t("Add subscription URL"), Icon: lucide.Download, Size: ui.SizeSmall,
										Variant: ui.ButtonPrimary, TestID: "open-add-url", OnPress: func() { a.adding.Set(true) }},
									ui.IconButton{Icon: lucide.Files, Label: a.t("Import from clipboard"), Variant: ui.IconButtonGhost,
										Size: 28, TestID: "import-clipboard", OnPress: a.importFromClipboard},
								}},
							},
						}
					},
				},
				a.errorBanner(cx),
				core.Show{
					When: func() bool { return len(a.profiles.Get()) == 0 },
					Then: func(cx *core.Scope) core.Node {
						return card(cx,
							titleText(cx, a.t("No profiles yet")),
							muted(cx, a.t("Add a subscription URL or a custom config to get started. Until then the built-in DIRECT profile runs.")),
						)
					},
				},
				core.Each(func() []profile.Profile { return a.profiles.Get() },
					func(p profile.Profile) string { return p.ID },
					func(cx *core.Scope, item func() profile.Profile, _ func() int) core.Node {
						return core.Dynamic(func(cx *core.Scope) core.Node {
							p := item()
							active := a.activeID.Get() == p.ID
							kind := string(p.Kind)
							return card(cx,
								row(
									ui.Checkbox{
										Label:   a.t("Select ") + p.Name,
										TestID:  "profile-check-" + p.ID,
										Checked: func() bool { return isProfileSelected(a.selectedProfiles.Get(), p.ID) },
										OnChange: func(on bool) {
											a.selectedProfiles.Update(func(list []string) []string {
												if on {
													return toggleSelectedProfile(list, p.ID)
												}
												return removeSelectedProfile(list, p.ID)
											})
										},
									},
									core.View{Style: core.Style{FlexGrow: 1, Gap: 2}, Children: []core.Node{
										core.Text{TestID: "profile-name-" + p.ID, Content: p.Name,
											StyleFunc: func() core.Style {
												return core.Style{FontSize: 15, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
											}},
										mutedFunc(cx, func() string {
											detail := a.t(kind)
											if p.Kind == "url" {
												detail = p.URL
											}
											out := detail + a.t(" · updated ") + a.relTimeAgo(p.UpdatedAt)
											if p.UpdateInterval > 0 {
												out += a.t(" · every ") + itoa(p.UpdateInterval) + "h"
											}
											return out
										}),
									}},
									ui.Spacer{},
									core.Show{
										When: func() bool { return active },
										Then: func(cx *core.Scope) core.Node {
											return ui.Badge{Text: a.t("Active"), Variant: ui.BadgeAccent, TestID: "profile-active-" + p.ID}
										},
									},
									core.Show{
										When: func() bool { _, _, ok := a.subAlert(p); return ok },
										Then: func(cx *core.Scope) core.Node {
											text, variant, _ := a.subAlert(p)
											return ui.Badge{Text: a.t(text), Variant: variant, TestID: "profile-alert-" + p.ID}
										},
									},
								),
								core.Show{
									When: func() bool { return p.UserInfo != nil },
									Then: func(cx *core.Scope) core.Node {
										return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
											core.Text{TestID: "profile-usage-" + p.ID, ContentFunc: func() string { return a.subUsageText(p) },
												StyleFunc: func() core.Style {
													return core.Style{FontSize: 12, Color: colors.Muted()}
												}},
											ui.Progress{TestID: "profile-progress-" + p.ID, Label: a.t("Subscription usage"),
												Value: func() float32 { return a.subUsagePercent(p) }},
											core.Show{
												When: func() bool { return p.UserInfo.Expire > 0 },
												Then: func(cx *core.Scope) core.Node {
													return core.Text{TestID: "profile-expire-" + p.ID, ContentFunc: func() string { return a.subExpiryText(p) },
														StyleFunc: func() core.Style {
															return core.Style{FontSize: 12, Color: colors.Muted()}
														}}
												},
											},
										}}
									},
								},
								core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
									ui.Button{
										Text:     a.t("Use"),
										Label:    a.t("Use ") + p.Name,
										Size:     ui.SizeSmall,
										Variant:  ui.ButtonSecondary,
										TestID:   "profile-use-" + p.ID,
										Disabled: func() bool { return active },
										OnPress:  func() { a.activateProfile(p.ID) },
									},
									core.Show{
										When: func() bool { return p.Kind == "url" },
										Then: func(cx *core.Scope) core.Node {
											return ui.Button{
												Text:    a.t("Update"),
												Label:   a.t("Update ") + p.Name,
												Size:    ui.SizeSmall,
												Variant: ui.ButtonSecondary,
												Icon:    lucide.RefreshCw,
												TestID:  "profile-update-" + p.ID,
												OnPress: func() { a.updateProfile(p) },
											}
										},
									},
									core.Show{
										When: func() bool { return p.HomeURL != "" },
										Then: func(cx *core.Scope) core.Node {
											return ui.IconButton{
												Icon:    lucide.Globe,
												Label:   a.t("Open subscription page ") + p.Name,
												Variant: ui.IconButtonGhost,
												Size:    28,
												TestID:  "profile-home-" + p.ID,
												OnPress: func() { a.openProfileHome(p.HomeURL) },
											}
										},
									},
									ui.IconButton{
										Icon:    lucide.Download,
										Label:   a.t("Export ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-export-" + p.ID,
										OnPress: func() { a.exportProfileYAML(p.ID) },
									},
									core.Show{
										When: func() bool { return p.Kind == "url" },
										Then: func(cx *core.Scope) core.Node {
											return ui.IconButton{
												Icon:    lucide.Link,
												Label:   a.t("Edit URL ") + p.Name,
												Variant: ui.IconButtonGhost,
												Size:    28,
												TestID:  "profile-edit-url-" + p.ID,
												OnPress: func() { a.openEditURL(p.ID) },
											}
										},
									},
									ui.IconButton{
										Icon:    lucide.Pencil,
										Label:   a.t("Rename ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-rename-" + p.ID,
										OnPress: func() { a.openRename(p.ID) },
									},
									ui.IconButton{
										Icon:    lucide.Copy,
										Label:   a.t("Duplicate ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-duplicate-" + p.ID,
										OnPress: func() { a.duplicateProfile(p.ID) },
									},
									ui.IconButton{
										Icon:    lucide.List,
										Label:   a.t("Rules ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-rules-" + p.ID,
										OnPress: func() { a.openRules(p.ID) },
									},
									ui.IconButton{
										Icon:    lucide.SlidersHorizontal,
										Label:   a.t("Override ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-override-" + p.ID,
										OnPress: func() { a.openOverride(p.ID) },
									},
									ui.IconButton{
										Icon:    lucide.ChevronUp,
										Label:   a.t("Move up ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-up-" + p.ID,
										OnPress: func() { a.moveProfile(p.ID, -1) },
									},
									ui.IconButton{
										Icon:    lucide.ChevronDown,
										Label:   a.t("Move down ") + p.Name,
										Variant: ui.IconButtonGhost,
										Size:    28,
										TestID:  "profile-down-" + p.ID,
										OnPress: func() { a.moveProfile(p.ID, 1) },
									},
									ui.Button{
										Text:    a.t("Edit"),
										Label:   a.t("Edit ") + p.Name,
										Size:    ui.SizeSmall,
										Variant: ui.ButtonSecondary,
										Icon:    lucide.FileText,
										TestID:  "profile-edit-" + p.ID,
										OnPress: func() { a.openEditor(p.ID) },
									},
									ui.IconButton{
										Icon:    lucide.X,
										Label:   a.t("Delete ") + p.Name,
										Variant: ui.IconButtonGhost,
										TestID:  "profile-delete-" + p.ID,
										Tint:    func() core.Color { return colors.Danger() },
										OnPress: func() { a.deleteProfile(p.ID) },
									},
								}},
							)
						})
					}),
			}}},
		},
		// Edit subscription URL dialog
		ui.Dialog{
			Open:    func() bool { return a.editURLID.Get() != "" },
			OnClose: a.closeEditURL,
			Title:   a.t("Edit subscription URL"),
			TestID:  "edit-url-dialog",
			Children: []core.Node{
				core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					ui.Input{Value: a.editURLText.Get, OnChange: a.editURLText.Set, Placeholder: "https://example.com/subscription.yaml",
						TestID: "edit-url-input"},
					ui.Input{Value: a.editURLInterval.Get, OnChange: a.editURLInterval.Set, KeyboardType: core.KeyboardNumber,
						Placeholder: a.t("Update interval (hours, 0 = global)"), TestID: "edit-url-interval"},
				}},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel URL edit"), Variant: ui.ButtonSecondary,
					OnPress: a.closeEditURL},
				ui.Button{Text: a.t("Save"), Label: a.t("Save URL"), Variant: ui.ButtonPrimary, TestID: "edit-url-save",
					OnPress: a.saveEditURL},
			},
		},
		// Rename dialog
		ui.Dialog{
			Open:    func() bool { return a.renameID.Get() != "" },
			OnClose: a.closeRename,
			Title:   a.t("Rename profile"),
			TestID:  "rename-dialog",
			Children: []core.Node{
				ui.Input{Value: a.renameText.Get, OnChange: a.renameText.Set, Placeholder: a.t("Profile name"),
					TestID: "rename-input"},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel rename"), Variant: ui.ButtonSecondary,
					OnPress: a.closeRename},
				ui.Button{Text: a.t("Save"), Label: a.t("Save name"), Variant: ui.ButtonPrimary, TestID: "rename-save",
					OnPress: a.saveRename},
			},
		},
		// Rules editor dialog
		ui.Dialog{
			Open:        func() bool { return a.rulesID.Get() != "" },
			OnClose:     a.closeRules,
			Title:       a.t("Edit rules"),
			Description: a.t("One rule per line, such as DOMAIN-SUFFIX,example.com,PROXY. Saved into the profile's override."),
			TestID:      "rules-dialog",
			Children: []core.Node{
				ui.Input{
					Multiline:   true,
					Value:       a.rulesText.Get,
					OnChange:    a.rulesText.Set,
					Placeholder: "DOMAIN-SUFFIX,example.com,PROXY\nMATCH,DIRECT",
					Style:       core.Style{Height: core.Pt(240), FontFamily: "monospace", FontSize: 12},
					TestID:      "rules-yaml",
				},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel rules edit"), Variant: ui.ButtonSecondary,
					OnPress: a.closeRules},
				ui.Button{Text: a.t("Save"), Label: a.t("Save rules"), Variant: ui.ButtonPrimary, TestID: "rules-save",
					OnPress: a.saveRules},
			},
		},
		// Override YAML dialog
		ui.Dialog{
			Open:        func() bool { return a.overrideID.Get() != "" },
			OnClose:     a.closeOverride,
			Title:       a.t("Edit override"),
			Description: a.t("YAML merged over this profile before the app settings: maps merge, other values replace."),
			TestID:      "override-dialog",
			Children: []core.Node{
				ui.Input{
					Multiline:   true,
					Value:       a.overrideText.Get,
					OnChange:    a.overrideText.Set,
					Placeholder: "rules:\n  - MATCH,DIRECT",
					Style:       core.Style{Height: core.Pt(220), FontFamily: "monospace", FontSize: 12},
					TestID:      "override-yaml",
				},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel override"), Variant: ui.ButtonSecondary,
					OnPress: a.closeOverride},
				ui.Button{Text: a.t("Save"), Label: a.t("Save override"), Variant: ui.ButtonPrimary, TestID: "override-save",
					OnPress: a.saveOverride},
			},
		},
		// YAML editor dialog
		ui.Dialog{
			Open:        func() bool { return a.editingID.Get() != "" },
			OnClose:     a.closeEditor,
			Title:       a.t("Edit profile"),
			Description: a.t("The profile's YAML. Saving applies it when it is the active profile."),
			TestID:      "editor-dialog",
			Children: []core.Node{
				ui.Input{
					Multiline:   true,
					Value:       a.editingYAML.Get,
					OnChange:    a.editingYAML.Set,
					Placeholder: "mixed-port: 7890\nrules:\n  - MATCH,DIRECT",
					Style:       core.Style{Height: core.Pt(260), FontFamily: "monospace", FontSize: 12},
					TestID:      "editor-yaml",
				},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel edit"), Variant: ui.ButtonSecondary,
					OnPress: a.closeEditor},
				ui.Button{Text: a.t("Export"), Label: a.t("Export profile"), Variant: ui.ButtonSecondary, TestID: "editor-export",
					OnPress: a.exportEditorYAML},
				ui.Button{Text: a.t("Save"), Label: a.t("Save profile"), Variant: ui.ButtonPrimary, TestID: "editor-save",
					OnPress: a.saveEditor},
			},
		},
		// Add-URL dialog
		ui.Dialog{
			Open:        a.adding.Get,
			OnClose:     func() { a.adding.Set(false) },
			Title:       a.t("Add subscription"),
			Description: a.t("Paste a subscription URL. The profile downloads and joins the list."),
			TestID:      "add-url-dialog",
			Children: []core.Node{
				ui.Input{
					Value:       a.addURL.Get,
					OnChange:    a.addURL.Set,
					Placeholder: "https://example.com/subscription.yaml",
					TestID:      "add-url-input",
				},
			},
			Footer: []core.Node{
				ui.Button{Text: a.t("Cancel"), Label: a.t("Cancel add"), Variant: ui.ButtonSecondary,
					OnPress: func() { a.adding.Set(false) }},
				ui.Button{Text: a.t("Add"), Label: a.t("Add subscription"), Variant: ui.ButtonPrimary, TestID: "add-url-confirm",
					Disabled: func() bool { return a.busy.Get() || a.addURL.Get() == "" },
					OnPress:  a.addProfileFromURL},
			},
		},
	}
}

// subUsageText renders a subscription's traffic quota as a line.
func (a *App) subUsageText(p profile.Profile) string {
	ui := p.UserInfo
	if ui == nil {
		return ""
	}
	used := formatBytes(ui.Used())
	if ui.Total <= 0 {
		return a.t("Used ") + used
	}
	return a.t("Used ") + used + " / " + formatBytes(ui.Total) + " (" + itoa(int(a.subUsagePercent(p))) + "%)"
}

// subUsagePercent is the used share of the quota, 0 to 100.
func (a *App) subUsagePercent(p profile.Profile) float32 {
	ui := p.UserInfo
	if ui == nil || ui.Total <= 0 {
		return 0
	}
	pct := float64(ui.Used()) / float64(ui.Total) * 100
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return float32(pct)
}

// subExpiryText renders the subscription's expiry date and remaining days.
func (a *App) subExpiryText(p profile.Profile) string {
	ui := p.UserInfo
	if ui == nil || ui.Expire <= 0 {
		return ""
	}
	exp := time.Unix(ui.Expire, 0)
	date := exp.Format("2006-01-02")
	if time.Now().After(exp) {
		return a.t("Expired") + " · " + date
	}
	days := int(time.Until(exp).Hours() / 24)
	return a.t("Expires ") + date + " · " + itoa(days) + a.t("d left")
}

// subAlert reports a subscription's quota or expiry problem using the
// configured thresholds.
func (a *App) subAlert(p profile.Profile) (string, ui.BadgeVariant, bool) {
	st := a.settings.Get()
	return subAlertWith(p, st.AlertQuotaPercent, st.AlertExpiryDays)
}

// subAlertWith reports a subscription's quota or expiry problem at the given
// thresholds: quotaPercent is the used share that warns, expiryDays the days
// before expiry that warn. It returns the badge text key, the badge variant
// and whether there is an alert at all.
func subAlertWith(p profile.Profile, quotaPercent, expiryDays int) (string, ui.BadgeVariant, bool) {
	if quotaPercent <= 0 {
		quotaPercent = 80
	}
	if expiryDays <= 0 {
		expiryDays = 3
	}
	u := p.UserInfo
	if u == nil {
		return "", ui.BadgeNeutral, false
	}
	now := time.Now()
	if u.Expire > 0 {
		exp := time.Unix(u.Expire, 0)
		if !now.Before(exp) {
			return "Expired", ui.BadgeDanger, true
		}
		if time.Until(exp) <= time.Duration(expiryDays)*24*time.Hour {
			return "Expires soon", ui.BadgeWarn, true
		}
	}
	if u.Total > 0 {
		pct := float64(u.Used()) / float64(u.Total) * 100
		if pct >= 100 {
			return "Quota used up", ui.BadgeDanger, true
		}
		if pct >= float64(quotaPercent) {
			return "Quota nearly used", ui.BadgeWarn, true
		}
	}
	return "", ui.BadgeNeutral, false
}
