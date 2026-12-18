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
