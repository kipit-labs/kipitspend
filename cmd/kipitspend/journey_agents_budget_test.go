package main

import "testing"

type toolBudget struct{ CategoryID, Category, Amount, Currency, Was string }

// Ana's agent sets limits, told each one it replaced; Bo's can't set the flat's.
func TestJourneyAgentSetsBudget(t *testing.T) {
	h := newAgentsAtHome(t)
	food := byName(t, h.mine.Categories, "expense", "Food")
	var b toolBudget
	h.ana.call("set_budget", map[string]any{"categoryId": food, "amount": "300"}, &b)
	if b != (toolBudget{food, "Food", "300.00", "EUR", ""}) {
		t.Fatalf("set %+v", b)
	}
	h.ana.call("set_budget", map[string]any{"categoryId": food, "amount": "250.50"}, &b)
	if b.Amount != "250.50" || b.Was != "300.00" {
		t.Fatalf("set again %+v", b)
	}
	var overall toolBudget
	h.ana.call("set_budget", map[string]any{"space": h.flat.ID, "amount": "1000"}, &overall)
	if overall != (toolBudget{"", "", "1000.00", "EUR", ""}) {
		t.Fatalf("the flat's, overall %+v", overall)
	}
	var month struct {
		Budgets []struct{ Category, Amount string }
	}
	h.ana.call("month_overview", nil, &month)
	if len(month.Budgets) != 1 || month.Budgets[0].Amount != "250.50" {
		t.Fatalf("budgets %+v", month)
	}

	h.ana.refused("set_budget", map[string]any{"categoryId": food, "amount": "0"}, "invalid amount")
	h.ana.refused("set_budget", map[string]any{"categoryId": byName(t, h.mine.Categories, "income", "Salary"), "amount": "10"}, "spending categories")
	h.bo.refused("set_budget", map[string]any{"space": h.flat.ID, "amount": "1"}, "your role in this space")
	h.bo.refused("set_budget", map[string]any{"space": h.mine.ID, "amount": "1"}, "no such space")
}
