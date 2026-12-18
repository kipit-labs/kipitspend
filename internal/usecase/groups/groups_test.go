package groups

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c clock) Now() time.Time { return c.t }

// fakeRepo is one group in memory, every caller a member; the methods a test doesn't reach panic.
type fakeRepo struct {
	domain.GroupRepository
	g      domain.Group
	cs     []domain.GroupCategory
	mine   domain.Mine
	people []domain.Person
	err    error // what the next write answers
}

func (f *fakeRepo) ListPeople(context.Context) ([]domain.Person, error) { return f.people, nil }

func (f *fakeRepo) GetGroup(_ context.Context, _, id string) (domain.Group, error) {
	if id != f.g.ID {
		return domain.Group{}, domain.ErrNotFound
	}
	return f.g, nil
}

func (f *fakeRepo) CreateGroup(_ context.Context, _ string, g domain.Group, cs []domain.GroupCategory) (domain.Group, error) {
	g.ID, f.g, f.cs = "g", g, cs
	return g, nil
}

func (f *fakeRepo) UpdateGroup(_ context.Context, _ string, g domain.Group) error {
	f.g = g
	return nil
}

func (f *fakeRepo) AddMember(_ context.Context, _, _ string, m domain.Member) (domain.Member, error) {
	return m, f.err
}

func (f *fakeRepo) UpdateMember(context.Context, string, string, domain.Member) error { return f.err }

func (f *fakeRepo) RemoveMember(context.Context, string, string, string) error { return f.err }

func (f *fakeRepo) SetMine(_ context.Context, _, _ string, m domain.Mine) error {
	f.mine = m
	return nil
}

// fakeEntries is a group without entries.
type fakeEntries struct{ domain.GroupEntryRepository }

func (fakeEntries) ListGroupEntries(context.Context, string, string) ([]domain.GroupEntry, error) {
	return nil, nil
}
func (fakeEntries) SetMirrors(context.Context, string, string, []domain.Entry) error { return nil }

type fakeCategories struct{ domain.CategoryRepository }

func (fakeCategories) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	switch id {
	case "food":
		return domain.Category{ID: id, Kind: domain.Expense}, nil
	case "salary":
		return domain.Category{ID: id, Kind: domain.Income}, nil
	case "old":
		return domain.Category{ID: id, Kind: domain.Expense, Archived: true}, nil
	}
	return domain.Category{}, domain.ErrNotFound
}

var ana = domain.User{Account: accounts.Account{ID: "ana", Name: "Ana", Language: "fr"}, HomeCurrency: "EUR"}

func newService() (*Service, *fakeRepo) {
	f := &fakeRepo{people: []domain.Person{{ID: "ana", Name: "Ana"}, {ID: "bo", Name: "Bo"}}}
	return NewService(Repos{Groups: f, Entries: fakeEntries{}, Categories: fakeCategories{}}, nil,
		clock{time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)}), f
}

func field(t *testing.T, err error, code, want string) {
	t.Helper()
	var ce *domain.Error
	if !errors.As(err, &ce) || ce.Code != code || ce.Params["field"] != want {
		t.Errorf("want %s on %s, got %v", code, want, err)
	}
}

// A group starts with its maker and the others named, guests by a trimmed name, parts 1 unless set; and the group's
// categories in the maker's language.
func TestCreate(t *testing.T) {
	s, f := newService()
	g, err := s.Create(ctx, ana, Input{Name: " Lisbon ", Kind: domain.Trip, Currency: "EUR", Starts: "2027-05-14", Ends: "2027-05-19",
		Weight: 2, Members: []MemberInput{{UserID: "bo"}, {Name: " Sam ", Weight: 3}}})
	if err != nil || g.Name != "Lisbon" || len(g.Members) != 3 {
		t.Fatalf("created %+v, %v", g, err)
	}
	if m := g.Members; m[0].UserID != "ana" || m[0].Weight != 2 || m[1].Name != "Bo" || m[1].Weight != 1 || m[2].Name != "Sam" || m[2].Weight != 3 {
		t.Fatalf("members %+v", m)
	}
	if len(f.cs) == 0 || f.cs[0].Name != "Restaurants" || f.cs[len(f.cs)-1].Name != "Autre" {
		t.Fatalf("categories %+v", f.cs)
	}

	base := Input{Name: "x", Kind: domain.Couple, Currency: "EUR"}
	for want, in := range map[string]func(Input) Input{
		"name":     func(i Input) Input { i.Name = " "; return i },
		"kind":     func(i Input) Input { i.Kind = "pirate"; return i },
		"currency": func(i Input) Input { i.Currency = "XXX"; return i },
		"dates":    func(i Input) Input { i.Starts, i.Ends = "2027-05-19", "2027-05-14"; return i },
		"budget":   func(i Input) Input { i.Budget = -1; return i },
	} {
		_, err := s.Create(ctx, ana, in(base))
		field(t, err, "invalid_group", want)
	}
	_, err = s.Create(ctx, ana, Input{Name: "x", Kind: domain.Couple, Currency: "EUR", Starts: "May 1"})
	field(t, err, "invalid_group", "dates")
	for want, m := range map[string]MemberInput{"userId": {UserID: "nobody"}, "name": {Name: " "}, "weight": {Name: "Sam", Weight: 101}} {
		_, err := s.Create(ctx, ana, Input{Name: "x", Kind: domain.Couple, Currency: "EUR", Members: []MemberInput{m}})
		field(t, err, "invalid_member", want)
	}
	_, err = s.Create(ctx, ana, Input{Name: "x", Kind: domain.Couple, Currency: "EUR", Weight: -1})
	field(t, err, "invalid_member", "weight")
	if _, err := s.Create(ctx, ana, Input{Name: "x", Kind: domain.Couple, Currency: "EUR", Members: []MemberInput{{UserID: "ana"}}}); !errors.Is(err, ErrMemberTaken) {
		t.Errorf("ana twice: %v", err)
	}
	many := make([]MemberInput, MaxMembers)
	for i := range many {
		many[i] = MemberInput{Name: "guest"}
	}
	_, err = s.Create(ctx, ana, Input{Name: "x", Kind: domain.Couple, Currency: "EUR", Members: many})
	field(t, err, "invalid_member", "members")
}

// Closing a group stamps it once; reopening clears it. Its currency never changes.
func TestUpdate(t *testing.T) {
	s, f := newService()
	f.g = domain.Group{ID: "g", Name: "Flat", Kind: domain.Flat, Currency: "EUR"}
	yes, no, name := true, false, " Rue Paul "
	g, err := s.Update(ctx, "ana", "g", Change{Name: &name, Closed: &yes})
	if err != nil || g.Name != "Rue Paul" || g.ClosedAt == nil {
		t.Fatalf("closed %+v, %v", g, err)
	}
	first := *g.ClosedAt
	s.clock = clock{first.Add(time.Hour)}
	if g, _ = s.Update(ctx, "ana", "g", Change{Closed: &yes}); !g.ClosedAt.Equal(first) {
		t.Fatalf("closed again at %v", g.ClosedAt)
	}
	if g, _ = s.Update(ctx, "ana", "g", Change{Closed: &no}); g.ClosedAt != nil {
		t.Fatalf("reopened %+v", g)
	}
	bad := int64(-5)
	_, err = s.Update(ctx, "ana", "g", Change{Budget: &bad})
	field(t, err, "invalid_group", "budget")
	if _, err := s.Update(ctx, "ana", "other", Change{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another group: %v", err)
	}
}

// A guest can be renamed or become a person; a person's name is theirs. Removing a member the entries name is refused.
func TestMembers(t *testing.T) {
	s, f := newService()
	f.g = domain.Group{ID: "g", Currency: "EUR", Members: []domain.Member{{ID: "m1", UserID: "ana", Name: "Ana", Weight: 1}, {ID: "m2", Name: "Sam", Weight: 1}}}
	bo, w, sam := "bo", int64(3), " Samuel "
	m, err := s.UpdateMember(ctx, "ana", "g", "m2", MemberChange{Name: &sam, Weight: &w})
	if err != nil || m.Name != "Samuel" || m.Weight != 3 {
		t.Fatalf("renamed %+v, %v", m, err)
	}
	if m, err = s.UpdateMember(ctx, "ana", "g", "m2", MemberChange{UserID: &bo}); err != nil || m.UserID != "bo" || m.Name != "Bo" {
		t.Fatalf("linked %+v, %v", m, err)
	}
	_, err = s.UpdateMember(ctx, "ana", "g", "m1", MemberChange{Name: &sam})
	field(t, err, "invalid_member", "name")
	nobody, zero := "nobody", int64(0)
	_, err = s.UpdateMember(ctx, "ana", "g", "m2", MemberChange{UserID: &nobody})
	field(t, err, "invalid_member", "userId")
	_, err = s.UpdateMember(ctx, "ana", "g", "m2", MemberChange{Weight: &zero})
	field(t, err, "invalid_member", "weight")
	if _, err := s.UpdateMember(ctx, "ana", "g", "m9", MemberChange{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such member: %v", err)
	}

	if m, err := s.AddMember(ctx, "ana", "g", MemberInput{UserID: "bo", Weight: 2}); err != nil || m.Name != "Bo" {
		t.Fatalf("added %+v, %v", m, err)
	}
	f.err = domain.ErrConflict
	if _, err := s.AddMember(ctx, "ana", "g", MemberInput{UserID: "bo"}); !errors.Is(err, ErrMemberTaken) {
		t.Fatalf("bo twice: %v", err)
	}
	if err := s.RemoveMember(ctx, "ana", "g", "m2"); !errors.Is(err, ErrMemberUsed) {
		t.Fatalf("removing a used member: %v", err)
	}
}

// Your own category is an expense one of yours, not archived; a rate only when the group's currency isn't yours.
func TestSetMine(t *testing.T) {
	s, f := newService()
	f.g = domain.Group{ID: "g", Currency: "USD"}
	m, err := s.SetMine(ctx, ana, "g", domain.Mine{CategoryID: "food", Rate: " 0.92 "})
	if err != nil || m.Rate != "0.92" || f.mine != m {
		t.Fatalf("set %+v, %v", m, err)
	}
	for _, id := range []string{"salary", "old", "nope"} {
		_, err := s.SetMine(ctx, ana, "g", domain.Mine{CategoryID: id})
		field(t, err, "invalid_member", "categoryId")
	}
	if _, err := s.SetMine(ctx, ana, "g", domain.Mine{Rate: "-1"}); !errors.Is(err, entries.ErrRate) {
		t.Fatalf("bad rate: %v", err)
	}
	f.g.Currency = "EUR"
	if m, _ := s.SetMine(ctx, ana, "g", domain.Mine{Rate: "2"}); m.Rate != "" {
		t.Fatalf("rate kept in the home currency: %+v", m)
	}
}
