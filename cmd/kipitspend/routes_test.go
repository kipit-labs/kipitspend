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
	"GET /api/health":                          public,
	"GET /api/auth/oidc/start":                 public,
	"GET /api/auth/oidc/callback":              public,
	"POST /api/kipitid/poke":                   public,
	"GET /api/overview":                        member,
	"GET /api/entries":                         member,
	"POST /api/entries":                        member,
	"PUT /api/entries/{id}":                    member,
	"DELETE /api/entries/{id}":                 member,
	"GET /api/rates/last":                      member,
	"GET /api/categories":                      member,
	"POST /api/categories":                     member,
	"PATCH /api/categories/{id}":               member,
	"PUT /api/categories/order":                member,
	"GET /api/budgets":                         member,
	"PUT /api/budgets":                         member,
	"GET /api/recurring":                       member,
	"POST /api/recurring":                      member,
	"PUT /api/recurring/{id}":                  member,
	"PATCH /api/recurring/{id}":                member,
	"DELETE /api/recurring/{id}":               member,
	"POST /api/recurring/run":                  member,
	"POST /api/imports/check":                  member,
	"POST /api/imports":                        member,
	"GET /api/imports/mappings/{key}":          member,
	"GET /api/export.csv":                      member,
	"GET /api/payment-methods":                 member,
	"POST /api/payment-methods":                member,
	"PATCH /api/payment-methods/{id}":          member,
	"GET /api/people":                          member,
	"GET /api/groups":                          member,
	"POST /api/groups":                         member,
	"GET /api/groups/{id}":                     member,
	"PATCH /api/groups/{id}":                   member,
	"DELETE /api/groups/{id}":                  member,
	"POST /api/groups/{id}/leave":              member,
	"GET /api/groups/{id}/categories":          member,
	"POST /api/groups/{id}/members":            member,
	"PATCH /api/groups/{id}/members/{member}":  member,
	"DELETE /api/groups/{id}/members/{member}": member,
	"GET /api/groups/{id}/entries":             member,
	"POST /api/groups/{id}/entries":            member,
	"PUT /api/groups/{id}/entries/{entry}":     member,
	"DELETE /api/groups/{id}/entries/{entry}":  member,
	"POST /api/groups/{id}/settle":             member,
	"GET /api/groups/{id}/rules":               member,
	"POST /api/groups/{id}/rules":              member,
	"PUT /api/groups/{id}/rules/{rule}":        member,
	"DELETE /api/groups/{id}/rules/{rule}":     member,
	"GET /api/groups/{id}/links":               member,
	"POST /api/groups/{id}/links":              member,
	"DELETE /api/groups/{id}/links/{link}":     member,
	"GET /api/shared/{token}":                  public,
	"GET /api/groups/{id}/mine":                member,
	"PUT /api/groups/{id}/mine":                member,
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{sid}", "01JDZ0000000000000000000ZX", "{group}", "admin",
		"{user}", "01JDZ0000000000000000000ZY", "{code}", "NOSUCHCODE").Replace(pattern)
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
