// Package engine runs mihomo's proxy engine in-process and applies profile
// configurations to it.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"

	"sternelee/clashgo/internal/clash"
)

// Options are the app-level settings written over every profile.
type Options struct {
	MixedPort       int
	AllowLAN        bool
	Mode            string // rule, global, direct
	LogLevel        string // debug, info, warning, error, silent
	IPv6            bool
	TUN             bool
	TestURL         string
	DNSEnable       bool
	DNSServers      string // comma-separated nameservers
	DNSEnhancedMode string // fake-ip, redir-host
	DNSFallback     string // comma-separated fallback servers
	DNSFakeIPFilter string // comma or newline separated
	DNSRespectRules bool
	TUNStack        string // mixed, gvisor, system
	TUNAutoRoute    bool
	TUNMTU          int
	TUNStrictRoute  bool
	NTPEnable       bool
	NTPServer       string
	SnifferEnable   bool

	// Tailscale runs a tsnet node in userspace, inside the core, so a tailnet
	// works next to the VPN the app already holds.
	TailscaleEnable       bool
	TailscaleAuthKey      string
	TailscaleHostname     string
	TailscaleControlURL   string // headscale, or empty for Tailscale's own
	TailscaleExitNode     string
	TailscaleAcceptRoutes bool
	TailscaleUDP          bool
	TailscaleEphemeral    bool
	TailscaleTags         string // comma-separated advertise tags
	TailscaleRoute        bool   // send tailnet addresses and ts.net through it
}

// DefaultOptions returns the settings a fresh install runs with.
func DefaultOptions() Options {
	return Options{MixedPort: 7890, Mode: "rule", LogLevel: "info", TestURL: "http://www.gstatic.com/generate_204"}
}

// Engine owns the embedded core.
type Engine struct {
	mu     sync.Mutex
	home   string
	addr   string
	secret string
	client *clash.Client
	opts   Options
	loaded []byte // the profile YAML last applied
	active string // profile id last applied
	on     bool
}

// New prepares an engine whose data lives under home.
func New(home string) *Engine {
	secret := randomSecret()
	addr := freeAddr()
	return &Engine{
		home:   home,
		addr:   addr,
		secret: secret,
		client: clash.New("http://"+addr, secret),
		opts:   DefaultOptions(),
	}
}

func randomSecret() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// freeAddr picks a loopback port for the controller.
func freeAddr() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "127.0.0.1:9090"
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// Client returns the controller client for the embedded core.
func (e *Engine) Client() *clash.Client { return e.client }

// ControllerAddr is the loopback address the controller listens on.
func (e *Engine) ControllerAddr() string { return e.addr }

// Init prepares mihomo's home directory. Safe to call more than once.
func (e *Engine) Init() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.initLocked()
}

func (e *Engine) initLocked() error {
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		return err
	}
	constant.SetHomeDir(e.home)
	constant.SetConfig(filepath.Join(e.home, "config.yaml"))
	if err := config.Init(e.home); err != nil {
		return err
	}
	return nil
}

// Apply parses profile YAML, writes the app settings over it, and starts or
// reloads the core with the result.
func (e *Engine) Apply(profileYAML []byte, profileID string, opts Options) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.initLocked(); err != nil {
		return err
	}
	e.opts = opts
	merged, err := MergeConfig(profileYAML, opts, e.addr, e.secret)
	if err != nil {
		return err
	}
	if err := hub.Parse(merged, hub.WithExternalController(e.addr), hub.WithSecret(e.secret)); err != nil {
		return fmt.Errorf("apply profile: %w", err)
	}
	e.loaded = merged
	e.active = profileID
	e.on = true
	return nil
}

// Start (re)applies the last configuration with the given options.
func (e *Engine) Start(opts Options) error {
	e.mu.Lock()
	loaded := e.loaded
	e.mu.Unlock()
	if len(loaded) == 0 {
		return errors.New("engine: no profile applied yet")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.opts = opts
	merged, err := MergeConfig(loaded, opts, e.addr, e.secret)
	if err != nil {
		return err
	}
	if err := e.initLocked(); err != nil {
		return err
	}
	if err := hub.Parse(merged, hub.WithExternalController(e.addr), hub.WithSecret(e.secret)); err != nil {
		return fmt.Errorf("start engine: %w", err)
	}
	e.on = true
	return nil
}

// Stop closes the proxy listeners while keeping the controller reachable so
// the UI can still see the stopped state.
func (e *Engine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.initLocked(); err != nil {
		return err
	}
	stopped := []byte("mode: direct\nmixed-port: 0\nallow-lan: false\nipv6: false\nlog-level: " + e.opts.LogLevel + "\n")
	if err := hub.Parse(stopped, hub.WithExternalController(e.addr), hub.WithSecret(e.secret)); err != nil {
		return fmt.Errorf("stop engine: %w", err)
	}
	e.on = false
	return nil
}

// Running reports whether proxy listeners are on.
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.on
}

// ActiveProfile is the id of the profile last applied.
func (e *Engine) ActiveProfile() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.active
}

// Options returns the options in force.
func (e *Engine) Options() Options {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.opts
}

// Shutdown releases the core at app exit.
func (e *Engine) Shutdown() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.on {
		executor.Shutdown()
		e.on = false
	}
}

// Home is the directory holding mihomo's cache and geodata.
func (e *Engine) Home() string { return e.home }

// ProfilePath is where a profile's YAML is written when applied.
func (e *Engine) ProfilePath() string { return filepath.Join(e.home, "config.yaml") }

// Context returns a context for controller calls.
func (e *Engine) Context() context.Context { return context.Background() }

// Secret is the controller's bearer secret.
func (e *Engine) Secret() string { return e.secret }

// WatchLogs subscribes to the core's log stream directly, without going
// through the controller HTTP server, so a config apply (which restarts that
// server) does not interrupt it. It blocks until ctx is cancelled. level is
// one of "debug", "info", "warning", "error", "silent".
func (e *Engine) WatchLogs(ctx context.Context, fn func(level, payload string)) {
	sub := mlog.Subscribe()
	defer mlog.UnSubscribe(sub)
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
			}
			fn(ev.Type(), ev.Payload)
		}
	}
}

// Stats is one reading of the core's counters.
type Stats struct {
	Up, Down           int64
	UpTotal, DownTotal int64
	Memory             uint64
}

// SampleStats reads the core's traffic and memory counters directly from
// mihomo's statistic manager, without the controller HTTP server, so readings
// continue across a config apply that restarts that server.
func (e *Engine) SampleStats() Stats {
	m := statistic.DefaultManager
	if m == nil {
		return Stats{}
	}
	up, down := m.Now()
	upTotal, downTotal := m.Total()
	return Stats{Up: up, Down: down, UpTotal: upTotal, DownTotal: downTotal, Memory: m.Memory()}
}
