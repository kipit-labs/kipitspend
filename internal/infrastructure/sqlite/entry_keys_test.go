package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// A key is used once in its space, kept when its entry goes, and free when the entry wasn't stored.
func TestEntryKeys(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	e := entry(cs[0], "2026-12-01", 300, "coffee")
	e.Key = ids.New()

	bad := e
	bad.CategoryID = "nope"
	if _, err := s.PutEntry(ctx, a.ID, bad); err == nil {
		t.Fatal("stored in no category")
	}
	if _, err := s.EntryOfKey(ctx, a.ID, e.Key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a key without its entry: %v", err)
	}
	if _, err := s.PutEntry(ctx, a.ID, e); err != nil {
		t.Fatal(err)
	}
	twice := e
	twice.ID = ids.New()
	if _, err := s.PutEntry(ctx, a.ID, twice); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("the key again: %v", err)
	}
	if es, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10); len(es) != 1 {
		t.Fatalf("stored %+v", es)
	}
	if _, err := s.EntryOfKey(ctx, b.ID, e.Key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("in b's space: %v", err)
	}
	if err := s.DeleteEntry(ctx, a.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if id, err := s.EntryOfKey(ctx, a.ID, e.Key); err != nil || id != e.ID {
		t.Fatalf("once deleted %q, %v", id, err)
	}

	g, err := s.CreateGroup(ctx, a.ID, domain.Group{Name: "Home", Kind: domain.Couple, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: a.ID, Name: a.Name, Role: domain.Owner, Weight: 1}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	put := domain.GroupEntry{ID: ids.New(), Kind: domain.PutIn, Date: "2027-01-16", Amount: 300, MemberID: g.Members[0].ID,
		CreatedBy: a.ID, CreatedAt: time.Now(), UpdatedAt: time.Now(), Key: e.Key}
	if _, err := s.PutGroupEntry(ctx, a.ID, g.ID, put); err != nil {
		t.Fatal(err)
	}
	put.ID = ids.New()
	if _, err := s.PutGroupEntry(ctx, a.ID, g.ID, put); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("the key again in the group: %v", err)
	}
	if err := s.DeleteGroup(ctx, a.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EntryOfKey(ctx, g.ID, e.Key); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the group's keys outlive it: %v", err)
	}
}
