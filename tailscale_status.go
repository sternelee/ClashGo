package main

import (
	"regexp"
	"strings"
)

// tailscaleLogMark marks the tsnet outbound's lines: mihomo passes what tsnet
// prints for the user to the core log as "[Tailscale](<node>) <text>".
const tailscaleLogMark = "[Tailscale]("

// tailscaleLogState is what the core's log lines say about the embedded tsnet
// node: whether it is coming up, waiting for a login link (and that link), or
// connected to the tailnet.
type tailscaleLogState struct {
	Phase   string // "", "starting", "login", "connected"
	AuthURL string
}

// tsAuthURLPattern pulls the login link out of the line that carries it:
// "To start this tsnet server, restart with TS_AUTHKEY set, or go to: <url>".
var tsAuthURLPattern = regexp.MustCompile(`https?://\S+`)

// applyLog folds one core log line into the node's state. Lines that are not
// the tailscale outbound's, or say nothing about the login flow, leave the
// state as it is.
func (s tailscaleLogState) applyLog(payload string) tailscaleLogState {
	if !strings.Contains(payload, tailscaleLogMark) {
		return s
	}
	switch {
	case strings.Contains(payload, "tsnet starting with hostname"),
		strings.Contains(payload, "running StartLoginInteractive"):
		s.Phase, s.AuthURL = "starting", ""
	case strings.Contains(payload, "go to:"):
		if url := tsAuthURLPattern.FindString(payload); url != "" {
			s.Phase, s.AuthURL = "login", url
		}
	case strings.Contains(payload, "state is Running"):
		s.Phase, s.AuthURL = "connected", ""
	}
	return s
}

// noteTailscaleLog folds a core log line into the Tailscale status the
// settings page shows. Safe to call from the log watcher goroutine.
func (a *App) noteTailscaleLog(payload string) {
	if !strings.Contains(payload, tailscaleLogMark) {
		return
	}
	a.tsMu.Lock()
	next := a.tsLog.applyLog(payload)
	changed := next != a.tsLog
	a.tsLog = next
	a.tsMu.Unlock()
	if !changed {
		return
	}
	a.cx.Post(func() {
		a.tsState.Set(next.Phase)
		a.tsAuthURL.Set(next.AuthURL)
	})
}

// resetTailscaleStatus forgets the node's state after a config apply; call on
// the graph goroutine.
func (a *App) resetTailscaleStatus() {
	a.tsMu.Lock()
	a.tsLog = tailscaleLogState{}
	a.tsMu.Unlock()
	a.tsState.Set("")
	a.tsAuthURL.Set("")
}

// tailscaleNodeName returns the name of the tsnet outbound in the running
// core, or "" when Tailscale is off or the core has not loaded it.
func (a *App) tailscaleNodeName() string {
	for name, p := range a.proxies.Get() {
		if p.Type == "Tailscale" {
			return name
		}
	}
	return ""
}

// startTailscaleNode brings the tsnet node up. tsnet connects on the first
// dial it gets, so a delay probe on the node is what starts it; the login
// link it prints then arrives in the log lines noteTailscaleLog reads.
func (a *App) startTailscaleNode() {
	if name := a.tailscaleNodeName(); name != "" {
		a.testNode(name)
	}
}
