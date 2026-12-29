package entries

import (
	"errors"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// An entry sent again with its key is the one added the first time, whatever changed since, never a second one.
func TestAddOnce(t *testing.T) {
	s, f := newService()
	in := lunchIn
	in.Sent = Sent{Key: ids.New(), By: "me"}
	first, err := s.Add(ctx, me, in)
	if err != nil {
		t.Fatal(err)
	}
	f.cs["food"] = domain.Category{ID: "food", Kind: domain.Expense, Archived: true}
	if again, err := s.Add(ctx, me, in); err != nil || again.ID != first.ID || len(f.es) != 1 {
		t.Fatalf("again %+v, %v, %d stored", again, err, len(f.es))
	}
	f.cs["food"] = food
	f.late = true
	if again, err := s.Add(ctx, me, in); err != nil || again.ID != first.ID || len(f.es) != 1 {
		t.Fatalf("twice at once %+v, %v, %d stored", again, err, len(f.es))
	}
	delete(f.es, first.ID)
	if _, err := s.Add(ctx, me, in); !errors.Is(err, ErrDeleted) || len(f.es) != 0 {
		t.Fatalf("deleted since: %v, %d stored", err, len(f.es))
	}
}

// Refused, an entry leaves its key free: the same one is sent again once put right.
func TestAddOnceRefused(t *testing.T) {
	s, f := newService()
	in := lunchIn
	in.Key, in.Amount = ids.New(), 0
	if _, err := s.Add(ctx, me, in); !errors.Is(err, ErrAmount) {
		t.Fatalf("no amount: %v", err)
	}
	in.Amount = 5
	if _, err := s.Add(ctx, me, in); err != nil || len(f.es) != 1 {
		t.Fatalf("put right: %v", err)
	}
	in.Key = "not-an-id"
	if _, err := s.Add(ctx, me, in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad key: %v", err)
	}
	in.Sent = Sent{Key: ids.New(), By: "someone-else"}
	if _, err := s.Add(ctx, me, in); !errors.Is(err, ErrOtherAccount) || len(f.es) != 1 {
		t.Fatalf("another account's: %v", err)
	}
}
