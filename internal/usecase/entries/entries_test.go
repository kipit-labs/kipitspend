package entries

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c clock) Now() time.Time { return c.t }

// fakeRepo is one owner's categories and entries in memory; it serves what the service asks of the store and records
// the rates remembered.
type fakeRepo struct {
	domain.CategoryRepository
	domain.PaymentMethodRepository
	cs      map[string]domain.Category
	es      map[string]domain.Entry
	rates   map[string]string
	kept    map[string]domain.DayRate // the source's, by pair and date
	list    []domain.Entry            // what ListEntries answers
	months  []domain.MonthTotals
	filters []domain.EntryFilter
	cats    map[string][]domain.CategoryMonth // by from..to
	keys    map[string]string
	late    bool // a key is found only once it was refused: the same entry sent twice at once
}

func (f *fakeRepo) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	if c, ok := f.cs[id]; ok {
		return c, nil
	}
	return domain.Category{}, domain.ErrNotFound
}

// GetMethod knows the one method "card".
func (f *fakeRepo) GetMethod(_ context.Context, _, id string) (domain.PaymentMethod, error) {
	if id == "card" {
		return domain.PaymentMethod{ID: id}, nil
	}
	return domain.PaymentMethod{}, domain.ErrNotFound
}

func (f *fakeRepo) GetEntry(_ context.Context, _, id string) (domain.Entry, error) {
	if e, ok := f.es[id]; ok {
		return e, nil
	}
	return domain.Entry{}, domain.ErrNotFound
}

func (f *fakeRepo) EntryOfKey(_ context.Context, _, key string) (string, error) {
	if id, ok := f.keys[key]; ok && !f.late {
		return id, nil
	}
	return "", domain.ErrNotFound
}

func (f *fakeRepo) PutEntry(_ context.Context, _ string, e domain.Entry) (domain.Entry, error) {
	if _, used := f.keys[e.Key]; used {
		f.late = false
		return e, domain.ErrConflict
	}
	if e.Key != "" {
		f.keys[e.Key] = e.ID
	}
	f.es[e.ID] = e
	return e, nil
}

func (f *fakeRepo) DeleteEntry(context.Context, string, string) error { return nil }

func (f *fakeRepo) ListEntries(_ context.Context, _ string, fl domain.EntryFilter, limit int) ([]domain.Entry, error) {
	f.filters = append(f.filters, fl)
	return f.list[:min(limit, len(f.list))], nil
}

func (f *fakeRepo) EntryTotals(context.Context, string, domain.EntryFilter) (domain.Totals, error) {
	return domain.Totals{Income: 1, Expense: 2}, nil
}

func (f *fakeRepo) MonthTotals(_ context.Context, _, from, to string) ([]domain.MonthTotals, error) {
	f.filters = append(f.filters, domain.EntryFilter{Month: from + ".." + to})
	return f.months, nil
}

func (f *fakeRepo) CategoryMonths(_ context.Context, _, from, to string) ([]domain.CategoryMonth, error) {
	return f.cats[from+".."+to], nil
}

func (f *fakeRepo) CategoryTotals(context.Context, string, string, domain.Kind) ([]domain.CategoryTotal, error) {
	return []domain.CategoryTotal{}, nil
}

func (f *fakeRepo) ListBudgets(context.Context, string) ([]domain.Budget, error) {
	return []domain.Budget{{MonthLimit: 100000}}, nil
}

func (f *fakeRepo) SetBudget(context.Context, string, domain.Budget) error { return nil }

func (f *fakeRepo) KeptRates(_ context.Context, from, to, start, end string) ([]domain.DayRate, error) {
	var before, in []domain.DayRate
	for _, k := range slices.Sorted(maps.Keys(f.kept)) {
		d, ok := strings.CutPrefix(k, from+to)
		if ok && d < start {
			before = []domain.DayRate{f.kept[k]}
		} else if ok && d <= end {
			in = append(in, f.kept[k])
		}
	}
	return append(before, in...), nil
}

func (f *fakeRepo) KeepRates(_ context.Context, from, to string, rates []domain.DayRate) error {
	for _, r := range rates {
		f.kept[from+to+r.Date] = r
	}
	return nil
}

func (f *fakeRepo) LastRate(_ context.Context, _, from, to string) (string, error) {
	if r, ok := f.rates[from+to]; ok {
		return r, nil
	}
	return "", domain.ErrNotFound
}

func (f *fakeRepo) RememberRate(_ context.Context, _, from, to, rate string) error {
	f.rates[from+to] = rate
	return nil
}

var (
	me      = domain.PersonalAccess(domain.User{Account: accounts.Account{ID: "me"}, HomeCurrency: "EUR"})
	food    = domain.Category{ID: "food", Kind: domain.Expense}
	salary  = domain.Category{ID: "salary", Kind: domain.Income}
	old     = domain.Category{ID: "old", Kind: domain.Expense, Archived: true}
	lunchIn = Input{Kind: domain.Expense, Date: "2026-12-18", Amount: 1250, Currency: "EUR", CategoryID: "food", Note: "  Lunch  with   Ana "}
	now     = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
)

func newService() (*Service, *fakeRepo) {
	f := &fakeRepo{cs: map[string]domain.Category{"food": food, "salary": salary, "old": old},
		es: map[string]domain.Entry{}, rates: map[string]string{}, kept: map[string]domain.DayRate{}, keys: map[string]string{}}
	return NewService(f, f, f, f, clock{now}), f
}

func TestAdd(t *testing.T) {
	s, f := newService()
	e, err := s.Add(ctx, me, lunchIn)
	if err != nil || !ids.Valid(e.ID) || e.HomeAmount != 1250 || e.Rate != "" || e.Note != "Lunch  with   Ana" ||
		e.NoteKey != "lunch with ana" || !e.CreatedAt.Equal(now) {
		t.Fatalf("added %+v, %v", e, err)
	}

	in := lunchIn
	in.Currency, in.Amount, in.Rate = "JPY", 1000, "0.0061"
	if e, err = s.Add(ctx, me, in); err != nil || e.HomeAmount != 610 || e.Rate != "0.0061" {
		t.Fatalf("in yen %+v, %v", e, err)
	}
	if r, _ := s.LastRate(ctx, "me", "JPY", "EUR"); r != "0.0061" {
		t.Fatalf("rate remembered %q", r)
	}
	in.Currency, in.Rate = "EUR", "2"
	if e, _ = s.Add(ctx, me, in); e.Rate != "" || e.HomeAmount != 1000 {
		t.Fatalf("home currency keeps no rate: %+v", e)
	}
	in.MethodID = "card"
	if e, err = s.Add(ctx, me, in); err != nil || e.MethodID != "card" {
		t.Fatalf("with a method %+v, %v", e, err)
	}
	if len(f.es) != 4 {
		t.Fatalf("stored %d", len(f.es))
	}
}

func TestAddRefuses(t *testing.T) {
	s, f := newService()
	for name, c := range map[string]struct {
		set  func(*Input)
		want error
	}{
		"kind":          {func(i *Input) { i.Kind = "transfer" }, ErrInvalid},
		"date":          {func(i *Input) { i.Date = "2026-2-30" }, ErrInvalid},
		"no date":       {func(i *Input) { i.Date = "" }, ErrInvalid},
		"long note":     {func(i *Input) { i.Note = strings.Repeat("é", MaxNote+1) }, ErrInvalid},
		"zero":          {func(i *Input) { i.Amount = 0 }, ErrAmount},
		"negative":      {func(i *Input) { i.Amount = -5 }, ErrAmount},
		"too much":      {func(i *Input) { i.Amount = 1e13 }, ErrAmount},
		"currency":      {func(i *Input) { i.Currency = "XXX" }, domain.ErrUnknownCurrency},
		"no rate":       {func(i *Input) { i.Currency = "USD" }, ErrRate},
		"bad rate":      {func(i *Input) { i.Currency, i.Rate = "USD", "1.1234567" }, ErrRate},
		"zero rate":     {func(i *Input) { i.Currency, i.Rate = "USD", "0" }, ErrRate},
		"rounds to 0":   {func(i *Input) { i.Currency, i.Amount, i.Rate = "USD", 1, "0.4" }, ErrRate},
		"no category":   {func(i *Input) { i.CategoryID = "nope" }, ErrInvalid},
		"other kind":    {func(i *Input) { i.CategoryID = "salary" }, ErrKindMismatch},
		"archived":      {func(i *Input) { i.CategoryID = "old" }, ErrCategoryArchived},
		"income in out": {func(i *Input) { i.Kind = domain.Income }, ErrKindMismatch},
		"method":        {func(i *Input) { i.MethodID = "someone-elses" }, ErrInvalid},
	} {
		in := lunchIn
		c.set(&in)
		if _, err := s.Add(ctx, me, in); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	var ce *domain.Error
	if _, err := s.Add(ctx, me, Input{Kind: domain.Expense, Date: "x"}); !errors.As(err, &ce) || ce.Params["field"] != "date" {
		t.Errorf("field: %v", err)
	}
	if len(f.es) != 0 || len(f.rates) != 0 {
		t.Fatalf("stored %v %v", f.es, f.rates)
	}
	if _, err := s.Add(ctx, domain.PersonalAccess(domain.User{HomeCurrency: "XXX"}), Input{Kind: domain.Expense, Date: "2026-12-18", Amount: 1,
		Currency: "USD", Rate: "1", CategoryID: "food"}); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Errorf("unknown home currency: %v", err)
	}
}

// Put makes or replaces the entry of an id: an entry keeps its archived category, a new one can't take it.
func TestPut(t *testing.T) {
	s, f := newService()
	if _, err := s.Put(ctx, me, "not-an-id", lunchIn); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("bad id: %v", err)
	}
	id := ids.New()
	e, err := s.Put(ctx, me, id, lunchIn)
	if err != nil || e.ID != id {
		t.Fatalf("put %+v, %v", e, err)
	}
	in := lunchIn
	in.CategoryID = "old"
	if _, err := s.Put(ctx, me, id, in); !errors.Is(err, ErrCategoryArchived) {
		t.Fatalf("moved to an archived one: %v", err)
	}
	if _, err := s.Put(ctx, me, ids.New(), in); !errors.Is(err, ErrCategoryArchived) {
		t.Fatalf("new in an archived one: %v", err)
	}
	f.es[id] = domain.Entry{ID: id, CategoryID: "old"}
	in.Amount = 99
	if e, err = s.Put(ctx, me, id, in); err != nil || e.Amount != 99 {
		t.Fatalf("kept its archived one: %+v, %v", e, err)
	}
}

func TestList(t *testing.T) {
	s, f := newService()
	for i := range PageSize + 1 {
		f.list = append(f.list, domain.Entry{ID: ids.New(), Date: "2026-12-01", Amount: int64(i)})
	}
	p, err := s.List(ctx, me, domain.EntryFilter{Month: "2026-12", Query: "  Lunch  WITH "}, "")
	if err != nil || len(p.Entries) != PageSize || p.Next != "2026-12-01_"+f.list[PageSize-1].ID || p.Totals.Expense != 2 {
		t.Fatalf("page of %d, next %q, %v", len(p.Entries), p.Next, err)
	}
	if f.filters[0].Query != "lunch with" {
		t.Fatalf("query %q", f.filters[0].Query)
	}
	if _, err := s.List(ctx, me, domain.EntryFilter{}, p.Next); err != nil || *f.filters[1].Before != (domain.Cursor{Date: "2026-12-01", ID: f.list[PageSize-1].ID}) {
		t.Fatalf("next page from %+v, %v", f.filters[1].Before, err)
	}
	f.list = f.list[:3]
	if p, _ := s.List(ctx, me, domain.EntryFilter{}, ""); p.Next != "" || len(p.Entries) != 3 {
		t.Fatalf("last page %+v", p)
	}
	for _, bad := range []struct {
		f      domain.EntryFilter
		before string
	}{
		{domain.EntryFilter{Month: "2026-13"}, ""},
		{domain.EntryFilter{Kind: "x"}, ""},
		{domain.EntryFilter{}, "2026-12-01"},
		{domain.EntryFilter{}, "2026-12-01_nope"},
		{domain.EntryFilter{}, "nope_" + ids.New()},
	} {
		if _, err := s.List(ctx, me, bad.f, bad.before); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v %q: %v", bad.f, bad.before, err)
		}
	}
}

func TestOverview(t *testing.T) {
	s, f := newService()
	f.months = []domain.MonthTotals{{Month: "2026-01", Totals: domain.Totals{Expense: 5}}, {Month: "2026-03", Totals: domain.Totals{Income: 7}}}
	o, err := s.Overview(ctx, me, "2026-03")
	if err != nil || o.Currency != "EUR" || len(o.Months) != OverviewMonths || len(o.Budgets) != 1 {
		t.Fatalf("overview %+v, %v", o, err)
	}
	var months []string
	for _, m := range o.Months {
		months = append(months, m.Month)
	}
	if !slices.Equal(months, []string{"2025-10", "2025-11", "2025-12", "2026-01", "2026-02", "2026-03"}) ||
		o.Months[3].Expense != 5 || o.Months[5].Income != 7 || o.Months[4] != (domain.MonthTotals{Month: "2026-02"}) {
		t.Fatalf("months %+v", o.Months)
	}
	if f.filters[0].Month != "2025-10..2026-03" || f.filters[1].Month != "2026-03" {
		t.Fatalf("asked %+v", f.filters)
	}
	if o, _ = s.Overview(ctx, me, ""); o.Month != "2026-12" {
		t.Fatalf("this month: %q", o.Month)
	}
	if _, err := s.Overview(ctx, me, "March"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad month: %v", err)
	}
}

// A shared space's money goes through its own page until every page works in any space: the entries here refuse it.
func TestSharedSpaceRefused(t *testing.T) {
	s, _ := newService()
	flat := domain.Access{Space: domain.Space{ID: "flat", Kind: "flat", Currency: "EUR", Role: domain.Owner}, User: me.User}
	if _, err := s.Add(ctx, flat, lunchIn); !errors.Is(err, ErrShared) {
		t.Fatalf("add: %v", err)
	}
	if err := s.Delete(ctx, flat, "e"); !errors.Is(err, ErrShared) {
		t.Fatalf("delete: %v", err)
	}
}
