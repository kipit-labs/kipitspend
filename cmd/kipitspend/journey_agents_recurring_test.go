package main

// AI agents and recurring entries: reading a space's templates and adding one.

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/config"
)

type toolRecurring struct {
	ID, Kind, Amount, Currency, Category, Note, Unit, NextDate, MemberID, RuleID string
	Every                                                                        int
	Paused                                                                       bool
	For                                                                          []string
	Made                                                                         []struct{ ID, Date string }
}

// changed is in with field set to v.
func changed(in map[string]any, field string, v any) map[string]any {
	out := map[string]any{field: v}
	for k, old := range in {
		if k != field {
			out[k] = old
		}
	}
	return out
}

// Ana's agent adds the gym, every 4 weeks since 5 weeks ago: the two entries due are made at once, and only once. An
// agent let in to read lists templates and isn't told how to add one; another account's reaches none.
func TestJourneyAgentRecurring(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	bo := first.join(t, adm, "bo@kipitspend.test", "Bo")
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitspend.test", "Ana").at(app)
	agent := agentHost(t)
	c := app.agent(t, connectAgent(t, ana, agent, "read", "write").Access)

	var mine toolSpace
	c.call("get_space", nil, &mine)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	gym := map[string]any{"kind": "expense", "date": day(-35), "amount": "29.90", "categoryId": byName(t, mine.Categories, "expense", "Leisure"),
		"note": "Gym", "every": 4, "unit": "week"}
	var r toolRecurring
	c.call("add_recurring", gym, &r)
	if r.Amount != "29.90" || r.Currency != "EUR" || r.Category != "Leisure" || r.Every != 4 || r.Unit != "week" || r.NextDate != day(21) {
		t.Fatalf("added %+v", r)
	}
	if len(r.Made) != 2 || r.Made[0].Date != day(-35) || r.Made[1].Date != day(-7) {
		t.Fatalf("made %+v", r.Made)
	}
	var run struct{ Made int }
	want(t, "run", ana.do("POST", ana.mine("/recurring/run"), nil, &run), http.StatusOK)
	var found struct{ Entries []toolEntry }
	c.call("search_entries", map[string]any{"query": "gym"}, &found)
	if run.Made != 0 || len(found.Entries) != 2 || found.Entries[0].ID != r.Made[1].ID {
		t.Fatalf("made again %d, found %+v", run.Made, found)
	}

	var later toolRecurring
	c.call("add_recurring", changed(gym, "date", day(3)), &later)
	if later.Made == nil || len(later.Made) != 0 || later.NextDate != day(3) {
		t.Fatalf("from a later date %+v", later)
	}
	var list struct{ Recurring []toolRecurring }
	c.call("list_recurring", nil, &list)
	if len(list.Recurring) != 2 || list.Recurring[1].ID != r.ID || list.Recurring[1].NextDate != day(21) || list.Recurring[1].Category != "Leisure" {
		t.Fatalf("listed %+v", list)
	}

	for part, in := range map[string]map[string]any{
		"check every":        changed(gym, "every", 0),
		"check unit":         changed(gym, "unit", "year"),
		"at most 2 decimals": changed(gym, "amount", "1.234"),
		"shared space":       changed(gym, "memberId", "someone"),
		"no such space":      changed(gym, "space", "nope"),
	} {
		c.refused("add_recurring", in, part)
	}

	bos := app.agent(t, connectAgent(t, bo.at(app), agent, "read").Access)
	if got := bos.tools(); !slices.Contains(got, "list_recurring") || slices.Contains(got, "add_recurring") {
		t.Errorf("granted to read, tools = %v", got)
	}
	bos.refused("list_recurring", map[string]any{"space": mine.ID}, "no such space")
}

// In a shared space a template has who pays, who it is for and its rule; a viewer's agent lists it and can't add one.
func TestJourneyAgentSharedRecurring(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	ana, bo := first.join(t, adm, "ana@kipitspend.test", "Ana"), first.join(t, adm, "bo@kipitspend.test", "Bo")
	var flat struct{ ID string }
	want(t, "a shared space", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR",
		"members": []map[string]any{{"userId": userID(t, bo), "role": "viewer"}}}, &flat), http.StatusCreated)
	want(t, "a rule", ana.do("POST", "/api/spaces/"+flat.ID+"/rules", map[string]any{"name": "All",
		"brackets": []map[string]int{{"upTo": 0, "bp": 10000}}}, nil), http.StatusCreated)
	app := first.atLocalhost(t, func(*config.Config) {})
	agent := agentHost(t)
	c := app.agent(t, connectAgent(t, ana.at(app), agent, "read", "write").Access)

	var sp toolSpace
	c.call("get_space", map[string]any{"space": flat.ID}, &sp)
	anas, bos, rule := sp.Members[0].ID, sp.Members[1].ID, sp.Rules[0].ID
	today := time.Now().UTC().Format(time.DateOnly)
	power := map[string]any{"space": flat.ID, "kind": "expense", "date": today, "amount": "60", "note": "Power", "every": 1, "unit": "month",
		"categoryId": byName(t, sp.Categories, "expense", "Food"), "memberId": anas, "for": []string{bos}, "ruleId": rule}
	var r toolRecurring
	c.call("add_recurring", power, &r)
	if r.MemberID != anas || r.RuleID != rule || !slices.Equal(r.For, []string{bos}) || len(r.Made) != 1 || r.Made[0].Date != today {
		t.Fatalf("added %+v", r)
	}
	var b struct {
		Balances []struct{ Member, Balance string }
	}
	c.call("get_balances", map[string]any{"space": flat.ID}, &b)
	if len(b.Balances) != 2 || b.Balances[1].Balance != "-60.00" {
		t.Fatalf("bo owes %+v", b)
	}

	// Changed, the expense stays shared by its rule.
	ed := c.edit("update_shared_entry", map[string]any{"space": flat.ID, "id": r.Made[0].ID, "amount": "70"})
	if ed.Now.RuleID != rule || len(ed.Now.Shares) != 2 || ed.Now.Shares[0].Amount != "0.00" || ed.Now.Shares[1].Amount != "70.00" {
		t.Fatalf("by its rule %+v", ed)
	}

	unsaid := changed(power, "note", "Water")
	delete(unsaid, "memberId")
	c.refused("add_recurring", unsaid, "memberId")
	c.refused("add_recurring", changed(power, "kind", "income"), "other kind")
	c.refused("add_recurring", changed(power, "currency", "USD"), "currency")
	c.refused("add_recurring", changed(power, "methodId", "card"), "personal space")

	viewer := app.agent(t, connectAgent(t, bo.at(app), agent, "read", "write").Access)
	viewer.refused("add_recurring", power, "your role in this space")
	var list struct{ Recurring []toolRecurring }
	viewer.call("list_recurring", map[string]any{"space": flat.ID}, &list)
	if len(list.Recurring) != 1 || list.Recurring[0].MemberID != anas || list.Recurring[0].RuleID != rule || len(list.Recurring[0].For) != 1 {
		t.Fatalf("listed %+v", list)
	}
}
