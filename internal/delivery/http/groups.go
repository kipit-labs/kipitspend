package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

func (a *API) mountGroups(mux *http.ServeMux, gs *groups.Service) {
	mux.HandleFunc("GET /api/people", func(w http.ResponseWriter, r *http.Request) {
		list, err := gs.People(r.Context())
		a.reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("GET /api/groups", func(w http.ResponseWriter, r *http.Request) {
		list, err := gs.List(r.Context(), a.me(r).ID)
		a.reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("POST /api/groups", func(w http.ResponseWriter, r *http.Request) {
		var in groups.Input
		if a.decode(w, r, &in) {
			g, err := gs.Create(r.Context(), a.me(r), in)
			a.reply(w, http.StatusCreated, g, err)
		}
	})
	mux.HandleFunc("GET /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		g, err := gs.Get(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, g, err)
	})
	mux.HandleFunc("PATCH /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in groups.Change
		if a.decode(w, r, &in) {
			g, err := gs.Update(r.Context(), a.me(r).ID, r.PathValue("id"), in)
			a.reply(w, http.StatusOK, g, err)
		}
	})
	mux.HandleFunc("DELETE /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.Delete(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("POST /api/groups/{id}/leave", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.Leave(r.Context(), a.me(r).ID, r.PathValue("id")))
	})
	mux.HandleFunc("GET /api/groups/{id}/categories", func(w http.ResponseWriter, r *http.Request) {
		list, err := gs.Categories(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, list, err)
	})

	mux.HandleFunc("POST /api/groups/{id}/members", func(w http.ResponseWriter, r *http.Request) {
		var in groups.MemberInput
		if a.decode(w, r, &in) {
			m, err := gs.AddMember(r.Context(), a.me(r).ID, r.PathValue("id"), in)
			a.reply(w, http.StatusCreated, m, err)
		}
	})
	mux.HandleFunc("PATCH /api/groups/{id}/members/{member}", func(w http.ResponseWriter, r *http.Request) {
		var in groups.MemberChange
		if a.decode(w, r, &in) {
			m, err := gs.UpdateMember(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("member"), in)
			a.reply(w, http.StatusOK, m, err)
		}
	})
	mux.HandleFunc("DELETE /api/groups/{id}/members/{member}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.RemoveMember(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("member")))
	})

	mux.HandleFunc("GET /api/groups/{id}/entries", func(w http.ResponseWriter, r *http.Request) {
		es, err := gs.Entries(r.Context(), a.me(r).ID, r.PathValue("id"), r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, es, err)
	})
	mux.HandleFunc("POST /api/groups/{id}/entries", func(w http.ResponseWriter, r *http.Request) {
		var in groups.EntryInput
		if a.decode(w, r, &in) {
			e, err := gs.AddEntry(r.Context(), a.me(r).ID, r.PathValue("id"), in)
			a.reply(w, http.StatusCreated, e, err)
		}
	})
	mux.HandleFunc("POST /api/groups/{id}/settle", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Month string `json:"month"`
		}
		if a.decode(w, r, &in) {
			es, err := gs.Settle(r.Context(), a.me(r), r.PathValue("id"), in.Month)
			a.reply(w, http.StatusOK, es, err)
		}
	})
	mux.HandleFunc("PUT /api/groups/{id}/entries/{entry}", func(w http.ResponseWriter, r *http.Request) {
		var in groups.EntryInput
		if a.decode(w, r, &in) {
			e, err := gs.PutEntry(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("entry"), in)
			a.reply(w, http.StatusOK, e, err)
		}
	})
	mux.HandleFunc("DELETE /api/groups/{id}/entries/{entry}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteEntry(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("entry")))
	})

	mux.HandleFunc("GET /api/groups/{id}/rules", func(w http.ResponseWriter, r *http.Request) {
		rs, err := gs.Rules(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, rs, err)
	})
	mux.HandleFunc("POST /api/groups/{id}/rules", func(w http.ResponseWriter, r *http.Request) {
		var in groups.RuleInput
		if a.decode(w, r, &in) {
			rule, err := gs.AddRule(r.Context(), a.me(r).ID, r.PathValue("id"), in)
			a.reply(w, http.StatusCreated, rule, err)
		}
	})
	mux.HandleFunc("PUT /api/groups/{id}/rules/{rule}", func(w http.ResponseWriter, r *http.Request) {
		var in groups.RuleInput
		if a.decode(w, r, &in) {
			rule, err := gs.PutRule(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("rule"), in)
			a.reply(w, http.StatusOK, rule, err)
		}
	})
	mux.HandleFunc("DELETE /api/groups/{id}/rules/{rule}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteRule(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("rule")))
	})

	mux.HandleFunc("GET /api/groups/{id}/links", func(w http.ResponseWriter, r *http.Request) {
		ls, err := gs.Links(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, ls, err)
	})
	mux.HandleFunc("POST /api/groups/{id}/links", func(w http.ResponseWriter, r *http.Request) {
		var in groups.LinkInput
		if a.decode(w, r, &in) {
			l, err := gs.CreateLink(r.Context(), a.me(r).ID, r.PathValue("id"), in)
			a.reply(w, http.StatusCreated, l, err)
		}
	})
	mux.HandleFunc("DELETE /api/groups/{id}/links/{link}", func(w http.ResponseWriter, r *http.Request) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteLink(r.Context(), a.me(r).ID, r.PathValue("id"), r.PathValue("link")))
	})
	// A share link's group, for anyone holding its token: it is the credential, so it leaks nowhere.
	mux.HandleFunc("GET /api/shared/{token}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex")
		h.Set("Cache-Control", "no-store")
		v, err := gs.Shared(r.Context(), r.PathValue("token"), r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, v, err)
	})

	mux.HandleFunc("GET /api/groups/{id}/mine", func(w http.ResponseWriter, r *http.Request) {
		m, err := gs.Mine(r.Context(), a.me(r).ID, r.PathValue("id"))
		a.reply(w, http.StatusOK, m, err)
	})
	mux.HandleFunc("PUT /api/groups/{id}/mine", func(w http.ResponseWriter, r *http.Request) {
		var in domain.Mine
		if a.decode(w, r, &in) {
			m, err := gs.SetMine(r.Context(), a.me(r), r.PathValue("id"), in)
			a.reply(w, http.StatusOK, m, err)
		}
	})
}
