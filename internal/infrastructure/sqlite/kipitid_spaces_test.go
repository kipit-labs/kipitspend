package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func synced(s *Store) SyncedSpaces {
	return SyncedSpaces{Store: s, Seed: func(language string) []domain.Category {
		return []domain.Category{{Kind: domain.Expense, Name: "Food " + language, Icon: "x", Colour: "#fff"}}
	}}
}

// theirs is the only shared space user lists.
func theirs(t *testing.T, s *Store, user string) domain.Space {
	t.Helper()
	list, err := s.ListSpaces(context.Background(), user)
	if err != nil || len(list) != 2 {
		t.Fatalf("lists %+v, %v", list, err)
	}
	return list[1]
}

// spend adds an expense paid by member and for them.
func spend(t *testing.T, s *Store, user, group, member string) {
	t.Helper()
	cs, err := s.GroupCategories(context.Background(), user, group)
	if err != nil || len(cs) == 0 {
		t.Fatalf("categories %+v, %v", cs, err)
	}
	if _, err := s.PutGroupEntry(context.Background(), user, group, domain.GroupEntry{ID: "e-" + member, Kind: domain.Spent, Date: "2027-06-12", Amount: 100,
		CategoryID: cs[0].ID, MemberID: member, Shares: []domain.Share{{MemberID: member, Amount: 100}}, CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// A space of kipitid's nobody the app knows is in any more keeps its money, even once an account it had is gone, and is
// whole again for who comes back. Deleted at kipitid, it is the app's own: someone in it owns it.
func TestSyncedSpaceEmptiedAndBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	sp := synced(s)
	ana, bo, cy := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c"), newOwner(t, s, "cy@b.c")
	trip := spaces.Space{ID: "k1", Name: "Vercors", Kind: spaces.Trip, Starts: "2027-06-12", Ends: "2027-06-14", Members: []spaces.Member{
		{PersonID: cy.ID, Role: spaces.Viewer}, {PersonID: bo.ID, Role: spaces.Editor}, {PersonID: ana.ID, Role: spaces.Owner}}}
	for range 2 { // applied twice, it is one
		if err := sp.PutSpace(ctx, trip); err != nil {
			t.Fatal(err)
		}
	}
	here := theirs(t, s, bo.ID)
	if !here.Waiting || here.Role != domain.Editor {
		t.Errorf("new: %+v", here)
	}
	g, err := s.GetGroup(ctx, bo.ID, here.ID)
	if err != nil || g.Monthly || !g.Linked || g.Ends != "2027-06-14" || len(g.Members) != 3 {
		t.Fatalf("new: %+v, %v", g, err)
	}
	boM := g.Members[1].ID
	spend(t, s, bo.ID, g.ID, boM)
	if theirs(t, s, bo.ID).Waiting {
		t.Error("still waiting after an entry")
	}

	if err := sp.EmptySpace(ctx, "k1"); err != nil {
		t.Fatal(err)
	}
	if err := sp.EmptySpace(ctx, "none"); err != nil {
		t.Errorf("emptying none: %v", err)
	}
	if _, err := s.GetGroup(ctx, bo.ID, g.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo still in: %v", err)
	}
	trip.Members = []spaces.Member{{PersonID: ana.ID, Role: spaces.Owner}}
	if err := sp.PutSpace(ctx, trip); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, ana.ID); err != nil { // the last one there
		t.Fatal(err)
	}
	trip.Members = []spaces.Member{{PersonID: cy.ID, Role: spaces.Viewer}, {PersonID: bo.ID, Role: spaces.Editor}}
	if err := sp.PutSpace(ctx, trip); err != nil {
		t.Fatal(err)
	}
	g, err = s.GetGroup(ctx, bo.ID, g.ID)
	if err != nil || len(g.Members) != 3 || g.Members[0].ID != boM || g.Members[0].Role != domain.Editor || g.Members[1].UserID != "" {
		t.Fatalf("back: %+v, %v", g, err)
	}

	if err := sp.UnlinkSpace(ctx, "k1"); err != nil {
		t.Fatal(err)
	}
	g, err = s.GetGroup(ctx, cy.ID, g.ID)
	if err != nil || g.Linked || g.Members[0].Role != domain.Owner || g.Members[2].Role != domain.Viewer {
		t.Fatalf("unlinked: %+v, %v", g, err)
	}
	if es, err := s.ListGroupEntries(ctx, bo.ID, g.ID); err != nil || len(es) != 1 {
		t.Errorf("entries %+v, %v", es, err)
	}
}

// One never used here leaves nothing behind once kipitid deletes it, nor when the app leaves kipitid.
func TestSyncedSpaceNeverUsed(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	sp := synced(s)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	for _, end := range []func() error{
		func() error { return sp.UnlinkSpace(ctx, "k1") },
		func() error { return s.Leave(ctx, idp, ana.ID) },
	} {
		if err := sp.PutSpace(ctx, spaces.Space{ID: "k1", Name: "Vercors", Kind: spaces.Trip,
			Members: []spaces.Member{{PersonID: ana.ID, Role: spaces.Owner}}}); err != nil {
			t.Fatal(err)
		}
		theirs(t, s, ana.ID)
		if err := end(); err != nil {
			t.Fatal(err)
		}
		if list, err := s.ListSpaces(ctx, ana.ID); err != nil || len(list) != 1 {
			t.Errorf("lists %+v, %v", list, err)
		}
	}
	// A server still running after the app left brings nothing back.
	if err := sp.PutSpace(ctx, spaces.Space{ID: "k2", Name: "x", Kind: spaces.Flat, Members: []spaces.Member{{PersonID: ana.ID, Role: spaces.Owner}}}); err == nil {
		t.Error("written after leaving kipitid")
	}
}

// Someone deleting their account here is still in kipitid's spaces: they find them again when they sign in.
func TestSyncedSpaceAfterLeavingApp(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
	if err := synced(s).PutSpace(ctx, spaces.Space{ID: "k1", Name: "Vercors", Kind: spaces.Trip,
		Members: []spaces.Member{{PersonID: ana.ID, Role: spaces.Owner}, {PersonID: bo.ID, Role: spaces.Viewer}}}); err != nil {
		t.Fatal(err)
	}
	was, _ := s.GetGroup(ctx, ana.ID, theirs(t, s, ana.ID).ID)
	for _, u := range []domain.User{ana, bo} {
		if err := s.LeaveUser(ctx, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	g, err := s.GetGroup(ctx, bo.ID, was.ID)
	if err != nil || len(g.Members) != 2 || g.Members[0] != was.Members[0] || g.Members[1] != was.Members[1] {
		t.Errorf("after: %+v, %v\nwas %+v", g, err, was)
	}
}

// Shared spaces from before kipitid's: the app's own, used, with everything they had.
func TestMigrateToKipitidSpaces(t *testing.T) {
	ctx := context.Background()
	path, sqldb := migratedBefore(t, "00025")
	a, b := userBefore(t, sqldb, "a@b.c", "A"), userBefore(t, sqldb, "b@b.c", "B")
	const at = "'2027-01-01T00:00:00Z'"
	for _, q := range []string{
		"INSERT INTO spaces (id, kind, name, currency, budget, created_at) VALUES ('p', 'flat', 'Flat', 'EUR', 900, " + at + ")",
		"INSERT INTO space_members (id, space_id, user_id, name, role, weight, position, created_at) VALUES ('ma', 'p', '" + a + "', 'A', 'owner', 2, 0, " + at +
			"), ('mb', 'p', '" + b + "', 'B', 'editor', 1, 1, " + at + "), ('ms', 'p', NULL, 'Sam', NULL, 1, 2, " + at + ")",
		"INSERT INTO categories (id, space_id, kind, name, name_key, icon, colour, position) VALUES ('food', 'p', 'expense', 'Food', 'food', 'x', '#fff', 0)",
		"INSERT INTO entries (id, space_id, kind, date, amount, currency, home_amount, category_id, created_at, updated_at, member_id) VALUES ('e', 'p', 'expense', '2027-01-02', 900, 'EUR', 900, 'food', " + at + ", " + at + ", 'ma')",
		"INSERT INTO entry_shares VALUES ('e', 'ma', 600), ('e', 'ms', 300)",
	} {
		if _, err := sqldb.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_ = sqldb.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	g, err := s.GetGroup(ctx, b, "p")
	if err != nil || g.Linked || g.Budget != 900 || len(g.Members) != 3 || g.Members[0].Weight != 2 || theirs(t, s, a).Waiting {
		t.Fatalf("the flat %+v, %v", g, err)
	}
	if es, err := s.ListGroupEntries(ctx, a, "p"); err != nil || len(es) != 1 || len(es[0].Shares) != 2 {
		t.Errorf("entries %+v, %v", es, err)
	}
	// The app's own rules still hold: the last owner gone, the next person owns it, then it goes with the last one.
	if err := s.DeleteUser(ctx, a); err != nil {
		t.Fatal(err)
	}
	if g, err = s.GetGroup(ctx, b, "p"); err != nil || g.Members[0].UserID != "" || g.Members[1].Role != domain.Owner {
		t.Errorf("a gone: %+v, %v", g, err)
	}
	if err := s.DeleteUser(ctx, b); err != nil {
		t.Fatal(err)
	}
	if n, err := s.db.NewSelect().Table("entries").Count(ctx); err != nil || n != 0 {
		t.Errorf("%d entries left, %v", n, err)
	}
}
