package http

import (
	"net/http"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

// mountGroups serves the shared spaces' own parts: the space itself, members, the ledger (entries with who paid and
// their shares, by month), rules and share links.
func (a *API) mountGroups(mux *http.ServeMux, gs *groups.Service) {
	mux.HandleFunc("GET /api/people", func(w http.ResponseWriter, r *http.Request) {
		list, err := gs.People(r.Context(), a.me(r).ID)
		a.reply(w, http.StatusOK, list, err)
	})
	mux.HandleFunc("POST /api/spaces", func(w http.ResponseWriter, r *http.Request) {
		var in groups.Input
		if a.decode(w, r, &in) {
			g, err := gs.Create(r.Context(), a.me(r), in)
			a.reply(w, http.StatusCreated, g, err)
		}
	})
	mux.HandleFunc("GET /api/spaces/{space}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		g, err := gs.Get(r.Context(), ac)
		a.reply(w, http.StatusOK, g, err)
	}))
	mux.HandleFunc("PATCH /api/spaces/{space}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.Change
		if a.decode(w, r, &in) {
			g, err := gs.Update(r.Context(), ac, in)
			a.reply(w, http.StatusOK, g, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.Delete(r.Context(), ac))
	}))
	mux.HandleFunc("POST /api/spaces/{space}/leave", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.Leave(r.Context(), ac))
	}))

	mux.HandleFunc("POST /api/spaces/{space}/start", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.Start(r.Context(), ac))
	}))
	mux.HandleFunc("POST /api/spaces/{space}/connect", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		g, err := gs.Link(r.Context(), ac)
		a.reply(w, http.StatusOK, g, err)
	}))

	mux.HandleFunc("POST /api/spaces/{space}/members", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.MemberInput
		if a.decode(w, r, &in) {
			m, err := gs.AddMember(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, m, err)
		}
	}))
	mux.HandleFunc("PATCH /api/spaces/{space}/members/{member}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.MemberChange
		if a.decode(w, r, &in) {
			m, err := gs.UpdateMember(r.Context(), ac, r.PathValue("member"), in)
			a.reply(w, http.StatusOK, m, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/members/{member}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.RemoveMember(r.Context(), ac, r.PathValue("member")))
	}))

	mux.HandleFunc("GET /api/spaces/{space}/ledger", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		es, err := gs.Entries(r.Context(), ac, r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, es, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/ledger", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.EntryInput
		if a.decode(w, r, &in) {
			e, err := gs.AddEntry(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, e, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/ledger/{entry}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.EntryInput
		if a.decode(w, r, &in) {
			e, err := gs.PutEntry(r.Context(), ac, r.PathValue("entry"), in)
			a.reply(w, http.StatusOK, e, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/ledger/{entry}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteEntry(r.Context(), ac, r.PathValue("entry")))
	}))
	mux.HandleFunc("POST /api/spaces/{space}/settle", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in struct {
			Month string `json:"month"`
		}
		if a.decode(w, r, &in) {
			es, err := gs.Settle(r.Context(), ac, in.Month)
			a.reply(w, http.StatusOK, es, err)
		}
	}))

	mux.HandleFunc("GET /api/spaces/{space}/rules", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		rs, err := gs.Rules(r.Context(), ac)
		a.reply(w, http.StatusOK, rs, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/rules", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.RuleInput
		if a.decode(w, r, &in) {
			rule, err := gs.AddRule(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, rule, err)
		}
	}))
	mux.HandleFunc("PUT /api/spaces/{space}/rules/{rule}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.RuleInput
		if a.decode(w, r, &in) {
			rule, err := gs.PutRule(r.Context(), ac, r.PathValue("rule"), in)
			a.reply(w, http.StatusOK, rule, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/rules/{rule}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteRule(r.Context(), ac, r.PathValue("rule")))
	}))

	mux.HandleFunc("GET /api/spaces/{space}/links", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		ls, err := gs.Links(r.Context(), ac)
		a.reply(w, http.StatusOK, ls, err)
	}))
	mux.HandleFunc("POST /api/spaces/{space}/links", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		var in groups.LinkInput
		if a.decode(w, r, &in) {
			l, err := gs.CreateLink(r.Context(), ac, in)
			a.reply(w, http.StatusCreated, l, err)
		}
	}))
	mux.HandleFunc("DELETE /api/spaces/{space}/links/{link}", a.inSpace(func(w http.ResponseWriter, r *http.Request, ac domain.Access) {
		a.reply(w, http.StatusNoContent, nil, gs.DeleteLink(r.Context(), ac, r.PathValue("link")))
	}))
	// A share link's space, for anyone holding its token: it is the credential, so it leaks nowhere.
	mux.HandleFunc("GET /api/shared/{token}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex")
		h.Set("Cache-Control", "no-store")
		v, err := gs.Shared(r.Context(), r.PathValue("token"), r.URL.Query().Get("month"))
		a.reply(w, http.StatusOK, v, err)
	})
}
