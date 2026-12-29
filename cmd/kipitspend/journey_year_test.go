package main

import (
	"net/http"
	"testing"
)

type yearJSON struct {
	Currency, ComparedTo string
	Total, Before        struct{ Income, Expense int64 }
	Months               []struct {
		Month           string
		Income, Expense int64
		Before          struct{ Income, Expense int64 }
	}
	ByCategory []struct {
		CategoryID     string
		Amount, Before int64
	}
}

// Ana's 2025 against her 2024, entries in another currency at the rate they were saved with; then the flat she shares,
// where what goes in the pot is no income. Bo, no member, sees neither.
func TestJourneyYear(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	cs := mustCategories(t, ana)
	food, salary := byName(t, cs, "expense", "Food"), byName(t, cs, "income", "Salary")
	for _, e := range []map[string]any{
		{"kind": "expense", "date": "2024-12-31", "amount": 1000, "currency": "EUR", "categoryId": food},
		{"kind": "expense", "date": "2025-01-01", "amount": 2000, "currency": "USD", "rate": "0.9", "categoryId": food},
		{"kind": "income", "date": "2025-12-31", "amount": 300000, "currency": "EUR", "categoryId": salary},
		{"kind": "expense", "date": "2026-01-01", "amount": 5, "currency": "EUR", "categoryId": food},
		{"kind": "expense", "date": "2023-12-31", "amount": 7, "currency": "EUR", "categoryId": food},
	} {
		want(t, "add", ana.do("POST", ana.mine("/entries"), e, nil), http.StatusCreated)
	}
	var y yearJSON
	want(t, "2025", ana.do("GET", ana.mine("/year?year=2025"), nil, &y), http.StatusOK)
	if y.Currency != "EUR" || y.ComparedTo != "2024-12-31" || y.Total.Income != 300000 || y.Total.Expense != 1800 || y.Before.Expense != 1000 ||
		len(y.Months) != 12 || y.Months[0].Expense != 1800 || y.Months[11].Income != 300000 || y.Months[11].Before.Expense != 1000 ||
		len(y.ByCategory) != 2 || y.ByCategory[1].CategoryID != food || y.ByCategory[1].Amount != 1800 || y.ByCategory[1].Before != 1000 {
		t.Fatalf("2025 %+v", y)
	}
	want(t, "no year", ana.do("GET", ana.mine("/year?year=soon"), nil, nil), http.StatusBadRequest, "invalid_entry")

	var g groupJSON
	want(t, "a flat", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR"}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	rent := byName(t, spaceCategories(t, ana, base), "expense", "Housing")
	for _, e := range []map[string]any{
		{"kind": "put_in", "date": "2025-02-01", "amount": 90000, "memberId": g.Members[0].ID},
		{"kind": "spent", "date": "2025-02-02", "amount": 80000, "categoryId": rent},
	} {
		want(t, "ledger", ana.do("POST", base+"/ledger", e, nil), http.StatusCreated)
	}
	want(t, "the flat's", ana.do("GET", base+"/year?year=2025", nil, &y), http.StatusOK)
	if y.Total.Income != 0 || y.Total.Expense != 80000 || y.Months[1].Expense != 80000 || y.Before.Expense != 0 {
		t.Fatalf("the flat's 2025 %+v", y)
	}
	want(t, "bo", bo.do("GET", base+"/year?year=2025", nil, nil), http.StatusNotFound, "not_found")
}
