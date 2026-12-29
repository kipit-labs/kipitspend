package entries

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// A year still running is compared with the year before to the same day, the person's; a past one with all of it.
func TestYear(t *testing.T) {
	s, f := newService()
	in, out := domain.Income, domain.Expense
	f.cats = map[string][]domain.CategoryMonth{
		"2026-01-01..2026-12-31": {{Month: "2026-01", Kind: out, CategoryID: "food", Amount: 5}, {Month: "2026-03", Kind: out, CategoryID: "food", Amount: 7},
			{Month: "2026-03", Kind: in, CategoryID: "pay", Amount: 100}},
		"2025-01-01..2025-06-30": {{Month: "2025-03", Kind: out, CategoryID: "food", Amount: 2}, {Month: "2025-06", Kind: out, CategoryID: "fun", Amount: 3}},
		"2025-01-01..2025-12-31": {{Month: "2025-12", Kind: out, CategoryID: "fun", Amount: 9}},
	}
	s.clock = clock{time.Date(2026, 6, 30, 1, 0, 0, 0, time.UTC)}
	y, err := s.Year(ctx, me, "")
	if err != nil || y.Year != "2026" || y.Currency != "EUR" || y.ComparedTo != "2025-06-30" || y.Total != (domain.Totals{Income: 100, Expense: 12}) ||
		y.Before != (domain.Totals{Expense: 5}) {
		t.Fatalf("year %+v, %v", y, err)
	}
	march := YearMonth{domain.MonthTotals{Month: "2026-03", Totals: domain.Totals{Income: 100, Expense: 7}}, domain.Totals{Expense: 2}}
	if len(y.Months) != 12 || y.Months[2] != march || y.Months[5].Before.Expense != 3 || y.Months[11].Month != "2026-12" {
		t.Fatalf("months %+v", y.Months)
	}
	if !slices.Equal(y.ByCategory, []YearCategory{{"pay", in, 100, 0}, {"food", out, 12, 2}, {"fun", out, 0, 3}}) {
		t.Fatalf("by category %+v", y.ByCategory)
	}

	// Still June 29th in New York.
	west := me
	west.User.TimeZone = "America/New_York"
	if y, _ := s.Year(ctx, west, "2026"); y.ComparedTo != "2025-06-29" {
		t.Fatalf("in New York, to %s", y.ComparedTo)
	}
	s.clock = clock{time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC)}
	if y, _ := s.Year(ctx, me, "2028"); y.ComparedTo != "2027-02-28" {
		t.Fatalf("on February 29th, to %s", y.ComparedTo)
	}
	if y, _ := s.Year(ctx, me, "2026"); y.ComparedTo != "2025-12-31" || y.Before.Expense != 9 {
		t.Fatalf("a past year %+v", y)
	}
	for _, bad := range []string{"26", "abcd", "0000", "20260"} {
		if _, err := s.Year(ctx, me, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
