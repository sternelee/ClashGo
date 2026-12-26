package main

import "github.com/nsgo-dev/nsgo/core"

// accentPreset is one selectable accent colour.
type accentPreset struct {
	Name    string
	Label   string
	Light   core.Color
	LightHv core.Color
	LightPr core.Color
	Dark    core.Color
	DarkHv  core.Color
	DarkPr  core.Color
}

var accentPresets = []accentPreset{
	{"blue", "Blue", core.RGB(0x007aff), core.RGB(0x006be0), core.RGB(0x005cbf), core.RGB(0x0a84ff), core.RGB(0x2793ff), core.RGB(0x0974e0)},
	{"green", "Green", core.RGB(0x28a745), core.RGB(0x23913d), core.RGB(0x1e7a33), core.RGB(0x30d158), core.RGB(0x4ddc70), core.RGB(0x28b948)},
	{"purple", "Purple", core.RGB(0x7c3aed), core.RGB(0x6b2fd6), core.RGB(0x5b26b8), core.RGB(0xbf5af2), core.RGB(0xcb74f5), core.RGB(0xa94ae0)},
	{"orange", "Orange", core.RGB(0xea580c), core.RGB(0xcc4c0a), core.RGB(0xad4008), core.RGB(0xff9f0a), core.RGB(0xffb340), core.RGB(0xe08a00)},
	{"pink", "Pink", core.RGB(0xd6336c), core.RGB(0xbc2c5f), core.RGB(0xa02550), core.RGB(0xff375f), core.RGB(0xff5c7d), core.RGB(0xe02c52)},
	{"red", "Red", core.RGB(0xdc2626), core.RGB(0xc02020), core.RGB(0xa31b1b), core.RGB(0xff453a), core.RGB(0xff6259), core.RGB(0xe03a30)},
}

func accentOf(name string) accentPreset {
	for _, p := range accentPresets {
		if p.Name == name {
			return p
		}
	}
	return accentPresets[0]
}

// buildTheme returns the default theme with the chosen accent colour applied
// to both appearances.
func buildTheme(accent string) *core.Theme {
	p := accentOf(accent)
	t := core.DefaultTheme().Clone()
	t.Light.Accent, t.Light.AccentHover, t.Light.AccentPressed = p.Light, p.LightHv, p.LightPr
	t.Dark.Accent, t.Dark.AccentHover, t.Dark.AccentPressed = p.Dark, p.DarkHv, p.DarkPr
	t.Light.SetColor("accentFill", p.Light)
	t.Dark.SetColor("accentFill", p.Dark)
	t.Light.Selection = core.RGBA(colorHex(p.Light), 0.22)
	t.Dark.Selection = core.RGBA(colorHex(p.Dark), 0.24)
	t.Light.Focus = core.RGBA(colorHex(p.Light), 0.55)
	t.Dark.Focus = core.RGBA(colorHex(p.Dark), 0.8)
	return t
}

// colorHex extracts the 0xRRGGBB bits of a packed 0xRRGGBBAA colour.
func colorHex(c core.Color) uint32 {
	return uint32(c) >> 8
}

// applyTheme gives the app the accent colour chosen in settings.
func (a *App) applyTheme() {
	a.cx.SetTheme(buildTheme(a.settings.Get().Accent))
}
