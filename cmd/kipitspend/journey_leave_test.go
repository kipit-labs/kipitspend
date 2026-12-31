package main

// Leaving kipitid: kipitspend keeps its people, their money and their shared spaces, runs without kipitid, and knows
// everyone again when it connects to it later.

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
)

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
		"settings", "spaces", "user_groups", "users"}) {
		t.Errorf("leaving changed %v", ts)
	}
	for _, name := range money {
		if len(after[name]) == 0 {
			t.Errorf("no %s to keep", name)
		}
	}
	// kipitid's spaces are kipitspend's own.
	if got, was := edited(after["spaces"], `kipitid_space=\S*`, ""), edited(before["spaces"], `kipitid_space=\S*`, ""); !slices.Equal(got, was) {
		t.Errorf("spaces = %v\nwere %v", got, was)
	}
	if got := edited(after["identities"], " issuer=left:", " issuer="); !slices.Equal(got, before["identities"]) {
		t.Errorf("identities = %v\nwere %v", got, before["identities"])
	}
	const kipitids = `banned_at=\S.*? ban_reason=|kipitid_banned=\d|avatar_id=\S*`
	if got, was := edited(after["users"], kipitids, ""), edited(before["users"], kipitids, ""); !slices.Equal(got, was) {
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
	// Nobody can make friends here anymore: everyone but Eve, banned, can be added to a space.
	if got := names(listed(t, ana)); !slices.Equal(got, []string{"Admin", "Ana", "Bo", "Cy", "Di", "Fay", "Oz"}) {
		t.Errorf("ana can add %v", got)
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
	rs := recurring.NewService(st, entries.NewService(st, st, st, st, clock), groups.NewService(groups.Repos{Groups: st, Entries: st, Links: st}, clock, false), clock)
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

// The leave writes to the audit log, which deletes the events older than the server is set to keep: no others.
func TestLeaveKeepsTheAuditLog(t *testing.T) {
	for keep, kept := range map[time.Duration]bool{accounts.KeepAudit: true, accounts.DefaultAuditRetention: false} {
		w := connected(t)
		w.signIn("sub-ana", "Ana")
		w.pull()
		old := accounts.AuditEvent{At: time.Now().AddDate(-2, 0, 0), Kind: accounts.AuditSignIn, Email: "old@kipitspend.test"}
		if err := w.app.st.Record(t.Context(), old); err != nil {
			t.Fatal(err)
		}
		cfg := config.Config{AppURL: appURL, OIDCIssuer: w.k.URL, AuditRetention: keep}
		if err := leaveKipitid(t.Context(), cfg, w.app.st, "sub-ana@kipitspend.test", io.Discard, quiet); err != nil {
			t.Fatal(err)
		}
		got, err := w.app.st.ListAudit(t.Context(), accounts.AuditFilter{Email: old.Email}, "", 10)
		if err != nil || (len(got) == 1) != kept {
			t.Errorf("keeping %v: %+v, %v", keep, got, err)
		}
	}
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
