package main

import "testing"

type editedEntry struct {
	Was, Now struct {
		toolEntry
		Kind, CategoryID, RuleID, ToMemberID string
		Shares                               []struct{ MemberID, Amount string }
	}
}

// edit calls an update tool, for what it answers.
func (c mcpClient) edit(tool string, in map[string]any) (ed editedEntry) {
	c.t.Helper()
	c.call(tool, in, &ed)
	return ed
}

// Ana's agent fixes an entry of hers: what it doesn't name stays, and it is told what was there.
func TestJourneyAgentEditsEntry(t *testing.T) {
	h := newAgentsAtHome(t)
	food, salary := byName(t, h.mine.Categories, "expense", "Food"), byName(t, h.mine.Categories, "income", "Salary")
	var e toolEntry
	h.ana.call("add_entry", map[string]any{"kind": "expense", "date": "2026-11-04", "amount": "15.50", "currency": "USD", "rate": "0.9",
		"categoryId": food, "note": "Ramen"}, &e)
	ed := h.ana.edit("update_entry", map[string]any{"id": e.ID, "amount": "20"})
	if ed.Was.Amount != "15.50" || ed.Now.Amount != "20.00" || ed.Now.HomeAmount != "18.00" || ed.Now.Note != "Ramen" || ed.Now.Date != "2026-11-04" {
		t.Fatalf("the amount %+v", ed)
	}
	// Another currency reads the same figure in it, never its minor units.
	h.ana.refused("update_entry", map[string]any{"id": e.ID, "currency": "GBP"}, "needs a rate")
	ed = h.ana.edit("update_entry", map[string]any{"id": e.ID, "currency": "JPY", "rate": "0.01", "amount": "2000", "note": ""})
	if ed.Now.Amount != "2000" || ed.Now.HomeAmount != "20.00" || ed.Now.Note != "" {
		t.Fatalf("in yen %+v", ed)
	}
	ed = h.ana.edit("update_entry", map[string]any{"id": e.ID, "currency": "EUR"})
	if ed.Now.Amount != "2000.00" || ed.Now.HomeAmount != "2000.00" {
		t.Fatalf("in euros %+v", ed)
	}
	h.ana.refused("update_entry", map[string]any{"id": e.ID, "kind": "income"}, "other kind")
	ed = h.ana.edit("update_entry", map[string]any{"id": e.ID, "kind": "income", "categoryId": salary})
	if ed.Was.Kind != "expense" || ed.Now.Kind != "income" || ed.Now.Category != "Salary" || ed.Was.Category != "Food" {
		t.Fatalf("an income %+v", ed)
	}

	h.bo.refused("update_entry", map[string]any{"id": e.ID, "amount": "1"}, "no such entry")
	h.ana.refused("update_entry", map[string]any{"id": "01MACPY4GBTJA8WPJ5J670RS0D", "amount": "1"}, "no such entry")
	var found struct{ Entries []toolEntry }
	h.bo.call("search_entries", nil, &found)
	if len(found.Entries) != 0 {
		t.Fatalf("bo has %+v", found)
	}
}

// In the flat, an edit keeps who the expense was for; Bo's agent, a viewer's, can't make one.
func TestJourneyAgentEditsSharedEntry(t *testing.T) {
	h := newAgentsAtHome(t)
	anas, bos, food := h.flat.Members[0].ID, h.flat.Members[1].ID, byName(t, h.flat.Categories, "expense", "Food")
	var e struct{ ID string }
	h.ana.call("add_shared_entry", map[string]any{"space": h.flat.ID, "kind": "spent", "date": "2026-11-03", "amount": "10", "memberId": anas,
		"categoryId": food, "for": []string{bos}, "note": "Dinner"}, &e)
	ed := h.ana.edit("update_shared_entry", map[string]any{"space": h.flat.ID, "id": e.ID, "amount": "12"})
	if ed.Was.Amount != "10.00" || ed.Now.Amount != "12.00" || ed.Now.Note != "Dinner" || ed.Now.MemberID != anas ||
		len(ed.Now.Shares) != 1 || ed.Now.Shares[0].MemberID != bos || ed.Now.Shares[0].Amount != "12.00" {
		t.Fatalf("the amount %+v", ed)
	}
	ed = h.ana.edit("update_shared_entry", map[string]any{"space": h.flat.ID, "id": e.ID, "for": []string{}, "memberId": ""})
	if len(ed.Now.Shares) != 2 || ed.Now.MemberID != "" {
		t.Fatalf("for all, by the pot %+v", ed)
	}

	var pay struct{ ID string }
	h.ana.call("add_shared_entry", map[string]any{"space": h.flat.ID, "kind": "transfer", "date": "2026-11-04", "amount": "5", "memberId": bos, "toMemberId": anas}, &pay)
	ed = h.ana.edit("update_shared_entry", map[string]any{"space": h.flat.ID, "id": pay.ID, "date": "2026-11-05", "memberId": anas, "toMemberId": bos})
	if ed.Now.Kind != "transfer" || ed.Now.Date != "2026-11-05" || ed.Now.ToMemberID != bos || ed.Was.ToMemberID != anas {
		t.Fatalf("the transfer %+v", ed)
	}

	edit := map[string]any{"space": h.flat.ID, "id": e.ID, "amount": "1"}
	h.bo.refused("update_shared_entry", edit, "your role in this space")
	h.ana.refused("update_shared_entry", changed(edit, "id", "01MACPY4GBTJA8WPJ5J670RS0D"), "no such entry")
	h.ana.refused("update_shared_entry", changed(edit, "space", h.mine.ID), "personal")
	h.ana.refused("update_entry", map[string]any{"id": e.ID, "amount": "1"}, "no such entry")
}
