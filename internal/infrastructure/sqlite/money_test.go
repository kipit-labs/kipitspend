package sqlite

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// newOwner is a new account on s.
func newOwner(t *testing.T, s *Store, email string) domain.User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: email, Name: email, PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCategories(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	seed := []domain.Category{{Kind: domain.Expense, Name: "Épicerie", Icon: "x", Colour: "#a3e635", Other: true},
		{Kind: domain.Income, Name: "Salary", Icon: "x", Colour: "#a3e635"}}
	for range 2 { // the second seeds nothing
		if err := s.SeedCategories(ctx, a.ID, seed); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := s.ListCategories(ctx, a.ID)
	if err != nil || len(cs) != 2 || cs[0].Name != "Épicerie" || !cs[0].Other || cs[1].Kind != domain.Income {
		t.Fatalf("seeded %+v, %v", cs, err)
	}
	if other, _ := s.ListCategories(ctx, b.ID); len(other) != 0 {
		t.Fatalf("b sees %+v", other)
	}

	// Names are unique per kind whatever the case, accents too; the other kind may have it.
	if _, err := s.CreateCategory(ctx, a.ID, domain.Category{Kind: domain.Expense, Name: "ÉPICERIE", Icon: "x", Colour: "#a3e635"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("same name: %v", err)
	}
	c, err := s.CreateCategory(ctx, a.ID, domain.Category{Kind: domain.Income, Name: "Épicerie", Icon: "x", Colour: "#a3e635"})
	if err != nil || c.Position != 1 || c.ID == "" {
		t.Fatalf("created %+v, %v", c, err)
	}

	if _, err := s.GetCategory(ctx, b.ID, c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's: %v", err)
	}
	c.Name, c.Archived = "Gifts", true
	if err := s.UpdateCategory(ctx, b.ID, c); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b edits a's: %v", err)
	}
	if err := s.UpdateCategory(ctx, a.ID, c); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetCategory(ctx, a.ID, c.ID); got != c {
		t.Fatalf("read back %+v, want %+v", got, c)
	}

	if err := s.OrderCategories(ctx, b.ID, []string{c.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b orders a's: %v", err)
	}
	if err := s.OrderCategories(ctx, a.ID, []string{c.ID, cs[1].ID}); err != nil {
		t.Fatal(err)
	}
	cs, _ = s.ListCategories(ctx, a.ID)
	if cs[1].ID != c.ID || cs[2].ID != seedID(cs, "Salary") {
		t.Fatalf("order %+v", cs)
	}
}

func seedID(cs []domain.Category, name string) string {
	i := slices.IndexFunc(cs, func(c domain.Category) bool { return c.Name == name })
	return cs[i].ID
}

// entry is an entry of category c on date, amount in EUR.
func entry(c domain.Category, date string, amount int64, note string) domain.Entry {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return domain.Entry{ID: ids.New(), Kind: c.Kind, Date: date, Amount: amount, Currency: "EUR", HomeAmount: amount,
		CategoryID: c.ID, Note: note, NoteKey: note, CreatedAt: at, UpdatedAt: at}
}

func TestEntries(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"},
		{Kind: domain.Income, Name: "Salary", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	food, salary := cs[0], cs[1]

	put := func(e domain.Entry) domain.Entry {
		t.Helper()
		got, err := s.PutEntry(ctx, a.ID, e)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	lunch := put(entry(food, "2026-11-30", 1250, "lunch 100%_off"))
	put(entry(food, "2026-12-01", 300, "coffee"))
	put(entry(food, "2026-12-02", 700, "lunch"))
	pay := put(entry(salary, "2026-12-01", 200000, ""))
	usd := entry(food, "2026-12-02", 1000, "")
	usd.Currency, usd.Rate, usd.HomeAmount = "USD", "0.95", 950
	usd = put(usd)

	// Replacing keeps the creation time; another person's id is not theirs to replace.
	again := lunch
	again.Amount, again.HomeAmount, again.UpdatedAt = 1300, 1300, lunch.UpdatedAt.Add(time.Hour)
	again.CreatedAt = again.UpdatedAt
	if got := put(again); !got.CreatedAt.Equal(lunch.CreatedAt) || got.Amount != 1300 {
		t.Fatalf("replaced %+v", got)
	}
	if _, err := s.PutEntry(ctx, b.ID, again); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b replaces a's: %v", err)
	}
	if got, err := s.GetEntry(ctx, a.ID, usd.ID); err != nil || got.Rate != "0.95" || got.HomeAmount != 950 {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if got, _ := s.GetEntry(ctx, a.ID, pay.ID); got.Rate != "" {
		t.Fatalf("home currency rate %q", got.Rate)
	}
	if _, err := s.GetEntry(ctx, b.ID, pay.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's: %v", err)
	}

	list := func(f domain.EntryFilter, limit int) []int64 {
		t.Helper()
		es, err := s.ListEntries(ctx, a.ID, f, limit)
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, e := range es {
			out = append(out, e.Amount)
		}
		return out
	}
	dec := domain.EntryFilter{Month: "2026-12"}
	if got := list(dec, 10); len(got) != 4 || got[3] != 300 && got[3] != 200000 {
		t.Fatalf("december %v", got)
	}
	first := list(dec, 2)
	es, _ := s.ListEntries(ctx, a.ID, dec, 2)
	dec.Before = &domain.Cursor{Date: es[1].Date, ID: es[1].ID}
	if rest := list(dec, 10); len(first)+len(rest) != 4 || slices.ContainsFunc(rest, func(v int64) bool { return slices.Contains(first, v) }) {
		t.Fatalf("pages %v then %v", first, rest)
	}
	if got := list(domain.EntryFilter{Query: "100%_"}, 10); !slices.Equal(got, []int64{1300}) {
		t.Fatalf("search with LIKE's marks: %v", got)
	}
	if got := list(domain.EntryFilter{Query: "lunch"}, 10); len(got) != 2 {
		t.Fatalf("search: %v", got)
	}
	if got := list(domain.EntryFilter{Kind: domain.Income}, 10); !slices.Equal(got, []int64{200000}) {
		t.Fatalf("income: %v", got)
	}
	if got := list(domain.EntryFilter{CategoryID: salary.ID}, 10); !slices.Equal(got, []int64{200000}) {
		t.Fatalf("by category: %v", got)
	}
	if es, _ := s.ListEntries(ctx, b.ID, domain.EntryFilter{}, 10); len(es) != 0 {
		t.Fatalf("b lists %v", es)
	}

	if tot, err := s.EntryTotals(ctx, a.ID, domain.EntryFilter{Month: "2026-12"}); err != nil || tot != (domain.Totals{Income: 200000, Expense: 1950}) {
		t.Fatalf("totals %+v, %v", tot, err)
	}
	ms, err := s.MonthTotals(ctx, a.ID, "2026-07", "2026-12")
	if err != nil || len(ms) != 2 || ms[0] != (domain.MonthTotals{Month: "2026-11", Totals: domain.Totals{Expense: 1300}}) ||
		ms[1].Month != "2026-12" || ms[1].Expense != 1950 {
		t.Fatalf("months %+v, %v", ms, err)
	}
	ct, err := s.CategoryTotals(ctx, a.ID, "2026-12", domain.Expense)
	if err != nil || !slices.Equal(ct, []domain.CategoryTotal{{CategoryID: food.ID, Amount: 1950}}) {
		t.Fatalf("by category %+v, %v", ct, err)
	}

	cm, err := s.CategoryMonths(ctx, a.ID, "2026-11-30", "2026-12-01")
	slices.SortFunc(cm, func(a, b domain.CategoryMonth) int { return cmp.Compare(a.Amount, b.Amount) })
	if err != nil || !slices.Equal(cm, []domain.CategoryMonth{{Month: "2026-12", Kind: domain.Expense, CategoryID: food.ID, Amount: 300},
		{Month: "2026-11", Kind: domain.Expense, CategoryID: food.ID, Amount: 1300},
		{Month: "2026-12", Kind: domain.Income, CategoryID: salary.ID, Amount: 200000}}) {
		t.Fatalf("by month and category %+v, %v", cm, err)
	}

	if _, err := s.LastRate(ctx, a.ID, "USD", "EUR"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no rate yet: %v", err)
	}
	for _, r := range []string{"0.9", "0.95"} {
		if err := s.RememberRate(ctx, a.ID, "USD", "EUR", r); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := s.LastRate(ctx, a.ID, "USD", "EUR"); err != nil || r != "0.95" {
		t.Fatalf("last rate %q, %v", r, err)
	}
	if _, err := s.LastRate(ctx, b.ID, "USD", "EUR"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's rate: %v", err)
	}

	if err := s.DeleteEntry(ctx, b.ID, pay.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b deletes a's: %v", err)
	}
	if err := s.DeleteEntry(ctx, a.ID, pay.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEntry(ctx, a.ID, pay.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted twice: %v", err)
	}
}

// The home currency changes while there is no entry; deleting the account takes its money along.
func TestHomeCurrencyAndDeletion(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a := newOwner(t, s, "a@b.c")
	if a.HomeCurrency != "" {
		t.Fatalf("created with %q", a.HomeCurrency)
	}
	if u, _ := s.GetUser(ctx, a.ID); u.HomeCurrency != "EUR" {
		t.Fatalf("default %q", u.HomeCurrency)
	}
	if err := s.SetHomeCurrency(ctx, a.ID, "USD"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHomeCurrency(ctx, ids.New(), "USD"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such user: %v", err)
	}
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Food", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	if _, err := s.PutEntry(ctx, a.ID, entry(cs[0], "2026-12-01", 100, "")); err != nil {
		t.Fatal(err)
	}
	if err := s.RememberRate(ctx, a.ID, "EUR", "USD", "1.1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHomeCurrency(ctx, a.ID, "GBP"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("with an entry: %v", err)
	}
	if err := s.SetHomeCurrency(ctx, a.ID, "USD"); err != nil {
		t.Fatalf("unchanged: %v", err)
	}

	if err := s.DeleteUser(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"categories", "entries", "rates_used"} {
		if n, err := s.db.NewSelect().Table(table).Count(ctx); err != nil || n != 0 {
			t.Errorf("%s: %d left, %v", table, n, err)
		}
	}
}
