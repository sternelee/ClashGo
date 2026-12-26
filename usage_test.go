package main

import (
	"testing"
	"time"
)

func TestUsageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	state := UsageState{Days: []DayUsage{
		{Date: "2026-01-01", Up: 10, Down: 20},
		{Date: "2026-01-03", Up: 5, Down: 5},
	}}
	if err := writeUsageFile(dir, state); err != nil {
		t.Fatalf("write: %v", err)
	}
	got := readUsageFile(dir)
	if len(got.Days) != 2 || got.Days[0].Total() != 30 || got.Days[1].Total() != 10 {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestUsageRangeFillsMissingDays(t *testing.T) {
	state := UsageState{Days: []DayUsage{
		{Date: "2026-01-01", Up: 1, Down: 2},
		{Date: "2026-01-03", Up: 4, Down: 8},
	}}
	today := time.Date(2026, 1, 4, 12, 0, 0, 0, time.UTC)
	days := usageRange(state, today, 5)
	if len(days) != 5 {
		t.Fatalf("days = %d", len(days))
	}
	if days[0].Date != "2025-12-31" || days[0].Total() != 0 {
		t.Fatalf("first day = %+v", days[0])
	}
	if days[1].Total() != 3 || days[2].Total() != 0 || days[3].Total() != 12 || days[4].Date != "2026-01-04" {
		t.Fatalf("days = %+v", days)
	}
	up, down := usageSum(days)
	if up != 5 || down != 10 {
		t.Fatalf("sum = %d/%d", up, down)
	}
}

func TestAddUsageDay(t *testing.T) {
	days := map[string]*DayUsage{}
	addUsageDay(days, "2026-01-01", 10, 20)
	addUsageDay(days, "2026-01-01", 5, 5)
	addUsageDay(days, "2026-01-02", -3, -1)
	if d := days["2026-01-01"]; d.Up != 15 || d.Down != 25 {
		t.Fatalf("day 1 = %+v", d)
	}
	if d := days["2026-01-02"]; d.Up != 0 || d.Down != 0 {
		t.Fatalf("negative deltas not clamped: %+v", d)
	}
}

func TestAddProfileUsage(t *testing.T) {
	profiles := map[string]*ProfileUsage{}
	addProfileUsage(profiles, "p1", 10, 20)
	addProfileUsage(profiles, "p1", 5, 5)
	addProfileUsage(profiles, "", -1, -2)
	if p := profiles["p1"]; p.Up != 15 || p.Down != 25 || p.Total() != 40 {
		t.Fatalf("p1 = %+v", p)
	}
	if p := profiles[""]; p.Up != 0 || p.Down != 0 {
		t.Fatalf("default clamped = %+v", p)
	}
}

func TestUsageByProfileSort(t *testing.T) {
	state := UsageState{Profiles: map[string]ProfileUsage{
		"a":  {Up: 1, Down: 2},
		"b":  {Up: 50, Down: 100},
		"":   {Up: 10, Down: 10},
		"zz": {Up: 1, Down: 1},
	}}
	rows := usageByProfile(state, map[string]string{"a": "Alpha", "b": "Beta"}, "Default")
	if len(rows) != 4 {
		t.Fatalf("rows = %d", len(rows))
	}
	if rows[0].ID != "b" || rows[0].Name != "Beta" || rows[0].Usage.Total() != 150 {
		t.Fatalf("top = %+v", rows[0])
	}
	if rows[1].ID != "" || rows[1].Name != "Default" {
		t.Fatalf("second = %+v", rows[1])
	}
	if rows[3].Name != "zz" {
		t.Fatalf("unknown id name = %q", rows[3].Name)
	}
}
