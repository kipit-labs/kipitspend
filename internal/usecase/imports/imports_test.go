package imports

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/methods"
)

var ctx = context.Background()

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) }

// fake is one owner's store in memory.
type fake struct {
	domain.EntryRepository
	domain.CategoryRuleRepository
	domain.BudgetRepository
	domain.PaymentMethodRepository
	cs       []domain.Category
	rules    []domain.CategoryRule
	es       []domain.Entry
	mappings map[string]string
	fail     string // the method that fails
}

var errDisk = errors.New("disk")

func (f *fake) err(method string) error {
	if f.fail == method {
		return errDisk
	}
	return nil
}

func (f *fake) ListCategories(context.Context, string) ([]domain.Category, error) {
	return f.cs, f.err("ListCategories")
}
func (f *fake) CategoryRules(context.Context, string) ([]domain.CategoryRule, error) {
	return f.rules, f.err("CategoryRules")
}
func (f *fake) SeedCategories(context.Context, string, []domain.Category) error { return nil }
func (f *fake) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	if i := slices.IndexFunc(f.cs, func(c domain.Category) bool { return c.ID == id }); i >= 0 {
		return f.cs[i], nil
	}
	return domain.Category{}, domain.ErrNotFound
}
func (f *fake) CreateCategory(context.Context, string, domain.Category) (domain.Category, error) {
	return domain.Category{}, nil
}
func (f *fake) UpdateCategory(context.Context, string, domain.Category) error { return nil }
func (f *fake) OrderCategories(context.Context, string, []string) error       { return nil }

func (f *fake) ListMethods(context.Context, string) ([]domain.PaymentMethod, error) {
	return []domain.PaymentMethod{{ID: "card", Name: "Card"}}, f.err("ListMethods")
}

func (f *fake) EntryKeys(_ context.Context, _, from, to string) ([]domain.EntryKey, error) {
	var out []domain.EntryKey
	if err := f.err("EntryKeys"); err != nil {
		return nil, err
	}
	for _, e := range f.es {
		if e.Date >= from && e.Date <= to {
			out = append(out, domain.EntryKey{Date: e.Date, Kind: e.Kind, Amount: e.Amount, Currency: cmp.Or(e.Currency, "EUR"), NoteKey: e.NoteKey})
		}
	}
	return out, nil
}

func (f *fake) EachNoteCategory(_ context.Context, _ string, fn func(domain.Kind, string, string)) error {
	if err := f.err("EachNoteCategory"); err != nil {
		return err
	}
	for _, e := range f.es {
		if e.NoteKey != "" {
			fn(e.Kind, e.NoteKey, e.CategoryID)
		}
	}
	return nil
}

func (f *fake) AddEntries(_ context.Context, _ string, es []domain.Entry) error {
	if err := f.err("AddEntries"); err != nil {
		return err
	}
	f.es = append(f.es, es...)
	return nil
}

func (f *fake) EachEntry(_ context.Context, _ string, fn func(domain.Entry) error) error {
	for _, e := range f.es {
		if err := fn(e); err != nil {
			return err
		}
	}
	return nil
}

func (f *fake) Mapping(_ context.Context, _, key string) (string, error) { return f.mappings[key], nil }
func (f *fake) SetMapping(_ context.Context, _, key, m string) error {
	f.mappings[key] = m
	return nil
}

var me = domain.PersonalAccess(domain.User{Account: accounts.Account{ID: "me"}, HomeCurrency: "EUR"})

func newService() (*Service, *fake) {
	f := &fake{mappings: map[string]string{}, cs: []domain.Category{
		{ID: "food", Kind: domain.Expense}, {ID: "shops", Kind: domain.Expense}, {ID: "old", Kind: domain.Expense, Archived: true},
		{ID: "other", Kind: domain.Expense, Other: true}, {ID: "in-other", Kind: domain.Income, Other: true},
	}}
	f.es = []domain.Entry{
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, NoteKey: "coffee", CategoryID: "food", MethodID: "card"},
		{Date: "2026-11-03", Kind: domain.Expense, Amount: 350, NoteKey: "coffee", CategoryID: "food"},
		{Date: "2026-11-01", Kind: domain.Expense, Amount: 999, NoteKey: "cb 1234 market", CategoryID: "food"},
		{Date: "2026-11-05", Kind: domain.Expense, Amount: 500, NoteKey: "cb 5678 market", CategoryID: "shops"},
		{Date: "2026-11-06", Kind: domain.Expense, Amount: 500, NoteKey: "flowers", CategoryID: "old"},
	}
	es := entries.NewService(f, f, f, f, clock{})
	return NewService(f, es, categories.NewService(f), methods.NewService(f), clock{}), f
}

// Duplicates are counted: two coffees against one entry are a duplicate and a new one. Bank numbers in notes don't
// tell shops apart; the latest entry with the note names the category, an archived one doesn't.
func TestCheck(t *testing.T) {
	s, _ := newService()
	got, err := s.Check(ctx, me, []Row{
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, Note: "Coffee"},
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, Note: "COFFEE"},
		{Date: "2026-11-01", Kind: domain.Expense, Amount: 999, Note: "CB 0042 Market"},
		{Date: "2026-11-09", Kind: domain.Expense, Amount: 1, Note: "Flowers"},
		{Date: "2026-11-09", Kind: domain.Income, Amount: 1, Note: "coffee"},
		{Date: "bad", Kind: domain.Expense, Amount: 1},
	})
	want := []Checked{{Duplicate: true, CategoryID: "food"}, {CategoryID: "food"}, {Duplicate: true, CategoryID: "shops"}, {CategoryID: "other"},
		{CategoryID: "in-other"}, {CategoryID: "other"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("checked %+v, %v; want %+v", got, err, want)
	}
	if _, err := s.Check(ctx, me, make([]Row, MaxRows+1)); !errors.Is(err, ErrTooMany) {
		t.Fatalf("too many: %v", err)
	}
}

// The space's rules come before the past notes, the first that fits; a rule on an archived category doesn't count.
func TestCheckByRules(t *testing.T) {
	s, f := newService()
	f.rules = []domain.CategoryRule{{Note: "Flowers", CategoryID: "old", Kind: domain.Expense, Archived: true},
		{Note: "MARKET", CategoryID: "food", Kind: domain.Expense}, {Note: "market", CategoryID: "shops", Kind: domain.Expense}}
	got, err := s.Check(ctx, me, []Row{
		{Date: "2026-11-09", Kind: domain.Expense, Amount: 1, Note: "CB 0042 Market"},
		{Date: "2026-11-09", Kind: domain.Income, Amount: 1, Note: "market"},
		{Date: "2026-11-09", Kind: domain.Expense, Amount: 1, Note: "flowers"},
	})
	want := []Checked{{CategoryID: "food"}, {CategoryID: "in-other"}, {CategoryID: "other"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("checked %+v, %v; want %+v", got, err, want)
	}
}

// rates is a source with one rate from January on, for any pair.
type rates struct{}

func (rates) Rates(_ context.Context, _, _, start, _ string) ([]domain.DayRate, error) {
	if start < "2026-01-01" {
		return nil, nil
	}
	return []domain.DayRate{{Of: "2026-01-01", Rate: "0.2"}}, nil
}

func (*fake) KeptRates(context.Context, string, string, string, string) ([]domain.DayRate, error) {
	return nil, nil
}
func (*fake) KeepRates(context.Context, string, string, []domain.DayRate) error { return nil }
func (*fake) LastRate(context.Context, string, string, string) (string, error) {
	return "", domain.ErrNotFound
}

// Rows in another currency: the check tells their date's rate, the import takes it, or the file's own; the same amount
// in another currency is no duplicate. A row no rate is known for, or in no currency, is named.
func TestCurrencies(t *testing.T) {
	s, f := newService()
	s.entries.RatesFrom(rates{})
	rows := []Row{
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, Note: "Coffee", CategoryID: "food", Currency: "PLN"},
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 1000, Note: "Books", CategoryID: "food", Currency: "PLN", Rate: "0.25"},
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, Note: "Coffee", CategoryID: "food", Currency: "EUR"},
	}
	got, err := s.Check(ctx, me, rows)
	if err != nil || got[0].Duplicate || got[0].Rate != "0.2" || got[1].Rate != "0.25" || !got[2].Duplicate || got[2].Rate != "" {
		t.Fatalf("checked %+v, %v", got, err)
	}
	had := len(f.es)
	if n, skipped, err := s.Import(ctx, me, rows, "", ""); err != nil || n != 2 || skipped != 1 {
		t.Fatalf("imported %d, %d, %v", n, skipped, err)
	}
	if a, b := f.es[had], f.es[had+1]; a.HomeAmount != 70 || a.Rate != "0.2" || a.Currency != "PLN" || b.HomeAmount != 250 || b.Rate != "0.25" {
		t.Fatalf("stored %+v, %+v", a, b)
	}
	for want, bad := range map[*domain.Error]Row{
		entries.ErrRate:           {Date: "2025-11-02", Kind: domain.Expense, Amount: 350, CategoryID: "food", Currency: "PLN"},
		domain.ErrUnknownCurrency: {Date: "2026-11-02", Kind: domain.Expense, Amount: 350, CategoryID: "food", Currency: "ZZZ"},
	} {
		var ce *domain.Error
		if _, _, err := s.Import(ctx, me, []Row{rows[1], bad}, "", ""); !errors.As(err, &ce) || ce.Code != want.Code || ce.Params["row"] != 2 {
			t.Errorf("%s: %v", want.Code, err)
		}
	}
}

func TestImport(t *testing.T) {
	s, f := newService()
	rows := []Row{
		{Date: "2026-11-02", Kind: domain.Expense, Amount: 350, Note: "Coffee", CategoryID: "food"},
		{Date: "2026-11-20", Kind: domain.Expense, Amount: 1200, Note: "Books", CategoryID: "shops"},
		{Date: "2026-11-20", Kind: domain.Expense, Amount: 1200, Note: "Books", CategoryID: "shops"},
	}
	n, skipped, err := s.Import(ctx, me, rows, "Date,Label,Amount", `{"date":0}`)
	if err != nil || n != 2 || skipped != 1 || len(f.es) != 7 || f.mappings["Date,Label,Amount"] != `{"date":0}` {
		t.Fatalf("imported %d, skipped %d, %v; %d entries, %v", n, skipped, err, len(f.es), f.mappings)
	}
	if e := f.es[6]; e.Currency != "EUR" || e.HomeAmount != 1200 || e.NoteKey != "books" || e.ID == "" {
		t.Fatalf("stored %+v", e)
	}
	// The same file again adds nothing.
	if n, skipped, _ := s.Import(ctx, me, rows, "", ""); n != 0 || skipped != 3 {
		t.Fatalf("again: %d, %d", n, skipped)
	}

	// One bad row refuses them all, saying which.
	bad := append(slices.Clone(rows[1:]), Row{Date: "2026-11-21", Kind: domain.Expense, Amount: 0, CategoryID: "food"})
	var ce *domain.Error
	if _, _, err := s.Import(ctx, me, bad, "", ""); !errors.As(err, &ce) || ce.Code != "invalid_amount" || ce.Params["row"] != 3 {
		t.Fatalf("bad row: %v", err)
	}
	bad[2] = Row{Date: "21/11/2026", Kind: domain.Expense, Amount: 1, CategoryID: "food"}
	if _, _, err := s.Import(ctx, me, bad, "", ""); !errors.As(err, &ce) || ce.Params["row"] != 3 || ce.Params["field"] != "date" {
		t.Fatalf("bad date: %v", err)
	}
	if len(f.es) != 7 {
		t.Fatalf("stored %d", len(f.es))
	}
	if _, _, err := s.Import(ctx, me, rows, strings.Repeat("x", MaxHeaderKey+1), ""); !errors.Is(err, ErrMapping) {
		t.Fatalf("long key: %v", err)
	}
	if _, _, err := s.Import(ctx, me, make([]Row, MaxRows+1), "", ""); !errors.Is(err, ErrTooMany) {
		t.Fatalf("too many: %v", err)
	}

	if m, err := s.Mapping(ctx, "me", "nope"); !errors.Is(err, domain.ErrNotFound) || m != "" {
		t.Fatalf("no mapping: %q, %v", m, err)
	}
	var names, ms []string
	if err := s.Export(ctx, me, func(_ domain.Entry, c, m string) error {
		names, ms = append(names, c), append(ms, m)
		return nil
	}); err != nil || len(names) != 7 || ms[0] != "Card" || ms[1] != "" {
		t.Fatalf("export %v %v, %v", names, ms, err)
	}
}

// A failing store fails the call, nothing half done.
func TestStoreFails(t *testing.T) {
	row := []Row{{Date: "2026-11-20", Kind: domain.Expense, Amount: 1, CategoryID: "food"}}
	for _, m := range []string{"EntryKeys", "EachNoteCategory", "CategoryRules", "AddEntries", "ListCategories", "ListMethods"} {
		s, f := newService()
		f.fail = m
		_, cerr := s.Check(ctx, me, row)
		_, _, ierr := s.Import(ctx, me, row, "", "")
		eerr := s.Export(ctx, me, func(domain.Entry, string, string) error { return nil })
		if !errors.Is(cerr, errDisk) && !errors.Is(ierr, errDisk) && !errors.Is(eerr, errDisk) || ierr != nil && len(f.es) != 5 {
			t.Fatalf("%s: %v, %v, %v; %d entries", m, cerr, ierr, eerr, len(f.es))
		}
	}
	// A row that isn't an app error keeps its error as it is.
	if err := atRow(errDisk, 1); !errors.Is(err, errDisk) {
		t.Fatal(err)
	}
}
