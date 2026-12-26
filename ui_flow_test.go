package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/constant/features"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"sternelee/clashgo/internal/profile"
)

const testProfile = `
mixed-port: 7890
mode: rule
log-level: info
proxies:
  - {name: "HK 01", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "JP 02", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: "PROXY", type: select, proxies: [HK 01, JP 02, DIRECT]}
rules:
  - DOMAIN-SUFFIX,example.com,PROXY
  - MATCH,DIRECT
`

// setupHome points the app at a fresh data dir with one stored profile and
// returns it, cleaning the environment up afterwards.
func setupHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	os.Setenv("CLASH_GO_HOME", dir)
	os.Setenv("CLASH_GO_MIXED_PORT", "17991")
	t.Cleanup(func() {
		os.Unsetenv("CLASH_GO_HOME")
		os.Unsetenv("CLASH_GO_MIXED_PORT")
	})
	st, err := profile.NewStore(dir + "/profiles")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := st.Add(profile.Profile{Name: "Test Sub", Kind: profile.KindFile}, []byte(testProfile)); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	return dir
}

// TestAppApplyProfile boots the real app against the embedded core with a
// profile of two nodes, then selects one from the Proxies page.
func TestAppApplyProfile(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)

	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-proxies")
	// The group header and its nodes render from the controller.
	app.WaitFor("id:proxy-HK 01", 3*time.Second)
	app.WaitFor("id:proxy-JP 02", 3*time.Second)
	app.Press("id:proxy-JP 02")
	app.WaitFor("text:Selector · now JP 02", 3*time.Second)

	app.Press("id:tab-dashboard")
	app.WaitFor("text:PROXY → JP 02", 3*time.Second)
	app.WaitFor("id:stat-groups", 3*time.Second)
	if got := app.Find("id:stat-groups").Text; got == "" {
		t.Fatalf("stat-groups empty")
	}
	app.Find("id:stat-nodes")
}

// TestAddSubscriptionURL drives the Profiles page: add a URL, download it
// from a local test server, activate the profile, then see its nodes.
func TestAddSubscriptionURL(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Find("id:add-url-input")
	app.Type("id:add-url-input", srv.URL+"/sub.yaml")
	app.Press("id:add-url-confirm")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/sub.yaml", 3*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:proxy-HK 01", 3*time.Second)
}

// TestEditProfileYAML opens the YAML editor for the stored profile, replaces
// its content with a new node, saves, and sees the core pick it up.
func TestEditProfileYAML(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Edit Test Sub")
	app.WaitFor("id:editor-yaml", 3*time.Second)
	app.Clear("id:editor-yaml")
	app.Type("id:editor-yaml", "mode: rule\nproxies:\n  - {name: \"Edited Node\", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}\nproxy-groups:\n  - {name: \"EDITED\", type: select, proxies: [Edited Node, DIRECT]}\nrules:\n  - MATCH,DIRECT\n")
	app.Press("id:editor-save")
	app.WaitForGone("id:editor-dialog", 3*time.Second)
	app.Press("id:tab-proxies")
	app.WaitFor("id:proxy-Edited Node", 5*time.Second)
	app.Find("id:group-tab >> text:EDITED")
}

// TestBackupExportImport drives the Settings page's backup rows: export writes
// a JSON document through the save dialog; restore reads one through the file
// picker and replaces the profile list.
func TestBackupExportImport(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-backup", 3*time.Second)
	app.Press("id:settings-nav-backup")
	app.WaitFor("id:settings-export", 3*time.Second)

	saved := filepath.Join(dir, "backup.json")
	app.SaveFile = func(nsgotest.FileSave) string { return saved }
	app.Press("id:settings-export")
	app.WaitFor("text:Backup saved", 5*time.Second)

	data, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("backup file: %v", err)
	}
	if !strings.Contains(string(data), "Test Sub") || !strings.Contains(string(data), "mixedPort") {
		t.Fatalf("backup content missing pieces: %s", data[:min(len(data), 200)])
	}

	// Replace the store's profile list with a fresh one, then restore.
	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 1 {
		t.Fatalf("seed profiles = %d", len(idx.Profiles))
	}
	restoreDir := t.TempDir()
	restoreFile := filepath.Join(restoreDir, "restore.json")
	// Craft a backup with a different profile name.
	other := strings.Replace(string(data), "Test Sub", "Restored Sub", 1)
	if err := os.WriteFile(restoreFile, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: restoreFile}} }
	app.Press("id:settings-import")
	app.WaitFor("text:Backup restored", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Restored Sub", 5*time.Second)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestImportProfileFile picks a YAML file through the picker and sees it join
// the profile list.
func TestImportProfileFile(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("id:import-file", 3*time.Second)
	file := filepath.Join(dir, "picked.yaml")
	if err := os.WriteFile(file, []byte(testProfile), 0o600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Path: file, Name: "picked.yaml"}} }
	app.Press("id:import-file")
	app.WaitFor("text:picked", 5*time.Second)
}

// TestLanguageSwitch drives the Settings language picker and checks that the
// shell and pages rebuild in Chinese.
func TestLanguageSwitch(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-appearance", 3*time.Second)
	app.Press("id:settings-nav-appearance")
	app.WaitFor("id:settings-language-select", 3*time.Second)
	app.Press("id:settings-language-select")
	app.Settle()
	app.Press("role:option 简体中文")
	app.WaitFor("text:通用", 3*time.Second)
	app.Find("id:tab-dashboard >> text:首页")
}

// TestUsagePageAndSort checks the Usage tab and the Proxies sort/single-node
// controls.
func TestUsagePageAndSort(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-usage")
	app.WaitFor("id:usage-chart", 3*time.Second)
	app.Find("text:Last 7 days")
	app.Find("text:No traffic recorded yet")

	app.Press("id:tab-proxies")
	app.WaitFor("id:proxy-HK 01", 5*time.Second)
	app.Press("id:sort-delay")
	app.Settle()
	app.Find("id:proxy-HK 01")
	app.Press("id:test-node-HK 01")
	app.Settle()
	app.Find("id:proxy-HK 01")
}

// TestSettingsNewSections checks the NTP, Sniffer, DNS query and rule provider
// controls render, and that a DNS query reports a result.
func TestSettingsNewSections(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Find("id:memory-chart")
	app.Press("id:tab-settings")
	app.WaitFor("id:settings-ntp-enable", 3*time.Second)
	app.Find("id:settings-ntp-server")
	app.Find("id:settings-sniffer")

	// Rule providers section renders (empty for this profile).
	app.Press("id:settings-nav-providers")
	app.WaitFor("id:rule-providers-refresh", 3*time.Second)

	// DNS query with the core's resolver disabled reports a message.
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-dns-query-name", 3*time.Second)
	app.Type("id:settings-dns-query-name", "example.com")
	app.Press("id:settings-dns-query-run")
	app.WaitFor("id:settings-dns-query-result", 5*time.Second)
}

// TestDesktopSettings checks the desktop-only rows and the wide-window
// sidebar shell.
func TestDesktopSettings(t *testing.T) {
	setupHome(t)
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.Start(t, Root, nsgotest.Environment(env), nsgotest.Size(1100, 760))
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-launch-at-login", 3*time.Second)
	app.Find("id:settings-tun")

	// Turning TUN on reveals its sub-options.
	app.Press("id:settings-tun")
	app.WaitFor("id:settings-tun-stack", 3*time.Second)
	app.Find("id:settings-tun-mtu")
	app.Find("id:settings-tun-auto-route")
	app.Find("id:settings-tun-strict-route")
}

// TestConfigPreview opens the preview dialog and checks the merged YAML.
func TestConfigPreview(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-maintenance", 3*time.Second)
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-preview", 3*time.Second)
	app.Press("id:settings-preview")
	v := app.WaitFor("id:preview-yaml", 3*time.Second)
	if !strings.Contains(v.Text, "mixed-port") || !strings.Contains(v.Text, "rules") {
		t.Fatalf("preview YAML = %q", v.Text)
	}
	if strings.Contains(v.Text, "secret:") && !strings.Contains(v.Text, "secret: '***'") && !strings.Contains(v.Text, "secret: \"***\"") && !strings.Contains(v.Text, "***") {
		t.Fatalf("preview leaked the secret: %q", v.Text)
	}
	app.Press("id:preview-close")
	app.WaitForGone("id:preview-dialog", 3*time.Second)
}

// TestDesktopTrayAndHotkey checks the tray icon, its menu and the global
// shortcut on a desktop environment.
func TestDesktopTrayAndHotkey(t *testing.T) {
	setupHome(t)
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.Start(t, Root, nsgotest.Environment(env), nsgotest.Size(1100, 760))
	app.WaitFor("text:Running", 5*time.Second)

	tray := app.Tray("index:0")
	if tray.Title == "" {
		t.Fatalf("tray has no title: %+v", tray)
	}

	// The menu offers stopping the running core.
	app.ClickTrayTitle("clash-go · on", core.MouseButtonRight)
	app.ChoosePopup("Stop core")
	app.WaitFor("text:Stopped", 5*time.Second)

	// The global shortcut starts it again.
	app.HotKey("mod+shift+t")
	app.WaitFor("text:Running", 5*time.Second)
}

// TestDNSAdvancedAndAbout checks the DNS advanced rows and the About dialog.
func TestDNSAdvancedAndAbout(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-dns-enhanced-mode", 3*time.Second)
	app.Find("id:settings-dns-respect-rules")
	app.Find("id:settings-dns-fallback")
	app.Find("id:settings-dns-fakeip-filter")

	app.Press("id:settings-nav-about")
	app.WaitFor("id:settings-about", 3*time.Second)
	app.Press("id:settings-about")
	app.WaitFor("id:about-dialog", 3*time.Second)
	app.Find("text:clash-go 0.1.0")
	app.Press("id:about-close")
	app.WaitForGone("id:about-dialog", 3*time.Second)
}

// TestOutboundIPCheck fetches a local URL through the embedded core's mixed
// port and shows the response body.
func TestOutboundIPCheck(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "203.0.113.7")
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-maintenance", 3*time.Second)
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-ip-check-url", 3*time.Second)
	app.Clear("id:settings-ip-check-url")
	app.Type("id:settings-ip-check-url", srv.URL+"/ip")
	app.Press("id:settings-ip-check-run")
	app.WaitFor("id:settings-ip-check-result", 8*time.Second)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if v := app.Find("id:settings-ip-check-result"); v != nil && v.Text == "203.0.113.7" {
			return
		}
		time.Sleep(20 * time.Millisecond)
		app.Settle()
	}
	t.Fatalf("outbound IP result = %q", app.Find("id:settings-ip-check-result").Text)
}

// TestServiceCheck probes local URLs through the embedded mixed port.
func TestServiceCheck(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-maintenance", 3*time.Second)
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-service-check-urls", 3*time.Second)
	app.Clear("id:settings-service-check-urls")
	app.Type("id:settings-service-check-urls", srv.URL+"/204")
	app.Press("id:settings-service-check-run")
	v := app.WaitFor("id:service-result", 8*time.Second)
	if !strings.Contains(v.Text, "204") {
		t.Fatalf("service result = %q", v.Text)
	}
}

// TestDesktopAppMenu checks the application menu switches tabs and opens About.
func TestDesktopAppMenu(t *testing.T) {
	setupHome(t)
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.Start(t, Root, nsgotest.Environment(env), nsgotest.Size(1100, 760))
	app.WaitFor("text:Running", 5*time.Second)

	app.ChooseMenu("clash-go", "Settings")
	app.WaitFor("id:settings-surface", 3*time.Second)

	app.ChooseMenu("clash-go", "About")
	app.WaitFor("id:about-dialog", 3*time.Second)
	app.Press("id:about-close")
	app.WaitForGone("id:about-dialog", 3*time.Second)
}

// TestConnectionDetail opens a live connection through the mixed port, taps it
// in the Requests list and checks the detail dialog.
func TestConnectionDetail(t *testing.T) {
	setupHome(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	defer close(release)

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	// Hold a connection open through the embedded mixed proxy.
	proxyURL, _ := url.Parse("http://127.0.0.1:17991")
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: 10 * time.Second}
	go func() {
		resp, err := client.Get(srv.URL + "/slow")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	app.Press("id:tab-requests")
	// The poller refreshes connections every second; wait for the row.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		app.Advance(500 * time.Millisecond)
		if app.Exists("id:conn-row") {
			break
		}
	}
	if !app.Exists("id:conn-row") {
		t.Fatalf("no connection row appeared:\n%s", app.Dump())
	}
	app.WaitFor("id:conn-chain-chip >> nth=0", 3*time.Second)
	app.WaitFor("id:conn-sort", 3*time.Second)
	app.Press("id:conn-sort")
	app.Settle()
	app.Find("id:conn-row")
	app.Press("id:conn-chain-chip >> nth=0")
	app.Settle()
	app.Find("id:conn-row")
	app.Press("id:conn-chain-chip >> nth=0")
	app.Settle()
	app.Press("id:conn-row")
	app.WaitFor("id:conn-detail-dialog", 3*time.Second)
	app.Press("id:conn-detail-copy")
	app.Settle()
	if app.Clipboard == "" {
		t.Fatalf("copy host put nothing on the clipboard")
	}
	app.Press("id:conn-detail-close")
	app.WaitForGone("id:conn-detail-dialog", 3*time.Second)
}

// TestDashboardCardToggles hides and shows dashboard cards from settings.
func TestDashboardCardToggles(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Find("id:traffic-chart")
	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-dashboard", 3*time.Second)
	app.Press("id:settings-nav-dashboard")
	app.WaitFor("id:settings-show-traffic", 3*time.Second)
	app.Press("id:settings-show-traffic")
	app.Press("id:tab-dashboard")
	app.WaitForGone("id:traffic-chart", 3*time.Second)
	app.Find("id:memory-chart")

	app.Press("id:tab-settings")
	app.Press("id:settings-show-traffic")
	app.Press("id:tab-dashboard")
	app.WaitFor("id:traffic-chart", 3*time.Second)
}

// TestProfileReorder moves a profile up in the list and checks the store.
func TestProfileReorder(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("id:add-custom", 3*time.Second)
	app.Press("id:add-custom")
	app.WaitFor("text:Config 2", 3*time.Second)

	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 2 || idx.Profiles[1].Name != "Config 2" {
		t.Fatalf("seed order = %+v", idx.Profiles)
	}
	secondID := idx.Profiles[1].ID
	app.Press("id:profile-up-" + secondID)
	app.Settle()
	idx, _ = st.List()
	if idx.Profiles[0].ID != secondID {
		t.Fatalf("after move up first = %q, want Config 2", idx.Profiles[0].Name)
	}
}

// TestCheckForUpdates asks the platform updater and shows the answer.
func TestCheckForUpdates(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Update = func(background bool) core.UpdateCheck {
		return core.UpdateCheck{Version: "9.9.9", Current: "0.1.0"}
	}

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-updates", 3*time.Second)
	app.Press("id:settings-nav-updates")
	app.WaitFor("id:settings-check-updates", 3*time.Second)
	app.Press("id:settings-check-updates")
	app.WaitFor("text:Update available: v9.9.9", 5*time.Second)
	if len(app.UpdateChecks) != 1 || app.UpdateChecks[0] {
		t.Fatalf("update checks = %v, want one foreground check", app.UpdateChecks)
	}
}

// TestProfileOverride edits a profile's override YAML, saves it, and sees the
// core pick up the merged group.
func TestProfileOverride(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Override Test Sub")
	app.WaitFor("id:override-yaml", 3*time.Second)
	app.Clear("id:override-yaml")
	app.Type("id:override-yaml", "proxies:\n  - {name: \"Over Node\", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}\nproxy-groups:\n  - {name: \"OVERRIDE\", type: select, proxies: [Over Node, DIRECT]}\nrules:\n  - MATCH,OVERRIDE\n")
	app.Press("id:override-save")
	app.WaitForGone("id:override-dialog", 3*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:proxy-Over Node", 5*time.Second)
	app.Find("id:group-tab >> text:OVERRIDE")
}

// TestDashOrderUI moves a dashboard card in settings and checks the persisted
// order and the dashboard's rendered order.
func TestDashOrderUI(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-dashboard", 3*time.Second)
	app.Press("id:settings-nav-dashboard")
	app.WaitFor("id:dash-down-mode", 3*time.Second)
	app.Press("id:dash-down-mode")
	app.Settle()

	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("settings file: %v", err)
	}
	if !strings.Contains(string(data), `"dashOrder": "traffic,mode,memory,overview"`) {
		t.Fatalf("dashOrder not persisted: %s", data)
	}

	app.Press("id:tab-dashboard")
	app.WaitFor("id:traffic-chart", 3*time.Second)
	dump := app.Dump()
	if i, j := strings.Index(dump, "id=traffic-chart"), strings.Index(dump, "id=mode-tabs"); i < 0 || j < 0 || i > j {
		t.Fatalf("dashboard order wrong: traffic-chart=%d mode-tabs=%d", i, j)
	}
}

// TestRuleFilter filters the Rules tab by text.
func TestRuleFilter(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-requests")
	app.WaitFor("id:requests-rules", 3*time.Second)
	app.Press("id:requests-rules")
	app.WaitFor("id:rule-filter", 3*time.Second)
	app.WaitFor("text:example.com", 3*time.Second)

	app.Type("id:rule-filter", "zzz-no-such-rule")
	app.WaitForGone("text:example.com", 3*time.Second)
	app.Clear("id:rule-filter")
	app.WaitFor("text:example.com", 3*time.Second)
}

// TestIPInfo fetches IP information JSON through the embedded mixed port.
func TestIPInfo(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"query":"203.0.113.7","country":"China","city":"Beijing","isp":"Example ISP"}`)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-maintenance", 3*time.Second)
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-ip-info-url", 3*time.Second)
	app.Clear("id:settings-ip-info-url")
	app.Type("id:settings-ip-info-url", srv.URL+"/json")
	app.Press("id:settings-ip-info-run")
	v := app.WaitFor("id:settings-ip-info-result", 8*time.Second)
	for _, want := range []string{"203.0.113.7", "China", "Beijing", "Example ISP"} {
		if !strings.Contains(v.Text, want) {
			t.Fatalf("IP info missing %q: %q", want, v.Text)
		}
	}
}

// TestUpdatePreferences changes the automatic-check switch and release channel.
func TestUpdatePreferences(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-updates", 3*time.Second)
	app.Press("id:settings-nav-updates")
	app.WaitFor("id:settings-auto-checks", 3*time.Second)
	app.Press("id:settings-auto-checks")
	app.WaitFor("id:settings-update-channel", 3*time.Second)
	app.Press("id:settings-update-channel")
	app.Settle()
	app.Press("role:option beta")
	app.Settle()

	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("settings file: %v", err)
	}
	if !strings.Contains(string(data), `"autoUpdateChecks": false`) || !strings.Contains(string(data), `"updateChannel": "beta"`) {
		t.Fatalf("update preferences not persisted: %s", data)
	}
}

// TestTestAllAndDNSQueryType checks the Test all button and the DNS record type
// selector exist and work.
func TestTestAllAndDNSQueryType(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:test-all", 5*time.Second)
	app.Press("id:test-all")
	app.Settle()
	app.Find("id:proxy-HK 01")

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-maintenance", 3*time.Second)
	app.Press("id:settings-nav-maintenance")
	app.WaitFor("id:settings-dns-query-type", 3*time.Second)
	app.Press("id:settings-dns-query-type")
	app.Settle()
	app.Press("role:option AAAA")
	app.Type("id:settings-dns-query-name", "example.com")
	app.Press("id:settings-dns-query-run")
	app.WaitFor("id:settings-dns-query-result", 5*time.Second)
}

// TestUpdateAllSubscriptions adds a URL profile, then presses Update all and
// sees the subscription fetched again.
func TestUpdateAllSubscriptions(t *testing.T) {
	setupHome(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Type("id:add-url-input", srv.URL+"/sub.yaml")
	app.Press("id:add-url-confirm")
	app.WaitForGone("id:add-url-dialog", 5*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/sub.yaml", 5*time.Second)
	before := atomic.LoadInt32(&hits)
	app.Press("id:update-all")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && atomic.LoadInt32(&hits) <= before {
		time.Sleep(20 * time.Millisecond)
		app.Advance(100 * time.Millisecond)
		app.Settle()
	}
	if atomic.LoadInt32(&hits) <= before {
		t.Fatalf("update-all did not fetch the subscription (hits %d)", atomic.LoadInt32(&hits))
	}
}

// TestClearUsage seeds a usage file, sees it on the Usage page, clears it and
// checks the empty state and the file.
func TestClearUsage(t *testing.T) {
	dir := setupHome(t)
	today := time.Now().Format("2006-01-02")
	if err := writeUsageFile(dir, UsageState{Days: []DayUsage{{Date: today, Up: 1024, Down: 2048}}}); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-usage")
	app.WaitFor("text:"+today, 3*time.Second)
	app.Press("id:usage-clear")
	app.WaitFor("text:No traffic recorded yet", 3*time.Second)
	state := readUsageFile(dir)
	if len(state.Days) != 0 {
		t.Fatalf("usage file not cleared: %+v", state.Days)
	}
}

// TestTrayProfilesMenu switches the active profile from the tray menu.
func TestTrayProfilesMenu(t *testing.T) {
	dir := setupHome(t)
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.Start(t, Root, nsgotest.Environment(env), nsgotest.Size(1100, 760))
	app.WaitFor("text:Running", 5*time.Second)

	// Add a second profile so the menu has something to switch to.
	app.Press("id:tab-profiles")
	app.WaitFor("id:add-custom", 3*time.Second)
	app.Press("id:add-custom")
	app.WaitFor("text:Config 2", 3*time.Second)

	app.ClickTrayTitle("clash-go · on", core.MouseButtonRight)
	app.ChoosePopup("Profiles", "Config 2")
	app.Settle()

	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 2 || idx.Active != idx.Profiles[1].ID {
		t.Fatalf("active after tray switch = %q, want %q", idx.Active, idx.Profiles[1].ID)
	}
}

// TestSubscriptionInfo shows the traffic quota and expiry a subscription
// advertises in its response headers.
func TestSubscriptionInfo(t *testing.T) {
	setupHome(t)
	expire := time.Now().Add(30 * 24 * time.Hour).Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", fmt.Sprintf("upload=1048576; download=2097152; total=10737418240; expire=%d", expire))
		w.Header().Set("Profile-Update-Interval", "24")
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Type("id:add-url-input", srv.URL+"/sub.yaml")
	app.Press("id:add-url-confirm")
	app.WaitForGone("id:add-url-dialog", 5*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/sub.yaml", 5*time.Second)

	usage := app.WaitFor("text:3.0 MB / 10.0 GB", 3*time.Second)
	if !strings.Contains(usage.Text, "Used 3.0 MB / 10.0 GB") {
		t.Fatalf("usage text = %q", usage.Text)
	}
	exp := app.WaitFor("text:Expires ", 3*time.Second)
	if !strings.Contains(exp.Text, "d left") {
		t.Fatalf("expiry text = %q", exp.Text)
	}
}

// TestRulesEditor edits a profile's rules and sees the core pick them up.
func TestRulesEditor(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Rules Test Sub")
	v := app.WaitFor("id:rules-yaml", 3*time.Second)
	if !strings.Contains(v.Text, "DOMAIN-SUFFIX,example.com,PROXY") {
		t.Fatalf("rules editor text = %q", v.Text)
	}
	app.Clear("id:rules-yaml")
	app.Type("id:rules-yaml", "DOMAIN-SUFFIX,edited.example,DIRECT\nMATCH,DIRECT")
	app.Press("id:rules-save")
	app.WaitForGone("id:rules-dialog", 3*time.Second)

	app.Press("id:tab-requests")
	app.WaitFor("id:requests-rules", 3*time.Second)
	app.Press("id:requests-rules")
	app.WaitFor("text:edited.example", 5*time.Second)
}

// TestUsageAndLogsExport saves the usage CSV and logs through the save dialog.
func TestUsageAndLogsExport(t *testing.T) {
	dir := setupHome(t)
	today := time.Now().Format("2006-01-02")
	if err := writeUsageFile(dir, UsageState{Days: []DayUsage{{Date: today, Up: 1024, Down: 2048}}}); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	csvPath := filepath.Join(dir, "usage.csv")
	app.SaveFile = func(nsgotest.FileSave) string { return csvPath }
	app.Press("id:tab-usage")
	app.WaitFor("id:usage-export", 3*time.Second)
	app.Press("id:usage-export")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(csvPath); err == nil {
			if !strings.Contains(string(data), "date,upload,download,total") || !strings.Contains(string(data), today+",1024,2048,3072") {
				t.Fatalf("usage CSV = %q", data)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(csvPath); err != nil {
		t.Fatalf("usage CSV not written: %v", err)
	}

	logsPath := filepath.Join(dir, "logs.txt")
	app.SaveFile = func(nsgotest.FileSave) string { return logsPath }
	app.Press("id:tab-requests")
	app.WaitFor("id:requests-logs", 3*time.Second)
	app.Press("id:requests-logs")
	app.WaitFor("id:save-logs", 3*time.Second)
	app.Press("id:save-logs")
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(logsPath); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(logsPath); err != nil {
		t.Fatalf("logs file not written: %v", err)
	}
}

// TestSubscriptionHomeButton shows the home-page button for a subscription that
// advertises profile-web-page-url and opens it.
func TestSubscriptionHomeButton(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Profile-Web-Page-Url", "https://sub.example.com/user")
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Type("id:add-url-input", srv.URL+"/sub.yaml")
	app.Press("id:add-url-confirm")
	app.WaitForGone("id:add-url-dialog", 5*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/sub.yaml", 5*time.Second)

	app.Press("label:/Open subscription page/")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(app.OpenedURLs) == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if len(app.OpenedURLs) == 0 || app.OpenedURLs[0] != "https://sub.example.com/user" {
		t.Fatalf("opened URLs = %v", app.OpenedURLs)
	}
}

// TestProfileRenameAndDuplicate renames the seeded profile and duplicates it.
func TestProfileRenameAndDuplicate(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Rename Test Sub")
	app.WaitFor("id:rename-input", 3*time.Second)
	app.Clear("id:rename-input")
	app.Type("id:rename-input", "Renamed Sub")
	app.Press("id:rename-save")
	app.WaitForGone("id:rename-dialog", 3*time.Second)
	app.WaitFor("text:Renamed Sub", 3*time.Second)

	app.Press("label:Duplicate Renamed Sub")
	app.WaitFor("text:Renamed Sub copy", 3*time.Second)

	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 2 || idx.Profiles[1].Name != "Renamed Sub copy" {
		t.Fatalf("profiles after duplicate = %+v", idx.Profiles)
	}
}

// TestRulesHitsAndConnSummary checks the rule hit counter and the connection
// chain summary appear.
func TestRulesHitsAndConnSummary(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-requests")
	app.WaitFor("id:requests-rules", 3*time.Second)
	app.Press("id:requests-rules")
	v := app.WaitFor("id:rule-hits >> nth=0", 3*time.Second)
	if !strings.Contains(v.Text, "hits") {
		t.Fatalf("rule hits text = %q", v.Text)
	}
}

// setupHomeWithProfile points the app at a fresh data dir with the given
// profile YAML seeded.
func setupHomeWithProfile(t *testing.T, yamlText string) string {
	t.Helper()
	dir := t.TempDir()
	os.Setenv("CLASH_GO_HOME", dir)
	os.Setenv("CLASH_GO_MIXED_PORT", "17993")
	t.Cleanup(func() {
		os.Unsetenv("CLASH_GO_HOME")
		os.Unsetenv("CLASH_GO_MIXED_PORT")
	})
	st, err := profile.NewStore(dir + "/profiles")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := st.Add(profile.Profile{Name: "Seed", Kind: profile.KindFile}, []byte(yamlText)); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	return dir
}

const twoGroupProfile = `
mixed-port: 7890
mode: rule
proxies:
  - {name: "N1", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: "G1", type: select, proxies: [N1, DIRECT]}
  - {name: "G2", type: select, proxies: [N1, DIRECT]}
rules:
  - MATCH,DIRECT
`

// TestPinProxyGroup pins the second group and sees it move to the front.
func TestPinProxyGroup(t *testing.T) {
	setupHomeWithProfile(t, twoGroupProfile)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:group-tab >> nth=1", 5*time.Second)
	if got := viewText(app.Find("id:group-tab >> nth=0")); got != "G1" {
		t.Fatalf("first group = %q, want G1", got)
	}
	// Select G2, then pin it.
	app.Press("id:group-tab >> nth=1")
	app.WaitFor("id:pin-group", 3*time.Second)
	app.Press("id:pin-group")
	app.Settle()
	if got := viewText(app.Find("id:group-tab >> nth=0")); got != "G2" {
		t.Fatalf("after pin first group = %q, want G2", got)
	}
	// Unpin brings the original order back.
	app.Press("id:pin-group")
	app.Settle()
	if got := viewText(app.Find("id:group-tab >> nth=0")); got != "G1" {
		t.Fatalf("after unpin first group = %q, want G1", got)
	}
}

// viewText is the first text a view or its descendants carry.
func viewText(v *nsgotest.View) string {
	if v == nil {
		return ""
	}
	if v.Text != "" {
		return v.Text
	}
	for _, c := range v.Children {
		if t := viewText(c); t != "" {
			return t
		}
	}
	return ""
}

// TestProfileMultiSelect selects a profile, checks the selection header and
// deletes the selection.
func TestProfileMultiSelect(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Select Test Sub")
	app.WaitFor("id:selected-count", 3*time.Second)
	app.Find("text:1 selected")
	app.Press("id:delete-selected")
	app.WaitFor("text:No profiles yet", 5*time.Second)

	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 0 {
		t.Fatalf("profiles left after delete-selected: %+v", idx.Profiles)
	}
}

// TestFavoriteNode stars a node and sees it move to the top of the group.
func TestFavoriteNode(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:proxy-HK 01", 5*time.Second)
	app.WaitFor("id:proxy-JP 02", 5*time.Second)
	dumpBefore := app.Dump()
	if i, j := strings.Index(dumpBefore, "id=proxy-HK 01"), strings.Index(dumpBefore, "id=proxy-JP 02"); i < 0 || j < 0 || i > j {
		t.Fatalf("initial order: HK=%d JP=%d", i, j)
	}
	app.Press("id:proxy-JP 02 >> id:fav-node")
	app.Settle()
	dumpAfter := app.Dump()
	if i, j := strings.Index(dumpAfter, "id=proxy-JP 02"), strings.Index(dumpAfter, "id=proxy-HK 01"); i < 0 || j < 0 || i > j {
		t.Fatalf("after favorite: JP=%d HK=%d", i, j)
	}
}

// TestEditorExport saves the editor's YAML through the save dialog.
func TestEditorExport(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	app.Press("label:Edit Test Sub")
	app.WaitFor("id:editor-export", 3*time.Second)

	out := filepath.Join(dir, "exported.yaml")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("id:editor-export")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(out); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("exported file: %v", err)
	}
	if !strings.Contains(string(data), "proxy-groups") || !strings.Contains(string(data), "HK 01") {
		t.Fatalf("exported YAML = %q", data)
	}
}

// TestUsageByProfile shows the per-profile traffic breakdown on the Usage page.
func TestUsageByProfile(t *testing.T) {
	dir := setupHome(t)
	today := time.Now().Format("2006-01-02")
	state := UsageState{
		Days: []DayUsage{{Date: today, Up: 1024, Down: 2048}},
		Profiles: map[string]ProfileUsage{
			"p-other": {Up: 1024 * 1024, Down: 2 * 1024 * 1024},
			"":        {Up: 512, Down: 1024},
		},
	}
	if err := writeUsageFile(dir, state); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-usage")
	app.WaitFor("id:usage-profile >> nth=0", 3*time.Second)
	first := app.Find("id:usage-profile >> nth=0")
	if first.Text != "p-other" {
		t.Fatalf("first profile row = %q, want p-other (largest total)", first.Text)
	}
	if second := app.Find("id:usage-profile >> nth=1"); second.Text != "Default" {
		t.Fatalf("second profile row = %q, want Default", second.Text)
	}
}

// TestImportFromClipboard handles a URL (opens the URL dialog) and a YAML
// profile (adds it directly) from the clipboard, and reports an empty clip.
func TestImportFromClipboard(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:import-clipboard", 3*time.Second)

	// Empty clipboard reports an error.
	app.Clipboard = ""
	app.Press("id:import-clipboard")
	app.WaitFor("text:Clipboard is empty", 3*time.Second)

	// A URL opens the add-URL dialog prefilled.
	app.Clipboard = "https://example.com/sub.yaml"
	app.Press("id:import-clipboard")
	app.WaitFor("id:add-url-input", 3*time.Second)
	if got := app.Find("id:add-url-input").Text; got != "https://example.com/sub.yaml" {
		t.Fatalf("URL field = %q", got)
	}
	app.Press("label:Cancel add")
	app.WaitForGone("id:add-url-dialog", 3*time.Second)

	// YAML from the clipboard becomes a profile.
	app.Clipboard = testProfile
	app.Press("id:import-clipboard")
	app.WaitFor("text:Clipboard 2", 5*time.Second)

	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	if len(idx.Profiles) != 2 {
		t.Fatalf("profiles after clipboard import = %d", len(idx.Profiles))
	}
}

// TestLogsLevelTabs switches the log level from the Logs page and checks it
// is persisted in settings.
func TestLogsLevelTabs(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-requests")
	app.WaitFor("id:requests-logs", 3*time.Second)
	app.Press("id:requests-logs")
	app.WaitFor("id:log-level-tabs", 3*time.Second)
	app.Press("id:log-level-error")
	app.Settle()

	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("settings file: %v", err)
	}
	if !strings.Contains(string(data), `"logFilter": "error"`) {
		t.Fatalf("logFilter not persisted: %s", data)
	}
	app.Find("text:level error")
}

// TestEditSubscriptionURL changes a subscription's URL and re-downloads it.
func TestEditSubscriptionURL(t *testing.T) {
	dir := setupHome(t)
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Type("id:add-url-input", srv.URL+"/old.yaml")
	app.Press("id:add-url-confirm")
	app.WaitForGone("id:add-url-dialog", 5*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/old.yaml", 5*time.Second)

	app.Press("label:/Edit URL/")
	app.WaitFor("id:edit-url-input", 3*time.Second)
	app.Clear("id:edit-url-input")
	app.Type("id:edit-url-input", srv.URL+"/new.yaml")
	app.Clear("id:edit-url-interval")
	app.Type("id:edit-url-interval", "12")
	before := atomic.LoadInt32(&hits)
	app.Press("id:edit-url-save")
	app.WaitForGone("id:edit-url-dialog", 3*time.Second)
	app.WaitFor("text:"+srv.Listener.Addr().String()+"/new.yaml", 5*time.Second)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && atomic.LoadInt32(&hits) <= before {
		time.Sleep(20 * time.Millisecond)
		app.Settle()
	}
	if atomic.LoadInt32(&hits) <= before {
		t.Fatalf("editing the URL did not re-download it")
	}
	st, _ := profile.NewStore(dir + "/profiles")
	idx, _ := st.List()
	found := false
	for _, p := range idx.Profiles {
		if p.Kind == profile.KindURL {
			found = true
			if p.UpdateInterval != 12 {
				t.Fatalf("update interval = %d, want 12", p.UpdateInterval)
			}
			if p.URL != srv.URL+"/new.yaml" {
				t.Fatalf("url = %q", p.URL)
			}
		}
	}
	if !found {
		t.Fatal("URL profile missing from store")
	}
}

// TestSettingsSearch searches every settings row across categories.
func TestSettingsSearch(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-search", 3*time.Second)
	app.Find("id:settings-mixed-port") // general is the default category

	app.Type("id:settings-search", "accent")
	app.WaitFor("id:settings-accent", 3*time.Second)
	app.WaitForGone("id:settings-mixed-port", 3*time.Second)

	// A query matching nothing shows the empty state.
	app.Clear("id:settings-search")
	app.Type("id:settings-search", "zzz-no-setting")
	app.WaitFor("text:No settings match", 3*time.Second)

	// Clearing the search returns to the category's rows.
	app.Clear("id:settings-search")
	app.WaitFor("id:settings-mixed-port", 3*time.Second)
}

// TestNodeFilter filters the node list by name within the group.
func TestNodeFilter(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:node-filter", 5*time.Second)
	app.WaitFor("id:proxy-HK 01", 5*time.Second)
	app.Type("id:node-filter", "jp")
	app.WaitForGone("id:proxy-HK 01", 3*time.Second)
	app.Find("id:proxy-JP 02")

	app.Clear("id:node-filter")
	app.Type("id:node-filter", "zzz")
	app.WaitFor("text:No matching nodes", 3*time.Second)

	app.Clear("id:node-filter")
	app.WaitFor("id:proxy-HK 01", 3*time.Second)
}

// TestShortcutsDialog opens the shortcuts help from the About category.
func TestShortcutsDialog(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-about", 3*time.Second)
	app.Press("id:settings-nav-about")
	app.WaitFor("id:settings-shortcuts", 3*time.Second)
	app.Press("id:settings-shortcuts")
	app.WaitFor("id:shortcuts-dialog", 3*time.Second)
	app.Find("text:mod+shift+t")
	app.Find("text:mod+1 … mod+6")
	app.Press("id:shortcuts-close")
	app.WaitForGone("id:shortcuts-dialog", 3*time.Second)
}

// TestRuleTypeChips filters the Rules tab by rule type.
func TestRuleTypeChips(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-requests")
	app.WaitFor("id:requests-rules", 3*time.Second)
	app.Press("id:requests-rules")
	app.WaitFor("id:rule-type-chip >> nth=0", 5*time.Second)
	// The seeded profile has DomainSuffix and Match rules; Match is the
	// second chip alphabetically.
	app.Find("text:example.com")
	app.Press("id:rule-type-chip >> nth=1")
	app.Settle()
	app.WaitForGone("text:example.com", 3*time.Second)
	app.Press("id:rule-type-chip >> nth=1")
	app.Settle()
	app.WaitFor("text:example.com", 3*time.Second)
}

// TestQuickActions presses the dashboard's flush-DNS quick action and checks
// the notice.
func TestQuickActions(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.WaitFor("id:quick-flush-dns", 5*time.Second)
	app.Press("id:quick-flush-dns")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !app.Exists("text:DNS cache flushed") {
		time.Sleep(20 * time.Millisecond)
		app.Settle()
	}
	if !app.Exists("text:DNS cache flushed") {
		t.Fatalf("no notice after quick flush:\n%s", app.Dump())
	}
}

// TestSubscriptionAlerts shows the quota warning badge and the per-profile
// update interval on the profile card.
func TestSubscriptionAlerts(t *testing.T) {
	setupHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=0; download=850; total=1000; expire=4102444800")
		w.Header().Set("Profile-Update-Interval", "12")
		fmt.Fprint(w, testProfile)
	}))
	defer srv.Close()

	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)
	app.Press("id:tab-profiles")
	app.WaitFor("id:open-add-url", 3*time.Second)
	app.Press("id:open-add-url")
	app.Type("id:add-url-input", srv.URL+"/sub.yaml")
	app.Press("id:add-url-confirm")
	app.WaitForGone("id:add-url-dialog", 5*time.Second)

	app.WaitFor("text:Quota nearly used", 5*time.Second)
	app.WaitFor("text:/every 12h/", 3*time.Second)
}

const mixedTypeProfile = `
mixed-port: 7890
mode: rule
proxies:
  - {name: "HK 01", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "JP 02", type: trojan, server: 127.0.0.1, port: 1, password: x, sni: example.com}
proxy-groups:
  - {name: "PROXY", type: select, proxies: [HK 01, JP 02, DIRECT]}
rules:
  - MATCH,PROXY
`

// TestNodeTypeChips filters a group's nodes by proxy type.
func TestNodeTypeChips(t *testing.T) {
	setupHomeWithProfile(t, mixedTypeProfile)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-proxies")
	app.WaitFor("id:node-type-chip >> nth=2", 5*time.Second)
	app.Find("id:proxy-HK 01")
	app.Find("id:proxy-JP 02")

	// Chips are Direct, Shadowsocks, Trojan; Trojan hides the ss node.
	app.Press("id:node-type-chip >> nth=2")
	app.Settle()
	app.WaitForGone("id:proxy-HK 01", 3*time.Second)
	app.Find("id:proxy-JP 02")

	app.Press("id:node-type-chip >> nth=2")
	app.Settle()
	app.WaitFor("id:proxy-HK 01", 3*time.Second)
}

// TestProfileListExport saves a profile's YAML from the list's export button.
func TestProfileListExport(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-profiles")
	app.WaitFor("text:Test Sub", 3*time.Second)
	out := filepath.Join(dir, "list-export.yaml")
	app.SaveFile = func(nsgotest.FileSave) string { return out }
	app.Press("label:Export Test Sub")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(out); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("exported file: %v", err)
	}
	if !strings.Contains(string(data), "proxy-groups") || !strings.Contains(string(data), "JP 02") {
		t.Fatalf("exported YAML = %q", data)
	}
}

// TestAlertThresholds changes the quota warning threshold from settings.
func TestAlertThresholds(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-nav-backup", 3*time.Second)
	app.Press("id:settings-nav-backup")
	app.WaitFor("id:settings-alert-quota", 3*time.Second)
	app.Find("id:settings-alert-expiry")
	app.Press("id:settings-alert-quota")
	app.Settle()
	app.Press("role:option 50%")
	app.Settle()

	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("settings file: %v", err)
	}
	if !strings.Contains(string(data), `"alertQuotaPercent": 50`) {
		t.Fatalf("alertQuotaPercent not persisted: %s", data)
	}
}

// TestQuickNodeSelect switches the first group's node from the dashboard.
func TestQuickNodeSelect(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.WaitFor("id:quick-node", 5*time.Second)
	app.Press("id:quick-node")
	app.Settle()
	app.Press("role:option HK 01")
	app.WaitFor("text:PROXY → HK 01", 5*time.Second)
}

// TestLogPersistence checks core logs are written to logs.jsonl after a core
// restart produces some.
func TestLogPersistence(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:quick-restart")
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if len(readLogFile(dir)) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
		app.Settle()
	}
	if items := readLogFile(dir); len(items) == 0 {
		t.Fatalf("no logs persisted under %s", dir)
	}
}

// TestStatsSurviveReload checks the traffic reading keeps updating after a
// config apply restarts the controller server.
func TestStatsSurviveReload(t *testing.T) {
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	wantTraffic := func(label string) string {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if v := app.Find("id:down-speed"); v != nil && v.Text != "0 B/s" {
				return v.Text
			}
			time.Sleep(50 * time.Millisecond)
			app.Settle()
		}
		t.Fatalf("down-speed stayed at zero (%s)", label)
		return ""
	}

	statistic.DefaultManager.PushDownloaded(8192)
	first := wantTraffic("before reload")

	app.Press("id:quick-restart")
	app.WaitFor("text:Running", 5*time.Second)

	// A new burst after the reload must still reach the dashboard.
	deadline := time.Now().Add(5 * time.Second)
	changed := false
	for time.Now().Before(deadline) {
		statistic.DefaultManager.PushDownloaded(65536)
		time.Sleep(120 * time.Millisecond)
		app.Settle()
		if v := app.Find("id:down-speed"); v != nil && v.Text != first && v.Text != "0 B/s" {
			changed = true
			break
		}
	}
	if !changed {
		t.Fatalf("down-speed did not update after reload (still %q)", app.Find("id:down-speed").Text)
	}
	app.Find("id:memory-chart")
}

// TestDashboardGroupSwitch picks another group on the dashboard and sees the
// node selector follow it.
func TestDashboardGroupSwitch(t *testing.T) {
	setupHomeWithProfile(t, `
mixed-port: 7890
mode: rule
proxies:
  - {name: "A1", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "B2", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: "G1", type: select, proxies: [A1, DIRECT]}
  - {name: "G2", type: select, proxies: [B2, DIRECT]}
rules:
  - MATCH,DIRECT
`)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.WaitFor("id:quick-group", 5*time.Second)
	app.WaitFor("text:G1 → A1", 5*time.Second)

	app.Press("id:quick-group")
	app.Settle()
	app.Press("role:option G2")
	app.WaitFor("text:G2 → B2", 5*time.Second)

	app.Press("id:quick-node")
	app.Settle()
	app.Press("role:option DIRECT")
	app.WaitFor("text:G2 → DIRECT", 5*time.Second)
}

// TestAutoTestSetting changes the auto latency test interval in settings.
func TestAutoTestSetting(t *testing.T) {
	dir := setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-auto-test", 3*time.Second)
	app.Press("id:settings-auto-test")
	app.Settle()
	app.Press("role:option 15 minutes")
	app.Settle()

	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatalf("settings file: %v", err)
	}
	if !strings.Contains(string(data), `"autoTestMinutes": 15`) {
		t.Fatalf("autoTestMinutes not persisted: %s", data)
	}
}

// TestTailscaleSettings turns Tailscale on in settings, applies it, and checks
// the tsnet node and its selector group reach the Proxies page.
func TestTailscaleSettings(t *testing.T) {
	if !features.WithGVisor {
		t.Skip("tailscale outbound needs the with_gvisor build tag (nsgo.yaml sets it)")
	}
	setupHome(t)
	app := nsgotest.Start(t, Root)
	app.WaitFor("text:Running", 5*time.Second)

	app.Press("id:tab-settings")
	app.WaitFor("id:settings-search", 3*time.Second)
	app.Type("id:settings-search", "tailscale")
	app.WaitFor("id:settings-tailscale-enable", 3*time.Second)
	app.Press("id:settings-tailscale-enable")
	app.WaitFor("id:settings-tailscale-auth-key", 3*time.Second)
	app.Find("id:settings-tailscale-hostname")
	app.Press("id:settings-tailscale-apply")

	// The node is loaded but not dialled yet: the status row says so and
	// offers the Start button (tsnet only connects on its first dial).
	app.WaitFor("text:Not started yet; start it to get a login link", 8*time.Second)
	app.Find("id:tailscale-start")

	app.Press("id:tab-proxies")
	app.WaitFor("id:group-tab >> text:Tailscale", 8*time.Second)
	app.Press("id:group-tab >> text:Tailscale")
	app.WaitFor("id:proxy-tsnet", 5*time.Second)
}
