// Package clash talks to a running mihomo controller over its REST API.
package clash

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client is a mihomo external-controller client.
type Client struct {
	Base   string // http://127.0.0.1:port
	Secret string
	HTTP   *http.Client
}

// New returns a client for the controller at base with the given bearer secret.
func New(base, secret string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Secret: secret, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	h := c.HTTP
	if h == nil {
		h = http.DefaultClient
	}
	resp, err := h.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		return &APIError{Status: resp.StatusCode, Message: messageOf(data, resp.Status)}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("clash: decode %s: %w", path, err)
		}
	}
	return nil
}

func messageOf(data []byte, fallback string) string {
	var m struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &m) == nil && m.Message != "" {
		return m.Message
	}
	if s := strings.TrimSpace(string(data)); s != "" {
		return s
	}
	return fallback
}

// APIError is a non-2xx answer from the controller.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("controller %d: %s", e.Status, e.Message) }

// Version returns the core's version string.
func (c *Client) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.do(ctx, http.MethodGet, "/version", nil, &out)
	return out.Version, err
}

// History is one delay measurement.
type History struct {
	Delay int `json:"delay"`
}

// Proxy is one node or group as the controller describes it.
type Proxy struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	Now      string    `json:"now"`
	Alive    bool      `json:"alive"`
	All      []string  `json:"all"`
	History  []History `json:"history"`
	UDP      bool      `json:"udp"`
	Provider string    `json:"provider-name"`
}

// Delay is the last measured delay in milliseconds, or 0 when unknown.
func (p Proxy) Delay() int {
	if len(p.History) == 0 {
		return 0
	}
	return p.History[len(p.History)-1].Delay
}

// Proxies returns every proxy and group, keyed by name.
func (c *Client) Proxies(ctx context.Context) (map[string]Proxy, error) {
	var out struct {
		Proxies map[string]Proxy `json:"proxies"`
	}
	err := c.do(ctx, http.MethodGet, "/proxies", nil, &out)
	return out.Proxies, err
}

// Select picks name inside group.
func (c *Client) Select(ctx context.Context, group, name string) error {
	return c.do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": name}, nil)
}

// Delay tests name against url and returns the delay in milliseconds.
func (c *Client) Delay(ctx context.Context, name, testURL string, timeout time.Duration) (int, error) {
	q := url.Values{}
	if testURL == "" {
		testURL = "http://www.gstatic.com/generate_204"
	}
	q.Set("url", testURL)
	ms := int(timeout / time.Millisecond)
	if ms <= 0 {
		ms = 5000
	}
	q.Set("timeout", strconv.Itoa(ms))
	var out struct {
		Delay int `json:"delay"`
	}
	if err := c.do(ctx, http.MethodGet, "/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil, &out); err != nil {
		return 0, err
	}
	return out.Delay, nil
}

// Config is the subset of /configs the app shows and edits.
type Config struct {
	Port      int    `json:"port"`
	SocksPort int    `json:"socks-port"`
	MixedPort int    `json:"mixed-port"`
	AllowLAN  bool   `json:"allow-lan"`
	Mode      string `json:"mode"`
	LogLevel  string `json:"log-level"`
	IPv6      bool   `json:"ipv6"`
	Tun       Tun    `json:"tun"`
	BindAddr  string `json:"bind-address"`
}

// Tun is the TUN section of /configs.
type Tun struct {
	Enable bool   `json:"enable"`
	Device string `json:"device"`
	Stack  string `json:"stack"`
}

// Configs fetches the running configuration.
func (c *Client) Configs(ctx context.Context) (Config, error) {
	var out Config
	err := c.do(ctx, http.MethodGet, "/configs", nil, &out)
	return out, err
}

// PatchConfig patches fields of the running configuration.
func (c *Client) PatchConfig(ctx context.Context, patch map[string]any) error {
	return c.do(ctx, http.MethodPatch, "/configs", patch, nil)
}

// RuleExtra is the hit statistics the controller keeps per rule.
type RuleExtra struct {
	Disabled  bool   `json:"disabled"`
	HitCount  uint64 `json:"hitCount"`
	MissCount uint64 `json:"missCount"`
	HitAt     string `json:"hitAt"`
	MissAt    string `json:"missAt"`
}

// Rule is one routing rule.
type Rule struct {
	Index   int        `json:"index"`
	Type    string     `json:"type"`
	Payload string     `json:"payload"`
	Proxy   string     `json:"proxy"`
	Size    int        `json:"size"`
	Extra   *RuleExtra `json:"extra,omitempty"`
}

// Hits returns how many connections the rule matched, 0 when the controller
// reported none.
func (r Rule) Hits() uint64 {
	if r.Extra == nil {
		return 0
	}
	return r.Extra.HitCount
}

// Rules fetches the routing rules.
func (c *Client) Rules(ctx context.Context) ([]Rule, error) {
	var out struct {
		Rules []Rule `json:"rules"`
	}
	err := c.do(ctx, http.MethodGet, "/rules", nil, &out)
	return out.Rules, err
}

// Metadata describes a connection's endpoints.
type Metadata struct {
	Network         string `json:"network"`
	Type            string `json:"type"`
	Host            string `json:"host"`
	DestinationIP   string `json:"destinationIP"`
	DestinationPort string `json:"destinationPort"`
	SourceIP        string `json:"sourceIP"`
	SourcePort      string `json:"sourcePort"`
	SniffHost       string `json:"sniffHost"`
	ProcessPath     string `json:"processPath"`
}

// Connection is one live connection.
type Connection struct {
	ID       string   `json:"id"`
	Metadata Metadata `json:"metadata"`
	Upload   int64    `json:"upload"`
	Download int64    `json:"download"`
	Start    string   `json:"start"`
	Chains   []string `json:"chains"`
	Rule     string   `json:"rule"`
	RuleType string   `json:"rulePayload"`
}

// Host is the best human name for the connection's destination.
func (c Connection) Host() string {
	if c.Metadata.SniffHost != "" {
		return c.Metadata.SniffHost
	}
	if c.Metadata.Host != "" {
		return c.Metadata.Host
	}
	if c.Metadata.DestinationIP != "" {
		if c.Metadata.DestinationPort != "" {
			return c.Metadata.DestinationIP + ":" + c.Metadata.DestinationPort
		}
		return c.Metadata.DestinationIP
	}
	return "unknown"
}

// ConnectionSnapshot is the whole live table.
type ConnectionSnapshot struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Memory        int64        `json:"memory"`
	Connections   []Connection `json:"connections"`
}

// Connections fetches the live connections.
func (c *Client) Connections(ctx context.Context) (ConnectionSnapshot, error) {
	var out ConnectionSnapshot
	err := c.do(ctx, http.MethodGet, "/connections", nil, &out)
	return out, err
}

// CloseConnection closes one connection by id.
func (c *Client) CloseConnection(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, nil)
}

// CloseAllConnections closes every live connection.
func (c *Client) CloseAllConnections(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/connections", nil, nil)
}

// ProviderInfo is one proxy provider.
type ProviderInfo struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Vehicle   string    `json:"vehicleType"`
	Proxies   []Proxy   `json:"proxies"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Providers lists proxy providers.
func (c *Client) Providers(ctx context.Context) (map[string]ProviderInfo, error) {
	var out struct {
		Providers map[string]ProviderInfo `json:"providers"`
	}
	err := c.do(ctx, http.MethodGet, "/providers/proxies", nil, &out)
	return out.Providers, err
}

// UpdateProvider refreshes a proxy provider.
func (c *Client) UpdateProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "/providers/proxies/"+url.PathEscape(name), nil, nil)
}

// Traffic is one sample from /traffic.
type Traffic struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

// LogEntry is one line from /logs.
type LogEntry struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
}

// stream opens a chunked JSON endpoint and calls fn for each decoded value
// until ctx ends or the response fails.
func (c *Client) stream(ctx context.Context, path string, fn func(dec *json.Decoder) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	h := c.HTTP
	if h == nil {
		h = http.DefaultClient
	}
	// Streaming has no overall timeout; ctx cancels it.
	hc := &http.Client{Transport: h.Transport}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return &APIError{Status: resp.StatusCode, Message: messageOf(data, resp.Status)}
	}
	dec := json.NewDecoder(bufio.NewReader(resp.Body))
	for {
		if err := fn(dec); err != nil {
			if err == io.EOF || ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

// WatchTraffic streams traffic samples until ctx is cancelled.
func (c *Client) WatchTraffic(ctx context.Context, fn func(Traffic)) error {
	return c.stream(ctx, "/traffic", func(dec *json.Decoder) error {
		var t Traffic
		if err := dec.Decode(&t); err != nil {
			return err
		}
		fn(t)
		return nil
	})
}

// WatchLogs streams log lines at the given level until ctx is cancelled.
func (c *Client) WatchLogs(ctx context.Context, level string, fn func(LogEntry)) error {
	if level == "" {
		level = "info"
	}
	return c.stream(ctx, "/logs?level="+url.QueryEscape(level), func(dec *json.Decoder) error {
		var e LogEntry
		if err := dec.Decode(&e); err != nil {
			return err
		}
		fn(e)
		return nil
	})
}

// MemorySample is one reading from /memory.
type MemorySample struct {
	InUse   uint64 `json:"inuse"`
	OSLimit uint64 `json:"oslimit"`
}

// WatchMemory streams memory readings until ctx is cancelled.
func (c *Client) WatchMemory(ctx context.Context, fn func(MemorySample)) error {
	return c.stream(ctx, "/memory", func(dec *json.Decoder) error {
		var m MemorySample
		if err := dec.Decode(&m); err != nil {
			return err
		}
		fn(m)
		return nil
	})
}

// FlushDNS clears the core's DNS cache.
func (c *Client) FlushDNS(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/cache/dns/flush", nil, nil)
}

// FlushFakeIP clears the core's fake-IP pool.
func (c *Client) FlushFakeIP(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/cache/fakeip/flush", nil, nil)
}

// DNSQuery asks the core's resolver for name's record of type qtype (A, AAAA,
// ...) and returns the records' data strings.
func (c *Client) DNSQuery(ctx context.Context, name, qtype string) ([]string, error) {
	q := url.Values{}
	q.Set("name", name)
	if qtype != "" {
		q.Set("type", qtype)
	}
	var out struct {
		Answer []struct {
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := c.do(ctx, http.MethodGet, "/dns/query?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	res := make([]string, 0, len(out.Answer))
	for _, a := range out.Answer {
		res = append(res, a.Data)
	}
	return res, nil
}

// RuleProviderInfo is one rule provider.
type RuleProviderInfo struct {
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	VehicleType string    `json:"vehicleType"`
	Behavior    string    `json:"behavior"`
	Format      string    `json:"format"`
	RuleCount   int       `json:"ruleCount"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// RuleProviders lists rule providers.
func (c *Client) RuleProviders(ctx context.Context) (map[string]RuleProviderInfo, error) {
	var out struct {
		Providers map[string]RuleProviderInfo `json:"providers"`
	}
	err := c.do(ctx, http.MethodGet, "/providers/rules", nil, &out)
	return out.Providers, err
}

// UpdateRuleProvider refreshes a rule provider.
func (c *Client) UpdateRuleProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "/providers/rules/"+url.PathEscape(name), nil, nil)
}

// HealthCheckProvider asks the core to health-check every node of a proxy
// provider.
func (c *Client) HealthCheckProvider(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodGet, "/providers/proxies/"+url.PathEscape(name)+"/healthcheck", nil, nil)
}
