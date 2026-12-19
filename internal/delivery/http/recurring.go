package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
)

func (a *API) mountRecurring(mux *http.ServeMux, rs *recurring.Service) {
	mux.HandleFunc("GET /api/spaces/{space}/recurring", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		list, err := rs.List(r.Context(), ac)
		a.reply(w, http.StatusOK, nonNil(list), err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/recurring", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in recurring.Input
		if a.decode(w, r, &in) {
			t, err := rs.Create(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, t, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/recurring/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in recurring.Input
		if a.decode(w, r, &in) {
			t, err := rs.Replace(r.Context(), ac, r.PathValue("id"), in)
			a.reply(w, http.StatusOK, t, err)
		}
	}))
	mux.HandleFunc("PATCH /api/spaces/{space}/recurring/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var p struct {
			Paused bool `json:"paused"`
		}
		if a.decode(w, r, &p) {
			t, err := rs.Pause(r.Context(), ac, r.PathValue("id"), p.Paused)
			a.reply(w, http.StatusOK, t, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/recurring/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, rs.Delete(r.Context(), ac, r.PathValue("id")))
	}))
	// The app opening on a space: its entries due by today, made now.
	mux.HandleFunc("POST /api/spaces/{space}/recurring/run", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		made, err := rs.Run(r.Context(), ac.Space.ID)
		if err != nil {
			// A template that can't make its entries doesn't stop the others: told in the log.
			a.log.Warn("recurring run", "err", err)
		}
		writeJSON(w, http.StatusOK, map[string]int{"made": made})
	}))
}

// nonNil is list, or an empty one: JSON [] rather than null.
func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
