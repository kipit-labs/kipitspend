package groups

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c clock) Now() time.Time { return c.t }

// fakeRepo is one group in memory, every caller a member; the methods a test doesn't reach panic.
type fakeRepo struct {
	domain.GroupRepository
	g      domain.Group
	cs     []domain.Category
	people []domain.Person
	err    error // what the next write answers
}

func (f *fakeRepo) ListPeople(context.Context, string) ([]domain.Person, error) { return f.people, nil }

func (f *fakeRepo) GetGroup(_ context.Context, _, id string) (domain.Group, error) {
	if id != f.g.ID {
		return domain.Group{}, domain.ErrNotFound
	}
	return f.g, nil
}

func (f *fakeRepo) CreateGroup(_ context.Context, _ string, g domain.Group, cs []domain.Category) (domain.Group, error) {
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

// fakeEntries is a group without entries.
type fakeEntries struct{ domain.GroupEntryRepository }

func (fakeEntries) ListGroupEntries(context.Context, string, string) ([]domain.GroupEntry, error) {
	return nil, nil
}

var ana = domain.User{Account: accounts.Account{ID: "ana", Name: "Ana", Language: "fr"}, HomeCurrency: "EUR"}

// anaIn is Ana, an owner, in the shared space g.
var anaIn = access("g", domain.Owner)

// access is Ana with role in the shared space of id.
func access(id string, role domain.Role) domain.Access {
	return domain.Access{Space: domain.Space{ID: id, Kind: "flat", Currency: "EUR", Role: role}, User: ana}
}

func newService() (*Service, *fakeRepo) {
	f := &fakeRepo{people: []domain.Person{{ID: "ana", Name: "Ana"}, {ID: "bo", Name: "Bo"}}}
	return NewService(Repos{Groups: f, Entries: fakeEntries{}}, clock{time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC)}, false), f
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
	g, err := s.Update(ctx, anaIn, Change{Name: &name, Closed: &yes})
	if err != nil || g.Name != "Rue Paul" || g.ClosedAt == nil {
		t.Fatalf("closed %+v, %v", g, err)
	}
	first := *g.ClosedAt
	s.clock = clock{first.Add(time.Hour)}
	if g, _ = s.Update(ctx, anaIn, Change{Closed: &yes}); !g.ClosedAt.Equal(first) {
		t.Fatalf("closed again at %v", g.ClosedAt)
	}
	if g, _ = s.Update(ctx, anaIn, Change{Closed: &no}); g.ClosedAt != nil {
		t.Fatalf("reopened %+v", g)
	}
	bad := int64(-5)
	_, err = s.Update(ctx, anaIn, Change{Budget: &bad})
	field(t, err, "invalid_group", "budget")
	if _, err := s.Update(ctx, access("other", domain.Owner), Change{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another group: %v", err)
	}
}

// A guest can be renamed or become a person; a person's name is theirs. Removing a member the entries name is refused.
func TestMembers(t *testing.T) {
	s, f := newService()
	f.g = domain.Group{ID: "g", Currency: "EUR", Members: []domain.Member{{ID: "m1", UserID: "ana", Name: "Ana", Weight: 1}, {ID: "m2", Name: "Sam", Weight: 1}}}
	bo, w, sam := "bo", int64(3), " Samuel "
	m, err := s.UpdateMember(ctx, anaIn, "m2", MemberChange{Name: &sam, Weight: &w})
	if err != nil || m.Name != "Samuel" || m.Weight != 3 {
		t.Fatalf("renamed %+v, %v", m, err)
	}
	if m, err = s.UpdateMember(ctx, anaIn, "m2", MemberChange{UserID: &bo}); err != nil || m.UserID != "bo" || m.Name != "Bo" {
		t.Fatalf("linked %+v, %v", m, err)
	}
	_, err = s.UpdateMember(ctx, anaIn, "m1", MemberChange{Name: &sam})
	field(t, err, "invalid_member", "name")
	nobody, zero := "nobody", int64(0)
	_, err = s.UpdateMember(ctx, anaIn, "m2", MemberChange{UserID: &nobody})
	field(t, err, "invalid_member", "userId")
	_, err = s.UpdateMember(ctx, anaIn, "m2", MemberChange{Weight: &zero})
	field(t, err, "invalid_member", "weight")
	if _, err := s.UpdateMember(ctx, anaIn, "m9", MemberChange{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such member: %v", err)
	}

	if m, err := s.AddMember(ctx, anaIn, MemberInput{UserID: "bo", Weight: 2}); err != nil || m.Name != "Bo" {
		t.Fatalf("added %+v, %v", m, err)
	}
	f.err = domain.ErrConflict
	if _, err := s.AddMember(ctx, anaIn, MemberInput{UserID: "bo"}); !errors.Is(err, ErrMemberTaken) {
		t.Fatalf("bo twice: %v", err)
	}
	if err := s.RemoveMember(ctx, anaIn, "m2"); !errors.Is(err, ErrMemberUsed) {
		t.Fatalf("removing a used member: %v", err)
	}
}

// Viewers read, editors write entries, owners run the space; a personal space has no shared parts.
func TestRoles(t *testing.T) {
	s, _ := newWorld()
	viewer, editor := access("g", domain.Viewer), access("g", domain.Editor)
	in := EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 1, MemberID: "m-ana"}
	if _, err := s.Entries(ctx, viewer, ""); err != nil {
		t.Fatalf("a viewer reads: %v", err)
	}
	if _, err := s.AddEntry(ctx, viewer, in); !errors.Is(err, domain.ErrRole) {
		t.Fatalf("a viewer adds: %v", err)
	}
	if _, err := s.AddEntry(ctx, editor, in); err != nil {
		t.Fatalf("an editor adds: %v", err)
	}
	if _, err := s.Update(ctx, editor, Change{}); !errors.Is(err, domain.ErrRole) {
		t.Fatalf("an editor changes the space: %v", err)
	}
	if _, err := s.AddRule(ctx, editor, RuleInput{}); !errors.Is(err, domain.ErrRole) {
		t.Fatalf("an editor adds a rule: %v", err)
	}
	if err := s.Delete(ctx, editor); !errors.Is(err, domain.ErrRole) {
		t.Fatalf("an editor deletes the space: %v", err)
	}
	mine := domain.Access{Space: domain.Space{ID: "ana", Kind: domain.Personal, Role: domain.Owner}, User: ana}
	if _, err := s.Get(ctx, mine); !errors.Is(err, ErrPersonal) {
		t.Fatalf("a personal space as a group: %v", err)
	}
}

// A space keeps an owner: the last one can't leave while others are in, be made something else, or be removed.
func TestLastOwner(t *testing.T) {
	s, f := newService()
	f.g = domain.Group{ID: "g", Currency: "EUR", Members: []domain.Member{
		{ID: "m1", UserID: "ana", Name: "Ana", Role: domain.Owner, Weight: 1}, {ID: "m2", UserID: "bo", Name: "Bo", Role: domain.Editor, Weight: 1}}}
	editor, owner := domain.Editor, domain.Owner
	if _, err := s.UpdateMember(ctx, anaIn, "m1", MemberChange{Role: &editor}); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("demoting the last owner: %v", err)
	}
	if err := s.RemoveMember(ctx, anaIn, "m1"); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("removing the last owner: %v", err)
	}
	if err := s.Leave(ctx, anaIn); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("the last owner leaving: %v", err)
	}
	bad := domain.Role("king")
	_, err := s.UpdateMember(ctx, anaIn, "m2", MemberChange{Role: &bad})
	field(t, err, "invalid_member", "role")
	if m, err := s.UpdateMember(ctx, anaIn, "m2", MemberChange{Role: &owner}); err != nil || m.Role != domain.Owner {
		t.Fatalf("a second owner: %+v, %v", m, err)
	}
}

// Every call of a shared space refuses a personal space, and those above a viewer refuse one, before any store.
func TestRefusals(t *testing.T) {
	s := NewService(Repos{}, clock{}, false)
	two := func(_ any, err error) error { return err }
	calls := map[string]func(ac domain.Access) error{
		"get":           func(ac domain.Access) error { return two(s.Get(ctx, ac)) },
		"update":        func(ac domain.Access) error { return two(s.Update(ctx, ac, Change{})) },
		"delete":        func(ac domain.Access) error { return s.Delete(ctx, ac) },
		"leave":         func(ac domain.Access) error { return s.Leave(ctx, ac) },
		"add member":    func(ac domain.Access) error { return two(s.AddMember(ctx, ac, MemberInput{})) },
		"update member": func(ac domain.Access) error { return two(s.UpdateMember(ctx, ac, "m", MemberChange{})) },
		"remove member": func(ac domain.Access) error { return s.RemoveMember(ctx, ac, "m") },
		"entries":       func(ac domain.Access) error { return two(s.Entries(ctx, ac, "")) },
		"add entry":     func(ac domain.Access) error { return two(s.AddEntry(ctx, ac, EntryInput{})) },
		"put entry":     func(ac domain.Access) error { return two(s.PutEntry(ctx, ac, "e", EntryInput{})) },
		"delete entry":  func(ac domain.Access) error { return s.DeleteEntry(ctx, ac, "e") },
		"settle":        func(ac domain.Access) error { return two(s.Settle(ctx, ac, "2027-01")) },
		"rules":         func(ac domain.Access) error { return two(s.Rules(ctx, ac)) },
		"add rule":      func(ac domain.Access) error { return two(s.AddRule(ctx, ac, RuleInput{})) },
		"put rule":      func(ac domain.Access) error { return two(s.PutRule(ctx, ac, "r", RuleInput{})) },
		"delete rule":   func(ac domain.Access) error { return s.DeleteRule(ctx, ac, "r") },
		"create link":   func(ac domain.Access) error { return two(s.CreateLink(ctx, ac, LinkInput{Days: 1})) },
		"links":         func(ac domain.Access) error { return two(s.Links(ctx, ac)) },
		"delete link":   func(ac domain.Access) error { return s.DeleteLink(ctx, ac, "l") },
	}
	reads := map[string]bool{"get": true, "leave": true, "entries": true, "rules": true}
	mine := domain.Access{Space: domain.Space{ID: "ana", Kind: domain.Personal, Role: domain.Owner}, User: ana}
	if _, err := s.Get(ctx, access("g", "")); !errors.Is(err, domain.ErrRole) {
		t.Errorf("no role: %v", err)
	}
	for what, call := range calls {
		if err := call(mine); !errors.Is(err, ErrPersonal) {
			t.Errorf("%s in a personal space: %v", what, err)
		}
		if reads[what] {
			continue // a viewer's read goes on to the store
		}
		if err := call(access("g", domain.Viewer)); !errors.Is(err, domain.ErrRole) {
			t.Errorf("%s by a viewer: %v", what, err)
		}
	}
}
