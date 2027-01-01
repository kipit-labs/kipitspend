package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
)

type access int

const (
	public access = iota
	member        // any signed-in user
	admin
	// agent is MCP, for an agent's token alone, or a route for another app's pass: a session is no way in.
	agent
	// A route of a space: any member of it may call it, and in a shared space, with this role at least.
	viewer
	editor
	owner
	// personal is a route of a personal space only: a shared space refuses it, whatever the role.
	personal
)

// routeAccess is every API route and who may call it: kipitspend's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path := split(route)
		switch {
		case route == accounts.MCPPath:
			m[route] = agent
		case accountshttp.Public(route):
			m[route] = public
		case strings.HasPrefix(path, "/api/admin/"):
			m[route] = admin
		default:
			m[route] = member
		}
	}
	for route, who := range ownRoutes {
		m[route] = who
	}
	return m
}()

// accountsRoutes are the accounts module's routes as kipitspend mounts them connected to a provider: no outside
// providers, its home provider's link step.
func accountsRoutes() []string {
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{}, Agents: http.NotFoundHandler(),
		UpdateMe: func(context.Context, domain.User, func(any) error) (domain.User, error) { return domain.User{}, nil }}.Routes()
}

type noHome struct{}

func (noHome) Pending(*http.Request) (accounts.Identity, bool) { return accounts.Identity{}, false }
func (noHome) Claim(*http.Request) (accounts.Identity, func(bool), bool) {
	return accounts.Identity{}, nil, false
}
func (noHome) Drop(http.ResponseWriter, *http.Request) {}

func (noHome) SignOutURL(context.Context, string) (string, error) { return "", nil }

// ownRoutes are kipitspend's own API routes and who may call them.
var ownRoutes = map[string]access{
	"GET /api/health":                                                public,
	"GET /api/spaces":                                                member,
	"GET /api/auth/oidc/start":                                       public,
	"GET /api/auth/oidc/callback":                                    public,
	"POST /api/kipitid/poke":                                         public,
	"GET /api/spaces/{space}/overview":                               viewer,
	"GET /api/spaces/{space}/year":                                   viewer,
	"GET /api/spaces/{space}/entries":                                viewer,
	"POST /api/spaces/{space}/entries":                               personal,
	"PUT /api/spaces/{space}/entries/{id}":                           personal,
	"DELETE /api/spaces/{space}/entries/{id}":                        personal,
	"GET /api/spaces/{space}/entries/{id}/receipts/{photo}":          viewer,
	"POST /api/spaces/{space}/entries/{id}/receipts":                 editor,
	"DELETE /api/spaces/{space}/entries/{id}/receipts/{photo}":       editor,
	"GET /api/spaces/{space}/entries/{id}/receipts/{photo}/text":     viewer,
	"PUT /api/spaces/{space}/entries/{id}/receipts/{photo}/text":     editor,
	"PUT /api/spaces/{space}/entries/{id}/receipts/{photo}/articles": editor,
	"GET /api/rates":                                                 member,
	"GET /api/rates/last":                                            member,
	"GET /api/spaces/{space}/categories":                             viewer,
	"POST /api/spaces/{space}/categories":                            editor,
	"PATCH /api/spaces/{space}/categories/{id}":                      editor,
	"PUT /api/spaces/{space}/categories/order":                       editor,
	"GET /api/spaces/{space}/category-rules":                         viewer,
	"POST /api/spaces/{space}/category-rules":                        editor,
	"PUT /api/spaces/{space}/category-rules/order":                   editor,
	"DELETE /api/spaces/{space}/category-rules/{id}":                 editor,
	"GET /api/spaces/{space}/category-rules/past":                    editor,
	"POST /api/spaces/{space}/category-rules/past":                   editor,
	"GET /api/spaces/{space}/budgets":                                viewer,
	"PUT /api/spaces/{space}/budgets":                                editor,
	"GET /api/spaces/{space}/recurring":                              viewer,
	"POST /api/spaces/{space}/recurring":                             editor,
	"PUT /api/spaces/{space}/recurring/{id}":                         editor,
	"PATCH /api/spaces/{space}/recurring/{id}":                       editor,
	"DELETE /api/spaces/{space}/recurring/{id}":                      editor,
	"POST /api/spaces/{space}/recurring/run":                         viewer,
	"POST /api/spaces/{space}/imports/check":                         personal,
	"POST /api/spaces/{space}/imports":                               personal,
	"GET /api/imports/mappings/{key}":                                member,
	"GET /api/spaces/{space}/export.csv":                             viewer,
	"GET /api/payment-methods":                                       member,
	"POST /api/payment-methods":                                      member,
	"PATCH /api/payment-methods/{id}":                                member,
	"GET /api/people":                                                member,
	"GET /api/social/people/{id}/picture":                            member,
	"GET /api/social/people/{id}":                                    member,
	"GET /api/social/connections":                                    member,
	"PUT /api/social/friends/{id}":                                   member,
	"DELETE /api/social/friends/{id}":                                member,
	"GET /api/social/blocks":                                         member,
	"PUT /api/social/blocks/{id}":                                    member,
	"DELETE /api/social/blocks/{id}":                                 member,
	"POST /api/spaces":                                               member,
	"GET /api/spaces/{space}":                                        viewer,
	"PATCH /api/spaces/{space}":                                      owner,
	"DELETE /api/spaces/{space}":                                     owner,
	"POST /api/spaces/{space}/leave":                                 viewer,
	"POST /api/spaces/{space}/start":                                 editor,
	"POST /api/spaces/{space}/connect":                               owner,
	"POST /api/spaces/{space}/members":                               owner,
	"PATCH /api/spaces/{space}/members/{member}":                     owner,
	"DELETE /api/spaces/{space}/members/{member}":                    owner,
	"GET /api/spaces/{space}/ledger":                                 viewer,
	"POST /api/spaces/{space}/ledger":                                editor,
	"PUT /api/spaces/{space}/ledger/{entry}":                         editor,
	"DELETE /api/spaces/{space}/ledger/{entry}":                      editor,
	"POST /api/spaces/{space}/settle":                                editor,
	"GET /api/spaces/{space}/rules":                                  viewer,
	"POST /api/spaces/{space}/rules":                                 owner,
	"PUT /api/spaces/{space}/rules/{rule}":                           owner,
	"DELETE /api/spaces/{space}/rules/{rule}":                        owner,
	"GET /api/spaces/{space}/links":                                  owner,
	"POST /api/spaces/{space}/links":                                 owner,
	"DELETE /api/spaces/{space}/links/{link}":                        owner,
	"GET /api/shared/{token}":                                        public,
	"GET /api/world/v1/app":                                          public,
	"GET /api/world/v1/spaces/{kipitid}/money":                       agent,
	"POST /api/world/v1/spaces/{kipitid}/expenses":                   agent,
}

// The social module's routes are all listed, so one it adds can't go unchecked.
func TestSocialRoutesListed(t *testing.T) {
	for _, route := range socialhttp.Routes {
		if _, ok := ownRoutes[route]; !ok {
			t.Errorf("ownRoutes lacks %s", route)
		}
	}
}

// split is a route's method and path; MCP's has none, being any.
func split(route string) (method, path string) {
	if method, path, ok := strings.Cut(route, " "); ok {
		return method, path
	}
	return http.MethodPost, route
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{photo}", "01JDZ0000000000000000000ZW", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{space}", "01JDZ0000000000000000000ZW", "{code}", "NOSUCHCODE", "{kipitid}", "nope").Replace(pattern)
}

// Signed out, only public routes answer; members are refused admin routes. Connected to kipitid and
// sending email, so their routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		withOIDC(clienttest.NewKipitid(t, "kipitspend", oidcSecret).Provider, false)(c)
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "spend@kipitspend.test"
	})
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitspend.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern := split(route)
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who != public) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"; signedOut != (who == agent) {
				t.Errorf("member signed out: %d %s", r.status, r)
			}
		})
	}
}

// A mutation from another site is refused before it reaches any route, even
// with a valid session; reads and the app itself are served with the
// security headers.
func TestCrossSiteAndHeaders(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	req, _ := http.NewRequest("POST", app.url+"/api/admin/invites", strings.NewReader(`{"email":"x@kipitspend.test"}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := adm.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site invite: %d", res.StatusCode)
	}
	var pending []any
	adm.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("cross-site invite created: %v", pending)
	}

	want(t, "unknown endpoint", adm.do("GET", "/api/nope", nil, nil), http.StatusNotFound, "not_found")
	for _, p := range []string{"/", "/activity", "/api/health"} {
		r := adm.do("GET", p, nil, nil)
		if r.status >= 300 || r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %v", p, r.status, r.header)
		}
	}
}

// A space's money is its members' alone: every route of a space answers 404 to someone else, an admin too, and to
// a space that isn't one.
func TestSpaceRoutesRefuseOthers(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	var shared struct{ ID string }
	want(t, "a shared space", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR"}, &shared),
		http.StatusCreated)
	for route := range routeAccess {
		method, pattern := split(route)
		if !strings.Contains(pattern, "{space}") {
			continue
		}
		t.Run(route, func(t *testing.T) {
			for _, theirs := range []string{strings.TrimPrefix(ana.mine(""), "/api/spaces/"), shared.ID} {
				p := strings.Replace(pattern, "{space}", theirs, 1)
				want(t, "admin", adm.do(method, path(p), "{}", nil), http.StatusNotFound, "not_found")
			}
			want(t, "not a space", ana.do(method, path(strings.Replace(pattern, "{space}", "nope", 1)), "{}", nil), http.StatusNotFound, "not_found")
		})
	}
}

// In a shared space, each route asks its role first: a viewer reads, an editor writes the money, an owner runs the
// space; a personal space's own routes are refused there to everyone.
func TestSpaceRoutesByRole(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana := app.join(t, adm, "ana@kipitspend.test", "Ana")
	bo := app.join(t, adm, "bo@kipitspend.test", "Bo")
	cy := app.join(t, adm, "cy@kipitspend.test", "Cy")
	var shared struct{ ID string }
	want(t, "a shared space", ana.do("POST", "/api/spaces", map[string]any{"name": "Flat", "kind": "flat", "currency": "EUR",
		"members": []map[string]any{{"userId": userID(t, bo), "role": "viewer"}, {"userId": userID(t, cy), "role": "editor"}}}, &shared),
		http.StatusCreated)
	for route, who := range routeAccess {
		method, pattern := split(route)
		// Leaving works for every role: the journeys leave, here it would end the membership the other checks use.
		if !strings.Contains(pattern, "{space}") || strings.HasSuffix(pattern, "/leave") {
			continue
		}
		p := path(strings.Replace(pattern, "{space}", shared.ID, 1))
		t.Run(route, func(t *testing.T) {
			for _, c := range []struct {
				name    string
				as      *client
				refused bool
			}{{"viewer", bo, who == editor || who == owner}, {"editor", cy, who == owner}} {
				r := c.as.do(method, p, "{}", nil)
				switch {
				case who == personal:
					want(t, c.name, r, http.StatusConflict, "shared_space_entry")
				case c.refused:
					want(t, c.name, r, http.StatusForbidden, "forbidden_role")
				case r.code() == "forbidden_role" || r.code() == "shared_space_entry":
					t.Errorf("%s: %d %s", c.name, r.status, r)
				}
			}
		})
	}
}

// userID is the signed-in person's account id.
func userID(t *testing.T, c *client) string {
	t.Helper()
	var st struct{ User struct{ ID string } }
	want(t, "state", c.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	return st.User.ID
}
