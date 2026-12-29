package main

// AI agents: connecting one by signing in, and what its tools read and add. The MCP SDK's own client calls them.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
)

const (
	localURL      = "http://localhost"
	agentRedirect = "http://localhost:7/callback"
	agentVerifier = "a-verifier-of-at-least-forty-three-characters-0123"
)

// agentHost serves the document an agent describes itself with, on this machine: only an app at localhost fetches it.
func agentHost(t *testing.T) (clientID string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "http://" + r.Host + "/client.json", "client_name": "Test agent",
			"redirect_uris": []string{"http://localhost/callback"}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/client.json"
}

// atLocalhost serves a's database at localhost, with set too.
func (a *testApp) atLocalhost(t *testing.T, set func(*config.Config)) *testApp {
	return a.restarted(t, func(c *config.Config) { set(c); c.AppURL = localURL })
}

// at is c, with its session, on another server of the same database.
func (c *client) at(app *testApp) *client {
	moved := app.client(c.t)
	moved.http.Jar = c.http.Jar
	if c.base == appURL {
		moved.base = appURL
	}
	return moved
}

type agentTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string
}

// connectAgent has c let an agent in with scopes, and is the tokens the agent gets.
func connectAgent(t *testing.T, c *client, clientID string, scopes ...string) agentTokens {
	t.Helper()
	sum := sha256.Sum256([]byte(agentVerifier))
	ask := map[string]string{"response_type": "code", "client_id": clientID, "redirect_uri": agentRedirect, "state": "st", "scope": "read write",
		"resource": localURL + "/mcp", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256"}
	var consent struct {
		Name   string
		Scopes []string
	}
	want(t, "consent", c.do("POST", "/api/me/agents/consent", ask, &consent), http.StatusOK)
	if consent.Name != "Test agent" || !slices.Equal(consent.Scopes, []string{"read", "write"}) {
		t.Fatalf("consent %+v", consent)
	}
	var to struct{ Redirect string }
	want(t, "allow", c.do("POST", "/api/me/agents", map[string]any{"request": ask, "scopes": scopes}, &to), http.StatusOK)
	back, err := url.Parse(to.Redirect)
	if err != nil || !strings.HasPrefix(to.Redirect, agentRedirect+"?") || back.Query().Get("state") != "st" || back.Query().Get("iss") != localURL {
		t.Fatalf("back to the agent at %q", to.Redirect)
	}
	return trade(t, c.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {back.Query().Get("code")},
		"redirect_uri": {agentRedirect}, "code_verifier": {agentVerifier}, "resource": {localURL + "/mcp"}}, c.http)
}

// trade gets tokens for a code or a refresh token.
func trade(t *testing.T, base string, form url.Values, by *http.Client) agentTokens {
	t.Helper()
	res, err := by.PostForm(base+"/api/auth/agents/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out agentTokens
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("tokens: %d %v", res.StatusCode, err)
	}
	return out
}

// bearer sends an agent's token with every request.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func dial(app *testApp, token string) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: app.url + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true}, nil)
}

// mcpClient is an agent talking to the app's tools with its token.
type mcpClient struct {
	t *testing.T
	s *mcp.ClientSession
}

func (a *testApp) agent(t *testing.T, token string) mcpClient {
	t.Helper()
	s, err := dial(a, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return mcpClient{t, s}
}

func (c mcpClient) tools() []string {
	c.t.Helper()
	res, err := c.s.ListTools(c.t.Context(), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func (c mcpClient) result(tool string, in map[string]any) *mcp.CallToolResult {
	c.t.Helper()
	res, err := c.s.CallTool(c.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		c.t.Fatalf("%s: %v", tool, err)
	}
	return res
}

// call calls a tool and decodes what it answers.
func (c mcpClient) call(tool string, in map[string]any, out any) {
	c.t.Helper()
	res := c.result(tool, in)
	if res.IsError {
		c.t.Fatalf("%s: %s", tool, said(res))
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatalf("%s: %v: %s", tool, err, raw)
	}
}

// refused checks that a tool refuses, saying part.
func (c mcpClient) refused(tool string, in map[string]any, part string) {
	c.t.Helper()
	if res := c.result(tool, in); !res.IsError || !strings.Contains(said(res), part) {
		c.t.Errorf("%s %v: error %v, %q; want %q", tool, in, res.IsError, said(res), part)
	}
}

func said(res *mcp.CallToolResult) string {
	var out strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			out.WriteString(t.Text)
		}
	}
	return out.String()
}

type toolSpace struct {
	ID, Kind, Currency, Role string
	Categories               []category
	PaymentMethods           []struct{ ID, Name string }
	Members                  []struct {
		ID, Name string
		You      bool
	}
	Rules []struct{ ID, Name string }
}

type toolEntry struct{ ID, Date, Amount, Currency, HomeAmount, Category, Note, MethodID, MemberID string }

// Ana connects an agent: it reads her money and adds to it. Another account's agent reaches none of it, and once
// disconnected Ana's reaches nothing.
func TestJourneyAgent(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	bo := first.join(t, adm, "bo@kipitspend.test", "Bo")
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitspend.test", "Ana").at(app)
	agent := agentHost(t)

	if _, err := dial(app, "guess"); err == nil {
		t.Fatal("a made-up token connects")
	}
	tokens := connectAgent(t, ana, agent, "read", "write")
	tokens = trade(t, app.url, url.Values{"grant_type": {"refresh_token"}, "client_id": {agent}, "refresh_token": {tokens.Refresh}}, http.DefaultClient)
	c := app.agent(t, tokens.Access)

	want(t, "method", ana.do("POST", "/api/payment-methods", map[string]string{"name": "Card"}, nil), http.StatusCreated)
	var spaces struct{ Spaces []toolSpace }
	c.call("list_spaces", nil, &spaces)
	if len(spaces.Spaces) != 1 || spaces.Spaces[0].Kind != "personal" || spaces.Spaces[0].Currency != "EUR" {
		t.Fatalf("spaces %+v", spaces)
	}
	var mine toolSpace
	c.call("get_space", nil, &mine)
	food := byName(t, mine.Categories, "expense", "Food")
	if len(mine.PaymentMethods) != 1 || len(mine.Members) != 0 {
		t.Fatalf("personal space %+v", mine)
	}

	var e toolEntry
	lunch := map[string]any{"kind": "expense", "date": "2026-11-03", "amount": "12.30", "categoryId": food, "note": "Lunch", "methodId": mine.PaymentMethods[0].ID}
	c.call("add_entry", lunch, &e)
	if e.Amount != "12.30" || e.Currency != "EUR" || e.Category != "Food" || e.MethodID == "" {
		t.Fatalf("added %+v", e)
	}
	c.call("add_entry", map[string]any{"kind": "expense", "date": "2026-11-04", "amount": "1500", "currency": "JPY", "rate": "0.006", "categoryId": food, "note": "Ramen"}, &e)
	if e.Amount != "1500" || e.HomeAmount != "9.00" {
		t.Fatalf("added in yen %+v", e)
	}
	// What the agent added is in the app.
	var page struct{ Entries []struct{ Amount int64 } }
	want(t, "in the app", ana.do("GET", ana.mine("/entries?q=lunch"), nil, &page), http.StatusOK)
	if len(page.Entries) != 1 || page.Entries[0].Amount != 1230 {
		t.Fatalf("in the app %+v", page)
	}
	want(t, "budget", ana.do("PUT", ana.mine("/budgets"), map[string]any{"categoryId": food, "monthLimit": 30000}, nil), http.StatusNoContent)

	var found struct {
		Entries               []toolEntry
		Income, Expense, Next string
	}
	c.call("search_entries", map[string]any{"month": "2026-11", "kind": "expense"}, &found)
	if len(found.Entries) != 2 || found.Entries[0].Note != "Ramen" || found.Expense != "21.30" || found.Income != "0.00" {
		t.Fatalf("found %+v", found)
	}
	// Agents aren't told of receipts: what is read on one finds its entry for Ana, not for them.
	file := ana.mine("/entries/") + e.ID + "/receipt"
	var r domain.Receipt
	want(t, "a receipt", ana.do("PUT", file, pngFile(t, 4), &r), http.StatusOK)
	want(t, "its text", ana.do("PUT", file+"/text", map[string]string{"id": r.ID, "text": "Card 4242"}, nil), http.StatusNoContent)
	want(t, "ana's search", ana.do("GET", ana.mine("/entries?q=4242"), nil, &page), http.StatusOK)
	c.call("search_entries", map[string]any{"query": "4242"}, &found)
	if len(page.Entries) != 1 || len(found.Entries) != 0 {
		t.Fatalf("by a receipt's text: ana %+v, her agent %+v", page, found)
	}
	var month struct {
		Currency            string
		Months              []struct{ Month, Expense string }
		ByCategory, Budgets []struct{ Category, Amount string }
	}
	c.call("month_overview", map[string]any{"month": "2026-11"}, &month)
	if len(month.Months) != 6 || month.Months[5].Expense != "21.30" || fmt.Sprint(month.ByCategory, month.Budgets) != "[{Food 21.30}] [{Food 300.00}]" {
		t.Fatalf("month %+v", month)
	}

	var year struct {
		ComparedTo string
		Total      struct{ Expense, BeforeExpense string }
		Months     []struct{ Month, Expense string }
		ByCategory []struct{ Category, Kind, Amount, Before string }
	}
	c.call("year_overview", map[string]any{"year": "2026"}, &year)
	if len(year.Months) != 12 || year.Months[10].Expense != "21.30" || year.Total.Expense != "21.30" || year.Total.BeforeExpense != "0.00" ||
		fmt.Sprint(year.ByCategory) != "[{Food expense 21.30 0.00}]" {
		t.Fatalf("year %+v", year)
	}

	for part, change := range map[string]map[string]any{
		"at most 2 decimals for EUR": {"amount": "12.305"},
		"invalid amount \"0\"":       {"amount": "0"},
		"unknown currency":           {"currency": "XXX"},
		"needs a rate":               {"currency": "USD"},
		"check categoryId":           {"categoryId": "nope"},
		"check date":                 {"date": "yesterday"},
	} {
		in := map[string]any{}
		for k, v := range lunch {
			in[k] = v
		}
		for k, v := range change {
			in[k] = v
		}
		c.refused("add_entry", in, part)
	}

	bos := app.agent(t, connectAgent(t, bo.at(app), agent, "read").Access)
	if got := bos.tools(); slices.ContainsFunc(got, func(n string) bool { return strings.HasPrefix(n, "add") }) || len(got) != 7 {
		t.Errorf("granted to read, tools = %v", got)
	}
	for _, tool := range []string{"get_space", "month_overview", "year_overview", "search_entries", "get_balances"} {
		bos.refused(tool, map[string]any{"space": mine.ID}, "no such space")
	}

	var agents []struct{ ID, Name string }
	want(t, "agents", ana.do("GET", "/api/me/agents", nil, &agents), http.StatusOK)
	if len(agents) != 1 || agents[0].Name != "Test agent" {
		t.Fatalf("agents %+v", agents)
	}
	want(t, "bo disconnects it", bo.at(app).do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "disconnect", ana.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNoContent)
	if _, err := dial(app, tokens.Access); err == nil {
		t.Error("disconnected, it still connects")
	}
}

// In a shared space the agent has its person's role: an editor's adds with who paid and the shares, a viewer's only
// reads.
func TestJourneyAgentSharedSpace(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	ana, bo := first.join(t, adm, "ana@kipitspend.test", "Ana"), first.join(t, adm, "bo@kipitspend.test", "Bo")
	var flat struct{ ID string }
	want(t, "a shared space", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR",
		"members": []map[string]any{{"userId": userID(t, bo), "role": "viewer"}}}, &flat), http.StatusCreated)
	want(t, "a rule", ana.do("POST", "/api/spaces/"+flat.ID+"/rules", map[string]any{"name": "Bo pays it all",
		"brackets": []map[string]int{{"upTo": 0, "bp": 10000}}}, nil), http.StatusCreated)
	app := first.atLocalhost(t, func(*config.Config) {})
	agent := agentHost(t)
	c := app.agent(t, connectAgent(t, ana.at(app), agent, "read", "write").Access)

	var sp toolSpace
	c.call("get_space", map[string]any{"space": flat.ID}, &sp)
	if len(sp.Members) != 2 || !sp.Members[0].You || sp.Members[1].You || sp.Role != "owner" || len(sp.Rules) != 1 {
		t.Fatalf("space %+v", sp)
	}
	anas, bos := sp.Members[0].ID, sp.Members[1].ID
	var e struct {
		ID, Amount string
		Shares     []struct{ MemberID, Amount string }
	}
	spent := map[string]any{"space": flat.ID, "kind": "spent", "date": "2026-11-03", "amount": "10.05", "memberId": anas,
		"categoryId": byName(t, sp.Categories, "expense", "Food"), "note": "Dinner"}
	c.call("add_shared_entry", spent, &e)
	if len(e.Shares) != 2 || e.Shares[0].Amount != "5.03" || e.Shares[1].Amount != "5.02" {
		t.Fatalf("spent %+v", e)
	}
	var b struct {
		Spent, Left string
		Balances    []struct{ Member, Balance string }
		Settle      []struct{ From, To, Amount string }
	}
	c.call("get_balances", map[string]any{"space": flat.ID, "month": "2026-11"}, &b)
	if fmt.Sprint(b) != "{10.05 0.00 [{Ana 5.02} {Bo -5.02}] [{Bo Ana 5.02}]}" {
		t.Fatalf("balances %+v", b)
	}
	c.call("add_shared_entry", map[string]any{"space": flat.ID, "kind": "transfer", "date": "2026-11-04", "amount": "5.02", "memberId": bos, "toMemberId": anas}, &e)
	c.call("get_balances", map[string]any{"space": flat.ID}, &b)
	if len(b.Settle) != 0 {
		t.Fatalf("settled %+v", b)
	}
	var found struct{ Entries []toolEntry }
	c.call("search_entries", map[string]any{"space": flat.ID}, &found)
	if len(found.Entries) != 1 || found.Entries[0].MemberID != anas {
		t.Fatalf("found %+v", found)
	}
	c.refused("get_balances", map[string]any{"space": userID(t, ana)}, "personal")
	c.refused("add_shared_entry", map[string]any{"space": flat.ID, "kind": "spent", "date": "2026-11-03", "amount": "1.234", "memberId": anas}, "at most 2 decimals")

	viewer := app.agent(t, connectAgent(t, bo.at(app), agent, "read", "write").Access)
	viewer.refused("add_shared_entry", spent, "your role in this space")
	viewer.call("get_balances", map[string]any{"space": flat.ID}, &b)
}

// Whatever ends a person's sessions ends their agents: a new password here, a sign-out everywhere or a ban at kipitid.
func TestJourneyAgentEndsWithSessions(t *testing.T) {
	agent := agentHost(t)
	ends := func(t *testing.T, app *testApp, c *client, what string, end func()) {
		t.Helper()
		token := connectAgent(t, c, agent, "read").Access
		app.agent(t, token)
		end()
		if _, err := dial(app, token); err == nil {
			t.Errorf("after %s, the agent still connects", what)
		}
	}

	first := newTestApp(t)
	adm := first.setUp(t)
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitspend.test", "Ana").at(app)
	ends(t, app, ana, "a new password", func() {
		want(t, "password", ana.do("PUT", "/api/me/password", map[string]string{"currentPassword": password, "password": "another good password"}, nil), http.StatusNoContent)
	})

	k := clienttest.NewKipitid(t, "kipitspend", oidcSecret)
	set := withOIDC(k.Provider, false)
	w := connectTo(t, k, newTestAppWith(t, set))
	cy := w.signIn("sub-cy", "Cy")
	local := w.app.atLocalhost(t, set)
	pull := func() {
		if err := local.sync(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ends(t, local, cy.at(local), "a sign-out everywhere", func() { k.SignOutEverywhere("sub-cy"); pull() })
	cy = w.signInFrom(&clienttest.User{Subject: "sub-cy"})
	ends(t, local, cy.at(local), "a ban", func() { k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Banned: true}); pull() })
}
