package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A group's links are its members' to make, list and revoke; the link's hash reads the group, its categories, rules
// and entries, while it lives and only that group.
func TestShareLinks(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c")
	mk := func(u domain.User, name string) domain.Group {
		g, err := s.CreateGroup(ctx, u.ID, domain.Group{Name: name, Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
			Members: []domain.Member{{UserID: u.ID, Name: u.Name, Role: domain.Owner, Weight: 1}, {Name: "Mum", Weight: 1}}},
			[]domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "utensils", Colour: "#fff"}})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g, other := mk(ana, "Family"), mk(bo, "Bo's")
	cs, _ := s.GroupCategories(ctx, ana.ID, g.ID)
	now := time.Now().UTC().Truncate(time.Second)
	e := domain.GroupEntry{ID: ids.New(), Kind: domain.Spent, Date: "2027-01-15", Amount: 4000, CategoryID: cs[0].ID, MemberID: g.Members[0].ID,
		CreatedBy: ana.ID, CreatedAt: now, UpdatedAt: now,
		Shares: []domain.Share{{MemberID: g.Members[0].ID, Amount: 1250}, {MemberID: g.Members[1].ID, Amount: 2750}}}
	if _, err := s.PutGroupEntry(ctx, ana.ID, g.ID, e); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutRule(ctx, ana.ID, g.ID, domain.Rule{ID: ids.New(), Name: "Meals", Brackets: []domain.Bracket{{BP: 5000}}}); err != nil {
		t.Fatal(err)
	}

	week := domain.ShareLink{ID: ids.New(), CreatedBy: ana.ID, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, 7)}
	day := domain.ShareLink{ID: ids.New(), CreatedBy: ana.ID, CreatedAt: now.Add(time.Second), ExpiresAt: now.AddDate(0, 0, 1)}
	if err := s.CreateLink(ctx, ana.ID, g.ID, week, []byte("week")); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateLink(ctx, ana.ID, g.ID, day, []byte("day")); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateLink(ctx, bo.ID, g.ID, week, []byte("bo")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo makes one: %v", err)
	}
	ls, err := s.Links(ctx, ana.ID, g.ID, now)
	if err != nil || len(ls) != 2 || ls[0].ID != day.ID || !ls[1].ExpiresAt.Equal(week.ExpiresAt) || ls[1].CreatedBy != ana.ID {
		t.Fatalf("links %+v, %v", ls, err)
	}
	if ls, _ := s.Links(ctx, ana.ID, g.ID, now.AddDate(0, 0, 2)); len(ls) != 1 {
		t.Fatalf("after a day's ended: %+v", ls)
	}
	if _, err := s.Links(ctx, bo.ID, g.ID, now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo lists: %v", err)
	}

	sh, err := s.Shared(ctx, []byte("week"), now)
	if err != nil || sh.Group.ID != g.ID || len(sh.Group.Members) != 2 || len(sh.Categories) != 1 || len(sh.Rules) != 1 ||
		len(sh.Entries) != 1 || sh.Entries[0].Shares[1].Amount != 2750 || !sh.ExpiresAt.Equal(week.ExpiresAt) {
		t.Fatalf("shared %+v, %v", sh, err)
	}
	if _, err := s.Shared(ctx, []byte("day"), now.AddDate(0, 0, 1)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
	if _, err := s.Shared(ctx, []byte("nope"), now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}

	if err := s.DeleteLink(ctx, bo.ID, g.ID, week.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo revokes: %v", err)
	}
	if err := s.DeleteLink(ctx, bo.ID, other.ID, week.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bo revokes through his group: %v", err)
	}
	if err := s.DeleteLink(ctx, ana.ID, g.ID, week.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Shared(ctx, []byte("week"), now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("revoked: %v", err)
	}
	if err := s.DeleteGroup(ctx, ana.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Shared(ctx, []byte("day"), now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("group gone: %v", err)
	}
}
