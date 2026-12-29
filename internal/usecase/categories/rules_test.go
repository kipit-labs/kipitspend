package categories

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func (f *fakeRepo) CategoryRules(context.Context, string) ([]domain.CategoryRule, error) {
	return slices.Clone(f.rules), nil
}

func (f *fakeRepo) AddCategoryRule(_ context.Context, _ string, r domain.CategoryRule) error {
	c, _ := f.GetCategory(ctx, "", r.CategoryID)
	r.Kind, r.Archived = c.Kind, c.Archived
	f.rules = append(f.rules, r)
	return nil
}

func (f *fakeRepo) OrderCategoryRules(_ context.Context, _ string, ids []string) error {
	slices.SortFunc(f.rules, func(a, b domain.CategoryRule) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })
	return nil
}

func (f *fakeRepo) DeleteCategoryRule(_ context.Context, _, id string) error {
	f.rules = slices.DeleteFunc(f.rules, func(r domain.CategoryRule) bool { return r.ID == id })
	return nil
}

func (f *fakeRepo) EachNotedEntry(_ context.Context, _ string, fn func(domain.Entry)) error {
	for _, e := range f.es {
		fn(e)
	}
	return nil
}

func (f *fakeRepo) MoveEntries(_ context.Context, _ string, ms []domain.CategoryMove) (int, error) {
	f.moved = ms
	return len(ms), nil
}

func rulesRepo() *fakeRepo {
	return &fakeRepo{cs: []domain.Category{{ID: "food", Kind: domain.Expense}, {ID: "fun", Kind: domain.Expense},
		{ID: "old", Kind: domain.Expense, Archived: true}, {ID: "other", Kind: domain.Expense, Other: true},
		{ID: "pay", Kind: domain.Income}}}
}

func TestRules(t *testing.T) {
	f := rulesRepo()
	s := NewService(f)
	for _, bad := range [][2]string{{" ", "food"}, {strings.Repeat("é", MaxRuleNote+1), "food"}, {"x", "nope"}, {"x", "old"}} {
		if _, err := s.AddRule(ctx, me, bad[0], bad[1]); !errors.Is(err, ErrRule) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	a, err := s.AddRule(ctx, me, " Cinema ", "fun")
	if err != nil || a.Note != "Cinema" {
		t.Fatalf("added %+v, %v", a, err)
	}
	b, _ := s.AddRule(ctx, me, "bar", "food")
	for _, bad := range [][]string{nil, {a.ID}, {a.ID, a.ID}, {a.ID, "nope"}} {
		if err := s.OrderRules(ctx, me, bad); !errors.Is(err, ErrOrder) {
			t.Errorf("order %v: %v", bad, err)
		}
	}
	if err := s.OrderRules(ctx, me, []string{b.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if rs, _ := s.Rules(ctx, me); len(rs) != 2 || rs[0].ID != b.ID {
		t.Fatalf("ordered %+v", rs)
	}
	if err := s.DeleteRule(ctx, me, a.ID); err != nil || len(f.rules) != 1 {
		t.Fatalf("deleted: %v, %+v", err, f.rules)
	}
	for i := range MaxRules - 1 {
		if _, err := s.AddRule(ctx, me, fmt.Sprint(i), "food"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddRule(ctx, me, "one more", "food"); !errors.Is(err, ErrRule) {
		t.Fatalf("past the limit: %v", err)
	}
}

// What the rules would move: the entries in Other first, none already there nor of the other kind. Only what was shown
// moves.
func TestPast(t *testing.T) {
	f := rulesRepo()
	s := NewService(f)
	if ps, err := s.Past(ctx, me); err != nil || ps == nil || len(ps) != 0 {
		t.Fatalf("no rule: %v, %v", ps, err)
	}
	for _, r := range [][2]string{{"cinema bar", "food"}, {"cinema", "fun"}, {"cinema", "food"}} {
		if _, err := s.AddRule(ctx, me, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
	f.es = []domain.Entry{
		{ID: "1", Kind: domain.Expense, CategoryID: "food", Note: "Cinema"},
		{ID: "2", Kind: domain.Expense, CategoryID: "fun", Note: "cinema"},
		{ID: "3", Kind: domain.Income, CategoryID: "pay", Note: "cinema"},
		{ID: "4", Kind: domain.Expense, CategoryID: "other", Note: "the CINEMA  Bar", Amount: 5, Currency: "EUR", Date: "2026-12-01"},
		{ID: "5", Kind: domain.Expense, CategoryID: "other", Note: "bakery"},
	}
	ps, err := s.Past(ctx, me)
	if err != nil || len(ps) != 2 || ps[0].CategoryMove != (domain.CategoryMove{EntryID: "4", From: "other", To: "food"}) ||
		ps[0].Amount != 5 || ps[1].CategoryMove != (domain.CategoryMove{EntryID: "1", From: "food", To: "fun"}) {
		t.Fatalf("past %+v, %v", ps, err)
	}
	n, err := s.Move(ctx, me, []domain.CategoryMove{ps[1].CategoryMove, {EntryID: "4", From: "other", To: "fun"},
		{EntryID: "5", From: "other", To: "food"}, {EntryID: "1", From: "other", To: "fun"}})
	if err != nil || n != 1 || f.moved[0] != ps[1].CategoryMove {
		t.Fatalf("moved %d %+v, %v", n, f.moved, err)
	}
}

func TestRulesAreEditors(t *testing.T) {
	s := NewService(rulesRepo())
	viewer := domain.Access{Space: domain.Space{ID: "g", Kind: "flat", Role: domain.Viewer}}
	_, add := s.AddRule(ctx, viewer, "x", "food")
	_, past := s.Past(ctx, viewer)
	_, move := s.Move(ctx, viewer, nil)
	for i, err := range []error{add, past, move, s.OrderRules(ctx, viewer, nil), s.DeleteRule(ctx, viewer, "x")} {
		if !domain.IsKind(err, domain.ErrForbidden) {
			t.Errorf("%d: %v", i, err)
		}
	}
}
