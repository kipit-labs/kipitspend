package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Ana imports her bank's rows: a second import of the same file adds nothing, the column mapping is remembered, a bad
// row names its line. Her export lists them; another account's export and mapping are empty.
func TestJourneyImports(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	food := byName(t, mustCategories(t, ana), "expense", "Food")
	var card struct{ ID string }
	want(t, "method", ana.do("POST", "/api/payment-methods", map[string]string{"name": "Card"}, &card), http.StatusCreated)
	want(t, "add", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-11-02", "amount": 350,
		"currency": "EUR", "categoryId": food, "note": "CB 1234 Bakery", "methodId": card.ID}, nil), http.StatusCreated)

	rows := []map[string]any{
		{"date": "2026-11-02", "kind": "expense", "amount": 350, "note": "CB 9876 BAKERY"},
		{"date": "2026-11-03", "kind": "expense", "amount": 1250, "note": "Books, \"used\""},
	}
	var checked []struct {
		Duplicate  bool
		CategoryID string
	}
	want(t, "check", ana.do("POST", ana.mine("/imports/check"), map[string]any{"rows": rows}, &checked), http.StatusOK)
	if len(checked) != 2 || !checked[0].Duplicate || checked[0].CategoryID != food || checked[1].Duplicate {
		t.Fatalf("checked %+v", checked)
	}
	rows[0]["categoryId"], rows[1]["categoryId"] = food, checked[1].CategoryID
	key := "Date;Label;Amount"
	in := map[string]any{"rows": rows, "headerKey": key, "mapping": map[string]int{"date": 0}}
	var done struct{ Imported, Skipped int }
	want(t, "import", ana.do("POST", ana.mine("/imports"), in, &done), http.StatusOK)
	if done.Imported != 1 || done.Skipped != 1 {
		t.Fatalf("imported %+v", done)
	}
	want(t, "again", ana.do("POST", ana.mine("/imports"), in, &done), http.StatusOK)
	if done.Imported != 0 || done.Skipped != 2 {
		t.Fatalf("again %+v", done)
	}
	in["rows"] = []map[string]any{rows[1], {"date": "2026-11-04", "kind": "expense", "amount": -1, "categoryId": food}}
	r := ana.do("POST", ana.mine("/imports"), in, nil)
	want(t, "bad row", r, http.StatusBadRequest, "invalid_amount")
	if !strings.Contains(r.String(), `"row":2`) {
		t.Fatalf("bad row: %s", r)
	}
	var mapping map[string]int
	want(t, "mapping", ana.do("GET", "/api/imports/mappings/"+url.PathEscape(key), nil, &mapping), http.StatusOK)
	if mapping["date"] != 0 || len(mapping) != 1 {
		t.Fatalf("mapping %v", mapping)
	}
	want(t, "admin mapping", adm.do("GET", "/api/imports/mappings/"+url.PathEscape(key), nil, nil), http.StatusNotFound, "not_found")

	// A note a spreadsheet would run as a formula goes out quoted.
	want(t, "formula note", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-11-04", "amount": 100,
		"currency": "EUR", "categoryId": food, "note": "=HYPERLINK(\"http://x\")"}, nil), http.StatusCreated)
	exp := ana.do("GET", ana.mine("/export.csv"), nil, nil)
	want(t, "export", exp, http.StatusOK)
	if !strings.HasPrefix(exp.header.Get("Content-Disposition"), `attachment; filename="kipitspend-`) {
		t.Fatalf("disposition %q", exp.header.Get("Content-Disposition"))
	}
	if got, w := exp.String(), "date,kind,amount,currency,home_amount,rate,category,note,method\n"+
		"2026-11-02,expense,3.50,EUR,3.50,,Food,CB 1234 Bakery,Card\n"+
		`2026-11-03,expense,12.50,EUR,12.50,,Other,"Books, ""used""",`+"\n"+
		`2026-11-04,expense,1.00,EUR,1.00,,Food,"'=HYPERLINK(""http://x"")",`+"\n"; got != w {
		t.Fatalf("export\n%s\nwant\n%s", got, w)
	}
	if got := adm.do("GET", adm.mine("/export.csv"), nil, nil).String(); strings.Count(got, "\n") != 1 {
		t.Fatalf("admin exports %q", got)
	}
}
