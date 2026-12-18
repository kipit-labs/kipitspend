package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
)

func (a *API) mountRecurring(mux *http.ServeMux, rs *recurring.Service) {
	mux.HandleFunc("GET /api/recurring", func(w http.ResponseWriter, r *http.Request) {
		list, err := rs.List(r.Context(), a.me(r).ID)
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/recurring", func(w http.ResponseWriter, r *http.Request) {
		var in recurring.Input
		if a.decode(w, r, &in) {
			t, err := rs.Create(r.Context(), a.me(r), in)
			a.reply(w, http.StatusCreated, t, err)
		}
	})
	mux.HandleFunc("PUT /api/recurring/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in recurring.Input
		if a.decode(w, r, &in) {
			t, err := rs.Replace(r.Context(), a.me(r), r.PathValue("id"), in)
			a.reply(w, http.StatusOK, t, err)
		}
	})
	mux.HandleFunc("PATCH /api/recurring/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Paused bool `json:"paused"`
		}
		if a.decode(w, r, &p) {
			t, err := rs.Pause(r.Context(), a.me(r), r.PathValue("id"), p.Paused)
			a.reply(w, http.StatusOK, t, err)
		}
	})
	mux.HandleFunc("DELETE /api/recurring/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, rs.Delete(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	// The app opening: the signed-in person's entries due by today, made now.
	mux.HandleFunc("POST /api/recurring/run", func(w http.ResponseWriter, r *http.Request) {
		made, err := rs.Run(r.Context(), a.me(r).ID)
		if err != nil {
			// A template that can't make its entries doesn't stop the others: told in the log.
			a.log.Warn("recurring run", "err", err)
		}
		writeJSON(w, http.StatusOK, map[string]int{"made": made})
	})
}

// nonNil is list, or an empty one: JSON [] rather than null.
func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
