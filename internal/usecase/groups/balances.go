package groups

import "github.com/kipit-labs/kipitspend/internal/domain"

// Balance is where a member stands: what they put in (put in, paid for the group, paid to another; less what they
// got back) against their Part of what was spent. Balance = PutIn − Part: ahead above zero, behind below. In a
// month's summary, PutIn and Part are the month's, and Balance = Carried (the balance as the month starts) + PutIn − Part.
type Balance struct {
	MemberID string `json:"memberId"`
	PutIn    int64  `json:"putIn"`
	Part     int64  `json:"part"`
	Balance  int64  `json:"balance"`
	Carried  int64  `json:"carried"`
}

// Payment is money to move between members; From or To "" is the pot.
type Payment struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
}

// Summary is a group's money: what came in (put in, or paid by members for it), what was spent, what is left, where
// each member stands, the put-ins that bring everyone to their part (EvenUp), and the payments that end the group
// with nothing left and everyone at their part (Close, at most members of the pot − 1).
type Summary struct {
	In       int64     `json:"in"`
	Spent    int64     `json:"spent"`
	Left     int64     `json:"left"`
	Balances []Balance `json:"balances"`
	EvenUp   []Payment `json:"evenUp"`
	Close    []Payment `json:"close"`
}

// Summarize sums es up for members, in their order.
func Summarize(members []domain.Member, es []domain.GroupEntry) Summary {
	at := make(map[string]int, len(members))
	bs := make([]Balance, len(members))
	for i, m := range members {
		at[m.ID], bs[i].MemberID = i, m.ID
	}
	// add puts v on the member of id; the pot ("") isn't a member.
	add := func(id string, putIn, part int64) {
		if i, ok := at[id]; ok && id != "" {
			bs[i].PutIn += putIn
			bs[i].Part += part
		}
	}
	var s Summary
	for _, e := range es {
		switch e.Kind {
		case domain.PutIn:
			s.In += e.Amount
			add(e.MemberID, e.Amount, 0)
		case domain.Spent:
			s.Spent += e.Amount
			if e.MemberID != "" {
				s.In += e.Amount
				add(e.MemberID, e.Amount, 0)
			}
			for _, sh := range e.Shares {
				add(sh.MemberID, 0, sh.Amount)
			}
		case domain.Transfer:
			if e.MemberID == "" {
				s.Left -= e.Amount
			}
			add(e.MemberID, e.Amount, 0)
			add(e.ToMemberID, -e.Amount, 0)
		}
	}
	s.Left += s.In - s.Spent
	for i := range bs {
		bs[i].Balance = bs[i].PutIn - bs[i].Part
		if bs[i].Balance < 0 {
			s.EvenUp = append(s.EvenUp, Payment{From: bs[i].MemberID, Amount: -bs[i].Balance})
		}
	}
	s.Balances = bs
	s.Close = settle(bs, s.Left)
	if s.EvenUp == nil {
		s.EvenUp = []Payment{}
	}
	return s
}

// settle is the payments that bring every balance, and the pot's (what is left in it, owed back), to zero: the one
// most behind pays the one most ahead the smaller of the two, until none is left; each payment zeroes one of them.
func settle(bs []Balance, left int64) []Payment {
	type side struct {
		id  string
		owe int64 // above zero: owes; below: is owed
	}
	sides := []side{{"", left}}
	for _, b := range bs {
		sides = append(sides, side{b.MemberID, -b.Balance})
	}
	out := []Payment{}
	for {
		hi, lo := 0, 0 // most owing, most owed; the first of equals
		for i, s := range sides {
			if s.owe > sides[hi].owe {
				hi = i
			}
			if s.owe < sides[lo].owe {
				lo = i
			}
		}
		if sides[hi].owe <= 0 || sides[lo].owe >= 0 {
			return out
		}
		amount := min(sides[hi].owe, -sides[lo].owe)
		out = append(out, Payment{From: sides[hi].id, To: sides[lo].id, Amount: amount})
		sides[hi].owe -= amount
		sides[lo].owe += amount
	}
}
