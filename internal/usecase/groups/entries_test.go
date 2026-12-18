package groups

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
)

var errDisk = errors.New("disk full")

// world is a group, its entries, and its people's own entries and categories, in memory; fail names the method that
// fails with errDisk.
type world struct {
	domain.GroupRepository
	domain.GroupEntryRepository
	domain.UserRepository
	domain.CategoryRepository
	domain.EntryRepository
	domain.LinkRepository
	g     domain.Group
	mine  map[string]domain.Mine
	users map[string]domain.User
	cats  map[string][]domain.Category
	es    []domain.GroupEntry
	rules []domain.Rule
	links []storedLink
	own   map[string]domain.Entry // by group entry id + owner
	rates map[string]string       // by owner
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
func (w *world) Mine(_ context.Context, user, _ string) (domain.Mine, error) {
	return w.mine[user], w.err("Mine")
}
func (w *world) GroupCategories(context.Context, string, string) ([]domain.GroupCategory, error) {
	return []domain.GroupCategory{{ID: "food"}}, w.err("GroupCategories")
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
func (w *world) PutGroupEntry(_ context.Context, _, _ string, e domain.GroupEntry, ms []domain.Mirror) (domain.GroupEntry, error) {
	if err := w.err("PutGroupEntry"); err != nil {
		return domain.GroupEntry{}, err
	}
	w.es = append(slices.DeleteFunc(w.es, func(o domain.GroupEntry) bool { return o.ID == e.ID }), e)
	for k := range w.own {
		if strings.HasPrefix(k, e.ID+"/") {
			delete(w.own, k)
		}
	}
	for _, m := range ms {
		w.own[e.ID+"/"+m.Owner] = m.Entry
	}
	return e, nil
}
func (w *world) SetMirrors(_ context.Context, user, _ string, es []domain.Entry) error {
	for k := range w.own {
		if strings.HasSuffix(k, "/"+user) {
			delete(w.own, k)
		}
	}
	for _, e := range es {
		w.own[e.GroupEntryID+"/"+user] = e
	}
	return w.err("SetMirrors")
}
func (w *world) GetUser(_ context.Context, id string) (domain.User, error) {
	return w.users[id], w.err("GetUser")
}
func (w *world) LastRate(_ context.Context, owner, _, _ string) (string, error) {
	if err := w.err("LastRate"); err != nil {
		return "", err
	}
	if r, ok := w.rates[owner]; ok {
		return r, nil
	}
	return "", domain.ErrNotFound
}
func (w *world) ListCategories(_ context.Context, owner string) ([]domain.Category, error) {
	return w.cats[owner], w.err("ListCategories")
}
func (w *world) SeedCategories(_ context.Context, owner string, cs []domain.Category) error {
	for i := range cs {
		cs[i].ID = owner + "-" + strings.ToLower(cs[i].Name) + "-" + string(cs[i].Kind)
	}
	w.cats[owner] = cs
	return nil
}
func (w *world) CreateCategory(_ context.Context, owner string, c domain.Category) (domain.Category, error) {
	c.ID = owner + "-" + strings.ToLower(c.Name)
	w.cats[owner] = append(w.cats[owner], c)
	return c, w.err("CreateCategory")
}

func newWorld() (*Service, *world) {
	ana := domain.User{Account: accounts.Account{ID: "ana", Name: "Ana", Language: "fr"}, HomeCurrency: "EUR"}
	bo := domain.User{Account: accounts.Account{ID: "bo", Name: "Bo"}, HomeCurrency: "USD"}
	w := &world{g: domain.Group{ID: "g", Name: "Home", Currency: "EUR", Members: []domain.Member{
		{ID: "m-ana", UserID: "ana", Weight: 3}, {ID: "m-bo", UserID: "bo", Weight: 2}, {ID: "m-sam", Name: "Sam", Weight: 1}}},
		mine: map[string]domain.Mine{}, users: map[string]domain.User{"ana": ana, "bo": bo}, cats: map[string][]domain.Category{},
		own: map[string]domain.Entry{}, rates: map[string]string{}}
	r := Repos{Groups: w, Entries: w, Users: w, Categories: w, Ledger: w, Links: w}
	return NewService(r, categories.NewService(w), clock{time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)}), w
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
		_, err := s.AddEntry(ctx, "ana", "g", in(base))
		var ce *domain.Error
		if !errors.As(err, &ce) || ce.Code != "invalid_group_entry" || ce.Params["field"] != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := s.AddEntry(ctx, "ana", "g", EntryInput{Kind: domain.PutIn, Date: "2027-01-15"}); err == nil {
		t.Error("no amount")
	}
	for _, in := range []EntryInput{
		{Kind: domain.Transfer, Date: "2027-01-15", Amount: 1, MemberID: "m-ana", ToMemberID: "m-ana"},
		{Kind: domain.Transfer, Date: "2027-01-15", Amount: 1},
	} {
		if _, err := s.AddEntry(ctx, "ana", "g", in); err == nil {
			t.Errorf("transfer %+v", in)
		}
	}

	e, err := s.AddEntry(ctx, "ana", "g", EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 5, MemberID: "m-sam",
		CategoryID: "food", ToMemberID: "m-bo", For: []string{"m-ana"}})
	if err != nil || e.CategoryID != "" || e.ToMemberID != "" || e.Shares != nil {
		t.Fatalf("a put-in keeps its own fields only: %+v, %v", e, err)
	}
	e, err = s.AddEntry(ctx, "ana", "g", EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 600, CategoryID: "food", For: []string{"m-bo", "m-ana"}})
	if err != nil || len(e.Shares) != 2 || e.Shares[0] != (domain.Share{MemberID: "m-ana", Amount: 360}) {
		t.Fatalf("shares by weight, in the members' order: %+v, %v", e.Shares, err)
	}
	if _, err := s.PutEntry(ctx, "ana", "g", "nope", base); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("editing no entry: %v", err)
	}
	if _, err := s.PutEntry(ctx, "ana", "g", e.ID, base); err != nil || len(w.es) != 2 {
		t.Fatalf("edit: %v, %d entries", err, len(w.es))
	}
}

// Each person's own entry: their Shared category (made once, in their language), or their own pick; their rate, else
// the last they used, else none until they set one; what they get back an income of their Other one.
func TestOwnEntries(t *testing.T) {
	s, w := newWorld()
	note := strings.Repeat("é", 195)
	put := func(in EntryInput) domain.GroupEntry {
		t.Helper()
		in.Date = "2027-01-15"
		e, err := s.AddEntry(ctx, "ana", "g", in)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	a := put(EntryInput{Kind: domain.PutIn, Amount: 1000, MemberID: "m-ana", Note: note})
	own := w.own[a.ID+"/ana"]
	if own.CategoryID != "ana-commun" || own.Amount != 1000 || own.Rate != "" || len([]rune(own.Note)) != 200 || !strings.HasPrefix(own.Note, "Home · é") {
		t.Fatalf("ana's own %+v", own)
	}
	put(EntryInput{Kind: domain.PutIn, Amount: 1, MemberID: "m-ana"})
	if n := len(w.cats["ana"]); n != 15 {
		t.Fatalf("Shared made again: %d categories", n)
	}

	b := put(EntryInput{Kind: domain.PutIn, Amount: 1000, MemberID: "m-bo"})
	if _, ok := w.own[b.ID+"/bo"]; ok {
		t.Fatal("bo has no rate yet: no entry of his own")
	}
	w.rates["bo"] = "1.25"
	b = put(EntryInput{Kind: domain.PutIn, Amount: 1000, MemberID: "m-bo"})
	if own := w.own[b.ID+"/bo"]; own.Rate != "1.25" || own.HomeAmount != 1250 || own.Currency != "EUR" {
		t.Fatalf("bo's own with his last rate %+v", own)
	}

	t1 := put(EntryInput{Kind: domain.Transfer, Amount: 300, ToMemberID: "m-ana"})
	if own := w.own[t1.ID+"/ana"]; own.Kind != domain.Income || own.CategoryID != "ana-autre-income" {
		t.Fatalf("ana gets back %+v", own)
	}
	put(EntryInput{Kind: domain.PutIn, Amount: 7, MemberID: "m-sam"})

	// Bo picks his own category and rate: his entries follow.
	w.cats["bo"] = append(w.cats["bo"], domain.Category{ID: "bo-home", Kind: domain.Expense, Name: "Home"})
	w.g.Currency = "EUR"
	w.mine["bo"] = domain.Mine{CategoryID: "bo-home", Rate: "2"}
	if err := s.resync(ctx, "bo", w.g); err != nil {
		t.Fatal(err)
	}
	if own := w.own[b.ID+"/bo"]; own.CategoryID != "bo-home" || own.HomeAmount != 2000 {
		t.Fatalf("bo's own after his pick %+v", own)
	}
}

// A failing store fails the call.
func TestEntriesStoreFails(t *testing.T) {
	for _, m := range []string{"GetGroup", "Mine", "GroupCategories", "PutGroupEntry", "GetUser", "LastRate", "ListCategories", "CreateCategory"} {
		s, w := newWorld()
		w.fail = m
		_, err1 := s.AddEntry(ctx, "ana", "g", EntryInput{Kind: domain.Spent, Date: "2027-01-15", Amount: 1, CategoryID: "food", MemberID: "m-ana"})
		_, err2 := s.AddEntry(ctx, "ana", "g", EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 1, MemberID: "m-bo"})
		if !errors.Is(err1, errDisk) && !errors.Is(err2, errDisk) {
			t.Errorf("%s: %v, %v", m, err1, err2)
		}
	}
	for _, m := range []string{"GetGroup", "ListGroupEntries"} {
		s, w := newWorld()
		w.fail = m
		if _, err := s.Entries(ctx, "ana", "g", ""); !errors.Is(err, errDisk) {
			t.Errorf("entries, %s: %v", m, err)
		}
		if _, err := s.List(ctx, "ana"); m == "ListGroupEntries" && !errors.Is(err, errDisk) {
			t.Errorf("list, %s: %v", m, err)
		}
	}
	s, w := newWorld()
	w.es = []domain.GroupEntry{{ID: "e", Kind: domain.PutIn, Amount: 1, MemberID: "m-ana", Date: "2027-01-15"}}
	for _, m := range []string{"ListGroupEntries", "GetUser", "SetMirrors"} {
		w.fail = m
		if err := s.resync(ctx, "ana", w.g); !errors.Is(err, errDisk) {
			t.Errorf("resync, %s: %v", m, err)
		}
	}
}

func (w *world) ListGroups(context.Context, string) ([]domain.Group, error) {
	return []domain.Group{w.g}, w.err("ListGroups")
}
