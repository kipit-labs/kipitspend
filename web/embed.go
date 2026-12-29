// Package web embeds the built React SPA (web/dist) into the binary.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Dist is the built web app; it may hold only a stub index.html (make ui-stub).
func Dist() fs.FS {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}

// Handler serves static assets and falls back to index.html for SPA routes.
func Handler() http.Handler {
	return handler(Dist())
}

func handler(dist fs.FS) http.Handler {
	files := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(p, "home.") && strings.HasSuffix(p, ".html") { // the home page's files: it is served at /
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		}
		if p != "" {
			if _, err := fs.Stat(dist, p); err == nil {
				if strings.HasPrefix(p, "assets/") { // Vite hashes these filenames
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else { // sw.js, the manifest, icons: same names across releases, so checked each time
					w.Header().Set("Cache-Control", "no-cache")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		if _, err := fs.Stat(dist, p+".gz"); err == nil && strings.HasPrefix(p, "assets/") {
			// The reader of receipts' engine and models, kept gzipped alone (scripts/compress.mjs): every browser that runs
			// them takes gzip.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", "application/octet-stream")
			if strings.HasSuffix(p, ".wasm") {
				w.Header().Set("Content-Type", "application/wasm")
			}
			http.ServeFileFS(w, r, dist, p+".gz")
			return
		}
		if strings.HasPrefix(p, "assets/") { // another release's file: index.html under its name would be cached for good
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasPrefix(p, "s/") { // a group's share link: the token in the URL is the credential
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}
