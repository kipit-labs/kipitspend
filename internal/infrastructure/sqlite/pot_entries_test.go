package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A group's entry keeps its shares and writes its members' own entries at once; another group's id is refused; a
// member an entry names stays; deleting the group takes its entries and the own entries they wrote.
func TestGroupEntries(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c")
	mk := func(user domain.User, name string) domain.Group {
		g, err := s.CreateGroup(ctx, user.ID, domain.Group{Name: name, Kind: domain.Couple, Currency: "EUR", CreatedAt: time.Now(),
			Members: []domain.Member{{UserID: user.ID, Name: user.Name, Weight: 1}, {Name: "Guest", Weight: 1}}},
			[]domain.GroupCategory{{Name: "Food", Icon: "utensils", Colour: "#fff"}})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g, other := mk(ana, "Home"), mk(bo, "Bo's")
	cs, _ := s.GroupCategories(ctx, ana.ID, g.ID)
	if err := s.SeedCategories(ctx, ana.ID, []domain.Category{{Kind: domain.Expense, Name: "Shared", Icon: "x", Colour: "#fff"}}); err != nil {
		t.Fatal(err)
	}
	own, _ := s.ListCategories(ctx, ana.ID)
	now := time.Now()
	e := domain.GroupEntry{ID: ids.New(), Kind: domain.Spent, Date: "2027-01-15", Amount: 1000, CategoryID: cs[0].ID,
		MemberID: g.Members[0].ID, CreatedBy: ana.ID, CreatedAt: now, UpdatedAt: now,
		Shares: []domain.Share{{MemberID: g.Members[0].ID, Amount: 500}, {MemberID: g.Members[1].ID, Amount: 500}}}
	mirror := domain.Mirror{Owner: ana.ID, Entry: domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: e.Date, Amount: 1000,
		Currency: "EUR", HomeAmount: 1000, CategoryID: own[0].ID, CreatedAt: now, UpdatedAt: now}}
	if _, err := s.PutGroupEntry(ctx, ana.ID, g.ID, e, []domain.Mirror{mirror}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroupEntry(ctx, ana.ID, g.ID, e.ID)
	if err != nil || len(got.Shares) != 2 || got.Shares[1].Amount != 500 || got.CreatedBy != ana.ID {
		t.Fatalf("got %+v, %v", got, err)
	}
	if es, _ := s.ListEntries(ctx, ana.ID, domain.EntryFilter{}, 10); len(es) != 1 || es[0].GroupEntryID != e.ID || es[0].GroupID != g.ID {
		t.Fatalf("ana's own %+v", es)
	}

	if _, err := s.PutGroupEntry(ctx, bo.ID, other.ID, e, nil); !errors.Is(err, domain.ErrNotFound) {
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
	if es, _ := s.ListEntries(ctx, ana.ID, domain.EntryFilter{}, 10); len(es) != 0 {
		t.Fatalf("own entries kept %+v", es)
	}
}
