package clash

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/version":
			fmt.Fprint(w, `{"version":"v1.19.36"}`)
		case r.URL.Path == "/proxies" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"proxies":{"PROXY":{"name":"PROXY","type":"Selector","now":"A","all":["A","DIRECT"],"history":[]},"A":{"name":"A","type":"Shadowsocks","alive":true,"history":[{"delay":120}]}}}`)
		case r.URL.Path == "/proxies/PROXY" && r.Method == http.MethodPut:
			var body struct {
				Name string `json:"name"`
			}
			if err := jsonDecode(r.Body, &body); err != nil || body.Name != "DIRECT" {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/proxies/A/delay":
			if r.URL.Query().Get("url") == "" || r.URL.Query().Get("timeout") == "" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"delay":113}`)
		case r.URL.Path == "/configs" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"mixed-port":7890,"mode":"rule","allow-lan":true,"tun":{"enable":false}}`)
		case r.URL.Path == "/configs" && r.Method == http.MethodPatch:
			var body map[string]any
			if err := jsonDecode(r.Body, &body); err != nil || body["mode"] != "global" {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/connections" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"downloadTotal":10,"uploadTotal":5,"memory":1024,"connections":[{"id":"c1","metadata":{"host":"example.com","destinationPort":"443"},"upload":1,"download":2,"chains":["DIRECT"]}]}`)
		case r.URL.Path == "/connections/c1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/connections" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/rules":
			fmt.Fprint(w, `{"rules":[{"index":0,"type":"Match","payload":"","proxy":"DIRECT","size":-1,"extra":{"disabled":false,"hitCount":7,"missCount":0}}]}`)
		case r.URL.Path == "/providers/proxies":
			fmt.Fprint(w, `{"providers":{"sub":{"name":"sub","vehicleType":"HTTP","proxies":[],"updatedAt":"2026-01-01T00:00:00Z"}}}`)
		case r.URL.Path == "/providers/proxies/sub" && r.Method == http.MethodPut:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/traffic":
			w.Header().Set("Content-Type", "application/json")
			fl, _ := w.(http.Flusher)
			for i := 1; i <= 2; i++ {
				fmt.Fprintf(w, `{"up":%d,"down":%d,"upTotal":%d,"downTotal":%d}`+"\n", i, i*10, i, i*10)
				fl.Flush()
			}
		case r.URL.Path == "/logs":
			fmt.Fprint(w, `{"type":"info","payload":"started"}`+"\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "s3cret")
	ctx := context.Background()

	if v, err := c.Version(ctx); err != nil || v != "v1.19.36" {
		t.Fatalf("version = %q, %v", v, err)
	}
	proxies, err := c.Proxies(ctx)
	if err != nil || proxies["PROXY"].Now != "A" || proxies["A"].Delay() != 120 {
		t.Fatalf("proxies = %+v, %v", proxies, err)
	}
	if err := c.Select(ctx, "PROXY", "DIRECT"); err != nil {
		t.Fatalf("select: %v", err)
	}
	if d, err := c.Delay(ctx, "A", "", 2*time.Second); err != nil || d != 113 {
		t.Fatalf("delay = %d, %v", d, err)
	}
	cfg, err := c.Configs(ctx)
	if err != nil || cfg.MixedPort != 7890 || !cfg.AllowLAN {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	if err := c.PatchConfig(ctx, map[string]any{"mode": "global"}); err != nil {
		t.Fatalf("patch: %v", err)
	}
	snap, err := c.Connections(ctx)
	if err != nil || len(snap.Connections) != 1 || snap.Connections[0].Host() != "example.com" {
		t.Fatalf("connections = %+v, %v", snap, err)
	}
	if err := c.CloseConnection(ctx, "c1"); err != nil {
		t.Fatalf("close one: %v", err)
	}
	if err := c.CloseAllConnections(ctx); err != nil {
		t.Fatalf("close all: %v", err)
	}
	rules, err := c.Rules(ctx)
	if err != nil || len(rules) != 1 || rules[0].Proxy != "DIRECT" || rules[0].Hits() != 7 {
		t.Fatalf("rules = %+v, %v", rules, err)
	}
	providers, err := c.Providers(ctx)
	if err != nil || providers["sub"].Vehicle != "HTTP" {
		t.Fatalf("providers = %+v, %v", providers, err)
	}
	if err := c.UpdateProvider(ctx, "sub"); err != nil {
		t.Fatalf("update provider: %v", err)
	}

	// Streaming endpoints decode successive samples until cancelled.
	sctx, cancel := context.WithCancel(ctx)
	var samples []int64
	err = c.WatchTraffic(sctx, func(tr Traffic) {
		samples = append(samples, tr.Up)
		if len(samples) == 2 {
			cancel()
		}
	})
	if len(samples) != 2 || samples[1] != 2 {
		t.Fatalf("traffic samples = %v, err = %v", samples, err)
	}

	lctx, lcancel := context.WithTimeout(ctx, time.Second)
	defer lcancel()
	var logs []string
	_ = c.WatchLogs(lctx, "info", func(e LogEntry) { logs = append(logs, e.Payload) })
	if len(logs) != 1 || logs[0] != "started" {
		t.Fatalf("logs = %v", logs)
	}

	// Wrong secret surfaces as an APIError.
	bad := New(srv.URL, "wrong")
	if _, err := bad.Version(ctx); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("bad secret err = %v", err)
	}
}

func jsonDecode(r io.Reader, v any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return jsonUnmarshal(data, v)
}

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

func TestClientAdvancedEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/cache/dns/flush" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/cache/fakeip/flush" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/dns/query":
			if r.URL.Query().Get("name") != "example.com" || r.URL.Query().Get("type") != "A" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, `{"Status":0,"Answer":[{"name":"example.com.","type":1,"data":"93.184.216.34"}]}`)
		case r.URL.Path == "/providers/rules":
			fmt.Fprint(w, `{"providers":{"geosite":{"name":"geosite","behavior":"domain","ruleCount":12,"type":"Rule"}}}`)
		case r.URL.Path == "/providers/rules/geosite" && r.Method == http.MethodPut:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "")
	ctx := context.Background()
	if err := c.FlushDNS(ctx); err != nil {
		t.Fatalf("flush dns: %v", err)
	}
	if err := c.FlushFakeIP(ctx); err != nil {
		t.Fatalf("flush fakeip: %v", err)
	}
	answers, err := c.DNSQuery(ctx, "example.com", "A")
	if err != nil || len(answers) != 1 || answers[0] != "93.184.216.34" {
		t.Fatalf("dns query = %v, %v", answers, err)
	}
	rps, err := c.RuleProviders(ctx)
	if err != nil || rps["geosite"].RuleCount != 12 {
		t.Fatalf("rule providers = %+v, %v", rps, err)
	}
	if err := c.UpdateRuleProvider(ctx, "geosite"); err != nil {
		t.Fatalf("update rule provider: %v", err)
	}
}

func TestClientHealthCheckProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/providers/proxies/sub/healthcheck" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	if err := New(srv.URL, "").HealthCheckProvider(context.Background(), "sub"); err != nil {
		t.Fatalf("health check: %v", err)
	}
}
