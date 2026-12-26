package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestThemeSurfaces guards the FlClash palette the screens share: a page
// colour that differs from the cards' in both appearances, the sampled dark
// colours (#101010 page, #212121 cards) and the blue accent.
func TestThemeSurfaces(t *testing.T) {
	th := buildTheme("blue")
	for name, p := range map[string]core.Palette{"light": th.Light, "dark": th.Dark} {
		if p.Background == p.Surface {
			t.Fatalf("%s: page and card share one colour %#x", name, p.Background)
		}
		if p.Text == p.Background {
			t.Fatalf("%s: text and page share one colour %#x", name, p.Text)
		}
		if p.Border == 0 {
			t.Fatalf("%s: no hairline border colour", name)
		}
	}
	if th.Dark.Background != core.RGB(0x101010) || th.Dark.Surface != core.RGB(0x212121) {
		t.Fatalf("dark surfaces = %#x / %#x, want FlClash's #101010 / #212121", th.Dark.Background, th.Dark.Surface)
	}
	if th.Light.Accent != core.RGB(0x4284f7) {
		t.Fatalf("light accent = %#x, want the FlClash blue preset", th.Light.Accent)
	}
	if th.Radius != 16 {
		t.Fatalf("radius = %v, want 16", th.Radius)
	}
}

// TestAllTranslationKeys guards the Chinese catalog: every a.t("...") key in
// the app's source must have an entry in zhStrings.
func TestAllTranslationKeys(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`a\.t(?:f)?\("((?:[^"\\]|\\.)*)"`)
	var missing []string
	seen := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			key := m[1]
			if seen[key] {
				continue
			}
			seen[key] = true
			if _, ok := zhStrings[key]; !ok {
				missing = append(missing, key)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("missing zh translations for %d keys: %q", len(missing), missing)
	}
}

// viewTextOf is the first non-empty text a view or its descendants carry.
func viewTextOf(v *nsgotest.View) string {
	if v == nil {
		return ""
	}
	if v.Text != "" {
		return v.Text
	}
	for _, c := range v.Children {
		if s := viewTextOf(c); s != "" {
			return s
		}
	}
	return ""
}

// TestNarrowTabLabel checks the bottom bar shows the short "Home" label for
// the dashboard tab on a phone width and "Dashboard" on a wide window.
func TestNarrowTabLabel(t *testing.T) {
	setupHome(t)
	phone := nsgotest.Start(t, Root, nsgotest.Size(390, 844))
	phone.WaitFor("text:Running", 5*time.Second)
	if got := viewTextOf(phone.Find("id:tab-dashboard")); got != "Home" {
		t.Fatalf("phone tab label = %q, want Home", got)
	}

	wide := nsgotest.Start(t, Root, nsgotest.Size(1120, 760))
	wide.WaitFor("text:Running", 5*time.Second)
	if got := viewTextOf(wide.Find("id:tab-dashboard")); got != "Dashboard" {
		t.Fatalf("wide tab label = %q, want Dashboard", got)
	}
}

// TestPhoneDashboardSelectsFit checks the dashboard's group and node pickers
// sit within a phone's width and are selectable.
func TestPhoneDashboardSelectsFit(t *testing.T) {
	setupHomeWithProfile(t, twoGroupProfile)
	app := nsgotest.Start(t, Root, nsgotest.Size(390, 844))
	app.WaitFor("text:Running", 5*time.Second)
	app.WaitFor("id:quick-node", 5*time.Second)

	for _, id := range []string{"quick-group", "quick-node"} {
		v := app.Find("id:" + id)
		if v == nil {
			t.Fatalf("%s missing", id)
		}
		if v.Frame.Size.Width <= 0 {
			t.Fatalf("%s has zero width", id)
		}
		right := v.Bounds().Origin.X + v.Frame.Size.Width
		if right > 390 {
			t.Fatalf("%s right edge %.0f exceeds the 390pt window", id, right)
		}
	}
	// The two pickers stack on separate rows: their origins differ in y.
	g, n := app.Find("id:quick-group"), app.Find("id:quick-node")
	if g.Bounds().Origin.Y == n.Bounds().Origin.Y {
		t.Fatalf("group and node pickers are on one row (%v)", g.Bounds())
	}
	_ = time.Second
}

// TestPhoneProfileActionsWrap checks a profile card's action buttons wrap
// inside the card instead of running off the right edge of a phone.
func TestPhoneProfileActionsWrap(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root, nsgotest.Size(390, 844))
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 5*time.Second)

	for _, sel := range []string{"label:/Delete Test Sub/", "label:/Rename Test Sub/", "label:/Rules Test Sub/"} {
		v := app.Find(sel)
		if v == nil {
			t.Fatalf("%s missing", sel)
		}
		b := v.Bounds()
		if b.Origin.X+b.Size.Width > 390.5 {
			t.Fatalf("%s overflows: right=%.1f", sel, b.Origin.X+b.Size.Width)
		}
	}
}
