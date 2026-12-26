// Package profile stores the app's proxy profiles on disk: each profile's
// YAML, plus the list metadata and which one is active.
package profile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kind is where a profile's YAML came from.
type Kind string

const (
	KindURL    Kind = "url"
	KindFile   Kind = "file"
	KindCustom Kind = "custom"
)

// UserInfo is a subscription's traffic quota, from the
// subscription-userinfo response header.
type UserInfo struct {
	Upload   int64 `json:"upload,omitempty"`
	Download int64 `json:"download,omitempty"`
	Total    int64 `json:"total,omitempty"`
	Expire   int64 `json:"expire,omitempty"` // unix seconds; 0 when none
}

// Used is the traffic the subscription reports as consumed.
func (u UserInfo) Used() int64 { return u.Upload + u.Download }

// Profile is one entry in the profile list.
type Profile struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Kind           Kind      `json:"kind"`
	URL            string    `json:"url,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
	Order          int       `json:"order"`
	Override       string    `json:"override,omitempty"`
	UserInfo       *UserInfo `json:"userInfo,omitempty"`
	UpdateInterval int       `json:"updateInterval,omitempty"` // hours, from profile-update-interval
	HomeURL        string    `json:"homeUrl,omitempty"`        // from profile-web-page-url
}

// Index is what store.json holds.
type Index struct {
	Profiles []Profile `json:"profiles"`
	Active   string    `json:"active"`
}

// Store is a directory of profiles.
type Store struct {
	dir string
}

// NewStore opens (and creates) the store under dir.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) indexPath() string         { return filepath.Join(s.dir, "store.json") }
func (s *Store) yamlPath(id string) string { return filepath.Join(s.dir, "files", id+".yaml") }

// List reads the index.
func (s *Store) List() (Index, error) {
	idx := Index{}
	data, err := os.ReadFile(s.indexPath())
	if errors.Is(err, os.ErrNotExist) {
		return idx, nil
	}
	if err != nil {
		return idx, err
	}
	if err := json.Unmarshal(data, &idx); err != nil {
		return Index{}, fmt.Errorf("profile index is corrupt: %w", err)
	}
	sort.SliceStable(idx.Profiles, func(i, j int) bool { return idx.Profiles[i].Order < idx.Profiles[j].Order })
	return idx, nil
}

func (s *Store) writeIndex(idx Index) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.indexPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.indexPath())
}

// Add saves a new profile's YAML and adds it to the index.
func (s *Store) Add(p Profile, yamlBytes []byte) (Profile, error) {
	if p.ID == "" {
		p.ID = newID()
	}
	if p.Name == "" {
		p.Name = "Unnamed"
	}
	idx, err := s.List()
	if err != nil {
		return Profile{}, err
	}
	p.Order = len(idx.Profiles)
	p.UpdatedAt = time.Now()
	if err := os.WriteFile(s.yamlPath(p.ID), yamlBytes, 0o600); err != nil {
		return Profile{}, err
	}
	idx.Profiles = append(idx.Profiles, p)
	if idx.Active == "" {
		idx.Active = p.ID
	}
	if err := s.writeIndex(idx); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// Update replaces a profile's metadata and YAML.
func (s *Store) Update(p Profile, yamlBytes []byte) (Profile, error) {
	idx, err := s.List()
	if err != nil {
		return Profile{}, err
	}
	found := -1
	for i := range idx.Profiles {
		if idx.Profiles[i].ID == p.ID {
			found = i
			break
		}
	}
	if found < 0 {
		return Profile{}, fmt.Errorf("profile %q not found", p.ID)
	}
	if yamlBytes != nil {
		if err := os.WriteFile(s.yamlPath(p.ID), yamlBytes, 0o600); err != nil {
			return Profile{}, err
		}
	}
	p.UpdatedAt = time.Now()
	p.Order = idx.Profiles[found].Order
	idx.Profiles[found] = p
	if err := s.writeIndex(idx); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// Remove deletes a profile and its YAML.
func (s *Store) Remove(id string) error {
	idx, err := s.List()
	if err != nil {
		return err
	}
	out := idx.Profiles[:0]
	for _, p := range idx.Profiles {
		if p.ID != id {
			out = append(out, p)
		}
	}
	idx.Profiles = out
	if idx.Active == id {
		idx.Active = ""
		if len(idx.Profiles) > 0 {
			idx.Active = idx.Profiles[0].ID
		}
	}
	if err := s.writeIndex(idx); err != nil {
		return err
	}
	_ = os.Remove(s.yamlPath(id))
	return nil
}

// SetActive marks a profile active.
func (s *Store) SetActive(id string) error {
	idx, err := s.List()
	if err != nil {
		return err
	}
	ok := false
	for _, p := range idx.Profiles {
		if p.ID == id {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("profile %q not found", id)
	}
	idx.Active = id
	return s.writeIndex(idx)
}

// Get returns one profile by id.
func (s *Store) Get(id string) (Profile, bool, error) {
	idx, err := s.List()
	if err != nil {
		return Profile{}, false, err
	}
	for _, p := range idx.Profiles {
		if p.ID == id {
			return p, true, nil
		}
	}
	return Profile{}, false, nil
}

// YAML returns a profile's YAML.
func (s *Store) YAML(id string) ([]byte, error) {
	data, err := os.ReadFile(s.yamlPath(id))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ActiveYAML returns the active profile's YAML, or the built-in direct
// configuration when no profile is active.
func (s *Store) ActiveYAML() ([]byte, string, error) {
	idx, err := s.List()
	if err != nil {
		return nil, "", err
	}
	if idx.Active == "" {
		return []byte(DefaultYAML()), "", nil
	}
	data, err := s.YAML(idx.Active)
	if err != nil {
		return nil, idx.Active, err
	}
	return data, idx.Active, nil
}

// Meta is the subscription information a download's headers carry.
type Meta struct {
	UserInfo       *UserInfo
	UpdateInterval int
	HomeURL        string
}

// Fetch downloads a subscription URL and parses its headers.
func Fetch(ctx context.Context, rawURL string) ([]byte, string, Meta, error) {
	var meta Meta
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", meta, err
	}
	req.Header.Set("User-Agent", "clash-go")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", meta, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, "", meta, fmt.Errorf("download %s: %s", rawURL, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, "", meta, err
	}
	name := ""
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if i := strings.Index(cd, "filename="); i >= 0 {
			name = strings.Trim(cd[i+len("filename="):], `"'; `)
		}
	}
	meta = MetaFromHeader(resp.Header)
	return data, name, meta, nil
}

// MetaFromHeader parses subscription headers: subscription-userinfo,
// profile-update-interval (hours) and profile-web-page-url.
func MetaFromHeader(h http.Header) Meta {
	var meta Meta
	if raw := strings.TrimSpace(h.Get("Subscription-Userinfo")); raw != "" {
		ui := ParseUserInfo(raw)
		if ui != nil {
			meta.UserInfo = ui
		}
	}
	if raw := strings.TrimSpace(h.Get("Profile-Update-Interval")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			meta.UpdateInterval = n
		}
	}
	meta.HomeURL = strings.TrimSpace(h.Get("Profile-Web-Page-Url"))
	return meta
}

// ParseUserInfo parses a subscription-userinfo value such as
// "upload=1; download=2; total=3; expire=1700000000". It returns nil when no
// field parses.
func ParseUserInfo(raw string) *UserInfo {
	ui := UserInfo{}
	found := false
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "upload":
			ui.Upload, found = val, true
		case "download":
			ui.Download, found = val, true
		case "total":
			ui.Total, found = val, true
		case "expire":
			ui.Expire, found = val, true
		}
	}
	if !found {
		return nil
	}
	return &ui
}

// DefaultYAML is the profile used when the app has none.
func DefaultYAML() string {
	return "mode: rule\nrules:\n  - MATCH,DIRECT\n"
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Entry is a profile together with its YAML, used to swap a whole store.
type Entry struct {
	Profile
	YAML string
}

// Replace swaps the store's profiles for entries and marks activeID active
// (the first profile when activeID names none of them). A failure leaves the
// previous profiles untouched.
func (s *Store) Replace(entries []Entry, activeID string) error {
	idx := Index{}
	activeOK := false
	for i, e := range entries {
		p := e.Profile
		if p.ID == "" {
			p.ID = newID()
		}
		p.Order = i
		if p.Kind == "" {
			p.Kind = KindCustom
		}
		if p.UpdatedAt.IsZero() {
			p.UpdatedAt = time.Now()
		}
		if err := os.WriteFile(s.yamlPath(p.ID), []byte(e.YAML), 0o600); err != nil {
			return err
		}
		idx.Profiles = append(idx.Profiles, p)
		if p.ID == activeID {
			activeOK = true
		}
	}
	if !activeOK && len(idx.Profiles) > 0 {
		activeID = idx.Profiles[0].ID
	}
	if len(idx.Profiles) == 0 {
		activeID = ""
	}
	idx.Active = activeID
	// Remove YAML files that no longer belong to a profile.
	if old, err := s.List(); err == nil {
		keep := map[string]bool{}
		for _, p := range idx.Profiles {
			keep[p.ID] = true
		}
		for _, p := range old.Profiles {
			if !keep[p.ID] {
				_ = os.Remove(s.yamlPath(p.ID))
			}
		}
	}
	return s.writeIndex(idx)
}

// Move shifts a profile by delta places in the list (negative is earlier) and
// renumbers Order to match.
func (s *Store) Move(id string, delta int) error {
	idx, err := s.List()
	if err != nil {
		return err
	}
	from := -1
	for i := range idx.Profiles {
		if idx.Profiles[i].ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return fmt.Errorf("profile %q not found", id)
	}
	to := from + delta
	if to < 0 {
		to = 0
	}
	if to >= len(idx.Profiles) {
		to = len(idx.Profiles) - 1
	}
	if to == from {
		return nil
	}
	p := idx.Profiles[from]
	idx.Profiles = append(idx.Profiles[:from], idx.Profiles[from+1:]...)
	idx.Profiles = append(idx.Profiles, Profile{})
	copy(idx.Profiles[to+1:], idx.Profiles[to:])
	idx.Profiles[to] = p
	for i := range idx.Profiles {
		idx.Profiles[i].Order = i
	}
	return s.writeIndex(idx)
}
