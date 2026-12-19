package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A group's entry keeps its shares, in the space's currency, and stays out of the space's expenses and incomes;
// another group's id is refused; a member an entry names stays; deleting the group takes its entries.
func TestGroupEntries(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c")
	mk := func(user domain.User, name string) domain.Group {
		g, err := s.CreateGroup(ctx, user.ID, domain.Group{Name: name, Kind: domain.Couple, Currency: "EUR", CreatedAt: time.Now(),
			Members: []domain.Member{{UserID: user.ID, Name: user.Name, Role: domain.Owner, Weight: 1}, {Name: "Guest", Weight: 1}}},
			[]domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "utensils", Colour: "#fff"}})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g, other := mk(ana, "Home"), mk(bo, "Bo's")
	cs, _ := s.GroupCategories(ctx, ana.ID, g.ID)
	now := time.Now()
	e := domain.GroupEntry{ID: ids.New(), Kind: domain.Spent, Date: "2027-01-15", Amount: 1000, CategoryID: cs[0].ID,
		MemberID: g.Members[0].ID, CreatedBy: ana.ID, CreatedAt: now, UpdatedAt: now,
		Shares: []domain.Share{{MemberID: g.Members[0].ID, Amount: 500}, {MemberID: g.Members[1].ID, Amount: 500}}}
	put := domain.GroupEntry{ID: ids.New(), Kind: domain.PutIn, Date: "2027-01-16", Amount: 300, MemberID: g.Members[1].ID,
		CreatedBy: ana.ID, CreatedAt: now, UpdatedAt: now}
	for _, e := range []domain.GroupEntry{e, put} {
		if _, err := s.PutGroupEntry(ctx, ana.ID, g.ID, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.GetGroupEntry(ctx, ana.ID, g.ID, e.ID)
	if err != nil || len(got.Shares) != 2 || got.Shares[1].Amount != 500 || got.CreatedBy != ana.ID {
		t.Fatalf("got %+v, %v", got, err)
	}
	if es, _ := s.ListGroupEntries(ctx, ana.ID, g.ID); len(es) != 2 || es[0].Kind != domain.PutIn || es[1].CategoryID != cs[0].ID {
		t.Fatalf("the group's %+v", es)
	}
	if es, _ := s.ListEntries(ctx, g.ID, domain.EntryFilter{}, 10); len(es) != 1 || es[0].Kind != domain.Expense || es[0].HomeAmount != 1000 {
		t.Fatalf("the space's expenses %+v", es)
	}
	if _, err := s.GetEntry(ctx, g.ID, put.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a put in as an expense: %v", err)
	}

	if _, err := s.PutGroupEntry(ctx, bo.ID, other.ID, e); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo puts ana's entry in his group: %v", err)
	}
	if _, err := s.GetGroupEntry(ctx, bo.ID, g.ID, e.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo reads: %v", err)
	}
	if err := s.DeleteGroupEntry(ctx, bo.ID, g.ID, e.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo deletes: %v", err)
	}
	if err := s.RemoveMember(ctx, ana.ID, g.ID, g.Members[1].ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("removing a member with a share: %v", err)
	}

	if err := s.DeleteGroup(ctx, ana.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.NewSelect().Table("entries").ColumnExpr("count(*)").Where("space_id = ?", g.ID).Scan(ctx, &n); err != nil || n != 0 {
		t.Fatalf("%d entries kept, %v", n, err)
	}
}
