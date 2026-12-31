package http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
)

// The routes other kipit apps call, server to server, as a person: a pass kipitid signed for them is the credential
// (client.VerifyPass), a session is none. {kipitid} is the space's id at kipitid, the one every app knows.
const (
	// worldApp says which app this is, to one that knows only its client id, which the operator picked.
	worldApp      = "GET /api/world/v1/app"
	worldMoney    = "GET /api/world/v1/spaces/{kipitid}/money"
	worldExpenses = "POST /api/world/v1/spaces/{kipitid}/expenses"
)

func (a *API) mountWorld(mux *http.ServeMux, s Services) {
	mux.HandleFunc(worldApp, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "kipitspend"})
	})
	mux.HandleFunc(worldMoney, a.asPerson(s, false, func(w http.ResponseWriter, r *http.Request, ac domain.Access, _ string) {
		m, err := s.Groups.Money(r.Context(), ac)
		a.reply(w, http.StatusOK, m, err)
	}))
	mux.HandleFunc(worldExpenses, a.asPerson(s, true, func(w http.ResponseWriter, r *http.Request, ac domain.Access, caller string) {
		var in groups.Expense
		if !a.decode(w, r, &in) {
			return
		}
		e, err := s.Groups.AddExpense(r.Context(), ac, in)
		if err == nil {
			a.log.Info("expense added from another app", "app", caller, "user", ac.User.ID, "entry", e.ID)
		}
		a.reply(w, http.StatusCreated, e, err)
	}))
}

// asPerson serves h for the space of the path as the person of the request's pass, one that lets its app write when
// write; caller is that app's client id. Whether the person may is the space's rules, as for their own requests.
func (a *API) asPerson(s Services, write bool, h func(w http.ResponseWriter, r *http.Request, ac domain.Access, caller string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		p, err := a.oidc.VerifyPass(r.Context(), token)
		if errors.Is(err, client.ErrRefused) {
			err = domain.ErrUnauthorized
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		if write && !p.Write {
			// No code of the catalogs': only an app's server reads it.
			writeError(w, http.StatusForbidden, "read_only_pass", "this pass is to read only", nil)
			return
		}
		u, err := s.Person(r.Context(), p.Subject)
		if domain.IsKind(err, domain.ErrNotFound) || err == nil && (u.BannedAt != nil || u.KipitidBanned) {
			err = accounts.ErrSignedOut
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		ac, err := a.spaces.AccessKipitid(r.Context(), u, r.PathValue("kipitid"))
		if err != nil {
			a.fail(w, err)
			return
		}
		h(w, r, ac, p.Caller)
	}
}
