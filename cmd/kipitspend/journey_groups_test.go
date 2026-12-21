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
		ID, UserID, Name, Role string
		Weight                 int64
	}
}

type spaceJSON struct{ ID, Kind, Name, Role string }

// spaceCategories are a space's categories.
func spaceCategories(t *testing.T, c *client, base string) []category {
	t.Helper()
	var cs []category
	want(t, "categories", c.do("GET", base+"/categories", nil, &cs), http.StatusOK)
	return cs
}

// Ana makes a shared space with Bo, an editor, and a guest; Bo sees it beside his personal space. Owners run the
// space, editors write its entries, viewers read. The admin, not a member, gets 404 on every route of it. Bo leaves
// and stays as a guest; Ana leaving ends the space.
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
	want(t, "create", ana.do("POST", "/api/spaces", in, &g), http.StatusCreated)
	if len(g.Members) != 3 || g.Members[0].Name != "Ana" || g.Members[0].Role != "owner" || g.Members[1].Weight != 2 ||
		g.Members[1].Role != "editor" || g.Members[2].UserID != "" {
		t.Fatalf("created %+v", g)
	}
	base := "/api/spaces/" + g.ID
	anaM, boM, samM := g.Members[0].ID, g.Members[1].ID, g.Members[2].ID
	want(t, "bad kind", ana.do("POST", "/api/spaces", map[string]any{"name": "x", "kind": "x", "currency": "EUR"}, nil),
		http.StatusBadRequest, "invalid_group")
	want(t, "bo twice", ana.do("POST", base+"/members", map[string]any{"userId": boID}, nil), http.StatusConflict, "member_taken")

	var list []spaceJSON
	want(t, "bo lists", bo.do("GET", "/api/spaces", nil, &list), http.StatusOK)
	if len(list) != 2 || list[0].Kind != "personal" || list[1].ID != g.ID || list[1].Role != "editor" {
		t.Fatalf("bo lists %+v", list)
	}
	food := byName(t, spaceCategories(t, bo, base), "expense", "Food")
	want(t, "a personal space as a group", ana.do("GET", ana.mine(""), nil, nil), http.StatusBadRequest, "personal_space")

	// Bo, an editor, adds entries but doesn't run the space; made a viewer, he only reads.
	spent := map[string]any{"kind": "spent", "date": "2027-05-15", "amount": 900, "categoryId": food, "memberId": boM, "for": []string{boM}}
	want(t, "bo adds", bo.do("POST", base+"/ledger", spent, nil), http.StatusCreated)
	want(t, "bo renames the guest", bo.do("PATCH", base+"/members/"+samM, map[string]string{"name": "Samuel"}, nil),
		http.StatusForbidden, "forbidden_role")
	want(t, "bo renames the space", bo.do("PATCH", base, map[string]string{"name": "Mine"}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "bo shares it", bo.do("POST", base+"/links", map[string]int{"days": 7}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "a viewer", ana.do("PATCH", base+"/members/"+boM, map[string]string{"role": "viewer"}, nil), http.StatusOK)
	want(t, "bo reads", bo.do("GET", base+"/ledger", nil, nil), http.StatusOK)
	want(t, "bo adds as a viewer", bo.do("POST", base+"/ledger", spent, nil), http.StatusForbidden, "forbidden_role")
	want(t, "ana steps down", ana.do("PATCH", base+"/members/"+anaM, map[string]string{"role": "editor"}, nil),
		http.StatusConflict, "last_owner")
	want(t, "an expense from the personal routes", ana.do("POST", base+"/entries", map[string]any{"kind": "expense",
		"date": "2027-05-15", "amount": 1, "currency": "USD", "categoryId": food}, nil), http.StatusConflict, "shared_space_entry")

	var sam struct{ ID, Name string }
	want(t, "rename the guest", ana.do("PATCH", base+"/members/"+samM, map[string]string{"name": "Samuel"}, &sam), http.StatusOK)
	want(t, "close", ana.do("PATCH", base, map[string]any{"closed": true, "name": "Lisbon 2027"}, &g), http.StatusOK)
	if g.ClosedAt == nil || g.Name != "Lisbon 2027" || g.Members[2].Name != "Samuel" || g.Members[1].Role != "viewer" {
		t.Fatalf("closed %+v", g)
	}

	// The admin is no member: every route of the space is 404.
	for _, r := range [][3]string{
		{"GET", base, ""}, {"PATCH", base, `{"name":"Mine"}`}, {"DELETE", base, ""}, {"POST", base + "/leave", ""},
		{"GET", base + "/categories", ""}, {"POST", base + "/members", `{"name":"Spy"}`},
		{"PATCH", base + "/members/" + samM, `{"name":"Spy"}`}, {"DELETE", base + "/members/" + samM, ""},
		{"GET", base + "/ledger", ""}, {"GET", base + "/entries", ""},
	} {
		var body any
		if r[2] != "" {
			body = r[2]
		}
		want(t, "admin "+r[0]+" "+r[1], adm.do(r[0], r[1], body, nil), http.StatusNotFound, "not_found")
	}
	want(t, "admin lists", adm.do("GET", "/api/spaces", nil, &list), http.StatusOK)
	if len(list) != 1 || list[0].Kind != "personal" {
		t.Fatalf("admin lists %+v", list)
	}

	want(t, "bo leaves", bo.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	want(t, "bo's gone", bo.do("GET", base, nil, nil), http.StatusNotFound, "not_found")
	g = groupJSON{}
	want(t, "ana reads", ana.do("GET", base, nil, &g), http.StatusOK)
	if g.Members[1].UserID != "" || g.Members[1].Name != "Bo" || g.Members[1].Role != "" {
		t.Fatalf("bo as a guest %+v", g.Members[1])
	}
	want(t, "remove the guest", ana.do("DELETE", base+"/members/"+samM, nil, nil), http.StatusNoContent)
	want(t, "ana leaves", ana.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	want(t, "the space goes", ana.do("GET", "/api/spaces", nil, &list), http.StatusOK)
	if len(list) != 1 {
		t.Fatalf("after everyone left %+v", list)
	}
}

type groupEntries struct {
	Entries []struct {
		ID, Kind, MemberID, RecurringID string
		Amount                          int64
		Shares                          []struct {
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

// Ana and Bo share a pot at 60/40. What is spent, from the pot or by one of them, is the space's expense, once: their
// personal spaces don't get a copy. Closing evens them up, and gives back what is left.
func TestJourneyGroupMoney(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	var people []struct{ ID, Name string }
	ana.do("GET", "/api/people", nil, &people)
	boID := people[slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })].ID

	var g groupJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "Home", "kind": "couple", "currency": "EUR", "weight": 3,
		"members": []map[string]any{{"userId": boID, "weight": 2}}}, &g), http.StatusCreated)
	anaM, boM := g.Members[0].ID, g.Members[1].ID
	base := "/api/spaces/" + g.ID
	food := byName(t, spaceCategories(t, ana, base), "expense", "Food")
	add := func(c *client, what string, in map[string]any) string {
		t.Helper()
		in["date"] = "2027-01-15"
		var e struct{ ID string }
		want(t, what, c.do("POST", base+"/ledger", in, &e), http.StatusCreated)
		return e.ID
	}
	add(ana, "ana puts in", map[string]any{"kind": "put_in", "amount": 120000, "memberId": anaM})
	add(bo, "bo puts in", map[string]any{"kind": "put_in", "amount": 43600, "memberId": boM})
	add(ana, "groceries", map[string]any{"kind": "spent", "amount": 158600, "categoryId": food, "note": "Carrefour"})
	dinner := add(bo, "bo pays dinner", map[string]any{"kind": "spent", "amount": 6400, "categoryId": food, "note": "Chez Paul", "memberId": boM})
	want(t, "no category", ana.do("POST", base+"/ledger", map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 100}, nil),
		http.StatusBadRequest, "invalid_group_entry")
	want(t, "nobody put in", ana.do("POST", base+"/ledger", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 100}, nil),
		http.StatusBadRequest, "invalid_group_entry")

	var ge groupEntries
	want(t, "entries", bo.do("GET", base+"/ledger", nil, &ge), http.StatusOK)
	s := ge.Summary
	if len(ge.Entries) != 4 || s.In != 170000 || s.Spent != 165000 || s.Left != 5000 ||
		s.Balances[0].Balance != 21000 || s.Balances[1].Balance != -16000 || len(s.Close) != 2 {
		t.Fatalf("summary %+v", s)
	}
	var page struct{ Entries []struct{ Kind, Note string } }
	want(t, "the space's expenses", bo.do("GET", base+"/entries", nil, &page), http.StatusOK)
	if len(page.Entries) != 2 || page.Entries[0].Kind != "expense" {
		t.Fatalf("the space's expenses %+v", page.Entries)
	}
	for _, c := range []*client{ana, bo} {
		want(t, "personal", c.do("GET", c.mine("/entries"), nil, &page), http.StatusOK)
		if len(page.Entries) != 0 {
			t.Fatalf("a copy in a personal space %+v", page.Entries)
		}
	}

	// Ana paid the dinner after all: it moves to her.
	want(t, "edit", ana.do("PUT", base+"/ledger/"+dinner, map[string]any{"kind": "spent", "date": "2027-01-15", "amount": 6400,
		"categoryId": food, "note": "Chez Paul", "memberId": anaM}, nil), http.StatusOK)
	want(t, "bo's member is named", ana.do("DELETE", base+"/members/"+boM, nil, nil), http.StatusConflict, "member_used")

	// Closing: what the summary says, recorded.
	want(t, "entries", ana.do("GET", base+"/ledger", nil, &ge), http.StatusOK)
	for _, p := range ge.Summary.Close {
		in := map[string]any{"kind": "transfer", "amount": p.Amount, "memberId": p.From, "toMemberId": p.To}
		if p.To == "" {
			in = map[string]any{"kind": "put_in", "amount": p.Amount, "memberId": p.From}
		}
		add(ana, "close", in)
	}
	want(t, "closed", ana.do("GET", base+"/ledger", nil, &ge), http.StatusOK)
	if ge.Summary.Left != 0 || ge.Summary.Balances[0].Balance != 0 || ge.Summary.Balances[1].Balance != 0 {
		t.Fatalf("after closing %+v", ge.Summary)
	}
	want(t, "the admin", adm.do("GET", base+"/ledger", nil, nil), http.StatusNotFound, "not_found")
	want(t, "the admin adds", adm.do("POST", base+"/ledger", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 1}, nil),
		http.StatusNotFound, "not_found")
	want(t, "delete one", bo.do("DELETE", base+"/ledger/"+dinner, nil, nil), http.StatusNoContent)
	var after groupEntries
	want(t, "after", ana.do("GET", base+"/ledger", nil, &after), http.StatusOK)
	if len(after.Entries) != len(ge.Entries)-1 {
		t.Fatalf("after deleting the dinner %+v", after.Entries)
	}

	// Only an owner deletes the space, for everyone, its money too.
	want(t, "bo deletes", bo.do("DELETE", base, nil, nil), http.StatusForbidden, "forbidden_role")
	want(t, "ana deletes", ana.do("DELETE", base, nil, nil), http.StatusNoContent)
	want(t, "gone for bo", bo.do("GET", base+"/ledger", nil, nil), http.StatusNotFound, "not_found")
}

// A trip in dollars: the car is for three of the four.
func TestJourneyGroupTrip(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	var people []struct{ ID, Name string }
	ana.do("GET", "/api/people", nil, &people)
	boID := people[slices.IndexFunc(people, func(p struct{ ID, Name string }) bool { return p.Name == "Bo" })].ID
	var g groupJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "NYC", "kind": "trip", "currency": "USD",
		"members": []map[string]any{{"userId": boID}, {"name": "Cy"}, {"name": "Sam"}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	car := byName(t, spaceCategories(t, bo, base), "expense", "Transport")
	m := g.Members
	want(t, "car", bo.do("POST", base+"/ledger", map[string]any{"kind": "spent", "date": "2027-05-14", "amount": 12000,
		"categoryId": car, "memberId": m[1].ID, "for": []string{m[0].ID, m[1].ID, m[2].ID}}, nil), http.StatusCreated)
	want(t, "for nobody", bo.do("POST", base+"/ledger", map[string]any{"kind": "spent", "date": "2027-05-14", "amount": 1,
		"categoryId": car, "for": []string{"nobody"}}, nil), http.StatusBadRequest, "invalid_group_entry")
	var ge groupEntries
	bo.do("GET", base+"/ledger", nil, &ge)
	if sh := ge.Entries[0].Shares; len(sh) != 3 || sh[0].Amount != 4000 || ge.Summary.Balances[3].Balance != 0 {
		t.Fatalf("shares %+v, %+v", sh, ge.Summary.Balances)
	}
}
