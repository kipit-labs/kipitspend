package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A group's rules are its members' alone, in order, one default at most; deleting one leaves the entries it shared
// with their shares, and no rule.
func TestRules(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c")
	g, err := s.CreateGroup(ctx, ana.ID, domain.Group{Name: "Family", Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: ana.ID, Name: ana.Name, Role: domain.Owner, Weight: 1}, {Name: "Mum", Weight: 1}}},
		[]domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "utensils", Colour: "#fff"}})
	if err != nil {
		t.Fatal(err)
	}
	if rs, err := s.Rules(ctx, ana.ID, g.ID); err != nil || len(rs) != 0 {
		t.Fatalf("no rules: %v, %v", rs, err)
	}
	meals := domain.Rule{ID: ids.New(), Name: "Meals", Brackets: []domain.Bracket{{UpTo: 2500, BP: 5000}, {BP: 10000}}, Default: true}
	half := domain.Rule{ID: ids.New(), Name: "Half", Brackets: []domain.Bracket{{BP: 5000}}}
	for _, r := range []domain.Rule{meals, half} {
		if _, err := s.PutRule(ctx, ana.ID, g.ID, r); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := s.Rules(ctx, ana.ID, g.ID)
	if err != nil || len(rs) != 2 || rs[0].Name != "Meals" || !rs[0].Default || rs[0].Brackets[0] != meals.Brackets[0] || rs[1].Default {
		t.Fatalf("rules %+v, %v", rs, err)
	}
	half.Default = true
	if _, err := s.PutRule(ctx, ana.ID, g.ID, half); err != nil {
		t.Fatal(err)
	}
	if rs, _ := s.Rules(ctx, ana.ID, g.ID); rs[0].Default || !rs[1].Default || rs[1].Name != "Half" {
		t.Fatalf("one default: %+v", rs)
	}

	// Someone not a member reads and changes nothing, and no group takes another's rule.
	if _, err := s.Rules(ctx, bo.ID, g.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo reads: %v", err)
	}
	if _, err := s.PutRule(ctx, bo.ID, g.ID, half); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo writes: %v", err)
	}
	if err := s.DeleteRule(ctx, bo.ID, g.ID, half.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo deletes: %v", err)
	}
	other, err := s.CreateGroup(ctx, bo.ID, domain.Group{Name: "Bo's", Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: bo.ID, Name: bo.Name, Role: domain.Owner, Weight: 1}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutRule(ctx, bo.ID, other.ID, half); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo takes ana's rule: %v", err)
	}

	cs, _ := s.GroupCategories(ctx, ana.ID, g.ID)
	now := time.Now()
	e := domain.GroupEntry{ID: ids.New(), Kind: domain.Spent, Date: "2027-01-15", Amount: 4000, CategoryID: cs[0].ID,
		MemberID: g.Members[0].ID, RuleID: meals.ID, CreatedAt: now, UpdatedAt: now,
		Shares: []domain.Share{{MemberID: g.Members[0].ID, Amount: 1250}, {MemberID: g.Members[1].ID, Amount: 2750}}}
	if _, err := s.PutGroupEntry(ctx, ana.ID, g.ID, e); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetGroupEntry(ctx, ana.ID, g.ID, e.ID); got.RuleID != meals.ID {
		t.Fatalf("entry's rule %q", got.RuleID)
	}
	if err := s.DeleteRule(ctx, ana.ID, g.ID, meals.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRule(ctx, ana.ID, g.ID, meals.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted twice: %v", err)
	}
	es, _ := s.ListGroupEntries(ctx, ana.ID, g.ID)
	if len(es) != 1 || es[0].RuleID != "" || es[0].Shares[1].Amount != 2750 {
		t.Fatalf("after the rule went: %+v", es)
	}
}
