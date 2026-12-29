package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type dayRateRow struct {
	bun.BaseModel `bun:"table:day_rates"`

	FromCurrency string `bun:",pk"`
	ToCurrency   string `bun:",pk"`
	Date         string `bun:",pk"`
	OfDate       string
	Rate         string
	FetchedAt    time.Time
}

func (s *Store) KeptRates(ctx context.Context, from, to, start, end string) ([]domain.DayRate, error) {
	var rows []dayRateRow
	before := s.db.NewSelect().Table("day_rates").ColumnExpr("max(date)").
		Where("from_currency = ? AND to_currency = ? AND date < ?", from, to, start)
	err := s.db.NewSelect().Model(&rows).Where("from_currency = ? AND to_currency = ?", from, to).
		Where("date >= coalesce((?), ?) AND date <= ?", before, start, end).Order("date").Scan(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.DayRate, len(rows))
	for i, r := range rows {
		out[i] = domain.DayRate{Date: r.Date, Of: r.OfDate, Rate: r.Rate, FetchedAt: r.FetchedAt}
	}
	return out, nil
}

func (s *Store) KeepRates(ctx context.Context, from, to string, rates []domain.DayRate) error {
	if len(rates) == 0 {
		return nil
	}
	rows := make([]dayRateRow, len(rates))
	for i, r := range rates {
		rows[i] = dayRateRow{FromCurrency: from, ToCurrency: to, Date: r.Date, OfDate: r.Of, Rate: r.Rate, FetchedAt: stamp(r.FetchedAt)}
	}
	// At most 5 000 rows a call (an import's), 6 columns each: SQLite takes 32 766 values a statement.
	_, err := s.db.NewInsert().Model(&rows).On("CONFLICT DO UPDATE").
		Set("of_date = excluded.of_date, rate = excluded.rate, fetched_at = excluded.fetched_at").Exec(ctx)
	return mapErr(err)
}
