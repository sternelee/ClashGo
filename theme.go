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
	{"blue", "Blue", core.RGB(0x4284f7), core.RGB(0x3574e6), core.RGB(0x2a62c8), core.RGB(0x5a92ff), core.RGB(0x74a5ff), core.RGB(0x4a7ce0)},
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

// buildTheme returns the app's theme: a soft, grouped look in both
// appearances, with the accent colour chosen in settings applied on top.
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
	applySurfaces(t)
	return t
}

// applySurfaces gives the theme FlClash's palette: a near-black page under
// charcoal cards in the dark appearance, a pale page under white cards in the
// light one, flat (no border, no shadow) and squarer than the default theme.
// The dark values are sampled from the running FlClash window.
func applySurfaces(t *core.Theme) {
	t.Radius = 16

	// Light: a faint cool page, white cards, ink text.
	ink := core.RGB(0x1b1b1f)
	t.Light.Background = core.RGB(0xf4f4f9)
	t.Light.Surface = core.RGB(0xffffff)
	t.Light.SurfaceHover = core.RGBA(0x000000, 0.05)
	t.Light.SurfacePressed = core.RGBA(0x000000, 0.09)
	t.Light.Border = core.RGBA(0x000000, 0.07)
	t.Light.Text = ink
	t.Light.TextMuted = core.RGBA(colorHex(ink), 0.58)
	t.Light.SetColor("inset", core.RGB(0xeeeef4))
	t.Light.SetColor("raised", core.RGB(0xffffff))
	t.Light.SetColor("field", core.RGB(0xf0f0f6))
	t.Light.SetColor("fieldBorder", core.RGBA(0x000000, 0.06))
	t.Light.SetColor("line", core.RGBA(0x000000, 0.06))
	t.Light.SetColor("faint", core.RGBA(colorHex(ink), 0.38))
	t.Light.SetColor("track", core.RGBA(colorHex(ink), 0.14))
	t.Light.SetColor("knob", core.RGB(0xffffff))

	// Dark: FlClash's #101010 page, #212121 cards, #313131 blocks, #f7f7ff ink.
	mist := core.RGB(0xf7f7ff)
	t.Dark.Background = core.RGB(0x101010)
	t.Dark.Surface = core.RGB(0x212121)
	t.Dark.SurfaceHover = core.RGBA(0xffffff, 0.07)
	t.Dark.SurfacePressed = core.RGBA(0xffffff, 0.12)
	t.Dark.Border = core.RGBA(0xffffff, 0.08)
	t.Dark.Text = mist
	t.Dark.TextMuted = core.RGBA(colorHex(mist), 0.58)
	t.Dark.SetColor("inset", core.RGB(0x313131))
	t.Dark.SetColor("raised", core.RGB(0x2a2a2a))
	t.Dark.SetColor("field", core.RGB(0x2a2a2a))
	t.Dark.SetColor("fieldBorder", core.RGBA(0xffffff, 0.08))
	t.Dark.SetColor("line", core.RGBA(0xffffff, 0.07))
	t.Dark.SetColor("faint", core.RGBA(colorHex(mist), 0.4))
	t.Dark.SetColor("track", core.RGBA(colorHex(mist), 0.2))
	t.Dark.SetColor("knob", core.RGB(0xf5f5f7))
}

// colorHex extracts the 0xRRGGBB bits of a packed 0xRRGGBBAA colour.
func colorHex(c core.Color) uint32 {
	return uint32(c) >> 8
}

// tint returns the colour's hue at the given alpha, for the soft fills behind
// selected rows and badges.
func tint(c core.Color, alpha float32) core.Color {
	return core.RGBA(colorHex(c), alpha)
}

// applyTheme gives the app the accent colour chosen in settings.
func (a *App) applyTheme() {
	a.cx.SetTheme(buildTheme(a.settings.Get().Accent))
}
