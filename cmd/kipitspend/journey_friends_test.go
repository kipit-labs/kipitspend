package main

// Who can be added to a shared space: connected to kipitid, one's friends; alone, everyone.

import (
	"database/sql"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// listed are the names c can add to a space, with their ids.
func listed(t *testing.T, c *client) map[string]string {
	t.Helper()
	var list []struct{ ID, Name string }
	want(t, "people", c.do("GET", "/api/people", nil, &list), http.StatusOK)
	out := map[string]string{}
	for _, p := range list {
		out[p.Name] = p.ID
	}
	return out
}

func names(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

func trip(members ...map[string]any) map[string]any {
	return map[string]any{"name": "Trip", "kind": "trip", "currency": "EUR", "members": members}
}

// unfriend ends a friendship at kipitid, as another app would.
func (w *world) unfriend(a, b string) {
	w.t.Helper()
	st := sqlite.SyncedFriendships{Store: w.app.st}
	p := kipitid.New(kipitid.Config{Issuer: w.k.URL, ClientID: "kipitspend", ClientSecret: oidcSecret, AppURL: appURL}, nil).
		Puller(st.People(w.k.URL), st)
	if err := p.Friends(social.NewService(st, time.Now)).RemoveFriend(w.t.Context(), w.idOf(a), w.idOf(b)); err != nil {
		w.t.Fatal(err)
	}
}

// Connected, only friends are listed and added; anyone else is refused as an id nobody has, whichever way they'd come
// in. A friendship ended later takes nobody out of a space, nor out of its entries.
func TestJourneyFriendsOnly(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.signIn("sub-cy", "Cy")
	w.signIn("sub-di", "Di")
	for friend, accepted := range map[string]bool{"sub-bo": true, "sub-di": false} { // Di hasn't answered
		if err := w.k.Befriend("sub-ana", friend, accepted); err != nil {
			t.Fatal(err)
		}
	}
	w.pull()
	if got := names(listed(t, ana)); !slices.Equal(got, []string{"Bo"}) {
		t.Errorf("ana can add %v", got)
	}

	var g groupJSON
	want(t, "with a friend and a guest", ana.do("POST", "/api/spaces", trip(map[string]any{"userId": w.idOf("sub-bo")}, map[string]any{"name": "Sam"}), &g),
		http.StatusCreated)
	space := "/api/spaces/" + g.ID
	bos, sam := g.Members[1].ID, g.Members[2].ID
	for what, ask := range map[string]func(id string) response{
		"a new space": func(id string) response {
			return ana.do("POST", "/api/spaces", trip(map[string]any{"userId": id}), nil)
		},
		"a member": func(id string) response { return ana.do("POST", space+"/members", map[string]any{"userId": id}, nil) },
		"a guest made a person": func(id string) response {
			return ana.do("PATCH", space+"/members/"+sam, map[string]any{"userId": id}, nil)
		},
	} {
		nobody := ask("01JNOBODY")
		want(t, what+", nobody", nobody, http.StatusBadRequest, "invalid_member")
		for _, subject := range []string{"sub-cy", "sub-di"} {
			if got := ask(w.idOf(subject)); got.status != nobody.status || got.String() != nobody.String() {
				t.Errorf("%s, %s: %d %s, for nobody %d %s", what, subject, got.status, got, nobody.status, nobody)
			}
		}
	}

	w.unfriend("sub-bo", "sub-ana")
	if got := listed(t, ana); len(got) != 0 {
		t.Errorf("friends still: %v", got)
	}
	want(t, "bo, in the space still", bo.do("GET", space, nil, &g), http.StatusOK)
	if len(g.Members) != 3 || g.Members[1].Name != "Bo" {
		t.Errorf("members = %+v", g.Members)
	}
	want(t, "an expense bo paid", ana.do("POST", space+"/ledger", map[string]any{"kind": "spent", "date": "2026-11-15", "amount": 900,
		"categoryId": byName(t, spaceCategories(t, ana, space), "expense", "Food"), "memberId": bos, "for": []string{bos, sam}}, nil), http.StatusCreated)
	want(t, "bo's part", ana.do("PATCH", space+"/members/"+bos, map[string]any{"weight": 2, "role": "viewer"}, nil), http.StatusOK)
	// An expense names him, so he stays, as a guest: who is in the space is kipitid's to say.
	want(t, "bo, removed", ana.do("DELETE", space+"/members/"+bos, nil, nil), http.StatusNoContent)
	want(t, "bo, out", bo.do("GET", space, nil, nil), http.StatusNotFound)
	var after groupJSON
	want(t, "the space without bo", ana.do("GET", space, nil, &after), http.StatusOK)
	if m := after.Members[1]; m.ID != bos || m.Name != "Bo" || m.UserID != "" || m.Weight != 2 {
		t.Errorf("bo, removed = %+v", m)
	}
}

// After the upgrade that started keeping friendships, or before a first sync: friends are loading, not missing, until a
// sync is done, and one cut short is done again by the next. Guests need no friends.
func TestJourneyFriendsLoading(t *testing.T) {
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	for subject, name := range map[string]string{"sub-bo": "Bo", "sub-cy": "Cy"} {
		w.signIn(subject, name)
		if err := w.k.Befriend("sub-ana", subject, true); err != nil {
			t.Fatal(err)
		}
	}
	w.pull()
	db, err := sql.Open("sqlite", w.app.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	exec := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	upgrade := func() { // as the migration leaves it
		exec("DELETE FROM friendships")
		exec(`UPDATE settings SET value = '{"Epoch":"","Seq":1}' WHERE key = 'kipitid_cursor'`)
	}
	upgrade()
	loading := func(when string) {
		t.Helper()
		want(t, when, ana.do("GET", "/api/people", nil, nil), http.StatusServiceUnavailable, "friends_loading")
		want(t, when+", adding a friend", ana.do("POST", "/api/spaces", trip(map[string]any{"userId": w.idOf("sub-bo")}), nil),
			http.StatusServiceUnavailable, "friends_loading")
		want(t, when+", adding a guest", ana.do("POST", "/api/spaces", trip(map[string]any{"name": "Sam"}), nil), http.StatusCreated)
	}
	loading("upgraded")
	upgrade() // the space made with a guest, at kipitid, had the app pull

	exec("CREATE TRIGGER cut AFTER INSERT ON friendships WHEN (SELECT count(*) FROM friendships) = 2 BEGIN SELECT RAISE(ABORT, 'cut'); END")
	if err := w.app.sync(t.Context()); err == nil {
		t.Fatal("the sync wasn't cut short")
	}
	loading("cut short")
	exec("DROP TRIGGER cut")
	w.pull()
	if got := names(listed(t, ana)); !slices.Equal(got, []string{"Bo", "Cy"}) {
		t.Errorf("ana can add %v", got)
	}
}

// Alone, nobody can make friends: everyone is listed.
func TestJourneyPeopleAlone(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	app.join(t, admin, "bo@kipitspend.test", "Bo")
	all := listed(t, admin)
	if got := names(all); !slices.Equal(got, []string{"Admin", "Bo"}) {
		t.Errorf("people = %v", got)
	}
	want(t, "with bo", admin.do("POST", "/api/spaces", trip(map[string]any{"userId": all["Bo"]}), nil), http.StatusCreated)
}

// Upgraded with kipitid gone for good, before the sync that brings friends: kipitspend can still leave it, and then
// lists everyone.
func TestJourneyLeaveBeforeFriends(t *testing.T) {
	w := connected(t)
	w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	w.pull()
	if err := w.app.st.SetSetting(t.Context(), "kipitid_cursor", `{"Epoch":"","Seq":1}`); err != nil {
		t.Fatal(err)
	}
	l := &leaving{world: w, path: w.app.path}
	out, err := l.leave("sub-ana@kipitspend.test", w.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	app := w.app.restarted(t, func(*config.Config) {})
	if got := names(listed(t, choose(t, app, out, ""))); !slices.Equal(got, []string{"Ana", "Bo"}) {
		t.Errorf("ana can add %v", got)
	}
}
