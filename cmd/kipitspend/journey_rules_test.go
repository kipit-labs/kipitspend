package main

import (
	"net/http"
	"testing"
)

type ruleJSON struct {
	ID, Name string
	Default  bool
	Brackets []struct{ UpTo, BP int64 }
}

// Ana pays her family's meals with meal vouchers: a "Meals" rule says the family owes half up to 25 €, all above. A
// 40 € dinner for Mum is 27.50 € she owes. Bo, no member, gets 404 on every rule route.
func TestJourneyRules(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/groups", map[string]any{"name": "Family", "kind": "other", "currency": "EUR",
		"members": []map[string]any{{"name": "Mum"}}}, &g), http.StatusCreated)
	anaM, mum := g.Members[0].ID, g.Members[1].ID
	base := "/api/groups/" + g.ID
	var cats []struct{ ID string }
	ana.do("GET", base+"/categories", nil, &cats)

	meals := map[string]any{"name": "Meals", "default": true, "brackets": []map[string]int64{{"upTo": 2500, "bp": 5000}, {"upTo": 0, "bp": 10000}}}
	var r ruleJSON
	want(t, "add the rule", ana.do("POST", base+"/rules", meals, &r), http.StatusCreated)
	want(t, "no open bracket", ana.do("POST", base+"/rules", map[string]any{"name": "x", "brackets": []map[string]int64{{"upTo": 5, "bp": 1}}}, nil),
		http.StatusBadRequest, "invalid_rule")
	var rs []ruleJSON
	want(t, "rules", ana.do("GET", base+"/rules", nil, &rs), http.StatusOK)
	if len(rs) != 1 || rs[0].ID != r.ID || !rs[0].Default || rs[0].Brackets[0].UpTo != 2500 || rs[0].Brackets[1].BP != 10000 {
		t.Fatalf("rules %+v", rs)
	}

	dinner := map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 4000, "categoryId": cats[0].ID, "memberId": anaM,
		"ruleId": r.ID, "for": []string{mum}}
	var e struct {
		ID, RuleID string
		Shares     []struct {
			MemberID string
			Amount   int64
		}
	}
	want(t, "dinner", ana.do("POST", base+"/entries", dinner, &e), http.StatusCreated)
	if e.RuleID != r.ID || len(e.Shares) != 2 || e.Shares[0].Amount != 1250 || e.Shares[1].MemberID != mum || e.Shares[1].Amount != 2750 {
		t.Fatalf("dinner %+v", e)
	}
	fromPot := map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 4000, "categoryId": cats[0].ID, "ruleId": r.ID}
	want(t, "from the pot", ana.do("POST", base+"/entries", fromPot, nil), http.StatusBadRequest, "rule_needs_payer")
	var ge groupEntries
	want(t, "entries", ana.do("GET", base+"/entries", nil, &ge), http.StatusOK)
	if b := ge.Summary.Balances; b[0].Balance != 2750 || b[1].Balance != -2750 {
		t.Fatalf("balances %+v", b)
	}

	// Bo is no member: every rule route is 404.
	for _, c := range [][3]string{
		{"GET", base + "/rules", ""}, {"POST", base + "/rules", `{"name":"Spy","brackets":[{"upTo":0,"bp":0}]}`},
		{"PUT", base + "/rules/" + r.ID, `{"name":"Spy","brackets":[{"upTo":0,"bp":0}]}`}, {"DELETE", base + "/rules/" + r.ID, ""},
	} {
		var body any
		if c[2] != "" {
			body = c[2]
		}
		want(t, "bo "+c[0]+" "+c[1], bo.do(c[0], c[1], body, nil), http.StatusNotFound, "not_found")
	}

	meals["name"], meals["default"] = "Meal vouchers", false
	want(t, "rename", ana.do("PUT", base+"/rules/"+r.ID, meals, &r), http.StatusOK)
	if r.Name != "Meal vouchers" || r.Default {
		t.Fatalf("renamed %+v", r)
	}
	want(t, "delete", ana.do("DELETE", base+"/rules/"+r.ID, nil, nil), http.StatusNoContent)
	want(t, "deleted", ana.do("PUT", base+"/rules/"+r.ID, meals, nil), http.StatusNotFound, "not_found")
	want(t, "entries after", ana.do("GET", base+"/entries", nil, &ge), http.StatusOK)
	if len(ge.Entries) != 1 || ge.Entries[0].Shares[1].Amount != 2750 {
		t.Fatalf("the dinner keeps its shares: %+v", ge.Entries)
	}
}
