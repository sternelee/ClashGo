package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/nsgo/updater"

	"sternelee/clashgo/internal/backup"
	"sternelee/clashgo/internal/clash"
	"sternelee/clashgo/internal/engine"
	"sternelee/clashgo/internal/profile"
)

// Settings are the app-level options persisted between launches.
type Settings struct {
	MixedPort         int    `json:"mixedPort"`
	AllowLAN          bool   `json:"allowLan"`
	IPv6              bool   `json:"ipv6"`
	TUN               bool   `json:"tun"`
	Mode              string `json:"mode"`
	LogLevel          string `json:"logLevel"`
	TestURL           string `json:"testUrl"`
	Appearance        string `json:"appearance"` // system, light, dark
	LogFilter         string `json:"logFilter"`  // info, warning, error, debug
	DNSEnable         bool   `json:"dnsEnable"`
	DNSServers        string `json:"dnsServers"` // comma-separated nameservers
	Language          string `json:"language"`   // en, zh
	TUNStack          string `json:"tunStack"`   // mixed, gvisor, system
	TUNAutoRoute      bool   `json:"tunAutoRoute"`
	TUNMTU            int    `json:"tunMtu"`
	TUNStrictRoute    bool   `json:"tunStrictRoute"`
	NTPEnable         bool   `json:"ntpEnable"`
	NTPServer         string `json:"ntpServer"`
	SnifferEnable     bool   `json:"snifferEnable"`
	LaunchAtLogin     bool   `json:"launchAtLogin"`
	Accent            string `json:"accent"`          // blue, green, purple, orange, pink, red
	AutoUpdateHours   int    `json:"autoUpdateHours"` // 0 = off
	DNSEnhancedMode   string `json:"dnsEnhancedMode"` // fake-ip, redir-host
	DNSFallback       string `json:"dnsFallback"`
	DNSFakeIPFilter   string `json:"dnsFakeIpFilter"`
	DNSRespectRules   bool   `json:"dnsRespectRules"`
	IPCheckURL        string `json:"ipCheckUrl"`
	ServiceCheckURLs  string `json:"serviceCheckUrls"`
	ShowModeCard      bool   `json:"showModeCard"`
	ShowTrafficCard   bool   `json:"showTrafficCard"`
	ShowMemoryCard    bool   `json:"showMemoryCard"`
	ShowOverviewCard  bool   `json:"showOverviewCard"`
	DashOrder         string `json:"dashOrder"`
	AlertQuotaPercent int    `json:"alertQuotaPercent"` // warn at this used share
	AlertExpiryDays   int    `json:"alertExpiryDays"`   // warn this many days before expiry
	AutoTestMinutes   int    `json:"autoTestMinutes"`   // periodic group latency test, 0 = off
	IPInfoURL         string `json:"ipInfoUrl"`
	AutoUpdateChecks  bool   `json:"autoUpdateChecks"`
	UpdateChannel     string `json:"updateChannel"`

	// Tailscale runs a tsnet node in userspace inside the core, so a tailnet
	// can be reached while the app holds the system's only VPN slot.
	TailscaleEnable       bool   `json:"tailscaleEnable"`
	TailscaleAuthKey      string `json:"tailscaleAuthKey"`
	TailscaleHostname     string `json:"tailscaleHostname"`
	TailscaleControlURL   string `json:"tailscaleControlUrl"`
	TailscaleExitNode     string `json:"tailscaleExitNode"`
	TailscaleAcceptRoutes bool   `json:"tailscaleAcceptRoutes"`
	TailscaleUDP          bool   `json:"tailscaleUdp"`
	TailscaleEphemeral    bool   `json:"tailscaleEphemeral"`
	TailscaleTags         string `json:"tailscaleTags"`
	TailscaleRoute        bool   `json:"tailscaleRoute"`
}

func defaultSettings() Settings {
	port := 7890
	if v := os.Getenv("CLASH_GO_MIXED_PORT"); v != "" {
		if n := atoiSafe(v); n > 0 {
			port = n
		}
	}
	return Settings{
		MixedPort: port, Mode: "rule", LogLevel: "info", TestURL: "http://www.gstatic.com/generate_204",
		Appearance: "system", LogFilter: "info", DNSServers: "223.5.5.5, 1.1.1.1", Language: "en",
		TUNStack: "mixed", TUNAutoRoute: true, TUNMTU: 1500, NTPServer: "time.apple.com",
		Accent: "blue", DNSEnhancedMode: "fake-ip", IPCheckURL: "https://api.ipify.org",
		ServiceCheckURLs: "https://www.gstatic.com/generate_204, https://www.cloudflare.com/cdn-cgi/trace, https://github.com",
		ShowModeCard:     true, ShowTrafficCard: true, ShowMemoryCard: true, ShowOverviewCard: true,
		DashOrder: "mode,traffic,memory,overview", IPInfoURL: "http://ip-api.com/json", AutoUpdateChecks: true,
		TailscaleHostname: "clash-go", TailscaleUDP: true, TailscaleRoute: true,
	}
}

func (s Settings) options() engine.Options {
	return engine.Options{
		MixedPort: s.MixedPort, AllowLAN: s.AllowLAN, Mode: s.Mode, LogLevel: s.LogLevel, IPv6: s.IPv6, TUN: s.TUN, TestURL: s.TestURL,
		DNSEnable: s.DNSEnable, DNSServers: s.DNSServers,
		DNSEnhancedMode: s.DNSEnhancedMode, DNSFallback: s.DNSFallback, DNSFakeIPFilter: s.DNSFakeIPFilter, DNSRespectRules: s.DNSRespectRules,
		TUNStack: s.TUNStack, TUNAutoRoute: s.TUNAutoRoute, TUNMTU: s.TUNMTU, TUNStrictRoute: s.TUNStrictRoute,
		NTPEnable: s.NTPEnable, NTPServer: s.NTPServer, SnifferEnable: s.SnifferEnable,
		TailscaleEnable: s.TailscaleEnable, TailscaleAuthKey: s.TailscaleAuthKey, TailscaleHostname: s.TailscaleHostname,
		TailscaleControlURL: s.TailscaleControlURL, TailscaleExitNode: s.TailscaleExitNode,
		TailscaleAcceptRoutes: s.TailscaleAcceptRoutes, TailscaleUDP: s.TailscaleUDP,
		TailscaleEphemeral: s.TailscaleEphemeral, TailscaleTags: s.TailscaleTags, TailscaleRoute: s.TailscaleRoute,
	}
}

// TrafficPoint is one second of traffic.
type TrafficPoint struct {
	Up   int64
	Down int64
}

// TrafficState is the rolling traffic history shown by the dashboard chart.
type TrafficState struct {
	Up, Down           int64
	UpTotal, DownTotal int64
	History            []TrafficPoint
}

// LogItem is one log line the app keeps.
type LogItem struct {
	Type    string
	Payload string
	At      string
}

// App is the Clash client state, one per window.
type App struct {
	cx    *core.Scope
	eng   *engine.Engine
	store *profile.Store
	dir   string

	// lifecycle
	applied       bool
	applying      bool
	mu            sync.Mutex
	settingsMu    sync.RWMutex
	settingsSnap  Settings // plain copy safe to read off the graph goroutine
	usageMu       sync.Mutex
	usageDays     map[string]*DayUsage
	usageProfiles map[string]*ProfileUsage
	usageActive   string
	lastAutoTest  time.Time
	usagePrevUp   int64
	usagePrevDown int64
	cancel        context.CancelFunc
	restartCh     chan struct{}

	// signals
	tab              *core.Signal[int]
	requestsTab      *core.Signal[int]
	running          *core.Signal[bool]
	busy             *core.Signal[bool]
	activeID         *core.Signal[string]
	profiles         *core.Signal[[]profile.Profile]
	proxies          *core.Signal[map[string]clash.Proxy]
	cfg              *core.Signal[clash.Config]
	version          *core.Signal[string]
	traffic          *core.Signal[TrafficState]
	conns            *core.Signal[clash.ConnectionSnapshot]
	logs             *core.Signal[[]LogItem]
	logCh            chan LogItem
	errText          *core.Signal[string]
	settings         *core.Signal[Settings]
	group            *core.Signal[string]
	testing          *core.Signal[map[string]bool]
	rules            *core.Signal[[]clash.Rule]
	providers        *core.Signal[[]clash.ProviderInfo]
	adding           *core.Signal[bool]
	addURL           *core.Signal[string]
	editingID        *core.Signal[string]
	editingYAML      *core.Signal[string]
	notice           *core.Signal[string]
	lang             *core.Signal[string]
	sortByDelay      *core.Signal[bool]
	usage            *core.Signal[UsageState]
	addingFile       *core.Signal[bool]
	ruleProviders    *core.Signal[[]clash.RuleProviderInfo]
	memory           *core.Signal[MemoryState]
	dnsQueryName     *core.Signal[string]
	dnsQueryResult   *core.Signal[string]
	previewYAML      *core.Signal[string]
	previewOpen      *core.Signal[bool]
	outboundIP       *core.Signal[string]
	outboundBusy     *core.Signal[bool]
	aboutOpen        *core.Signal[bool]
	connDetailOpen   *core.Signal[bool]
	connSelected     *core.Signal[clash.Connection]
	serviceResults   *core.Signal[[]ServiceResult]
	serviceBusy      *core.Signal[bool]
	updateStatus     *core.Signal[string]
	updateBusy       *core.Signal[bool]
	overrideID       *core.Signal[string]
	overrideText     *core.Signal[string]
	connQuery        *core.Signal[string]
	connChain        *core.Signal[string]
	logQuery         *core.Signal[string]
	ruleQuery        *core.Signal[string]
	ruleType         *core.Signal[string]
	ipInfo           *core.Signal[string]
	ipInfoBusy       *core.Signal[bool]
	dnsQueryType     *core.Signal[string]
	rulesID          *core.Signal[string]
	rulesText        *core.Signal[string]
	renameID         *core.Signal[string]
	renameText       *core.Signal[string]
	selectedProfiles *core.Signal[[]string]
	pinned           *core.Persisted[[]string]
	favorites        *core.Persisted[[]string]
	editURLID        *core.Signal[string]
	editURLText      *core.Signal[string]
	editURLInterval  *core.Signal[string]
	connSort         *core.Signal[bool]
	usageSlot        float32
	nodeQuery        *core.Signal[string]
	nodeType         *core.Signal[string]
	usagePicked      *core.Signal[string]
	dashGroupSel     *core.Signal[string]
	shortcutsOpen    *core.Signal[bool]
	settingsCategory *core.Signal[string]
	settingsQuery    *core.Signal[string]
	tsState          *core.Signal[string]
	tsAuthURL        *core.Signal[string]
	tsMu             sync.Mutex
	tsLog            tailscaleLogState // the tsnet node as its log lines describe it
}

func newApp(cx *core.Scope) *App {
	dir := cx.ConfigDir()
	if override := os.Getenv("CLASH_GO_HOME"); override != "" {
		dir = override
	}
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "clash-go")
	}
	store, err := profile.NewStore(filepath.Join(dir, "profiles"))
	if err != nil {
		store = nil
	}
	a := &App{
		cx:               cx,
		eng:              engine.New(filepath.Join(dir, "core")),
		store:            store,
		dir:              dir,
		restartCh:        make(chan struct{}, 1),
		tab:              core.NewSignal(cx, 0),
		requestsTab:      core.NewSignal(cx, 0),
		running:          core.NewSignal(cx, false),
		busy:             core.NewSignal(cx, false),
		activeID:         core.NewSignal(cx, ""),
		profiles:         core.NewSignalFunc(cx, []profile.Profile(nil), nil),
		proxies:          core.NewSignalFunc(cx, map[string]clash.Proxy(nil), nil),
		cfg:              core.NewSignal(cx, clash.Config{}),
		version:          core.NewSignal(cx, ""),
		traffic:          core.NewSignalFunc(cx, TrafficState{}, nil),
		conns:            core.NewSignalFunc(cx, clash.ConnectionSnapshot{}, nil),
		logs:             core.NewSignalFunc(cx, []LogItem(nil), nil),
		errText:          core.NewSignal(cx, ""),
		settings:         core.NewSignal(cx, defaultSettings()),
		group:            core.NewSignal(cx, ""),
		testing:          core.NewSignalFunc(cx, map[string]bool(nil), nil),
		rules:            core.NewSignalFunc(cx, []clash.Rule(nil), nil),
		providers:        core.NewSignalFunc(cx, []clash.ProviderInfo(nil), nil),
		adding:           core.NewSignal(cx, false),
		addURL:           core.NewSignal(cx, ""),
		editingID:        core.NewSignal(cx, ""),
		editingYAML:      core.NewSignal(cx, ""),
		notice:           core.NewSignal(cx, ""),
		lang:             core.NewSignal(cx, "en"),
		sortByDelay:      core.NewSignal(cx, false),
		usage:            core.NewSignalFunc(cx, UsageState{}, nil),
		addingFile:       core.NewSignal(cx, false),
		ruleProviders:    core.NewSignalFunc(cx, []clash.RuleProviderInfo(nil), nil),
		memory:           core.NewSignalFunc(cx, MemoryState{}, nil),
		dnsQueryName:     core.NewSignal(cx, ""),
		dnsQueryResult:   core.NewSignal(cx, ""),
		previewYAML:      core.NewSignal(cx, ""),
		previewOpen:      core.NewSignal(cx, false),
		outboundIP:       core.NewSignal(cx, ""),
		outboundBusy:     core.NewSignal(cx, false),
		aboutOpen:        core.NewSignal(cx, false),
		connDetailOpen:   core.NewSignal(cx, false),
		connSelected:     core.NewSignalFunc(cx, clash.Connection{}, nil),
		serviceResults:   core.NewSignalFunc(cx, []ServiceResult(nil), nil),
		serviceBusy:      core.NewSignal(cx, false),
		updateStatus:     core.NewSignal(cx, ""),
		updateBusy:       core.NewSignal(cx, false),
		overrideID:       core.NewSignal(cx, ""),
		overrideText:     core.NewSignal(cx, ""),
		connQuery:        core.NewSignal(cx, ""),
		connChain:        core.NewSignal(cx, ""),
		logQuery:         core.NewSignal(cx, ""),
		ruleQuery:        core.NewSignal(cx, ""),
		ruleType:         core.NewSignal(cx, ""),
		ipInfo:           core.NewSignal(cx, ""),
		ipInfoBusy:       core.NewSignal(cx, false),
		dnsQueryType:     core.NewSignal(cx, "A"),
		rulesID:          core.NewSignal(cx, ""),
		rulesText:        core.NewSignal(cx, ""),
		renameID:         core.NewSignal(cx, ""),
		renameText:       core.NewSignal(cx, ""),
		selectedProfiles: core.NewSignalFunc(cx, []string(nil), nil),
		pinned:           core.NewPersisted(cx, "pinned_groups", []string(nil), core.PersistOptions{}),
		favorites:        core.NewPersisted(cx, "favorite_nodes", []string(nil), core.PersistOptions{}),
		editURLID:        core.NewSignal(cx, ""),
		editURLText:      core.NewSignal(cx, ""),
		editURLInterval:  core.NewSignal(cx, ""),
		connSort:         core.NewSignal(cx, false),
		nodeQuery:        core.NewSignal(cx, ""),
		nodeType:         core.NewSignal(cx, ""),
		usagePicked:      core.NewSignal(cx, ""),
		dashGroupSel:     core.NewSignal(cx, ""),
		logCh:            make(chan LogItem, 512),
		shortcutsOpen:    core.NewSignal(cx, false),
		settingsCategory: core.NewSignal(cx, ""),
		settingsQuery:    core.NewSignal(cx, ""),
		tsState:          core.NewSignal(cx, ""),
		tsAuthURL:        core.NewSignal(cx, ""),
	}
	if saved := readLogFile(dir); len(saved) > 0 {
		a.logs.Set(saved)
	}
	loadedSettings := a.loadSettings()
	a.settings.Set(loadedSettings)
	a.lang.Set(loadedSettings.Language)
	if tab := os.Getenv("CLASH_GO_TAB"); tab != "" {
		for i, name := range []string{"dashboard", "proxies", "profiles", "requests", "usage", "settings"} {
			if tab == name {
				a.tab.Set(i)
			}
		}
	}
	a.storeSettingsSnap(loadedSettings)
	a.loadUsage()
	a.cx.Cleanup(func() {
		a.mu.Lock()
		if a.cancel != nil {
			a.cancel()
			a.cancel = nil
		}
		a.mu.Unlock()
		a.eng.Shutdown()
	})
	return a
}

func (a *App) settingsPath() string { return filepath.Join(a.dir, "settings.json") }

func (a *App) loadSettings() Settings {
	s := defaultSettings()
	data, err := os.ReadFile(a.settingsPath())
	if err != nil {
		return s
	}
	base := s
	if json.Unmarshal(data, &s) == nil {
		// A settings file from before automatic checks existed defaults them on.
		var raw map[string]json.RawMessage
		if json.Unmarshal(data, &raw) == nil {
			if _, ok := raw["autoUpdateChecks"]; !ok {
				s.AutoUpdateChecks = true
			}
			// A settings file from before Tailscale existed takes its defaults.
			if _, ok := raw["tailscaleUdp"]; !ok {
				s.TailscaleUDP = true
			}
			if _, ok := raw["tailscaleRoute"]; !ok {
				s.TailscaleRoute = true
			}
		}
		if !s.ShowModeCard && !s.ShowTrafficCard && !s.ShowMemoryCard && !s.ShowOverviewCard {
			// A settings file from before these fields existed: show all cards.
			s.ShowModeCard, s.ShowTrafficCard, s.ShowMemoryCard, s.ShowOverviewCard = base.ShowModeCard, base.ShowTrafficCard, base.ShowMemoryCard, base.ShowOverviewCard
		}
		if s.Mode == "" {
			s.Mode = "rule"
		}
		if s.LogLevel == "" {
			s.LogLevel = "info"
		}
		if s.Appearance == "" {
			s.Appearance = "system"
		}
		if s.LogFilter == "" {
			s.LogFilter = "info"
		}
		if s.TestURL == "" {
			s.TestURL = "http://www.gstatic.com/generate_204"
		}
		if s.DNSServers == "" {
			s.DNSServers = "223.5.5.5, 1.1.1.1"
		}
		if s.Language == "" {
			s.Language = "en"
		}
		if s.TUNStack == "" {
			s.TUNStack = "mixed"
		}
		if s.TUNMTU <= 0 {
			s.TUNMTU = 1500
		}
		if s.NTPServer == "" {
			s.NTPServer = "time.apple.com"
		}
		if s.Accent == "" {
			s.Accent = "blue"
		}
		if s.DNSEnhancedMode == "" {
			s.DNSEnhancedMode = "fake-ip"
		}
		if s.IPCheckURL == "" {
			s.IPCheckURL = "https://api.ipify.org"
		}
		if s.DashOrder == "" {
			s.DashOrder = "mode,traffic,memory,overview"
		}
		if s.AlertQuotaPercent <= 0 {
			s.AlertQuotaPercent = 80
		}
		if s.AlertExpiryDays <= 0 {
			s.AlertExpiryDays = 3
		}
		if s.IPInfoURL == "" {
			s.IPInfoURL = "http://ip-api.com/json"
		}
		if s.ServiceCheckURLs == "" {
			s.ServiceCheckURLs = defaultSettings().ServiceCheckURLs
		}
		if s.TailscaleHostname == "" {
			s.TailscaleHostname = "clash-go"
		}
	}
	return s
}

func (a *App) saveSettings(s Settings) {
	_ = os.MkdirAll(a.dir, 0o700)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(a.settingsPath(), data, 0o600)
}

// refreshProfiles reloads the profile list from disk.
func (a *App) refreshProfiles() {
	if a.store == nil {
		return
	}
	idx, err := a.store.List()
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.profiles.Set(idx.Profiles)
	a.activeID.Set(idx.Active)
}

// boot loads profiles, applies the active one, and starts the watchers.
func (a *App) boot() {
	a.refreshProfiles()
	a.applyActive()
	a.startWatchers()
}

// applyActive applies the active profile (or the built-in default) to the core.
// activeProfileYAML returns the active profile's YAML with its override merged
// over it, plus the profile id ("" for the built-in default).
func (a *App) activeProfileYAML() ([]byte, string, error) {
	if a.store == nil {
		return nil, "", errors.New("profile store unavailable")
	}
	yamlBytes, id, err := a.store.ActiveYAML()
	if err != nil {
		return nil, id, err
	}
	if id != "" {
		if p, ok, err := a.store.Get(id); err == nil && ok && strings.TrimSpace(p.Override) != "" {
			merged, mergeErr := engine.MergeOverride(yamlBytes, []byte(p.Override))
			if mergeErr != nil {
				return nil, id, mergeErr
			}
			yamlBytes = merged
		}
	}
	return yamlBytes, id, nil
}

func (a *App) applyActive() {
	a.busy.Set(true)
	opts := a.settings.Get().options()
	go func() {
		var yamlBytes []byte
		var id string
		var err error
		yamlBytes, id, err = a.activeProfileYAML()
		if err != nil {
			yamlBytes, id = []byte(profile.DefaultYAML()), ""
			err = nil
		}
		if err == nil {
			err = a.eng.Apply(yamlBytes, id, opts)
		}
		a.cx.Post(func() {
			a.busy.Set(false)
			a.resetTailscaleStatus()
			if err != nil {
				a.errText.Set(err.Error())
				a.running.Set(false)
				return
			}
			a.applied = true
			a.setUsageActive(id)
			a.errText.Set("")
			a.running.Set(true)
		})
	}()
}

// pushRestart tells the watcher loop to reconnect after a config apply.
func (a *App) pushRestart() {
	select {
	case a.restartCh <- struct{}{}:
	default:
	}
}

// startWatchers runs the streaming and polling loops in the background.
func (a *App) startWatchers() {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	go a.statsLoop(ctx)
	go a.logWriter(ctx)
	go a.logsLoop(ctx)
	go a.pollLoop(ctx)
	go a.autoUpdateLoop(ctx)
	go a.autoTestLoop(ctx)
}

func (a *App) storeSettingsSnap(s Settings) {
	a.settingsMu.Lock()
	a.settingsSnap = s
	a.settingsMu.Unlock()
}

// settingsCopy is a plain copy of the settings safe to read from background
// goroutines; the reactive signal itself belongs to the graph's goroutine.
func (a *App) settingsCopy() Settings {
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.settingsSnap
}

func (a *App) currentLogLevel() string {
	lv := a.settingsCopy().LogFilter
	if lv == "" {
		return "info"
	}
	return lv
}

// applyStats folds one engine reading into the traffic and memory histories,
// keeping the last 60 samples of each and returning the new states.
func applyStats(t TrafficState, m MemoryState, st engine.Stats) (TrafficState, MemoryState) {
	t.Up, t.Down = st.Up, st.Down
	t.UpTotal, t.DownTotal = st.UpTotal, st.DownTotal
	t.History = append(append([]TrafficPoint(nil), t.History...), TrafficPoint{Up: st.Up, Down: st.Down})
	if len(t.History) > 60 {
		t.History = t.History[len(t.History)-60:]
	}
	m.InUse = st.Memory
	m.History = append(append([]uint64(nil), m.History...), st.Memory)
	if len(m.History) > 60 {
		m.History = m.History[len(m.History)-60:]
	}
	return t, m
}

// statsLoop samples the core's traffic and memory counters once a second
// straight from the engine, so the charts keep their continuity across a
// config apply (which restarts the controller HTTP server).
func (a *App) statsLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		st := a.eng.SampleStats()
		a.recordUsage(st.UpTotal, st.DownTotal)
		a.cx.Post(func() {
			t, m := applyStats(a.traffic.Get(), a.memory.Get(), st)
			a.traffic.Set(t)
			a.memory.Set(m)
		})
	}
}

// logsLoop follows the core's log stream. It subscribes to the engine's log
// source directly so a config apply, which restarts the controller server,
// does not drop lines.
func (a *App) logsLoop(ctx context.Context) {
	for ctx.Err() == nil {
		a.eng.WatchLogs(ctx, func(level, payload string) {
			a.noteTailscaleLog(payload)
			item := LogItem{Type: level, Payload: payload, At: time.Now().Format("15:04:05")}
			select {
			case a.logCh <- item:
			default:
			}
			a.cx.Post(func() {
				items := append([]LogItem(nil), a.logs.Get()...)
				items = append(items, item)
				if len(items) > 500 {
					items = items[len(items)-500:]
				}
				a.logs.Set(items)
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (a *App) pollLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	pollCount := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		pollCount++
		client := a.eng.Client()
		snap, err := client.Connections(ctx)
		if err == nil {
			a.cx.Post(func() { a.conns.Set(snap) })
		}
		if pollCount%2 == 0 {
			if proxies, err := client.Proxies(ctx); err == nil {
				a.cx.Post(func() { a.proxies.Set(proxies) })
			}
			if cfg, err := client.Configs(ctx); err == nil {
				a.cx.Post(func() { a.cfg.Set(cfg) })
			}
		}
		if pollCount == 1 || pollCount%10 == 0 {
			if v, err := client.Version(ctx); err == nil {
				a.cx.Post(func() { a.version.Set(v) })
			}
		}
	}
}

// ---- actions ----

func (a *App) setMode(mode string) {
	s := a.settings.Get()
	s.Mode = mode
	a.settings.Set(s)
	a.saveSettings(s)
	go func() {
		err := a.eng.Client().PatchConfig(context.Background(), map[string]any{"mode": mode})
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			if cfg, err := a.eng.Client().Configs(context.Background()); err == nil {
				a.cfg.Set(cfg)
			}
		})
	}()
}

func (a *App) toggleRunning() {
	if a.running.Get() {
		go func() {
			err := a.eng.Stop()
			a.cx.Post(func() {
				if err != nil {
					a.errText.Set(err.Error())
					return
				}
				a.running.Set(false)
				a.errText.Set("")
			})
		}()
		return
	}
	a.busy.Set(true)
	opts := a.settings.Get().options()
	go func() {
		var err error
		if a.applied {
			err = a.eng.Start(opts)
		} else {
			yamlBytes, id := []byte(profile.DefaultYAML()), ""
			if a.store != nil {
				if b, i, e := a.activeProfileYAML(); e == nil {
					yamlBytes, id = b, i
				}
			}
			err = a.eng.Apply(yamlBytes, id, opts)
		}
		a.cx.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.applied = true
			a.running.Set(true)
			a.errText.Set("")
		})
	}()
}

func (a *App) selectProxy(group, name string) {
	go func() {
		err := a.eng.Client().Select(context.Background(), group, name)
		if err != nil {
			a.cx.Post(func() { a.errText.Set(err.Error()) })
			return
		}
		if proxies, err := a.eng.Client().Proxies(context.Background()); err == nil {
			a.cx.Post(func() {
				a.proxies.Set(proxies)
				a.errText.Set("")
			})
		}
	}()
}

// testGroup tests every member of group and updates their delays.
func (a *App) testGroup(group string) {
	proxies := a.proxies.Get()
	g, ok := proxies[group]
	if !ok {
		return
	}
	opts := a.settings.Get().options()
	names := append([]string(nil), g.All...)
	if len(names) == 0 {
		names = []string{group}
	}
	a.mu.Lock()
	if a.testing.Get() == nil {
		a.testing.Set(map[string]bool{})
	}
	a.mu.Unlock()
	for _, n := range names {
		a.setTesting(n, true)
	}
	go func() {
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for _, n := range names {
			wg.Add(1)
			sem <- struct{}{}
			go func(name string) {
				defer wg.Done()
				defer func() { <-sem }()
				_, _ = a.eng.Client().Delay(context.Background(), name, opts.TestURLOr(""), 5*time.Second)
				a.setTesting(name, false)
			}(n)
		}
		wg.Wait()
		if updated, err := a.eng.Client().Proxies(context.Background()); err == nil {
			a.cx.Post(func() { a.proxies.Set(updated) })
		}
	}()
}

func (a *App) setTesting(name string, on bool) {
	a.cx.Post(func() {
		m := map[string]bool{}
		for k, v := range a.testing.Get() {
			m[k] = v
		}
		if on {
			m[name] = true
		} else {
			delete(m, name)
		}
		a.testing.Set(m)
	})
}

// activateProfile makes id the active profile and applies it.
func (a *App) activateProfile(id string) {
	if a.store == nil {
		return
	}
	if err := a.store.SetActive(id); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.activeID.Set(id)
	a.refreshProfiles()
	a.applyActive()
}

func (a *App) addProfileFromURL() {
	u := strings.TrimSpace(a.addURL.Get())
	if u == "" {
		return
	}
	a.busy.Set(true)
	go func() {
		data, name, meta, err := profile.Fetch(context.Background(), u)
		if err == nil && name == "" {
			name = hostOf(u)
		}
		if err == nil {
			_, err = a.store.Add(profile.Profile{Name: name, Kind: profile.KindURL, URL: u,
				UserInfo: meta.UserInfo, UpdateInterval: meta.UpdateInterval, HomeURL: meta.HomeURL}, data)
		}
		a.cx.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.adding.Set(false)
			a.addURL.Set("")
			a.refreshProfiles()
		})
	}()
}

func (a *App) addCustomProfile() {
	if a.store == nil {
		return
	}
	idx, _ := a.store.List()
	name := fmt.Sprintf("Config %d", len(idx.Profiles)+1)
	if _, err := a.store.Add(profile.Profile{Name: name, Kind: profile.KindCustom}, []byte(profile.DefaultYAML())); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.refreshProfiles()
}

func (a *App) updateProfile(p profile.Profile) {
	if a.store == nil {
		return
	}
	if p.Kind != profile.KindURL || p.URL == "" {
		return
	}
	a.busy.Set(true)
	go func() {
		data, _, meta, err := profile.Fetch(context.Background(), p.URL)
		if err == nil {
			if meta.UserInfo != nil {
				p.UserInfo = meta.UserInfo
			}
			if meta.UpdateInterval > 0 {
				p.UpdateInterval = meta.UpdateInterval
			}
			if meta.HomeURL != "" {
				p.HomeURL = meta.HomeURL
			}
			_, err = a.store.Update(p, data)
		}
		a.cx.Post(func() {
			a.busy.Set(false)
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.refreshProfiles()
			if a.activeID.Get() == p.ID {
				a.applyActive()
			}
		})
	}()
}

func (a *App) deleteProfile(id string) {
	if a.store == nil {
		return
	}
	if err := a.store.Remove(id); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.refreshProfiles()
	if a.activeID.Get() == id || a.activeID.Get() == "" {
		a.applyActive()
	}
}

func (a *App) updateSettings(fn func(*Settings)) {
	s := a.settings.Get()
	fn(&s)
	a.settings.Set(s)
	a.storeSettingsSnap(s)
	a.saveSettings(s)
}

// applySettings sends the current settings to the engine by re-applying the
// active profile.
func (a *App) applySettings() {
	a.updateSettings(func(*Settings) {})
	a.applyActive()
}

func (a *App) clearLogs() { a.logs.Set(nil) }

// proxyGroups returns the proxy group names in their configured order:
// GLOBAL's member list carries the profile's order; without it they sort by
// name. GLOBAL itself is left out of the tabs.
func proxyGroups(proxies map[string]clash.Proxy) []string {
	isGroup := func(p clash.Proxy) bool {
		if len(p.All) == 0 {
			return false
		}
		switch p.Type {
		case "Selector", "URLTest", "Fallback", "LoadBalance", "Relay":
			return true
		}
		return false
	}
	seen := map[string]bool{}
	var order []string
	add := func(name string) {
		if name == "GLOBAL" || seen[name] {
			return
		}
		if p, ok := proxies[name]; ok && isGroup(p) {
			seen[name] = true
			order = append(order, name)
		}
	}
	if g, ok := proxies["GLOBAL"]; ok {
		for _, name := range g.All {
			add(name)
		}
	}
	rest := make([]string, 0)
	for name, p := range proxies {
		if name != "GLOBAL" && !seen[name] && isGroup(p) {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	return append(order, rest...)
}

func hostOf(raw string) string {
	u := raw
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	if u == "" {
		return "Subscription"
	}
	return u
}

// ---- editor ----

// openEditor loads a profile's YAML into the editor.
func (a *App) openEditor(id string) {
	if a.store == nil {
		return
	}
	data, err := a.store.YAML(id)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.editingYAML.Set(string(data))
	a.editingID.Set(id)
}

func (a *App) closeEditor() {
	a.editingID.Set("")
	a.editingYAML.Set("")
}

// saveEditor writes the editor's YAML back to the profile and re-applies it
// when it is the active one.
func (a *App) saveEditor() {
	id := a.editingID.Get()
	if id == "" || a.store == nil {
		return
	}
	idx, err := a.store.List()
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	var target profile.Profile
	found := false
	for _, p := range idx.Profiles {
		if p.ID == id {
			target, found = p, true
			break
		}
	}
	if !found {
		a.closeEditor()
		return
	}
	if _, err := a.store.Update(target, []byte(a.editingYAML.Get())); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.closeEditor()
	a.refreshProfiles()
	if a.activeID.Get() == id {
		a.applyActive()
	}
}

// ---- backup / restore ----

// exportBackup writes profiles and settings to a file the user chooses.
func (a *App) exportBackup() {
	if a.store == nil {
		a.errText.Set("profile store unavailable")
		return
	}
	settingsJSON, err := json.Marshal(a.settings.Get())
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	data, err := backup.Export(a.store, settingsJSON)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.cx.SaveFile(core.SaveOptions{
		Name: "clash-go-backup.json",
		MIME: "application/json",
		Data: data,
	}, func(saved bool, path string, err error) {
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			if saved {
				a.errText.Set("")
				a.notice.Set(a.t("Backup saved"))
			}
		})
	})
}

// importBackup reads a backup file the user picks and restores it.
func (a *App) importBackup() {
	if a.store == nil {
		a.errText.Set("profile store unavailable")
		return
	}
	a.cx.PickFiles(core.PickFilesOptions{
		Types: []string{"application/json"},
		Title: "Restore backup",
	}, func(files []core.File, err error) {
		if err != nil {
			a.cx.Post(func() { a.errText.Set(err.Error()) })
			return
		}
		if len(files) == 0 {
			return
		}
		rc, err := files[0].Open()
		if err != nil {
			a.cx.Post(func() { a.errText.Set(err.Error()) })
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, 32<<20))
		_ = rc.Close()
		if readErr != nil {
			a.cx.Post(func() { a.errText.Set(readErr.Error()) })
			return
		}
		settingsJSON, _, importErr := backup.Import(data, a.store)
		a.cx.Post(func() {
			if importErr != nil {
				a.errText.Set(importErr.Error())
				return
			}
			if len(settingsJSON) > 0 {
				var st Settings
				if json.Unmarshal(settingsJSON, &st) == nil {
					st = a.normalizeSettings(st)
					a.settings.Set(st)
					a.storeSettingsSnap(st)
					a.saveSettings(st)
					a.applyAppearance()
				}
			}
			a.errText.Set("")
			a.notice.Set(a.t("Backup restored"))
			a.refreshProfiles()
			a.applyActive()
		})
	})
}

// normalizeSettings fills the defaults for fields a stored JSON left empty.
func (a *App) normalizeSettings(s Settings) Settings {
	def := defaultSettings()
	if s.Mode == "" {
		s.Mode = def.Mode
	}
	if s.LogLevel == "" {
		s.LogLevel = def.LogLevel
	}
	if s.TestURL == "" {
		s.TestURL = def.TestURL
	}
	if s.Appearance == "" {
		s.Appearance = def.Appearance
	}
	if s.LogFilter == "" {
		s.LogFilter = def.LogFilter
	}
	if s.MixedPort <= 0 {
		s.MixedPort = def.MixedPort
	}
	if s.DNSServers == "" {
		s.DNSServers = def.DNSServers
	}
	if s.Language == "" {
		s.Language = def.Language
	}
	if s.TUNStack == "" {
		s.TUNStack = def.TUNStack
	}
	if s.TUNMTU <= 0 {
		s.TUNMTU = def.TUNMTU
	}
	if s.NTPServer == "" {
		s.NTPServer = def.NTPServer
	}
	if s.Accent == "" {
		s.Accent = def.Accent
	}
	if s.DNSEnhancedMode == "" {
		s.DNSEnhancedMode = def.DNSEnhancedMode
	}
	if s.IPCheckURL == "" {
		s.IPCheckURL = def.IPCheckURL
	}
	if s.DashOrder == "" {
		s.DashOrder = def.DashOrder
	}
	if s.AlertQuotaPercent <= 0 {
		s.AlertQuotaPercent = def.AlertQuotaPercent
	}
	if s.AlertExpiryDays <= 0 {
		s.AlertExpiryDays = def.AlertExpiryDays
	}
	if s.IPInfoURL == "" {
		s.IPInfoURL = def.IPInfoURL
	}
	if s.ServiceCheckURLs == "" {
		s.ServiceCheckURLs = def.ServiceCheckURLs
	}
	return s
}

// ---- maintenance ----

// flushDNS clears the core's DNS cache.
func (a *App) flushDNS() {
	go func() {
		err := a.eng.Client().FlushDNS(context.Background())
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("DNS cache flushed"))
		})
	}()
}

// flushFakeIP clears the core's fake-IP pool.
func (a *App) flushFakeIP() {
	go func() {
		err := a.eng.Client().FlushFakeIP(context.Background())
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("Fake-IP pool flushed"))
		})
	}()
}

// restartCore re-applies the active profile.
func (a *App) restartCore() {
	a.applyActive()
}

// testNode measures one node's delay.
func (a *App) testNode(name string) {
	if a.testing.Get()[name] {
		return
	}
	opts := a.settings.Get().options()
	a.setTesting(name, true)
	go func() {
		_, _ = a.eng.Client().Delay(context.Background(), name, opts.TestURLOr(""), 5*time.Second)
		a.setTesting(name, false)
		if updated, err := a.eng.Client().Proxies(context.Background()); err == nil {
			a.cx.Post(func() { a.proxies.Set(updated) })
		}
	}()
}

// addProfileFromFile lets the user pick a YAML file and adds it as a profile.
func (a *App) addProfileFromFile() {
	if a.store == nil {
		return
	}
	a.cx.PickFiles(core.PickFilesOptions{
		Types: []string{"text/yaml", "application/x-yaml", "text/plain", "application/octet-stream"},
		Title: "Import profile",
	}, func(files []core.File, err error) {
		if err != nil {
			a.cx.Post(func() { a.errText.Set(err.Error()) })
			return
		}
		if len(files) == 0 {
			return
		}
		f := files[0]
		rc, err := f.Open()
		if err != nil {
			a.cx.Post(func() { a.errText.Set(err.Error()) })
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, 8<<20))
		_ = rc.Close()
		if readErr != nil {
			a.cx.Post(func() { a.errText.Set(readErr.Error()) })
			return
		}
		name := f.Name
		for _, suffix := range []string{".yaml", ".yml"} {
			if len(name) > len(suffix) && strings.EqualFold(name[len(name)-len(suffix):], suffix) {
				name = name[:len(name)-len(suffix)]
				break
			}
		}
		if name == "" {
			name = "Imported"
		}
		_, addErr := a.store.Add(profile.Profile{Name: name, Kind: profile.KindFile}, data)
		a.cx.Post(func() {
			if addErr != nil {
				a.errText.Set(addErr.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("Profile imported"))
			a.refreshProfiles()
		})
	})
}

// ---- memory ----

// MemoryState is the rolling memory reading history.
type MemoryState struct {
	InUse   uint64
	History []uint64
}

// ---- rule providers ----

// refreshRuleProviders fetches the rule providers.
func (a *App) refreshRuleProviders() {
	go func() {
		providers, err := a.eng.Client().RuleProviders(context.Background())
		if err != nil {
			return
		}
		items := make([]clash.RuleProviderInfo, 0, len(providers))
		for _, p := range providers {
			items = append(items, p)
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		a.cx.Post(func() { a.ruleProviders.Set(items) })
	}()
}

// updateRuleProvider refreshes one rule provider, then re-lists them.
func (a *App) updateRuleProvider(name string) {
	go func() {
		err := a.eng.Client().UpdateRuleProvider(context.Background(), name)
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("Rule provider updated"))
			a.refreshRuleProviders()
		})
	}()
}

// ---- dns query ----

// queryDNS asks the core's resolver for the name typed in the DNS query field.
func (a *App) queryDNS() {
	name := strings.TrimSpace(a.dnsQueryName.Get())
	if name == "" {
		return
	}
	qtype := a.dnsQueryType.Get()
	if qtype == "" {
		qtype = "A"
	}
	a.dnsQueryResult.Set("…")
	go func() {
		answers, err := a.eng.Client().DNSQuery(context.Background(), name, qtype)
		a.cx.Post(func() {
			if err != nil {
				a.dnsQueryResult.Set(err.Error())
				return
			}
			if len(answers) == 0 {
				a.dnsQueryResult.Set(a.t("No records"))
				return
			}
			a.dnsQueryResult.Set(strings.Join(answers, "\n"))
		})
	}()
}

// ---- launch at login ----

// syncLaunchAtLogin reads the platform's launch-at-login state.
func (a *App) syncLaunchAtLogin() {
	a.cx.LaunchAtLogin(func(on bool) {
		a.cx.Post(func() {
			if a.settings.Get().LaunchAtLogin != on {
				a.updateSettings(func(st *Settings) { st.LaunchAtLogin = on })
			}
		})
	})
}

// setLaunchAtLogin toggles starting the app at login.
func (a *App) setLaunchAtLogin(on bool) {
	a.updateSettings(func(st *Settings) { st.LaunchAtLogin = on })
	a.cx.SetLaunchAtLogin(on)
}

// ---- auto update ----

// profilesDueForUpdate returns the URL profiles whose last update is at least
// their interval old. A profile's own UpdateInterval (from its
// profile-update-interval header) wins over fallback; an effective interval of
// zero or less leaves the profile alone.
func profilesDueForUpdate(profiles []profile.Profile, fallback time.Duration, now time.Time) []profile.Profile {
	var due []profile.Profile
	for _, p := range profiles {
		if p.Kind != profile.KindURL || p.URL == "" {
			continue
		}
		interval := fallback
		if p.UpdateInterval > 0 {
			interval = time.Duration(p.UpdateInterval) * time.Hour
		}
		if interval <= 0 {
			continue
		}
		if now.Sub(p.UpdatedAt) >= interval {
			due = append(due, p)
		}
	}
	return due
}

// autoUpdateLoop checks periodically whether any subscription is due, and
// updates them.
func (a *App) autoUpdateLoop(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		a.cx.Post(func() {
			hours := a.settings.Get().AutoUpdateHours
			fallback := time.Duration(0)
			if hours > 0 {
				fallback = time.Duration(hours) * time.Hour
			}
			due := profilesDueForUpdate(a.profiles.Get(), fallback, time.Now())
			for _, p := range due {
				a.updateProfile(p)
			}
		})
	}
}

// ---- config preview ----

// previewConfig builds the merged YAML the core would run with the active
// profile, with the controller secret masked.
func (a *App) previewConfig() {
	var yamlBytes []byte
	if b, _, err := a.activeProfileYAML(); err == nil {
		yamlBytes = b
	}
	if len(yamlBytes) == 0 {
		yamlBytes = []byte(profile.DefaultYAML())
	}
	merged, err := engine.MergeConfig(yamlBytes, a.settings.Get().options(), a.eng.ControllerAddr(), "***")
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.previewYAML.Set(string(merged))
	a.previewOpen.Set(true)
}

// ---- outbound IP ----

// checkOutboundIP fetches the IP check URL through the local mixed port, so it
// reports the address the core's rules actually send traffic out with.
func (a *App) checkOutboundIP() {
	if a.outboundBusy.Get() {
		return
	}
	checkURL := strings.TrimSpace(a.settings.Get().IPCheckURL)
	if checkURL == "" {
		checkURL = "https://api.ipify.org"
	}
	proxyURL, err := url.Parse("http://127.0.0.1:" + itoa(a.settings.Get().MixedPort))
	if err != nil {
		a.outboundIP.Set(err.Error())
		return
	}
	a.outboundBusy.Set(true)
	a.outboundIP.Set("…")
	go func() {
		tr := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
		client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
		req, err := http.NewRequest(http.MethodGet, checkURL, nil)
		var body string
		if err == nil {
			var resp *http.Response
			resp, err = client.Do(req)
			if err == nil {
				data, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
				_ = resp.Body.Close()
				body = strings.TrimSpace(string(data))
				if resp.StatusCode/100 != 2 {
					err = fmt.Errorf("HTTP %s", resp.Status)
				}
			}
		}
		a.cx.Post(func() {
			a.outboundBusy.Set(false)
			if err != nil {
				a.outboundIP.Set(err.Error())
				return
			}
			a.outboundIP.Set(body)
		})
	}()
}

// ---- about ----

// aboutInfo lists the strings the About dialog shows.
func (a *App) aboutInfo() []string {
	app := core.App()
	name := app.Name
	if name == "" {
		name = "clash-go"
	}
	version := app.Version
	if version == "" {
		version = "0.1.0"
	}
	out := []string{
		"clash-go " + version,
		a.t("An NSGo rewrite of the FlClash client."),
		a.t("Core: mihomo ") + a.version.Get(),
	}
	return out
}

// ---- connection detail ----

// openConnectionDetail shows one connection's full metadata in a dialog.
func (a *App) openConnectionDetail(c clash.Connection) {
	a.connSelected.Set(c)
	a.connDetailOpen.Set(true)
}

// ---- provider health check ----

// healthCheckProvider asks the core to health-check a proxy provider's nodes,
// then refreshes the proxies and providers lists.
func (a *App) healthCheckProvider(name string) {
	go func() {
		err := a.eng.Client().HealthCheckProvider(context.Background(), name)
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("Health check started"))
		})
		if proxies, err := a.eng.Client().Proxies(context.Background()); err == nil {
			a.cx.Post(func() { a.proxies.Set(proxies) })
		}
	}()
}

// ---- service availability check ----

// ServiceResult is one URL's reachability through the core.
type ServiceResult struct {
	URL     string
	OK      bool
	Status  string
	Latency time.Duration
	Err     string
}

// ServiceURLs splits the settings' comma/newline separated check URLs.
func ServiceURLs(raw string) []string {
	out := []string{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// checkServices probes every service check URL through the mixed port and
// records whether each answers and how fast.
func (a *App) checkServices() {
	if a.serviceBusy.Get() {
		return
	}
	urls := ServiceURLs(a.settings.Get().ServiceCheckURLs)
	if len(urls) == 0 {
		return
	}
	proxyURL, err := url.Parse("http://127.0.0.1:" + itoa(a.settings.Get().MixedPort))
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.serviceBusy.Set(true)
	results := make([]ServiceResult, len(urls))
	for i, u := range urls {
		results[i] = ServiceResult{URL: u, Status: a.t("pending")}
	}
	a.serviceResults.Set(results)
	go func() {
		sem := make(chan struct{}, 4)
		done := make(chan struct{}, len(urls))
		for i, u := range urls {
			go func(i int, raw string) {
				sem <- struct{}{}
				defer func() { <-sem }()
				tr := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
				client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
				start := time.Now()
				res := ServiceResult{URL: raw}
				resp, err := client.Get(raw)
				if err == nil {
					res.OK = resp.StatusCode/100 == 2 || resp.StatusCode/100 == 3
					res.Status = resp.Status
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
					_ = resp.Body.Close()
				} else {
					res.Err = err.Error()
					res.Status = err.Error()
				}
				res.Latency = time.Since(start)
				results[i] = res
				done <- struct{}{}
			}(i, u)
		}
		for range urls {
			<-done
		}
		a.cx.Post(func() {
			a.serviceBusy.Set(false)
			a.serviceResults.Set(results)
		})
	}()
}

// moveProfile shifts a profile up or down in the list.
func (a *App) moveProfile(id string, delta int) {
	if a.store == nil {
		return
	}
	if err := a.store.Move(id, delta); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.refreshProfiles()
}

// ---- app updates ----

// checkForUpdates asks the platform's updater whether a newer release exists.
func (a *App) checkForUpdates() {
	if a.updateBusy.Get() {
		return
	}
	a.updateBusy.Set(true)
	a.updateStatus.Set("…")
	updater.Find(a.cx, false, func(u updater.Update) {
		a.updateBusy.Set(false)
		switch {
		case u.Err != nil:
			a.updateStatus.Set(u.Err.Error())
		case u.Found():
			a.updateStatus.Set(a.t("Update available: v") + u.Version)
		case u.Restart:
			a.updateStatus.Set(a.t("Restart to update"))
		default:
			a.updateStatus.Set(a.t("Up to date"))
		}
	})
}

// ---- per-profile override ----

// openOverride loads a profile's override YAML into the override editor.
func (a *App) openOverride(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	a.overrideText.Set(p.Override)
	a.overrideID.Set(id)
}

func (a *App) closeOverride() {
	a.overrideID.Set("")
	a.overrideText.Set("")
}

// saveOverride writes the override YAML back to the profile; when it is the
// active profile the core is re-applied with it merged in.
func (a *App) saveOverride() {
	id := a.overrideID.Get()
	if id == "" || a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		a.closeOverride()
		return
	}
	override := a.overrideText.Get()
	if strings.TrimSpace(override) != "" {
		if _, err := engine.MergeOverride([]byte(profile.DefaultYAML()), []byte(override)); err != nil {
			a.errText.Set(err.Error())
			return
		}
	}
	p.Override = override
	if _, err := a.store.Update(p, nil); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.closeOverride()
	a.errText.Set("")
	a.notice.Set(a.t("Override saved"))
	a.refreshProfiles()
	if a.activeID.Get() == id {
		a.applyActive()
	}
}

// ---- IP info ----

// checkIPInfo fetches an IP information JSON through the mixed port and shows
// the interesting fields as "label: value" lines.
func (a *App) checkIPInfo() {
	if a.ipInfoBusy.Get() {
		return
	}
	urlStr := strings.TrimSpace(a.settings.Get().IPInfoURL)
	if urlStr == "" {
		urlStr = "http://ip-api.com/json"
	}
	proxyURL, err := url.Parse("http://127.0.0.1:" + itoa(a.settings.Get().MixedPort))
	if err != nil {
		a.ipInfo.Set(err.Error())
		return
	}
	a.ipInfoBusy.Set(true)
	a.ipInfo.Set("…")
	go func() {
		tr := &http.Transport{Proxy: http.ProxyURL(proxyURL)}
		client := &http.Client{Transport: tr, Timeout: 8 * time.Second}
		resp, err := client.Get(urlStr)
		var out string
		if err == nil {
			var data map[string]any
			decErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&data)
			_ = resp.Body.Close()
			if decErr != nil {
				err = decErr
			} else {
				lines := make([]string, 0, 8)
				for _, key := range []string{"query", "country", "regionName", "city", "isp", "org", "as", "timezone"} {
					if v, ok := data[key]; ok && v != nil {
						if s := strings.TrimSpace(fmt.Sprint(v)); s != "" && s != "<nil>" {
							lines = append(lines, key+": "+s)
						}
					}
				}
				if len(lines) == 0 {
					err = errors.New(a.t("No IP information in the answer"))
				} else {
					out = strings.Join(lines, "\n")
				}
			}
		}
		a.cx.Post(func() {
			a.ipInfoBusy.Set(false)
			if err != nil {
				a.ipInfo.Set(err.Error())
				return
			}
			a.ipInfo.Set(out)
		})
	}()
}

// ---- test all groups ----

// testAllGroups measures every node of every proxy group once.
func (a *App) testAllGroups() {
	seen := map[string]bool{}
	for _, g := range proxyGroups(a.proxies.Get()) {
		grp := a.proxies.Get()[g]
		for _, n := range grp.All {
			if seen[n] {
				continue
			}
			seen[n] = true
			a.testNode(n)
		}
	}
}

// ---- updater preferences ----

// applyUpdaterPreferences pushes the stored automatic-check and channel
// choices to the platform updater.
func (a *App) applyUpdaterPreferences() {
	st := a.settings.Get()
	updater.SetAutomaticChecks(a.cx, st.AutoUpdateChecks)
	updater.SetChannel(a.cx, st.UpdateChannel)
}

// ---- profile bulk update & relative time ----

// updateAllProfiles refreshes every URL subscription.
func (a *App) updateAllProfiles() {
	for _, p := range a.profiles.Get() {
		if p.Kind == profile.KindURL && p.URL != "" {
			a.updateProfile(p)
		}
	}
}

// relTimeAgo renders a timestamp as a short relative age.
func (a *App) relTimeAgo(t time.Time) string {
	if t.IsZero() {
		return a.t("never")
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return a.t("just now")
	case d < time.Hour:
		return itoa(int(d.Minutes())) + a.t("m ago")
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + a.t("h ago")
	default:
		return itoa(int(d.Hours()/24)) + a.t("d ago")
	}
}

// ---- logs copy ----

// copyLogs puts the logs currently shown on the clipboard, one per line.
func (a *App) copyLogs() {
	lines := a.filteredLogs()
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, l.Type+": "+l.Payload)
	}
	a.cx.SetClipboard(strings.Join(parts, "\n"))
	a.notice.Set(a.t("Logs copied"))
}

// ---- rules editor ----

// openRules loads a profile's effective rules into the rules editor.
func (a *App) openRules(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	yamlBytes, err := a.store.YAML(id)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	rules, err := engine.RulesOf(yamlBytes, []byte(p.Override))
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.rulesText.Set(strings.Join(rules, "\n"))
	a.rulesID.Set(id)
}

func (a *App) closeRules() {
	a.rulesID.Set("")
	a.rulesText.Set("")
}

// saveRules writes the edited rules into the profile's override YAML and
// re-applies the core when it is the active profile.
func (a *App) saveRules() {
	id := a.rulesID.Get()
	if id == "" || a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		a.closeRules()
		return
	}
	rules := engine.SplitRuleLines(a.rulesText.Get())
	override, err := engine.SetOverrideRules([]byte(p.Override), rules)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	p.Override = string(override)
	if _, err := a.store.Update(p, nil); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.closeRules()
	a.errText.Set("")
	a.notice.Set(a.t("Rules saved"))
	a.refreshProfiles()
	if a.activeID.Get() == id {
		a.applyActive()
	}
}

// ---- usage export ----

// usageCSV renders the recorded days as CSV.
func (a *App) usageCSV() []byte {
	var b strings.Builder
	b.WriteString("date,upload,download,total\n")
	for _, d := range a.usage.Get().Days {
		b.WriteString(d.Date + "," + strconv.FormatInt(d.Up, 10) + "," + strconv.FormatInt(d.Down, 10) + "," + strconv.FormatInt(d.Total(), 10) + "\n")
	}
	return []byte(b.String())
}

// exportUsage saves the usage history as a CSV file the user chooses.
func (a *App) exportUsage() {
	data := a.usageCSV()
	a.cx.SaveFile(core.SaveOptions{Name: "clash-go-usage.csv", MIME: "text/csv", Data: data}, func(saved bool, path string, err error) {
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			if saved {
				a.notice.Set(a.t("Usage exported"))
			}
		})
	})
}

// ---- logs export ----

// logsText renders the shown logs, one per line.
func (a *App) logsText() []byte {
	lines := a.filteredLogs()
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, l.Type+": "+l.Payload)
	}
	return []byte(strings.Join(parts, "\n"))
}

// exportLogs saves the shown logs to a text file the user chooses.
func (a *App) exportLogs() {
	data := a.logsText()
	a.cx.SaveFile(core.SaveOptions{Name: "clash-go-logs.txt", MIME: "text/plain", Data: data}, func(saved bool, path string, err error) {
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			if saved {
				a.notice.Set(a.t("Logs exported"))
			}
		})
	})
}

// ---- profile home page ----

// openProfileHome opens a subscription's web page in the system browser.
func (a *App) openProfileHome(raw string) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	a.cx.OpenURL(raw, func(bool) {})
}

// ---- profile rename / duplicate ----

// openRename puts a profile's name into the rename dialog.
func (a *App) openRename(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	a.renameText.Set(p.Name)
	a.renameID.Set(id)
}

func (a *App) closeRename() {
	a.renameID.Set("")
	a.renameText.Set("")
}

// saveRename renames the profile to the typed name.
func (a *App) saveRename() {
	id := a.renameID.Get()
	if id == "" || a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		a.closeRename()
		return
	}
	name := strings.TrimSpace(a.renameText.Get())
	if name == "" {
		name = p.Name
	}
	p.Name = name
	if _, err := a.store.Update(p, nil); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.closeRename()
	a.errText.Set("")
	a.refreshProfiles()
}

// duplicateProfile adds a copy of a profile with the same YAML and override.
func (a *App) duplicateProfile(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	yamlBytes, err := a.store.YAML(id)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	dup := profile.Profile{
		Name: p.Name + a.t(" copy"), Kind: p.Kind, URL: p.URL, Override: p.Override,
		UserInfo: p.UserInfo, UpdateInterval: p.UpdateInterval, HomeURL: p.HomeURL,
	}
	if _, err := a.store.Add(dup, yamlBytes); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.errText.Set("")
	a.notice.Set(a.t("Profile duplicated"))
	a.refreshProfiles()
}

// ---- connection summary ----

// ChainSummary is one outbound chain's share of the live connections.
type ChainSummary struct {
	Name  string
	Count int
	Up    int64
	Down  int64
}

// summarizeChains groups connections by the outbound node their chain names
// first and sorts them by connection count, then traffic, then name.
func summarizeChains(conns []clash.Connection) []ChainSummary {
	idx := map[string]*ChainSummary{}
	for _, c := range conns {
		name := "DIRECT"
		if len(c.Chains) > 0 && c.Chains[0] != "" {
			name = c.Chains[0]
		}
		s, ok := idx[name]
		if !ok {
			s = &ChainSummary{Name: name}
			idx[name] = s
		}
		s.Count++
		s.Up += c.Upload
		s.Down += c.Download
	}
	out := make([]ChainSummary, 0, len(idx))
	for _, s := range idx {
		out = append(out, *s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		ti, tj := out[i].Up+out[i].Down, out[j].Up+out[j].Down
		if ti != tj {
			return ti > tj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// connectionChain is the outbound node a connection's chain names first.
func connectionChain(c clash.Connection) string {
	if len(c.Chains) > 0 && c.Chains[0] != "" {
		return c.Chains[0]
	}
	return "DIRECT"
}

// filterByChain keeps the connections whose chain starts at chain; an empty
// chain keeps them all.
func filterByChain(conns []clash.Connection, chain string) []clash.Connection {
	if chain == "" {
		return conns
	}
	out := make([]clash.Connection, 0, len(conns))
	for _, c := range conns {
		if connectionChain(c) == chain {
			out = append(out, c)
		}
	}
	return out
}

// ---- pinned proxy groups ----

// orderedGroups puts pinned groups first, in the order they were pinned, then
// the rest in their original order.
func orderedGroups(groups, pinned []string) []string {
	if len(pinned) == 0 {
		return groups
	}
	exists := map[string]bool{}
	for _, g := range groups {
		exists[g] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(groups))
	for _, p := range pinned {
		if exists[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, g := range groups {
		if !seen[g] {
			out = append(out, g)
		}
	}
	return out
}

// isGroupPinned reports whether name is in the pinned list.
func isGroupPinned(pinned []string, name string) bool {
	for _, p := range pinned {
		if p == name {
			return true
		}
	}
	return false
}

// togglePinGroup pins or unpins a proxy group.
func (a *App) togglePinGroup(name string) {
	a.pinned.Update(func(list []string) []string {
		if isGroupPinned(list, name) {
			out := make([]string, 0, len(list))
			for _, p := range list {
				if p != name {
					out = append(out, p)
				}
			}
			return out
		}
		return append(append([]string(nil), list...), name)
	})
}

// ---- profile multi-select ----

// toggleSelectedProfile adds or removes a profile id from the selection.
func toggleSelectedProfile(list []string, id string) []string {
	for i, v := range list {
		if v == id {
			out := make([]string, 0, len(list)-1)
			out = append(out, list[:i]...)
			return append(out, list[i+1:]...)
		}
	}
	return append(append([]string(nil), list...), id)
}

// updateSelectedProfiles refreshes every selected URL subscription.
func (a *App) updateSelectedProfiles() {
	sel := map[string]bool{}
	for _, id := range a.selectedProfiles.Get() {
		sel[id] = true
	}
	for _, p := range a.profiles.Get() {
		if sel[p.ID] && p.Kind == profile.KindURL && p.URL != "" {
			a.updateProfile(p)
		}
	}
}

// deleteSelectedProfiles removes every selected profile and clears the
// selection; the active profile falls back like a single delete.
func (a *App) deleteSelectedProfiles() {
	if a.store == nil {
		return
	}
	ids := append([]string(nil), a.selectedProfiles.Get()...)
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		if err := a.store.Remove(id); err != nil {
			a.errText.Set(err.Error())
			return
		}
	}
	a.selectedProfiles.Set(nil)
	a.refreshProfiles()
	a.applyActive()
}

// isProfileSelected reports whether id is in the selection.
func isProfileSelected(list []string, id string) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

// removeSelectedProfile removes id from the selection.
func removeSelectedProfile(list []string, id string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

// ---- favorite proxy nodes ----

// toggleFavoriteNode stars or unstars a proxy node.
func (a *App) toggleFavoriteNode(name string) {
	a.favorites.Update(func(list []string) []string {
		if isGroupPinned(list, name) {
			out := make([]string, 0, len(list))
			for _, v := range list {
				if v != name {
					out = append(out, v)
				}
			}
			return out
		}
		return append(append([]string(nil), list...), name)
	})
}

// ---- export one profile ----

// exportEditorYAML saves the YAML currently in the profile editor to a file
// the user chooses.
func (a *App) exportEditorYAML() {
	name := "profile.yaml"
	if id := a.editingID.Get(); id != "" && a.store != nil {
		if p, ok, err := a.store.Get(id); err == nil && ok {
			name = p.Name + ".yaml"
		}
	}
	data := []byte(a.editingYAML.Get())
	a.cx.SaveFile(core.SaveOptions{Name: name, MIME: "text/yaml", Data: data}, func(saved bool, path string, err error) {
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			if saved {
				a.notice.Set(a.t("Profile exported"))
			}
		})
	})
}

// ---- import from clipboard ----

// looksLikeSubscriptionURL reports whether text is an http(s) URL.
func looksLikeSubscriptionURL(text string) bool {
	l := strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// looksLikeClashYAML reports whether text names a Clash config section.
func looksLikeClashYAML(text string) bool {
	l := strings.ToLower(text)
	for _, key := range []string{"proxies:", "proxy-groups:", "rules:", "mixed-port:"} {
		if strings.Contains(l, key) {
			return true
		}
	}
	return false
}

// importFromClipboard adds a subscription URL (opening the URL dialog) or a
// YAML profile from the clipboard's text.
func (a *App) importFromClipboard() {
	a.cx.ReadClipboard(func(text string) {
		text = strings.TrimSpace(text)
		switch {
		case text == "":
			a.errText.Set(a.t("Clipboard is empty"))
		case looksLikeSubscriptionURL(text):
			a.addURL.Set(text)
			a.adding.Set(true)
			a.errText.Set("")
		case looksLikeClashYAML(text):
			if a.store == nil {
				a.errText.Set("profile store unavailable")
				return
			}
			name := a.t("Clipboard") + " " + itoa(len(a.profiles.Get())+1)
			if _, err := a.store.Add(profile.Profile{Name: name, Kind: profile.KindCustom}, []byte(text)); err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.errText.Set("")
			a.notice.Set(a.t("Profile imported"))
			a.refreshProfiles()
		default:
			a.errText.Set(a.t("Clipboard has no URL or YAML"))
		}
	})
}

// ---- edit subscription URL ----

// openEditURL loads a profile's subscription URL into its dialog.
func (a *App) openEditURL(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	a.editURLText.Set(p.URL)
	a.editURLInterval.Set(itoa(p.UpdateInterval))
	a.editURLID.Set(id)
}

func (a *App) closeEditURL() {
	a.editURLID.Set("")
	a.editURLText.Set("")
	a.editURLInterval.Set("")
}

// saveEditURL updates the profile's URL and downloads it again.
func (a *App) saveEditURL() {
	id := a.editURLID.Get()
	if id == "" || a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		a.closeEditURL()
		return
	}
	u := strings.TrimSpace(a.editURLText.Get())
	if !looksLikeSubscriptionURL(u) {
		a.errText.Set(a.t("Enter an http(s) URL"))
		return
	}
	p.URL = u
	p.UpdateInterval = atoiSafe(a.editURLInterval.Get())
	if _, err := a.store.Update(p, nil); err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.closeEditURL()
	a.errText.Set("")
	a.refreshProfiles()
	a.updateProfile(p)
}

// ---- connection sort ----

// sortConnectionsByTraffic orders connections by total bytes, largest first,
// returning a copy; ties keep their order.
func sortConnectionsByTraffic(conns []clash.Connection) []clash.Connection {
	out := append([]clash.Connection(nil), conns...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Upload+out[i].Download > out[j].Upload+out[j].Download
	})
	return out
}

// ---- export a profile from the list ----

// exportProfileYAML saves a profile's YAML to a file the user chooses.
func (a *App) exportProfileYAML(id string) {
	if a.store == nil {
		return
	}
	p, ok, err := a.store.Get(id)
	if err != nil || !ok {
		return
	}
	data, err := a.store.YAML(id)
	if err != nil {
		a.errText.Set(err.Error())
		return
	}
	a.cx.SaveFile(core.SaveOptions{Name: p.Name + ".yaml", MIME: "text/yaml", Data: data}, func(saved bool, path string, err error) {
		a.cx.Post(func() {
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			if saved {
				a.notice.Set(a.t("Profile exported"))
			}
		})
	})
}

// ---- log persistence ----

// readLogFile reads up to the last 200 log lines saved under dir.
func readLogFile(dir string) []LogItem {
	data, err := os.ReadFile(filepath.Join(dir, "logs.jsonl"))
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	out := make([]LogItem, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var item LogItem
		if json.Unmarshal([]byte(line), &item) == nil && (item.Payload != "" || item.Type != "") {
			out = append(out, item)
		}
	}
	return out
}

// appendLogFile appends log lines to the file under dir as JSON lines,
// rewriting it with the newest 500 lines once it grows past 400.
func appendLogFile(dir string, items []LogItem) error {
	if dir == "" || len(items) == 0 {
		return nil
	}
	path := filepath.Join(dir, "logs.jsonl")
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, it := range items {
		data, err := json.Marshal(it)
		if err != nil {
			continue
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	_, werr := f.WriteString(b.String())
	_ = f.Close()
	if werr != nil {
		return werr
	}
	if info, err := os.Stat(path); err == nil && info.Size() > 256<<10 {
		if keep := readLogFile(dir); len(keep) > 0 {
			if len(keep) > 500 {
				keep = keep[len(keep)-500:]
			}
			var trim strings.Builder
			for _, it := range keep {
				if data, err := json.Marshal(it); err == nil {
					trim.Write(data)
					trim.WriteByte('\n')
				}
			}
			tmp := path + ".tmp"
			if os.WriteFile(tmp, []byte(trim.String()), 0o600) == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
	return nil
}

// logWriter drains log lines from the core into logs.jsonl, batching them a
// few at a time so a burst does one write.
func (a *App) logWriter(ctx context.Context) {
	batch := make([]LogItem, 0, 32)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		_ = appendLogFile(a.dir, batch)
		batch = batch[:0]
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case it := <-a.logCh:
			batch = append(batch, it)
			if len(batch) >= 32 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

// ---- auto test timer ----

// autoTestDue reports whether the periodic group latency test is due: an
// interval of zero or less disables it, and a zero last run means never run.
func autoTestDue(last, now time.Time, minutes int) bool {
	if minutes <= 0 {
		return false
	}
	if last.IsZero() {
		return true
	}
	return now.Sub(last) >= time.Duration(minutes)*time.Minute
}

// autoTestLoop runs the periodic latency test for every group when the
// interval is set.
func (a *App) autoTestLoop(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		a.cx.Post(func() {
			if !autoTestDue(a.lastAutoTest, time.Now(), a.settings.Get().AutoTestMinutes) {
				return
			}
			a.lastAutoTest = time.Now()
			if len(a.proxies.Get()) > 0 {
				a.testAllGroups()
				a.notice.Set(a.t("Auto latency test started"))
			}
		})
	}
}

// ---- dashboard group ----

// dashGroup is the group the dashboard's node selector shows: the one picked
// there, or the first group when that is gone.
func (a *App) dashGroup() string {
	gs := proxyGroups(a.proxies.Get())
	if len(gs) == 0 {
		return ""
	}
	if cur := a.dashGroupSel.Get(); cur != "" {
		for _, g := range gs {
			if g == cur {
				return g
			}
		}
	}
	return gs[0]
}
