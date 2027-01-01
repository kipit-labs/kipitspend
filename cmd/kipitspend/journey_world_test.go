package main

// What other kipit apps ask kipitspend as a person, with a pass from kipitid.

import (
	"net/http"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/spaces"
)

type moneyJSON struct {
	Space, Currency string
	Budget, Spent   int64
	CanAdd          bool
	Members         []struct {
		ID, Name string
		Me       bool
		Balance  int64
	}
	Categories []struct {
		ID, Name string
		Spent    int64
	}
}

func (w *world) with(token string) *client {
	c := w.app.client(w.t)
	c.http.Transport = bearer(token)
	return c
}

func (w *world) pass(subject string, write bool) *client {
	return w.with(w.k.PassFrom("kipitogether", subject, write))
}

// tripThere is a friends world with a trip Ana made in another app, Bo in it to see.
func tripThere(t *testing.T) (w *world, ana, bo *client, path string) {
	t.Helper()
	w, ana, bo = friends(t)
	var id string
	w.there(func(s *spaces.Service) (err error) {
		id, err = s.Create(t.Context(), "sub-ana", spaces.Space{Name: "Vercors", Kind: spaces.Trip,
			Members: []spaces.Member{{PersonID: "sub-bo", Role: spaces.Viewer}}})
		return err
	})
	return w, ana, bo, "/api/world/v1/spaces/" + id
}

func TestJourneyWorldMoney(t *testing.T) {
	w, ana, bo, path := tripThere(t)
	var which struct{ App string }
	want(t, "which app", w.app.client(t).do("GET", "/api/world/v1/app", nil, &which), http.StatusOK)
	if which.App != "kipitspend" {
		t.Errorf("app %q", which.App)
	}

	var m moneyJSON
	want(t, "before any money", w.pass("sub-ana", false).do("GET", path+"/money", nil, &m), http.StatusOK)
	if m.Spent != 0 || !m.CanAdd || len(m.Members) != 2 || !m.Members[0].Me || m.Members[1].Me || len(m.Categories) == 0 {
		t.Fatalf("money %+v", m)
	}
	if l := sharedOf(t, ana); len(l) != 1 || !l[0].Waiting {
		t.Fatalf("looking at it uses it here: %+v", l)
	}

	add := map[string]any{"date": "2027-06-12", "amount": 2450, "categoryId": m.Categories[0].ID, "note": "Lunch", "key": "01JDZ0000000000000000000ZV"}
	for range 2 { // sent again, once
		want(t, "add", w.pass("sub-ana", true).do("POST", path+"/expenses", add, nil), http.StatusCreated)
	}
	want(t, "budget", ana.do("PATCH", "/api/spaces/"+m.Space, map[string]any{"budget": 80000}, nil), http.StatusOK)
	var seen moneyJSON
	want(t, "bo sees it", w.pass("sub-bo", false).do("GET", path+"/money", nil, &seen), http.StatusOK)
	if seen.Spent != 2450 || seen.Budget != 80000 || seen.CanAdd || seen.Members[0].Balance != 1225 || seen.Members[1].Balance != -1225 || !seen.Members[1].Me {
		t.Errorf("bo sees %+v", seen)
	}
	if l := sharedOf(t, bo); len(l) != 1 || l[0].Waiting {
		t.Errorf("an expense uses the space here: %+v", l)
	}

	// The space's default rule shares it, as in kipitspend's own form; and someone else may have paid.
	want(t, "a rule", ana.do("POST", "/api/spaces/"+m.Space+"/rules", map[string]any{"name": "All", "default": true,
		"brackets": []map[string]any{{"upTo": 0, "bp": 10000}}}, nil), http.StatusCreated)
	add["key"], add["amount"], add["paidBy"] = "", 1000, m.Members[1].ID
	want(t, "paid by bo", w.pass("sub-ana", true).do("POST", path+"/expenses", add, nil), http.StatusCreated)
	var after moneyJSON
	want(t, "after", w.pass("sub-ana", false).do("GET", path+"/money", nil, &after), http.StatusOK)
	if after.Categories[0].Spent != 3450 || after.Categories[1].Spent != 0 {
		t.Errorf("by category %+v", after.Categories)
	}
	if after.Members[0].Balance != 225 {
		t.Errorf("by the rule %+v", after)
	}
	add["paidBy"] = "nobody"
	want(t, "paid by nobody", w.pass("sub-ana", true).do("POST", path+"/expenses", add, nil), http.StatusBadRequest, "invalid_group_entry")
}

// A pass opens what its person could open, for what it was made: nothing else is one.
func TestJourneyWorldRefuses(t *testing.T) {
	w, ana, _, path := tripThere(t)
	var m moneyJSON
	want(t, "money", w.pass("sub-ana", false).do("GET", path+"/money", nil, &m), http.StatusOK)
	add := map[string]any{"date": "2027-06-12", "amount": 100, "categoryId": m.Categories[0].ID}

	want(t, "add, to read", w.pass("sub-ana", false).do("POST", path+"/expenses", add, nil), http.StatusForbidden, "read_only_pass")
	want(t, "add, a viewer", w.pass("sub-bo", true).do("POST", path+"/expenses", add, nil), http.StatusForbidden, "forbidden_role")
	for _, c := range []*client{w.pass("sub-cy", true), w.pass("sub-di", true)} {
		want(t, "not in it", c.do("GET", path+"/money", nil, nil), http.StatusNotFound, "not_found")
		want(t, "not in it, add", c.do("POST", path+"/expenses", add, nil), http.StatusNotFound, "not_found")
	}
	want(t, "by its id here", w.pass("sub-ana", false).do("GET", "/api/world/v1/spaces/"+m.Space+"/money", nil, nil), http.StatusNotFound, "not_found")

	pass := w.k.PassFrom("kipitogether", "sub-ana", true)
	want(t, "a pass elsewhere", w.with(pass).do("GET", "/api/spaces", nil, nil), http.StatusUnauthorized, "signed_out")
	head, rest, _ := strings.Cut(pass, ".")
	for what, c := range map[string]*client{"a session": ana, "no pass": w.app.client(t), "garbage": w.with("a.b.c"),
		"a forged one": w.with(head + "." + rest[:len(rest)-8] + "AAAAAAAA"), "nobody": w.pass("sub-nobody", true)} {
		want(t, what, c.do("GET", path+"/money", nil, nil), http.StatusUnauthorized, "signed_out")
		want(t, what+", add", c.do("POST", path+"/expenses", add, nil), http.StatusUnauthorized, "signed_out")
	}
	// Another app's pass.
	other := clienttest.NewKipitid(t, "kipitdocs", oidcSecret)
	want(t, "another kipitid's", w.with(other.PassFrom("kipitogether", "sub-ana", true)).do("GET", path+"/money", nil, nil), http.StatusUnauthorized, "signed_out")
	w.k.ClientID = "kipitdocs"
	forDocs := w.k.PassFrom("kipitogether", "sub-ana", true)
	w.k.ClientID = "kipitspend"
	want(t, "for another app", w.with(forDocs).do("GET", path+"/money", nil, nil), http.StatusUnauthorized, "signed_out")

	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Banned: true})
	w.pull()
	want(t, "banned", w.with(pass).do("GET", path+"/money", nil, nil), http.StatusUnauthorized, "signed_out")
}
