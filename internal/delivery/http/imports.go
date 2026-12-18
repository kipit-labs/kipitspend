package http

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/imports"
)

// importBody is room for imports.MaxRows rows and a mapping.
const importBody = 4 << 20

func (a *API) mountImports(mux *http.ServeMux, is *imports.Service) {
	mux.HandleFunc("POST /api/imports/check", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Rows []imports.Row `json:"rows"`
		}
		if a.decodeMax(w, r, &in, importBody) {
			out, err := is.Check(r.Context(), a.me(r), in.Rows)
			a.reply(w, http.StatusOK, nonNil(out), err)
		}
	})
	mux.HandleFunc("POST /api/imports", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Rows      []imports.Row   `json:"rows"`
			HeaderKey string          `json:"headerKey"`
			Mapping   json.RawMessage `json:"mapping"`
		}
		if a.decodeMax(w, r, &in, importBody) {
			imported, skipped, err := is.Import(r.Context(), a.me(r), in.Rows, in.HeaderKey, string(in.Mapping))
			a.reply(w, http.StatusOK, map[string]int{"imported": imported, "skipped": skipped}, err)
		}
	})
	mux.HandleFunc("GET /api/imports/mappings/{key}", func(w http.ResponseWriter, r *http.Request) {
		m, err := is.Mapping(r.Context(), a.me(r).ID, r.PathValue("key"))
		a.reply(w, http.StatusOK, json.RawMessage(m), err)
	})
	mux.HandleFunc("GET /api/export.csv", func(w http.ResponseWriter, r *http.Request) {
		me := a.me(r)
		home, _ := money.Digits(me.HomeCurrency)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="kipitspend-%s.csv"`, time.Now().Format(time.DateOnly)))
		out := csv.NewWriter(w)
		_ = out.Write([]string{"date", "kind", "amount", "currency", "home_amount", "rate", "category", "note", "method"})
		err := is.Export(r.Context(), me, func(e domain.Entry, category, method string) error {
			places, _ := money.Digits(e.Currency)
			return out.Write([]string{e.Date, string(e.Kind), money.Format(e.Amount, places), e.Currency,
				money.Format(e.HomeAmount, home), e.Rate, cell(category), cell(e.Note), cell(method)})
		})
		out.Flush()
		if err != nil {
			// The status is sent: the download stops short, the log says why.
			a.log.Warn("export", "err", err)
		}
	})
}

// cell is text a person wrote, safe in a spreadsheet: one starting as a formula would (=, +, -, @, a tab or a return)
// gets a leading ' (OWASP's CSV injection advice), which kipitspend's own import takes off again.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
