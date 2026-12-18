package sqlite

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// Many entries go in at once and come back in pages, in date order; keys, notes and mappings are the owner's alone.
func TestImports(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	es := make([]domain.Entry, 1201) // past a batch of 1000 and two pages of 500
	for i := range es {
		es[i] = entry(cs[0], fmt.Sprintf("2026-%02d-%02d", 12-i%12, 1+i%28), int64(i+1), "")
	}
	es[0].NoteKey = "coffee"
	if err := s.AddEntries(ctx, a.ID, es); err != nil {
		t.Fatal(err)
	}
	if err := s.AddEntries(ctx, a.ID, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	last := domain.Cursor{}
	if err := s.EachEntry(ctx, a.ID, func(e domain.Entry) error {
		if e.Date < last.Date || e.Date == last.Date && e.ID <= last.ID {
			return fmt.Errorf("%s %s after %+v", e.Date, e.ID, last)
		}
		last = domain.Cursor{Date: e.Date, ID: e.ID}
		n++
		return nil
	}); err != nil || n != len(es) {
		t.Fatalf("read %d, %v", n, err)
	}
	stop := errors.New("stop")
	if err := s.EachEntry(ctx, a.ID, func(domain.Entry) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("stop: %v", err)
	}
	if err := s.EachEntry(ctx, b.ID, func(domain.Entry) error { return stop }); err != nil {
		t.Fatalf("b reads a's: %v", err)
	}

	keys, err := s.EntryKeys(ctx, a.ID, "2026-12-01", "2026-12-01")
	if err != nil || len(keys) == 0 || keys[0].Date != "2026-12-01" || keys[0].Kind != domain.Expense {
		t.Fatalf("keys %+v, %v", keys, err)
	}
	if keys, _ := s.EntryKeys(ctx, b.ID, "2000-01-01", "2100-01-01"); len(keys) != 0 {
		t.Fatalf("b keys %+v", keys)
	}
	var notes []string
	for _, o := range []string{a.ID, b.ID} {
		if err := s.EachNoteCategory(ctx, o, func(k domain.Kind, key, c string) { notes = append(notes, string(k)+key+c) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(notes) != 1 || notes[0] != "expensecoffee"+cs[0].ID {
		t.Fatalf("notes %v", notes)
	}

	for _, m := range []string{`{"v":1}`, `{"v":2}`} {
		if err := s.SetMapping(ctx, a.ID, "date,amount", m); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := s.Mapping(ctx, a.ID, "date,amount"); err != nil || m != `{"v":2}` {
		t.Fatalf("mapping %q, %v", m, err)
	}
	if m, err := s.Mapping(ctx, b.ID, "date,amount"); err != nil || m != "" {
		t.Fatalf("b mapping %q, %v", m, err)
	}
	if err := s.DeleteUser(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.db.NewSelect().Table("import_mappings").Count(ctx); n != 0 {
		t.Fatalf("%d mappings left", n)
	}
}
