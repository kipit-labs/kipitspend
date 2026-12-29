package sqlite

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// attach gives the entry a new receipt, as sending one does, and returns it.
func attach(t *testing.T, s *Store, space, entry string) domain.Receipt {
	t.Helper()
	ctx := context.Background()
	r := domain.Receipt{ID: ids.New(), Picture: domain.Picture{Type: "image/jpeg", Width: 40, Height: 20}}
	if err := s.AddLooseReceipt(ctx, r.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReceipt(ctx, space, entry, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// due are the files to remove, later ones too once later is past.
func due(t *testing.T, s *Store, later time.Duration) []string {
	t.Helper()
	ctx := context.Background()
	if later > 0 { // time passes: the notes' dates move back
		if _, err := s.db.ExecContext(ctx, "UPDATE loose_receipts SET due_at = strftime('%Y-%m-%d %H:%M:%f', due_at, ?) || '+00:00' WHERE due_at != ''",
			"-"+time.Time{}.Add(later).Format("15:04:05")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.LooseReceipts(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	return got
}

// newLunch is an entry of a new owner's, the owner linked to kipitid as sub.
func newLunch(t *testing.T, s *Store, email, sub string) (domain.User, domain.Entry) {
	t.Helper()
	ctx := context.Background()
	u := linked(t, s, email, email, sub)
	if err := s.SeedCategories(ctx, u.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, err := s.ListCategories(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.PutEntry(ctx, u.ID, domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: "2027-01-15", Amount: 1000, Currency: "EUR",
		HomeAmount: 1000, CategoryID: cs[0].ID, CreatedAt: time.Now(), UpdatedAt: time.Now()})
	if err != nil || e.Receipt != nil {
		t.Fatalf("lunch %+v, %v", e, err)
	}
	return u, e
}

// An entry has one receipt at most, which its edits leave alone; the file of the one replaced or taken away is to go.
func TestReceipts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	if r, err := s.Receipt(ctx, ana.ID, e.ID); r != nil || err != nil {
		t.Errorf("none yet: %+v, %v", r, err)
	}
	first := attach(t, s, ana.ID, e.ID)
	if r, err := s.Receipt(ctx, ana.ID, e.ID); err != nil || r == nil || *r != first || len(due(t, s, 2*time.Hour)) != 0 {
		t.Fatalf("receipt %+v, %v, want %+v", r, err, first)
	}
	e.Note = "Lunch"
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || got.Receipt == nil || *got.Receipt != first {
		t.Errorf("edited: %+v, %v", got, err)
	}
	if es, _ := s.ListEntries(ctx, ana.ID, domain.EntryFilter{}, 10); len(es) != 1 || es[0].Receipt == nil || *es[0].Receipt != first {
		t.Errorf("listed: %+v", es)
	}
	second := attach(t, s, ana.ID, e.ID)
	if got := due(t, s, 0); !slices.Equal(got, []string{first.ID}) {
		t.Errorf("once replaced, to remove: %v", got)
	}
	if err := s.SetReceipt(ctx, ana.ID, e.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got := due(t, s, 0); !slices.Equal(got, []string{first.ID, second.ID}) {
		t.Errorf("once taken away, to remove: %v", got)
	}
	if err := s.ForgetLooseReceipts(ctx, []string{first.ID, second.ID}); err != nil || len(due(t, s, 0)) != 0 {
		t.Errorf("forgotten: %v", err)
	}

	bo := newOwner(t, s, "bo@b.c")
	swept := domain.Receipt{ID: ids.New()}
	_, read := s.Receipt(ctx, bo.ID, e.ID)
	for name, err := range map[string]error{"read from another space": read, "taken away from there": s.SetReceipt(ctx, bo.ID, e.ID, nil),
		"swept before it was given": s.SetReceipt(ctx, ana.ID, e.ID, &swept)} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if r, _ := s.Receipt(ctx, ana.ID, e.ID); r != nil {
		t.Errorf("a receipt without its file: %+v", r)
	}
}

// Undo: a deleted entry put back within ten minutes has its receipt again, itself alone; past them its file is to go.
func TestReceiptPutBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	bo, _ := newLunch(t, s, "bo@b.c", "sub-bo")
	r := attach(t, s, ana.ID, e.ID)
	remove := func() {
		t.Helper()
		if err := s.DeleteEntry(ctx, ana.ID, e.ID); err != nil {
			t.Fatal(err)
		}
	}
	remove()
	if got := due(t, s, 9*time.Minute); len(got) != 0 {
		t.Errorf("to remove within ten minutes: %v", got)
	}
	bos := e
	cs, _ := s.ListCategories(ctx, bo.ID)
	bos.CategoryID = cs[0].ID
	if got, err := s.PutEntry(ctx, bo.ID, bos); err != nil || got.Receipt != nil {
		t.Fatalf("the same id in bo's space: %+v, %v", got, err)
	}
	if err := s.DeleteEntry(ctx, bo.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || got.Receipt == nil || *got.Receipt != r {
		t.Fatalf("put back: %+v, %v", got, err)
	}
	if got := due(t, s, time.Hour); len(got) != 0 {
		t.Errorf("to remove, its entry back: %v", got)
	}
	remove()
	if got := due(t, s, 11*time.Minute); !slices.Equal(got, []string{r.ID}) {
		t.Errorf("to remove after ten minutes: %v", got)
	}
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || got.Receipt != nil {
		t.Errorf("put back too late: %+v, %v", got, err)
	}
}

// Whatever takes an entry away gives its receipt's file up: deleting it, its space, its owner's account by any way,
// and a shared space no one is left in.
func TestReceiptsGo(t *testing.T) {
	ctx := context.Background()
	for name, del := range map[string]func(s *Store, ana, group, personal, shared string) error{
		"the entries": func(s *Store, ana, group, personal, shared string) error {
			return errors.Join(s.DeleteEntry(ctx, ana, personal), s.DeleteGroupEntry(ctx, ana, group, shared))
		},
		"the space and the account": func(s *Store, ana, group, _, _ string) error {
			return errors.Join(s.DeleteGroup(ctx, ana, group), s.DeleteUser(ctx, ana))
		},
		"leaving, and the account at kipitid": func(s *Store, ana, group, _, _ string) error {
			return errors.Join(s.LeaveGroup(ctx, ana, group), s.People(idp).DeleteUser(ctx, "sub-ana"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			newOwner(t, s, "admin@b.c")
			ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
			g, err := s.CreateGroup(ctx, ana.ID, domain.Group{Name: "Flat", Kind: domain.Couple, Currency: "EUR", CreatedAt: time.Now(),
				Members: []domain.Member{{UserID: ana.ID, Name: "Ana", Role: domain.Owner, Weight: 1}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			put, err := s.PutGroupEntry(ctx, ana.ID, g.ID, domain.GroupEntry{ID: ids.New(), Kind: domain.PutIn, Date: "2027-01-16", Amount: 300,
				MemberID: g.Members[0].ID, CreatedBy: ana.ID, CreatedAt: time.Now(), UpdatedAt: time.Now()})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{attach(t, s, ana.ID, e.ID).ID, attach(t, s, g.ID, put.ID).ID}
			if got, err := s.GetGroupEntry(ctx, ana.ID, g.ID, put.ID); err != nil || got.Receipt == nil || got.Receipt.ID != want[1] {
				t.Errorf("in the ledger: %+v, %v", got, err)
			}
			slices.Sort(want)
			if err := del(s, ana.ID, g.ID, e.ID, put.ID); err != nil {
				t.Fatal(err)
			}
			if got := due(t, s, 11*time.Minute); !slices.Equal(got, want) {
				t.Errorf("to remove: %v, want %v", got, want)
			}
		})
	}
}

// What was read on a receipt is found by the person's search alone, comes back with Undo, and goes with its photo's file,
// or at once with its space.
func TestReceiptText(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	bo, _ := newLunch(t, s, "bo@b.c", "sub-bo")
	read := func(want string) {
		t.Helper()
		if got, err := s.ReceiptText(ctx, ana.ID, e.ID); err != nil || got != want {
			t.Errorf("text %q, %v, want %q", got, err, want)
		}
	}
	kept := func(want int) {
		t.Helper()
		if n, err := s.db.NewSelect().Table("receipt_texts").Count(ctx); err != nil || n != want {
			t.Errorf("%d texts kept, %v, want %d", n, err, want)
		}
	}
	found := func(space, q string, inReceipts bool) int {
		t.Helper()
		f := domain.EntryFilter{Query: q, InReceipts: inReceipts}
		es, err := s.ListEntries(ctx, space, f, 10)
		if err != nil {
			t.Fatal(err)
		}
		if sum, err := s.EntryTotals(ctx, space, f); err != nil || sum.Expense != int64(len(es))*1000 {
			t.Errorf("%q: totals %+v of %d, %v", q, sum, len(es), err)
		}
		return len(es)
	}
	set := func(space, id, text string) error {
		return s.SetReceiptText(ctx, space, e.ID, id, text, domain.ReceiptKey(text))
	}
	read("")
	r := attach(t, s, ana.ID, e.ID)
	read("")
	if err := errors.Join(set(ana.ID, r.ID, "Old"), set(ana.ID, r.ID, "Cheesecake 100% citron\nTotal 7,90")); err != nil {
		t.Fatal(err)
	}
	read("Cheesecake 100% citron\nTotal 7,90")
	if got := [...]int{found(ana.ID, "cheesecake", true), found(ana.ID, "100% citron total", true), found(ana.ID, "citrón", true), found(ana.ID, "100_", true),
		found(ana.ID, "cheesecake", false), found(bo.ID, "cheesecake", true)}; got != [...]int{1, 1, 1, 0, 0, 0} {
		t.Errorf("found %v", got)
	}
	_, other := s.ReceiptText(ctx, bo.ID, e.ID)
	for name, err := range map[string]error{"read from another space": other, "set from there": set(bo.ID, r.ID, "x"), "another photo's": set(ana.ID, "old", "x")} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if err := s.DeleteEntry(ctx, ana.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutEntry(ctx, ana.ID, e); err != nil {
		t.Fatal(err)
	}
	read("Cheesecake 100% citron\nTotal 7,90")

	second := attach(t, s, ana.ID, e.ID)
	read("")
	if found(ana.ID, "cheesecake", true) != 0 {
		t.Error("found by the text of the photo replaced")
	}
	if err := s.ForgetLooseReceipts(ctx, due(t, s, 0)); err != nil {
		t.Fatal(err)
	}
	kept(0)
	if err := errors.Join(set(ana.ID, second.ID, "Again"), s.DeleteUser(ctx, ana.ID)); err != nil {
		t.Fatal(err)
	}
	kept(0)
}
