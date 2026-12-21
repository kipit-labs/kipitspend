package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kipit-labs/kipitspend/internal/config"
)

var homeFiles = fstest.MapFS{
	"home.en.html":      {Data: []byte(`home en <link rel="canonical" href="{{APP_URL}}/">`)},
	"home.fr.html":      {Data: []byte("home fr")},
	"home.en.open.html": {Data: []byte("home en, sign up")},
	"home.fr.open.html": {Data: []byte("home fr, sign up")},
}

// visit GETs / with header lines ("Cookie: a=b"), the app being a page saying "app".
func visit(a *API, static fstest.MapFS, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for _, h := range headers {
		name, value, _ := strings.Cut(h, ": ")
		r.Header.Add(name, value)
	}
	w := httptest.NewRecorder()
	a.Home(static, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("app")) })).ServeHTTP(w, r)
	return w
}

// Signed out, / is the home page, a session that ended included; signed in, or in the middle of signing in, the app.
func TestHome(t *testing.T) {
	a := newAPIWith(t, func(c *config.Config) { c.AppURL = "http://example.com/" })
	if got := visit(a, homeFiles, "/").Body.String(); got != "app" {
		t.Errorf("before the first account: %q, want the app's setup page", got)
	}
	ana := member(t, a, "ana@example.com", "Ana")
	gone := member(t, a, "bo@example.com", "Bo")
	if w := do(a, http.MethodPost, "/api/auth/logout", "", gone, ""); w.Code != http.StatusNoContent {
		t.Fatalf("sign out: %d %s", w.Code, w.Body)
	}
	for name, c := range map[string]struct{ path, cookie, want string }{
		"signed out":                {"/", "", "home en"},
		"never a session":           {"/", sessionCookie + "=nonsense", "home en"},
		"signed out since":          {"/", sessionCookie + "=" + gone, "home en"},
		"an unknown second step":    {"/", "kipitspend_mfa=nonsense", "home en"},
		"an unknown language":       {"/?lang=xx", "", "home en"},
		"signed in":                 {"/", sessionCookie + "=" + ana, "app"},
		"a failed provider sign-in": {"/?external_error=oidc_expired", "", "app"},
	} {
		w := visit(a, homeFiles, c.path, "Cookie: "+c.cookie)
		if got := w.Body.String(); w.Code != http.StatusOK || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %d %q, want %q", name, w.Code, got, c.want)
		}
		if got := w.Header().Get("Vary"); got != "Cookie, Accept-Language" {
			t.Errorf("%s: Vary %q", name, got)
		}
	}
	w := visit(a, homeFiles, "/")
	if got := w.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q", got)
	}
	if !strings.Contains(w.Body.String(), `href="http://example.com/"`) {
		t.Errorf("APP_URL not filled in: %s", w.Body)
	}
	if got := visit(a, fstest.MapFS{}, "/").Body.String(); got != "app" {
		t.Errorf("without a built home page: %q, want the app", got)
	}
}

// Someone past the password, asked for their second factor, finds that step at /, as a sign-in at the provider leaves them.
func TestHomeSecondStep(t *testing.T) {
	for _, secure := range []bool{false, true} {
		a := newAPIWith(t, func(c *config.Config) { c.CookieSecure = secure })
		cookie := secondStepCookie(t, a)
		if got := visit(a, homeFiles, "/", "Cookie: "+cookie).Body.String(); got != "app" {
			t.Errorf("secure %v: %q, want the app", secure, got)
		}
	}
}

// secondStepCookie sets an account up with a second factor, signs it in with its password, and returns the cookie of the
// sign-in waiting for its second step.
func secondStepCookie(t *testing.T, a *API) string {
	t.Helper()
	w := do(a, http.MethodPost, "/api/auth/setup",
		`{"setupToken":"setup","email":"ana@example.com","name":"Ana","password":"correct horse battery"}`, "", "")
	if w.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	v, _ := apis.Load(a)
	st := v.(wired).st
	u, err := st.GetUserByEmail(context.Background(), "ana@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetTOTP(context.Background(), u.ID, "sealed", []string{"a recovery code's hash"}); err != nil {
		t.Fatal(err)
	}
	w = do(a, http.MethodPost, "/api/auth/login", `{"email":"ana@example.com","password":"correct horse battery"}`, "", "")
	for _, c := range w.Result().Cookies() {
		if strings.HasSuffix(c.Name, "kipitspend_mfa") {
			return c.Name + "=" + c.Value
		}
	}
	t.Fatalf("no second step: %d %s", w.Code, w.Body)
	return ""
}

// The links to sign up show only while anyone may: the same state the sign-up form goes by.
func TestHomeRegistration(t *testing.T) {
	a := newAPIWith(t, func(c *config.Config) { c.RegistrationEnabled = true })
	member(t, a, "ana@example.com", "Ana")
	if got := visit(a, homeFiles, "/", "Accept-Language: fr").Body.String(); got != "home fr, sign up" {
		t.Errorf("open: %q", got)
	}
	a = newAPIWith(t, func(c *config.Config) { c.RegistrationEnabled, c.LocalLoginOff = true, true })
	if got := visit(a, homeFiles, "/").Body.String(); !strings.HasPrefix(got, "home en <") {
		t.Errorf("the provider the only way in: %q", got)
	}
}

func TestHomeLanguage(t *testing.T) {
	a := newAPI(t)
	member(t, a, "ana@example.com", "Ana")
	for _, c := range []struct{ cookie, accept, want string }{
		{"", "", "home en"},
		{"", "fr-FR,fr;q=0.9,en;q=0.8", "home fr"},
		{"", "de-DE, FR;q=0.5", "home fr"},
		{"", "de-DE,en;q=0.5", "home en"},
		{"lang=en", "fr-FR", "home en"},
		{"lang=fr", "en-US", "home fr"},
		{"lang=xx", "fr", "home fr"},
	} {
		if got := visit(a, homeFiles, "/", "Cookie: "+c.cookie, "Accept-Language: "+c.accept).Body.String(); !strings.HasPrefix(got, c.want) {
			t.Errorf("cookie %q, Accept-Language %q: %q, want %q", c.cookie, c.accept, got, c.want)
		}
	}
	w := visit(a, homeFiles, "/?lang=fr")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || !strings.HasPrefix(w.Header().Get("Set-Cookie"), "lang=fr; Path=/; Max-Age=") {
		t.Errorf("picking French: %d %v", w.Code, w.Header())
	}
}

// Opening / refreshes the session with the client's address, as an API request does.
func TestRemoteIP(t *testing.T) {
	for _, c := range []struct{ addr, want string }{{"192.0.2.7:1234", "192.0.2.7"}, {"2001:db8::1", "2001:db8::1"}} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.addr
		if got := remoteIP(r); got != c.want {
			t.Errorf("%s: %q, want %q", c.addr, got, c.want)
		}
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	a := newAPIWith(t, func(c *config.Config) { c.AppURL = "http://example.com/" })
	w := httptest.NewRecorder()
	a.Robots(w, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if !strings.Contains(w.Body.String(), "Sitemap: http://example.com/sitemap.xml\n") {
		t.Errorf("robots: %s", w.Body)
	}
	w = httptest.NewRecorder()
	a.Sitemap(w, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if !strings.Contains(w.Body.String(), "<loc>http://example.com/</loc>") {
		t.Errorf("sitemap: %s", w.Body)
	}
}

// The state can't be read (the database is closed): the app, which says so, not a page with the wrong links.
func TestHomeStateError(t *testing.T) {
	a := newAPI(t)
	v, _ := apis.Load(a)
	if err := v.(wired).st.Close(); err != nil {
		t.Fatal(err)
	}
	if got := visit(a, homeFiles, "/").Body.String(); got != "app" {
		t.Errorf("%q, want the app", got)
	}
}
