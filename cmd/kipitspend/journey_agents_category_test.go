package main

import "testing"

// Ana's agent adds a category it then files an expense under; Bo's can't add one to the flat.
func TestJourneyAgentAddsCategory(t *testing.T) {
	h := newAgentsAtHome(t)
	var c category
	h.ana.call("add_category", map[string]any{"kind": "expense", "name": "Climbing", "icon": "dumbbell"}, &c)
	if c.ID == "" || c.Name != "Climbing" || c.Kind != "expense" {
		t.Fatalf("added %+v", c)
	}
	var e toolEntry
	h.ana.call("add_entry", map[string]any{"kind": "expense", "date": "2026-11-03", "amount": "15", "categoryId": c.ID}, &e)
	if e.Category != "Climbing" {
		t.Fatalf("filed under %+v", e)
	}
	h.ana.call("add_category", map[string]any{"space": h.flat.ID, "kind": "income", "name": "Deposit"}, &c)

	h.ana.refused("add_category", map[string]any{"kind": "expense", "name": "Climbing"}, "has this name")
	h.ana.refused("add_category", map[string]any{"kind": "expense", "name": "Rockets", "icon": "rocket"}, "unknown icon")
	h.ana.refused("add_category", map[string]any{"kind": "expense", "name": " "}, "needs a kind, a name")
	h.bo.refused("add_category", map[string]any{"space": h.flat.ID, "kind": "expense", "name": "Snacks"}, "your role in this space")
	h.bo.refused("add_category", map[string]any{"space": h.mine.ID, "kind": "expense", "name": "Snacks"}, "no such space")
}
