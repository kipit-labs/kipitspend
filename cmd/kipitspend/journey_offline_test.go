package main

import (
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/ids"
)

// Ana's phone sends an entry typed offline twice, the first answer lost: it is there once, in her space and in the one
// she shares with Bo, and stays deleted once deleted. Bo, signed in on that phone since, doesn't send hers.
func TestJourneyOffline(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	id := func(c *client) string {
		var me struct{ ID string }
		want(t, "me", c.do("GET", "/api/me", nil, &me), http.StatusOK)
		return me.ID
	}

	lunch := map[string]any{"kind": "expense", "date": "2026-12-03", "amount": 1250, "currency": "EUR", "note": "Lunch",
		"categoryId": byName(t, mustCategories(t, ana), "expense", "Food"), "key": ids.New(), "by": id(ana)}
	var first, again entry
	want(t, "sent", ana.do("POST", ana.mine("/entries"), lunch, &first), http.StatusCreated)
	want(t, "sent again", ana.do("POST", ana.mine("/entries"), lunch, &again), http.StatusCreated)
	var page struct{ Entries []entry }
	ana.do("GET", ana.mine("/entries"), nil, &page)
	if again != first || len(page.Entries) != 1 {
		t.Fatalf("again %+v, first %+v, %d listed", again, first, len(page.Entries))
	}
	want(t, "bo in ana's space", bo.do("POST", ana.mine("/entries"), lunch, nil), http.StatusNotFound, "not_found")
	want(t, "delete", ana.do("DELETE", ana.mine("/entries/")+first.ID, nil, nil), http.StatusNoContent)
	want(t, "sent once deleted", ana.do("POST", ana.mine("/entries"), lunch, nil), http.StatusConflict, "entry_deleted")

	var g groupJSON
	want(t, "a flat", ana.do("POST", "/api/spaces", map[string]any{"name": "Home", "kind": "couple", "currency": "EUR", "weight": 1,
		"members": []map[string]any{{"userId": id(bo), "weight": 1}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	put := map[string]any{"kind": "put_in", "date": "2026-12-03", "amount": 5000, "memberId": g.Members[0].ID, "key": ids.New(), "by": id(ana)}
	want(t, "bo sends ana's", bo.do("POST", base+"/ledger", put, nil), http.StatusConflict, "other_account")
	want(t, "ana sends it", ana.do("POST", base+"/ledger", put, nil), http.StatusCreated)
	want(t, "and again", ana.do("POST", base+"/ledger", put, nil), http.StatusCreated)
	var ge groupEntries
	want(t, "ledger", bo.do("GET", base+"/ledger", nil, &ge), http.StatusOK)
	if len(ge.Entries) != 1 {
		t.Fatalf("the flat's %+v", ge.Entries)
	}
}
