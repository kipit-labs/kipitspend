package main

// Leaving kipitid: kipitspend keeps its people, their money and their shared spaces, runs without kipitid, and knows
// everyone again when it connects to it later.

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/smtp/smtptest"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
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

func (l *leaving) idOf(subject string) string {
	l.t.Helper()
	u, err := l.bySubject(subject)
	if err != nil {
		l.t.Fatal(err)
	}
	return u.ID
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

// reads is all c is shown of their money, and of the flat.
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
		out[p] = r.String()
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

// A leave refused or interrupted changes nothing, in any table.
func TestJourneyLeaveKipitidAllOrNothing(t *testing.T) {
	l := newLeaving(t)
	before := tables(t, l.path)
	for what, c := range map[string][2]string{
		"no one's email":            {"nobody@kipitspend.test", l.k.URL},
		"not an email":              {"sub-ana", l.k.URL},
		"someone banned at kipitid": {"sub-eve@kipitspend.test", l.k.URL},
		"another kipitid's address": {"sub-ana@kipitspend.test", "https://id.example.com"},
		"no address":                {"sub-ana@kipitspend.test", ""},
	} {
		if out, err := l.leave(c[0], c[1]); err == nil || out != "" {
			t.Errorf("%s: left, %q", what, out)
		}
	}
	if ts := differ(before, tables(t, l.path)); len(ts) != 0 {
		t.Errorf("a refused leave changed %v", ts)
	}
	// Its last write fails, all the others done.
	l.exec(`CREATE TRIGGER stop BEFORE UPDATE OF issuer ON identities BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
	if out, err := l.leave("sub-ana@kipitspend.test", l.k.URL); err == nil || !strings.Contains(err.Error(), "stopped") || out != "" {
		t.Errorf("interrupted: %q, %v", out, err)
	}
	if ts := differ(before, tables(t, l.path)); len(ts) != 0 {
		t.Errorf("a leave that failed changed %v", ts)
	}
	l.pull() // still connected
}

func TestJourneyLeaveKipitid(t *testing.T) {
	l := newLeaving(t)
	ana, bo := l.asAdmin("sub-ana"), l.signInFrom(&clienttest.User{Subject: "sub-bo"})
	reads, shared := map[string]map[string]string{"sub-ana": l.reads(ana), "sub-bo": l.reads(bo)}, l.shared(l.app)
	before := tables(t, l.path)
	out, err := l.leave("sub-ana@kipitspend.test", l.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	after := tables(t, l.path)
	l.checkRows(before, after)

	// A server still running brings no one back, and signs no one in at kipitid.
	l.k.SetUser(kipitid.User{Subject: "sub-new", Name: "New"})
	if err := l.app.sync(context.Background()); err == nil || !strings.Contains(err.Error(), accounts.ErrLeftKipitid.Error()) {
		t.Errorf("synced after leaving: %v", err)
	}
	l.k.SignIn(&clienttest.User{Subject: "sub-bo", Email: "sub-bo@kipitspend.test"})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "signed in at the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if ts := differ(after, tables(t, l.path)); len(ts) > 1 || len(ts) == 1 && ts[0] != "audit_events" {
		t.Errorf("a server still running changed %v", ts)
	}

	app := l.app.restarted(t, func(*config.Config) {})
	if got := l.shared(app); got != shared {
		t.Errorf("the share link shows\n%s\nwas\n%s", got, shared)
	}
	// Agents end with the sessions, as at any sign-out everywhere; the app's own admin keeps theirs.
	local := l.app.atLocalhost(t, func(*config.Config) {})
	for who, token := range l.agents {
		if _, err := dial(local, token); (err == nil) != (who == "admin") {
			t.Errorf("%s's agent after leaving: %v", who, err)
		}
	}
	code := l.withoutKipitid(app, out, reads)
	l.recurringRuns()
	l.back(code)
}

// checkRows compares every table: the same, row for row, but for how people sign in.
func (l *leaving) checkRows(before, after map[string][]string) {
	t := l.t
	t.Helper()
	if ts := differ(before, after); !slices.Equal(ts, []string{"agent_tokens", "agents", "audit_events", "identities", "password_resets", "sessions",
		"settings", "user_groups", "users"}) {
		t.Errorf("leaving changed %v", ts)
	}
	for _, name := range money {
		if len(after[name]) == 0 {
			t.Errorf("no %s to keep", name)
		}
	}
	if got := edited(after["identities"], " issuer=left:", " issuer="); !slices.Equal(got, before["identities"]) {
		t.Errorf("identities = %v\nwere %v", got, before["identities"])
	}
	const ban = `banned_at=\S.*? ban_reason=|kipitid_banned=\d`
	if got, was := edited(after["users"], ban, ""), edited(before["users"], ban, ""); !slices.Equal(got, was) {
		t.Errorf("users = %v\nwere %v", got, was)
	}
	if n := len(after["audit_events"]) - len(before["audit_events"]); n != 2 {
		t.Errorf("%d events in the audit log, want the leave and the link", n)
	}
	// The app's own admin alone is still signed in, and has an agent.
	for _, name := range []string{"sessions", "agents"} {
		if rs := after[name]; len(rs) != 1 || !slices.Contains(before[name], rs[0]) {
			t.Errorf("%s = %v", name, rs)
		}
	}
}

// withoutKipitid lets the admin, then members, back in to the accounts they had, with what they had. It returns a
// recovery code of Ana's.
func (l *leaving) withoutKipitid(app *testApp, out string, reads map[string]map[string]string) string {
	t := l.t
	ana := choose(t, app, out, "")
	if u := me(t, ana); u.ID != l.ids["sub-ana"] || !u.admin() {
		t.Fatalf("ana is %+v", u)
	}
	same(t, "ana", reads["sub-ana"], l.reads(ana))
	code := secondFactor(t, ana)
	var people []struct {
		ID, Name, Email string
		Pending         bool
		BannedAt        *time.Time
		Groups          []string
	}
	want(t, "members", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
	var pending []string
	for _, p := range people {
		if p.Pending {
			pending = append(pending, p.Name)
		}
		if (p.BannedAt != nil) != (p.Name == "Eve") || slices.Contains(p.Groups, "admin") != (p.Name == "Ana" || p.Name == "Admin") {
			t.Errorf("%+v", p)
		}
	}
	slices.Sort(pending)
	if len(people) != 8 || !slices.Equal(pending, []string{"Bo", "Cy", "Di", "Eve", "Fay", "Oz"}) {
		t.Fatalf("%d people, pending %v", len(people), pending)
	}
	passwordLink := func(subject string) string {
		t.Helper()
		var made struct{ Link string }
		want(t, "password link", ana.do("POST", "/api/admin/users/"+l.ids[subject]+"/password-link", map[string]string{}, &made), http.StatusOK)
		return made.Link
	}
	bo := choose(t, app, passwordLink("sub-bo"), "")
	if u := me(t, bo); u.ID != l.ids["sub-bo"] {
		t.Errorf("bo is %+v", u)
	}
	same(t, "bo", reads["sub-bo"], l.reads(bo))
	want(t, "bo's profile, his own now", bo.do("PATCH", "/api/me", map[string]any{"name": "Bobby"}, nil), http.StatusOK)
	// Cy never signed in, and reads the flat as she would have.
	cy := choose(t, app, passwordLink("sub-cy"), "sub-cy@kipitspend.test")
	if u := me(t, cy); u.ID != l.ids["sub-cy"] || u.Email != "sub-cy@kipitspend.test" {
		t.Errorf("cy is %+v", u)
	}
	want(t, "cy reads the flat", cy.do("GET", l.flat+"/ledger", nil, nil), http.StatusOK)
	want(t, "cy adds to it", cy.do("POST", l.flat+"/ledger", map[string]any{"kind": "put_in", "date": "2026-11-15", "amount": 1}, nil),
		http.StatusForbidden, "forbidden_role")

	eve := "/api/admin/users/" + l.ids["sub-eve"]
	want(t, "a link for someone banned", ana.do("POST", eve+"/password-link", map[string]string{}, nil), http.StatusConflict, "banned_user")
	want(t, "lift eve's ban", ana.do("DELETE", eve+"/ban", nil, nil), http.StatusNoContent)
	want(t, "eve, back in the flat", choose(t, app, passwordLink("sub-eve"), "").do("GET", l.flat, nil, nil), http.StatusOK)

	// Run again with kipitid out of the settings, the command gives a new link.
	t.Setenv("KIPITSPEND_DATA_DIR", filepath.Dir(l.path))
	t.Setenv("KIPITSPEND_APP_URL", appURL)
	if err := leaveCmd([]string{"sub-ana@kipitspend.test"}); err != nil {
		t.Errorf("run again: %v", err)
	}
	want(t, "ana, still in", ana.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	return code
}

// recurringRuns has the hourly job run once the recurring entries are due: everyone's, back in or not, are made, once,
// the paused ones aside.
func (l *leaving) recurringRuns() {
	t := l.t
	t.Helper()
	before := len(tables(t, l.path)["entries"])
	l.exec("UPDATE recurring SET next_date = '" + day(0) + "'")
	st, clock := l.app.st, domain.SystemClock{}
	rs := recurring.NewService(st, entries.NewService(st, st, st, st, clock), groups.NewService(groups.Repos{Groups: st, Entries: st, Links: st}, clock), clock)
	for _, due := range []int{7, 0} { // two each of Ana, Bo and Eve, and the flat's
		if made, err := rs.Run(t.Context(), ""); err != nil || made != due {
			t.Errorf("made %d, %v, want %d", made, err, due)
		}
	}
	if n := len(tables(t, l.path)["entries"]) - before; n != 7 {
		t.Errorf("%d entries more, want 7", n)
	}
}

// back connects kipitspend to the kipitid it left: the same people, each once, with the same money.
func (l *leaving) back(code string) {
	t := l.t
	was := tables(t, l.path)
	l.world = connectTo(t, l.k, l.app.restarted(t, withOIDC(l.k.Provider, false)))
	l.pull()
	for _, subject := range []string{"sub-oz", "sub-fay"} {
		if u := me(t, l.signInFrom(&clienttest.User{Subject: subject})); u.ID != l.ids[subject] || u.admin() {
			t.Errorf("%s is %+v", subject, u)
		}
	}
	ana := l.linkAt("sub-ana", code)
	if u := me(t, ana); u.ID != l.ids["sub-ana"] || !u.admin() {
		t.Errorf("ana is %+v", u)
	}
	// Bo hasn't linked yet: kipitid's Bo is beside his account, and Ana adds that one to a trip.
	beside := l.idOf("sub-bo")
	if beside == l.ids["sub-bo"] {
		t.Fatal("bo is linked already")
	}
	var trip groupJSON
	want(t, "a trip", ana.do("POST", "/api/spaces", map[string]any{"name": "Trip", "kind": "trip", "currency": "EUR",
		"members": []map[string]any{{"userId": beside}}}, &trip), http.StatusCreated)
	bo := l.linkAt("sub-bo", "")
	want(t, "bo, in the trip", bo.do("GET", "/api/spaces/"+trip.ID, nil, nil), http.StatusOK)
	l.linkAt("sub-cy", "")
	for subject, id := range l.ids {
		if subject != "sub-eve" && l.idOf(subject) != id { // Eve has a password here, and kipitid's ban
			t.Errorf("%s is %s, was %s", subject, l.idOf(subject), id)
		}
	}
	if u, _ := l.bySubject("sub-bo"); u.Name != "Bo" {
		t.Errorf("bo's profile isn't kipitid's again: %+v", u)
	}
	now := tables(t, l.path)
	// kipitspend's own admin, the seven, New, who came to kipitid since, and kipitid's Eve until hers is linked.
	if us := now["users"]; len(us) != 10 {
		t.Errorf("%d people: %v", len(us), us)
	}
	for _, name := range money {
		for _, r := range was[name] {
			if !slices.Contains(now[name], r) {
				t.Errorf("coming back lost of %s: %s", name, r)
			}
		}
	}
	if len(now["entries"]) != len(was["entries"]) {
		t.Errorf("%d entries, were %d", len(now["entries"]), len(was["entries"]))
	}
}

// A sign-in from kipitid waiting for its second factor when kipitspend leaves lets no one in after: Gil, linked without
// the link step (which removes it), still has his.
func TestJourneyLeaveKipitidMidSignIn(t *testing.T) {
	alone := newTestApp(t)
	gil := alone.join(t, alone.setUp(t), "sub-gil@kipitspend.test", "Gil")
	code := secondFactor(t, gil)
	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	if _, err := alone.st.LinkOwedIdentity(t.Context(), accounts.ExternalIdentity{UserID: userID(t, gil), Issuer: k.URL, Subject: "sub-gil"}); err != nil {
		t.Fatal(err)
	}
	k.SetUser(kipitid.User{Subject: "sub-gil", Name: "Gil"})
	l := &leaving{path: alone.path, world: connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))}
	l.signIn("sub-ana", "Ana")
	l.pull()
	k.SignIn(&clienttest.User{Subject: "sub-gil", Email: "sub-gil@kipitspend.test", Name: "Gil", Groups: []string{"kipitspend:admin"}})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	var state struct{ MFA []string }
	want(t, "state", b.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if len(state.MFA) == 0 {
		t.Fatal("gil isn't asked for his second factor")
	}
	if _, err := l.leave("sub-ana@kipitspend.test", k.URL); err != nil {
		t.Fatal(err)
	}
	if r := b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil); r.status < 400 {
		t.Errorf("the second factor, after leaving: %d %s", r.status, r)
	}
	want(t, "signed in from the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if u, err := l.app.st.GetUserByEmail(t.Context(), "sub-gil@kipitspend.test"); err != nil || u.IsAdmin() {
		t.Errorf("gil = %+v, %v", u, err)
	}
}

// Whoever signs in at kipitid gets no password link, recovery link or admin right here; a ban and a sign-out here stay.
func TestJourneyKipitidMembersActions(t *testing.T) {
	k, srv := clienttest.NewKipitid(t, "kipitspend", oidcSecret), smtptest.NewServer(t)
	w := connectTo(t, k, newTestAppWith(t, func(c *config.Config) {
		withOIDC(k.Provider, false)(c)
		// Recovery links go by email only.
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitspend <spend@kipitspend.test>"
	}))
	k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana"})
	ana := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitspend:admin"}, AMR: []string{"pwd", "mfa"}})
	bo := w.signIn("sub-bo", "Bo")
	path := "/api/admin/users/" + userID(t, bo)
	want(t, "password link", ana.do("POST", path+"/password-link", map[string]string{}, nil), http.StatusForbidden, "at_provider")
	want(t, "recovery link", ana.do("POST", path+"/recovery-link", map[string]string{}, nil), http.StatusForbidden, "at_provider")
	want(t, "make admin", ana.do("PUT", path+"/groups/admin", nil, nil), http.StatusForbidden, "at_provider")
	want(t, "ban", ana.do("PUT", path+"/ban", map[string]string{"reason": "spam"}, nil), http.StatusNoContent)
	want(t, "bo, banned here", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
}

// The command says how it's used, and makes no database where there is none.
func TestLeaveCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KIPITSPEND_DATA_DIR", dir)
	for _, args := range [][]string{nil, {"--help"}, {"a@b.c", "d@e.f"}, {"a@b.c"}} {
		if err := leaveCmd(args); err == nil {
			t.Errorf("%v: done", args)
		}
	}
	if fs, _ := filepath.Glob(dir + "/*"); len(fs) != 0 {
		t.Errorf("made %v", fs)
	}
}
