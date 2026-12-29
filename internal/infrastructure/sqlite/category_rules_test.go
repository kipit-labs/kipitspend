package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A space's rules are its own, in their order, and go with their category. Entries move only from where they were.
func TestCategoryRules(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"},
		{Kind: domain.Expense, Name: "Fun", Icon: "x", Colour: "#a3e635", Position: 1, Archived: true}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	food, fun := cs[0], cs[1]
	r1, r2 := domain.CategoryRule{ID: ids.New(), Note: "Bar", CategoryID: food.ID}, domain.CategoryRule{ID: ids.New(), Note: "Ciné", CategoryID: fun.ID}
	for _, r := range []domain.CategoryRule{r1, r2} {
		if err := s.AddCategoryRule(ctx, a.ID, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.OrderCategoryRules(ctx, a.ID, []string{r2.ID, r1.ID}); err != nil {
		t.Fatal(err)
	}
	r1.Kind, r2.Kind, r2.Archived = domain.Expense, domain.Expense, true
	if rs, err := s.CategoryRules(ctx, a.ID); err != nil || len(rs) != 2 || rs[0] != r2 || rs[1] != r1 {
		t.Fatalf("rules %+v, %v", rs, err)
	}
	if rs, err := s.CategoryRules(ctx, b.ID); err != nil || rs == nil || len(rs) != 0 {
		t.Fatalf("b's rules %+v, %v", rs, err)
	}
	if err := s.DeleteCategoryRule(ctx, b.ID, r1.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("b deletes a's: %v", err)
	}
	if err := s.OrderCategoryRules(ctx, b.ID, []string{r1.ID}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("b orders a's: %v", err)
	}

	es := []domain.Entry{entry(food, "2026-12-01", 100, "bar"), entry(food, "2026-12-02", 200, "ciné"), entry(food, "2026-12-03", 300, "")}
	if err := s.AddEntries(ctx, a.ID, es); err != nil {
		t.Fatal(err)
	}
	var noted []string
	if err := s.EachNotedEntry(ctx, a.ID, func(e domain.Entry) { noted = append(noted, e.Note+e.CategoryID) }); err != nil ||
		len(noted) != 2 || noted[0] != "ciné"+food.ID {
		t.Fatalf("noted %v, %v", noted, err)
	}
	moves := []domain.CategoryMove{{EntryID: es[1].ID, From: food.ID, To: fun.ID}, {EntryID: es[0].ID, From: fun.ID, To: food.ID}}
	if n, err := s.MoveEntries(ctx, b.ID, moves); err != nil || n != 0 {
		t.Fatalf("b moves %d of a's, %v", n, err)
	}
	if n, err := s.MoveEntries(ctx, a.ID, moves); err != nil || n != 1 {
		t.Fatalf("moved %d, %v", n, err)
	}
	if e, _ := s.GetEntry(ctx, a.ID, es[1].ID); e.CategoryID != fun.ID || !e.UpdatedAt.After(es[1].UpdatedAt) {
		t.Fatalf("moved entry %+v", e)
	}

	if err := s.DeleteCategoryRule(ctx, a.ID, r1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM categories WHERE id = ?", fun.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.db.NewSelect().Table("category_rules").Count(ctx); err != nil || n != 0 {
		t.Fatalf("%d rules left without their category, %v", n, err)
	}
}
