package groups

import (
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// The mockup's couple at 60/40: Mat put in 1,200, Lea 500 and paid a 64 dinner herself; 1,650 spent in all.
func TestSummarizeCouple(t *testing.T) {
	ms := []domain.Member{{ID: "mat", Weight: 3}, {ID: "lea", Weight: 2}}
	sp, _ := split(ms, 158600, nil)
	dinner, _ := split(ms, 6400, nil)
	es := []domain.GroupEntry{
		{Kind: domain.PutIn, Amount: 120000, MemberID: "mat"},
		{Kind: domain.PutIn, Amount: 43600, MemberID: "lea"},
		{Kind: domain.Spent, Amount: 158600, Shares: sp},
		{Kind: domain.Spent, Amount: 6400, MemberID: "lea", Shares: dinner},
	}
	s := Summarize(ms, es)
	if s.In != 170000 || s.Spent != 165000 || s.Left != 5000 {
		t.Fatalf("totals %+v", s)
	}
	want := []Balance{{"mat", 120000, 99000, 21000, 0}, {"lea", 50000, 66000, -16000, 0}}
	if !reflect.DeepEqual(s.Balances, want) {
		t.Fatalf("balances %+v", s.Balances)
	}
	if !reflect.DeepEqual(s.EvenUp, []Payment{{From: "lea", Amount: 16000}}) {
		t.Fatalf("even up %+v", s.EvenUp)
	}
	// Closing: Lea pays Mat her 160, the pot gives Mat back its 50.
	if !reflect.DeepEqual(s.Close, []Payment{{From: "lea", To: "mat", Amount: 16000}, {From: "", To: "mat", Amount: 5000}}) {
		t.Fatalf("close %+v", s.Close)
	}
	// Recorded, they leave every balance and the pot at zero.
	es = append(es, domain.GroupEntry{Kind: domain.Transfer, Amount: 16000, MemberID: "lea", ToMemberID: "mat"},
		domain.GroupEntry{Kind: domain.Transfer, Amount: 5000, ToMemberID: "mat"})
	s = Summarize(ms, es)
	if s.Left != 0 || s.Balances[0].Balance != 0 || s.Balances[1].Balance != 0 || len(s.Close) != 0 || len(s.EvenUp) != 0 {
		t.Fatalf("after closing %+v", s)
	}
}

// A trip without a pot: each pays for some of the others; the car wasn't for Sam.
func TestSummarizeTrip(t *testing.T) {
	ms := []domain.Member{{ID: "ana", Weight: 1}, {ID: "bo", Weight: 1}, {ID: "cy", Weight: 1}, {ID: "sam", Weight: 1}}
	flat, _ := split(ms, 78000, nil)
	car, ok := split(ms, 12000, []string{"ana", "bo", "cy"})
	if !ok || len(car) != 3 || car[0].Amount != 4000 {
		t.Fatalf("car %+v", car)
	}
	s := Summarize(ms, []domain.GroupEntry{
		{Kind: domain.Spent, Amount: 78000, MemberID: "ana", Shares: flat},
		{Kind: domain.Spent, Amount: 12000, MemberID: "bo", Shares: car},
	})
	if s.Left != 0 || s.In != 90000 {
		t.Fatalf("totals %+v", s)
	}
	got := []int64{s.Balances[0].Balance, s.Balances[1].Balance, s.Balances[2].Balance, s.Balances[3].Balance}
	if !reflect.DeepEqual(got, []int64{78000 - 19500 - 4000, 12000 - 19500 - 4000, -19500 - 4000, -19500}) {
		t.Fatalf("balances %v", got)
	}
	if len(s.Close) > 3 {
		t.Fatalf("%d payments", len(s.Close))
	}
}

// Whatever the entries, the balances add up to what is left, and the closing payments, recorded, leave everyone and
// the pot at zero, in at most members (with the pot) − 1 payments.
func TestSummarizeProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		ms := make([]domain.Member, 1+r.IntN(6))
		for i := range ms {
			ms[i] = domain.Member{ID: strconv.Itoa(i), Weight: 1 + r.Int64N(5)}
		}
		someone := func() string {
			if r.IntN(4) == 0 {
				return ""
			}
			return ms[r.IntN(len(ms))].ID
		}
		var es []domain.GroupEntry
		for range r.IntN(12) {
			e := domain.GroupEntry{Amount: 1 + r.Int64N(100000), MemberID: someone()}
			switch r.IntN(3) {
			case 0:
				e.Kind, e.MemberID = domain.PutIn, ms[r.IntN(len(ms))].ID
			case 1:
				var ids []string
				for _, m := range ms {
					if r.IntN(3) > 0 {
						ids = append(ids, m.ID)
					}
				}
				e.Kind = domain.Spent
				e.Shares, _ = split(ms, e.Amount, ids)
				if e.Shares == nil {
					e.Shares, _ = split(ms, e.Amount, nil)
				}
				var sum int64
				for _, sh := range e.Shares {
					sum += sh.Amount
				}
				if sum != e.Amount {
					t.Fatalf("shares %+v of %d", e.Shares, e.Amount)
				}
			default:
				e.Kind, e.ToMemberID = domain.Transfer, ms[r.IntN(len(ms))].ID
				if e.ToMemberID == e.MemberID {
					continue
				}
			}
			es = append(es, e)
		}
		s := Summarize(ms, es)
		var sum int64
		for _, b := range s.Balances {
			sum += b.Balance
		}
		if sum != s.Left {
			t.Fatalf("balances add to %d, left %d", sum, s.Left)
		}
		if len(s.Close) > len(ms) {
			t.Fatalf("%d payments for %d members and the pot", len(s.Close), len(ms))
		}
		for _, p := range s.Close {
			if p.To == "" {
				es = append(es, domain.GroupEntry{Kind: domain.PutIn, Amount: p.Amount, MemberID: p.From})
			} else {
				es = append(es, domain.GroupEntry{Kind: domain.Transfer, Amount: p.Amount, MemberID: p.From, ToMemberID: p.To})
			}
		}
		after := Summarize(ms, es)
		if after.Left != 0 || len(after.Close) != 0 {
			t.Fatalf("after closing: left %d, %+v (members %+v, entries %+v)", after.Left, after.Close, ms, es)
		}
		for _, b := range after.Balances {
			if b.Balance != 0 {
				t.Fatalf("after closing %+v", after.Balances)
			}
		}
	}
}
