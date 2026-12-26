package main

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
)

// settingsPage is the Settings surface: ui.Settings gives categories, a
// search through every row, a sidebar on wide windows and chips on narrow
// ones.
func (a *App) settingsPage(cx *core.Scope) []core.Node {
	if cx.Env().Desktop() {
		cx.Effect(func() { a.syncLaunchAtLogin() })
	}
	return []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
			a.errorBanner(cx),
			a.noticeBanner(cx),
			ui.Settings{
				TestID:            "settings-surface",
				Categories:        a.settingsCategories(cx),
				Category:          a.settingsCategory,
				Query:             a.settingsQuery,
				Narrow:            func() bool { return cx.Env().Window().Width < 760 },
				Title:             a.t("Settings"),
				HideHeading:       true,
				SearchLabel:       a.t("Search settings"),
				SearchPlaceholder: a.t("Search settings"),
				ResultsTitle:      a.t("Results"),
				EmptyText:         a.t("No settings match"),
			},
		}},
		a.aboutDialog(cx),
		a.shortcutsDialog(cx),
		a.previewDialog(cx),
	}
}

// shortcutEntry is one line of the shortcuts dialog.
type shortcutEntry struct {
	Keys string
	Desc string
}

// shortcutEntries lists the app's shortcuts for the help dialog.
func (a *App) shortcutEntries() []shortcutEntry {
	return []shortcutEntry{
		{"mod+1 … mod+6", a.t("Go to Dashboard / Proxies / Profiles / Requests / Usage / Settings")},
		{"mod+,", a.t("Open Settings")},
		{"mod+shift+t", a.t("Start or stop the core")},
		{"mod+q", a.t("Quit the app")},
	}
}

// shortcutsDialog shows the app's keyboard shortcuts.
func (a *App) shortcutsDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return ui.Dialog{
		Open:    a.shortcutsOpen.Get,
		OnClose: func() { a.shortcutsOpen.Set(false) },
		Title:   a.t("Keyboard shortcuts"),
		TestID:  "shortcuts-dialog",
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				core.Each(func() []shortcutEntry { return a.shortcutEntries() },
					func(e shortcutEntry) string { return e.Keys },
					func(cx *core.Scope, item func() shortcutEntry, _ func() int) core.Node {
						return core.Dynamic(func(cx *core.Scope) core.Node {
							e := item()
							return row(
								core.Text{Content: e.Keys, StyleFunc: func() core.Style {
									return core.Style{FontSize: 12, FontFamily: "monospace", Color: colors.Text()}
								}},
								ui.Spacer{},
								core.Text{Content: e.Desc, StyleFunc: func() core.Style {
									return core.Style{FontSize: 12, Color: colors.Muted()}
								}},
							)
						})
					}),
			}},
		},
		Footer: []core.Node{
			ui.Button{Text: a.t("Close"), Label: a.t("Close"), Variant: ui.ButtonPrimary,
				TestID: "shortcuts-close", OnPress: func() { a.shortcutsOpen.Set(false) }},
		},
	}
}

// settingsItem builds a plain row: title, description and a control.
func (a *App) settingsItem(id, title, detail string, control core.Node) ui.SettingsItem {
	return ui.SettingsItem{ID: id, Title: title, Description: detail, Control: control}
}

// settingsStacked builds a row whose control sits under the text.
func (a *App) settingsStacked(id, title, detail string, control core.Node) ui.SettingsItem {
	return ui.SettingsItem{ID: id, Title: title, Description: detail, Stacked: true, Control: control}
}

// settingsConditional builds a row that shows only while when reports true:
// the row itself is the app's own FormRow inside a Show.
func (a *App) settingsConditional(id, title, detail string, when func() bool, row core.Node) ui.SettingsItem {
	return ui.SettingsItem{ID: id, Title: title, Description: detail,
		Content: core.Show{When: when, Then: func(*core.Scope) core.Node { return row }}}
}

// settingsPress builds a row that runs onPress when tapped.
func (a *App) settingsPress(id, title, detail string, onPress func(), testID string) ui.SettingsItem {
	return ui.SettingsItem{ID: id, Title: title, Description: detail,
		Content: ui.FormRow{Title: title, Detail: detail, OnPress: onPress, TestID: testID}}
}

func (a *App) settingsCategories(cx *core.Scope) []ui.SettingsCategory {
	s := func() Settings { return a.settings.Get() }
	desktop := cx.Env().Desktop()

	// --- General: network, DNS, NTP ---
	network := []ui.SettingsItem{
		a.settingsStacked("mixed-port", a.t("Mixed port"), a.t("HTTP and SOCKS on one local port"), ui.Input{
			Value: func() string { return itoa(s().MixedPort) },
			OnChange: func(v string) {
				if n := atoiSafe(v); n > 0 {
					a.updateSettings(func(st *Settings) { st.MixedPort = n })
				}
			},
			KeyboardType: core.KeyboardNumber,
			TestID:       "settings-mixed-port",
		}),
		a.settingsItem("allow-lan", a.t("Allow LAN"), a.t("Accept connections from the local network"), ui.Switch{
			Label: "Allow LAN", Checked: func() bool { return s().AllowLAN },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.AllowLAN = v }) }, TestID: "settings-allow-lan",
		}),
		a.settingsItem("ipv6", a.t("IPv6"), a.t("Resolve and route IPv6 traffic"), ui.Switch{
			Label: "IPv6", Checked: func() bool { return s().IPv6 },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.IPv6 = v }) }, TestID: "settings-ipv6",
		}),
	}
	if desktop {
		network = append(network,
			a.settingsItem("launch-at-login", a.t("Launch at login"), a.t("Start the app when you sign in"), ui.Switch{
				Label: "Launch at login", Checked: func() bool { return s().LaunchAtLogin },
				OnChange: a.setLaunchAtLogin, TestID: "settings-launch-at-login",
			}),
			a.settingsItem("tun", a.t("TUN mode"), a.t("Capture traffic with a virtual interface (desktop, needs privileges)"), ui.Switch{
				Label: "TUN mode", Checked: func() bool { return s().TUN },
				OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.TUN = v }) }, TestID: "settings-tun",
			}),
		)
		tunOn := func() bool { return s().TUN }
		network = append(network,
			a.settingsConditional("tun-stack", a.t("Stack"), a.t("Userspace network stack"), tunOn, ui.FormRow{
				Title: a.t("Stack"), Detail: a.t("Userspace network stack"), Control: ui.Select[string]{
					Label: a.t("Stack"),
					Options: []ui.Option[string]{
						{Value: "mixed", Label: "mixed"}, {Value: "gvisor", Label: "gvisor"}, {Value: "system", Label: "system"},
					},
					Value:    func() string { return s().TUNStack },
					OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.TUNStack = v }) },
					TestID:   "settings-tun-stack",
				},
			}),
			a.settingsConditional("tun-auto-route", a.t("Auto route"), a.t("Route traffic into the TUN device"), tunOn, ui.FormRow{
				Title: a.t("Auto route"), Detail: a.t("Route traffic into the TUN device"), Control: ui.Switch{
					Label: "Auto route", Checked: func() bool { return s().TUNAutoRoute },
					OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.TUNAutoRoute = v }) }, TestID: "settings-tun-auto-route",
				},
			}),
			a.settingsConditional("tun-mtu", a.t("MTU"), a.t("Maximum transmission unit of the TUN device"), tunOn, ui.FormRow{
				Title: a.t("MTU"), Detail: a.t("Maximum transmission unit of the TUN device"),
				Below: core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{
					ui.Input{
						Value: func() string { return itoa(s().TUNMTU) },
						OnChange: func(v string) {
							if n := atoiSafe(v); n > 0 {
								a.updateSettings(func(st *Settings) { st.TUNMTU = n })
							}
						},
						KeyboardType: core.KeyboardNumber,
						TestID:       "settings-tun-mtu",
					},
				}},
			}),
			a.settingsConditional("tun-strict-route", a.t("Strict route"), a.t("Refuse traffic that would bypass the TUN device"), tunOn, ui.FormRow{
				Title: a.t("Strict route"), Detail: a.t("Refuse traffic that would bypass the TUN device"), Control: ui.Switch{
					Label: "Strict route", Checked: func() bool { return s().TUNStrictRoute },
					OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.TUNStrictRoute = v }) }, TestID: "settings-tun-strict-route",
				},
			}),
		)
	}
	network = append(network,
		a.settingsItem("log-level", a.t("Log level"), a.t("Detail the core logs at"), ui.Select[string]{
			Label: "Log level",
			Options: []ui.Option[string]{
				{Value: "debug", Label: "debug"}, {Value: "info", Label: "info"}, {Value: "warning", Label: "warning"},
				{Value: "error", Label: "error"}, {Value: "silent", Label: "silent"},
			},
			Value:    func() string { return s().LogLevel },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.LogLevel = v }) },
			TestID:   "settings-log-level",
		}),
		a.settingsStacked("test-url", a.t("Delay test URL"), a.t("URL the latency test probes"), ui.Input{
			Value:    func() string { return s().TestURL },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.TestURL = v }) },
			TestID:   "settings-test-url",
		}),
		a.settingsPress("apply", a.t("Apply settings"), a.t("Restarts the core listeners with these options."), a.applySettings, "settings-apply"),
	)

	dnsItems := []ui.SettingsItem{
		a.settingsItem("dns-enable", a.t("Enable DNS"), a.t("Run the core's DNS server with fake-IP"), ui.Switch{
			Label: "Enable DNS", Checked: func() bool { return s().DNSEnable },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.DNSEnable = v }) }, TestID: "settings-dns-enable",
		}),
		a.settingsItem("dns-enhanced-mode", a.t("Enhanced mode"), a.t("How DNS answers are resolved"), ui.Select[string]{
			Label: a.t("Enhanced mode"),
			Options: []ui.Option[string]{
				{Value: "fake-ip", Label: "fake-ip"}, {Value: "redir-host", Label: "redir-host"},
			},
			Value:    func() string { return s().DNSEnhancedMode },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.DNSEnhancedMode = v }) },
			TestID:   "settings-dns-enhanced-mode",
		}),
		a.settingsItem("dns-respect-rules", a.t("Respect rules"), a.t("Send DNS through the proxy rules"), ui.Switch{
			Label: "Respect rules", Checked: func() bool { return s().DNSRespectRules },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.DNSRespectRules = v }) }, TestID: "settings-dns-respect-rules",
		}),
		a.settingsStacked("dns-nameservers", a.t("Nameservers"), a.t("Comma-separated DNS servers"), ui.Input{
			Value:    func() string { return s().DNSServers },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.DNSServers = v }) },
			TestID:   "settings-dns-servers",
		}),
		a.settingsStacked("dns-fallback", a.t("Fallback servers"), a.t("Comma-separated fallback DNS servers"), ui.Input{
			Value:    func() string { return s().DNSFallback },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.DNSFallback = v }) },
			TestID:   "settings-dns-fallback",
		}),
		a.settingsStacked("dns-fakeip-filter", a.t("Fake-IP filter"), a.t("Domains or patterns that skip fake-IP, comma separated"), ui.Input{
			Value:    func() string { return s().DNSFakeIPFilter },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.DNSFakeIPFilter = v }) },
			TestID:   "settings-dns-fakeip-filter",
		}),
		a.settingsItem("sniffer", a.t("Sniffer"), a.t("Recover the domain name from TLS, HTTP and QUIC traffic"), ui.Switch{
			Label: "Sniffer", Checked: func() bool { return s().SnifferEnable },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.SnifferEnable = v }) }, TestID: "settings-sniffer",
		}),
	}

	ntpItems := []ui.SettingsItem{
		a.settingsItem("ntp-enable", a.t("Enable NTP"), a.t("Let the core synchronize time"), ui.Switch{
			Label: "Enable NTP", Checked: func() bool { return s().NTPEnable },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.NTPEnable = v }) }, TestID: "settings-ntp-enable",
		}),
		a.settingsStacked("ntp-server", a.t("NTP server"), a.t("Server the core asks for time"), ui.Input{
			Value:    func() string { return s().NTPServer },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.NTPServer = v }) },
			TestID:   "settings-ntp-server",
		}),
	}

	// --- Proxy tests ---
	proxyTestItems := []ui.SettingsItem{
		a.settingsItem("auto-test", a.t("Auto test interval"), a.t("Test every group on a schedule"), ui.Select[int]{
			Label: a.t("Auto test interval"),
			Options: []ui.Option[int]{
				{Value: 0, Label: a.t("Off")}, {Value: 1, Label: a.t("1 minute")}, {Value: 5, Label: a.t("5 minutes")},
				{Value: 15, Label: a.t("15 minutes")}, {Value: 30, Label: a.t("30 minutes")}, {Value: 60, Label: a.t("1 hour")},
			},
			Value:    func() int { return s().AutoTestMinutes },
			OnChange: func(v int) { a.updateSettings(func(st *Settings) { st.AutoTestMinutes = v }) },
			TestID:   "settings-auto-test",
		}),
	}

	// --- Dashboard cards ---
	dashCards := []ui.SettingsItem{
		a.settingsItem("show-mode", a.t("Outbound mode"), a.t("Rule / Global / Direct selector"), ui.Switch{
			Label: a.t("Outbound mode"), Checked: func() bool { return s().ShowModeCard },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.ShowModeCard = v }) }, TestID: "settings-show-mode",
		}),
		a.settingsItem("show-traffic", a.t("Traffic"), a.t("Speed and 60-second chart"), ui.Switch{
			Label: a.t("Traffic"), Checked: func() bool { return s().ShowTrafficCard },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.ShowTrafficCard = v }) }, TestID: "settings-show-traffic",
		}),
		a.settingsItem("show-memory", a.t("Memory"), a.t("Memory reading and chart"), ui.Switch{
			Label: a.t("Memory"), Checked: func() bool { return s().ShowMemoryCard },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.ShowMemoryCard = v }) }, TestID: "settings-show-memory",
		}),
		a.settingsItem("show-overview", a.t("Overview"), a.t("Connections, memory, traffic totals"), ui.Switch{
			Label: a.t("Overview"), Checked: func() bool { return s().ShowOverviewCard },
			OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.ShowOverviewCard = v }) }, TestID: "settings-show-overview",
		}),
	}
	dashOrder := ui.SettingsItem{ID: "order", Title: a.t("Card order"), Description: a.t("Order of the dashboard cards"),
		Content: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			core.Each(func() []string { return dashOrder(s().DashOrder) },
				func(name string) string { return name },
				func(cx *core.Scope, item func() string, _ func() int) core.Node {
					card := item()
					return core.Dynamic(func(cx *core.Scope) core.Node {
						return ui.FormRow{
							TitleFunc: func() string { return a.dashCardTitle(card) },
							Control: row(
								ui.IconButton{Icon: lucide.ChevronUp, Label: a.t("Move up ") + a.dashCardTitle(card),
									Variant: ui.IconButtonGhost, Size: 28, TestID: "dash-up-" + card,
									OnPress: func() {
										a.updateSettings(func(st *Settings) { st.DashOrder = dashMove(st.DashOrder, card, -1) })
									}},
								ui.IconButton{Icon: lucide.ChevronDown, Label: a.t("Move down ") + a.dashCardTitle(card),
									Variant: ui.IconButtonGhost, Size: 28, TestID: "dash-down-" + card,
									OnPress: func() {
										a.updateSettings(func(st *Settings) { st.DashOrder = dashMove(st.DashOrder, card, 1) })
									}},
							),
						}
					})
				}),
		}},
	}

	// --- Appearance ---
	appearanceItems := []ui.SettingsItem{
		a.settingsItem("theme", a.t("Theme"), a.t("Follow the system, or force light or dark"), ui.Select[string]{
			Label: "Theme",
			Options: []ui.Option[string]{
				{Value: "system", Label: a.t("System")}, {Value: "light", Label: a.t("Light")}, {Value: "dark", Label: a.t("Dark")},
			},
			Value: func() string { return s().Appearance },
			OnChange: func(v string) {
				a.updateSettings(func(st *Settings) { st.Appearance = v })
				a.applyAppearance()
			},
			TestID: "settings-appearance-select",
		}),
		a.settingsItem("accent", a.t("Accent color"), a.t("Highlight colour for controls and selection"), ui.Select[string]{
			Label: a.t("Accent color"),
			Options: []ui.Option[string]{
				{Value: "blue", Label: a.t("Blue")}, {Value: "green", Label: a.t("Green")}, {Value: "purple", Label: a.t("Purple")},
				{Value: "orange", Label: a.t("Orange")}, {Value: "pink", Label: a.t("Pink")}, {Value: "red", Label: a.t("Red")},
			},
			Value: func() string { return s().Accent },
			OnChange: func(v string) {
				a.updateSettings(func(st *Settings) { st.Accent = v })
				a.applyTheme()
			},
			TestID: "settings-accent",
		}),
		a.settingsItem("log-filter", a.t("Log filter"), a.t("Minimum level the Logs page shows"), ui.Select[string]{
			Label: "Log filter",
			Options: []ui.Option[string]{
				{Value: "debug", Label: "debug"}, {Value: "info", Label: "info"},
				{Value: "warning", Label: "warning"}, {Value: "error", Label: "error"},
			},
			Value:    func() string { return s().LogFilter },
			OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.LogFilter = v }) },
			TestID:   "settings-log-filter",
		}),
		a.settingsItem("language", a.t("Language"), a.t("Interface language"), ui.Select[string]{
			Label: a.t("Language"),
			Options: []ui.Option[string]{
				{Value: "en", Label: "English"}, {Value: "zh", Label: "简体中文"},
			},
			Value: func() string { return s().Language },
			OnChange: func(v string) {
				a.updateSettings(func(st *Settings) { st.Language = v })
				a.lang.Set(v)
			},
			TestID: "settings-language-select",
		}),
	}

	// --- Maintenance ---
	maintenanceItems := []ui.SettingsItem{
		a.settingsPress("restart", a.t("Restart core"), a.t("Re-apply the active profile"), a.restartCore, "settings-restart"),
		a.settingsPress("flush-dns", a.t("Flush DNS cache"), a.t("Clear the core's cached lookups"), a.flushDNS, "settings-flush-dns"),
		a.settingsPress("flush-fakeip", a.t("Flush fake-IP pool"), a.t("Release the fake-IP assignments"), a.flushFakeIP, "settings-flush-fakeip"),
		a.settingsPress("preview-config", a.t("Preview config"), a.t("Show the merged YAML the core runs with"), a.previewConfig, "settings-preview"),
		a.settingsStacked("outbound-ip", a.t("Outbound IP"), a.t("Fetch the IP check URL through the mixed port"), core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					ui.Input{
						Value:       func() string { return s().IPCheckURL },
						OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.IPCheckURL = v }) },
						Placeholder: "https://api.ipify.org",
						TestID:      "settings-ip-check-url",
					},
				}},
				ui.Button{Text: a.t("Check"), Label: a.t("Check outbound IP"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary,
					Busy: a.outboundBusy.Get, TestID: "settings-ip-check-run", OnPress: a.checkOutboundIP},
			),
			core.Show{
				When: func() bool { return a.outboundIP.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "settings-ip-check-result", ContentFunc: a.outboundIP.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 12, Color: ui.ColorsOf(cx).Muted(), FontFamily: "monospace"}
						}}
				},
			},
		}}),
		a.settingsStacked("ip-info", a.t("IP info"), a.t("Fetch geolocation and ISP details through the mixed port"), core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					ui.Input{
						Value:       func() string { return s().IPInfoURL },
						OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.IPInfoURL = v }) },
						Placeholder: "http://ip-api.com/json",
						TestID:      "settings-ip-info-url",
					},
				}},
				ui.Button{Text: a.t("Check"), Label: a.t("Check IP info"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary,
					Busy: a.ipInfoBusy.Get, TestID: "settings-ip-info-run", OnPress: a.checkIPInfo},
			),
			core.Show{
				When: func() bool { return a.ipInfo.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "settings-ip-info-result", ContentFunc: a.ipInfo.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 11, Color: ui.ColorsOf(cx).Muted(), FontFamily: "monospace"}
						}}
				},
			},
		}}),
		a.settingsStacked("service-check", a.t("Service check"), a.t("Probe these URLs through the mixed port"), core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					ui.Input{
						Value:       func() string { return s().ServiceCheckURLs },
						OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.ServiceCheckURLs = v }) },
						Placeholder: "https://www.gstatic.com/generate_204",
						TestID:      "settings-service-check-urls",
					},
				}},
				ui.Button{Text: a.t("Check"), Label: a.t("Check services"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary,
					Busy: a.serviceBusy.Get, TestID: "settings-service-check-run", OnPress: a.checkServices},
			),
			core.Show{
				When: func() bool { return len(a.serviceResults.Get()) > 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
						core.Each(func() []ServiceResult { return a.serviceResults.Get() },
							func(r ServiceResult) string { return r.URL },
							func(cx *core.Scope, item func() ServiceResult, _ func() int) core.Node {
								return core.Dynamic(func(cx *core.Scope) core.Node {
									r := item()
									color := ui.ColorsOf(cx).Danger()
									if r.OK {
										color = ui.ColorsOf(cx).Up()
									}
									return row(
										core.View{StyleFunc: func() core.Style {
											return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: color}
										}},
										core.Text{Content: r.URL, StyleFunc: func() core.Style {
											return core.Style{FlexGrow: 1, FontSize: 11, FontFamily: "monospace", Color: ui.ColorsOf(cx).Text()}
										}},
										core.Text{TestID: "service-result", ContentFunc: func() string {
											if r.OK {
												return r.Status + " · " + r.Latency.Round(time.Millisecond).String()
											}
											return r.Status
										}, StyleFunc: func() core.Style {
											return core.Style{FontSize: 11, Color: color}
										}},
									)
								})
							}),
					}}
				},
			},
		}}),
		a.settingsStacked("dns-query", a.t("DNS query"), a.t("Ask the core's resolver for an A record"), core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			row(
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					ui.Input{
						Value:       a.dnsQueryName.Get,
						OnChange:    a.dnsQueryName.Set,
						Placeholder: "example.com",
						TestID:      "settings-dns-query-name",
					},
				}},
				ui.Select[string]{
					Label: a.t("Record type"),
					Options: []ui.Option[string]{
						{Value: "A", Label: "A"}, {Value: "AAAA", Label: "AAAA"}, {Value: "CNAME", Label: "CNAME"},
						{Value: "TXT", Label: "TXT"}, {Value: "MX", Label: "MX"},
					},
					Value:    a.dnsQueryType.Get,
					OnChange: a.dnsQueryType.Set,
					TestID:   "settings-dns-query-type",
					Style:    core.Style{Width: core.Pt(96)},
				},
				ui.Button{Text: a.t("Query"), Label: a.t("Query DNS"), Size: ui.SizeSmall, Variant: ui.ButtonSecondary,
					TestID: "settings-dns-query-run", OnPress: a.queryDNS},
			),
			core.Show{
				When: func() bool { return a.dnsQueryResult.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "settings-dns-query-result", ContentFunc: a.dnsQueryResult.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 12, Color: ui.ColorsOf(cx).Muted(), FontFamily: "monospace"}
						}}
				},
			},
		}}),
	}

	// --- Backup ---
	backupItems := []ui.SettingsItem{
		a.settingsItem("auto-update", a.t("Auto update"), a.t("Refresh subscription profiles on a schedule"), ui.Select[int]{
			Label: a.t("Auto update"),
			Options: []ui.Option[int]{
				{Value: 0, Label: a.t("Off")}, {Value: 1, Label: a.t("Every hour")},
				{Value: 6, Label: a.t("Every 6 hours")}, {Value: 24, Label: a.t("Every day")},
			},
			Value:    func() int { return s().AutoUpdateHours },
			OnChange: func(v int) { a.updateSettings(func(st *Settings) { st.AutoUpdateHours = v }) },
			TestID:   "settings-auto-update",
		}),
		a.settingsPress("export-backup", a.t("Export backup"), a.t("Save every profile and the settings"), a.exportBackup, "settings-export"),
		a.settingsPress("restore-backup", a.t("Restore backup"), a.t("Replace profiles and settings from a backup file"), a.importBackup, "settings-import"),
	}

	// --- Subscription alerts ---
	alertItems := []ui.SettingsItem{
		a.settingsItem("alert-quota", a.t("Quota warning"), a.t("Warn when a subscription's used traffic reaches this share"), ui.Select[int]{
			Label: a.t("Quota warning"),
			Options: []ui.Option[int]{
				{Value: 50, Label: "50%"}, {Value: 80, Label: "80%"}, {Value: 90, Label: "90%"}, {Value: 100, Label: "100%"},
			},
			Value:    func() int { return s().AlertQuotaPercent },
			OnChange: func(v int) { a.updateSettings(func(st *Settings) { st.AlertQuotaPercent = v }) },
			TestID:   "settings-alert-quota",
		}),
		a.settingsItem("alert-expiry", a.t("Expiry warning"), a.t("Warn this many days before a subscription expires"), ui.Select[int]{
			Label: a.t("Expiry warning"),
			Options: []ui.Option[int]{
				{Value: 1, Label: a.t("1 day")}, {Value: 3, Label: a.t("3 days")}, {Value: 7, Label: a.t("7 days")}, {Value: 14, Label: a.t("14 days")},
			},
			Value:    func() int { return s().AlertExpiryDays },
			OnChange: func(v int) { a.updateSettings(func(st *Settings) { st.AlertExpiryDays = v }) },
			TestID:   "settings-alert-expiry",
		}),
	}

	// --- Updates ---
	updateItems := []ui.SettingsItem{
		a.settingsItem("auto-checks", a.t("Automatic update checks"), a.t("Let the platform check for new releases on its schedule"), ui.Switch{
			Label: "Automatic update checks", Checked: func() bool { return s().AutoUpdateChecks },
			OnChange: func(v bool) {
				a.updateSettings(func(st *Settings) { st.AutoUpdateChecks = v })
				updater.SetAutomaticChecks(a.cx, v)
			},
			TestID: "settings-auto-checks",
		}),
		a.settingsItem("update-channel", a.t("Release channel"), a.t("Offer releases from this channel besides the default stream"), ui.Select[string]{
			Label: a.t("Release channel"),
			Options: []ui.Option[string]{
				{Value: "", Label: a.t("Default")}, {Value: "beta", Label: "beta"}, {Value: "nightly", Label: "nightly"},
			},
			Value: func() string { return s().UpdateChannel },
			OnChange: func(v string) {
				a.updateSettings(func(st *Settings) { st.UpdateChannel = v })
				updater.SetChannel(a.cx, v)
			},
			TestID: "settings-update-channel",
		}),
		a.settingsPress("check-updates", a.t("Check for updates"), a.t("Ask the platform's updater for a newer release"), a.checkForUpdates, "settings-check-updates"),
		{ID: "update-status", Title: a.t("Update status"), Description: a.t("Result of the last update check"),
			Content: core.Show{
				When: func() bool { return a.updateStatus.Get() != "" },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "settings-update-status", ContentFunc: a.updateStatus.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 12, Color: ui.ColorsOf(cx).Muted()}
						}}
				},
			}},
	}

	// --- Providers ---
	providerItems := []ui.SettingsItem{
		{ID: "proxy-providers", Title: a.t("Proxy providers"), Description: a.t("Proxy providers of the active profile"),
			Content: a.providersView(cx)},
		{ID: "rule-providers", Title: a.t("Rule providers"), Description: a.t("Rule providers of the active profile"),
			Content: a.ruleProvidersView(cx)},
	}

	// --- About ---
	aboutItems := []ui.SettingsItem{
		a.settingsPress("shortcuts", a.t("Keyboard shortcuts"), a.t("Global shortcuts and tab keys"), func() { a.shortcutsOpen.Set(true) }, "settings-shortcuts"),
		{ID: "about", Title: a.t("About"), Description: a.t("Version and core information"),
			Content: core.View{Style: core.Style{Direction: core.Row, Gap: 10, AlignItems: core.AlignCenter}, Children: []core.Node{
				ui.Button{Text: a.t("About"), Label: a.t("About"), Icon: lucide.Info, Size: ui.SizeSmall, Variant: ui.ButtonSecondary,
					TestID: "settings-about", OnPress: func() { a.aboutOpen.Set(true) }},
				mutedFunc(cx, func() string {
					v := a.version.Get()
					if v == "" {
						return a.t("clash-go · NSGo + embedded mihomo")
					}
					return a.t("clash-go · NSGo + mihomo ") + v
				}),
			}}},
	}

	// --- Tailscale ---
	tailscaleItems := a.tailscaleSettings(cx)

	return []ui.SettingsCategory{
		{ID: "general", Title: a.t("General"), Icon: lucide.Settings, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "network", Title: a.t("Network"), Items: network},
			{ID: "dns", Title: a.t("DNS"), Items: dnsItems},
			{ID: "ntp", Title: a.t("NTP"), Items: ntpItems},
			{ID: "proxytests", Title: a.t("Proxy tests"), Items: proxyTestItems},
		}},
		{ID: "dashboard", Title: a.t("Dashboard cards"), Icon: lucide.LayoutDashboard, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "cards", Title: a.t("Cards"), Items: dashCards},
			{ID: "order", Title: a.t("Card order"), Items: []ui.SettingsItem{dashOrder}},
		}},
		{ID: "appearance", Title: a.t("Appearance"), Icon: lucide.Sun, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "appearance", Title: a.t("Appearance"), Items: appearanceItems},
		}},
		{ID: "tailscale", Title: a.t("Tailscale"), Icon: lucide.Waypoints, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "tailscale", Title: a.t("Tailscale"), Items: tailscaleItems},
		}},
		{ID: "maintenance", Title: a.t("Maintenance"), Icon: lucide.Terminal, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "core", Title: a.t("Core"), Items: maintenanceItems[:4]},
			{ID: "checks", Title: a.t("Checks"), Items: maintenanceItems[4:]},
		}},
		{ID: "backup", Title: a.t("Backup"), Icon: lucide.FileText, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "backup", Title: a.t("Backup"), Items: backupItems},
			{ID: "alerts", Title: a.t("Subscription alerts"), Items: alertItems},
		}},
		{ID: "updates", Title: a.t("Updates"), Icon: lucide.RefreshCw, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "updates", Title: a.t("Updates"), Items: updateItems},
		}},
		{ID: "providers", Title: a.t("Providers"), Icon: lucide.Layers, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "providers", Title: a.t("Providers"), Items: providerItems},
		}},
		{ID: "about", Title: a.t("About"), Icon: lucide.Info, Section: a.t("Settings"), Groups: []ui.SettingsGroup{
			{ID: "about", Title: a.t("About"), Items: aboutItems},
		}},
	}
}

// tailscaleSettings builds the Tailscale category: the tsnet node that joins
// the tailnet in userspace inside the core, beside the system VPN.
func (a *App) tailscaleSettings(cx *core.Scope) []ui.SettingsItem {
	s := func() Settings { return a.settings.Get() }
	on := func() bool { return s().TailscaleEnable }

	condInput := func(id, title, detail string, input ui.Input) ui.SettingsItem {
		return a.settingsConditional(id, title, detail, on, ui.FormRow{
			Title: title, Detail: detail,
			Below: core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{input}},
		})
	}
	condSwitch := func(id, title, detail string, checked func() bool, onChange func(bool)) ui.SettingsItem {
		return a.settingsConditional(id, title, detail, on, ui.FormRow{
			Title: title, Detail: detail,
			Control: ui.Switch{Label: title, Checked: checked, OnChange: onChange, TestID: "settings-" + id},
		})
	}

	// statusItem shows where the node stands: off, not loaded yet, starting,
	// waiting for the login link (which it offers to copy), or connected.
	statusItem := ui.SettingsItem{
		ID: "tailscale-status", Title: a.t("Status"), Description: a.t("The embedded tsnet node's connection state"),
		Content: core.Dynamic(func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			phase := a.tsState.Get()
			link := a.tsAuthURL.Get()
			detail, tone := a.t("Off"), colors.Muted()
			switch {
			case !on():
			case phase == "connected":
				detail, tone = a.t("Connected to the tailnet"), colors.Up()
			case phase == "login":
				detail, tone = a.t("Waiting for login; open the link below"), colors.Warn()
			case phase == "starting":
				detail, tone = a.t("Starting the tsnet node…"), colors.Text()
			case a.tailscaleNodeName() != "":
				detail, tone = a.t("Not started yet; start it to get a login link"), colors.Muted()
			default:
				detail, tone = a.t("Apply Tailscale to load the node"), colors.Muted()
			}
			kids := []core.Node{
				core.Text{Content: a.t("Status"), Style: core.Style{FontSize: 13, Color: colors.Muted()}},
				core.Text{TestID: "tailscale-status-text", Content: detail, Style: core.Style{FontSize: 15, FontWeight: core.FontWeightSemibold, Color: tone}},
			}
			if link != "" {
				kids = append(kids,
					core.Text{TestID: "tailscale-auth-url", Content: link, Style: core.Style{FontSize: 12, Color: colors.Accent()}},
					ui.Button{Text: a.t("Copy link"), Label: a.t("Copy the login link"), Icon: lucide.Copy, Size: ui.SizeSmall,
						Variant: ui.ButtonSecondary, TestID: "tailscale-copy-link", OnPress: func() { a.cx.SetClipboard(link) }},
				)
			} else if on() && phase != "connected" && a.tailscaleNodeName() != "" {
				kids = append(kids, ui.Button{Text: a.t("Start node"), Label: a.t("Start the tsnet node"), Icon: lucide.Play, Size: ui.SizeSmall,
					Variant: ui.ButtonSecondary, TestID: "tailscale-start", OnPress: a.startTailscaleNode})
			}
			return core.View{Style: core.Style{Gap: 6}, Children: kids}
		}),
	}

	return []ui.SettingsItem{
		a.settingsItem("tailscale-enable", a.t("Enable Tailscale"),
			a.t("Run a tsnet node inside the core, in userspace, so the tailnet works beside the system VPN"),
			ui.Switch{
				Label: "Enable Tailscale", Checked: on,
				OnChange: func(v bool) { a.updateSettings(func(st *Settings) { st.TailscaleEnable = v }) },
				TestID:   "settings-tailscale-enable",
			}),
		statusItem,
		condInput("tailscale-auth-key", a.t("Auth key"),
			a.t("tskey-auth-… from the admin console; leave empty to reuse the saved node"),
			ui.Input{
				Value:    func() string { return s().TailscaleAuthKey },
				OnChange: func(v string) { a.updateSettings(func(st *Settings) { st.TailscaleAuthKey = v }) },
				Masked:   true, Placeholder: "tskey-auth-…", TestID: "settings-tailscale-auth-key",
			}),
		condInput("tailscale-hostname", a.t("Hostname"), a.t("The node's name on the tailnet"),
			ui.Input{
				Value:       func() string { return s().TailscaleHostname },
				OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.TailscaleHostname = v }) },
				Placeholder: "clash-go", TestID: "settings-tailscale-hostname",
			}),
		condInput("tailscale-control-url", a.t("Control server"),
			a.t("A Headscale URL; leave empty for Tailscale's own control plane"),
			ui.Input{
				Value:       func() string { return s().TailscaleControlURL },
				OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.TailscaleControlURL = v }) },
				Placeholder: "https://controlplane.tailscale.com", TestID: "settings-tailscale-control-url",
			}),
		condInput("tailscale-exit-node", a.t("Exit node"),
			a.t("Route tailnet traffic through this exit node: its address, or auto:any"),
			ui.Input{
				Value:       func() string { return s().TailscaleExitNode },
				OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.TailscaleExitNode = v }) },
				Placeholder: "100.x.y.z", TestID: "settings-tailscale-exit-node",
			}),
		condSwitch("tailscale-accept-routes", a.t("Accept subnet routes"),
			a.t("Accept the subnet routes other nodes advertise"),
			func() bool { return s().TailscaleAcceptRoutes },
			func(v bool) { a.updateSettings(func(st *Settings) { st.TailscaleAcceptRoutes = v }) }),
		condSwitch("tailscale-udp", a.t("UDP"),
			a.t("Carry UDP through the tsnet node"),
			func() bool { return s().TailscaleUDP },
			func(v bool) { a.updateSettings(func(st *Settings) { st.TailscaleUDP = v }) }),
		condSwitch("tailscale-ephemeral", a.t("Ephemeral"),
			a.t("The node leaves the tailnet when the core stops"),
			func() bool { return s().TailscaleEphemeral },
			func(v bool) { a.updateSettings(func(st *Settings) { st.TailscaleEphemeral = v }) }),
		condInput("tailscale-tags", a.t("Advertise tags"),
			a.t("Comma-separated tags (tag:server) for ACLs; needs an auth key"),
			ui.Input{
				Value:       func() string { return s().TailscaleTags },
				OnChange:    func(v string) { a.updateSettings(func(st *Settings) { st.TailscaleTags = v }) },
				Placeholder: "tag:server", TestID: "settings-tailscale-tags",
			}),
		condSwitch("tailscale-route", a.t("Route tailnet traffic"),
			a.t("Send 100.64.0.0/10, fd7a:115c:a1e0::/48 and ts.net through the Tailscale group"),
			func() bool { return s().TailscaleRoute },
			func(v bool) { a.updateSettings(func(st *Settings) { st.TailscaleRoute = v }) }),
		a.settingsPress("tailscale-apply", a.t("Apply Tailscale"), a.t("Restart the core to connect the tsnet node"),
			a.applySettings, "settings-tailscale-apply"),
	}
}

// aboutDialog shows the app and core versions.
func (a *App) aboutDialog(cx *core.Scope) core.Node {
	return ui.Dialog{
		Open:    a.aboutOpen.Get,
		OnClose: func() { a.aboutOpen.Set(false) },
		Title:   a.t("About"),
		TestID:  "about-dialog",
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				core.Each(func() []string { return a.aboutInfo() }, func(s string) string { return s },
					func(cx *core.Scope, item func() string, _ func() int) core.Node {
						return core.Text{ContentFunc: item, StyleFunc: func() core.Style {
							return core.Style{FontSize: 13, Color: ui.ColorsOf(cx).Text()}
						}}
					}),
			}},
		},
		Footer: []core.Node{
			ui.Button{Text: a.t("Close"), Label: a.t("Close"), Variant: ui.ButtonPrimary,
				TestID: "about-close", OnPress: func() { a.aboutOpen.Set(false) }},
		},
	}
}

// previewDialog shows the merged YAML the core runs with.
func (a *App) previewDialog(cx *core.Scope) core.Node {
	return ui.Dialog{
		Open:        a.previewOpen.Get,
		OnClose:     func() { a.previewOpen.Set(false) },
		Title:       a.t("Config preview"),
		Description: a.t("The merged configuration with the controller secret masked."),
		TestID:      "preview-dialog",
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{Height: core.Pt(320)},
				Children: []core.Node{
					core.Text{TestID: "preview-yaml", ContentFunc: a.previewYAML.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 11, FontFamily: "monospace", Color: ui.ColorsOf(cx).Text()}
						}},
				},
			},
		},
		Footer: []core.Node{
			ui.Button{Text: a.t("Close"), Label: a.t("Close"), Variant: ui.ButtonPrimary,
				TestID: "preview-close", OnPress: func() { a.previewOpen.Set(false) }},
		},
	}
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 1<<20 {
			return 0
		}
	}
	return n
}
