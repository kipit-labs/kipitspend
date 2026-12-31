package groups

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var errDown = errors.New("kipitid is down")

// fakeKipitid takes everything, or refuses it with err. It never reaches the app: as when the pull after a change fails.
type fakeKipitid struct {
	did []string
	err error
}

func (f *fakeKipitid) do(what string) error {
	if f.err == nil {
		f.did = append(f.did, what)
	}
	return f.err
}

func (f *fakeKipitid) Create(context.Context, string, spaces.Space) (string, error) {
	return "k1", f.do("create")
}
func (f *fakeKipitid) Edit(context.Context, string, string, spaces.Change) error { return f.do("edit") }
func (f *fakeKipitid) SetMember(_ context.Context, _, _, person string, role spaces.Role) error {
	return f.do("set " + person + " " + string(role))
}
func (f *fakeKipitid) RemoveMember(_ context.Context, _, _, person string) error {
	return f.do("remove " + person)
}
func (f *fakeKipitid) Delete(context.Context, string, string) error { return f.do("delete") }

// linkedRepo is a flat of kipitid's of Ana, with a guest, that keeps what is written.
type linkedRepo struct {
	*fakeRepo
	expected []string
	wrote    []string
	failing  error // what making or linking a group answers
}

func (r *linkedRepo) OnKipitid(context.Context, string) (bool, error) { return true, nil }
func (r *linkedRepo) ExpectMember(_ context.Context, _, _, member, person string) error {
	r.expected = append(r.expected, member+"="+person)
	return nil
}
func (r *linkedRepo) LinkGroup(context.Context, string, string, string) error { return r.failing }
func (r *linkedRepo) CreateGroup(ctx context.Context, user string, g domain.Group, cs []domain.Category) (domain.Group, error) {
	if r.failing != nil {
		return domain.Group{}, r.failing
	}
	return r.fakeRepo.CreateGroup(ctx, user, g, cs)
}
func (r *linkedRepo) AddMember(_ context.Context, _, _ string, m domain.Member) (domain.Member, error) {
	r.wrote = append(r.wrote, "add "+m.UserID)
	return m, nil
}
func (r *linkedRepo) UpdateMember(_ context.Context, _, _ string, m domain.Member) error {
	r.wrote = append(r.wrote, "update "+m.ID+"="+m.UserID)
	return nil
}
func (r *linkedRepo) DeleteGroup(context.Context, string, string) error {
	r.wrote = append(r.wrote, "delete")
	return nil
}

func connected(kipitidSpace string) (*Service, *linkedRepo, *fakeKipitid) {
	s, f := newService()
	r, k := &linkedRepo{fakeRepo: f}, &fakeKipitid{}
	f.g = domain.Group{ID: "g", Name: "Flat", Kind: domain.Flat, Currency: "EUR", KipitidSpace: kipitidSpace, Linked: kipitidSpace != "",
		Members: []domain.Member{{ID: "m1", UserID: "ana", Name: "Ana", Role: domain.Owner, Weight: 1}, {ID: "m2", Name: "Sam", Weight: 1}}}
	s.repo = r
	s.Connect(k)
	return s, r, k
}

// What kipitid refuses, or can't be asked, changes nothing here.
func TestKipitidRefuses(t *testing.T) {
	s, r, k := connected("k1")
	k.err = errDown
	name, bo := "Ours", "bo"
	for what, err := range map[string]error{
		"create": second(s.Create(ctx, ana, Input{Name: "x", Kind: domain.Flat, Currency: "EUR"})),
		"edit":   second(s.Update(ctx, anaIn, Change{Name: &name})),
		"add":    second(s.AddMember(ctx, anaIn, MemberInput{UserID: "bo"})),
		"guest":  second(s.UpdateMember(ctx, anaIn, "m2", MemberChange{UserID: &bo})),
		"delete": s.Delete(ctx, anaIn),
		"leave":  s.Leave(ctx, anaIn),
	} {
		if !errors.Is(err, errDown) {
			t.Errorf("%s = %v", what, err)
		}
	}
	if r.g.ID != "g" || r.g.Name != "Flat" || len(r.wrote) != 0 {
		t.Errorf("changed: %+v, %v", r.g, r.wrote)
	}
	if !slices.Equal(r.expected, []string{"m2=bo", "m2="}) {
		t.Errorf("the guest still waits for bo: %v", r.expected)
	}
}

func second[T any](_ T, err error) error { return err }

// What kipitid took is written here even when the pull that follows failed.
func TestKipitidTookIt(t *testing.T) {
	s, r, k := connected("k1")
	bo := "bo"
	if _, err := s.AddMember(ctx, anaIn, MemberInput{UserID: "bo", Role: domain.Viewer}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMember(ctx, anaIn, "m2", MemberChange{UserID: &bo}); err != nil {
		t.Fatal(err)
	}
	// Guests, parts and what doesn't change are nothing of kipitid's.
	weight, name, sam := int64(3), "Flat", "Sammy"
	for _, err := range []error{
		second(s.AddMember(ctx, anaIn, MemberInput{Name: "Lou"})),
		second(s.UpdateMember(ctx, anaIn, "m1", MemberChange{Weight: &weight})),
		second(s.UpdateMember(ctx, anaIn, "m2", MemberChange{Name: &sam})),
		second(s.Update(ctx, anaIn, Change{Name: &name, Budget: &weight})),
		s.Delete(ctx, anaIn),
	} {
		if err != nil {
			t.Error(err)
		}
	}
	if want := []string{"set bo viewer", "set bo editor", "delete"}; !slices.Equal(k.did, want) {
		t.Errorf("kipitid was asked %v, want %v", k.did, want)
	}
	if want := []string{"add bo", "update m2=bo", "add ", "update m1=ana", "update m2=", "delete"}; !slices.Equal(r.wrote, want) {
		t.Errorf("wrote %v, want %v", r.wrote, want)
	}
}

// A space made at kipitid that couldn't be kept here isn't left there for every app.
func TestKipitidSpaceNotKept(t *testing.T) {
	for what, do := range map[string]func(*Service) error{
		"create": func(s *Service) error {
			return second(s.Create(ctx, ana, Input{Name: "x", Kind: domain.Flat, Currency: "EUR"}))
		},
		"connect": func(s *Service) error { return second(s.Link(ctx, anaIn)) },
	} {
		s, r, k := connected("")
		r.failing = errDown
		if err := do(s); !errors.Is(err, errDown) || !slices.Equal(k.did, []string{"create", "delete"}) {
			t.Errorf("%s = %v, kipitid was asked %v", what, err, k.did)
		}
	}
}
