package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func TestDayRates(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	row := func(date, of, rate string) domain.DayRate {
		return domain.DayRate{Date: date, Of: of, Rate: rate, FetchedAt: at}
	}
	same := func(a, b domain.DayRate) bool {
		ok := a.FetchedAt.Equal(b.FetchedAt)
		a.FetchedAt = b.FetchedAt
		return ok && a == b
	}
	many := make([]domain.DayRate, 5000) // an import's most
	for i := range many {
		d := at.AddDate(0, 0, -5000+i).Format(time.DateOnly)
		many[i] = row(d, d, "1.1")
	}
	for _, rs := range [][]domain.DayRate{nil, many, {row("2026-12-21", "2026-12-18", "1.18"), row("2026-12-25", "2026-12-24", "1.24")},
		{row("2026-12-21", "2026-12-21", "1.21")}} {
		if err := s.KeepRates(ctx, "GBP", "EUR", rs); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		from, start, end string
		want             []domain.DayRate
	}{
		{"GBP", "2026-12-23", "2026-12-24", []domain.DayRate{row("2026-12-21", "2026-12-21", "1.21")}},
		{"GBP", "2026-12-21", "2026-12-31", []domain.DayRate{many[4999], row("2026-12-21", "2026-12-21", "1.21"), row("2026-12-25", "2026-12-24", "1.24")}},
		{"GBP", "1990-01-01", "1990-01-02", []domain.DayRate{}},
		{"USD", "2026-12-21", "2026-12-31", []domain.DayRate{}},
	} {
		if got, err := s.KeptRates(ctx, c.from, "EUR", c.start, c.end); err != nil || !slices.EqualFunc(got, c.want, same) {
			t.Errorf("%s %s to %s: %+v, %v", c.from, c.start, c.end, got, err)
		}
	}
}
