package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

func TestRecurring(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SetTimeZone(ctx, a.ID, "Europe/Paris"); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Rent", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	r := domain.Recurring{ID: ids.New(), Kind: domain.Expense, Amount: 1000, Currency: "USD", Rate: "0.9", CategoryID: cs[0].ID,
		Note: "Rent", Every: 1, Unit: domain.Month, AnchorDay: 31, NextDate: "2026-01-31", CreatedBy: a.ID}
	if err := s.PutRecurring(ctx, a.ID, r); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRecurring(ctx, b.ID, r); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b replaces a's: %v", err)
	}
	if got, err := s.GetRecurring(ctx, a.ID, r.ID); err != nil || got != r {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if _, err := s.GetRecurring(ctx, b.ID, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's: %v", err)
	}
	if list, _ := s.ListRecurring(ctx, b.ID); len(list) != 0 {
		t.Fatalf("b lists %+v", list)
	}

	due, err := s.DueRecurring(ctx, "", "2026-01-31")
	if err != nil || len(due) != 1 || due[0].Space != a.ID || due[0].TimeZone != "Europe/Paris" || due[0].SpaceCurrency != "EUR" {
		t.Fatalf("due %+v, %v", due, err)
	}
	if due, _ := s.DueRecurring(ctx, b.ID, "2026-01-31"); len(due) != 0 {
		t.Fatalf("b's due %+v", due)
	}
	if due, _ := s.DueRecurring(ctx, "", "2026-01-30"); len(due) != 0 {
		t.Fatalf("due early %+v", due)
	}

	at := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	e := domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: "2026-01-31", Amount: 1000, Currency: "USD", Rate: "0.9", HomeAmount: 900,
		CategoryID: cs[0].ID, RecurringID: r.ID, CreatedAt: at, UpdatedAt: at}
	if moved, err := s.MakeRecurring(ctx, due[0], e, "2026-02-28"); err != nil || !moved {
		t.Fatalf("made: %v, %v", moved, err)
	}
	// A run that read the template before: it was moved, nothing happens.
	e2 := e
	e2.ID = ids.New()
	if moved, err := s.MakeRecurring(ctx, due[0], e2, "2026-02-28"); err != nil || moved {
		t.Fatalf("made twice: %v, %v", moved, err)
	}
	// The date made already (a crash between, the template moved back): the template moves, no second entry.
	back := r
	back.NextDate = "2026-01-31"
	if err := s.PutRecurring(ctx, a.ID, back); err != nil {
		t.Fatal(err)
	}
	if moved, err := s.MakeRecurring(ctx, due[0], e2, "2026-02-28"); err != nil || !moved {
		t.Fatalf("again: %v, %v", moved, err)
	}
	es, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10)
	if len(es) != 1 || es[0].RecurringID != r.ID {
		t.Fatalf("entries %+v", es)
	}
	// An edit keeps the template it came from.
	edited := es[0]
	edited.Amount = 2000
	if got, err := s.PutEntry(ctx, a.ID, edited); err != nil || got.RecurringID != r.ID {
		t.Fatalf("edited %+v, %v", got, err)
	}

	// Paused, it isn't due.
	back.Paused = true
	_ = s.PutRecurring(ctx, a.ID, back)
	if due, _ := s.DueRecurring(ctx, "", "2027-01-01"); len(due) != 0 {
		t.Fatalf("paused due %+v", due)
	}

	if err := s.DeleteRecurring(ctx, b.ID, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b deletes a's: %v", err)
	}
	if err := s.DeleteRecurring(ctx, a.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if es, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10); len(es) != 1 || es[0].RecurringID != "" {
		t.Fatalf("its entries stay: %+v", es)
	}
	if u, _ := s.GetUser(ctx, a.ID); u.TimeZone != "Europe/Paris" {
		t.Fatalf("time zone %q", u.TimeZone)
	}
}
