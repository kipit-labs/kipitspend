package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// A group is its members' alone; a person who leaves, or deletes their account, stays a guest by name, and a group
// nobody of this instance is left in goes.
func TestGroups(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newOwner(t, s, "ana@b.c"), newOwner(t, s, "bo@b.c"), newOwner(t, s, "cy@b.c")
	g, err := s.CreateGroup(ctx, ana.ID, domain.Group{Name: "Lisbon", Kind: domain.Trip, Currency: "EUR", Starts: "2027-05-14",
		CreatedAt: time.Now(), Members: []domain.Member{
			{UserID: ana.ID, Name: ana.Name, Weight: 1}, {UserID: bo.ID, Name: bo.Name, Weight: 2}, {Name: "Sam", Weight: 1}}},
		[]domain.GroupCategory{{Name: "Food", Icon: "utensils", Colour: "#fff"}, {Name: "Other", Icon: "x", Colour: "#000", Position: 1}})
	if err != nil || g.ID == "" || len(g.Members) != 3 || g.Members[1].Weight != 2 || g.Members[2].UserID != "" || g.Starts != "2027-05-14" {
		t.Fatalf("created %+v, %v", g, err)
	}
	if _, err := s.CreateGroup(ctx, cy.ID, domain.Group{Name: "Not mine", Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: ana.ID, Name: ana.Name, Weight: 1}}}, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a group cy isn't in: %v", err)
	}
	if list, _ := s.ListGroups(ctx, cy.ID); len(list) != 0 {
		t.Fatalf("cy lists %+v", list)
	}
	if list, _ := s.ListGroups(ctx, bo.ID); len(list) != 1 || list[0].Members[0].Name != ana.Name {
		t.Fatalf("bo lists %+v", list)
	}

	// Someone not a member reads and changes nothing.
	if _, err := s.GetGroup(ctx, cy.ID, g.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cy reads: %v", err)
	}
	g.Name = "Hijacked"
	for what, err := range map[string]error{
		"update":     s.UpdateGroup(ctx, cy.ID, g),
		"delete":     s.DeleteGroup(ctx, cy.ID, g.ID),
		"leave":      s.LeaveGroup(ctx, cy.ID, g.ID),
		"set mine":   s.SetMine(ctx, cy.ID, g.ID, domain.Mine{Rate: "1"}),
		"remove":     s.RemoveMember(ctx, cy.ID, g.ID, g.Members[2].ID),
		"update one": s.UpdateMember(ctx, cy.ID, g.ID, g.Members[2]),
	} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("cy's %s: %v", what, err)
		}
	}
	if _, err := s.AddMember(ctx, cy.ID, g.ID, domain.Member{UserID: cy.ID, Name: "Cy", Weight: 1}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cy adds themself: %v", err)
	}
	if _, err := s.GroupCategories(ctx, cy.ID, g.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cy's categories: %v", err)
	}
	if cs, _ := s.GroupCategories(ctx, bo.ID, g.ID); len(cs) != 2 || cs[1].Name != "Other" {
		t.Fatalf("categories %+v", cs)
	}

	if _, err := s.AddMember(ctx, bo.ID, g.ID, domain.Member{UserID: ana.ID, Name: ana.Name, Weight: 1}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("ana twice: %v", err)
	}
	cyIn, err := s.AddMember(ctx, bo.ID, g.ID, domain.Member{UserID: cy.ID, Name: cy.Name, Weight: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMine(ctx, cy.ID, g.ID, domain.Mine{Rate: "1.1"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Mine(ctx, cy.ID, g.ID); m.Rate != "1.1" {
		t.Fatalf("cy's own %+v", m)
	}
	if got, _ := s.GetGroup(ctx, ana.ID, g.ID); len(got.Members) != 4 || got.Members[3].ID != cyIn.ID {
		t.Fatalf("after adding cy %+v", got.Members)
	}

	// Cy leaves, Bo deletes his account: both stay by name. Ana leaving too ends the group.
	if err := s.LeaveGroup(ctx, cy.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetGroup(ctx, ana.ID, g.ID)
	if err != nil || got.Members[1].UserID != "" || got.Members[1].Name != bo.Name || got.Members[3].UserID != "" || got.Members[3].Name != cy.Name {
		t.Fatalf("after leaving %+v, %v", got.Members, err)
	}
	if _, err := s.Mine(ctx, cy.ID, g.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cy's own after leaving: %v", err)
	}
	if err := s.LeaveGroup(ctx, ana.ID, g.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.NewSelect().Table("pots").ColumnExpr("count(*)").Scan(ctx, &n); err != nil || n != 0 {
		t.Fatalf("%d groups left, %v", n, err)
	}

	// Deleting the last person of a group deletes it.
	solo, _ := s.CreateGroup(ctx, cy.ID, domain.Group{Name: "Solo", Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: cy.ID, Name: cy.Name, Weight: 1}, {Name: "Guest", Weight: 1}}}, nil)
	if err := s.DeleteUser(ctx, cy.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.db.NewSelect().Table("pots").ColumnExpr("count(*)").Where("id = ?", solo.ID).Scan(ctx, &n); err != nil || n != 0 {
		t.Fatalf("solo group kept: %d, %v", n, err)
	}

	if people, err := s.ListPeople(ctx); err != nil || len(people) != 1 || people[0].ID != ana.ID {
		t.Fatalf("people %+v, %v", people, err)
	}
}
