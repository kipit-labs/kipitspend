package mcp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitspend/internal/usecase/budgets"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
	"github.com/kipit-labs/kipitspend/internal/usecase/methods"
	"github.com/kipit-labs/kipitspend/internal/usecase/recurring"
	"github.com/kipit-labs/kipitspend/internal/usecase/spaces"
)

// An agent reads what it can act on; what failed inside is logged, and never told.
func TestExplain(t *testing.T) {
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tt := range map[string]struct {
		ctx    context.Context
		err    error
		want   string
		logged bool
	}{
		"an amount":      {err: inputError("invalid amount"), want: "invalid amount"},
		"a coded error":  {err: fmt.Errorf("add: %w", budgets.ErrLimit), want: budgets.ErrLimit.Msg},
		"another space":  {err: domain.ErrNotFound, want: "no such space: list_spaces has the ids"},
		"the agent left": {ctx: gone, err: errors.New("interrupted"), want: context.Canceled.Error()},
		"a failure":      {err: errors.New("disk /data is full"), want: "kipitspend failed: try again later", logged: true},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			got := (&tools{log: slog.New(slog.NewTextHandler(&log, nil))}).explain(ctx, "add_entry", tt.err)
			if got.Error() != tt.want || strings.Contains(log.String(), tt.err.Error()) != tt.logged {
				t.Errorf("told %q, logged %q", got, log.String())
			}
		})
	}
}

// newTools are the tools over a new database at path, with its one person.
func newTools(t *testing.T) (tl *tools, me domain.User, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "kipitspend.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	me, err = st.CreateUser(t.Context(), domain.User{Account: accounts.Account{Email: "ana@kipitspend.test", Name: "Ana", PasswordHash: "h"}, HomeCurrency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	tl = &tools{Services: Services{Spaces: spaces.NewService(st), Categories: categories.NewService(st), Methods: methods.NewService(st),
		Entries: entries.NewService(st, st, st, st, domain.SystemClock{}),
		Groups:  groups.NewService(groups.Repos{Groups: st, Entries: st, Links: st}, domain.SystemClock{}, false)}, log: slog.New(slog.DiscardHandler)}
	tl.Recurring = recurring.NewService(st, tl.Entries, tl.Groups, domain.SystemClock{})
	return tl, me, path
}

// A template whose entries can't be made now is answered all the same: told it failed, the agent would add it twice.
func TestAddRecurringNotRun(t *testing.T) {
	tl, me, path := newTools(t)
	ac := domain.PersonalAccess(me)
	c, err := tl.Categories.Create(t.Context(), ac, categories.New{Name: "Gym", Kind: domain.Expense, Icon: "dumbbell", Colour: categories.Palette[0]})
	if err != nil {
		t.Fatal(err)
	}
	dropTable(t, path, "entries")
	r, err := tl.addRecurring(t.Context(), me, addRecurringIn{Kind: domain.Expense, Date: "2026-01-01", Every: 1, Unit: domain.Month,
		Amount: "10", CategoryID: c.ID})
	if err != nil || r.ID == "" || len(r.Made) != 0 || r.NextDate != "2026-01-01" {
		t.Fatalf("added %+v, %v", r, err)
	}
}

// With a table gone, every tool that needs it fails rather than answer part of the truth.
func TestToolsStorageDown(t *testing.T) {
	ctx := context.Background()
	type call func(tl *tools, me domain.User, shared string) error
	reads := map[string]call{
		"list_spaces": func(tl *tools, me domain.User, _ string) error {
			_, err := tl.listSpaces(ctx, me, struct{}{})
			return err
		},
		"get_space": func(tl *tools, me domain.User, shared string) error {
			_, err := tl.getSpace(ctx, me, spaceIn{Space: shared})
			return err
		},
		"month_overview": func(tl *tools, me domain.User, _ string) error { _, err := tl.overview(ctx, me, monthIn{}); return err },
		"year_overview":  func(tl *tools, me domain.User, _ string) error { _, err := tl.year(ctx, me, yearIn{}); return err },
		"search_entries": func(tl *tools, me domain.User, _ string) error { _, err := tl.search(ctx, me, searchIn{}); return err },
		"get_balances": func(tl *tools, me domain.User, shared string) error {
			_, err := tl.balances(ctx, me, balancesIn{Space: shared})
			return err
		},
		"list_recurring": func(tl *tools, me domain.User, _ string) error {
			_, err := tl.listRecurring(ctx, me, spaceIn{})
			return err
		},
	}
	for table, names := range map[string][]string{
		"spaces":          {"list_spaces", "get_space", "month_overview", "year_overview", "search_entries", "get_balances", "list_recurring"},
		"categories":      {"get_space", "month_overview", "year_overview", "search_entries", "list_recurring"},
		"recurring":       {"list_recurring"},
		"payment_methods": {"get_space"},
		"space_rules":     {"get_space"},
		"entries":         {"month_overview", "year_overview", "search_entries", "get_balances"},
	} {
		t.Run(table, func(t *testing.T) {
			tl, me, path := newTools(t)
			g, err := tl.Groups.Create(ctx, me, groups.Input{Name: "Flat", Kind: domain.Flat, Currency: "EUR"})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if err := reads[name](tl, me, g.ID); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			dropTable(t, path, table)
			for _, name := range names {
				if err := reads[name](tl, me, g.ID); err == nil {
					t.Errorf("%s answers without %s", name, table)
				}
			}
		})
	}
}

// dropTable breaks the database from outside, as no code of the app does.
func dropTable(t *testing.T, path, table string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = OFF; ALTER TABLE "+table+" RENAME TO gone"); err != nil {
		t.Fatal(err)
	}
}
