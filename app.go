// Command clash-go is a Clash client written with NSGo: it embeds the mihomo
// engine in-process and runs on desktop and mobile from one codebase.
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/mobile"
	"github.com/nsgo-dev/nsgo/ui"
)

// Root builds the app's window: a responsive shell whose sections are the
// Clash client's pages. On a wide window the sections are a sidebar; on a
// narrow one they are a bottom tab bar.
func Root(cx *core.Scope) core.Node {
	a := newApp(cx)
	a.boot()
	a.applyAppearance()
	a.applyTheme()
	a.setupDesktop(cx)
	a.applyUpdaterPreferences()

	// The shell is rebuilt when the language changes; the app state (signals
	// in a) lives on, so nothing else resets with it.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		a.lang.Get()
		return a.shell(cx)
	})
}

// shell is the top-level TabShell: its sections are the app's pages.
func (a *App) shell(cx *core.Scope) core.Node {
	// The bottom bar has 6 equal slots; "Dashboard" ellipsizes on a phone, so
	// the narrow layout labels that tab "Home" as FlClash's compact bars do.
	narrow := cx.Env().Window().Width < 840
	dashText := a.t("Dashboard")
	if narrow {
		dashText = a.t("Home")
	}
	tabs := []ui.ShellTab{
		{Text: dashText, Label: a.t("Dashboard"), Icon: lucide.LayoutDashboard, TestID: "tab-dashboard",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Dashboard"), a.dashboard(cx)) }},
		{Text: a.t("Proxies"), Label: a.t("Proxies"), Icon: lucide.Waypoints, TestID: "tab-proxies",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Proxies"), a.proxiesPage(cx)) }},
		{Text: a.t("Profiles"), Label: a.t("Profiles"), Icon: lucide.FileText, TestID: "tab-profiles",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Profiles"), a.profilesPage(cx)) }},
		{Text: a.t("Requests"), Label: a.t("Requests"), Icon: lucide.Activity, TestID: "tab-requests",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Requests"), a.requestsPage(cx)) }},
		{Text: a.t("Usage"), Label: a.t("Usage"), Icon: lucide.ChartColumnBig, TestID: "tab-usage",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Usage"), a.usagePage(cx)) }},
		{Text: a.t("Settings"), Label: a.t("Settings"), Icon: lucide.Settings, TestID: "tab-settings",
			Content: func(cx *core.Scope) core.Node { return page(cx, a.t("Settings"), a.settingsPage(cx)) }},
	}

	return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		ui.TabShell{
			TestID:   "shell",
			Tabs:     tabs,
			Selected: a.tab.Get,
			OnChange: a.tab.Set,
			Label:    a.t("Sections"),
			Edge:     mobile.TabBarBottom,
			Widths: []ui.TabShellWidth{
				{MinWidth: 840, Form: ui.TabShellSidebar, Edge: mobile.TabBarLeading},
			},
		},
	}}
}

// page wraps content in a navigation page with a large bold title on desktop
// and the platform's own header on mobile.
func page(cx *core.Scope, title string, children []core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	style := func() core.Style { return core.Style{FlexGrow: 1, Background: colors.Background()} }
	screen := core.Screen{
		Title:     title,
		StyleFunc: style,
		Children:  children,
	}
	if cx.Env().Desktop() {
		screen.Header = core.View{
			Style: core.Style{Padding: core.Edges{Top: 14, Bottom: 4, Left: 20, Right: 20}},
			Children: []core.Node{core.Text{Content: title, Style: core.Style{
				FontSize: 30, FontWeight: core.FontWeightBold, Color: colors.Text()}}},
		}
	}
	return ui.NavPage(cx, screen, ui.NavHeader{Title: title})
}

func (a *App) applyAppearance() {
	switch a.settings.Get().Appearance {
	case "light":
		a.cx.SetAppearance(core.AppearanceLight)
	case "dark":
		a.cx.SetAppearance(core.AppearanceDark)
	default:
		a.cx.SetAppearance(core.AppearanceSystem)
	}
}

func main() {
	nsgo.Run(Root, nsgo.WindowSize(1120, 760))
}
