package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func TestFriendships(t *testing.T) {
	socialtest.Run(t, func(t *testing.T) socialtest.Fixture {
		s := newStore(t)
		return socialtest.Fixture{Repo: s, NewPerson: func(name string, _ social.Visibility) string { return linked(t, s, name+"@b.c", name, name).ID }}
	})
}

// befriend makes a ask b, and b accept when accepted.
func befriend(t *testing.T, s *Store, a, b string, accepted bool) {
	t.Helper()
	if err := s.CreateFriendship(t.Context(), social.Friendship{RequesterID: a, AddresseeID: b, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if accepted {
		if err := s.AcceptFriendship(t.Context(), a, b, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

// Friends are those who accepted, whoever asked, but for the banned, here or at kipitid.
func TestListFriends(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana").ID
	ids := map[string]string{}
	for _, name := range []string{"zoe", "Bo", "asked", "asking", "stranger", "banned", "banned-there"} {
		ids[name] = linked(t, s, name+"@b.c", name, "sub-"+name).ID
	}
	befriend(t, s, ana, ids["zoe"], true)
	befriend(t, s, ids["Bo"], ana, true)
	befriend(t, s, ana, ids["asked"], false)
	befriend(t, s, ids["asking"], ana, false)
	befriend(t, s, ids["stranger"], ids["zoe"], true)
	befriend(t, s, ana, ids["banned"], true)
	befriend(t, s, ana, ids["banned-there"], true)
	if _, err := s.db.ExecContext(ctx, "UPDATE users SET banned_at = ? WHERE id = ?", now(), ids["banned"]); err != nil {
		t.Fatal(err)
	}
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-banned-there", Name: "x", Banned: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListFriends(ctx, ana)
	if err != nil || len(got) != 2 || got[0] != (domain.Person{ID: ids["Bo"], Name: "Bo"}) || got[1].ID != ids["zoe"] {
		t.Errorf("friends = %+v, %v", got, err)
	}
	if got, err := s.ListFriends(ctx, ids["asked"]); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no friends = %#v, %v", got, err)
	}
}

// A link moves the friendships of the person the sync made onto the account, whichever side asked.
func TestHandOverFriendships(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K"}); err != nil {
		t.Fatal(err)
	}
	person, _ := bySubject(s, "sub-ana")
	bo, cy, ana := newOwner(t, s, "bo@b.c").ID, newOwner(t, s, "cy@b.c").ID, newOwner(t, s, "ana@b.c").ID
	befriend(t, s, person.ID, bo, true)
	befriend(t, s, cy, person.ID, false)
	if err := s.HandOver(ctx, accounts.ExternalIdentity{UserID: ana, Issuer: idp, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	if f, err := s.GetFriendship(ctx, ana, bo); err != nil || !f.Accepted || f.RequesterID != ana {
		t.Errorf("with bo = %+v, %v", f, err)
	}
	if f, err := s.GetFriendship(ctx, ana, cy); err != nil || f.Accepted || f.RequesterID != cy || f.AddresseeID != ana {
		t.Errorf("with cy = %+v, %v", f, err)
	}
}

// Leaving kipitspend keeps the friendships: they are kipitid's, and the person stays in its world.
func TestLeaveUserKeepsFriendships(t *testing.T) {
	ctx := t.Context()
	s := newStore(t)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
	befriend(t, s, ana.ID, bo.ID, true)
	if err := s.LeaveUser(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if f, err := s.GetFriendship(ctx, bo.ID, ana.ID); err != nil || !f.Accepted {
		t.Errorf("friendship = %+v, %v", f, err)
	}
	if err := s.People(idp).DeleteUser(ctx, "sub-ana"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetFriendship(ctx, bo.ID, ana.ID); !errors.Is(err, social.ErrNotFound) {
		t.Errorf("after the deletion: %v", err)
	}
}

// A database synced before kipitspend kept friendships takes a snapshot next, and until then doesn't say they are all
// here; its cursor still says it holds kipitid's people. One that never knew kipitid gets no cursor.
func TestMigrateToFriendships(t *testing.T) {
	for _, connected := range []bool{true, false} {
		ctx := context.Background()
		path, db := migratedBefore(t, "00016")
		if connected {
			if _, err := db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('kipitid_cursor', '{"Epoch":"e1","Seq":42}')`); err != nil {
				t.Fatal(err)
			}
		}
		_ = db.Close()
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		if c, err := s.People(idp).Cursor(ctx); err != nil || c.Epoch != "" || (c != client.Cursor{}) != connected {
			t.Errorf("connected %v: cursor = %+v, %v", connected, c, err)
		}
		if ok, err := s.FriendsSynced(ctx); ok || err != nil {
			t.Errorf("synced already: %v, %v", ok, err)
		}
		if err := s.People(idp).SetCursor(ctx, client.Cursor{Epoch: "e1", Seq: 43}); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.FriendsSynced(ctx); !ok || err != nil {
			t.Errorf("not synced after a sync: %v, %v", ok, err)
		}
	}
}
