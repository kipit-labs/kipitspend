package main

import (
	"net/http"
	"testing"
)

type categoryRuleJSON struct{ ID, Note, CategoryID string }

type moveJSON struct {
	EntryID string `json:"entryId"`
	From    string `json:"from"`
	To      string `json:"to"`
	Note    string `json:"note"`
}

// Ana writes two rules: the first that fits names the category of an imported line. She tries them on what she added
// before, and moves one entry of the two shown. The rule of an archived category waits.
func TestJourneyCategoryRules(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	cs := mustCategories(t, ana)
	food, home, other := byName(t, cs, "expense", "Food"), byName(t, cs, "expense", "Housing"), byName(t, cs, "expense", "Other")
	base := ana.mine("/category-rules")

	add := func(note, category string) string {
		t.Helper()
		var r categoryRuleJSON
		want(t, "add "+note, ana.do("POST", base, map[string]string{"note": note, "categoryId": category}, &r), http.StatusCreated)
		return r.ID
	}
	market := add("Market", food)
	garden := add("garden market", home)
	want(t, "no text", ana.do("POST", base, map[string]string{"note": " ", "categoryId": food}, nil), http.StatusBadRequest, "invalid_category_rule")
	want(t, "someone else's category", adm.do("POST", adm.mine("/category-rules"), map[string]string{"note": "x", "categoryId": food}, nil),
		http.StatusBadRequest, "invalid_category_rule")

	guess := func() string {
		t.Helper()
		var checked []struct{ CategoryID string }
		want(t, "check", ana.do("POST", ana.mine("/imports/check"), map[string]any{"rows": []map[string]any{
			{"date": "2026-11-02", "kind": "expense", "amount": 350, "note": "CB 12 GARDEN  MARKET"}}}, &checked), http.StatusOK)
		return checked[0].CategoryID
	}
	if got := guess(); got != food {
		t.Fatalf("first rule: %s", got)
	}
	want(t, "half an order", ana.do("PUT", base+"/order", map[string]any{"ids": []string{garden}}, nil), http.StatusBadRequest, "invalid_order")
	want(t, "order", ana.do("PUT", base+"/order", map[string]any{"ids": []string{garden, market}}, nil), http.StatusNoContent)
	if got := guess(); got != home {
		t.Fatalf("once reordered: %s", got)
	}

	for note, category := range map[string]string{"Night market": other, "garden market": food, "bakery": other} {
		want(t, note, ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-11-02", "amount": 350,
			"currency": "EUR", "categoryId": category, "note": note}, nil), http.StatusCreated)
	}
	var past []moveJSON
	want(t, "past", ana.do("GET", base+"/past", nil, &past), http.StatusOK)
	if len(past) != 2 || past[0].Note != "Night market" || past[0].To != food || past[1].From != food || past[1].To != home {
		t.Fatalf("past %+v", past)
	}
	var done struct{ Moved int }
	want(t, "move one", ana.do("POST", base+"/past", map[string]any{"moves": past[:1]}, &done), http.StatusOK)
	if done.Moved != 1 {
		t.Fatalf("moved %d", done.Moved)
	}
	want(t, "past again", ana.do("GET", base+"/past", nil, &past), http.StatusOK)
	if len(past) != 1 || past[0].Note != "garden market" {
		t.Fatalf("past again %+v", past)
	}

	want(t, "archive", ana.do("PATCH", ana.mine("/categories/"+home), map[string]any{"archived": true}, nil), http.StatusOK)
	if got := guess(); got != food {
		t.Fatalf("an archived category's rule: %s", got)
	}
	want(t, "delete", ana.do("DELETE", base+"/"+garden, nil, nil), http.StatusNoContent)
	want(t, "again", ana.do("DELETE", base+"/"+garden, nil, nil), http.StatusNotFound, "not_found")
	var rs []categoryRuleJSON
	want(t, "rules", ana.do("GET", base, nil, &rs), http.StatusOK)
	if len(rs) != 1 || rs[0].Note != "Market" {
		t.Fatalf("rules %+v", rs)
	}
}
