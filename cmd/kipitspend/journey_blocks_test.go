package main

// Blocks and pictures, which kipitid's sync brings: someone blocked can't be added to a shared space, either way round;
// what two people share already stays.

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitspend/internal/config"
)

// The reads kipitspend makes of people one shares no space with: friends, a person found by their link, the list to pick
// from, and each way to add someone by their id. An AI agent has none: its tools show a space's members, and add nobody.
func TestBlockedPeople(t *testing.T) {
	socialtest.RunBlocked(t, func(t *testing.T) socialtest.BlockedFixture {
		w := connected(t)
		by, subject, space := map[string]*client{}, map[string]string{}, map[string]groupJSON{}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			w.pull()
		}
		add := func(ask func(c *client, g groupJSON, other string) response) func(viewer, other string) string {
			return func(viewer, other string) string {
				r := ask(by[viewer], space[viewer], other)
				// The id at kipitid is another id of theirs: the suite compares two people's answers but for their ids.
				return strconv.Itoa(r.status) + strings.ReplaceAll(r.String(), subject[other], other)
			}
		}
		return socialtest.BlockedFixture{
			NewPerson: func(name string, _ social.Visibility) string {
				sub := "sub-" + strconv.Itoa(len(by))
				c := w.signIn(sub, name)
				w.pull()
				id := w.idOf(sub)
				var g groupJSON
				want(t, "a space", c.do("POST", "/api/spaces", trip(map[string]any{"name": "Sam"}), &g), http.StatusCreated)
				by[id], subject[id], space[id] = c, sub, g
				return id
			},
			Befriend: func(a, b string) { must(w.k.Befriend(subject[a], subject[b], true)) },
			Block:    func(a, b string) { must(w.k.Block(subject[a], subject[b])) },
			Reads: []socialtest.BlockedRead{
				{Name: "their link", Names: true, Read: add(func(c *client, _ groupJSON, other string) response {
					return c.do("GET", "/api/social/people/"+other, nil, nil)
				})},
				{Name: "the friends", Read: add(func(c *client, _ groupJSON, _ string) response {
					return c.do("GET", "/api/social/connections", nil, nil)
				})},
				{Name: "the people to add", Read: add(func(c *client, _ groupJSON, _ string) response { return c.do("GET", "/api/people", nil, nil) })},
				{Name: "a new space with them", Read: add(func(c *client, _ groupJSON, other string) response {
					return c.do("POST", "/api/spaces", trip(map[string]any{"userId": other}), nil)
				})},
				{Name: "adding them", Read: add(func(c *client, g groupJSON, other string) response {
					return c.do("POST", "/api/spaces/"+g.ID+"/members", map[string]any{"userId": other}, nil)
				})},
				{Name: "a guest made them", Read: add(func(c *client, g groupJSON, other string) response {
					return c.do("PATCH", "/api/spaces/"+g.ID+"/members/"+g.Members[1].ID, map[string]any{"userId": other}, nil)
				})},
			},
		}
	})
}

// A space two people share is the same for both once one blocks the other: members, entries, balances, settling. Lifting
// the block brings no friendship back; leaving kipitid keeps it.
func TestJourneyBlockInASharedSpace(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	var g groupJSON
	want(t, "a space", ana.do("POST", "/api/spaces", trip(map[string]any{"userId": w.idOf("sub-bo")}), &g), http.StatusCreated)
	space, bos := "/api/spaces/"+g.ID, g.Members[1].ID
	spend := map[string]any{"kind": "spent", "date": "2026-11-15", "amount": 900, "memberId": bos, "for": []string{g.Members[0].ID, bos},
		"categoryId": byName(t, spaceCategories(t, ana, space), "expense", "Food")}
	want(t, "an expense", ana.do("POST", space+"/ledger", spend, nil), http.StatusCreated)
	reads := func(c *client) (all string) {
		for _, p := range []string{"", "/ledger", "/recurring", "/export.csv"} {
			r := c.do("GET", space+p, nil, nil)
			want(t, p, r, http.StatusOK)
			all += r.String()
		}
		return all
	}
	anas, bosView := reads(ana), reads(bo)

	if err := w.k.Block("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	if reads(ana) != anas || reads(bo) != bosView {
		t.Error("the block changed the space")
	}
	want(t, "bo, adding", bo.do("POST", space+"/ledger", spend, nil), http.StatusCreated)
	want(t, "bo's part", ana.do("PATCH", space+"/members/"+bos, map[string]any{"weight": 2}, nil), http.StatusOK)

	if err := w.k.Unblock("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	if got := listed(t, ana); len(got) != 0 {
		t.Errorf("unblocked, ana can add %v", got)
	}
	if err := w.k.Block("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	l := &leaving{world: w, path: w.app.path}
	out, err := l.leave("sub-ana@kipitspend.test", w.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	alone := choose(t, w.app.restarted(t, func(*config.Config) {}), out, "")
	if got := names(listed(t, alone)); !slices.Equal(got, []string{"Ana"}) {
		t.Errorf("off kipitid, ana can add %v", got)
	}
	want(t, "bo, off kipitid", alone.do("POST", "/api/spaces", trip(map[string]any{"userId": g.Members[1].UserID}), nil), http.StatusBadRequest, "invalid_member")
}

// Everyone signed in sees people's pictures, served by kipitspend, and their id at kipitid, to draw their avatar from; a share link and a server alone show none.
func TestJourneyPictures(t *testing.T) {
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	w.signIn("sub-bo", "Bo")
	w.k.SetUser(kipitid.User{Subject: "sub-bo", Name: "Bo", Picture: "p1"})
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Picture: "a1"})
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	route := func(id, version string) string {
		return strings.Replace(strings.TrimPrefix(socialhttp.PictureRoute, "GET "), "{id}", id, 1) + "?v=" + version
	}
	bo := w.idOf("sub-bo")
	type withPicture struct{ Picture, AvatarID string }
	var mine withPicture
	want(t, "me", ana.do("GET", "/api/me", nil, &mine), http.StatusOK)
	var people []withPicture
	want(t, "people", ana.do("GET", "/api/people", nil, &people), http.StatusOK)
	var g struct {
		ID      string
		Members []withPicture
	}
	want(t, "a space", ana.do("POST", "/api/spaces", trip(map[string]any{"userId": bo}, map[string]any{"name": "Sam"}), &g), http.StatusCreated)
	if want := []withPicture{{"a1", "sub-ana"}, {"p1", "sub-bo"}, {}}; mine != want[0] || !slices.Equal(people, want[1:2]) || !slices.Equal(g.Members, want) {
		t.Errorf("pictures: mine %v, people %v, members %v", mine, people, g.Members)
	}
	r := ana.do("GET", route(bo, "p1"), nil, nil)
	want(t, "bo's", r, http.StatusOK)
	if r.String() != string(clienttest.Picture("p1")) || r.header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("bo's picture = %s %v", r, r.header)
	}
	want(t, "an old one", ana.do("GET", route(bo, "p0"), nil, nil), http.StatusNotFound, "not_found")
	want(t, "nobody's", ana.do("GET", route("01JNOBODY", "p1"), nil, nil), http.StatusNotFound, "not_found")

	var link struct{ Token string }
	want(t, "a link", ana.do("POST", "/api/spaces/"+g.ID+"/links", map[string]any{"days": 1}, &link), http.StatusCreated)
	if r := w.app.client(t).do("GET", "/api/shared/"+link.Token, nil, nil); r.status != http.StatusOK || strings.Contains(r.String(), "picture") ||
		strings.Contains(r.String(), "avatarId") || strings.Contains(r.String(), "sub-") {
		t.Errorf("shared: %d %s", r.status, r)
	}

	app := newTestApp(t)
	want(t, "alone", app.setUp(t).do("GET", route("x", "p1"), nil, nil), http.StatusNotFound, "not_found")
}
