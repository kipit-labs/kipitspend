package main

import (
	"net/http"
	"testing"
)

// Ana's family group, month by month: November's meal is settled, December shows only its own with nothing carried
// over, and the share link reads a month too. Bo, no member, can't settle it.
func TestJourneyGroupMonths(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	family := app.client(t)

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/groups", map[string]any{"name": "Family", "kind": "other", "currency": "EUR",
		"members": []map[string]any{{"name": "Mum"}}}, &g), http.StatusCreated)
	anaM, mum := g.Members[0].ID, g.Members[1].ID
	base := "/api/groups/" + g.ID
	var cats []struct{ ID string }
	ana.do("GET", base+"/categories", nil, &cats)
	for _, date := range []string{"2026-11-10", "2026-12-05"} {
		want(t, "meal "+date, ana.do("POST", base+"/entries", map[string]any{"kind": "spent", "date": date, "amount": 3000,
			"categoryId": cats[0].ID, "memberId": anaM, "for": []string{mum}}, nil), http.StatusCreated)
	}

	want(t, "bad month", ana.do("GET", base+"/entries?month=2026-13", nil, nil), http.StatusBadRequest, "invalid_group")
	var nov groupEntries
	want(t, "settle november", ana.do("POST", base+"/settle", map[string]string{"month": "2026-11"}, &nov), http.StatusOK)
	if len(nov.Entries) != 2 || len(nov.Summary.Close) != 0 || nov.Summary.Balances[1].Balance != 0 {
		t.Fatalf("november settled %+v", nov)
	}
	var dec struct {
		groupEntries
		Summary struct {
			Spent    int64
			Balances []struct{ Balance, Carried int64 }
		}
	}
	want(t, "december", ana.do("GET", base+"/entries?month=2026-12", nil, &dec), http.StatusOK)
	if len(dec.Entries) != 1 || dec.Summary.Spent != 3000 || dec.Summary.Balances[1].Carried != 0 || dec.Summary.Balances[1].Balance != -3000 {
		t.Fatalf("december %+v", dec)
	}

	var l struct{ Token string }
	want(t, "share", ana.do("POST", base+"/links", map[string]int{"days": 7}, &l), http.StatusCreated)
	var v struct{ Entries []struct{ Date string } }
	want(t, "the family reads november", family.do("GET", "/api/shared/"+l.Token+"?month=2026-11", nil, &v), http.StatusOK)
	if len(v.Entries) != 2 {
		t.Fatalf("shared november %+v", v)
	}
	want(t, "bo settles", bo.do("POST", base+"/settle", map[string]string{"month": "2026-12"}, nil), http.StatusNotFound, "not_found")

	// A trip isn't month by month unless asked; the family group is, until Ana turns it off.
	var monthly struct{ Monthly bool }
	want(t, "family is monthly", ana.do("GET", base, nil, &monthly), http.StatusOK)
	if !monthly.Monthly {
		t.Fatal("the family group isn't monthly")
	}
	want(t, "turn it off", ana.do("PATCH", base, map[string]any{"monthly": false}, &monthly), http.StatusOK)
	want(t, "read back", ana.do("GET", base, nil, &monthly), http.StatusOK)
	if monthly.Monthly {
		t.Fatal("still monthly")
	}
	want(t, "a trip", ana.do("POST", "/api/groups", map[string]any{"name": "Lisbon", "kind": "trip", "currency": "EUR"}, &monthly), http.StatusCreated)
	if monthly.Monthly {
		t.Fatal("a trip is monthly")
	}
}
