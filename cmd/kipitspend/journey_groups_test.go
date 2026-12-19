package main

import (
	"net/http"
	"slices"
	"testing"
)

type groupJSON struct {
	ID, Name, Kind, Currency string
	ClosedAt                 *string
	Members                  []struct {
		ID, UserID, Name string
		Weight           int64
	}
}

// Ana makes a group with Bo and a guest; Bo sees it and sets his own category and rate. The admin, not a member,
// gets 404 on every group route. Bo leaves and stays as a guest; Ana leaving ends the group.
func TestJourneyGroups(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")

	var people []struct{ ID, Name string }
	want(t, "people", ana.do("GET", "/api/people", nil, &people), http.StatusOK)
	i := slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })
	if len(people) != 3 || i < 0 {
		t.Fatalf("people %+v", people)
	}
	boID := people[i].ID

	var g groupJSON
	in := map[string]any{"name": "Lisbon", "kind": "trip", "currency": "USD", "starts": "2027-05-14", "ends": "2027-05-19",
		"members": []map[string]any{{"userId": boID, "weight": 2}, {"name": "Sam"}}}
	want(t, "create", ana.do("POST", "/api/groups", in, &g), http.StatusCreated)
	if len(g.Members) != 3 || g.Members[0].Name != "Ana" || g.Members[1].Weight != 2 || g.Members[2].UserID != "" {
		t.Fatalf("created %+v", g)
	}
	want(t, "bad kind", ana.do("POST", "/api/groups", map[string]any{"name": "x", "kind": "x", "currency": "EUR"}, nil),
		http.StatusBadRequest, "invalid_group")
	want(t, "bo twice", ana.do("POST", "/api/groups/"+g.ID+"/members", map[string]any{"userId": boID}, nil),
		http.StatusConflict, "member_taken")

	var list []groupJSON
	want(t, "bo lists", bo.do("GET", "/api/groups", nil, &list), http.StatusOK)
	if len(list) != 1 || list[0].ID != g.ID {
		t.Fatalf("bo lists %+v", list)
	}
	var cats []struct{ ID, Name string }
	want(t, "categories", bo.do("GET", "/api/groups/"+g.ID+"/categories", nil, &cats), http.StatusOK)
	if len(cats) == 0 || cats[0].Name != "Food" {
		t.Fatalf("categories %+v", cats)
	}
	food := byName(t, mustCategories(t, bo), "expense", "Food")
	var mine struct{ CategoryID, Rate string }
	want(t, "bo's own", bo.do("PUT", "/api/groups/"+g.ID+"/mine", map[string]string{"categoryId": food, "rate": "0.9"}, &mine), http.StatusOK)
	want(t, "read back", bo.do("GET", "/api/groups/"+g.ID+"/mine", nil, &mine), http.StatusOK)
	if mine.CategoryID != food || mine.Rate != "0.9" {
		t.Fatalf("bo's own %+v", mine)
	}
	want(t, "ana's category", ana.do("PUT", "/api/groups/"+g.ID+"/mine", map[string]string{"categoryId": food}, nil),
		http.StatusBadRequest, "invalid_member")

	var sam struct{ ID, Name string }
	want(t, "rename the guest", bo.do("PATCH", "/api/groups/"+g.ID+"/members/"+g.Members[2].ID, map[string]string{"name": "Samuel"}, &sam), http.StatusOK)
	want(t, "close", ana.do("PATCH", "/api/groups/"+g.ID, map[string]any{"closed": true, "name": "Lisbon 2027"}, &g), http.StatusOK)
	if g.ClosedAt == nil || g.Name != "Lisbon 2027" || g.Members[2].Name != "Samuel" {
		t.Fatalf("closed %+v", g)
	}

	// The admin is no member: every group route is 404.
	base := "/api/groups/" + g.ID
	for _, r := range [][3]string{
		{"GET", base, ""}, {"PATCH", base, `{"name":"Mine"}`}, {"DELETE", base, ""}, {"POST", base + "/leave", ""},
		{"GET", base + "/categories", ""}, {"POST", base + "/members", `{"name":"Spy"}`},
		{"PATCH", base + "/members/" + g.Members[2].ID, `{"name":"Spy"}`}, {"DELETE", base + "/members/" + g.Members[2].ID, ""},
		{"GET", base + "/mine", ""}, {"PUT", base + "/mine", `{"rate":"1"}`},
	} {
		var body any
		if r[2] != "" {
			body = r[2]
		}
		want(t, "admin "+r[0]+" "+r[1], adm.do(r[0], r[1], body, nil), http.StatusNotFound, "not_found")
	}
	want(t, "admin lists", adm.do("GET", "/api/groups", nil, &list), http.StatusOK)
	if len(list) != 0 {
		t.Fatalf("admin lists %+v", list)
	}

	want(t, "bo leaves", bo.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	want(t, "bo's gone", bo.do("GET", base, nil, nil), http.StatusNotFound, "not_found")
	g = groupJSON{}
	want(t, "ana reads", ana.do("GET", base, nil, &g), http.StatusOK)
	if g.Members[1].UserID != "" || g.Members[1].Name != "Bo" {
		t.Fatalf("bo as a guest %+v", g.Members[1])
	}
	want(t, "remove the guest", ana.do("DELETE", base+"/members/"+g.Members[2].ID, nil, nil), http.StatusNoContent)
	want(t, "ana leaves", ana.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	want(t, "the group goes", ana.do("GET", "/api/groups", nil, &list), http.StatusOK)
	if len(list) != 0 {
		t.Fatalf("after everyone left %+v", list)
	}
}

type ownEntry struct {
	ID, Kind, CategoryID, Note, GroupID, GroupEntryID string
	Amount, HomeAmount                                int64
}

func ownEntries(t *testing.T, c *client) []ownEntry {
	t.Helper()
	var page struct{ Entries []ownEntry }
	want(t, "own entries", c.do("GET", c.mine("/entries"), nil, &page), http.StatusOK)
	return page.Entries
}

type groupEntries struct {
	Entries []struct {
		ID, Kind, MemberID string
		Amount             int64
		Shares             []struct {
			MemberID string
			Amount   int64
		}
	}
	Summary struct {
		In, Spent, Left int64
		Balances        []struct {
			MemberID             string
			PutIn, Part, Balance int64
		}
		Close []struct {
			From, To string
			Amount   int64
		}
	}
}

// Ana and Bo share a pot at 60/40. What each puts in, or pays for the pot, is an expense of their own, written by the
// group and read-only; what is spent from the pot isn't theirs. Closing evens them up, and gives back what is left.
func TestJourneyGroupMoney(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	var people []struct{ ID, Name string }
	ana.do("GET", "/api/people", nil, &people)
	boID := people[slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })].ID

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/groups", map[string]any{"name": "Home", "kind": "couple", "currency": "EUR", "weight": 3,
		"members": []map[string]any{{"userId": boID, "weight": 2}}}, &g), http.StatusCreated)
	anaM, boM := g.Members[0].ID, g.Members[1].ID
	base := "/api/groups/" + g.ID
	var cats []struct{ ID, Name string }
	ana.do("GET", base+"/categories", nil, &cats)
	food := cats[0].ID
	add := func(c *client, what string, in map[string]any) string {
		t.Helper()
		in["date"] = "2027-01-15"
		var e struct{ ID string }
		want(t, what, c.do("POST", base+"/entries", in, &e), http.StatusCreated)
		return e.ID
	}
	add(ana, "ana puts in", map[string]any{"kind": "put_in", "amount": 120000, "memberId": anaM})
	add(bo, "bo puts in", map[string]any{"kind": "put_in", "amount": 43600, "memberId": boM})
	add(ana, "groceries", map[string]any{"kind": "spent", "amount": 158600, "categoryId": food, "note": "Carrefour"})
	dinner := add(bo, "bo pays dinner", map[string]any{"kind": "spent", "amount": 6400, "categoryId": food, "note": "Chez Paul", "memberId": boM})
	want(t, "no category", ana.do("POST", base+"/entries", map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 100}, nil),
		http.StatusBadRequest, "invalid_group_entry")
	want(t, "nobody put in", ana.do("POST", base+"/entries", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 100}, nil),
		http.StatusBadRequest, "invalid_group_entry")

	var ge groupEntries
	want(t, "entries", bo.do("GET", base+"/entries", nil, &ge), http.StatusOK)
	s := ge.Summary
	if len(ge.Entries) != 4 || s.In != 170000 || s.Spent != 165000 || s.Left != 5000 ||
		s.Balances[0].Balance != 21000 || s.Balances[1].Balance != -16000 || len(s.Close) != 2 {
		t.Fatalf("summary %+v", s)
	}
	var list []struct {
		groupJSON
		Left, Balance int64
	}
	want(t, "cards", bo.do("GET", "/api/groups", nil, &list), http.StatusOK)
	if len(list) != 1 || list[0].Left != 5000 || list[0].Balance != -16000 {
		t.Fatalf("bo's card %+v", list)
	}

	// Each has an expense of their own for what they put in, in their Shared category: the pot's groceries are nobody's.
	mine := ownEntries(t, bo)
	if len(mine) != 2 || mine[0].GroupID != g.ID || mine[0].Note != "Home · Chez Paul" || mine[0].Amount != 6400 || mine[1].Amount != 43600 {
		t.Fatalf("bo's own %+v", mine)
	}
	shared := byName(t, mustCategories(t, bo), "expense", "Shared")
	if mine[0].CategoryID != shared {
		t.Fatalf("bo's category %s, want Shared %s", mine[0].CategoryID, shared)
	}
	in := map[string]any{"kind": "expense", "date": "2027-01-15", "amount": 1, "currency": "EUR", "categoryId": shared}
	want(t, "edit a group's", bo.do("PUT", bo.mine("/entries/")+mine[0].ID, in, nil), http.StatusForbidden, "from_group")
	want(t, "delete a group's", bo.do("DELETE", bo.mine("/entries/")+mine[0].ID, nil, nil), http.StatusForbidden, "from_group")

	// Ana paid the dinner after all: it moves to her.
	want(t, "edit", ana.do("PUT", base+"/entries/"+dinner, map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 6400,
		"categoryId": food, "note": "Chez Paul", "memberId": anaM}, nil), http.StatusOK)
	if len(ownEntries(t, bo)) != 1 || len(ownEntries(t, ana)) != 2 {
		t.Fatalf("the dinner didn't move: bo %+v, ana %+v", ownEntries(t, bo), ownEntries(t, ana))
	}
	want(t, "ana's member is named", ana.do("DELETE", base+"/members/"+anaM, nil, nil), http.StatusConflict, "member_used")

	// Closing: what the summary says, recorded; Ana gets back what she put in beyond her part, an income of hers.
	want(t, "entries", ana.do("GET", base+"/entries", nil, &ge), http.StatusOK)
	for _, p := range ge.Summary.Close {
		in := map[string]any{"kind": "transfer", "amount": p.Amount, "memberId": p.From, "toMemberId": p.To}
		if p.To == "" {
			in = map[string]any{"kind": "put_in", "amount": p.Amount, "memberId": p.From}
		}
		add(ana, "close", in)
	}
	want(t, "closed", ana.do("GET", base+"/entries", nil, &ge), http.StatusOK)
	if ge.Summary.Left != 0 || ge.Summary.Balances[0].Balance != 0 || ge.Summary.Balances[1].Balance != 0 {
		t.Fatalf("after closing %+v", ge.Summary)
	}
	var spent, got int64
	for _, e := range ownEntries(t, ana) {
		if e.Kind == "income" {
			got += e.Amount
		} else {
			spent += e.Amount
		}
	}
	// Ana's part of the 1,650 spent is 990.
	if spent-got != 99000 {
		t.Fatalf("ana spent %d, got back %d", spent, got)
	}

	want(t, "the admin", adm.do("GET", base+"/entries", nil, nil), http.StatusNotFound, "not_found")
	want(t, "the admin adds", adm.do("POST", base+"/entries", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 1}, nil),
		http.StatusNotFound, "not_found")
	want(t, "delete one", ana.do("DELETE", base+"/entries/"+dinner, nil, nil), http.StatusNoContent)
	for _, e := range ownEntries(t, ana) {
		if e.GroupEntryID == dinner {
			t.Fatalf("the dinner's own entry stayed: %+v", e)
		}
	}
	want(t, "bo leaves", bo.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	if mine := ownEntries(t, bo); len(mine) == 0 || mine[0].GroupID != "" {
		t.Fatalf("after leaving, bo's own %+v", mine)
	}
}

// A trip in dollars: Bo, at home in euros, has no rate yet, so his own entries wait for one. The car is for three of
// the four.
func TestJourneyGroupTrip(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	var people []struct{ ID, Name string }
	ana.do("GET", "/api/people", nil, &people)
	boID := people[slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })].ID
	var g groupJSON
	want(t, "create", ana.do("POST", "/api/groups", map[string]any{"name": "NYC", "kind": "trip", "currency": "USD",
		"members": []map[string]any{{"userId": boID}, {"name": "Cy"}, {"name": "Sam"}}}, &g), http.StatusCreated)
	base := "/api/groups/" + g.ID
	var cats []struct{ ID string }
	bo.do("GET", base+"/categories", nil, &cats)
	m := g.Members
	want(t, "car", bo.do("POST", base+"/entries", map[string]any{"kind": "spent", "date": "2027-05-14", "amount": 12000,
		"categoryId": cats[0].ID, "memberId": m[1].ID, "for": []string{m[0].ID, m[1].ID, m[2].ID}}, nil), http.StatusCreated)
	want(t, "for nobody", bo.do("POST", base+"/entries", map[string]any{"kind": "spent", "date": "2027-05-14", "amount": 1,
		"categoryId": cats[0].ID, "for": []string{"nobody"}}, nil), http.StatusBadRequest, "invalid_group_entry")
	var ge groupEntries
	bo.do("GET", base+"/entries", nil, &ge)
	if sh := ge.Entries[0].Shares; len(sh) != 3 || sh[0].Amount != 4000 || ge.Summary.Balances[3].Balance != 0 {
		t.Fatalf("shares %+v, %+v", sh, ge.Summary.Balances)
	}
	if mine := ownEntries(t, bo); len(mine) != 0 {
		t.Fatalf("bo's own without a rate %+v", mine)
	}
	want(t, "bo's rate", bo.do("PUT", base+"/mine", map[string]string{"rate": "0.9"}, nil), http.StatusOK)
	if mine := ownEntries(t, bo); len(mine) != 1 || mine[0].Amount != 12000 || mine[0].HomeAmount != 10800 {
		t.Fatalf("bo's own with a rate %+v", mine)
	}
	want(t, "rename", ana.do("PATCH", base, map[string]string{"name": "New York"}, nil), http.StatusOK)
	if mine := ownEntries(t, bo); len(mine) != 1 || mine[0].Note != "New York" {
		t.Fatalf("bo's own after the rename %+v", mine)
	}
}
