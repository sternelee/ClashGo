package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// DayUsage is the traffic recorded on one calendar day (local time).
type DayUsage struct {
	Date string `json:"date"` // 2006-01-02
	Up   int64  `json:"up"`
	Down int64  `json:"down"`
}

// ProfileUsage is traffic attributed to one profile (the one active when the
// core carried it). The empty id is the built-in default profile.
type ProfileUsage struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

// Total returns the profile's total bytes.
func (p ProfileUsage) Total() int64 { return p.Up + p.Down }

// UsageState is the persisted daily traffic history, newest last, and the
// totals attributed per profile.
type UsageState struct {
	Days     []DayUsage              `json:"days"`
	Profiles map[string]ProfileUsage `json:"profiles,omitempty"`
}

// Total returns a day's total bytes.
func (d DayUsage) Total() int64 { return d.Up + d.Down }

func (a *App) usagePath() string { return filepath.Join(a.dir, "usage.json") }

// readUsageFile loads a usage history from dir, returning an empty state when
// the file is missing or unreadable.
func readUsageFile(dir string) UsageState {
	state := UsageState{}
	if data, err := os.ReadFile(filepath.Join(dir, "usage.json")); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	sort.SliceStable(state.Days, func(i, j int) bool { return state.Days[i].Date < state.Days[j].Date })
	return state
}

// writeUsageFile writes a usage history to dir atomically.
func writeUsageFile(dir string, state UsageState) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "usage.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "usage.json"))
}

// addUsageDay adds deltas to a day's record in days.
func addUsageDay(days map[string]*DayUsage, date string, up, down int64) {
	if up < 0 {
		up = 0
	}
	if down < 0 {
		down = 0
	}
	d, ok := days[date]
	if !ok {
		d = &DayUsage{Date: date}
		days[date] = d
	}
	d.Up += up
	d.Down += down
}

// usageRange returns the n days ending at today (inclusive), oldest first,
// with missing days filled in as zero.
func usageRange(state UsageState, today time.Time, n int) []DayUsage {
	byDate := make(map[string]DayUsage, len(state.Days))
	for _, d := range state.Days {
		byDate[d.Date] = d
	}
	out := make([]DayUsage, 0, n)
	for i := n - 1; i >= 0; i-- {
		date := today.AddDate(0, 0, -i).Format("2006-01-02")
		d := byDate[date]
		d.Date = date
		out = append(out, d)
	}
	return out
}

// loadUsage reads the usage history from disk into the store and signal.
func (a *App) loadUsage() {
	state := readUsageFile(a.dir)
	a.usageMu.Lock()
	a.usageDays = map[string]*DayUsage{}
	for i := range state.Days {
		d := state.Days[i]
		a.usageDays[d.Date] = &d
	}
	a.usageProfiles = map[string]*ProfileUsage{}
	for id, p := range state.Profiles {
		v := p
		a.usageProfiles[id] = &v
	}
	a.usageMu.Unlock()
	a.usage.Set(state)
}

// recordUsage adds the deltas since the last sample to today's total and
// persists the history. Called from trafficLoop with the core's totals.
func (a *App) recordUsage(upTotal, downTotal int64) {
	a.usageMu.Lock()
	defer a.usageMu.Unlock()
	upDelta := upTotal - a.usagePrevUp
	downDelta := downTotal - a.usagePrevDown
	if upDelta < 0 {
		upDelta = 0
	}
	if downDelta < 0 {
		downDelta = 0
	}
	a.usagePrevUp, a.usagePrevDown = upTotal, downTotal
	if upDelta == 0 && downDelta == 0 {
		return
	}
	if a.usageDays == nil {
		a.usageDays = map[string]*DayUsage{}
	}
	if a.usageProfiles == nil {
		a.usageProfiles = map[string]*ProfileUsage{}
	}
	addUsageDay(a.usageDays, time.Now().Format("2006-01-02"), upDelta, downDelta)
	addProfileUsage(a.usageProfiles, a.usageActive, upDelta, downDelta)
	state := a.usageSnapshotLocked()
	_ = writeUsageFile(a.dir, state)
	a.cx.Post(func() { a.usage.Set(state) })
}

// usageSnapshotLocked copies the days sorted by date and the per-profile
// totals; callers hold usageMu.
func (a *App) usageSnapshotLocked() UsageState {
	days := make([]DayUsage, 0, len(a.usageDays))
	for _, d := range a.usageDays {
		days = append(days, *d)
	}
	sort.SliceStable(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	// Keep a bound on history: 120 days is plenty for the charts.
	if len(days) > 120 {
		days = days[len(days)-120:]
	}
	profiles := map[string]ProfileUsage{}
	for id, p := range a.usageProfiles {
		profiles[id] = *p
	}
	return UsageState{Days: days, Profiles: profiles}
}

// setUsageActive records which profile traffic is attributed to.
func (a *App) setUsageActive(id string) {
	a.usageMu.Lock()
	a.usageActive = id
	a.usageMu.Unlock()
}

// addProfileUsage adds deltas to a profile's total.
func addProfileUsage(profiles map[string]*ProfileUsage, id string, up, down int64) {
	if up < 0 {
		up = 0
	}
	if down < 0 {
		down = 0
	}
	p, ok := profiles[id]
	if !ok {
		p = &ProfileUsage{}
		profiles[id] = p
	}
	p.Up += up
	p.Down += down
}

// ProfileUsageRow is one line of the Usage page's per-profile breakdown.
type ProfileUsageRow struct {
	ID    string
	Name  string
	Usage ProfileUsage
}

// usageByProfile returns the per-profile totals sorted by total traffic,
// largest first, with names resolved through names (the empty id shows as
// fallbackName).
func usageByProfile(state UsageState, names map[string]string, fallbackName string) []ProfileUsageRow {
	out := make([]ProfileUsageRow, 0, len(state.Profiles))
	for id, u := range state.Profiles {
		name := names[id]
		if name == "" {
			if id == "" {
				name = fallbackName
			} else {
				name = id
			}
		}
		out = append(out, ProfileUsageRow{ID: id, Name: name, Usage: u})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ti, tj := out[i].Usage.Total(), out[j].Usage.Total(); ti != tj {
			return ti > tj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// usageLastDays returns the last n days ending today, oldest first, with
// missing days filled in as zero.
func (a *App) usageLastDays(n int) []DayUsage {
	return usageRange(a.usage.Get(), time.Now(), n)
}

// usageSum totals a slice of days.
func usageSum(days []DayUsage) (up, down int64) {
	for _, d := range days {
		up += d.Up
		down += d.Down
	}
	return up, down
}

var _ = core.NewSignal[int]

// clearUsage wipes the recorded traffic history and its file.
func (a *App) clearUsage() {
	a.usageMu.Lock()
	a.usageDays = map[string]*DayUsage{}
	a.usageProfiles = map[string]*ProfileUsage{}
	state := UsageState{}
	_ = writeUsageFile(a.dir, state)
	a.usageMu.Unlock()
	a.usage.Set(state)
	a.notice.Set(a.t("Usage history cleared"))
}
