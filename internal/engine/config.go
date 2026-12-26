package engine

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MergeConfig reads a profile's YAML and writes the app settings over it:
// the controller address and secret, the mixed port, mode, log level, IPv6
// and TUN. It returns the YAML the core is started with.
func MergeConfig(profileYAML []byte, opts Options, controllerAddr, secret string) ([]byte, error) {
	doc := map[string]any{}
	if len(strings.TrimSpace(string(profileYAML))) > 0 {
		if err := yaml.Unmarshal(profileYAML, &doc); err != nil {
			return nil, fmt.Errorf("profile is not valid YAML: %w", err)
		}
	}
	if doc == nil {
		doc = map[string]any{}
	}
	if opts.MixedPort <= 0 {
		opts.MixedPort = 7890
	}
	if opts.Mode == "" {
		opts.Mode = "rule"
	}
	if opts.LogLevel == "" {
		opts.LogLevel = "info"
	}

	// The app owns the listeners: one mixed port, no leftover single-protocol
	// ports a profile may carry.
	doc["mixed-port"] = opts.MixedPort
	delete(doc, "port")
	delete(doc, "socks-port")
	doc["allow-lan"] = opts.AllowLAN
	doc["mode"] = opts.Mode
	doc["log-level"] = opts.LogLevel
	doc["ipv6"] = opts.IPv6
	doc["external-controller"] = controllerAddr
	doc["secret"] = secret
	doc["bind-address"] = "*"

	if opts.TUN {
		tun, _ := doc["tun"].(map[string]any)
		if tun == nil {
			tun = map[string]any{}
		}
		tun["enable"] = true
		stack := opts.TUNStack
		if stack == "" {
			stack = "mixed"
		}
		tun["stack"] = stack
		tun["auto-route"] = opts.TUNAutoRoute
		if opts.TUNMTU > 0 {
			tun["mtu"] = opts.TUNMTU
		}
		tun["strict-route"] = opts.TUNStrictRoute
		if _, ok := tun["auto-detect-interface"]; !ok {
			tun["auto-detect-interface"] = true
		}
		doc["tun"] = tun
	} else if _, ok := doc["tun"]; ok {
		if tun, ok := doc["tun"].(map[string]any); ok {
			tun["enable"] = false
			doc["tun"] = tun
		}
	}

	if opts.NTPEnable {
		ntp, _ := doc["ntp"].(map[string]any)
		if ntp == nil {
			ntp = map[string]any{}
		}
		ntp["enable"] = true
		if server := strings.TrimSpace(opts.NTPServer); server != "" {
			ntp["server"] = server
		}
		doc["ntp"] = ntp
	} else if ntp, ok := doc["ntp"].(map[string]any); ok {
		ntp["enable"] = false
		doc["ntp"] = ntp
	}

	if opts.SnifferEnable {
		sn, _ := doc["sniffer"].(map[string]any)
		if sn == nil {
			sn = map[string]any{}
		}
		sn["enable"] = true
		if _, ok := sn["sniff"]; !ok {
			sn["sniff"] = map[string]any{
				"HTTP": map[string]any{"ports": []any{80, "8080-8880"}, "override-destination": true},
				"TLS":  map[string]any{"ports": []any{443, 8443}},
				"QUIC": map[string]any{"ports": []any{443, 8443}},
			}
		}
		doc["sniffer"] = sn
	} else if sn, ok := doc["sniffer"].(map[string]any); ok {
		sn["enable"] = false
		doc["sniffer"] = sn
	}

	if opts.DNSEnable {
		dns, _ := doc["dns"].(map[string]any)
		if dns == nil {
			dns = map[string]any{}
		}
		dns["enable"] = true
		if servers := splitServers(opts.DNSServers); len(servers) > 0 {
			dns["nameserver"] = servers
		}
		mode := opts.DNSEnhancedMode
		if mode == "" {
			mode = "fake-ip"
		}
		dns["enhanced-mode"] = mode
		if mode == "fake-ip" {
			if _, ok := dns["fake-ip-range"]; !ok {
				dns["fake-ip-range"] = "198.18.0.1/16"
			}
		}
		if fb := splitServers(opts.DNSFallback); len(fb) > 0 {
			dns["fallback"] = fb
		}
		if ff := splitServers(opts.DNSFakeIPFilter); len(ff) > 0 {
			dns["fake-ip-filter"] = ff
		}
		dns["respect-rules"] = opts.DNSRespectRules
		doc["dns"] = dns
	} else if dns, ok := doc["dns"].(map[string]any); ok {
		dns["enable"] = false
		doc["dns"] = dns
	}

	if _, ok := doc["rules"]; !ok {
		doc["rules"] = []any{"MATCH,DIRECT"}
	}
	if _, ok := doc["proxies"]; !ok {
		doc["proxies"] = []any{}
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encode merged config: %w", err)
	}
	return out, nil
}

// splitServers splits a comma-separated nameserver list, trimming blanks.
func splitServers(raw string) []any {
	out := []any{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// TestURL is the URL delay tests probe: the option when set, else the
// standard 204 endpoint.
func (o Options) TestURLOr(url string) string {
	if url != "" {
		return url
	}
	if o.TestURL != "" {
		return o.TestURL
	}
	return "http://www.gstatic.com/generate_204"
}
