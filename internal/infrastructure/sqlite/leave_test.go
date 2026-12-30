package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// accountstest.RunKipitid is the contract of Leave, Left and Rejoin (cmd/kipitspend); these are kipitspend's own.

// Once the app left kipitid, no write of its sync gets in.
func TestSyncAfterLeaving(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	bo, cy := linked(t, s, "bo@b.c", "Bo", "sub-bo"), linked(t, s, "cy@b.c", "Cy", "sub-cy")
	befriend(t, s, ana.ID, bo.ID, false)
	block(t, s, ana.ID, cy.ID)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo", Picture: "p1"}); err != nil {
		t.Fatal(err)
	}
	f := SyncedFriendships{Store: s}
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"UpsertUser":       p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"}),
		"DeleteUser":       p.DeleteUser(ctx, "sub-bo"),
		"RevokeSessions":   p.RevokeSessions(ctx, "sub-bo", "", time.Now()),
		"CreateFriendship": f.CreateFriendship(ctx, social.Friendship{RequesterID: ana.ID, AddresseeID: cy.ID}),
		"AcceptFriendship": f.AcceptFriendship(ctx, ana.ID, bo.ID, time.Now()),
		"DeleteFriendship": f.DeleteFriendship(ctx, ana.ID, bo.ID),
		"CreateBlock":      f.CreateBlock(ctx, social.Block{BlockerID: ana.ID, BlockedID: bo.ID}),
		"DeleteBlock":      f.DeleteBlock(ctx, ana.ID, cy.ID),
		"SetCursor":        p.SetCursor(ctx, client.Cursor{Epoch: "e", Seq: 1}),
	} {
		if !errors.Is(err, accounts.ErrLeftKipitid) {
			t.Errorf("%s = %v", what, err)
		}
	}
	// Kipitid's pictures are gone with it; a block holds.
	if u, err := s.GetUser(ctx, bo.ID); err != nil || u.Picture != "" || u.AvatarID != "" {
		t.Errorf("bo's picture = %q, avatar %q, %v", u.Picture, u.AvatarID, err)
	}
	if blocked, _, err := s.BlocksBetween(ctx, ana.ID, cy.ID); err != nil || !blocked {
		t.Errorf("ana's block of cy = %v, %v", blocked, err)
	}
}

// Back at kipitid, an account with a password of its own keeps who it was there until it links again: that signs no
// one in, and isn't kipitid's. Deleting the account deletes it, where a linked one leaves kipitid's person.
func TestKeptIdentityIsNoLink(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	boss := linked(t, s, "boss@b.c", "Boss", "sub-boss")
	bo := linked(t, s, "bo@b.c", "Bo", "sub-bo")
	for _, err := range []error{s.Leave(ctx, idp, boss.ID), s.UpdatePassword(ctx, bo.ID, "h"), s.Rejoin(ctx, idp)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// Bo links another provider and loses the password: the kept identity is no other way in.
	other, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: bo.ID, Issuer: "https://other.example", Subject: "bo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("unlinking the last way in: %v", err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); err != nil {
		t.Fatal(err)
	}

	owner, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "owner@b.c", Groups: []string{accounts.GroupAdmin}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveUser(ctx, boss.ID); err != nil { // linked: kipitid's person stays
		t.Fatal(err)
	}
	if u, err := s.GetUser(ctx, boss.ID); err != nil || u.Email != "" {
		t.Errorf("boss = %+v, %v", u, err)
	}
	if err := s.LeaveUser(ctx, bo.ID); err != nil { // not linked: deleted
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo after deleting his account: %v", err)
	}
	if u, err := s.GetUser(ctx, owner.ID); err != nil || !u.IsAdmin() {
		t.Errorf("owner = %+v, %v", u, err)
	}
}

// Someone new whose sign-in the leave overtook holds their subject at the issuer: coming back leaves the one kept for
// it alone, rather than fail every start.
func TestRejoinBesideARacedSignIn(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	late := linked(t, s, "late@b.c", "Late", "sub-ana")
	if err := s.Rejoin(ctx, idp); err != nil {
		t.Fatal(err)
	}
	for issuer, id := range map[string]string{idp: late.ID, accounts.LeftIssuer(idp): ana.ID} {
		if i, err := s.GetIdentity(ctx, issuer, "sub-ana"); err != nil || i.UserID != id {
			t.Errorf("sub-ana at %s = %+v, %v", issuer, i, err)
		}
	}
}

// Whom kipitid's sync made for someone with an account here (their first link, or back at a kipitid the app left) may
// be in shared spaces: those become the account's when it links, and when the app leaves before it did.
func TestSharedSpacesFollowThePerson(t *testing.T) {
	for _, how := range []string{"linking", "leaving again"} {
		t.Run(how, func(t *testing.T) {
			ctx := context.Background()
			s := newStore(t)
			p := s.People(idp)
			ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
			for _, err := range []error{s.Leave(ctx, idp, ana.ID), s.UpdatePassword(ctx, bo.ID, "h"), s.Rejoin(ctx, idp),
				p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"})} {
				if err != nil {
					t.Fatal(err)
				}
			}
			beside, err := p.UserID(ctx, "sub-bo")
			if err != nil || beside == bo.ID {
				t.Fatalf("beside bo: %q, %v", beside, err)
			}
			group := func(members ...domain.Member) domain.Group {
				t.Helper()
				g, err := s.CreateGroup(ctx, ana.ID, domain.Group{Name: "G", Kind: "trip", Currency: "EUR",
					Members: append([]domain.Member{{UserID: ana.ID, Role: domain.Owner, Weight: 1}}, members...)}, nil)
				if err != nil {
					t.Fatal(err)
				}
				return g
			}
			one := group(domain.Member{UserID: beside, Role: domain.Viewer, Weight: 4})
			both := group(domain.Member{UserID: beside, Role: domain.Editor, Weight: 1}, domain.Member{UserID: bo.ID, Role: domain.Viewer, Weight: 1})
			if how == "linking" {
				err = s.HandOver(ctx, accounts.ExternalIdentity{UserID: bo.ID, Issuer: idp, Subject: "sub-bo"})
			} else {
				err = s.Leave(ctx, idp, ana.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			g, err := s.GetGroup(ctx, bo.ID, one.ID)
			if err != nil {
				t.Fatalf("bo isn't in the space: %v", err)
			}
			if m := g.Members[1]; m.ID != one.Members[1].ID || m.UserID != bo.ID || m.Role != domain.Viewer || m.Weight != 4 {
				t.Errorf("bo's member = %+v", m)
			}
			// A member of both: one stays as a guest, whose entries the space keeps.
			if g, err = s.GetGroup(ctx, bo.ID, both.ID); err != nil || len(g.Members) != 3 || g.Members[1].UserID != "" || g.Members[2].UserID != bo.ID {
				t.Errorf("the space with both = %+v, %v", g.Members, err)
			}
			if _, err := s.GetUser(ctx, bo.ID); err != nil {
				t.Error(err)
			}
			if sp, err := s.ListSpaces(ctx, bo.ID); err != nil || len(sp) != 3 {
				t.Errorf("bo's spaces = %+v, %v", sp, err)
			}
		})
	}
}
