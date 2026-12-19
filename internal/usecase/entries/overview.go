package entries

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

const (
	// OverviewMonths is how many months the overview charts, the month itself last.
	OverviewMonths = 6
	// OverviewLatest is how many of the month's entries the overview lists.
	OverviewLatest = 10
)

// Overview is a month at a glance: the totals of it and the months before (Months, oldest first, the month last), its
// spending by category, the limits to measure it against, and its latest entries.
type Overview struct {
	Month      string                 `json:"month"`
	Currency   string                 `json:"currency"`
	Months     []domain.MonthTotals   `json:"months"`
	ByCategory []domain.CategoryTotal `json:"byCategory"`
	Budgets    []domain.Budget        `json:"budgets"`
	Latest     []domain.Entry         `json:"latest"`
}

// Overview is the month (YYYY-MM) of ac's space, the clock's when "".
func (s *Service) Overview(ctx context.Context, ac domain.Access, month string) (Overview, error) {
	if month == "" {
		month = s.clock.Now().Format("2006-01")
	}
	m, err := time.Parse("2006-01", month)
	if err != nil {
		return Overview{}, invalid("month")
	}
	o := Overview{Month: month, Currency: ac.Space.Currency, Months: make([]domain.MonthTotals, OverviewMonths)}
	for i := range o.Months {
		o.Months[i].Month = m.AddDate(0, i-OverviewMonths+1, 0).Format("2006-01")
	}
	got, err := s.entries.MonthTotals(ctx, ac.Space.ID, o.Months[0].Month, month)
	if err != nil {
		return Overview{}, err
	}
	for _, t := range got {
		for i := range o.Months {
			if o.Months[i].Month == t.Month {
				o.Months[i] = t
			}
		}
	}
	if o.ByCategory, err = s.entries.CategoryTotals(ctx, ac.Space.ID, month, domain.Expense); err != nil {
		return Overview{}, err
	}
	if o.Budgets, err = s.budgets.ListBudgets(ctx, ac.Space.ID); err != nil {
		return Overview{}, err
	}
	o.Latest, err = s.entries.ListEntries(ctx, ac.Space.ID, domain.EntryFilter{Month: month}, OverviewLatest)
	return o, err
}
