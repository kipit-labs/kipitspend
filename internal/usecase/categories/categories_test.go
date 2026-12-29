package categories

import (
	"github.com/kipit-labs/kipitid/accounts"

	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var ctx = context.Background()

// fakeRepo is one owner's categories in memory.
type fakeRepo struct {
	domain.CategoryRuleRepository
	cs    []domain.Category
	rules []domain.CategoryRule
	es    []domain.Entry
	moved []domain.CategoryMove
	seeds int
}

func (f *fakeRepo) ListCategories(context.Context, string) ([]domain.Category, error) {
	return slices.Clone(f.cs), nil
}

func (f *fakeRepo) SeedCategories(_ context.Context, _ string, cs []domain.Category) error {
	f.seeds++
	for _, c := range cs {
		_, _ = f.CreateCategory(ctx, "", c)
	}
	return nil
}

func (f *fakeRepo) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	if i := slices.IndexFunc(f.cs, func(c domain.Category) bool { return c.ID == id }); i >= 0 {
		return f.cs[i], nil
	}
	return domain.Category{}, domain.ErrNotFound
}

func (f *fakeRepo) taken(c domain.Category) bool {
	return slices.ContainsFunc(f.cs, func(o domain.Category) bool {
		return o.ID != c.ID && o.Kind == c.Kind && strings.EqualFold(o.Name, c.Name)
	})
}

func (f *fakeRepo) CreateCategory(_ context.Context, _ string, c domain.Category) (domain.Category, error) {
	if f.taken(c) {
		return domain.Category{}, domain.ErrConflict
	}
	c.ID = strconv.Itoa(len(f.cs) + 1)
	f.cs = append(f.cs, c)
	return c, nil
}

func (f *fakeRepo) UpdateCategory(_ context.Context, _ string, c domain.Category) error {
	if f.taken(c) {
		return domain.ErrConflict
	}
	for i := range f.cs {
		if f.cs[i].ID == c.ID {
			f.cs[i] = c
		}
	}
	return nil
}

func (f *fakeRepo) OrderCategories(_ context.Context, _ string, ids []string) error {
	for i, id := range ids {
		for j := range f.cs {
			if f.cs[j].ID == id {
				f.cs[j].Position = i
			}
		}
	}
	return nil
}

// The first list seeds the categories in the person's language, once.
func TestListSeeds(t *testing.T) {
	f := &fakeRepo{}
	s := NewService(f)
	cs, err := s.List(ctx, in("fr"))
	if err != nil || len(cs) != len(seeds) || cs[0].Name != "Restaurants" {
		t.Fatalf("seeded %+v, %v", cs, err)
	}
	var others []domain.Kind
	for _, c := range cs {
		if c.Other {
			others = append(others, c.Kind)
		}
		if err := valid(c); err != nil {
			t.Errorf("seed %+v: %v", c, err)
		}
	}
	if !slices.Equal(others, []domain.Kind{domain.Expense, domain.Income}) {
		t.Errorf("Other of each kind: %v", others)
	}
	if _, err := s.List(ctx, in("en")); err != nil || f.seeds != 1 {
		t.Fatalf("seeded %d times, %v", f.seeds, err)
	}
	if en := seed(""); en[0].Name != "Food" || en[10].Position != 0 || en[9].Position != 9 {
		t.Fatalf("English seed %+v", en)
	}
}

func TestCreateAndUpdate(t *testing.T) {
	f := &fakeRepo{}
	s := NewService(f)
	ok := New{Kind: domain.Expense, Name: " Pets ", Icon: "paw-print", Colour: Palette[0]}
	for _, bad := range []func(*New){
		func(n *New) { n.Kind = "" },
		func(n *New) { n.Name = "  " },
		func(n *New) { n.Name = strings.Repeat("é", MaxName+1) },
		func(n *New) { n.Icon = "Paw" },
		func(n *New) { n.Icon = "paw--print" },
		func(n *New) { n.Colour = "#000000" },
	} {
		n := ok
		bad(&n)
		if _, err := s.Create(ctx, me, n); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", n, err)
		}
	}
	c, err := s.Create(ctx, me, ok)
	if err != nil || c.Name != "Pets" {
		t.Fatalf("created %+v, %v", c, err)
	}
	if _, err := s.Create(ctx, me, New{Kind: domain.Expense, Name: "pets", Icon: "x", Colour: Palette[1]}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("same name: %v", err)
	}

	name, archived := "Animals", true
	if c, err = s.Update(ctx, me, c.ID, Edit{Name: &name, Archived: &archived}); err != nil || c.Name != "Animals" || !c.Archived || c.Icon != "paw-print" {
		t.Fatalf("updated %+v, %v", c, err)
	}
	bad := "#123456"
	if _, err := s.Update(ctx, me, c.ID, Edit{Colour: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad colour: %v", err)
	}
	if _, err := s.Update(ctx, me, "nope", Edit{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such: %v", err)
	}
	other, _ := s.Create(ctx, me, New{Kind: domain.Expense, Name: "Misc", Icon: "x", Colour: Palette[1]})
	f.cs[1].Other = true
	if _, err := s.Update(ctx, me, other.ID, Edit{Archived: &archived}); !errors.Is(err, ErrOtherRequired) {
		t.Fatalf("archive Other: %v", err)
	}
	if _, err := s.Update(ctx, me, other.ID, Edit{Name: &name}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("rename onto another: %v", err)
	}
}

func TestOrder(t *testing.T) {
	f := &fakeRepo{}
	s := NewService(f)
	cs, _ := s.List(ctx, in("en"))
	var income []string
	for _, c := range cs {
		if c.Kind == domain.Income {
			income = append([]string{c.ID}, income...)
		}
	}
	for _, bad := range [][]string{nil, income[1:], append(slices.Clone(income), income[0]), append(income[1:], cs[0].ID)} {
		if err := s.Order(ctx, me, domain.Income, bad); !errors.Is(err, ErrOrder) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	if err := s.Order(ctx, me, domain.Income, income); err != nil {
		t.Fatal(err)
	}
	if c, _ := f.GetCategory(ctx, "me", income[0]); c.Position != 0 || c.Name != "Other" {
		t.Fatalf("first is %+v", c)
	}
}

var me = in("en")

// in is a person in their personal space, in language.
func in(language string) domain.Access {
	return domain.PersonalAccess(domain.User{Account: accounts.Account{ID: "me", Language: language}})
}

// A viewer of a shared space reads its categories but changes none.
func TestViewerChangesNone(t *testing.T) {
	s := NewService(&fakeRepo{})
	viewer := me
	viewer.Space.Kind, viewer.Space.Role = "flat", domain.Viewer
	name := "x"
	if _, err := s.Create(ctx, viewer, New{Kind: domain.Expense, Name: "Pets"}); !errors.Is(err, domain.ErrRole) {
		t.Errorf("create: %v", err)
	}
	if _, err := s.Update(ctx, viewer, "c", Edit{Name: &name}); !errors.Is(err, domain.ErrRole) {
		t.Errorf("update: %v", err)
	}
	if err := s.Order(ctx, viewer, domain.Expense, nil); !errors.Is(err, domain.ErrRole) {
		t.Errorf("order: %v", err)
	}
}
