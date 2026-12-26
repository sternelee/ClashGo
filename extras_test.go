package main

import (
	"testing"
	"time"

	"sternelee/clashgo/internal/clash"
	"sternelee/clashgo/internal/engine"
	"sternelee/clashgo/internal/profile"
)

func TestBuildThemeAccent(t *testing.T) {
	blue := buildTheme("blue")
	green := buildTheme("green")
	if blue.Light.Accent == green.Light.Accent || blue.Dark.Accent == green.Dark.Accent {
		t.Fatal("accent presets do not differ")
	}
	unknown := buildTheme("no-such-colour")
	if unknown.Light.Accent != blue.Light.Accent {
		t.Fatal("unknown accent does not fall back to blue")
	}
	// The accent fill role must follow the accent too.
	if green.Light.Colors["accentFill"] != green.Light.Accent {
		t.Fatalf("accentFill = %v, want %v", green.Light.Colors["accentFill"], green.Light.Accent)
	}
}

func TestProfilesDueForUpdate(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	profiles := []profile.Profile{
		{ID: "url-old", Name: "Old", Kind: profile.KindURL, URL: "https://a", UpdatedAt: now.Add(-3 * time.Hour)},
		{ID: "url-new", Name: "New", Kind: profile.KindURL, URL: "https://b", UpdatedAt: now.Add(-10 * time.Minute)},
		{ID: "custom", Name: "Custom", Kind: profile.KindCustom, UpdatedAt: now.Add(-72 * time.Hour)},
		{ID: "file", Name: "File", Kind: profile.KindFile, UpdatedAt: now.Add(-72 * time.Hour)},
	}
	if due := profilesDueForUpdate(profiles, 0, now); due != nil {
		t.Fatalf("interval 0 returned %v", due)
	}
	due := profilesDueForUpdate(profiles, time.Hour, now)
	if len(due) != 1 || due[0].ID != "url-old" {
		t.Fatalf("due = %+v", due)
	}
	due = profilesDueForUpdate(profiles, 5*time.Minute, now)
	if len(due) != 2 {
		t.Fatalf("due at 5m = %+v", due)
	}
	// A profile's own update interval applies even with the global one off.
	withInterval := []profile.Profile{
		{ID: "p1", Name: "P1", Kind: profile.KindURL, URL: "https://a", UpdatedAt: now.Add(-2 * time.Hour), UpdateInterval: 1},
		{ID: "p2", Name: "P2", Kind: profile.KindURL, URL: "https://b", UpdatedAt: now.Add(-30 * time.Minute), UpdateInterval: 1},
	}
	due = profilesDueForUpdate(withInterval, 0, now)
	if len(due) != 1 || due[0].ID != "p1" {
		t.Fatalf("per-profile interval due = %+v", due)
	}
}

func TestSummarizeChains(t *testing.T) {
	conns := []clash.Connection{
		{Chains: []string{"HK 01", "PROXY"}, Upload: 10, Download: 20},
		{Chains: []string{"JP 02", "PROXY"}, Upload: 1, Download: 2},
		{Chains: []string{"HK 01", "PROXY"}, Upload: 5, Download: 5},
		{Chains: nil, Upload: 3, Download: 4},
	}
	sums := summarizeChains(conns)
	if len(sums) != 3 {
		t.Fatalf("summaries = %+v", sums)
	}
	if sums[0].Name != "HK 01" || sums[0].Count != 2 || sums[0].Up != 15 || sums[0].Down != 25 {
		t.Fatalf("top summary = %+v", sums[0])
	}
	if sums[1].Name != "DIRECT" || sums[2].Name != "JP 02" {
		t.Fatalf("tie order = %+v", sums[1:])
	}
}

func TestUsageAxisIndexes(t *testing.T) {
	if got := usageAxisIndexes(0); got != nil {
		t.Fatalf("0 days = %v", got)
	}
	if got := usageAxisIndexes(3); len(got) != 3 {
		t.Fatalf("3 days = %v", got)
	}
	got := usageAxisIndexes(14)
	if len(got) != 4 || got[0] != 0 || got[3] != 13 {
		t.Fatalf("14 days = %v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("indexes not ascending: %v", got)
		}
	}
}

func TestFilterByChain(t *testing.T) {
	conns := []clash.Connection{
		{ID: "1", Chains: []string{"HK 01", "PROXY"}},
		{ID: "2", Chains: []string{"DIRECT"}},
		{ID: "3", Chains: nil},
	}
	if got := filterByChain(conns, ""); len(got) != 3 {
		t.Fatalf("empty chain = %d", len(got))
	}
	if got := filterByChain(conns, "HK 01"); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("HK 01 = %+v", got)
	}
	if got := filterByChain(conns, "DIRECT"); len(got) != 2 {
		t.Fatalf("DIRECT = %+v", got)
	}
	if connectionChain(conns[2]) != "DIRECT" {
		t.Fatalf("empty chain name = %q", connectionChain(conns[2]))
	}
}

func TestOrderedGroups(t *testing.T) {
	groups := []string{"G1", "G2", "G3"}
	if got := orderedGroups(groups, nil); len(got) != 3 || got[0] != "G1" {
		t.Fatalf("no pins = %v", got)
	}
	got := orderedGroups(groups, []string{"G3", "nope", "G3", "G1"})
	if len(got) != 3 || got[0] != "G3" || got[1] != "G1" || got[2] != "G2" {
		t.Fatalf("pinned = %v", got)
	}
	if !isGroupPinned([]string{"G3"}, "G3") || isGroupPinned([]string{"G3"}, "G1") {
		t.Fatal("isGroupPinned wrong")
	}
}

func TestProfileSelectionHelpers(t *testing.T) {
	list := toggleSelectedProfile(nil, "a")
	list = toggleSelectedProfile(list, "b")
	if len(list) != 2 || !isProfileSelected(list, "a") || !isProfileSelected(list, "b") {
		t.Fatalf("selected = %v", list)
	}
	list = toggleSelectedProfile(list, "a")
	if len(list) != 1 || list[0] != "b" {
		t.Fatalf("after toggle off = %v", list)
	}
	list = removeSelectedProfile(list, "b")
	if len(list) != 0 {
		t.Fatalf("after remove = %v", list)
	}
}

func TestClipboardDetect(t *testing.T) {
	if !looksLikeSubscriptionURL("https://example.com/sub") || !looksLikeSubscriptionURL(" HTTP://x ") {
		t.Fatal("URL not detected")
	}
	if looksLikeSubscriptionURL("proxies:\n") || looksLikeSubscriptionURL("hello") {
		t.Fatal("non-URL taken as URL")
	}
	if !looksLikeClashYAML("proxies:\n  - name: x") || !looksLikeClashYAML("Mixed-Port: 7890") {
		t.Fatal("YAML not detected")
	}
	if looksLikeClashYAML("https://example.com") {
		t.Fatal("URL taken as YAML")
	}
}

func TestSortConnectionsByTraffic(t *testing.T) {
	conns := []clash.Connection{
		{ID: "a", Upload: 1, Download: 2},
		{ID: "b", Upload: 100, Download: 200},
		{ID: "c", Upload: 10, Download: 10},
	}
	sorted := sortConnectionsByTraffic(conns)
	if sorted[0].ID != "b" || sorted[1].ID != "c" || sorted[2].ID != "a" {
		t.Fatalf("sorted = %+v", sorted)
	}
	if conns[0].ID != "a" {
		t.Fatal("sort mutated its input")
	}
}

func TestRuleTypes(t *testing.T) {
	rules := []clash.Rule{
		{Type: "DomainSuffix"}, {Type: "DomainSuffix"}, {Type: "Match"}, {Type: "IPCIDR"}, {Type: "Match"},
	}
	got := ruleTypes(rules)
	// Ties broken alphabetically: DomainSuffix and Match both have 2.
	if len(got) != 3 || got[0] != "DomainSuffix" || got[1] != "Match" || got[2] != "IPCIDR" {
		t.Fatalf("rule types = %v", got)
	}
	if len(ruleTypes(nil)) != 0 {
		t.Fatal("nil rules gave types")
	}
}

func TestSubAlert(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		ui   *profile.UserInfo
		want string
	}{
		{"none", nil, ""},
		{"ok", &profile.UserInfo{Upload: 1, Download: 1, Total: 100}, ""},
		{"warn", &profile.UserInfo{Upload: 40, Download: 45, Total: 100}, "Quota nearly used"},
		{"full", &profile.UserInfo{Upload: 50, Download: 50, Total: 100}, "Quota used up"},
		{"expiring", &profile.UserInfo{Total: 1000, Expire: now.Add(24 * time.Hour).Unix()}, "Expires soon"},
		{"expired", &profile.UserInfo{Expire: now.Add(-time.Hour).Unix()}, "Expired"},
		{"expiry wins over quota", &profile.UserInfo{Upload: 100, Download: 0, Total: 100, Expire: now.Add(-time.Hour).Unix()}, "Expired"},
	}
	for _, c := range cases {
		got, _, ok := subAlertWith(profile.Profile{UserInfo: c.ui}, 80, 3)
		if (c.want == "" && ok) || (c.want != "" && got != c.want) {
			t.Errorf("%s: got %q ok=%v, want %q", c.name, got, ok, c.want)
		}
	}
}

func TestNodeTypes(t *testing.T) {
	proxies := map[string]clash.Proxy{
		"a": {Name: "a", Type: "Shadowsocks"},
		"b": {Name: "b", Type: "Shadowsocks"},
		"c": {Name: "c", Type: "Trojan"},
		"d": {Name: "d", Type: "VMess"},
	}
	got := nodeTypes([]string{"a", "b", "c", "d", "missing"}, proxies)
	if len(got) != 3 || got[0] != "Shadowsocks" || got[1] != "Trojan" || got[2] != "VMess" {
		t.Fatalf("node types = %v", got)
	}
	if len(nodeTypes(nil, proxies)) != 0 {
		t.Fatal("nil names gave types")
	}
}

func TestNodeCount(t *testing.T) {
	proxies := map[string]clash.Proxy{
		"PROXY":      {Name: "PROXY", Type: "Selector", All: []string{"A", "DIRECT"}},
		"A":          {Name: "A", Type: "Shadowsocks"},
		"B":          {Name: "B", Type: "Trojan"},
		"DIRECT":     {Name: "DIRECT", Type: "Direct"},
		"REJECT":     {Name: "REJECT", Type: "Reject"},
		"GLOBAL":     {Name: "GLOBAL", Type: "Selector", All: []string{"PROXY"}},
		"COMPATIBLE": {Name: "COMPATIBLE", Type: "Compatible"},
	}
	if got := nodeCount(proxies); got != 2 {
		t.Fatalf("node count = %d, want 2", got)
	}
	if got := nodeCount(nil); got != 0 {
		t.Fatalf("nil node count = %d", got)
	}
}

func TestPickUsageDay(t *testing.T) {
	days := []DayUsage{{Date: "2026-01-01"}, {Date: "2026-01-02"}, {Date: "2026-01-03"}}
	if got := pickUsageDay(days, 100, 50); got != "2026-01-01" {
		t.Fatalf("pick 50 = %q", got)
	}
	if got := pickUsageDay(days, 100, 150); got != "2026-01-02" {
		t.Fatalf("pick 150 = %q", got)
	}
	if got := pickUsageDay(days, 100, 9999); got != "2026-01-03" {
		t.Fatalf("pick beyond end = %q", got)
	}
	if got := pickUsageDay(days, 0, 10); got != "" {
		t.Fatalf("zero slot = %q", got)
	}
	if got := pickUsageDay(nil, 100, 10); got != "" {
		t.Fatalf("no days = %q", got)
	}
}

func TestLogFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	items := []LogItem{
		{Type: "info", Payload: "first", At: "10:00:00"},
		{Type: "warning", Payload: "second", At: "10:00:01"},
	}
	if err := appendLogFile(dir, items); err != nil {
		t.Fatalf("append: %v", err)
	}
	got := readLogFile(dir)
	if len(got) != 2 || got[0].Payload != "first" || got[1].Type != "warning" || got[1].At != "10:00:01" {
		t.Fatalf("read back = %+v", got)
	}
	if got := readLogFile(t.TempDir()); got != nil {
		t.Fatalf("missing file gave %v", got)
	}
}

func TestApplyStatsKeepsSixty(t *testing.T) {
	var tr TrafficState
	var mem MemoryState
	for i := 0; i < 70; i++ {
		tr, mem = applyStats(tr, mem, engine.Stats{Up: int64(i), Down: int64(i * 2), UpTotal: int64(i), DownTotal: int64(i * 2), Memory: uint64(i * 100)})
	}
	if len(tr.History) != 60 || len(mem.History) != 60 {
		t.Fatalf("history lengths = %d/%d, want 60/60", len(tr.History), len(mem.History))
	}
	if tr.History[59].Up != 69 || tr.UpTotal != 69 || mem.InUse != 6900 || mem.History[59] != 6900 {
		t.Fatalf("latest readings wrong: %+v %+v", tr, mem)
	}
	// applyStats does not mutate the slices it was given.
	before := tr.History[0]
	_, _ = applyStats(tr, mem, engine.Stats{Up: 1, Down: 1, Memory: 1})
	if tr.History[0] != before {
		t.Fatal("applyStats mutated the input history")
	}
}

func TestAutoTestDue(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if autoTestDue(now, now, 0) || autoTestDue(now, now, -5) {
		t.Fatal("disabled interval reported due")
	}
	if !autoTestDue(time.Time{}, now, 5) {
		t.Fatal("never-run test not due")
	}
	if autoTestDue(now.Add(-2*time.Minute), now, 5) {
		t.Fatal("test due before the interval")
	}
	if !autoTestDue(now.Add(-6*time.Minute), now, 5) {
		t.Fatal("test not due after the interval")
	}
}
