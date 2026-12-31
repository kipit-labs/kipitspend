package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Ana names how she pays, puts it on an entry and a template, and archives one: the entries keep it. Another account
// can neither change her methods nor put them on its entries.
func TestJourneyMethods(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")

	type method struct {
		ID, Name, Icon string
		Position       int
		Archived       bool
	}
	var card, cash method
	want(t, "card", ana.do("POST", "/api/payment-methods", map[string]string{"name": " Card "}, &card), http.StatusCreated)
	want(t, "cash", ana.do("POST", "/api/payment-methods", map[string]string{"name": "Cash", "icon": "banknote"}, &cash), http.StatusCreated)
	if card.Name != "Card" || card.Icon != "credit-card" || cash.Icon != "banknote" || cash.Position != 1 {
		t.Fatalf("created %+v %+v", card, cash)
	}
	want(t, "same name", ana.do("POST", "/api/payment-methods", map[string]string{"name": "CASH"}, nil), http.StatusConflict, "name_taken")
	want(t, "no name", ana.do("POST", "/api/payment-methods", map[string]string{"name": " "}, nil), http.StatusBadRequest, "invalid_method")

	want(t, "unknown icon", ana.do("POST", "/api/payment-methods", map[string]string{"name": "Gold", "icon": "gold"}, nil), http.StatusBadRequest, "invalid_method")

	food := byName(t, mustCategories(t, ana), "expense", "Food")
	in := map[string]any{"kind": "expense", "date": time.Now().UTC().Format(time.DateOnly), "amount": 900, "currency": "EUR",
		"categoryId": food, "note": "Lunch", "methodId": card.ID}
	want(t, "add", ana.do("POST", ana.mine("/entries"), in, nil), http.StatusCreated)
	var page struct {
		Entries []struct{ MethodID string }
	}
	want(t, "list", ana.do("GET", ana.mine("/entries"), nil, &page), http.StatusOK)
	if len(page.Entries) != 1 || page.Entries[0].MethodID != card.ID {
		t.Fatalf("entries %+v", page.Entries)
	}
	tmpl := map[string]any{"kind": "expense", "date": "2026-01-01", "amount": 1500, "currency": "EUR", "categoryId": food,
		"note": "Gym", "methodId": card.ID, "every": 1, "unit": "month"}
	var r struct{ MethodID string }
	want(t, "template", ana.do("POST", ana.mine("/recurring"), tmpl, &r), http.StatusCreated)
	if r.MethodID != card.ID {
		t.Fatalf("template %+v", r)
	}
	want(t, "run", ana.do("POST", ana.mine("/recurring/run"), nil, nil), http.StatusOK)
	want(t, "made", ana.do("GET", ana.mine("/entries?q=gym"), nil, &page), http.StatusOK)
	if len(page.Entries) == 0 || page.Entries[0].MethodID != card.ID {
		t.Fatalf("made %+v", page.Entries)
	}

	// The admin, another account.
	want(t, "admin renames", adm.do("PATCH", "/api/payment-methods/"+card.ID, map[string]string{"name": "Mine"}, nil), http.StatusNotFound, "not_found")
	in["categoryId"] = byName(t, mustCategories(t, adm), "expense", "Food")
	r1 := adm.do("POST", adm.mine("/entries"), in, nil)
	want(t, "admin uses it", r1, http.StatusBadRequest, "invalid_entry")
	if !strings.Contains(r1.String(), `"field":"method"`) {
		t.Fatalf("admin uses it: %s", r1)
	}
	tmpl["categoryId"] = in["categoryId"]
	want(t, "admin's template", adm.do("POST", adm.mine("/recurring"), tmpl, nil), http.StatusBadRequest, "invalid_entry")
	var list []method
	want(t, "admin lists", adm.do("GET", "/api/payment-methods", nil, &list), http.StatusOK)
	if len(list) != 0 {
		t.Fatalf("admin sees %+v", list)
	}

	want(t, "archive", ana.do("PATCH", "/api/payment-methods/"+card.ID, map[string]bool{"archived": true}, &card), http.StatusOK)
	want(t, "rename", ana.do("PATCH", "/api/payment-methods/"+cash.ID, map[string]string{"name": "Coins", "icon": "wallet"}, &cash), http.StatusOK)
	want(t, "rename onto", ana.do("PATCH", "/api/payment-methods/"+cash.ID, map[string]string{"name": "card"}, nil), http.StatusConflict, "name_taken")
	want(t, "list", ana.do("GET", "/api/payment-methods", nil, &list), http.StatusOK)
	if len(list) != 2 || !list[0].Archived || list[0].Name != "Card" || list[1].Name != "Coins" || list[1].Icon != "wallet" || list[1].Archived {
		t.Fatalf("methods %+v", list)
	}
	ana.do("GET", ana.mine("/entries?q=lunch"), nil, &page)
	if len(page.Entries) != 1 || page.Entries[0].MethodID != card.ID {
		t.Fatalf("archived, the entry keeps it: %+v", page.Entries)
	}
}
