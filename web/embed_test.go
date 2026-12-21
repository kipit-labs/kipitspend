package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The app's routes get index.html; a file of another release under /assets is missing, not the app.
func TestHandler(t *testing.T) {
	for path, want := range map[string]int{"/": http.StatusOK, "/c/some/channel": http.StatusOK, "/assets/index-gone.js": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}

// A share link's page keeps its token out of other sites' logs and out of search engines.
func TestSharePage(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/SOMETOKEN", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Referrer-Policy") != "no-referrer" || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/groups", nil))
	if rec.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("the app itself: %v", rec.Header())
	}
}

// The home page's files are only served at /, where the server picks one.
func TestHomeFilesRedirect(t *testing.T) {
	for _, path := range []string{"/home.html", "/home.fr.html", "/home.en.open.html"} {
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/" {
			t.Errorf("%s: %d to %q", path, rec.Code, rec.Header().Get("Location"))
		}
	}
}
