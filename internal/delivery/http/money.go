package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/spaces"
)

// me is the signed-in user; every money route is behind Protect.
func (a *API) me(r *http.Request) domain.User {
	u, _, _ := a.acc.User(r)
	return u
}

// reply answers v with status, or err; a nil v is no content.
func (a *API) reply(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		a.fail(w, err)
	case v == nil:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

// decode reads r's JSON body, 64 KiB at most, into v; false after answering a bad one.
func (a *API) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return a.decodeMax(w, r, v, 64<<10)
}

// decodeMax is decode for a body of at most limit bytes.
func (a *API) decodeMax(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		a.fail(w, fmt.Errorf("%w: %w", domain.ErrInvalid, err))
		return false
	}
	return true
}

// spaceHandler serves a route of a space's, ac the signed-in person in it.
type spaceHandler func(w http.ResponseWriter, r *http.Request, ac domain.Access)

// inSpace serves h for the {space} of the path when the signed-in person is a member of it, else 404 not_found.
func (a *API) inSpace(h spaceHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, err := a.spaces.Access(r.Context(), a.me(r), r.PathValue("space"))
		if err != nil {
			a.fail(w, err)
			return
		}
		h(w, r, ac)
	}
}

func (a *API) mountSpaces(mux *http.ServeMux, ss *spaces.Service) {
	mux.HandleFunc("GET /api/spaces", func(w http.ResponseWriter, r *http.Request) {
		list, err := ss.List(r.Context(), a.me(r))
		a.reply(w, http.StatusOK, list, err)
	})
}

func (a *API) mountMoney(mux *http.ServeMux, cs *categories.Service, es *entries.Service) {
	mux.HandleFunc("GET /api/spaces/{space}/overview", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		o, err := es.Overview(r.Context(), ac, r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, o, err)
	}))

	mux.HandleFunc("GET /api/spaces/{space}/year", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		y, err := es.Year(r.Context(), ac, r.URL.Query().Get("year"))
		a.reply(w, http.StatusOK, y, err)
	}))

	mux.HandleFunc("GET /api/spaces/{space}/entries", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		q := r.URL.Query()
		f := domain.EntryFilter{Month: q.Get("month"), CategoryID: q.Get("category"), Kind: domain.Kind(q.Get("kind")), Query: q.Get("q"), InReceipts: true,
			RecurringID: q.Get("recurring")}
		p, err := es.List(r.Context(), ac, f, q.Get("before"))
		a.reply(w, http.StatusOK, p, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/entries", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in entries.Input
		if a.decode(w, r, &in) {
			e, err := es.Add(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, e, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/entries/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in entries.Input
		if a.decode(w, r, &in) {
			e, err := es.Put(r.Context(), ac, r.PathValue("id"), in)
			a.reply(w, http.StatusOK, e, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/entries/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, es.Delete(r.Context(), ac, r.PathValue("id")))
	}))
	// The person's, across spaces.
	mux.HandleFunc("GET /api/rates", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rate, err := es.Rate(r.Context(), a.me(r).ID, q.Get("from"), q.Get("to"), q.Get("date"))
		a.reply(w, http.StatusOK, rate, err)
	})
	mux.HandleFunc("GET /api/rates/last", func(w http.ResponseWriter, r *http.Request) {
		rate, err := es.LastRate(r.Context(), a.me(r).ID, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		a.reply(w, http.StatusOK, map[string]string{"rate": rate}, err)
	})

	mux.HandleFunc("GET /api/spaces/{space}/categories", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		list, err := cs.List(r.Context(), ac)
		a.reply(w, http.StatusOK, list, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/categories", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var n categories.New
		if a.decode(w, r, &n) {
			c, err := cs.Create(r.Context(), ac, n)
			a.reply(w, http.StatusCreated, c, err)
		}
	}))
	mux.HandleFunc("PATCH /api/spaces/{space}/categories/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var e categories.Edit
		if a.decode(w, r, &e) {
			c, err := cs.Update(r.Context(), ac, r.PathValue("id"), e)
			a.reply(w, http.StatusOK, c, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/categories/order", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var o struct {
			Kind domain.Kind `json:"kind"`
			IDs  []string    `json:"ids"`
		}
		if a.decode(w, r, &o) {
			a.reply(w, http.StatusNoContent, nil, cs.Order(r.Context(), ac, o.Kind, o.IDs))
		}
	}))
}
