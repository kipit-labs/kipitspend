package sqlite

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

func TestRecurring(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, b := newOwner(t, s, "a@b.c"), newOwner(t, s, "b@b.c")
	if err := s.SetTimeZone(ctx, a.ID, "Europe/Paris"); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedCategories(ctx, a.ID, []domain.Category{{Kind: domain.Expense, Name: "Rent", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListCategories(ctx, a.ID)
	r := domain.Recurring{ID: ids.New(), Kind: domain.Expense, Amount: 1000, Currency: "USD", Rate: "0.9", CategoryID: cs[0].ID,
		Note: "Rent", Every: 1, Unit: domain.Month, AnchorDay: 31, NextDate: "2026-01-31", CreatedBy: a.ID}
	if err := s.PutRecurring(ctx, a.ID, r); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRecurring(ctx, b.ID, r); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b replaces a's: %v", err)
	}
	if got, err := s.GetRecurring(ctx, a.ID, r.ID); err != nil || !reflect.DeepEqual(got, r) {
		t.Fatalf("read back %+v, %v", got, err)
	}
	if _, err := s.GetRecurring(ctx, b.ID, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b reads a's: %v", err)
	}
	if list, _ := s.ListRecurring(ctx, b.ID); len(list) != 0 {
		t.Fatalf("b lists %+v", list)
	}

	due, err := s.DueRecurring(ctx, "", "2026-01-31")
	if err != nil || len(due) != 1 || due[0].Space != a.ID || due[0].TimeZone != "Europe/Paris" || due[0].SpaceCurrency != "EUR" {
		t.Fatalf("due %+v, %v", due, err)
	}
	if due, _ := s.DueRecurring(ctx, b.ID, "2026-01-31"); len(due) != 0 {
		t.Fatalf("b's due %+v", due)
	}
	if due, _ := s.DueRecurring(ctx, "", "2026-01-30"); len(due) != 0 {
		t.Fatalf("due early %+v", due)
	}

	at := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	e := domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: "2026-01-31", Amount: 1000, Currency: "USD", Rate: "0.9", HomeAmount: 900,
		CategoryID: cs[0].ID, RecurringID: r.ID, CreatedAt: at, UpdatedAt: at}
	if moved, err := s.MakeRecurring(ctx, due[0], e, nil, "2026-02-28"); err != nil || !moved {
		t.Fatalf("made: %v, %v", moved, err)
	}
	// A run that read the template before: it was moved, nothing happens.
	e2 := e
	e2.ID = ids.New()
	if moved, err := s.MakeRecurring(ctx, due[0], e2, nil, "2026-02-28"); err != nil || moved {
		t.Fatalf("made twice: %v, %v", moved, err)
	}
	// The date made already (a crash between, the template moved back): the template moves, no second entry.
	back := r
	back.NextDate = "2026-01-31"
	if err := s.PutRecurring(ctx, a.ID, back); err != nil {
		t.Fatal(err)
	}
	if moved, err := s.MakeRecurring(ctx, due[0], e2, nil, "2026-02-28"); err != nil || !moved {
		t.Fatalf("again: %v, %v", moved, err)
	}
	es, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10)
	if len(es) != 1 || es[0].RecurringID != r.ID {
		t.Fatalf("entries %+v", es)
	}
	// An edit keeps the template it came from.
	edited := es[0]
	edited.Amount = 2000
	if got, err := s.PutEntry(ctx, a.ID, edited); err != nil || got.RecurringID != r.ID {
		t.Fatalf("edited %+v, %v", got, err)
	}

	// Its entries alone, with their total.
	other := domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: "2026-01-31", Amount: 50, Currency: "EUR", HomeAmount: 50,
		CategoryID: cs[0].ID, CreatedAt: at, UpdatedAt: at}
	if _, err := s.PutEntry(ctx, a.ID, other); err != nil {
		t.Fatal(err)
	}
	its := domain.EntryFilter{RecurringID: r.ID}
	if es, err := s.ListEntries(ctx, a.ID, its, 10); err != nil || len(es) != 1 || es[0].ID != e.ID {
		t.Fatalf("its entries %+v, %v", es, err)
	}
	if tot, err := s.EntryTotals(ctx, a.ID, its); err != nil || tot != (domain.Totals{Expense: 900}) {
		t.Fatalf("its total %+v, %v", tot, err)
	}
	if es, _ := s.ListEntries(ctx, b.ID, its, 10); len(es) != 0 {
		t.Fatalf("b reads a's: %+v", es)
	}
	if err := s.DeleteEntry(ctx, a.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	// Deleted and put back, it is the template's again; another space's template, or one gone, links nothing.
	if err := s.DeleteEntry(ctx, a.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PutEntry(ctx, a.ID, edited); err != nil || got.RecurringID != r.ID {
		t.Fatalf("put back %+v, %v", got, err)
	}
	if err := s.SeedCategories(ctx, b.ID, []domain.Category{{Kind: domain.Expense, Name: "Rent", Icon: "x", Colour: "#a3e635"}}); err != nil {
		t.Fatal(err)
	}
	bcs, _ := s.ListCategories(ctx, b.ID)
	theirs := edited
	theirs.ID, theirs.CategoryID, theirs.Date = ids.New(), bcs[0].ID, "2026-03-31"
	if got, err := s.PutEntry(ctx, b.ID, theirs); err != nil || got.RecurringID != "" {
		t.Fatalf("b links a's template: %+v, %v", got, err)
	}

	// Paused, it isn't due.
	back.Paused = true
	_ = s.PutRecurring(ctx, a.ID, back)
	if due, _ := s.DueRecurring(ctx, "", "2027-01-01"); len(due) != 0 {
		t.Fatalf("paused due %+v", due)
	}

	if err := s.DeleteRecurring(ctx, b.ID, r.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("b deletes a's: %v", err)
	}
	if err := s.DeleteRecurring(ctx, a.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if es, _ := s.ListEntries(ctx, a.ID, domain.EntryFilter{}, 10); len(es) != 1 || es[0].RecurringID != "" {
		t.Fatalf("its entries stay: %+v", es)
	}
	if u, _ := s.GetUser(ctx, a.ID); u.TimeZone != "Europe/Paris" {
		t.Fatalf("time zone %q", u.TimeZone)
	}
}

// A shared space's template keeps who pays, who it is for and its rule; due, it comes with the space's members and the
// rule, and its entry with its shares, read in the ledger. The member it pays with stays; a deleted rule leaves the
// weights.
func TestSharedRecurring(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a := newOwner(t, s, "a@b.c")
	g, err := s.CreateGroup(ctx, a.ID, domain.Group{Name: "Family", Kind: domain.OtherGroup, Currency: "EUR", CreatedAt: time.Now(),
		Members: []domain.Member{{UserID: a.ID, Name: a.Name, Role: domain.Owner, Weight: 1}, {Name: "Mum", Weight: 1}, {Name: "Dad", Weight: 1}}},
		[]domain.Category{{Kind: domain.Expense, Name: "Gym", Icon: "x", Colour: "#fff"}})
	if err != nil {
		t.Fatal(err)
	}
	payer, mum := g.Members[0].ID, g.Members[1].ID
	rule, err := s.PutRule(ctx, a.ID, g.ID, domain.Rule{ID: ids.New(), Name: "All", Brackets: []domain.Bracket{{BP: 10000}}})
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := s.GroupCategories(ctx, a.ID, g.ID)
	r := domain.Recurring{ID: ids.New(), Kind: domain.Expense, Amount: 3000, Currency: "EUR", CategoryID: cs[0].ID, Every: 1,
		Unit: domain.Month, AnchorDay: 1, NextDate: "2026-01-01", CreatedBy: a.ID, MemberID: payer, For: []string{mum}, RuleID: rule.ID}
	if err := s.PutRecurring(ctx, g.ID, r); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRecurring(ctx, g.ID, r.ID); !reflect.DeepEqual(got, r) {
		t.Fatalf("read back %+v", got)
	}
	due, err := s.DueRecurring(ctx, g.ID, "2026-01-01")
	if err != nil || len(due) != 1 || len(due[0].Members) != 3 || due[0].Rule == nil || due[0].Rule.Brackets[0].BP != 10000 {
		t.Fatalf("due %+v, %v", due, err)
	}
	e := domain.Entry{ID: ids.New(), Kind: domain.Expense, Date: "2026-01-01", Amount: 3000, Currency: "EUR", HomeAmount: 3000,
		CategoryID: cs[0].ID, RecurringID: r.ID, MemberID: payer, RuleID: rule.ID, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	shares := []domain.Share{{MemberID: mum, Amount: 3000}, {MemberID: payer, Amount: 0}}
	if moved, err := s.MakeRecurring(ctx, due[0], e, shares, "2026-02-01"); err != nil || !moved {
		t.Fatalf("made %v, %v", moved, err)
	}
	es, err := s.ListGroupEntries(ctx, a.ID, g.ID)
	if err != nil || len(es) != 1 || es[0].MemberID != payer || es[0].RuleID != rule.ID || len(es[0].Shares) != 2 {
		t.Fatalf("ledger %+v, %v", es, err)
	}
	if es[0].RecurringID != r.ID {
		t.Fatalf("the ledger's entry doesn't tell its template: %+v", es[0])
	}
	ge := es[0]
	ge.RecurringID, ge.Note = "", "Gym"
	if got, err := s.PutGroupEntry(ctx, a.ID, g.ID, ge); err != nil || got.RecurringID != r.ID {
		t.Fatalf("edited %+v, %v", got, err)
	}
	if err := s.RemoveMember(ctx, a.ID, g.ID, g.Members[2].ID); err != nil {
		t.Fatalf("a member the template doesn't name: %v", err)
	}
	if err := s.DeleteGroupEntry(ctx, a.ID, g.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveMember(ctx, a.ID, g.ID, payer); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("removing the payer: %v", err)
	}
	if err := s.DeleteRule(ctx, a.ID, g.ID, rule.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRecurring(ctx, g.ID, r.ID); got.RuleID != "" || got.MemberID != payer {
		t.Fatalf("after deleting the rule %+v", got)
	}
}
