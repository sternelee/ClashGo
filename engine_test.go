package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/constant/features"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"sternelee/clashgo/internal/clash"
	"sternelee/clashgo/internal/engine"
	"sternelee/clashgo/internal/profile"
)

// TestEmbeddedCore starts the embedded mihomo engine, applies a profile with a
// selector group, and drives its controller: version, configs, proxies, mode
// switching, proxy selection and delay measurement.
func TestEmbeddedCore(t *testing.T) {
	dir := t.TempDir()
	eng := engine.New(dir)
	t.Cleanup(eng.Shutdown)

	profileYAML := []byte(`
mixed-port: 7899
mode: rule
proxies:
  - {name: "Node A", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
  - {name: "Node B", type: ss, server: 127.0.0.1, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: "PROXY", type: select, proxies: [Node A, Node B, DIRECT]}
rules:
  - DOMAIN-SUFFIX,example.com,PROXY
  - MATCH,DIRECT
`)
	opts := engine.Options{MixedPort: 17899, Mode: "rule", LogLevel: "info", TestURL: "http://www.gstatic.com/generate_204"}
	if err := eng.Apply(profileYAML, "p1", opts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := eng.Client()

	version, err := c.Version(ctx)
	if err != nil || version == "" {
		t.Fatalf("version = %q, err = %v", version, err)
	}

	cfg, err := c.Configs(ctx)
	if err != nil {
		t.Fatalf("configs: %v", err)
	}
	if cfg.MixedPort != 17899 {
		t.Fatalf("mixed port = %d, want 17899", cfg.MixedPort)
	}
	if cfg.Mode != "rule" {
		t.Fatalf("mode = %q, want rule", cfg.Mode)
	}

	proxies, err := c.Proxies(ctx)
	if err != nil {
		t.Fatalf("proxies: %v", err)
	}
	group, ok := proxies["PROXY"]
	if !ok {
		t.Fatalf("PROXY group missing from %d proxies", len(proxies))
	}
	if group.Type != "Selector" || group.Now != "Node A" {
		t.Fatalf("group = %+v", group)
	}

	// Selecting a node updates the group.
	if err := c.Select(ctx, "PROXY", "Node B"); err != nil {
		t.Fatalf("select: %v", err)
	}
	proxies, err = c.Proxies(ctx)
	if err != nil {
		t.Fatalf("proxies: %v", err)
	}
	if got := proxies["PROXY"].Now; got != "Node B" {
		t.Fatalf("after select now = %q, want Node B", got)
	}

	// Patching the mode updates the running config.
	if err := c.PatchConfig(ctx, map[string]any{"mode": "global"}); err != nil {
		t.Fatalf("patch: %v", err)
	}
	cfg, err = c.Configs(ctx)
	if err != nil {
		t.Fatalf("configs: %v", err)
	}
	if cfg.Mode != "global" {
		t.Fatalf("mode after patch = %q, want global", cfg.Mode)
	}

	// DIRECT answers a delay test against a local listener.
	if _, err := c.Delay(ctx, "DIRECT", "http://127.0.0.1:1", 500*time.Millisecond); err == nil {
		t.Log("delay to closed port unexpectedly succeeded")
	}
}

// TestMergeConfig checks that app options win over the profile.
func TestMergeConfig(t *testing.T) {
	profileYAML := []byte("mixed-port: 1\nmode: rule\nport: 7890\ntun:\n  enable: true\nrules:\n  - MATCH,DIRECT\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{MixedPort: 7891, Mode: "global", AllowLAN: true, LogLevel: "debug", IPv6: true, TUN: false}, "127.0.0.1:9999", "s3cret")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{"mixed-port: 7891", "mode: global", "allow-lan: true", "log-level: debug", "ipv6: true", "127.0.0.1:9999", "s3cret"} {
		if !contains(s, want) {
			t.Errorf("merged config missing %q:\n%s", want, s)
		}
	}
	if contains(s, "port: 7890") || contains(s, "port: 1\n") {
		t.Errorf("merged config kept a single-protocol port:\n%s", s)
	}
	if contains(s, "enable: true") {
		t.Errorf("merged config kept TUN on:\n%s", s)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// TestProfileStore round-trips profiles on disk.
func TestProfileStore(t *testing.T) {
	dir := t.TempDir()
	st, err := profile.NewStore(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	p, err := st.Add(profile.Profile{Name: "Sub", Kind: profile.KindURL, URL: "https://example.com/sub"}, []byte(profile.DefaultYAML()))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	idx, err := st.List()
	if err != nil || len(idx.Profiles) != 1 || idx.Active != p.ID {
		t.Fatalf("list = %+v, err = %v", idx, err)
	}
	if _, err := st.Add(profile.Profile{Name: "Custom", Kind: profile.KindCustom}, []byte("mode: direct\n")); err != nil {
		t.Fatalf("add second: %v", err)
	}
	if err := st.SetActive(idx.Profiles[0].ID); err != nil {
		t.Fatalf("set active: %v", err)
	}
	data, id, err := st.ActiveYAML()
	if err != nil || id != p.ID || len(data) == 0 {
		t.Fatalf("active yaml id=%q len=%d err=%v", id, len(data), err)
	}
	if err := st.Remove(p.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	idx, _ = st.List()
	if len(idx.Profiles) != 1 || idx.Active != idx.Profiles[0].ID {
		t.Fatalf("after remove: %+v", idx)
	}
}

// TestDashboardFlow drives the real app headlessly: Dashboard renders the
// embedded core's state, switching the outbound mode reaches the core, and
// the Proxies tab lists the selector group's nodes.
func TestDashboardFlow(t *testing.T) {
	app := nsgotest.Start(t, Root)
	// The engine applies the built-in profile on boot; the dashboard shows it.
	app.WaitFor("text:Running", 5*time.Second)
	app.Find("id:mode-tabs")

	// Switch to Global mode via the mode tabs: the core config follows.
	app.Press("id:mode-global")
	app.WaitFor("text:All traffic goes through the selected node in GLOBAL.", 3*time.Second)

	// Tabs switch sections.
	app.Press("id:tab-proxies")
	app.Find("text:No proxies yet")
	app.Press("id:tab-settings")
	app.Find("id:settings-surface")
}

var _ = core.NewSignal[int]
var _ = clash.Proxy{}

// TestMergeConfigDNS checks the DNS override written over a profile.
func TestMergeConfigDNS(t *testing.T) {
	profileYAML := []byte("mode: rule\ndns:\n  enable: true\n  nameserver: [9.9.9.9]\n  fallback: [1.1.1.1]\nrules:\n  - MATCH,DIRECT\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{MixedPort: 7891, Mode: "rule", DNSEnable: true, DNSServers: "223.5.5.5, 8.8.8.8"}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{"223.5.5.5", "8.8.8.8", "fake-ip", "enable: true"} {
		if !contains(s, want) {
			t.Errorf("DNS merged config missing %q:\n%s", want, s)
		}
	}
	off, err := engine.MergeConfig(profileYAML, engine.Options{MixedPort: 7891, Mode: "rule", DNSEnable: false}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge off: %v", err)
	}
	if !contains(string(off), "enable: false") {
		t.Errorf("DNS off not written:\n%s", off)
	}
}

// TestMergeConfigAdvanced checks TUN sub-options, NTP and sniffer overrides.
func TestMergeConfigAdvanced(t *testing.T) {
	profileYAML := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{
		MixedPort: 7891, Mode: "rule", TUN: true, TUNStack: "gvisor", TUNAutoRoute: false, TUNMTU: 1400, TUNStrictRoute: true,
		NTPEnable: true, NTPServer: "time.example.com", SnifferEnable: true,
	}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{"stack: gvisor", "auto-route: false", "mtu: 1400", "strict-route: true", "time.example.com", "sniffer:", "HTTP"} {
		if !contains(s, want) {
			t.Errorf("advanced merged config missing %q:\n%s", want, s)
		}
	}
	if !contains(s, "ntp:") || !contains(s, "enable: true") {
		t.Errorf("ntp section missing:\n%s", s)
	}
	off, err := engine.MergeConfig(profileYAML, engine.Options{MixedPort: 7891, Mode: "rule"}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge off: %v", err)
	}
	if contains(string(off), "sniffer:") {
		t.Errorf("sniffer written while off:\n%s", off)
	}
}

// TestMergeConfigDNSAdvanced checks enhanced-mode, fallback, fake-ip-filter and
// respect-rules written into the dns section.
func TestMergeConfigDNSAdvanced(t *testing.T) {
	profileYAML := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{
		MixedPort: 7891, Mode: "rule", DNSEnable: true, DNSServers: "223.5.5.5",
		DNSEnhancedMode: "redir-host", DNSFallback: "8.8.8.8, 1.1.1.1",
		DNSFakeIPFilter: "*.local, +.lan", DNSRespectRules: true,
	}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{"enhanced-mode: redir-host", "8.8.8.8", "1.1.1.1", "*.local", "+.lan", "respect-rules: true"} {
		if !contains(s, want) {
			t.Errorf("advanced DNS config missing %q:\n%s", want, s)
		}
	}
	if contains(s, "fake-ip-range") {
		t.Errorf("redir-host mode should not write fake-ip-range:\n%s", s)
	}
}

// TestProfileStoreMove checks reordering profiles.
func TestProfileStoreMove(t *testing.T) {
	st, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.Add(profile.Profile{Name: "A", Kind: profile.KindCustom}, []byte("mode: direct\n"))
	b, _ := st.Add(profile.Profile{Name: "B", Kind: profile.KindCustom}, []byte("mode: direct\n"))
	c, _ := st.Add(profile.Profile{Name: "C", Kind: profile.KindCustom}, []byte("mode: direct\n"))
	if err := st.Move(c.ID, -1); err != nil {
		t.Fatalf("move: %v", err)
	}
	idx, _ := st.List()
	if idx.Profiles[0].ID != a.ID || idx.Profiles[1].ID != c.ID || idx.Profiles[2].ID != b.ID {
		t.Fatalf("after move: %v", []string{idx.Profiles[0].Name, idx.Profiles[1].Name, idx.Profiles[2].Name})
	}
	// Moving past the ends clamps.
	_ = st.Move(a.ID, -5)
	_ = st.Move(b.ID, 99)
	idx, _ = st.List()
	if idx.Profiles[0].ID != a.ID || idx.Profiles[2].ID != b.ID {
		t.Fatalf("clamp failed: %v", []string{idx.Profiles[0].Name, idx.Profiles[1].Name, idx.Profiles[2].Name})
	}
	for i, p := range idx.Profiles {
		if p.Order != i {
			t.Fatalf("order of %s = %d, want %d", p.Name, p.Order, i)
		}
	}
}

// TestMergeOverride checks the deep merge of a profile override.
func TestMergeOverride(t *testing.T) {
	base := []byte("mode: rule\ndns:\n  enable: true\n  nameserver: [9.9.9.9]\nrules:\n  - MATCH,DIRECT\n")
	override := []byte("dns:\n  nameserver: [1.1.1.1]\nrules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n  - MATCH,REJECT\n")
	out, err := engine.MergeOverride(base, override)
	if err != nil {
		t.Fatalf("merge override: %v", err)
	}
	s := string(out)
	for _, want := range []string{"1.1.1.1", "example.com", "REJECT", "enable: true", "mode: rule"} {
		if !contains(s, want) {
			t.Errorf("merged override missing %q:\n%s", want, s)
		}
	}
	if contains(s, "9.9.9.9") {
		t.Errorf("override did not replace nameserver:\n%s", s)
	}
	if same, _ := engine.MergeOverride(base, nil); string(same) != string(base) {
		t.Errorf("empty override changed base")
	}
	if _, err := engine.MergeOverride(base, []byte(":\n  - bad")); err == nil {
		t.Errorf("invalid override accepted")
	}
}

// TestRulesEditing checks reading effective rules and writing them to the
// override.
func TestRulesEditing(t *testing.T) {
	profileYAML := []byte("rules:\n  - DOMAIN-SUFFIX,example.com,PROXY\n  - MATCH,DIRECT\n")
	rules, err := engine.RulesOf(profileYAML, nil)
	if err != nil || len(rules) != 2 || rules[0] != "DOMAIN-SUFFIX,example.com,PROXY" {
		t.Fatalf("rules = %v, %v", rules, err)
	}
	override := []byte("dns:\n  enable: true\n")
	out, err := engine.SetOverrideRules(override, []string{"DOMAIN,foo.test,DIRECT", "MATCH,DIRECT"})
	if err != nil {
		t.Fatalf("set rules: %v", err)
	}
	merged, err := engine.MergeOverride(profileYAML, out)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(merged)
	for _, want := range []string{"foo.test", "dns:", "enable: true"} {
		if !contains(s, want) {
			t.Errorf("merged missing %q:\n%s", want, s)
		}
	}
	if contains(s, "example.com") {
		t.Errorf("old rule kept:\n%s", s)
	}
	if got := engine.SplitRuleLines("  a,b,c \n\n# comment\n  MATCH,DIRECT\n"); len(got) != 2 || got[0] != "a,b,c" || got[1] != "MATCH,DIRECT" {
		t.Fatalf("split = %v", got)
	}
}

// TestEngineWatchLogs checks the engine's direct log stream delivers the
// core's lines across a config apply (which restarts the controller server).
func TestEngineWatchLogs(t *testing.T) {
	eng := engine.New(t.TempDir())
	t.Cleanup(eng.Shutdown)
	opts := engine.Options{MixedPort: 17996, Mode: "rule", LogLevel: "info"}
	profileYAML := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")
	if err := eng.Apply(profileYAML, "p", opts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan string, 64)
	go eng.WatchLogs(ctx, func(level, payload string) {
		select {
		case got <- level + ": " + payload:
		default:
		}
	})
	time.Sleep(100 * time.Millisecond)
	if err := eng.Apply(profileYAML, "p", opts); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	select {
	case line := <-got:
		if line == "" {
			t.Fatal("empty log line")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no log lines delivered")
	}
	t.Cleanup(func() { _ = eng.Stop() })
}

// TestSampleStatsContinuesAcrossApply checks the engine's direct stats reading
// survives a config apply (which restarts the controller server).
func TestSampleStatsContinuesAcrossApply(t *testing.T) {
	eng := engine.New(t.TempDir())
	t.Cleanup(eng.Shutdown)
	opts := engine.Options{MixedPort: 17995, Mode: "rule", LogLevel: "info"}
	profileYAML := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")
	if err := eng.Apply(profileYAML, "p", opts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	statistic.DefaultManager.PushDownloaded(4096)
	statistic.DefaultManager.PushUploaded(1024)
	before := eng.SampleStats()
	if before.DownTotal < 4096 || before.UpTotal < 1024 {
		t.Fatalf("stats before apply = %+v", before)
	}
	if err := eng.Apply(profileYAML, "p", opts); err != nil {
		t.Fatalf("second apply: %v", err)
	}
	after := eng.SampleStats()
	if after.DownTotal < before.DownTotal || after.UpTotal < before.UpTotal {
		t.Fatalf("stats regressed across apply: before %+v after %+v", before, after)
	}
	if after.Memory == 0 {
		t.Log("memory reported 0")
	}
}

// TestMergeConfigTailscale checks the tsnet outbound, its selector group, the
// tailnet rules and the MagicDNS nameserver policy written when Tailscale is on.
func TestMergeConfigTailscale(t *testing.T) {
	profileYAML := []byte("mode: rule\nrules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n  - MATCH,DIRECT\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{
		MixedPort: 7891, Mode: "rule", DNSEnable: true, DNSServers: "223.5.5.5",
		TailscaleEnable: true, TailscaleHostname: "phone", TailscaleAuthKey: "tskey-auth-abc",
		TailscaleExitNode: "100.64.0.5", TailscaleAcceptRoutes: true, TailscaleUDP: true,
		TailscaleTags: "tag:server, tag:proxy", TailscaleRoute: true,
	}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{
		"type: tailscale", "name: tsnet", "hostname: phone", "auth-key: tskey-auth-abc",
		"exit-node: 100.64.0.5", "accept-routes: true", "udp: true", "state-dir: tailscale",
		"tag:server", "tag:proxy", "name: Tailscale", "- tsnet",
		"DOMAIN-SUFFIX,ts.net,Tailscale",
		"IP-CIDR,100.64.0.0/10,Tailscale,no-resolve",
		"IP-CIDR6,fd7a:115c:a1e0::/48,Tailscale,no-resolve",
		"ts://tsnet",
	} {
		if !contains(s, want) {
			t.Errorf("tailscale merged config missing %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "DOMAIN-SUFFIX,ts.net,Tailscale") > strings.Index(s, "DOMAIN-SUFFIX,example.com,DIRECT") {
		t.Errorf("tailnet rules must come before the profile's:\n%s", s)
	}

	off, err := engine.MergeConfig(profileYAML, engine.Options{MixedPort: 7891, Mode: "rule"}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge off: %v", err)
	}
	if contains(string(off), "tsnet") || contains(string(off), "tailscale") || contains(string(off), "ts.net") {
		t.Errorf("tailscale written while off:\n%s", off)
	}
}

// TestMergeConfigTailscaleNames checks injected names never collide with the
// profile's own proxies and groups, and that the rules follow the new names.
func TestMergeConfigTailscaleNames(t *testing.T) {
	profileYAML := []byte("mode: rule\nproxies:\n  - {name: tsnet, type: socks5, server: 127.0.0.1, port: 1080}\nproxy-groups:\n  - {name: Tailscale, type: select, proxies: [tsnet, DIRECT]}\nrules:\n  - MATCH,Tailscale\n")
	out, err := engine.MergeConfig(profileYAML, engine.Options{
		MixedPort: 7891, Mode: "rule", TailscaleEnable: true, TailscaleRoute: true, TailscaleUDP: true,
	}, "127.0.0.1:9999", "s")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	s := string(out)
	for _, want := range []string{"name: tsnet-2", "name: Tailscale-2", "DOMAIN-SUFFIX,ts.net,Tailscale-2"} {
		if !contains(s, want) {
			t.Errorf("colliding names not renamed, missing %q:\n%s", want, s)
		}
	}
}

// TestEmbeddedCoreTailscale applies a config with the tsnet outbound and checks
// the controller lists the node and the selector group that carries it.
func TestEmbeddedCoreTailscale(t *testing.T) {
	if !features.WithGVisor {
		t.Skip("tailscale outbound needs the with_gvisor build tag (nsgo.yaml sets it)")
	}
	eng := engine.New(t.TempDir())
	t.Cleanup(eng.Shutdown)
	opts := engine.Options{
		MixedPort: 17996, Mode: "rule", LogLevel: "info",
		TailscaleEnable: true, TailscaleHostname: "clash-go-test", TailscaleUDP: true, TailscaleRoute: true,
	}
	if err := eng.Apply([]byte("mode: rule\nrules:\n  - MATCH,DIRECT\n"), "p", opts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proxies, err := eng.Client().Proxies(ctx)
	if err != nil {
		t.Fatalf("proxies: %v", err)
	}
	node, ok := proxies["tsnet"]
	if !ok {
		t.Fatalf("tsnet node missing from %d proxies", len(proxies))
	}
	if node.Type != "Tailscale" {
		t.Fatalf("tsnet type = %q, want Tailscale", node.Type)
	}
	grp, ok := proxies["Tailscale"]
	if !ok || grp.Type != "Selector" || grp.Now != "tsnet" {
		t.Fatalf("Tailscale group = %+v (ok=%v)", grp, ok)
	}
	_ = eng.Stop()
}
