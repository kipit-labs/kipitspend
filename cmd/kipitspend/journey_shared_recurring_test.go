package main

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// Ana pays the family's gym every month and the family owes it all by a rule: her template makes the month's expense
// in the shared space's ledger, shared by the rule. Bo, a viewer, can't add one or set a budget; the space's overview
// reads the expense as any space's.
func TestJourneySharedRecurring(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	var people []struct{ ID, Name string }
	ana.do("GET", "/api/people", nil, &people)
	boID := people[slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })].ID

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "Family", "kind": "other", "currency": "EUR",
		"members": []map[string]any{{"name": "Mum"}, {"userId": boID, "role": "viewer"}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	anaM, mum := g.Members[0].ID, g.Members[1].ID
	var rule struct{ ID string }
	want(t, "rule", ana.do("POST", base+"/rules", map[string]any{"name": "All", "brackets": []map[string]int{{"bp": 10000}}}, &rule),
		http.StatusCreated)
	sport := byName(t, spaceCategories(t, ana, base), "expense", "Leisure")

	today := time.Now().UTC()
	from := today.AddDate(0, 0, -1).Format(time.DateOnly)
	in := map[string]any{"kind": "expense", "date": from, "amount": 3000, "currency": "EUR", "categoryId": sport, "note": "Gym",
		"every": 1, "unit": "month", "memberId": anaM, "for": []string{mum}, "ruleId": rule.ID}
	var tmpl struct{ ID, MemberID, RuleID string }
	want(t, "a template", ana.do("POST", base+"/recurring", in, &tmpl), http.StatusCreated)
	if tmpl.MemberID != anaM || tmpl.RuleID != rule.ID {
		t.Fatalf("template %+v", tmpl)
	}
	want(t, "bo, a viewer", bo.do("POST", base+"/recurring", in, nil), http.StatusForbidden, "forbidden_role")
	for field, bad := range map[string]any{"currency": "USD", "kind": "income", "memberId": "nobody"} {
		wrong := map[string]any{}
		for k, v := range in {
			wrong[k] = v
		}
		wrong[field] = bad
		if field == "currency" {
			wrong["rate"] = "1.1"
		}
		if r := ana.do("POST", base+"/recurring", wrong, nil); r.status != http.StatusBadRequest {
			t.Errorf("%s %v: %d %s", field, bad, r.status, r)
		}
	}

	var run struct{ Made int }
	want(t, "run", ana.do("POST", base+"/recurring/run", nil, &run), http.StatusOK)
	if run.Made != 1 {
		t.Fatalf("made %d", run.Made)
	}
	var ge groupEntries
	want(t, "ledger", bo.do("GET", base+"/ledger", nil, &ge), http.StatusOK)
	if len(ge.Entries) != 1 || ge.Entries[0].MemberID != anaM || len(ge.Entries[0].Shares) != 2 ||
		ge.Entries[0].Shares[1].MemberID != mum || ge.Entries[0].Shares[1].Amount != 3000 {
		t.Fatalf("the gym in the ledger %+v", ge.Entries)
	}

	// Bo, a viewer, goes from the entry to its template and back.
	var its struct {
		Entries []struct{ ID, RecurringID string }
	}
	want(t, "its entries", bo.do("GET", base+"/entries?recurring="+tmpl.ID, nil, &its), http.StatusOK)
	if ge.Entries[0].RecurringID != tmpl.ID || len(its.Entries) != 1 || its.Entries[0].ID != ge.Entries[0].ID {
		t.Fatalf("ledger %+v, the template's %+v", ge.Entries, its.Entries)
	}

	// The space's budgets and overview read the expense as any space's.
	want(t, "budget", ana.do("PUT", base+"/budgets", map[string]any{"categoryId": "", "monthLimit": 10000}, nil), http.StatusNoContent)
	want(t, "bo's budget", bo.do("PUT", base+"/budgets", map[string]any{"categoryId": "", "monthLimit": 1}, nil),
		http.StatusForbidden, "forbidden_role")
	var ov struct {
		Months []struct{ Expense int64 }
	}
	want(t, "overview", bo.do("GET", base+"/overview?month="+from[:7], nil, &ov), http.StatusOK)
	if ov.Months[len(ov.Months)-1].Expense != 3000 {
		t.Fatalf("overview %+v", ov)
	}
}
