package main

import (
	"net/http"
	"slices"
	"testing"
)

type category struct {
	ID, Kind, Name, Icon, Colour string
	Archived, Other              bool
}

type entry struct {
	ID, Kind, Date, Currency, Rate, CategoryID, Note string
	Amount, HomeAmount                               int64
}

type totals struct{ Income, Expense int64 }

// byName is the id of the category of kind named name.
func byName(t *testing.T, cs []category, kind, name string) string {
	t.Helper()
	i := slices.IndexFunc(cs, func(c category) bool { return c.Kind == kind && c.Name == name })
	if i < 0 {
		t.Fatalf("no %s category %q in %+v", kind, name, cs)
	}
	return cs[i].ID
}

// A person sets their home currency, adds entries in it and in another, sees the month, edits, deletes and undoes;
// another account, an admin, can't read or change any of it.
func TestJourneyMoney(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	want(t, "French", ana.do("PATCH", "/api/me", map[string]string{"language": "fr"}, nil), http.StatusOK)

	var me struct{ HomeCurrency string }
	want(t, "home currency", ana.do("PATCH", "/api/me", map[string]string{"homeCurrency": "GBP"}, &me), http.StatusOK)
	if ana.do("GET", "/api/me", nil, &me); me.HomeCurrency != "GBP" {
		t.Fatalf("home currency %q", me.HomeCurrency)
	}

	var cs []category
	want(t, "categories", ana.do("GET", ana.mine("/categories"), nil, &cs), http.StatusOK)
	if len(cs) != 14 {
		t.Fatalf("seeded %d", len(cs))
	}
	food, salary := byName(t, cs, "expense", "Restaurants"), byName(t, cs, "income", "Salaire")

	var lunch, trip, pay entry
	want(t, "lunch", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-12-03", "amount": 1250,
		"currency": "GBP", "categoryId": food, "note": "Lunch"}, &lunch), http.StatusCreated)
	want(t, "in euros", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-12-04", "amount": 10000,
		"currency": "EUR", "rate": "0.85", "categoryId": food, "note": "Paris"}, &trip), http.StatusCreated)
	want(t, "pay", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "income", "date": "2026-12-01", "amount": 300000,
		"currency": "GBP", "categoryId": salary}, &pay), http.StatusCreated)
	if trip.HomeAmount != 8500 || trip.Rate != "0.85" || lunch.HomeAmount != 1250 {
		t.Fatalf("entries %+v %+v", lunch, trip)
	}
	var rate struct{ Rate string }
	want(t, "last rate", ana.do("GET", "/api/rates/last?from=EUR&to=GBP", nil, &rate), http.StatusOK)
	if rate.Rate != "0.85" {
		t.Fatalf("last rate %q", rate.Rate)
	}
	want(t, "no rate", ana.do("GET", "/api/rates/last?from=USD&to=GBP", nil, nil), http.StatusNotFound, "not_found")

	want(t, "wrong kind", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "income", "date": "2026-12-01", "amount": 1,
		"currency": "GBP", "categoryId": food}, nil), http.StatusBadRequest, "category_kind_mismatch")
	want(t, "too many decimals", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-12-01",
		"amount": 1.5, "currency": "GBP", "categoryId": food}, nil), http.StatusBadRequest, "invalid")
	want(t, "locked", ana.do("PATCH", "/api/me", map[string]string{"homeCurrency": "EUR"}, nil), http.StatusConflict,
		"home_currency_locked")

	var page struct {
		Entries []entry
		Totals  totals
		Next    string
	}
	want(t, "december", ana.do("GET", ana.mine("/entries?month=2026-12&kind=expense"), nil, &page), http.StatusOK)
	if len(page.Entries) != 2 || page.Entries[0].ID != trip.ID || page.Totals != (totals{Expense: 9750}) || page.Next != "" {
		t.Fatalf("page %+v", page)
	}
	want(t, "search", ana.do("GET", ana.mine("/entries?q=PARIS"), nil, &page), http.StatusOK)
	if len(page.Entries) != 1 || page.Entries[0].ID != trip.ID {
		t.Fatalf("search %+v", page)
	}

	var o struct {
		Month, Currency string
		Months          []struct {
			Month           string
			Income, Expense int64
		}
		ByCategory []struct {
			CategoryID string
			Amount     int64
		}
		Latest []entry
	}
	want(t, "overview", ana.do("GET", ana.mine("/overview?month=2026-12"), nil, &o), http.StatusOK)
	if o.Currency != "GBP" || len(o.Months) != 6 || o.Months[5].Income != 300000 || o.Months[5].Expense != 9750 ||
		len(o.ByCategory) != 1 || o.ByCategory[0].CategoryID != food || len(o.Latest) != 3 {
		t.Fatalf("overview %+v", o)
	}

	// The admin, another account, gets none of it.
	put := map[string]any{"kind": "expense", "date": "2026-12-03", "amount": 1, "currency": "EUR", "categoryId": food}
	want(t, "admin replaces", adm.do("PUT", adm.mine("/entries/")+lunch.ID, put, nil), http.StatusBadRequest, "invalid_entry")
	adm.do("GET", adm.mine("/categories"), nil, &cs)
	put["categoryId"] = byName(t, cs, "expense", "Food")
	want(t, "admin replaces with theirs", adm.do("PUT", adm.mine("/entries/")+lunch.ID, put, nil), http.StatusNotFound, "not_found")
	want(t, "admin deletes", adm.do("DELETE", adm.mine("/entries/")+lunch.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "admin edits a category", adm.do("PATCH", adm.mine("/categories/")+food, map[string]string{"name": "Mine"}, nil),
		http.StatusNotFound, "not_found")
	want(t, "admin orders", adm.do("PUT", adm.mine("/categories/order"), map[string]any{"kind": "income", "ids": []string{salary}}, nil),
		http.StatusBadRequest, "invalid_order")
	want(t, "admin's rate", adm.do("GET", "/api/rates/last?from=EUR&to=GBP", nil, nil), http.StatusNotFound, "not_found")
	want(t, "admin lists", adm.do("GET", adm.mine("/entries"), nil, &page), http.StatusOK)
	if len(page.Entries) != 0 || page.Totals != (totals{}) {
		t.Fatalf("admin sees %+v", page)
	}
	want(t, "admin's overview", adm.do("GET", adm.mine("/overview?month=2026-12"), nil, &o), http.StatusOK)
	if len(o.Latest) != 0 || o.Months[5].Expense != 0 {
		t.Fatalf("admin's overview %+v", o)
	}

	// Edit, delete, undo.
	put = map[string]any{"kind": "expense", "date": "2026-12-03", "amount": 1300, "currency": "GBP", "categoryId": food, "note": "Lunch"}
	want(t, "edit", ana.do("PUT", ana.mine("/entries/")+lunch.ID, put, &lunch), http.StatusOK)
	want(t, "delete", ana.do("DELETE", ana.mine("/entries/")+lunch.ID, nil, nil), http.StatusNoContent)
	want(t, "deleted", ana.do("GET", ana.mine("/entries?q=lunch"), nil, &page), http.StatusOK)
	if len(page.Entries) != 0 {
		t.Fatalf("still there %+v", page)
	}
	want(t, "undo", ana.do("PUT", ana.mine("/entries/")+lunch.ID, put, nil), http.StatusOK)
	ana.do("GET", ana.mine("/entries?q=lunch"), nil, &page)
	if len(page.Entries) != 1 || page.Entries[0].ID != lunch.ID || page.Entries[0].Amount != 1300 {
		t.Fatalf("undone %+v", page)
	}

	// Categories: add one, archive it, reorder.
	var pets category
	want(t, "new category", ana.do("POST", ana.mine("/categories"), map[string]string{"kind": "expense", "name": "Animaux",
		"icon": "paw-print", "colour": "#ff4fa3"}, &pets), http.StatusCreated)
	want(t, "same name", ana.do("POST", ana.mine("/categories"), map[string]string{"kind": "expense", "name": "animaux",
		"icon": "paw-print", "colour": "#ff4fa3"}, nil), http.StatusConflict, "name_taken")
	want(t, "archive", ana.do("PATCH", ana.mine("/categories/")+pets.ID, map[string]bool{"archived": true}, &pets), http.StatusOK)
	want(t, "archived one", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-12-05", "amount": 1,
		"currency": "GBP", "categoryId": pets.ID}, nil), http.StatusBadRequest, "category_archived")
	other := byName(t, mustCategories(t, ana), "income", "Autre")
	want(t, "archive Other", ana.do("PATCH", ana.mine("/categories/")+other, map[string]bool{"archived": true}, nil),
		http.StatusBadRequest, "other_is_required")
	var ids []string
	for _, c := range mustCategories(t, ana) {
		if c.Kind == "income" {
			ids = append([]string{c.ID}, ids...)
		}
	}
	want(t, "order", ana.do("PUT", ana.mine("/categories/order"), map[string]any{"kind": "income", "ids": ids}, nil), http.StatusNoContent)
	if cs := mustCategories(t, ana); cs[len(cs)-4].Name != "Autre" {
		t.Fatalf("income order %+v", cs)
	}
}

// Limits: one overall, one per spending category, none on income nor on another person's category.
func TestJourneyBudgets(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	cs := mustCategories(t, ana)
	food, salary := byName(t, cs, "expense", "Food"), byName(t, cs, "income", "Salary")
	want(t, "overall", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": nil, "monthLimit": 150000}, nil), http.StatusNoContent)
	want(t, "food", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": 30000}, nil), http.StatusNoContent)
	want(t, "food again", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": 25000}, nil), http.StatusNoContent)
	want(t, "income", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": salary, "monthLimit": 1}, nil),
		http.StatusBadRequest, "budget_category")
	want(t, "negative", ana.do("PUT", ana.mine("/budgets"), map[string]any{"monthLimit": -1}, nil), http.StatusBadRequest, "invalid_limit")
	want(t, "admin on Ana's", adm.do("PUT", adm.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": 1}, nil),
		http.StatusBadRequest, "budget_category")

	type budget struct {
		CategoryID string
		MonthLimit int64
	}
	var bs []budget
	want(t, "budgets", ana.do("GET", ana.mine("/budgets"), nil, &bs), http.StatusOK)
	if !slices.Equal(bs, []budget{{"", 150000}, {food, 25000}}) {
		t.Fatalf("budgets %+v", bs)
	}
	var o struct{ Budgets []budget }
	want(t, "overview", ana.do("GET", ana.mine("/overview"), nil, &o), http.StatusOK)
	if len(o.Budgets) != 2 {
		t.Fatalf("overview budgets %+v", o.Budgets)
	}
	want(t, "admin's", adm.do("GET", adm.mine("/budgets"), nil, &bs), http.StatusOK)
	if len(bs) != 0 {
		t.Fatalf("admin sees %+v", bs)
	}
	want(t, "remove", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": nil}, nil), http.StatusNoContent)
	ana.do("GET", ana.mine("/budgets"), nil, &bs)
	if len(bs) != 1 {
		t.Fatalf("after removing %+v", bs)
	}
}

func mustCategories(t *testing.T, c *client) []category {
	t.Helper()
	var cs []category
	want(t, "categories", c.do("GET", c.mine("/categories"), nil, &cs), http.StatusOK)
	return cs
}
