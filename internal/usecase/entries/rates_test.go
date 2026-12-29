package entries

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// source answers for one pair, GBP to EUR, and writes down what it was asked.
type source struct {
	days  []domain.DayRate
	asked []string
	down  bool
}

func (s *source) Rates(_ context.Context, from, to, start, end string) ([]domain.DayRate, error) {
	s.asked = append(s.asked, from+" "+to+" "+start+" "+end)
	if s.down {
		return nil, domain.ErrUnavailable
	}
	var before, in []domain.DayRate
	if from != "GBP" {
		return nil, nil
	}
	for _, d := range s.days {
		if d.Of <= start {
			before = []domain.DayRate{d}
		} else if d.Of <= end {
			in = append(in, d)
		}
	}
	return append(before, in...), nil
}

func TestRates(t *testing.T) {
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) // a Monday, before its rate is out
	_, f := newService()
	src := &source{days: []domain.DayRate{{Of: "2026-12-17", Rate: "1.17"}, {Of: "2026-12-18", Rate: "1.18"}}}
	on := func(now time.Time) *Service {
		s := NewService(f, f, f, f, clock{now})
		s.RatesFrom(src)
		return s
	}
	rate := func(s *Service, date string, want Rate, asked int) {
		t.Helper()
		if got, err := s.Rate(ctx, "me", "GBP", "EUR", date); err != nil || got != want {
			t.Errorf("%s: %+v, %v; want %+v", date, got, err, want)
		}
		if len(src.asked) != asked {
			t.Errorf("%s: asked %q, want %d", date, src.asked, asked)
		}
	}
	s := on(at)
	rate(s, "2026-12-17", Rate{"1.17", "2026-12-17"}, 1)
	rate(s, "2026-12-17", Rate{"1.17", "2026-12-17"}, 1) // kept
	rate(s, "2026-12-20", Rate{"1.18", "2026-12-18"}, 2) // Sunday: Friday's
	rate(s, "2026-12-21", Rate{"1.18", "2026-12-18"}, 3)
	rate(s, "2027-01-31", Rate{"1.18", "2026-12-18"}, 3) // to come: today's
	src.days = append(src.days, domain.DayRate{Of: "2026-12-21", Rate: "1.21"})
	rate(on(at.Add(30*time.Minute)), "2026-12-21", Rate{"1.18", "2026-12-18"}, 3) // asked not long ago
	rate(on(at.Add(8*time.Hour)), "2026-12-21", Rate{"1.21", "2026-12-21"}, 4)
	rate(on(at.AddDate(0, 1, 0)), "2026-12-21", Rate{"1.21", "2026-12-21"}, 4)
	if want := []string{"GBP EUR 2026-12-17 2026-12-17", "GBP EUR 2026-12-20 2026-12-20", "GBP EUR 2026-12-21 2026-12-21",
		"GBP EUR 2026-12-21 2026-12-21"}; !slices.Equal(src.asked, want) {
		t.Errorf("asked %q", src.asked)
	}

	// Down, the latest kept before does; and the last one used where the source has none.
	src.down = true
	rate(on(at.AddDate(0, 1, 0)), "2027-01-10", Rate{"1.21", "2026-12-21"}, 5)
	src.down = false
	f.rates["USDEUR"] = "0.9"
	if got, err := s.Rate(ctx, "me", "USD", "EUR", "2026-12-17"); err != nil || got != (Rate{Rate: "0.9"}) {
		t.Errorf("last used: %+v, %v", got, err)
	}
	if _, err := s.Rate(ctx, "me", "PLN", "EUR", "2026-12-17"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("none: %v", err)
	}
	asked := len(src.asked)
	for _, bad := range [][3]string{{"GBP&x=1", "EUR", "2026-12-17"}, {"GBP", "", "2026-12-17"}, {"GBP", "EUR", "yesterday"}} {
		if _, err := s.Rate(ctx, "me", bad[0], bad[1], bad[2]); !domain.IsKind(err, domain.ErrInvalid) || len(src.asked) != asked {
			t.Errorf("%q: %v, asked %q", bad, err, src.asked)
		}
	}
}

// An entry sent without its rate takes its date's; the one saved stays, whatever else changes.
func TestMissingRate(t *testing.T) {
	s, _ := newService()
	src := &source{days: []domain.DayRate{{Of: "2026-12-01", Rate: "1.2"}, {Of: "2026-12-10", Rate: "1.3"}}}
	s.RatesFrom(src)
	in := lunchIn
	in.Currency, in.Amount, in.Date = "GBP", 1000, "2026-12-02"
	e, err := s.Add(ctx, me, in)
	if err != nil || e.Rate != "1.2" || e.HomeAmount != 1200 {
		t.Fatalf("added %+v, %v", e, err)
	}
	in.Date, in.Amount = "2026-12-11", 2000
	if e, err = s.Put(ctx, me, e.ID, in); err != nil || e.Rate != "1.2" || e.HomeAmount != 2400 {
		t.Fatalf("changed %+v, %v", e, err)
	}
	if e, err = s.Put(ctx, me, ids.New(), in); err != nil || e.Rate != "1.3" {
		t.Fatalf("put new %+v, %v", e, err)
	}
	in.Currency = "PLN"
	if _, err = s.Put(ctx, me, e.ID, in); !errors.Is(err, ErrRate) {
		t.Fatalf("none known: %v", err)
	}
	in.Currency = "ZZZ"
	if _, err = s.Add(ctx, me, in); !errors.Is(err, domain.ErrUnknownCurrency) {
		t.Fatalf("no currency: %v", err)
	}
}
