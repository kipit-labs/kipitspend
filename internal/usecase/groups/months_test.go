package groups

import (
	"errors"
	"reflect"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// Ana pays the family's meals: in November Mum owes 30, pays back 20; in December she owes 25 more. December shows
// its own meal and repayment figures, the 10 carried over, and what settles everything as December ends; January's
// entries aren't in it.
func TestMonthOf(t *testing.T) {
	ms := []domain.Member{{ID: "ana", Weight: 1}, {ID: "mum", Weight: 1}}
	meal := func(date string, amount, mum int64) domain.GroupEntry {
		return domain.GroupEntry{ID: date, Kind: domain.Spent, Date: date, Amount: amount, MemberID: "ana",
			Shares: []domain.Share{{MemberID: "ana", Amount: amount - mum}, {MemberID: "mum", Amount: mum}}}
	}
	es := []domain.GroupEntry{ // newest first, as the store gives them
		meal("2027-01-03", 1000, 1000),
		meal("2026-12-31", 4000, 2500),
		{ID: "back", Kind: domain.Transfer, Date: "2026-11-30", Amount: 2000, MemberID: "mum", ToMemberID: "ana"},
		meal("2026-11-02", 5000, 3000),
	}
	got, s := MonthOf(ms, es, "2026-12")
	if len(got) != 1 || got[0].ID != "2026-12-31" {
		t.Fatalf("december's entries %+v", got)
	}
	if s.In != 4000 || s.Spent != 4000 || s.Left != 0 {
		t.Fatalf("december's totals %+v", s)
	}
	want := []Balance{{"ana", 4000, 1500, 3500, 1000}, {"mum", 0, 2500, -3500, -1000}}
	if !reflect.DeepEqual(s.Balances, want) {
		t.Fatalf("balances %+v", s.Balances)
	}
	if !reflect.DeepEqual(s.Close, []Payment{{From: "mum", To: "ana", Amount: 3500}}) {
		t.Fatalf("close %+v", s.Close)
	}
	if got, s := MonthOf(ms, es, "2026-10"); len(got) != 0 || s.Balances[1].Balance != 0 || len(s.Close) != 0 {
		t.Fatalf("a month before anything: %+v %+v", got, s)
	}
}

// Settling December records the payments that bring everyone to zero as it ends, on its last day; the current month's
// on today. A bad month is refused.
func TestSettle(t *testing.T) {
	s, w := newWorld() // today is 2027-01-15
	for _, e := range []EntryInput{
		{Kind: domain.Spent, Date: "2026-12-10", Amount: 600, CategoryID: "food", MemberID: "m-ana", For: []string{"m-bo", "m-sam"}},
		{Kind: domain.Spent, Date: "2027-01-02", Amount: 300, CategoryID: "food", MemberID: "m-ana", For: []string{"m-sam"}},
	} {
		if _, err := s.AddEntry(ctx, "ana", "g", e); err != nil {
			t.Fatal(err)
		}
	}
	m, err := s.Settle(ctx, w.users["ana"], "g", "2026-12")
	if err != nil || len(m.Summary.Close) != 0 || len(m.Entries) != 3 {
		t.Fatalf("december settled: %+v, %v", m, err)
	}
	paid := func(es []domain.GroupEntry) (out []domain.GroupEntry) {
		for _, e := range es {
			if e.Kind == domain.Transfer {
				out = append(out, e)
			}
		}
		return out
	}
	for _, e := range paid(m.Entries) {
		if e.Date != "2026-12-31" || e.ToMemberID != "m-ana" {
			t.Fatalf("payment %+v", e)
		}
	}
	jan, err := s.Settle(ctx, w.users["ana"], "g", "2027-01")
	if p := paid(jan.Entries); err != nil || len(jan.Summary.Close) != 0 || len(p) != 1 || p[0].Date != "2027-01-15" || p[0].Amount != 300 {
		t.Fatalf("january settled today: %+v, %v", jan, err)
	}
	if again, err := s.Settle(ctx, w.users["ana"], "g", "2027-01"); err != nil || len(again.Entries) != len(jan.Entries) {
		t.Fatalf("settled twice: %+v, %v", again, err)
	}
	for _, bad := range []string{"", "2027-13", "2027-1", "nope"} {
		var ce *domain.Error
		if _, err := s.Settle(ctx, w.users["ana"], "g", bad); !errors.As(err, &ce) || ce.Code != "invalid_group" {
			t.Errorf("month %q: %v", bad, err)
		}
		if _, err := s.Entries(ctx, "ana", "g", bad); bad != "" && (!errors.As(err, &ce) || ce.Code != "invalid_group") {
			t.Errorf("month %q read: %v", bad, err)
		}
	}
}

// A trip isn't read month by month unless asked; other groups are unless asked not to; it changes any time.
func TestMonthly(t *testing.T) {
	s, f := newService()
	no := false
	for _, c := range []struct {
		in   Input
		want bool
	}{
		{Input{Name: "Lisbon", Kind: domain.Trip, Currency: "EUR"}, false},
		{Input{Name: "Family", Kind: domain.OtherGroup, Currency: "EUR"}, true},
		{Input{Name: "Flat", Kind: domain.Flat, Currency: "EUR", Monthly: &no}, false},
	} {
		g, err := s.Create(ctx, ana, c.in)
		if err != nil || g.Monthly != c.want {
			t.Errorf("%s: monthly %v, %v", c.in.Name, g.Monthly, err)
		}
	}
	yes := true
	f.g.ID = "g" // the fake keeps the group as given, without its id
	g, err := s.Update(ctx, "ana", "g", Change{Monthly: &yes})
	if err != nil || !g.Monthly {
		t.Fatalf("turned on: %+v, %v", g, err)
	}
}
