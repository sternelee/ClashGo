package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// hotKeyToggleCore is the global shortcut that starts or stops the core.
const hotKeyToggleCore = "mod+shift+t"

// setupDesktop adds the desktop-only integrations: a tray icon with a menu
// for the core and the outbound mode, and a global shortcut to toggle the
// core.
func (a *App) setupDesktop(cx *core.Scope) {
	if !desktop.IsAvailable(cx) {
		return
	}
	tray := desktop.NewTray(cx, desktop.TrayOptions{
		Title:   "clash-go",
		Tooltip: "clash-go",
		Menu: func() []core.MenuItem {
			running := a.running.Get()
			item := core.MenuItem{Label: a.t("Start core"), OnSelect: a.toggleRunning}
			if running {
				item = core.MenuItem{Label: a.t("Stop core"), OnSelect: a.toggleRunning}
			}
			return []core.MenuItem{
				item,
				{Separator: true},
				{Label: a.t("Outbound mode"), Items: []core.MenuItem{
					{Label: a.t("Rule"), Radio: true, Checked: a.settings.Get().Mode == "rule", OnSelect: func() { a.setMode("rule") }},
					{Label: a.t("Global"), Radio: true, Checked: a.settings.Get().Mode == "global", OnSelect: func() { a.setMode("global") }},
					{Label: a.t("Direct"), Radio: true, Checked: a.settings.Get().Mode == "direct", OnSelect: func() { a.setMode("direct") }},
				}},
				a.trayProfilesMenu(),
				{Separator: true},
				{Label: a.t("Quit"), Role: desktop.MenuQuit},
			}
		},
	})
	cx.Effect(func() {
		if a.running.Get() {
			tray.SetTitle("clash-go · on")
		} else {
			tray.SetTitle("clash-go")
		}
	})
	desktop.RegisterHotKey(cx, hotKeyToggleCore, a.toggleRunning)

	// Application menu: About, Settings, edit/window roles and Quit.
	cx.Effect(func() {
		desktop.SetApplicationMenu(cx, a.appMenu())
	})
	// Tabs answer mod+1 … mod+6 like a browser.
	for i := 0; i < 6; i++ {
		index := i
		cx.OnKey("mod+"+itoa(i+1), func() { a.tab.Set(index) })
	}
}

// trayProfilesMenu lists the profiles as radio items for the tray menu.
func (a *App) trayProfilesMenu() core.MenuItem {
	active := a.activeID.Get()
	items := make([]core.MenuItem, 0, len(a.profiles.Get()))
	for _, p := range a.profiles.Get() {
		prof := p
		items = append(items, core.MenuItem{Label: prof.Name, Radio: true, Checked: prof.ID == active,
			OnSelect: func() { a.activateProfile(prof.ID) }})
	}
	if len(items) == 0 {
		items = append(items, core.MenuItem{Label: a.t("No profiles"), Disabled: true})
	}
	return core.MenuItem{Label: a.t("Profiles"), Items: items}
}

// appMenu is the desktop application menu.
func (a *App) appMenu() []core.MenuItem {
	return []core.MenuItem{
		{Label: "clash-go", Items: []core.MenuItem{
			{Label: a.t("About"), OnSelect: func() { a.aboutOpen.Set(true) }},
			{Separator: true},
			{Label: a.t("Settings"), Shortcut: "mod+,", OnSelect: func() { a.tab.Set(5) }},
			{Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: a.t("Edit"), Items: []core.MenuItem{
			{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true},
			{Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll},
		}},
		{Label: a.t("View"), Items: []core.MenuItem{
			{Label: a.t("Dashboard"), Shortcut: "mod+1", OnSelect: func() { a.tab.Set(0) }},
			{Label: a.t("Proxies"), Shortcut: "mod+2", OnSelect: func() { a.tab.Set(1) }},
			{Label: a.t("Profiles"), Shortcut: "mod+3", OnSelect: func() { a.tab.Set(2) }},
			{Label: a.t("Requests"), Shortcut: "mod+4", OnSelect: func() { a.tab.Set(3) }},
			{Label: a.t("Usage"), Shortcut: "mod+5", OnSelect: func() { a.tab.Set(4) }},
			{Label: a.t("Settings"), Shortcut: "mod+6", OnSelect: func() { a.tab.Set(5) }},
			{Separator: true},
			{Role: desktop.MenuToggleFullScreen},
		}},
		{Label: a.t("Window"), Items: []core.MenuItem{
			{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}, {Separator: true}, {Role: desktop.MenuClose},
		}},
	}
}
