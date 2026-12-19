package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.RecurringRepository = (*Store)(nil)

type recurringRow struct {
	bun.BaseModel `bun:"table:recurring,alias:r"`

	ID         string `bun:"id,pk"`
	SpaceID    string
	Kind       domain.Kind
	Amount     int64
	Currency   string
	Rate       string `bun:",nullzero"`
	CategoryID string
	MethodID   string `bun:",nullzero"`
	Note       string
	Every      int
	Unit       domain.Unit
	AnchorDay  int
	NextDate   string
	Paused     bool
	CreatedAt  time.Time
	CreatedBy  string `bun:",nullzero"`
}

func (r recurringRow) domain() domain.Recurring {
	return domain.Recurring{ID: r.ID, Kind: r.Kind, Amount: r.Amount, Currency: r.Currency, Rate: r.Rate, CategoryID: r.CategoryID,
		MethodID: r.MethodID, Note: r.Note, Every: r.Every, Unit: r.Unit, AnchorDay: r.AnchorDay, NextDate: r.NextDate, Paused: r.Paused,
		CreatedBy: r.CreatedBy}
}

func (s *Store) ListRecurring(ctx context.Context, space string) ([]domain.Recurring, error) {
	var rows []recurringRow
	if err := s.db.NewSelect().Model(&rows).Where("space_id = ?", space).Order("paused", "next_date", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Recurring, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) GetRecurring(ctx context.Context, space, id string) (domain.Recurring, error) {
	var r recurringRow
	err := s.db.NewSelect().Model(&r).Where("id = ? AND space_id = ?", id, space).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) PutRecurring(ctx context.Context, space string, t domain.Recurring) error {
	r := recurringRow{ID: t.ID, SpaceID: space, Kind: t.Kind, Amount: t.Amount, Currency: t.Currency, Rate: t.Rate,
		CategoryID: t.CategoryID, MethodID: t.MethodID, Note: t.Note, Every: t.Every, Unit: t.Unit, AnchorDay: t.AnchorDay, NextDate: t.NextDate,
		Paused: t.Paused, CreatedAt: now(), CreatedBy: t.CreatedBy}
	res, err := s.db.NewInsert().Model(&r).On("CONFLICT (id) DO UPDATE").
		Set("kind = excluded.kind, amount = excluded.amount, currency = excluded.currency, rate = excluded.rate").
		Set("category_id = excluded.category_id, method_id = excluded.method_id, note = excluded.note").
		Set("every = excluded.every, unit = excluded.unit").
		Set("anchor_day = excluded.anchor_day, next_date = excluded.next_date, paused = excluded.paused").
		Where("r.space_id = excluded.space_id").Exec(ctx)
	return affected(res, err)
}

func (s *Store) DeleteRecurring(ctx context.Context, space, id string) error {
	return affected(s.db.NewDelete().Model((*recurringRow)(nil)).Where("id = ? AND space_id = ?", id, space).Exec(ctx))
}

func (s *Store) DueRecurring(ctx context.Context, space, date string) ([]domain.Due, error) {
	var rows []struct {
		recurringRow  `bun:",extend"`
		SpaceCurrency string
		TimeZone      string
	}
	q := s.db.NewSelect().Model(&rows).ColumnExpr("r.*, sp.currency AS space_currency, coalesce(u.time_zone, '') AS time_zone").
		Join("JOIN spaces AS sp ON sp.id = r.space_id").Join("LEFT JOIN users AS u ON u.id = r.created_by").Where("r.paused = 0 AND r.next_date <= ?", date)
	if space != "" {
		q = q.Where("r.space_id = ?", space)
	}
	if err := q.Order("r.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Due, len(rows))
	for i, r := range rows {
		out[i] = domain.Due{Recurring: r.domain(), Space: r.SpaceID, SpaceCurrency: r.SpaceCurrency, TimeZone: r.TimeZone}
	}
	return out, nil
}

func (s *Store) MakeRecurring(ctx context.Context, d domain.Due, e domain.Entry, next string) (bool, error) {
	moved := false
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().Model((*recurringRow)(nil)).Set("next_date = ?", next).
			Where("id = ? AND next_date = ? AND paused = 0", d.ID, d.NextDate).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		moved = true
		r := newEntryRow(d.Space, e)
		_, err = tx.NewInsert().Model(&r).On("CONFLICT (recurring_id, date) WHERE recurring_id IS NOT NULL DO NOTHING").Exec(ctx)
		return mapErr(err)
	})
	return moved, err
}
