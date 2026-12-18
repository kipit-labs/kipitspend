package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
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

func (a *API) mountMoney(mux *http.ServeMux, cs *categories.Service, es *entries.Service) {
	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, r *http.Request) {
		o, err := es.Overview(r.Context(), a.me(r), r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, o, err)
	})

	mux.HandleFunc("GET /api/entries", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := domain.EntryFilter{Month: q.Get("month"), CategoryID: q.Get("category"), Kind: domain.Kind(q.Get("kind")), Query: q.Get("q")}
		p, err := es.List(r.Context(), a.me(r).ID, f, q.Get("before"))
		a.reply(w, http.StatusOK, p, err)
	})
	mux.HandleFunc("POST /api/entries", func(w http.ResponseWriter, r *http.Request) {
		var in entries.Input
		if a.decode(w, r, &in) {
			e, err := es.Add(r.Context(), a.me(r), in)
			a.reply(w, http.StatusCreated, e, err)
		}
	})
	mux.HandleFunc("PUT /api/entries/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in entries.Input
		if a.decode(w, r, &in) {
			e, err := es.Put(r.Context(), a.me(r), r.PathValue("id"), in)
			a.reply(w, http.StatusOK, e, err)
		}
	})
	mux.HandleFunc("DELETE /api/entries/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, es.Delete(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("GET /api/rates/last", func(w http.ResponseWriter, r *http.Request) {
		rate, err := es.LastRate(r.Context(), a.me(r).ID, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		a.reply(w, http.StatusOK, map[string]string{"rate": rate}, err)
	})

	mux.HandleFunc("GET /api/categories", func(w http.ResponseWriter, r *http.Request) {
		me := a.me(r)
		list, err := cs.List(r.Context(), me.ID, me.Language)
		a.reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("POST /api/categories", func(w http.ResponseWriter, r *http.Request) {
		var n categories.New
		if a.decode(w, r, &n) {
			c, err := cs.Create(r.Context(), a.me(r).ID, n)
			a.reply(w, http.StatusCreated, c, err)
		}
	})
	mux.HandleFunc("PATCH /api/categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		var e categories.Edit
		if a.decode(w, r, &e) {
			c, err := cs.Update(r.Context(), a.me(r).ID, r.PathValue("id"), e)
			a.reply(w, http.StatusOK, c, err)
		}
	})
	mux.HandleFunc("PUT /api/categories/order", func(w http.ResponseWriter, r *http.Request) {
		var o struct {
			Kind domain.Kind `json:"kind"`
			IDs  []string    `json:"ids"`
		}
		if a.decode(w, r, &o) {
			a.reply(w, http.StatusNoContent, nil, cs.Order(r.Context(), a.me(r).ID, o.Kind, o.IDs))
		}
	})
}
