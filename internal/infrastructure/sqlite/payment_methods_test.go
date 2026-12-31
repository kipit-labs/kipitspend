package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// Methods are the owner's alone, unique by name whatever the case, archived in place, and go with the account; entries
// and templates keep theirs.
func TestPaymentMethods(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	card, err := s.CreateMethod(ctx, a.ID, domain.PaymentMethod{Name: "Carte", Icon: "credit-card"})
	if err != nil || card.ID == "" || card.Position != 0 {
		t.Fatalf("created %+v, %v", card, err)
	}
	cash, _ := s.CreateMethod(ctx, a.ID, domain.PaymentMethod{Name: "Espèces"})
	if cash.Position != 1 {
		t.Fatalf("second at %d", cash.Position)
	}
	if _, err := s.CreateMethod(ctx, a.ID, domain.PaymentMethod{Name: "ESPÈCES"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("same name: %v", err)
	}
	if _, err := s.CreateMethod(ctx, b.ID, domain.PaymentMethod{Name: "Carte"}); err != nil {
		t.Fatalf("b's own: %v", err)
	}

	if _, err := s.GetMethod(ctx, b.ID, card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's: %v", err)
	}
	card.Name, card.Icon, card.Archived = "Visa", "wallet", true
	if err := s.UpdateMethod(ctx, b.ID, card); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b edits a's: %v", err)
	}
	if err := s.UpdateMethod(ctx, a.ID, card); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetMethod(ctx, a.ID, card.ID); got != card {
		t.Fatalf("read back %+v, want %+v", got, card)
	}
	cash.Name = "visa"
	if err := s.UpdateMethod(ctx, a.ID, cash); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("rename onto another: %v", err)
	}
	if list, err := s.ListMethods(ctx, a.ID); err != nil || len(list) != 2 || list[0] != card {
		t.Fatalf("list %+v, %v", list, err)
	}

	// An entry and a template keep the method.
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	e := entry(cs[0], "2026-12-01", 100, "")
	e.MethodID = card.ID
	if got, err := s.PutEntry(ctx, a.ID, e); err != nil || got.MethodID != card.ID {
		t.Fatalf("entry %+v, %v", got, err)
	}
	r := domain.Recurring{ID: ids.New(), Kind: domain.Expense, Amount: 1, Currency: "EUR", CategoryID: cs[0].ID, MethodID: card.ID,
		Every: 1, Unit: domain.Month, AnchorDay: 1, NextDate: "2027-01-01"}
	if err := s.PutRecurring(ctx, a.ID, r); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRecurring(ctx, a.ID, r.ID); got.MethodID != card.ID {
		t.Fatalf("template %+v", got)
	}

	if err := s.DeleteUser(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.db.NewSelect().Table("payment_methods").Count(ctx); n != 1 {
		t.Fatalf("%d left, want b's", n)
	}
}
