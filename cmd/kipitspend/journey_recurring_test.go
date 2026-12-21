package main

import (
	"net/http"
	"testing"
	"time"
)

// A person in Paris repeats their rent weekly from two weeks ago: opening the app makes the three dates due, once;
// pausing and resuming skips what was missed. Another account can't touch any of it.
func TestJourneyRecurring(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	want(t, "bad zone", ana.do("PATCH", "/api/me", map[string]string{"timeZone": "Mars/Olympus"}, nil), http.StatusBadRequest, "invalid_time_zone")
	want(t, "zone", ana.do("PATCH", "/api/me", map[string]string{"timeZone": "Europe/Paris"}, nil), http.StatusOK)
	paris, _ := time.LoadLocation("Europe/Paris")
	today := time.Now().In(paris)
	from := today.AddDate(0, 0, -14).Format(time.DateOnly)
	rent := byName(t, mustCategories(t, ana), "expense", "Housing")

	type template struct {
		ID, NextDate string
		Every        int
		Paused       bool
	}
	in := map[string]any{"kind": "expense", "date": from, "amount": 20000, "currency": "EUR", "categoryId": rent, "note": "Rent",
		"every": 1, "unit": "week"}
	var r template
	want(t, "create", ana.do("POST", ana.mine("/recurring"), in, &r), http.StatusCreated)
	in["unit"] = "year"
	want(t, "bad unit", ana.do("POST", ana.mine("/recurring"), in, nil), http.StatusBadRequest, "invalid_recurring")

	var run struct{ Made int }
	want(t, "run", ana.do("POST", ana.mine("/recurring/run"), nil, &run), http.StatusOK)
	if run.Made != 3 {
		t.Fatalf("made %d", run.Made)
	}
	want(t, "run again", ana.do("POST", ana.mine("/recurring/run"), nil, &run), http.StatusOK)
	if run.Made != 0 {
		t.Fatalf("made again %d", run.Made)
	}
	var page struct{ Entries []entry }
	ana.do("GET", ana.mine("/entries?q=rent"), nil, &page)
	if len(page.Entries) < 2 { // a month may hold only some of them: q searches all months
		t.Fatalf("entries %+v", page.Entries)
	}
	var list []template
	want(t, "list", ana.do("GET", ana.mine("/recurring"), nil, &list), http.StatusOK)
	if len(list) != 1 || list[0].NextDate != today.AddDate(0, 0, 7).Format(time.DateOnly) {
		t.Fatalf("templates %+v, today %s", list, today)
	}

	// The template's entries, whatever their month; one deleted then put back (Undo) is its again.
	var its struct {
		Entries []struct{ ID, RecurringID, Date string }
		Totals  totals
	}
	of := ana.mine("/entries?recurring=") + r.ID
	want(t, "its entries", ana.do("GET", of, nil, &its), http.StatusOK)
	if len(its.Entries) != 3 || its.Totals.Expense != 60000 || its.Entries[0].RecurringID != r.ID {
		t.Fatalf("its entries %+v", its)
	}
	last := its.Entries[0]
	want(t, "delete one", ana.do("DELETE", ana.mine("/entries/")+last.ID, nil, nil), http.StatusNoContent)
	back := map[string]any{"kind": "expense", "date": last.Date, "amount": 20000, "currency": "EUR", "categoryId": rent, "note": "Rent", "recurringId": r.ID}
	want(t, "undo", ana.do("PUT", ana.mine("/entries/")+last.ID, back, nil), http.StatusOK)
	want(t, "add by hand", ana.do("POST", ana.mine("/entries"), back, nil), http.StatusCreated)
	its.Entries = nil
	want(t, "its entries again", ana.do("GET", of, nil, &its), http.StatusOK)
	if len(its.Entries) != 3 || its.Totals.Expense != 60000 {
		t.Fatalf("after undo %+v", its)
	}
	its.Entries = nil
	want(t, "admin reads them", adm.do("GET", adm.mine("/entries?recurring=")+r.ID, nil, &its), http.StatusOK)
	if len(its.Entries) != 0 {
		t.Fatalf("admin sees %+v", its)
	}
	want(t, "admin in ana's space", adm.do("GET", of, nil, nil), http.StatusNotFound, "not_found")

	// The admin, another account.
	want(t, "admin pauses", adm.do("PATCH", adm.mine("/recurring/")+r.ID, map[string]bool{"paused": true}, nil), http.StatusNotFound, "not_found")
	in["unit"], in["categoryId"] = "week", byName(t, mustCategories(t, adm), "expense", "Housing")
	want(t, "admin replaces", adm.do("PUT", adm.mine("/recurring/")+r.ID, in, nil), http.StatusNotFound, "not_found")
	want(t, "admin deletes", adm.do("DELETE", adm.mine("/recurring/")+r.ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "admin runs", adm.do("POST", adm.mine("/recurring/run"), nil, &run), http.StatusOK)
	adm.do("GET", adm.mine("/recurring"), nil, &list)
	if run.Made != 0 || len(list) != 0 {
		t.Fatalf("admin made %d, sees %+v", run.Made, list)
	}

	want(t, "pause", ana.do("PATCH", ana.mine("/recurring/")+r.ID, map[string]bool{"paused": true}, &r), http.StatusOK)
	if !r.Paused {
		t.Fatal("not paused")
	}
	want(t, "resume", ana.do("PATCH", ana.mine("/recurring/")+r.ID, map[string]bool{"paused": false}, &r), http.StatusOK)
	if r.Paused || r.NextDate <= today.Format(time.DateOnly) {
		t.Fatalf("resumed %+v", r)
	}
	in["categoryId"], in["every"] = rent, 2
	want(t, "edit", ana.do("PUT", ana.mine("/recurring/")+r.ID, in, &r), http.StatusOK)
	if r.Every != 2 || r.NextDate != from {
		t.Fatalf("edited %+v", r)
	}
	want(t, "delete", ana.do("DELETE", ana.mine("/recurring/")+r.ID, nil, nil), http.StatusNoContent)
	ana.do("GET", ana.mine("/entries?q=rent"), nil, &page)
	if len(page.Entries) < 2 {
		t.Fatalf("its entries stay: %+v", page.Entries)
	}
}
