package groups

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

var errDisk = errors.New("disk full")

// world is a group and its entries in memory; fail names the method that fails with errDisk.
type world struct {
	domain.GroupRepository
	domain.GroupEntryRepository
	domain.LinkRepository
	g     domain.Group
	es    []domain.GroupEntry
	rules []domain.Rule
	links []storedLink
	fail  string
}

func (w *world) err(m string) error {
	if w.fail == m {
		return errDisk
	}
	return nil
}

func (w *world) GetGroup(context.Context, string, string) (domain.Group, error) {
	return w.g, w.err("GetGroup")
}
func (w *world) GroupCategories(context.Context, string, string) ([]domain.Category, error) {
	return []domain.Category{{ID: "food", Kind: domain.Expense}}, w.err("GroupCategories")
}
func (w *world) ListGroupEntries(context.Context, string, string) ([]domain.GroupEntry, error) {
	return w.es, w.err("ListGroupEntries")
}
func (w *world) GetGroupEntry(_ context.Context, _, _, id string) (domain.GroupEntry, error) {
	if i := slices.IndexFunc(w.es, func(e domain.GroupEntry) bool { return e.ID == id }); i >= 0 {
		return w.es[i], nil
	}
	return domain.GroupEntry{}, domain.ErrNotFound
}
func (w *world) PutGroupEntry(_ context.Context, _, _ string, e domain.GroupEntry) (domain.GroupEntry, error) {
	if err := w.err("PutGroupEntry"); err != nil {
		return domain.GroupEntry{}, err
	}
	w.es = append(slices.DeleteFunc(w.es, func(o domain.GroupEntry) bool { return o.ID == e.ID }), e)
	return e, nil
}

// EntryOfKey is the entry whose key it is: world keeps no deleted one's.
func (w *world) EntryOfKey(_ context.Context, _, key string) (string, error) {
	if i := slices.IndexFunc(w.es, func(e domain.GroupEntry) bool { return e.Key == key }); i >= 0 {
		return w.es[i].ID, nil
	}
	return "", domain.ErrNotFound
}

func newWorld() (*Service, *world) {
	w := &world{g: domain.Group{ID: "g", Name: "Home", Currency: "EUR", Members: []domain.Member{
		{ID: "m-ana", UserID: "ana", Role: domain.Owner, Weight: 3}, {ID: "m-bo", UserID: "bo", Role: domain.Editor, Weight: 2},
		{ID: "m-sam", Name: "Sam", Weight: 1}}}}
	return NewService(Repos{Groups: w, Entries: w, Links: w}, clock{time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)}, false), w
}

// An entry names members of the group and the kind's fields only; a spent one is for some members or all.
func TestCheckEntry(t *testing.T) {
	s, w := newWorld()
	base := EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 600, CategoryID: "food"}
	for want, in := range map[string]func(EntryInput) EntryInput{
		"kind":       func(i EntryInput) EntryInput { i.Kind = "gift"; return i },
		"date":       func(i EntryInput) EntryInput { i.Date = ""; return i },
		"note":       func(i EntryInput) EntryInput { i.Note = strings.Repeat("x", 201); return i },
		"memberId":   func(i EntryInput) EntryInput { i.MemberID = "nobody"; return i },
		"categoryId": func(i EntryInput) EntryInput { i.CategoryID = "rent"; return i },
		"for":        func(i EntryInput) EntryInput { i.For = []string{"m-ana", "m-ana"}; return i },
	} {
		_, err := s.AddEntry(ctx, anaIn, in(base))
		var ce *domain.Error
		if !errors.As(err, &ce) || ce.Code != "invalid_group_entry" || ce.Params["field"] != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.PutIn, Date: "2027-01-15"}); err == nil {
		t.Error("no amount")
	}
	for _, in := range []EntryInput{
		{Kind: domain.Transfer, Date: "2027-01-15", Amount: 1, MemberID: "m-ana", ToMemberID: "m-ana"},
		{Kind: domain.Transfer, Date: "2027-01-15", Amount: 1},
	} {
		if _, err := s.AddEntry(ctx, anaIn, in); err == nil {
			t.Errorf("transfer %+v", in)
		}
	}

	e, err := s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 5, MemberID: "m-sam",
		CategoryID: "food", ToMemberID: "m-bo", For: []string{"m-ana"}})
	if err != nil || e.CategoryID != "" || e.ToMemberID != "" || e.Shares != nil {
		t.Fatalf("a put-in keeps its own fields only: %+v, %v", e, err)
	}
	e, err = s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 600, CategoryID: "food", For: []string{"m-bo", "m-ana"}})
	if err != nil || len(e.Shares) != 2 || e.Shares[0] != (domain.Share{MemberID: "m-ana", Amount: 360}) {
		t.Fatalf("shares by weight, in the members' order: %+v, %v", e.Shares, err)
	}
	if _, err := s.PutEntry(ctx, anaIn, "nope", base); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("editing no entry: %v", err)
	}
	if _, err := s.PutEntry(ctx, anaIn, e.ID, base); err != nil || len(w.es) != 2 {
		t.Fatalf("edit: %v, %d entries", err, len(w.es))
	}
}

// A failing store fails the call.
func TestEntriesStoreFails(t *testing.T) {
	for _, m := range []string{"GetGroup", "GroupCategories", "PutGroupEntry"} {
		s, w := newWorld()
		w.fail = m
		_, err1 := s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 1, CategoryID: "food", MemberID: "m-ana"})
		_, err2 := s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 1, MemberID: "m-bo"})
		if !errors.Is(err1, errDisk) && !errors.Is(err2, errDisk) {
			t.Errorf("%s: %v, %v", m, err1, err2)
		}
	}
	for _, m := range []string{"GetGroup", "ListGroupEntries"} {
		s, w := newWorld()
		w.fail = m
		if _, err := s.Entries(ctx, anaIn, ""); !errors.Is(err, errDisk) {
			t.Errorf("entries, %s: %v", m, err)
		}
	}
}

// A template is checked as a spent entry an editor adds, nothing stored; a viewer can't make one.
func TestCheckTemplate(t *testing.T) {
	s, w := newWorld()
	in := EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 600, CategoryID: "food", MemberID: "m-bo"}
	if e, err := s.CheckTemplate(ctx, anaIn, in); err != nil || e.MemberID != "m-bo" || len(e.Shares) != 3 || len(w.es) != 0 {
		t.Fatalf("checked %+v, %v, stored %d", e, err, len(w.es))
	}
	var ce *domain.Error
	if _, err := s.CheckTemplate(ctx, anaIn, EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 1}); !errors.As(err, &ce) || ce.Params["field"] != "kind" {
		t.Errorf("put in: %v", err)
	}
	if _, err := s.CheckTemplate(ctx, access("g", domain.Viewer), in); !errors.Is(err, domain.ErrRole) {
		t.Errorf("viewer: %v", err)
	}
	w.fail = "GetGroup"
	if _, err := s.CheckTemplate(ctx, anaIn, in); err == nil {
		t.Error("store failed")
	}
}

// An entry sent again with its key is the one added the first time; one another account typed is refused.
func TestAddEntryOnce(t *testing.T) {
	s, w := newWorld()
	in := EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 5, MemberID: "m-ana", Sent: entries.Sent{Key: ids.New(), By: "ana"}}
	first, err := s.AddEntry(ctx, anaIn, in)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.AddEntry(ctx, anaIn, in); err != nil || again.ID != first.ID || len(w.es) != 1 {
		t.Fatalf("again %+v, %v, %d stored", again, err, len(w.es))
	}
	in.Sent = entries.Sent{Key: ids.New(), By: "bo"}
	if _, err := s.AddEntry(ctx, anaIn, in); !errors.Is(err, entries.ErrOtherAccount) || len(w.es) != 1 {
		t.Fatalf("bo's, sent by ana: %v", err)
	}
}
