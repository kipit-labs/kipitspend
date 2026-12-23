package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// Every account has its personal space, theirs alone, and it goes with them, its money too.
func TestPersonalSpace(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	list, err := s.ListSpaces(ctx, a.ID)
	want := domain.Space{ID: a.ID, Kind: domain.Personal, Currency: "EUR", Role: domain.Owner}
	if err != nil || len(list) != 1 || list[0] != want {
		t.Fatalf("a's spaces %+v, %v", list, err)
	}
	if sp, err := s.GetSpace(ctx, a.ID, a.ID); err != nil || sp != want {
		t.Fatalf("a's personal space %+v, %v", sp, err)
	}
	if _, err := s.GetSpace(ctx, b.ID, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's space: %v", err)
	}
	if _, err := s.GetSpace(ctx, a.ID, ids.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such space: %v", err)
	}

	if err := s.SetHomeCurrency(ctx, a.ID, "JPY"); err != nil {
		t.Fatal(err)
	}
	if sp, _ := s.GetSpace(ctx, a.ID, a.ID); sp.Currency != "JPY" {
		t.Fatalf("the home currency is the personal space's: %+v", sp)
	}
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#fff"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.NewRaw("SELECT (SELECT count(*) FROM spaces WHERE id = ?) + (SELECT count(*) FROM categories WHERE space_id = ?)",
		a.ID, a.ID).Scan(ctx, &left); err != nil || left != 0 {
		t.Fatalf("a's space and money left: %d, %v", left, err)
	}
	if list, _ := s.ListSpaces(ctx, b.ID); len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("b's spaces %+v", list)
	}
}

// migratedBefore is a new database file migrated up to the migration named version, not included.
func migratedBefore(t *testing.T, version string) (string, *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "k.db")
	before := fstest.MapFS{}
	all, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range all {
		if e.Name() < version {
			b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
			before[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	sqldb, err := openDB(context.Background(), path, before)
	if err != nil {
		t.Fatal(err)
	}
	return path, sqldb
}

// userBefore adds an account to a database whose users don't have all of userRow's columns yet, and returns its id.
func userBefore(t *testing.T, db *sql.DB, email, name string) string {
	t.Helper()
	id := ids.New()
	if _, err := db.ExecContext(t.Context(), "INSERT INTO users (id, email, name, password_hash, language, created_at) VALUES (?, ?, ?, 'h', '', ?)",
		id, email, name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	return id
}

// A database from before spaces: each person's money moves to their personal space, nothing lost, their home
// currency its currency, and their templates still run by their today.
func TestMigrateToSpaces(t *testing.T) {
	ctx := context.Background()
	path, sqldb := migratedBefore(t, "00012")
	a := userBefore(t, sqldb, "a@b.c", "A")
	at := time.Now().UTC().Format(time.RFC3339Nano)
	cat, method, tmpl, entry := ids.New(), ids.New(), ids.New(), ids.New()
	for _, q := range []string{
		"UPDATE users SET home_currency = 'GBP', time_zone = 'Europe/London' WHERE id = ?",
		"INSERT INTO categories (id, owner_id, kind, name, name_key, icon, colour, position) VALUES ('" + cat + "', ?, 'expense', 'Food', 'food', 'x', '#fff', 0)",
		"INSERT INTO payment_methods (id, owner_id, name, name_key, position, created_at) VALUES ('" + method + "', ?, 'Card', 'card', 0, '" + at + "')",
		"INSERT INTO recurring (id, owner_id, kind, amount, currency, category_id, every, unit, anchor_day, next_date, created_at, method_id) VALUES ('" +
			tmpl + "', ?, 'expense', 900, 'GBP', '" + cat + "', 1, 'month', 1, '2026-01-01', '" + at + "', '" + method + "')",
		"INSERT INTO entries (id, owner_id, kind, date, amount, currency, home_amount, category_id, note, note_key, created_at, updated_at, recurring_id, method_id) VALUES ('" +
			entry + "', ?, 'expense', '2025-12-01', 900, 'GBP', 900, '" + cat + "', 'Rent', 'rent', '" + at + "', '" + at + "', '" + tmpl + "', '" + method + "')",
		"INSERT INTO budgets (owner_id, category_id, month_limit) VALUES (?, NULL, 50000)",
		"INSERT INTO import_mappings (owner_id, header_key, mapping, updated_at) VALUES (?, 'date,amount', '{}', '" + at + "')",
	} {
		if _, err := sqldb.ExecContext(ctx, strings.ReplaceAll(q, "?", "'"+a+"'")); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = sqldb.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if sp, err := s.GetSpace(ctx, a, a); err != nil || sp.Kind != domain.Personal || sp.Currency != "GBP" || sp.Role != domain.Owner {
		t.Fatalf("a's personal space %+v, %v", sp, err)
	}
	if u, err := s.GetUser(ctx, a); err != nil || u.HomeCurrency != "GBP" {
		t.Fatalf("a's home currency %+v, %v", u, err)
	}
	if es, err := s.ListEntries(ctx, a, domain.EntryFilter{}, 10); err != nil || len(es) != 1 || es[0].ID != entry ||
		es[0].RecurringID != tmpl || es[0].MethodID != method || es[0].CategoryID != cat || es[0].Note != "Rent" {
		t.Fatalf("a's entries %+v, %v", es, err)
	}
	if bs, err := s.ListBudgets(ctx, a); err != nil || len(bs) != 1 || bs[0].MonthLimit != 50000 {
		t.Fatalf("a's budgets %+v, %v", bs, err)
	}
	if m, err := s.Mapping(ctx, a, "date,amount"); err != nil || m != "{}" {
		t.Fatalf("a's mapping %q, %v", m, err)
	}
	due, err := s.DueRecurring(ctx, "", "2026-01-01")
	if err != nil || len(due) != 1 || due[0].Space != a || due[0].CreatedBy != a || due[0].TimeZone != "Europe/London" ||
		due[0].SpaceCurrency != "GBP" || due[0].MethodID != method {
		t.Fatalf("a's due templates %+v, %v", due, err)
	}
	var bad int
	if err := s.db.NewRaw("SELECT count(*) FROM pragma_foreign_key_check").Scan(ctx, &bad); err != nil || bad != 0 {
		t.Fatalf("foreign keys broken: %d, %v", bad, err)
	}
	// The references to the rebuilt tables hold: deleting the account takes its money along.
	if err := s.DeleteUser(ctx, a); err != nil {
		t.Fatal(err)
	}
	if es, _ := s.ListEntries(ctx, a, domain.EntryFilter{}, 10); len(es) != 0 {
		t.Fatalf("entries left %+v", es)
	}
}
