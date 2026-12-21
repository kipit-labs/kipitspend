package http

import (
	"bytes"
	"fmt"
	"html"
	"io/fs"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/kipit-labs/kipitid/accounts"
)

// langCookie holds the language picked on this device, by the home page's links or the app (web/src/i18n).
const langCookie = "lang"

// languages are the home page's, English the fallback.
var languages = []string{"en", "fr"}

// homePages are the prerendered home page (web/scripts/prerender.mjs) by language, with and without the links to
// sign up; empty when the web app isn't built.
func homePages(static fs.FS, appURL string) map[string][]byte {
	pages := map[string][]byte{}
	for _, lang := range languages {
		for _, open := range []bool{false, true} {
			key := homeKey(lang, open)
			if page, err := fs.ReadFile(static, "home."+key+".html"); err == nil {
				pages[key] = bytes.ReplaceAll(page, []byte("{{APP_URL}}"), []byte(html.EscapeString(strings.TrimRight(appURL, "/"))))
			}
		}
	}
	return pages
}

func homeKey(lang string, open bool) string {
	if open {
		return lang + ".open"
	}
	return lang
}

// Home serves / : the home page in static to the signed out, app to everyone else. The app also shows what a signed-out
// visit is in the middle of: the first setup, a sign-in's second step, or why a sign-in at the provider failed.
// /?lang=fr picks the language.
func (a *API) Home(static fs.FS, app http.Handler) http.Handler {
	pages := homePages(static, a.cfg.AppURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if lang := q.Get("lang"); slices.Contains(languages, lang) {
			http.SetCookie(w, &http.Cookie{Name: langCookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 3600,
				Secure: a.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Vary", "Cookie, Accept-Language")
		ctx := accounts.WithClient(r.Context(), accounts.Client{UserAgent: r.UserAgent(), IP: remoteIP(r)})
		st, err := a.accounts.State(ctx, a.acc.SessionToken(r))
		if err != nil {
			a.log.Error("home page: the sign-in state", "err", err)
		}
		page := pages[homeKey(visitorLanguage(r), st.RegistrationOpen)]
		if err != nil || page == nil || st.User != nil || st.SetupRequired || q.Has("external_error") || a.secondStep(r) {
			app.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
}

// secondStep is whether the browser's sign-in waits for its second factor.
func (a *API) secondStep(r *http.Request) bool {
	name := "kipitspend_mfa" // accountshttp's cookie, __Host- over HTTPS
	if a.cfg.CookieSecure {
		name = "__Host-" + name
	}
	c, err := r.Cookie(name)
	return err == nil && len(a.accounts.PendingMethods(r.Context(), c.Value)) > 0
}

// remoteIP is the client's address, as RealIP leaves it: with a port or without.
func remoteIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// visitorLanguage is the language picked on this device, else the first of ours the browser lists, else English.
func visitorLanguage(r *http.Request) string {
	if c, err := r.Cookie(langCookie); err == nil && slices.Contains(languages, c.Value) {
		return c.Value
	}
	// Browsers list languages by preference, so the q-values are not needed.
	for tag := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		base, _, _ := strings.Cut(tag, "-")
		if base = strings.ToLower(base); slices.Contains(languages, base) {
			return base
		}
	}
	return languages[0]
}

// Robots is /robots.txt.
func (a *API) Robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintf(w, "User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", strings.TrimRight(a.cfg.AppURL, "/"))
}

// Sitemap is /sitemap.xml: the home page, all there is to find.
func (a *API) Sitemap(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
</urlset>
`, html.EscapeString(strings.TrimRight(a.cfg.AppURL, "/")))
}
