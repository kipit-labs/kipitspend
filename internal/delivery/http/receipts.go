package http

import (
	"io"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/receipts"
)

// mountReceipts serves the photos of the entries' receipts, a personal space's or a shared one's. Under /api, which
// the service worker never caches.
func (a *API) mountReceipts(mux *http.ServeMux, rs *receipts.Service) {
	const (
		path  = "/api/spaces/{space}/entries/{id}/receipts"
		photo = path + "/{photo}"
	)
	mux.HandleFunc("POST "+path, a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(receipts.UploadTime)) // not every writer has one
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxPictureBytes+1<<17)
		// A refusal is answered before the photo is read: the rest is, or the browser sees a cut connection instead.
		defer func() { _, _ = io.Copy(io.Discard, r.Body) }()
		rec, err := rs.Add(r.Context(), ac, r.PathValue("id"), r.URL.Query().Get("key"), r.Body)
		a.reply(w, http.StatusCreated, rec, err)
	}))
	mux.HandleFunc("GET "+photo, a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		rec, f, err := rs.Open(r.Context(), ac, r.PathValue("id"), r.PathValue("photo"))
		if err != nil {
			a.fail(w, err)
			return
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", rec.Type)
		// Kept by the browser, but asked for each time: gone from the entry, or its reader from the space, it shows no more.
		h.Set("Cache-Control", "private, no-cache")
		h.Set("ETag", `"`+rec.ID+`"`)
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, "", time.Time{}, f)
	}))
	mux.HandleFunc("GET "+photo+"/text", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		text, err := rs.Text(r.Context(), ac, r.PathValue("id"), r.PathValue("photo"))
		a.reply(w, http.StatusOK, text, err)
	}))
	mux.HandleFunc("PUT "+photo+"/text", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct{ Text string }
		if a.decodeMax(w, r, &in, 8*domain.MaxReceiptText) {
			a.reply(w, http.StatusNoContent, nil, rs.SetText(r.Context(), ac, r.PathValue("id"), r.PathValue("photo"), in.Text))
		}
	}))
	mux.HandleFunc("PUT "+photo+"/articles", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct{ Articles []domain.Article }
		if a.decodeMax(w, r, &in, 1<<18) {
			a.reply(w, http.StatusNoContent, nil, rs.SetArticles(r.Context(), ac, r.PathValue("id"), r.PathValue("photo"), in.Articles))
		}
	}))
	mux.HandleFunc("DELETE "+photo, a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, rs.Delete(r.Context(), ac, r.PathValue("id"), r.PathValue("photo")))
	}))
}
