package sqlite

import (
	"context"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// One limit per category and one overall, replaced in place, removed at 0, the owner's alone.
func TestBudgets(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	food := cs[0].ID
	for _, set := range []domain.Budget{{MonthLimit: 100}, {MonthLimit: 200}, {CategoryID: food, MonthLimit: 50}, {CategoryID: food, MonthLimit: 60}} {
		if err := s.SetBudget(ctx, a.ID, set); err != nil {
			t.Fatal(err)
		}
	}
	list := func(owner string) []domain.Budget {
		t.Helper()
		bs, err := s.ListBudgets(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return bs
	}
	if got := list(a.ID); !slices.Equal(got, []domain.Budget{{MonthLimit: 200}, {CategoryID: food, MonthLimit: 60}}) {
		t.Fatalf("budgets %+v", got)
	}
	if got := list(b.ID); len(got) != 0 {
		t.Fatalf("b sees %+v", got)
	}
	if err := s.SetBudget(ctx, b.ID, domain.Budget{CategoryID: food}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(ctx, a.ID, domain.Budget{}); err != nil {
		t.Fatal(err)
	}
	if got := list(a.ID); !slices.Equal(got, []domain.Budget{{CategoryID: food, MonthLimit: 60}}) {
		t.Fatalf("after removing overall %+v", got)
	}
	if err := s.DeleteUser(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.db.NewSelect().Table("budgets").Count(ctx); n != 0 {
		t.Fatalf("%d left", n)
	}
}
