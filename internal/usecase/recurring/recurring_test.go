package recurring

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

// fake is the store in memory: one owner's categories, templates and the entries they made.
type fake struct {
	domain.CategoryRepository
	domain.EntryRepository
	domain.BudgetRepository
	domain.PaymentMethodRepository
	ts      map[string]domain.Recurring
	made    []domain.Entry
	home    string
	zone    string
	stolen  bool // the next MakeRecurring finds the template moved by another run
	shares  [][]domain.Share
	failPut error
}

func (f *fake) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	switch id {
	case "rent":
		return domain.Category{ID: id, Kind: domain.Expense}, nil
	case "old":
		return domain.Category{ID: id, Kind: domain.Expense, Archived: true}, nil
	}
	return domain.Category{}, domain.ErrNotFound
}

func (f *fake) GetMethod(_ context.Context, _, id string) (domain.PaymentMethod, error) {
	if id == "card" {
		return domain.PaymentMethod{ID: id}, nil
	}
	return domain.PaymentMethod{}, domain.ErrNotFound
}

func (f *fake) ListRecurring(context.Context, string) ([]domain.Recurring, error) {
	var out []domain.Recurring
	for _, r := range f.ts {
		out = append(out, r)
	}
	return out, nil
}

func (f *fake) GetRecurring(_ context.Context, _, id string) (domain.Recurring, error) {
	if r, ok := f.ts[id]; ok {
		return r, nil
	}
	return domain.Recurring{}, domain.ErrNotFound
}

func (f *fake) PutRecurring(_ context.Context, _ string, r domain.Recurring) error {
	f.ts[r.ID] = r
	return f.failPut
}

func (f *fake) DeleteRecurring(_ context.Context, _, id string) error {
	delete(f.ts, id)
	return nil
}

func (f *fake) DueRecurring(_ context.Context, _, date string) ([]domain.Due, error) {
	var out []domain.Due
	for _, r := range f.ts {
		if !r.Paused && r.NextDate <= date {
			out = append(out, domain.Due{Recurring: r, Space: "me", SpaceCurrency: f.home, TimeZone: f.zone})
		}
	}
	return out, nil
}

func (f *fake) MakeRecurring(_ context.Context, d domain.Due, e domain.Entry, shares []domain.Share, next string) (bool, error) {
	if f.stolen || f.ts[d.ID].NextDate != d.NextDate {
		return false, nil
	}
	f.made = append(f.made, e)
	f.shares = append(f.shares, shares)
	r := f.ts[d.ID]
	r.NextDate = next
	f.ts[d.ID] = r
	return true, nil
}

// LastRate is the person's "0.8" from CHF alone.
func (f *fake) LastRate(_ context.Context, owner, from, _ string) (string, error) {
	if owner == "me" && from == "CHF" {
		return "0.8", nil
	}
	return "", domain.ErrNotFound
}

func (f *fake) KeptRates(context.Context, string, string, string, string) ([]domain.DayRate, error) {
	return nil, nil
}
func (f *fake) KeepRates(context.Context, string, string, []domain.DayRate) error { return nil }

// rates is a source with a rate on two days, for any pair; down, it doesn't answer.
type rates struct{ down bool }

func (r *rates) Rates(context.Context, string, string, string, string) ([]domain.DayRate, error) {
	if r.down {
		return nil, domain.ErrUnavailable
	}
	return []domain.DayRate{{Of: "2026-12-04", Rate: "0.9"}, {Of: "2026-12-14", Rate: "0.95"}}, nil
}

// A template without a rate of its own gives each entry its date's, the last one used while the source is down; none
// at all, it waits for the next run. Without daily rates it can't be made; one with a rate keeps to it.
func TestDailyRates(t *testing.T) {
	s, f, _ := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	in := rent("2026-12-05", 10, domain.Day)
	in.Amount = 1000
	in.Currency = "CHF"
	if _, err := s.Create(ctx, me, in); !errors.Is(err, entries.ErrRate) {
		t.Fatalf("no rate, no source: %v", err)
	}
	src := &rates{}
	s.entries.RatesFrom(src)
	r, err := s.Create(ctx, me, in)
	if err != nil || r.Rate != "" {
		t.Fatalf("created %+v, %v", r, err)
	}
	if made, err := s.Run(ctx, ""); made != 2 || err != nil || f.made[0].Rate != "0.9" || f.made[0].HomeAmount != 900 ||
		f.made[1].Rate != "0.95" || f.made[1].HomeAmount != 950 {
		t.Fatalf("made %d, %+v, %v", made, f.made, err)
	}
	usd := in
	usd.Currency = "USD"
	if _, err := s.Create(ctx, me, usd); err != nil {
		t.Fatal(err)
	}
	fixed := in
	fixed.Rate = "0.7"
	if r, err := s.Create(ctx, me, fixed); err != nil || r.Rate != "0.7" {
		t.Fatalf("its own rate: %+v, %v", r, err)
	}
	r.NextDate = "2026-12-05"
	f.ts[r.ID] = r
	f.made, src.down = nil, true
	if made, err := s.Run(ctx, ""); made != 4 || err == nil {
		t.Fatalf("source down: %d, %v", made, err)
	}
	for _, e := range f.made {
		if want := map[bool]string{true: "0.8", false: "0.7"}[e.RecurringID == r.ID]; e.Rate != want || e.Currency != "CHF" {
			t.Errorf("source down: %+v, want at %s", e, want)
		}
	}
}

func newService(now time.Time) (*Service, *fake, *clock) {
	f := &fake{ts: map[string]domain.Recurring{}, home: "EUR"}
	c := &clock{now}
	return NewService(f, entries.NewService(f, f, f, f, c), nil, c), f, c
}

var me = domain.PersonalAccess(domain.User{Account: accounts.Account{ID: "me"}, HomeCurrency: "EUR"})

func rent(date string, every int, unit domain.Unit) Input {
	return Input{Input: entries.Input{Kind: domain.Expense, Date: date, Amount: 95000, Currency: "EUR", CategoryID: "rent",
		Note: "Rent"}, Every: every, Unit: unit}
}

func TestNext(t *testing.T) {
	for _, c := range []struct {
		date   string
		every  int
		unit   domain.Unit
		anchor int
		want   string
	}{
		{"2026-12-30", 3, domain.Day, 30, "2027-01-02"},
		{"2026-12-28", 2, domain.Week, 28, "2027-01-11"},
		{"2026-01-31", 1, domain.Month, 31, "2026-02-28"},
		{"2026-02-28", 1, domain.Month, 31, "2026-03-31"},
		{"2024-01-31", 1, domain.Month, 31, "2024-02-29"},
		{"2026-11-30", 3, domain.Month, 30, "2027-02-28"},
		{"2026-12-15", 12, domain.Month, 15, "2027-12-15"},
	} {
		if got := Next(c.date, c.every, c.unit, c.anchor); got != c.want {
			t.Errorf("Next(%s, %d %s, %d) = %s, want %s", c.date, c.every, c.unit, c.anchor, got, c.want)
		}
	}
}

func TestCreateRefuses(t *testing.T) {
	s, f, _ := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	for name, in := range map[string]Input{
		"every 0":      rent("2026-12-01", 0, domain.Month),
		"every 1001":   rent("2026-12-01", 1001, domain.Month),
		"unit":         rent("2026-12-01", 1, "year"),
		"no date":      rent("", 1, domain.Month),
		"archived":     {Input: entries.Input{Kind: domain.Expense, Date: "2026-12-01", Amount: 1, Currency: "EUR", CategoryID: "old"}, Every: 1, Unit: domain.Day},
		"their method": {Input: entries.Input{Kind: domain.Expense, Date: "2026-12-01", Amount: 1, Currency: "EUR", CategoryID: "rent", MethodID: "x"}, Every: 1, Unit: domain.Day},
		"someone else": {Input: entries.Input{Kind: domain.Expense, Date: "2026-12-01", Amount: 1, Currency: "EUR", CategoryID: "x"}, Every: 1, Unit: domain.Day},
	} {
		var ce *domain.Error
		if _, err := s.Create(ctx, me, in); !errors.As(err, &ce) || !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(f.ts) != 0 {
		t.Fatalf("stored %+v", f.ts)
	}
}

// A template makes every date up to the owner's today once, whoever else runs; then the next ones as days pass.
func TestRun(t *testing.T) {
	s, f, c := newService(time.Date(2026, 3, 30, 23, 30, 0, 0, time.UTC))
	in := rent("2026-01-31", 1, domain.Month)
	in.MethodID = "card"
	r, err := s.Create(ctx, me, in)
	if err != nil || r.AnchorDay != 31 || r.MethodID != "card" || r.NextDate != "2026-01-31" {
		t.Fatalf("created %+v, %v", r, err)
	}
	// In Paris it is March 31st already.
	f.zone = "Europe/Paris"
	made, err := s.Run(ctx, "me")
	if err != nil || made != 3 {
		t.Fatalf("made %d, %v", made, err)
	}
	var dates []string
	for _, e := range f.made {
		dates = append(dates, e.Date)
		if e.RecurringID != r.ID || e.HomeAmount != 95000 || e.Rate != "" || e.NoteKey != "rent" || e.MethodID != "card" {
			t.Errorf("entry %+v", e)
		}
	}
	if !slices.Equal(dates, []string{"2026-01-31", "2026-02-28", "2026-03-31"}) || f.ts[r.ID].NextDate != "2026-04-30" {
		t.Fatalf("dates %v", dates)
	}
	if made, _ := s.Run(ctx, "me"); made != 0 {
		t.Fatalf("second run made %d", made)
	}
	c.t = c.t.AddDate(0, 1, 0)
	f.stolen = true
	if made, err := s.Run(ctx, ""); made != 0 || err != nil {
		t.Fatalf("another run moved it: %d, %v", made, err)
	}
}

// A template in another currency converts at its rate into the home currency; one that can't is skipped, told.
func TestRunConverts(t *testing.T) {
	s, f, _ := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	in := rent("2026-12-18", 1, domain.Week)
	in.Currency, in.Rate, in.Amount = "USD", "0.9", 1000
	if _, err := s.Create(ctx, me, in); err != nil {
		t.Fatal(err)
	}
	if made, err := s.Run(ctx, ""); made != 1 || err != nil || f.made[0].HomeAmount != 900 || f.made[0].Rate != "0.9" {
		t.Fatalf("made %d %+v, %v", made, f.made, err)
	}
	f.home = "USD" // changed since: the template now is in it
	for id, r := range f.ts {
		r.NextDate = "2026-12-18"
		f.ts[id] = r
	}
	if made, _ := s.Run(ctx, ""); made != 1 || f.made[1].HomeAmount != 1000 || f.made[1].Rate != "" {
		t.Fatalf("in the home currency now: %+v", f.made[1])
	}
	f.home = "GBP"
	for id, r := range f.ts {
		r.NextDate, r.Rate = "2026-12-18", ""
		f.ts[id] = r
	}
	if made, err := s.Run(ctx, ""); made != 0 || err == nil {
		t.Fatalf("no rate: %d, %v", made, err)
	}
}

// Paused, a template makes nothing; resumed, it starts after today, without the dates missed.
func TestPause(t *testing.T) {
	s, f, c := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	r, _ := s.Create(ctx, me, rent("2026-12-20", 1, domain.Week))
	if r, _ = s.Pause(ctx, me, r.ID, true); !r.Paused {
		t.Fatal("not paused")
	}
	c.t = time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	if made, _ := s.Run(ctx, ""); made != 0 {
		t.Fatalf("paused made %d", made)
	}
	if r, _ = s.Pause(ctx, me, r.ID, false); r.Paused || r.NextDate != "2027-01-17" {
		t.Fatalf("resumed %+v", r)
	}
	if _, err := s.Pause(ctx, me, "nope", true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such: %v", err)
	}

	// Replace keeps the template's archived category, sets the next date.
	r.CategoryID = "old"
	f.ts[r.ID] = r
	in := rent("2027-02-01", 1, domain.Month)
	in.CategoryID = "old"
	if r, err := s.Replace(ctx, me, r.ID, in); err != nil || r.NextDate != "2027-02-01" || r.AnchorDay != 1 || r.Unit != domain.Month {
		t.Fatalf("replaced %+v, %v", r, err)
	}
	if _, err := s.Replace(ctx, me, "nope", in); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such: %v", err)
	}
	if err := s.Delete(ctx, me, r.ID); err != nil || len(f.ts) != 0 {
		t.Fatalf("deleted: %v", err)
	}
	if list, _ := s.List(ctx, me); len(list) != 0 {
		t.Fatalf("listed %v", list)
	}
}

// A shared space's template shares its entries among the members it is for that are still there, by its rule or the
// weights; none left, it fails rather than share it among everyone. A personal one has no shares.
func TestShare(t *testing.T) {
	ms := []domain.Member{{ID: "ana", Weight: 1}, {ID: "bo", Weight: 3}}
	d := domain.Due{Members: ms}
	if sh, err := share(d, 400); err != nil || len(sh) != 2 || sh[1].Amount != 300 {
		t.Fatalf("by weights %+v, %v", sh, err)
	}
	d.For, d.MemberID, d.Rule = []string{"bo", "gone"}, "ana", &domain.Rule{Brackets: []domain.Bracket{{BP: 10000}}}
	if sh, err := share(d, 400); err != nil || len(sh) != 2 || sh[0].Amount != 0 || sh[1].Amount != 400 {
		t.Fatalf("by the rule, for bo %+v, %v", sh, err)
	}
	d.For = []string{"gone"}
	if _, err := share(d, 400); err == nil {
		t.Fatal("shared among nobody")
	}
	if sh, err := share(domain.Due{}, 400); err != nil || sh != nil {
		t.Fatalf("personal %+v, %v", sh, err)
	}
}

// RunOne makes the entries of its template alone, and answers them with its next date.
func TestRunOne(t *testing.T) {
	s, f, _ := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	other, _ := s.Create(ctx, me, rent("2026-12-01", 1, domain.Month))
	r, _ := s.Create(ctx, me, rent("2026-11-01", 4, domain.Week))
	r, made, err := s.RunOne(ctx, me, r)
	if err != nil || r.NextDate != "2026-12-27" || len(made) != 2 || made[0].Date != "2026-11-01" || made[1].Date != "2026-11-29" {
		t.Fatalf("ran %+v, %+v, %v", r, made, err)
	}
	if f.ts[other.ID].NextDate != "2026-12-01" {
		t.Errorf("ran the other: %+v", f.ts[other.ID])
	}
	if again, made, err := s.RunOne(ctx, me, r); err != nil || len(made) != 0 || again.NextDate != r.NextDate {
		t.Errorf("again %+v, %+v, %v", again, made, err)
	}
	viewer := domain.Access{Space: domain.Space{ID: me.Space.ID, Kind: "flat", Currency: "EUR", Role: domain.Viewer}, User: me.User}
	if _, _, err := s.RunOne(ctx, viewer, other); !errors.Is(err, domain.ErrRole) {
		t.Errorf("a viewer: %v", err)
	}
}

// A viewer of a shared space reads its templates, never adds, pauses nor deletes one.
func TestViewerChangesNone(t *testing.T) {
	s, f, _ := newService(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	r, _ := s.Create(ctx, me, rent("2026-12-20", 1, domain.Week))
	viewer := domain.Access{Space: domain.Space{ID: me.Space.ID, Kind: "flat", Currency: "EUR", Role: domain.Viewer}, User: me.User}
	if _, err := s.Create(ctx, viewer, rent("2026-12-20", 1, domain.Week)); !errors.Is(err, domain.ErrRole) {
		t.Errorf("created: %v", err)
	}
	if _, err := s.Pause(ctx, viewer, r.ID, true); !errors.Is(err, domain.ErrRole) {
		t.Errorf("paused: %v", err)
	}
	if err := s.Delete(ctx, viewer, r.ID); !errors.Is(err, domain.ErrRole) || len(f.ts) != 1 {
		t.Errorf("deleted: %v", err)
	}
	if list, err := s.List(ctx, viewer); err != nil || len(list) != 1 {
		t.Errorf("listed %v, %v", list, err)
	}
}
