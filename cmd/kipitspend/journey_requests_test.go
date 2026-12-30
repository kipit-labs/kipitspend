package main

// Making friends from kipitspend, connected to kipitid: requests, blocks, and what a friend sees of one's money (nothing).

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"
)

type personJSON struct{ ID, Name, Picture string }

type connectionsJSON struct{ Friends, Incoming, Outgoing []personJSON }

func connectionsOf(t *testing.T, c *client) string {
	t.Helper()
	var cs connectionsJSON
	want(t, "connections", c.do("GET", "/api/social/connections", nil, &cs), http.StatusOK)
	who := func(ps []personJSON) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Name)
		}
		return strings.Join(out, ",")
	}
	return who(cs.Friends) + "|" + who(cs.Incoming) + "|" + who(cs.Outgoing)
}

// Ana finds Bo by his link and asks; he declines, she asks again and cancels, asks once more and he accepts: she can add
// him to a space. kipitid holds it all, and what is done there comes back.
func TestJourneyFriendRequests(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()
	anas, bos := "/api/social/friends/"+w.idOf("sub-ana"), "/api/social/friends/"+w.idOf("sub-bo")
	is := func(what, anas, bos string) {
		t.Helper()
		if a, b := connectionsOf(t, ana), connectionsOf(t, bo); a != anas || b != bos {
			t.Errorf("%s: ana's %q, bo's %q; want %q, %q", what, a, b, anas, bos)
		}
	}

	r := ana.do("GET", "/api/social/people/"+w.idOf("sub-bo"), nil, nil)
	want(t, "bo's link", r, http.StatusOK)
	if got, all := r.String(), `{"user":{"id":"`+w.idOf("sub-bo")+`","name":"Bo","avatarId":"sub-bo"},"visibility":"private","relation":"none","canView":false}`+"\n"; got != all {
		t.Errorf("bo's link shows %s", got)
	}
	want(t, "nobody's link", ana.do("GET", "/api/social/people/01JNOBODY", nil, nil), http.StatusNotFound, "not_found")

	want(t, "ask", ana.do("PUT", bos, nil, nil), http.StatusOK)
	is("asked", "||Bo", "|Ana|")
	if fs := w.k.Friendships(); len(fs) != 1 || fs[0].Requester != "sub-ana" || fs[0].Accepted {
		t.Errorf("kipitid's = %+v", fs)
	}
	if got := listed(t, ana); len(got) != 0 {
		t.Errorf("ana can add %v before bo says yes", got)
	}
	want(t, "decline", bo.do("DELETE", anas, nil, nil), http.StatusNoContent)
	is("declined", "||", "||")
	want(t, "ask again", ana.do("PUT", bos, nil, nil), http.StatusOK)
	want(t, "cancel", ana.do("DELETE", bos, nil, nil), http.StatusNoContent)
	is("canceled", "||", "||")
	want(t, "ask once more", ana.do("PUT", bos, nil, nil), http.StatusOK)
	want(t, "accept", bo.do("PUT", anas, nil, nil), http.StatusOK)
	is("accepted", "Bo||", "Ana||")
	want(t, "a space with bo", ana.do("POST", "/api/spaces", trip(map[string]any{"userId": w.idOf("sub-bo")}), nil), http.StatusCreated)
	want(t, "unfriend", bo.do("DELETE", anas, nil, nil), http.StatusNoContent)
	is("unfriended", "||", "||")

	want(t, "oneself", ana.do("PUT", anas, nil, nil), http.StatusBadRequest, "self_friend")
	if err := w.k.Befriend("sub-bo", "sub-ana", false); err != nil { // in another app
		t.Fatal(err)
	}
	w.pull()
	is("asked elsewhere", "|Bo|", "||Ana")
}

// Ana blocks Bo: their friendship ends, he isn't told, and his new request reaches only him. She unblocks him from her
// list. An account not linked to kipitid can be blocked, not befriended.
func TestJourneyBlockFromKipitspend(t *testing.T) {
	alone := newTestApp(t)
	lo := alone.setUp(t) // the admin, made before kipitid
	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	lo = lo.at(w.app)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	anas, bos, los := w.idOf("sub-ana"), w.idOf("sub-bo"), userID(t, lo)
	blocked := func() (names []string) {
		t.Helper()
		var ps []personJSON
		want(t, "blocks", ana.do("GET", "/api/social/blocks", nil, &ps), http.StatusOK)
		for _, p := range ps {
			names = append(names, p.Name)
		}
		return names
	}

	want(t, "block", ana.do("PUT", "/api/social/blocks/"+bos, nil, nil), http.StatusNoContent)
	if bs := k.Blocks(); len(bs) != 1 || bs[0].Blocker != "sub-ana" || !slices.Equal(blocked(), []string{"Bo"}) {
		t.Errorf("blocks = %v, kipitid's %+v", blocked(), bs)
	}
	want(t, "bo asks", bo.do("PUT", "/api/social/friends/"+anas, nil, nil), http.StatusOK)
	if a, b := connectionsOf(t, ana), connectionsOf(t, bo); a != "||" || b != "||Ana" {
		t.Errorf("bo asked: ana's %q, bo's %q", a, b)
	}
	want(t, "ana asks", ana.do("PUT", "/api/social/friends/"+bos, nil, nil), http.StatusBadRequest, "unblock_first")
	want(t, "unblock", ana.do("DELETE", "/api/social/blocks/"+bos, nil, nil), http.StatusNoContent)
	if a, b := connectionsOf(t, ana), connectionsOf(t, bo); a != "||" || b != "||" || len(k.Blocks()) != 0 {
		t.Errorf("unblocked: ana's %q, bo's %q, kipitid's blocks %+v", a, b, k.Blocks())
	}

	want(t, "ask lo", ana.do("PUT", "/api/social/friends/"+los, nil, nil), http.StatusConflict, "friends_need_kipitid")
	want(t, "lo asks", lo.do("PUT", "/api/social/friends/"+anas, nil, nil), http.StatusConflict, "friends_need_kipitid")
	want(t, "block lo", ana.do("PUT", "/api/social/blocks/"+los, nil, nil), http.StatusNoContent)
	if got := blocked(); len(got) != 1 || len(k.Blocks()) != 0 {
		t.Errorf("blocks = %v, kipitid's %+v", got, k.Blocks())
	}
	want(t, "unblock lo", ana.do("DELETE", "/api/social/blocks/"+los, nil, nil), http.StatusNoContent)
	want(t, "unfriend lo", ana.do("DELETE", "/api/social/friends/"+los, nil, nil), http.StatusNotFound, "not_found")
}

// Friends see nothing of each other's money, themselves or through their AI agents: only a shared space shows any.
func TestJourneyFriendsSeeNoMoney(t *testing.T) {
	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	set := withOIDC(k.Provider, false)
	w := connectTo(t, k, newTestAppWith(t, set))
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	w.pull()
	const secret = "Surprise party"
	food := byName(t, spaceCategories(t, ana, ana.mine("")), "expense", "Food")
	want(t, "ana's expense", ana.do("POST", ana.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-11-15", "amount": 4321,
		"currency": "EUR", "categoryId": food, "note": secret}, nil), http.StatusCreated)
	var flat groupJSON
	want(t, "ana's space", ana.do("POST", "/api/spaces", trip(map[string]any{"name": secret}), &flat), http.StatusCreated)
	want(t, "ask", ana.do("PUT", "/api/social/friends/"+w.idOf("sub-bo"), nil, nil), http.StatusOK)
	want(t, "accept", bo.do("PUT", "/api/social/friends/"+w.idOf("sub-ana"), nil, nil), http.StatusOK)
	if got := names(listed(t, bo)); !slices.Equal(got, []string{"Ana"}) {
		t.Fatalf("bo's friends = %v", got)
	}

	spaces := []string{strings.TrimPrefix(ana.mine(""), "/api/spaces/"), flat.ID}
	for route := range ownRoutes {
		method, pattern := split(route)
		if method == "GET" && !strings.Contains(pattern, "{") {
			if r := bo.do(method, pattern, nil, nil); strings.Contains(r.String(), secret) || strings.Contains(r.String(), "4321") {
				t.Errorf("%s shows ana's money: %s", route, r)
			}
		}
		if strings.Contains(pattern, "{space}") {
			for _, id := range spaces {
				want(t, route, bo.do(method, path(strings.Replace(pattern, "{space}", id, 1)), "{}", nil), http.StatusNotFound, "not_found")
			}
		}
	}
	for _, p := range []string{"/api/social/people/" + w.idOf("sub-ana"), "/api/social/connections", "/api/people"} {
		if r := bo.do("GET", p, nil, nil); !strings.Contains(r.String(), `"name":"Ana"`) || strings.Contains(r.String(), "@") || strings.Contains(r.String(), secret) {
			t.Errorf("%s: %s", p, r)
		}
	}

	local := w.app.atLocalhost(t, set)
	agent := local.agent(t, connectAgent(t, bo.at(local), agentHost(t), "read", "write").Access)
	if got := said(agent.result("list_spaces", nil)); strings.Contains(got, secret) || slices.ContainsFunc(spaces, func(id string) bool { return strings.Contains(got, id) }) {
		t.Errorf("bo's agent lists %s", got)
	}
	for _, id := range spaces {
		for tool, in := range map[string]map[string]any{
			"get_space": {}, "get_balances": {}, "list_recurring": {}, "search_entries": {}, "month_overview": {"month": "2026-11"},
			"year_overview":    {},
			"set_budget":       {"amount": "10.00"},
			"add_shared_entry": {"kind": "put_in", "date": "2026-11-15", "amount": "1.00", "memberId": flat.Members[0].ID},
		} {
			in["space"] = id
			agent.refused(tool, in, "no such space")
		}
	}
}

// Alone, there are no friends to make: the routes aren't there.
func TestNoFriendsAlone(t *testing.T) {
	app := newTestApp(t)
	admin := app.setUp(t)
	for _, p := range []string{"/api/social/connections", "/api/social/blocks", "/api/social/people/" + userID(t, admin)} {
		want(t, p, admin.do("GET", p, nil, nil), http.StatusNotFound, "not_found")
	}
}
