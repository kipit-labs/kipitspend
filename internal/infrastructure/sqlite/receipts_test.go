package sqlite

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"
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
	if _, err := s.AddReceipt(ctx, space, entry, r); err != nil {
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
	if err != nil || e.Receipts != nil {
		t.Fatalf("lunch %+v, %v", e, err)
	}
	return u, e
}

// An entry has its photos in the order they were added, five at most, which its edits leave alone; the file of one
// taken away is to go.
func TestReceipts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	has := func(what string, want ...domain.Receipt) {
		t.Helper()
		if got, err := s.Receipts(ctx, ana.ID, e.ID); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %+v, %v, want %+v", what, got, err, want)
		}
	}
	has("none yet")
	first, second := attach(t, s, ana.ID, e.ID), attach(t, s, ana.ID, e.ID)
	has("two", first, second)
	if got := due(t, s, 2*time.Hour); len(got) != 0 {
		t.Errorf("to remove, held: %v", got)
	}
	e.Note = "Lunch"
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || !slices.Equal(got.Receipts, []domain.Receipt{first, second}) {
		t.Errorf("edited: %+v, %v", got, err)
	}
	if es, _ := s.ListEntries(ctx, ana.ID, domain.EntryFilter{}, 10); len(es) != 1 || !slices.Equal(es[0].Receipts, []domain.Receipt{first, second}) {
		t.Errorf("listed: %+v", es)
	}
	if err := errors.Join(s.RemoveReceipt(ctx, ana.ID, e.ID, first.ID), s.RemoveReceipt(ctx, ana.ID, e.ID, first.ID)); err != nil {
		t.Fatal(err)
	}
	has("the first taken away, twice", second)
	if got := due(t, s, 0); !slices.Equal(got, []string{first.ID}) {
		t.Errorf("once taken away, to remove: %v", got)
	}

	// Sent twice with its key, it is the one added; the second's file, which no entry holds, goes.
	keyed := domain.Receipt{ID: ids.New(), Key: ids.New()}
	again := domain.Receipt{ID: ids.New(), Key: keyed.Key}
	for _, r := range []domain.Receipt{keyed, again} {
		if err := s.AddLooseReceipt(ctx, r.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
		if got, err := s.AddReceipt(ctx, ana.ID, e.ID, r); err != nil || got != keyed {
			t.Errorf("with its key: %+v, %v", got, err)
		}
	}
	has("added once", second, keyed)
	if got := due(t, s, 0); !slices.Equal(got, []string{first.ID, again.ID}) {
		t.Errorf("to remove: %v", got)
	}
	if err := s.ForgetLooseReceipts(ctx, []string{first.ID, again.ID}); err != nil || len(due(t, s, 0)) != 0 {
		t.Errorf("forgotten: %v", err)
	}

	bo := newOwner(t, s, "bo@b.c")
	swept := domain.Receipt{ID: ids.New()}
	_, read := s.Receipts(ctx, bo.ID, e.ID)
	_, given := s.AddReceipt(ctx, bo.ID, e.ID, swept)
	_, late := s.AddReceipt(ctx, ana.ID, e.ID, swept)
	for name, err := range map[string]error{"read from another space": read, "taken away from there": s.RemoveReceipt(ctx, bo.ID, e.ID, second.ID),
		"given from there": given, "swept before it was given": late} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	has("none without its file", second, keyed)

	for range domain.MaxReceipts - 2 {
		attach(t, s, ana.ID, e.ID)
	}
	if _, err := s.AddReceipt(ctx, ana.ID, e.ID, swept); !errors.Is(err, domain.ErrReceiptsFull) {
		t.Errorf("one too many: %v", err)
	}
	for _, r := range mustReceipts(t, s, ana.ID, e.ID) {
		if err := s.RemoveReceipt(ctx, ana.ID, e.ID, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.db.NewSelect().Table("entries").Where("receipts IS NOT NULL").Count(ctx); err != nil || n != 0 {
		t.Errorf("none left isn't NULL: %d, %v", n, err)
	}
}

func mustReceipts(t *testing.T, s *Store, space, entry string) []domain.Receipt {
	t.Helper()
	rs, err := s.Receipts(context.Background(), space, entry)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// An entry's one photo, from before entries had several, is the first of them, and still goes with it.
func TestReceiptMigrated(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	before := fstest.MapFS{}
	files, _ := fs.ReadDir(migrations, "migrations")
	for _, f := range files {
		if f.Name() < "00026" {
			b, _ := fs.ReadFile(migrations, "migrations/"+f.Name())
			before[f.Name()] = &fstest.MapFile{Data: b}
		}
	}
	db, err := openDB(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys = OFF;
		INSERT INTO entries (id, space_id, kind, date, amount, currency, home_amount, note, note_key, created_at, updated_at, receipt) VALUES
			('with', 'ana', 'put_in', '2027-01-01', 1, 'EUR', 1, '', '', '2027-01-01 00:00:00+00:00', '2027-01-01 00:00:00+00:00', '{"id":"r1","type":"image/png","width":4,"height":3}'),
			('without', 'ana', 'put_in', '2027-01-01', 1, 'EUR', 1, '', '', '2027-01-01 00:00:00+00:00', '2027-01-01 00:00:00+00:00', NULL)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := []domain.Receipt{{ID: "r1", Picture: domain.Picture{Type: "image/png", Width: 4, Height: 3}}}
	if got := mustReceipts(t, s, "ana", "with"); !slices.Equal(got, want) {
		t.Errorf("migrated %+v, want %+v", got, want)
	}
	if got := mustReceipts(t, s, "ana", "without"); got != nil {
		t.Errorf("out of nothing: %+v", got)
	}
	if got := due(t, s, 0); len(got) != 0 {
		t.Errorf("to remove, once migrated: %v", got)
	}
	if err := s.DeleteEntry(ctx, "ana", "with"); err != nil {
		t.Fatal(err)
	}
	if got := due(t, s, 11*time.Minute); !slices.Equal(got, []string{"r1"}) {
		t.Errorf("to remove, its entry gone: %v", got)
	}
}

// Undo: a deleted entry put back within ten minutes has all its photos again, itself alone; past them their files are to go.
func TestReceiptPutBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	bo, _ := newLunch(t, s, "bo@b.c", "sub-bo")
	rs := []domain.Receipt{attach(t, s, ana.ID, e.ID), attach(t, s, ana.ID, e.ID)}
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
	if got, err := s.PutEntry(ctx, bo.ID, bos); err != nil || got.Receipts != nil {
		t.Fatalf("the same id in bo's space: %+v, %v", got, err)
	}
	if err := s.DeleteEntry(ctx, bo.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || !slices.Equal(got.Receipts, rs) {
		t.Fatalf("put back: %+v, %v", got, err)
	}
	if got := due(t, s, time.Hour); len(got) != 0 {
		t.Errorf("to remove, its entry back: %v", got)
	}
	remove()
	if got := due(t, s, 11*time.Minute); !slices.Equal(got, []string{rs[0].ID, rs[1].ID}) {
		t.Errorf("to remove after ten minutes: %v", got)
	}
	if got, err := s.PutEntry(ctx, ana.ID, e); err != nil || got.Receipts != nil {
		t.Errorf("put back too late: %+v, %v", got, err)
	}
}

// Whatever takes an entry away gives its photos' files up: deleting it, its space, its owner's account by any way,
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
			want := []string{attach(t, s, ana.ID, e.ID).ID, attach(t, s, g.ID, put.ID).ID, attach(t, s, g.ID, put.ID).ID}
			if got, err := s.GetGroupEntry(ctx, ana.ID, g.ID, put.ID); err != nil || len(got.Receipts) != 2 || got.Receipts[0].ID != want[1] {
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
	read := func(id, want string) {
		t.Helper()
		if got, err := s.ReceiptText(ctx, ana.ID, e.ID, id); err != nil || got.Text != want || got.Articles != nil {
			t.Errorf("text %+v, %v, want %q", got, err, want)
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
	r := attach(t, s, ana.ID, e.ID)
	read(r.ID, "")
	if err := errors.Join(set(ana.ID, r.ID, "Old"), set(ana.ID, r.ID, "Cheesecake 100% citron\nTotal 7,90")); err != nil {
		t.Fatal(err)
	}
	read(r.ID, "Cheesecake 100% citron\nTotal 7,90")
	if got := [...]int{found(ana.ID, "cheesecake", true), found(ana.ID, "100% citron total", true), found(ana.ID, "citrón", true), found(ana.ID, "100_", true),
		found(ana.ID, "cheesecake", false), found(bo.ID, "cheesecake", true)}; got != [...]int{1, 1, 1, 0, 0, 0} {
		t.Errorf("found %v", got)
	}
	_, other := s.ReceiptText(ctx, bo.ID, e.ID, r.ID)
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
	read(r.ID, "Cheesecake 100% citron\nTotal 7,90")

	second := attach(t, s, ana.ID, e.ID)
	read(second.ID, "")
	if err := set(ana.ID, second.ID, "Cheesecake, page 2: tiramisu"); err != nil {
		t.Fatal(err)
	}
	if found(ana.ID, "cheesecake", true) != 1 || found(ana.ID, "tiramisu", true) != 1 {
		t.Error("not found once by either page")
	}
	if err := s.RemoveReceipt(ctx, ana.ID, e.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if found(ana.ID, "citron", true) != 0 || found(ana.ID, "tiramisu", true) != 1 {
		t.Error("found by the text of the photo taken away, or not by the other's")
	}
	if err := s.ForgetLooseReceipts(ctx, due(t, s, 0)); err != nil {
		t.Fatal(err)
	}
	kept(1)
	if err := errors.Join(set(ana.ID, second.ID, "Again"), s.DeleteUser(ctx, ana.ID)); err != nil {
		t.Fatal(err)
	}
	kept(0)
}

// The articles a person corrected are their photo's, kept with its text when it is read again and back with Undo; none is
// not the same as not corrected.
func TestArticles(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, e := newLunch(t, s, "ana@b.c", "sub-ana")
	bo := newOwner(t, s, "bo@b.c")
	r, second := attach(t, s, ana.ID, e.ID), attach(t, s, ana.ID, e.ID)
	as := []domain.Article{{Name: "Tomatoes", Quantity: 450, Price: 2990, Amount: 135}, {Name: "Discount", Amount: -50}}
	has := func(want []domain.Article) {
		t.Helper()
		if got, err := s.ReceiptText(ctx, ana.ID, e.ID, r.ID); err != nil || !reflect.DeepEqual(got.Articles, want) {
			t.Errorf("articles %+v, %v, want %+v", got.Articles, err, want)
		}
	}
	early := s.SetArticles(ctx, ana.ID, e.ID, r.ID, as)
	if err := errors.Join(s.SetReceiptText(ctx, ana.ID, e.ID, r.ID, "TOMATOES  1,35", "tomatoes 1,35"), s.SetArticles(ctx, ana.ID, e.ID, r.ID, as)); err != nil {
		t.Fatal(err)
	}
	has(as)
	for name, err := range map[string]error{"before its text": early, "the other page's": s.SetArticles(ctx, ana.ID, e.ID, second.ID, as),
		"from another space": s.SetArticles(ctx, bo.ID, e.ID, r.ID, nil)} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := errors.Join(s.SetReceiptText(ctx, ana.ID, e.ID, r.ID, "TOMATOES", "tomatoes"), s.DeleteEntry(ctx, ana.ID, e.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutEntry(ctx, ana.ID, e); err != nil {
		t.Fatal(err)
	}
	has(as)
	if err := s.SetArticles(ctx, ana.ID, e.ID, r.ID, []domain.Article{}); err != nil {
		t.Fatal(err)
	}
	has([]domain.Article{})
}
