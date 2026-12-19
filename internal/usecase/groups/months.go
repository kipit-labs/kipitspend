package groups

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// MonthOf is the entries of month (YYYY-MM) and its summary: what came in and was spent, and what each member put in
// and their part, that month; what each carried over from before it; their balances, what is left, even up and the
// closing payments as it ends. Entries after it don't count.
func MonthOf(members []domain.Member, es []domain.GroupEntry, month string) ([]domain.GroupEntry, Summary) {
	var before, in []domain.GroupEntry
	for _, e := range es {
		switch m := e.Date[:7]; {
		case m < month:
			before = append(before, e)
		case m == month:
			in = append(in, e)
		}
	}
	s := Summarize(members, append(append([]domain.GroupEntry{}, before...), in...))
	carried, own := Summarize(members, before), Summarize(members, in)
	s.In, s.Spent = own.In, own.Spent
	for i := range s.Balances {
		s.Balances[i].PutIn, s.Balances[i].Part = own.Balances[i].PutIn, own.Balances[i].Part
		s.Balances[i].Carried = carried.Balances[i].Balance
	}
	if in == nil {
		in = []domain.GroupEntry{}
	}
	return in, s
}

// Settle records the closing payments of month as it ends, on its last day, or today in the person's time zone for
// the current month: everyone is then at zero up to it. A month already settled records nothing. Its entries and
// summary after.
func (s *Service) Settle(ctx context.Context, ac domain.Access, month string) (Entries, error) {
	if _, _, err := in(ac, domain.Editor); err != nil {
		return Entries{}, err
	}
	if !isMonth(month) {
		return Entries{}, invalid("month")
	}
	m, err := s.Entries(ctx, ac, month)
	if err != nil {
		return Entries{}, err
	}
	last, _ := time.Parse("2006-01", month)
	date := last.AddDate(0, 1, -1).Format(time.DateOnly)
	if today := s.today(ac.User.TimeZone); today < date {
		date = today
	}
	for _, p := range m.Summary.Close {
		in := EntryInput{Kind: domain.Transfer, Date: date, Amount: p.Amount, MemberID: p.From, ToMemberID: p.To}
		if p.To == "" { // owed to the pot: put back in
			in.Kind, in.ToMemberID = domain.PutIn, ""
		}
		if _, err := s.AddEntry(ctx, ac, in); err != nil {
			return Entries{}, err
		}
	}
	return s.Entries(ctx, ac, month)
}

// today is the date now in zone, UTC for "" or a zone the system doesn't know.
func (s *Service) today(zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return s.clock.Now().In(loc).Format(time.DateOnly)
}

func isMonth(s string) bool {
	_, err := time.Parse("2006-01", s)
	return err == nil && len(s) == 7
}
