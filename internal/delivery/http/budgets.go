package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/budgets"
)

func (a *API) mountBudgets(mux *http.ServeMux, bs *budgets.Service) {
	mux.HandleFunc("GET /api/spaces/{space}/budgets", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		list, err := bs.List(r.Context(), ac)
		a.reply(w, http.StatusOK, list, err)
	}))
	// {categoryId, monthLimit}: categoryId null or "" is the overall limit, monthLimit null or 0 removes it.
	mux.HandleFunc("PUT /api/spaces/{space}/budgets", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var b struct {
			CategoryID *string `json:"categoryId"`
			MonthLimit *int64  `json:"monthLimit"`
		}
		if a.decode(w, r, &b) {
			var set domain.Budget
			if b.CategoryID != nil {
				set.CategoryID = *b.CategoryID
			}
			if b.MonthLimit != nil {
				set.MonthLimit = *b.MonthLimit
			}
			a.reply(w, http.StatusNoContent, nil, bs.Set(r.Context(), ac, set))
		}
	}))
}
