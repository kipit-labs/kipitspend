package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/config"
)

// ratesAPI is a Frankfurter that knows one rate, 1.2 euros a pound since 4 December 2026, and keeps what it is asked.
func ratesAPI(t *testing.T) (url string, asked *[]string) {
	t.Helper()
	asked = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.String())
		if q := r.URL.Query(); q.Get("base") != "GBP" || q.Get("quotes") != "EUR" || q.Get("to") < "2026-12-04" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = fmt.Fprint(w, `[{"date":"2026-12-04","base":"GBP","quote":"EUR","rate":1.2}]`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, asked
}

// Ana's pounds: the date's rate suggested, filled in for an entry sent without one (typed offline), an import's rows and
// each entry of a recurring one; the one she types wins, and what is saved stays. Only codes and dates reach the source.
// Turned off, nothing does, and the last rate she used is what is left.
func TestJourneyRates(t *testing.T) {
	source, asked := ratesAPI(t)
	app := newTestAppWith(t, func(c *config.Config) { c.RatesURL = source })
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	food := byName(t, mustCategories(t, ana), "expense", "Food")

	var got struct{ Rate, Date string }
	want(t, "suggested", ana.do("GET", "/api/rates?from=GBP&to=EUR&date=2026-12-06", nil, &got), http.StatusOK)
	if got.Rate != "1.2" || got.Date != "2026-12-04" {
		t.Fatalf("suggested %+v", got)
	}
	want(t, "none", ana.do("GET", "/api/rates?from=PLN&to=EUR&date=2026-12-06", nil, nil), http.StatusNotFound, "not_found")
	want(t, "not a currency", ana.do("GET", "/api/rates?from=GBP%26x&to=EUR&date=2026-12-06", nil, nil), http.StatusBadRequest, "unknown_currency")

	taxi := map[string]any{"kind": "expense", "date": "2026-12-06", "amount": 1000, "currency": "GBP", "categoryId": food, "note": "Taxi"}
	var e entry
	want(t, "without a rate", ana.do("POST", ana.mine("/entries"), taxi, &e), http.StatusCreated)
	if e.Rate != "1.2" || e.HomeAmount != 1200 {
		t.Fatalf("filled in %+v", e)
	}
	taxi["rate"] = "1.5"
	want(t, "her own rate", ana.do("PUT", ana.mine("/entries/")+e.ID, taxi, &e), http.StatusOK)
	delete(taxi, "rate")
	taxi["date"] = "2026-12-08"
	want(t, "another date", ana.do("PUT", ana.mine("/entries/")+e.ID, taxi, &e), http.StatusOK)
	if e.Rate != "1.5" || e.HomeAmount != 1500 {
		t.Fatalf("the rate saved moved: %+v", e)
	}

	rows := []map[string]any{{"date": "2026-12-07", "kind": "expense", "amount": 500, "currency": "GBP", "note": "Tea", "categoryId": food}}
	var checked []struct{ Rate string }
	want(t, "check", ana.do("POST", ana.mine("/imports/check"), map[string]any{"rows": rows}, &checked), http.StatusOK)
	want(t, "import", ana.do("POST", ana.mine("/imports"), map[string]any{"rows": rows}, nil), http.StatusOK)
	var page struct{ Entries []entry }
	ana.do("GET", ana.mine("/entries?q=tea"), nil, &page)
	if checked[0].Rate != "1.2" || len(page.Entries) != 1 || page.Entries[0].HomeAmount != 600 {
		t.Fatalf("checked %+v, imported %+v", checked, page.Entries)
	}

	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	gym := map[string]any{"kind": "expense", "date": day(-7), "amount": 3000, "currency": "GBP", "categoryId": food, "note": "Gym", "every": 1, "unit": "week"}
	var r struct{ ID, Rate string }
	want(t, "recurring", ana.do("POST", ana.mine("/recurring"), gym, &r), http.StatusCreated)
	want(t, "run", ana.do("POST", ana.mine("/recurring/run"), nil, nil), http.StatusOK)
	ana.do("GET", ana.mine("/entries?q=gym"), nil, &page)
	if r.Rate != "" || len(page.Entries) != 2 || page.Entries[0].Rate != "1.2" || page.Entries[0].HomeAmount != 3600 {
		t.Fatalf("template %+v made %+v", r, page.Entries)
	}
	for _, u := range *asked {
		q, ok := strings.CutPrefix(u, "/rates?")
		if !ok || strings.Count(q, "&") != 3 || strings.Contains(strings.ToLower(u), "ana") {
			t.Errorf("sent %s", u)
		}
	}

	n := len(*asked)
	off := app.restarted(t, func(*config.Config) {})
	ana.base = off.url
	got.Date = ""
	want(t, "off", ana.do("GET", "/api/rates?from=GBP&to=EUR&date=2026-12-20", nil, &got), http.StatusOK)
	if got.Rate != "1.5" || got.Date != "" || len(*asked) != n {
		t.Fatalf("off: %+v, asked %q", got, (*asked)[n:])
	}
	want(t, "off, recurring", ana.do("POST", ana.mine("/recurring"), gym, nil), http.StatusBadRequest, "invalid_rate")
}
