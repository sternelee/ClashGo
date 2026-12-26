package main

import "strings"

// dashCards are the dashboard cards in their default order.
var dashCards = []string{"mode", "traffic", "memory", "overview"}

// dashOrder parses a stored card order, keeping only known cards and
// appending any missing ones in their default order.
func dashOrder(raw string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(dashCards))
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" || seen[name] {
			continue
		}
		known := false
		for _, c := range dashCards {
			if c == name {
				known = true
				break
			}
		}
		if known {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, c := range dashCards {
		if !seen[c] {
			out = append(out, c)
		}
	}
	return out
}

// dashOrderString joins an order back into its stored form.
func dashOrderString(order []string) string { return strings.Join(order, ",") }

// dashMove shifts card by delta places in raw's order and returns the new
// stored order string.
func dashMove(raw, card string, delta int) string {
	order := dashOrder(raw)
	from := -1
	for i, c := range order {
		if c == card {
			from = i
			break
		}
	}
	if from < 0 {
		return dashOrderString(order)
	}
	to := from + delta
	if to < 0 {
		to = 0
	}
	if to >= len(order) {
		to = len(order) - 1
	}
	if to == from {
		return dashOrderString(order)
	}
	cardName := order[from]
	order = append(order[:from], order[from+1:]...)
	order = append(order, "")
	copy(order[to+1:], order[to:])
	order[to] = cardName
	return dashOrderString(order)
}
