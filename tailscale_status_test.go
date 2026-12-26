package main

import "testing"

// TestTailscaleLogState walks a tsnet startup's log lines and checks the
// state each one leaves behind.
func TestTailscaleLogState(t *testing.T) {
	var s tailscaleLogState
	// Lines from other outbounds and other tailscale chatter leave the state
	// alone.
	for _, line := range []string{
		"proxy HK 01 is available",
		"[Tailscale](tsnet) tsnet running state path /tmp/tailscaled.state",
		"[Tailscale](tsnet) Authkey is set; but state is Stopped. Ignoring authkey.",
	} {
		if got := s.applyLog(line); got != s {
			t.Fatalf("line %q changed state to %+v", line, got)
		}
	}

	s = s.applyLog("[Tailscale](tsnet) tsnet starting with hostname \"phone\", varRoot \"/x\"")
	if s.Phase != "starting" || s.AuthURL != "" {
		t.Fatalf("after start: %+v", s)
	}

	s = s.applyLog("[Tailscale](tsnet) To start this tsnet server, restart with TS_AUTHKEY set, or go to: https://login.tailscale.com/a/abc123")
	if s.Phase != "login" || s.AuthURL != "https://login.tailscale.com/a/abc123" {
		t.Fatalf("after link: %+v", s)
	}

	// The same link repeated does not change anything.
	if again := s.applyLog("[Tailscale](tsnet) To start this tsnet server, restart with TS_AUTHKEY set, or go to: https://login.tailscale.com/a/abc123"); again != s {
		t.Fatalf("repeated link changed state to %+v", again)
	}

	s = s.applyLog("[Tailscale](tsnet) AuthLoop: state is Running; done")
	if s.Phase != "connected" || s.AuthURL != "" {
		t.Fatalf("after connect: %+v", s)
	}
}
