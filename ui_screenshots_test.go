package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

const shotProfile = `
mixed-port: 17993
mode: rule
log-level: info
proxies:
  - {name: "香港 01", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "日本 02", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "新加坡 03", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "美国 04", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: "PROXY", type: select, proxies: [香港 01, 日本 02, 新加坡 03, 美国 04, DIRECT]}
  - {name: "自动选择", type: url-test, proxies: [香港 01, 日本 02, 新加坡 03, 美国 04], url: "http://www.gstatic.com/generate_204", interval: 300}
rules:
  - DOMAIN-SUFFIX,google.com,PROXY
  - DOMAIN-SUFFIX,github.com,PROXY
  - DOMAIN-KEYWORD,openai,PROXY
  - GEOIP,CN,DIRECT
  - MATCH,PROXY
`

func shotSettings(dir, lang, appearance, accent string) {
	s := defaultSettings()
	s.Language = lang
	s.Appearance = appearance
	s.Accent = accent
	s.MixedPort = 17993
	s.TUN = false
	b, _ := json.Marshal(s)
	if err := os.WriteFile(dir+"/settings.json", b, 0o600); err != nil {
		panic(err)
	}
}

// TestUIScreenshots captures every screen of the phone layout and the wide
// dashboard, for comparing the design against a change. It runs only with
// CLASH_GO_SHOT=1 under a real target, which has pixels:
//
//	CLASH_GO_SHOT=1 nsgo test -target macos -run TestUIScreenshots
//
// CLASH_GO_SHOT_APPEARANCE=dark and CLASH_GO_SHOT_LANG=en change the look.
// The PNGs land in .nsgo/test/screenshots/<target>/.
func TestUIScreenshots(t *testing.T) {
	if os.Getenv("CLASH_GO_SHOT") == "" {
		t.Skip("set CLASH_GO_SHOT=1")
	}
	lang := os.Getenv("CLASH_GO_SHOT_LANG")
	if lang == "" {
		lang = "zh"
	}
	appearance := os.Getenv("CLASH_GO_SHOT_APPEARANCE")
	if appearance == "" {
		appearance = "light"
	}
	accent := os.Getenv("CLASH_GO_SHOT_ACCENT")
	if accent == "" {
		accent = "blue"
	}
	dir := setupHomeWithProfile(t, shotProfile)
	shotSettings(dir, lang, appearance, accent)
	prefix := lang + "-" + appearance + "-"

	app := nsgotest.Start(t, Root, nsgotest.Size(390, 844))
	if lang == "zh" {
		app.WaitFor("text:运行中", 12*time.Second)
	} else {
		app.WaitFor("text:Running", 12*time.Second)
	}
	time.Sleep(1500 * time.Millisecond)
	app.Screenshot(prefix + "1-dashboard")
	for _, tc := range []struct{ id, name string }{
		{"tab-proxies", "2-proxies"},
		{"tab-profiles", "3-profiles"},
		{"tab-requests", "4-requests"},
		{"tab-usage", "5-usage"},
		{"tab-settings", "6-settings"},
	} {
		app.Press("id:" + tc.id)
		time.Sleep(900 * time.Millisecond)
		app.Screenshot(prefix + tc.name)
	}
	// Wide window dashboard.
	wide := nsgotest.Start(t, Root, nsgotest.Size(1120, 760))
	if lang == "zh" {
		wide.WaitFor("text:运行中", 12*time.Second)
	} else {
		wide.WaitFor("text:Running", 12*time.Second)
	}
	time.Sleep(1200 * time.Millisecond)
	wide.Screenshot(prefix + "9-wide-dashboard")
}
