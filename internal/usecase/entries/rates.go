package entries

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
)

const (
	// A day without a rate of its own yet (it is early, a source is late) is asked again every rateRetry, until
	// rateSettled after it: a weekend's never comes.
	rateRetry   = time.Hour
	rateSettled = 72 * time.Hour
)

// Rate is a rate suggested for a date: the source's, of the day Date, or for "" the last one the person used.
type Rate struct {
	Rate string `json:"rate"`
	Date string `json:"date,omitempty"`
}

// RatesFrom has the days' rates come from src.
func (s *Service) RatesFrom(src domain.RateSource) { s.source = src }

// LastRate is the rate the owner last used from one currency to another; ErrNotFound for none.
func (s *Service) LastRate(ctx context.Context, owner, from, to string) (string, error) {
	return s.entries.LastRate(ctx, owner, from, to)
}

// Rate is the rate to suggest to owner on date, as Rates; ErrNotFound for none.
func (s *Service) Rate(ctx context.Context, owner, from, to, date string) (Rate, error) {
	rs, err := s.Rates(ctx, owner, from, to, []string{date})
	if err != nil {
		return Rate{}, err
	}
	r, ok := rs[date]
	if !ok {
		return Rate{}, domain.ErrNotFound
	}
	return r, nil
}

// Rates are the rates to suggest to owner on dates, those without one left out: the source's of the date (the last day's
// before that had one; for a day to come, today's), else the last one owner used. A source that doesn't answer is no
// error: the latest rate kept before the date does then.
func (s *Service) Rates(ctx context.Context, owner, from, to string, dates []string) (map[string]Rate, error) {
	// Checked before anything leaves the server: a currency code and a date are all the source ever gets.
	for _, c := range []string{from, to} {
		if _, ok := money.Digits(c); !ok {
			return nil, domain.ErrUnknownCurrency
		}
	}
	for _, d := range dates {
		if !validDate(d) {
			return nil, invalid("date")
		}
	}
	out := map[string]Rate{}
	if s.source != nil && len(dates) > 0 {
		if err := s.dayRates(ctx, from, to, dates, out); err != nil {
			return nil, err
		}
	}
	if slices.IndexFunc(dates, func(d string) bool { return out[d].Rate == "" }) < 0 {
		return out, nil
	}
	last, err := s.entries.LastRate(ctx, owner, from, to)
	if domain.IsKind(err, domain.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, d := range dates {
		if out[d].Rate == "" {
			out[d] = Rate{Rate: last}
		}
	}
	return out, nil
}

// dayRates sets in out the source's rates of dates, asking it for the days not kept yet.
func (s *Service) dayRates(ctx context.Context, from, to string, dates []string, out map[string]Rate) error {
	now := s.clock.Now()
	today := now.Format(time.DateOnly)
	days := make([]string, len(dates))
	for i, d := range dates {
		days[i] = min(d, today)
	}
	kept, err := s.entries.KeptRates(ctx, from, to, slices.Min(days), slices.Max(days))
	if err != nil {
		return err
	}
	byDay := map[string]domain.DayRate{}
	for _, k := range kept {
		byDay[k.Date] = k
	}
	var ask []string
	for _, d := range days {
		if k, ok := byDay[d]; !ok || provisional(k, now) {
			ask = append(ask, d)
		}
	}
	answered := false
	if len(ask) > 0 {
		slices.Sort(ask)
		ask = slices.Compact(ask)
		got, err := s.source.Rates(ctx, from, to, ask[0], ask[len(ask)-1])
		answered = err == nil
		var fresh []domain.DayRate
		for _, d := range ask {
			if g, ok := latest(got, d, func(r domain.DayRate) string { return r.Of }); ok {
				g.Date, g.FetchedAt = d, now
				byDay[d] = g
				fresh = append(fresh, g)
			}
		}
		if err := s.entries.KeepRates(ctx, from, to, fresh); err != nil {
			return err
		}
	}
	for i, d := range dates {
		r, ok := byDay[days[i]]
		if !ok && !answered {
			r, ok = latest(kept, days[i], func(r domain.DayRate) string { return r.Date })
		}
		if ok {
			out[d] = Rate{Rate: r.Rate, Date: r.Of}
		}
	}
	return nil
}

// provisional is whether r's day may have got a rate of its own since r was fetched.
func provisional(r domain.DayRate, now time.Time) bool {
	day, _ := time.Parse(time.DateOnly, r.Date)
	return r.Of < r.Date && r.FetchedAt.Before(day.Add(rateSettled)) && now.Sub(r.FetchedAt) >= rateRetry
}

// latest is the last of rs, oldest first, whose day is date or before.
func latest(rs []domain.DayRate, date string, day func(domain.DayRate) string) (domain.DayRate, bool) {
	for _, r := range slices.Backward(rs) {
		if day(r) <= date {
			return r, true
		}
	}
	return domain.DayRate{}, false
}

// missingRate is the rate of an entry in another currency sent without one: the one it has already when only the rest
// changes, else the one Rates suggests; "" for none.
func (s *Service) missingRate(ctx context.Context, ac domain.Access, id string, in Input, mayExist bool) (string, error) {
	if mayExist {
		old, err := s.entries.GetEntry(ctx, ac.Space.ID, id)
		if err == nil && old.Currency == in.Currency {
			return old.Rate, nil
		}
		if err != nil && !domain.IsKind(err, domain.ErrNotFound) {
			return "", err
		}
	}
	r, err := s.Rate(ctx, ac.User.ID, in.Currency, ac.Space.Currency, in.Date)
	if domain.IsKind(err, domain.ErrNotFound) || domain.IsKind(err, domain.ErrInvalid) { // Check says what is wrong
		return "", nil
	}
	return r.Rate, err
}
