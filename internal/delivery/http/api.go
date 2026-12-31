// Package http exposes the use cases over JSON/HTTP.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/budgets"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
	"github.com/kipit-labs/kipitspend/internal/usecase/imports"
	"github.com/kipit-labs/kipitspend/internal/usecase/methods"
	"github.com/kipit-labs/kipitspend/internal/usecase/receipts"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
	"github.com/kipit-labs/kipitspend/internal/usecase/spaces"
	"github.com/kipit-labs/kipitspend/internal/usecase/users"
)

// Codes the API itself answers with, next to domain.Codes, accounts.Codes and accountshttp.Codes; each needs a
// translation under errors.<code> in web/src/locales.
var apiCodes []string

// Services are the use cases the API serves.
type Services struct {
	// Accounts is the accounts module's service; Users kipitspend's own of the accounts.
	Accounts *accounts.Service[domain.User]
	Users    *users.Service
	// Categories and Entries are the money's.
	Categories *categories.Service
	Entries    *entries.Service
	Receipts   *receipts.Service
	Budgets    *budgets.Service
	Recurring  *recurring.Service
	Imports    *imports.Service
	Methods    *methods.Service
	Groups     *groups.Service
	Spaces     *spaces.Service
	// PasskeysOff is whether Accounts has no passkeys (the app URL isn't at a domain name): their routes aren't served.
	PasskeysOff bool
	// Poke is kipitid's poke, when connected to it: nil otherwise.
	Poke http.HandlerFunc
	// Social is the friends and blocks, when connected to kipitid: nil otherwise, and their routes aren't served.
	Social socialhttp.Service
	// Picture is a person's picture of that version, from kipitid: nil when not connected to it.
	Picture func(ctx context.Context, id, version string) ([]byte, error)
	// Theme is the look to take from kipitid, zero for kipitspend's own: nil when not connected to it.
	Theme func() client.Theme
	// MCP serves AI agents their tools, once the accounts module let them in.
	MCP http.Handler
	// Person is the account of kipitid's subject here, for its passes (world.go): nil when not connected to it, and the
	// routes that take them aren't served.
	Person func(ctx context.Context, subject string) (domain.User, error)
	// Kipitid is whether the provider is kipitid: its account page then links back here.
	Kipitid bool
}

type API struct {
	acc      *accountshttp.Server[domain.User]
	accounts *accounts.Service[domain.User]
	cfg      config.Config
	log      *slog.Logger
	limiter  accountshttp.Limiter // forged sign-in callbacks, per network
	oidc     *client.Client       // nil: no provider
	kipitid  bool
	theme    func() client.Theme // nil: not connected to kipitid
	handler  http.Handler
	spaces   *spaces.Service
}

func New(s Services, cfg config.Config, log *slog.Logger) *API {
	a := &API{accounts: s.Accounts, cfg: cfg, log: log, limiter: accountshttp.NewLimiter(10, 15*time.Minute), kipitid: s.Kipitid, theme: s.Theme, spaces: s.Spaces}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if cfg.OIDCIssuer != "" {
		a.oidc = newOIDC(a)
		mux.HandleFunc("GET "+client.StartPath, a.oidc.Start)
		mux.HandleFunc("GET "+client.CallbackPath, a.oidcCallback)
	}
	if s.Poke != nil {
		mux.HandleFunc("POST "+client.PokePath, s.Poke)
	}
	a.mountAccounts(mux, s)
	a.mountSpaces(mux, s.Spaces)
	a.mountMoney(mux, s.Categories, s.Entries)
	a.mountReceipts(mux, s.Receipts)
	a.mountCategoryRules(mux, s.Categories)
	a.mountBudgets(mux, s.Budgets)
	a.mountRecurring(mux, s.Recurring)
	a.mountImports(mux, s.Imports)
	a.mountMethods(mux, s.Methods)
	a.mountGroups(mux, s.Groups)
	if s.Person != nil {
		a.mountWorld(mux, s)
	}
	so := socialhttp.Options{Picture: s.Picture,
		CurrentUser: func(r *http.Request) (string, bool) { id := a.me(r).ID; return id, id != "" },
		WriteError:  func(w http.ResponseWriter, _ *http.Request, err error) { a.fail(w, err) }}
	if s.Social != nil {
		socialhttp.Mount(mux, s.Social, so)
	} else {
		mux.HandleFunc(socialhttp.PictureRoute, so.ServePicture)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "no such endpoint", nil)
	})
	a.handler = a.acc.Protect(mux)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

func (a *API) fail(w http.ResponseWriter, err error) { fail(a.log, w, err) }

// fail answers err: a coded error with its status and code, a kind of failure with the accounts module's code.
func fail(log *slog.Logger, w http.ResponseWriter, err error) {
	var ce *domain.Error
	var se *social.Error
	switch {
	case errors.As(err, &ce):
		writeError(w, status(ce.Kind), ce.Code, ce.Msg, ce.Params)
	case errors.As(err, &se):
		writeError(w, status(se.Kind), se.Code, se.Msg, se.Params)
	case domain.IsKind(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, accounts.ErrSignedOut.Code, accounts.ErrSignedOut.Msg, nil)
	case domain.IsKind(err, domain.ErrInvalid):
		writeError(w, http.StatusBadRequest, accountshttp.CodeInvalid, err.Error(), nil)
	case domain.IsKind(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "not found", nil)
	case domain.IsKind(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, accountshttp.CodeConflict, "already exists", nil)
	case errors.As(err, new(*client.Error)), errors.As(err, new(*client.APIError)):
		log.Warn("kipitid didn't take a change", "err", err)
		writeError(w, http.StatusServiceUnavailable, domain.ErrKipitid.Code, domain.ErrKipitid.Msg, nil)
	case errors.Is(err, context.Canceled), errors.Is(err, io.ErrUnexpectedEOF):
		// The client went away (a reload, a closed tab, a body cut short): nobody reads the answer.
		log.Debug("request canceled", "err", err)
		w.WriteHeader(499)
	default:
		log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, accountshttp.CodeInternal, "internal error", nil)
	}
}

// status is the HTTP status of a coded error's kind, kipitspend's or the accounts module's.
func status(kind error) int {
	switch {
	case domain.IsKind(kind, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case domain.IsKind(kind, domain.ErrForbidden):
		return http.StatusForbidden
	case domain.IsKind(kind, domain.ErrNotFound):
		return http.StatusNotFound
	case domain.IsKind(kind, domain.ErrConflict):
		return http.StatusConflict
	case domain.IsKind(kind, domain.ErrLimited):
		return http.StatusTooManyRequests
	case domain.IsKind(kind, domain.ErrUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	writeJSON(w, status, apiError{Error: msg, Code: code, Params: params})
}
