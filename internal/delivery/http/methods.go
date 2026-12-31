package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/usecase/methods"
)

func (a *API) mountMethods(mux *http.ServeMux, ms *methods.Service) {
	mux.HandleFunc("GET /api/payment-methods", func(w http.ResponseWriter, r *http.Request) {
		list, err := ms.List(r.Context(), a.me(r).ID)
		a.reply(w, http.StatusOK, nonNil(list), err)
	})
	mux.HandleFunc("POST /api/payment-methods", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
			Icon string `json:"icon"`
		}
		if a.decode(w, r, &in) {
			m, err := ms.Create(r.Context(), a.me(r).ID, in.Name, in.Icon)
			a.reply(w, http.StatusCreated, m, err)
		}
	})
	mux.HandleFunc("PATCH /api/payment-methods/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     *string `json:"name"`
			Icon     *string `json:"icon"`
			Archived *bool   `json:"archived"`
		}
		if a.decode(w, r, &in) {
			m, err := ms.Update(r.Context(), a.me(r).ID, r.PathValue("id"), in.Name, in.Icon, in.Archived)
			a.reply(w, http.StatusOK, m, err)
		}
	})
}
