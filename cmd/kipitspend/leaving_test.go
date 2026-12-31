package main

// The world the journeys of journey_leave_test.go take off kipitid.

import (
	"bytes"
	"database/sql"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// money are the tables of what people keep here.
var money = []string{"spaces", "space_members", "space_rules", "space_links", "categories", "entries", "entry_shares", "budgets",
	"recurring", "payment_methods", "import_mappings", "rates_used"}

// leaving is a world kipitspend was used in for a while: its own admin and Fay from before kipitid, Fay linked since;
// Ana, kipitid's admin, Bo and Oz, its other admin, who signed in from kipitid, Bo signed out everywhere since; Cy and
// Di, who never did; Eve, banned there. Ana owns a flat shared with Bo, Cy (who only reads), Eve and a guest.
type leaving struct {
	*world
	path   string
	ids    map[string]string // by subject
	flat   string
	link   string            // the token of the flat's share link
	agents map[string]string // the access tokens of the agents of Ana, Bo, Eve and the app's own admin
}

func (l *leaving) asAdmin(subject string) *client {
	l.t.Helper()
	return l.signInFrom(&clienttest.User{Subject: subject, Groups: []string{"kipitspend:admin"}, AMR: []string{"pwd", "mfa"}})
}

// linkAt signs subject in at kipitid, where kipitspend asks for the password of their account, and links it. code
// passes the second factor of an account with one.
func (l *leaving) linkAt(subject, code string) *client {
	l.t.Helper()
	l.k.SignIn(&clienttest.User{Subject: subject, Email: subject + "@kipitspend.test", Name: subject})
	b := l.app.browser(l.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		l.t.Fatalf("%s landed on %s", subject, at)
	}
	linked := b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil)
	if code == "" {
		want(l.t, "link "+subject, linked, http.StatusOK)
		return b
	}
	want(l.t, "link "+subject, linked, http.StatusAccepted)
	want(l.t, "their second factor", b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil), http.StatusOK)
	return b
}

func newLeaving(t *testing.T) *leaving {
	t.Helper()
	alone := newTestApp(t)
	admin := alone.setUp(t)
	alone.join(t, admin, "sub-fay@kipitspend.test", "Fay")

	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	l := &leaving{path: alone.path, ids: map[string]string{}, agents: map[string]string{}}
	l.world = connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	people := map[string]string{"sub-ana": "Ana", "sub-bo": "Bo", "sub-oz": "Oz", "sub-cy": "Cy", "sub-di": "Di", "sub-eve": "Eve", "sub-fay": "Fay"}
	for subject, name := range people {
		k.SetUser(kipitid.User{Subject: subject, Name: name})
	}
	for _, friend := range []string{"sub-bo", "sub-cy", "sub-eve"} { // Ana shares the flat with them
		if err := k.Befriend("sub-ana", friend, true); err != nil {
			t.Fatal(err)
		}
	}
	l.pull()
	for subject := range people {
		u, err := l.bySubject(subject)
		if err != nil {
			t.Fatal(err)
		}
		l.ids[subject] = u.ID
	}
	ana, bo := l.asAdmin("sub-ana"), l.signInFrom(&clienttest.User{Subject: "sub-bo"})
	eve := l.signInFrom(&clienttest.User{Subject: "sub-eve"})
	l.asAdmin("sub-oz")
	l.linkAt("sub-fay", "")
	l.ids["sub-fay"] = l.idOf("sub-fay") // the account she had, not the person the sync made
	for _, c := range []*client{ana, bo, eve} {
		l.fill(c)
	}
	l.share(ana, bo)
	local, host := l.app.atLocalhost(t, withOIDC(k.Provider, false)), agentHost(t)
	for who, c := range map[string]*client{"sub-ana": ana, "sub-bo": bo, "sub-eve": eve, "admin": admin} {
		l.agents[who] = connectAgent(t, c.at(local), host, "read", "write").Access
		local.agent(t, l.agents[who])
	}
	k.SetUser(kipitid.User{Subject: "sub-eve", Name: "Eve", Banned: true})
	k.SignOutEverywhere("sub-bo")
	l.pull()
	return l
}

func day(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }

// fill is what c keeps in their own space: entries, one in yen, a budget, a recurring entry due tomorrow, one that ran
// and one paused, a payment method and an import.
func (l *leaving) fill(c *client) {
	t := l.t
	t.Helper()
	food := byName(t, mustCategories(t, c), "expense", "Food")
	var card struct{ ID string }
	want(t, "method", c.do("POST", "/api/payment-methods", map[string]string{"name": "Card"}, &card), http.StatusCreated)
	want(t, "ramen", c.do("POST", c.mine("/entries"), map[string]any{"kind": "expense", "date": "2026-11-04", "amount": 1500, "currency": "JPY",
		"rate": "0.006", "categoryId": food, "note": "Ramen", "methodId": card.ID}, nil), http.StatusCreated)
	want(t, "budget", c.do("PUT", c.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": 30000}, nil), http.StatusNoContent)
	want(t, "import", c.do("POST", c.mine("/imports"), map[string]any{"headerKey": "Date;Label", "mapping": map[string]int{"date": 0},
		"rows": []map[string]any{{"date": "2026-11-02", "kind": "expense", "amount": 350, "note": "Bakery", "categoryId": food}}}, nil), http.StatusOK)
	for note, from := range map[string]string{"Phone": day(1), "Gym": day(-10), "Paper": day(1)} {
		var r struct{ ID string }
		want(t, note, c.do("POST", c.mine("/recurring"), map[string]any{"kind": "expense", "date": from, "amount": 1999, "currency": "EUR",
			"categoryId": food, "note": note, "every": 1, "unit": "week"}, &r), http.StatusCreated)
		if note == "Paper" {
			want(t, "pause", c.do("PATCH", c.mine("/recurring/")+r.ID, map[string]bool{"paused": true}, nil), http.StatusOK)
		}
	}
	want(t, "run", c.do("POST", c.mine("/recurring/run"), nil, nil), http.StatusOK)
}

// share is the flat: a pot, expenses shared by weights and by a rule, a transfer, a budget, a recurring entry and a
// share link.
func (l *leaving) share(ana, bo *client) {
	t := l.t
	t.Helper()
	var g groupJSON
	want(t, "the flat", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR", "weight": 3,
		"members": []map[string]any{{"userId": l.ids["sub-bo"], "weight": 2}, {"userId": l.ids["sub-cy"], "role": "viewer"},
			{"userId": l.ids["sub-eve"]}, {"name": "Sam"}}}, &g), http.StatusCreated)
	l.flat = "/api/spaces/" + g.ID
	food := byName(t, spaceCategories(t, ana, l.flat), "expense", "Food")
	anas, bos := g.Members[0].ID, g.Members[1].ID
	var rule, link struct{ ID, Token string }
	want(t, "rule", ana.do("POST", l.flat+"/rules", map[string]any{"name": "First 20 alone", "brackets": []map[string]int{{"upTo": 2000, "bp": 10000}, {"bp": 5000}}}, &rule),
		http.StatusCreated)
	for what, in := range map[string]map[string]any{
		"put in":   {"kind": "put_in", "amount": 50000, "memberId": anas},
		"from pot": {"kind": "spent", "amount": 9001, "categoryId": food, "note": "Groceries"},
		"bo pays":  {"kind": "spent", "amount": 6400, "categoryId": food, "note": "Dinner", "memberId": bos, "for": []string{anas}, "ruleId": rule.ID},
		"transfer": {"kind": "transfer", "amount": 1000, "memberId": bos, "toMemberId": anas},
	} {
		in["date"] = "2026-11-15"
		want(t, what, bo.do("POST", l.flat+"/ledger", in, nil), http.StatusCreated)
	}
	want(t, "budget", ana.do("PUT", l.flat+"/budgets", map[string]any{"categoryId": "", "monthLimit": 100000}, nil), http.StatusNoContent)
	want(t, "recurring", bo.do("POST", l.flat+"/recurring", map[string]any{"kind": "expense", "date": day(1), "amount": 3000, "currency": "EUR",
		"categoryId": food, "note": "Internet", "every": 1, "unit": "month", "memberId": bos, "for": []string{anas, bos}}, nil), http.StatusCreated)
	want(t, "share link", ana.do("POST", l.flat+"/links", map[string]int{"days": 30}, &link), http.StatusCreated)
	l.link = link.Token
}

// avatarIDs are the members' ids at kipitid, which go when the app leaves it.
var avatarIDs = regexp.MustCompile(`,"avatarId":"[^"]*"`)

// reads is all c is shown of their money, and of the flat, but for avatarIDs.
func (l *leaving) reads(c *client) map[string]string {
	l.t.Helper()
	paths := []string{"/api/spaces", "/api/payment-methods", l.flat, l.flat + "/ledger", l.flat + "/ledger?month=2026-11", l.flat + "/categories",
		l.flat + "/budgets", l.flat + "/recurring", l.flat + "/rules", l.flat + "/links", l.flat + "/overview?month=2026-11"}
	for _, p := range []string{"/entries", "/recurring", "/budgets", "/categories", "/overview?month=2026-11", "/export.csv"} {
		paths = append(paths, c.mine(p))
	}
	out := map[string]string{}
	for _, p := range paths {
		r := c.do("GET", p, nil, nil)
		if r.status != http.StatusOK && r.code() != "forbidden_role" {
			l.t.Fatalf("%s: %d %s", p, r.status, r)
		}
		out[p] = strings.Replace(avatarIDs.ReplaceAllString(r.String(), ""), `"linked":true`, `"linked":false`, 1)
	}
	return out
}

func same(t *testing.T, who string, before, after map[string]string) {
	t.Helper()
	for p, was := range before {
		if after[p] != was {
			t.Errorf("%s reads %s\n%s\nwas\n%s", who, p, after[p], was)
		}
	}
}

// shared is what the flat's link shows on app.
func (l *leaving) shared(app *testApp) string {
	l.t.Helper()
	r := app.client(l.t).do("GET", "/api/shared/"+l.link+"?month=2026-11", nil, nil)
	want(l.t, "the share link", r, http.StatusOK)
	return r.String()
}

// leave is the command, run beside the app on its own connection, with kipitid's address in the settings.
func (l *leaving) leave(email, issuer string) (string, error) {
	l.t.Helper()
	st, err := sqlite.Open(l.t.Context(), l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var out bytes.Buffer
	err = leaveKipitid(l.t.Context(), config.Config{AppURL: appURL, OIDCIssuer: issuer}, st, email, &out, slog.New(slog.DiscardHandler))
	return out.String(), err
}

func (l *leaving) exec(query string) {
	l.t.Helper()
	db, err := sql.Open("sqlite", l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(l.t.Context(), query); err != nil {
		l.t.Fatal(err)
	}
}

// choose opens link (or what the command printed) and sets the password, with an email for someone who has none.
func choose(t *testing.T, app *testApp, link, email string) *client {
	t.Helper()
	_, fragment, _ := strings.Cut(link, "/reset-password#")
	fragment, _, _ = strings.Cut(fragment, "\n")
	q, err := url.ParseQuery(fragment)
	if err != nil || q.Get("token") == "" || (q.Get("email") != "") != (email != "") {
		t.Fatalf("the link in %q: %v", link, err)
	}
	c := app.client(t)
	want(t, "choose a password", c.do("POST", "/api/auth/password/reset", map[string]string{"token": q.Get("token"), "password": password, "email": email}, nil),
		http.StatusOK)
	return c
}
