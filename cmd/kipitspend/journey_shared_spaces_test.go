package main

// The spaces kipitid holds for every kipit app: made, changed and left here or in another app, with the money staying
// kipitspend's. clienttest's fake kipitid runs the real rules.

import (
	"net/http"
	"slices"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/spaces"
)

type linkedJSON struct {
	groupJSON
	Linked       bool
	Starts, Ends string
	Budget       int64
}

type listedJSON struct {
	spaceJSON
	Currency string
	Waiting  bool
}

// friends is a connected world of Ana, signed in, with friends Bo, signed in, and Cy, who never was; Di is no friend.
func friends(t *testing.T) (w *world, ana, bo *client) {
	t.Helper()
	w = connected(t)
	ana, bo = w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.k.SetUser(kipitidUser("sub-cy", "Cy"))
	w.k.SetUser(kipitidUser("sub-di", "Di"))
	for _, f := range []string{"sub-bo", "sub-cy"} {
		if err := w.k.Befriend("sub-ana", f, true); err != nil {
			t.Fatal(err)
		}
	}
	w.pull()
	return w, ana, bo
}

func kipitidUser(subject, name string) kipitid.User {
	return kipitid.User{Subject: subject, Name: name}
}

func (w *world) space(c *client, path string) linkedJSON {
	w.t.Helper()
	var g linkedJSON
	want(w.t, "the space", c.do("GET", path, nil, &g), http.StatusOK)
	return g
}

// sharedOf are the shared spaces c lists.
func sharedOf(t *testing.T, c *client) []listedJSON {
	t.Helper()
	var all []listedJSON
	want(t, "spaces", c.do("GET", "/api/spaces", nil, &all), http.StatusOK)
	return slices.DeleteFunc(all, func(s listedJSON) bool { return s.Kind == "personal" })
}

// there has another app act on kipitid's spaces, and kipitspend pull.
func (w *world) there(do func(*spaces.Service) error) {
	w.t.Helper()
	if err := w.k.ActOnSpaces(do); err != nil {
		w.t.Fatal(err)
	}
	w.pull()
}

func (g groupJSON) member(name string) (id, user, role string, weight int64) {
	for _, m := range g.Members {
		if m.Name == name {
			return m.ID, m.UserID, m.Role, m.Weight
		}
	}
	return "", "", "", 0
}

// A space made here is made at kipitid once, with the people in it and not the guests; its name and members change
// there, its budget and parts here.
func TestJourneySpaceMadeHere(t *testing.T) {
	w, ana, bo := friends(t)
	var g linkedJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "Vercors", "kind": "trip", "currency": "CHF", "budget": 50000,
		"starts": "2027-06-12", "ends": "2027-06-14", "weight": 2,
		"members": []map[string]any{{"userId": w.idOf("sub-bo"), "weight": 3}, {"name": "Sam"}}}, &g), http.StatusCreated)
	if !g.Linked || g.Currency != "CHF" || g.Budget != 50000 || len(g.Members) != 3 || g.Members[1].Weight != 3 {
		t.Fatalf("made %+v", g)
	}
	sp := w.k.Spaces()
	if len(sp) != 1 || sp[0].Name != "Vercors" || sp[0].Starts != "2027-06-12" || len(sp[0].Members) != 2 || sp[0].Members[1].Role != spaces.Editor {
		t.Fatalf("at kipitid: %+v", sp)
	}
	w.pull()
	for _, c := range []*client{ana, bo} {
		if l := sharedOf(t, c); len(l) != 1 || l[0].ID != g.ID || l[0].Waiting {
			t.Fatalf("listed %+v", l)
		}
	}

	base := "/api/spaces/" + g.ID
	var got linkedJSON
	want(t, "edit", ana.do("PATCH", base, map[string]any{"name": "Vercors 2", "budget": 60000, "closed": true}, &got), http.StatusOK)
	if got.Name != "Vercors 2" || got.Budget != 60000 || got.ClosedAt == nil {
		t.Errorf("edited %+v", got)
	}
	if sp := w.k.Spaces()[0]; sp.Name != "Vercors 2" || sp.ArchivedAt == nil {
		t.Errorf("edited, at kipitid: %+v", sp)
	}
	want(t, "one date", ana.do("PATCH", base, map[string]any{"ends": ""}, nil), http.StatusBadRequest, "invalid_space_dates")
	want(t, "currency", ana.do("PATCH", base, map[string]any{"currency": "EUR"}, nil), http.StatusConflict, "currency_locked")

	// Members: a friend, a guest who becomes one, a role, a part.
	want(t, "bo twice", ana.do("POST", base+"/members", map[string]any{"userId": w.idOf("sub-bo")}, nil), http.StatusConflict, "member_taken")
	want(t, "a stranger", ana.do("POST", base+"/members", map[string]any{"userId": w.idOf("sub-di")}, nil), http.StatusBadRequest, "invalid_member")
	sam, _, _, _ := g.member("Sam")
	want(t, "sam is bo", ana.do("PATCH", base+"/members/"+sam, map[string]any{"userId": w.idOf("sub-bo")}, nil), http.StatusConflict, "member_taken")
	want(t, "sam is cy", ana.do("PATCH", base+"/members/"+sam, map[string]any{"userId": w.idOf("sub-cy"), "role": "viewer", "weight": 4}, nil), http.StatusOK)
	boM, _, _, _ := g.member("Bo")
	want(t, "bo owns", ana.do("PATCH", base+"/members/"+boM, map[string]any{"role": "owner"}, nil), http.StatusOK)
	w.pull()
	got = w.space(ana, base)
	if id, user, role, weight := got.member("Cy"); id != sam || user != w.idOf("sub-cy") || role != "viewer" || weight != 4 || len(got.Members) != 3 {
		t.Errorf("sam, now cy: %+v", got.Members)
	}
	if ms := w.k.Spaces()[0].Members; len(ms) != 3 || ms[1].Role != spaces.Owner || ms[2].Subject != "sub-cy" || ms[2].Role != spaces.Viewer {
		t.Errorf("members at kipitid: %+v", ms)
	}
	// Cy, whom no entry names, goes without a trace, and comes back with a part.
	want(t, "remove cy", ana.do("DELETE", base+"/members/"+sam, nil, nil), http.StatusNoContent)
	if got = w.space(ana, base); len(got.Members) != 2 {
		t.Errorf("without cy: %+v", got.Members)
	}
	want(t, "cy again", ana.do("POST", base+"/members", map[string]any{"userId": w.idOf("sub-cy"), "weight": 5}, nil), http.StatusCreated)
	if _, _, role, weight := w.space(ana, base).member("Cy"); role != "editor" || weight != 5 {
		t.Errorf("cy again: %s, %d", role, weight)
	}

	// Deleted here, it goes everywhere.
	want(t, "delete", bo.do("DELETE", base, nil, nil), http.StatusNoContent)
	if len(w.k.Spaces()) != 0 || len(sharedOf(t, ana)) != 0 {
		t.Errorf("left: %+v, %+v", w.k.Spaces(), sharedOf(t, ana))
	}
}

// A trip made in another app waits until someone who writes in it uses it here. Someone taken out there stays here as a
// guest with their history, theirs again once back.
func TestJourneySpaceMadeElsewhere(t *testing.T) {
	w, ana, bo := friends(t)
	want(t, "ana's currency", ana.do("PATCH", "/api/me", map[string]any{"homeCurrency": "CHF"}, nil), http.StatusOK)
	var id string
	w.there(func(s *spaces.Service) (err error) {
		id, err = s.Create(t.Context(), "sub-ana", spaces.Space{Name: "Vercors", Kind: spaces.Trip,
			Members: []spaces.Member{{PersonID: "sub-bo", Role: spaces.Editor}, {PersonID: "sub-cy", Role: spaces.Viewer}}})
		return err
	})
	l := sharedOf(t, bo)
	if len(l) != 1 || !l[0].Waiting || l[0].Name != "Vercors" || l[0].Currency != "CHF" {
		t.Fatalf("bo lists %+v", l)
	}
	base := "/api/spaces/" + l[0].ID
	want(t, "euros", ana.do("PATCH", base, map[string]any{"currency": "EUR"}, nil), http.StatusOK)
	want(t, "no currency", ana.do("PATCH", base, map[string]any{"currency": "XXY"}, nil), http.StatusBadRequest, "invalid_group")
	want(t, "start", bo.do("POST", base+"/start", nil, nil), http.StatusNoContent)
	if l := sharedOf(t, ana); len(l) != 1 || l[0].Waiting || l[0].Currency != "EUR" {
		t.Fatalf("started: %+v", l)
	}
	g := w.space(ana, base)
	boM, _, _, _ := g.member("Bo")
	food := byName(t, spaceCategories(t, ana, base), "expense", "Food")
	want(t, "bo pays", bo.do("POST", base+"/ledger", map[string]any{"kind": "spent", "date": "2027-06-12", "amount": 900, "categoryId": food,
		"memberId": boM}, nil), http.StatusCreated)
	want(t, "currency, used", ana.do("PATCH", base, map[string]any{"currency": "CHF"}, nil), http.StatusConflict, "currency_locked")

	w.there(func(s *spaces.Service) error { return s.RemoveMember(t.Context(), "sub-ana", id, "sub-bo") })
	want(t, "bo, out", bo.do("GET", base, nil, nil), http.StatusNotFound)
	if mID, user, role, _ := w.space(ana, base).member("Bo"); mID != boM || user != "" || role != "" {
		t.Errorf("bo, out: %q %q %q", mID, user, role)
	}
	want(t, "bo, back", ana.do("POST", base+"/members", map[string]any{"userId": w.idOf("sub-bo"), "role": "viewer"}, nil), http.StatusCreated)
	g = w.space(bo, base)
	if mID, _, role, _ := g.member("Bo"); mID != boM || role != "viewer" || len(g.Members) != 3 {
		t.Errorf("bo, back: %+v", g.Members)
	}
	want(t, "bo leaves", bo.do("POST", base+"/leave", nil, nil), http.StatusNoContent)
	if ms := w.k.Spaces()[0].Members; len(ms) != 2 {
		t.Errorf("bo left, at kipitid: %+v", ms)
	}
	want(t, "the last owner", ana.do("POST", base+"/leave", nil, nil), http.StatusConflict, "last_owner")

	// Deleted there, its money stays, in a space of kipitspend's own.
	w.there(func(s *spaces.Service) error { return s.Delete(t.Context(), "sub-ana", id) })
	if g = w.space(ana, base); g.Linked || g.Name != "Vercors" {
		t.Errorf("deleted elsewhere: %+v", g)
	}
	want(t, "its own now", ana.do("PATCH", base, map[string]any{"name": "Ours"}, nil), http.StatusOK)
}

// A space from before is connected by an owner, once the people in it are their friends: nothing of its money changes.
func TestJourneySpaceConnected(t *testing.T) {
	alone := newTestApp(t)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "sub-ana@kipitspend.test", "Ana")
	bo := alone.join(t, admin, "sub-bo@kipitspend.test", "Bo")
	var g linkedJSON
	want(t, "create", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR",
		"members": []map[string]any{{"userId": me(t, bo).ID, "weight": 3}, {"name": "Sam"}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	food := byName(t, spaceCategories(t, ana, base), "expense", "Food")
	want(t, "spend", ana.do("POST", base+"/ledger", map[string]any{"kind": "spent", "date": "2027-06-12", "amount": 1000, "categoryId": food,
		"memberId": g.Members[0].ID}, nil), http.StatusCreated)
	want(t, "alone", ana.do("POST", base+"/connect", nil, nil), http.StatusConflict, "space_needs_kipitid")

	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	k.SetUser(kipitidUser("sub-ana", "Ana"))
	k.SetUser(kipitidUser("sub-bo", "Bo"))
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	l := &leaving{world: w}
	want(t, "ana not linked", ana.do("POST", base+"/connect", nil, nil), http.StatusConflict, "space_needs_kipitid")
	ana = l.linkAt("sub-ana", "")
	want(t, "bo not linked", ana.do("POST", base+"/connect", nil, nil), http.StatusBadRequest, "not_friend")
	bo = l.linkAt("sub-bo", "")
	want(t, "bo no friend", ana.do("POST", base+"/connect", nil, nil), http.StatusBadRequest, "not_friend")
	if len(k.Spaces()) != 0 {
		t.Fatalf("refused, yet at kipitid: %+v", k.Spaces())
	}
	if err := k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	want(t, "closed", ana.do("PATCH", base, map[string]any{"closed": true}, nil), http.StatusOK)
	want(t, "connect a closed one", ana.do("POST", base+"/connect", nil, nil), http.StatusBadRequest, "invalid_group")
	want(t, "open", ana.do("PATCH", base, map[string]any{"closed": false}, nil), http.StatusOK)

	money := tables(t, alone.path)
	var got linkedJSON
	want(t, "connect", ana.do("POST", base+"/connect", nil, &got), http.StatusOK)
	want(t, "connect again", ana.do("POST", base+"/connect", nil, nil), http.StatusOK)
	w.pull()
	if !got.Linked || len(got.Members) != 3 || len(k.Spaces()) != 1 || len(k.Spaces()[0].Members) != 2 {
		t.Fatalf("connected %+v, at kipitid %+v", got, k.Spaces())
	}
	for _, c := range []*client{ana, bo} {
		if l := sharedOf(t, c); len(l) != 1 || l[0].ID != g.ID || l[0].Waiting {
			t.Errorf("listed %+v", l)
		}
	}
	after := tables(t, alone.path)
	for _, name := range []string{"entries", "entry_shares", "space_members", "categories"} {
		if !slices.Equal(money[name], after[name]) {
			t.Errorf("connecting changed %s: %v\nwas %v", name, after[name], money[name])
		}
	}
	id := k.Spaces()[0].ID
	w.there(func(s *spaces.Service) error {
		name := "Our flat"
		return s.Edit(t.Context(), "sub-ana", id, spaces.Change{Name: &name})
	})
	if g := w.space(bo, base); g.Name != "Our flat" || g.Members[1].Weight != 3 {
		t.Errorf("renamed elsewhere: %+v", g)
	}
}
