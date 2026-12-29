package entries

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// Year is a year at a glance against the year before: in all, by month and by category.
type Year struct {
	Year     string `json:"year"`
	Currency string `json:"currency"`
	// ComparedTo is the last day of the year before that counts: its December 31st, or for a year still running, the
	// same day as today.
	ComparedTo string        `json:"comparedTo"`
	Total      domain.Totals `json:"total"`
	Before     domain.Totals `json:"before"`
	// Months are the twelve.
	Months []YearMonth `json:"months"`
	// ByCategory are the categories used in either year, the largest first.
	ByCategory []YearCategory `json:"byCategory"`
}

// YearMonth is a month's totals, Before the same month's a year earlier.
type YearMonth struct {
	domain.MonthTotals
	Before domain.Totals `json:"before"`
}

// YearCategory is what a category's entries add up to, Before the year before's.
type YearCategory struct {
	CategoryID string      `json:"categoryId"`
	Kind       domain.Kind `json:"kind"`
	Amount     int64       `json:"amount"`
	Before     int64       `json:"before"`
}

// Year is the year (YYYY) of ac's space, the person's current one when "".
func (s *Service) Year(ctx context.Context, ac domain.Access, year string) (Year, error) {
	today := domain.Today(s.clock, ac.User.TimeZone)
	year = cmp.Or(year, today[:4])
	n, err := strconv.Atoi(year)
	if err != nil || len(year) != 4 || n < 1 {
		return Year{}, invalid("year")
	}
	last := time.Date(n-1, 12, 31, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	y := Year{Year: year, Currency: ac.Space.Currency, ComparedTo: last, Months: make([]YearMonth, 12), ByCategory: []YearCategory{}}
	if today[:4] == year {
		y.ComparedTo = last[:4] + today[4:]
		if !validDate(y.ComparedTo) { // February 29th
			y.ComparedTo = last[:4] + "-02-28"
		}
	}
	for i := range y.Months {
		y.Months[i].Month = time.Date(n, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	}
	now, err := s.entries.CategoryMonths(ctx, ac.Space.ID, year+"-01-01", year+"-12-31")
	if err != nil {
		return Year{}, err
	}
	before, err := s.entries.CategoryMonths(ctx, ac.Space.ID, last[:4]+"-01-01", y.ComparedTo)
	if err != nil {
		return Year{}, err
	}
	cats := map[string]*YearCategory{}
	category := func(c domain.CategoryMonth) *YearCategory {
		if cats[c.CategoryID] == nil {
			cats[c.CategoryID] = &YearCategory{CategoryID: c.CategoryID, Kind: c.Kind}
		}
		return cats[c.CategoryID]
	}
	for _, c := range now {
		month, _ := strconv.Atoi(c.Month[5:])
		tally(&y.Total, c)
		tally(&y.Months[month-1].Totals, c)
		category(c).Amount += c.Amount
	}
	for _, c := range before {
		month, _ := strconv.Atoi(c.Month[5:])
		tally(&y.Before, c)
		tally(&y.Months[month-1].Before, c)
		category(c).Before += c.Amount
	}
	for _, c := range cats {
		y.ByCategory = append(y.ByCategory, *c)
	}
	slices.SortFunc(y.ByCategory, func(a, b YearCategory) int {
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(b.Before, a.Before), cmp.Compare(a.CategoryID, b.CategoryID))
	})
	return y, nil
}

func tally(t *domain.Totals, c domain.CategoryMonth) {
	if c.Kind == domain.Income {
		t.Income += c.Amount
	} else {
		t.Expense += c.Amount
	}
}
