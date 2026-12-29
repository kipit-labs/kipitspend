package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
)

// movesBody is room for categories.MaxMoves moves.
const movesBody = 1 << 20

func (a *API) mountCategoryRules(mux *http.ServeMux, cs *categories.Service) {
	mux.HandleFunc("GET /api/spaces/{space}/category-rules", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		list, err := cs.Rules(r.Context(), ac)
		a.reply(w, http.StatusOK, list, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/category-rules", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct {
			Note       string `json:"note"`
			CategoryID string `json:"categoryId"`
		}
		if a.decode(w, r, &in) {
			rule, err := cs.AddRule(r.Context(), ac, in.Note, in.CategoryID)
			a.reply(w, http.StatusCreated, rule, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/category-rules/order", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if a.decode(w, r, &in) {
			a.reply(w, http.StatusNoContent, nil, cs.OrderRules(r.Context(), ac, in.IDs))
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/category-rules/{id}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, cs.DeleteRule(r.Context(), ac, r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/spaces/{space}/category-rules/past", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		list, err := cs.Past(r.Context(), ac)
		a.reply(w, http.StatusOK, list, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/category-rules/past", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct {
			Moves []domain.CategoryMove `json:"moves"`
		}
		if a.decodeMax(w, r, &in, movesBody) {
			n, err := cs.Move(r.Context(), ac, in.Moves)
			a.reply(w, http.StatusOK, map[string]int{"moved": n}, err)
		}
	}))
}
