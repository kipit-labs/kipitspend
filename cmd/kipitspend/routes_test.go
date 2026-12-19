package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/smtp/smtptest"
)

type access int

const (
	public access = iota
	member        // any signed-in user
	admin
)

// routeAccess is every API route and who may call it: kipitspend's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path, _ := strings.Cut(route, " ")
		switch {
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
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{},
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
	"GET /api/health":                             public,
	"GET /api/spaces":                             member,
	"GET /api/auth/oidc/start":                    public,
	"GET /api/auth/oidc/callback":                 public,
	"POST /api/kipitid/poke":                      public,
	"GET /api/spaces/{space}/overview":            member,
	"GET /api/spaces/{space}/entries":             member,
	"POST /api/spaces/{space}/entries":            member,
	"PUT /api/spaces/{space}/entries/{id}":        member,
	"DELETE /api/spaces/{space}/entries/{id}":     member,
	"GET /api/rates/last":                         member,
	"GET /api/spaces/{space}/categories":          member,
	"POST /api/spaces/{space}/categories":         member,
	"PATCH /api/spaces/{space}/categories/{id}":   member,
	"PUT /api/spaces/{space}/categories/order":    member,
	"GET /api/spaces/{space}/budgets":             member,
	"PUT /api/spaces/{space}/budgets":             member,
	"GET /api/spaces/{space}/recurring":           member,
	"POST /api/spaces/{space}/recurring":          member,
	"PUT /api/spaces/{space}/recurring/{id}":      member,
	"PATCH /api/spaces/{space}/recurring/{id}":    member,
	"DELETE /api/spaces/{space}/recurring/{id}":   member,
	"POST /api/spaces/{space}/recurring/run":      member,
	"POST /api/spaces/{space}/imports/check":      member,
	"POST /api/spaces/{space}/imports":            member,
	"GET /api/imports/mappings/{key}":             member,
	"GET /api/spaces/{space}/export.csv":          member,
	"GET /api/payment-methods":                    member,
	"POST /api/payment-methods":                   member,
	"PATCH /api/payment-methods/{id}":             member,
	"GET /api/people":                             member,
	"POST /api/spaces":                            member,
	"GET /api/spaces/{space}":                     member,
	"PATCH /api/spaces/{space}":                   member,
	"DELETE /api/spaces/{space}":                  member,
	"POST /api/spaces/{space}/leave":              member,
	"POST /api/spaces/{space}/members":            member,
	"PATCH /api/spaces/{space}/members/{member}":  member,
	"DELETE /api/spaces/{space}/members/{member}": member,
	"GET /api/spaces/{space}/ledger":              member,
	"POST /api/spaces/{space}/ledger":             member,
	"PUT /api/spaces/{space}/ledger/{entry}":      member,
	"DELETE /api/spaces/{space}/ledger/{entry}":   member,
	"POST /api/spaces/{space}/settle":             member,
	"GET /api/spaces/{space}/rules":               member,
	"POST /api/spaces/{space}/rules":              member,
	"PUT /api/spaces/{space}/rules/{rule}":        member,
	"DELETE /api/spaces/{space}/rules/{rule}":     member,
	"GET /api/spaces/{space}/links":               member,
	"POST /api/spaces/{space}/links":              member,
	"DELETE /api/spaces/{space}/links/{link}":     member,
	"GET /api/shared/{token}":                     public,
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{space}", "01JDZ0000000000000000000ZW", "{code}", "NOSUCHCODE").Replace(pattern)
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
		method, pattern, _ := strings.Cut(route, " ")
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who == member || who == admin) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if who != public && r.status == http.StatusUnauthorized {
				t.Errorf("member signed out: %s", r)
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
		method, pattern, _ := strings.Cut(route, " ")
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
