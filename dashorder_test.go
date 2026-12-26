package main

import (
	"reflect"
	"testing"
)

func TestDashOrderNormalizes(t *testing.T) {
	if got := dashOrder(""); !reflect.DeepEqual(got, []string{"mode", "traffic", "memory", "overview"}) {
		t.Fatalf("empty order = %v", got)
	}
	if got := dashOrder("memory,unknown,mode,memory"); !reflect.DeepEqual(got, []string{"memory", "mode", "traffic", "overview"}) {
		t.Fatalf("partial order = %v", got)
	}
}

func TestDashMove(t *testing.T) {
	raw := "mode,traffic,memory,overview"
	if got := dashMove(raw, "traffic", -1); got != "traffic,mode,memory,overview" {
		t.Fatalf("move up = %q", got)
	}
	if got := dashMove(raw, "mode", 2); got != "traffic,memory,mode,overview" {
		t.Fatalf("move down 2 = %q", got)
	}
	if got := dashMove(raw, "mode", -5); got != raw {
		t.Fatalf("clamp start = %q", got)
	}
	if got := dashMove(raw, "overview", 99); got != raw {
		t.Fatalf("clamp end = %q", got)
	}
}
