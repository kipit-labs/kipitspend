package sqlite

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type categoryRuleRow struct {
	bun.BaseModel `bun:"table:category_rules,alias:cr"`

	ID         string `bun:"id,pk"`
	SpaceID    string
	CategoryID string
	Note       string
	Position   int
}

func (s *Store) CategoryRules(ctx context.Context, space string) ([]domain.CategoryRule, error) {
	out := []domain.CategoryRule{}
	err := s.db.NewSelect().Model((*categoryRuleRow)(nil)).ColumnExpr("cr.id, cr.note, cr.category_id, c.kind, c.archived").
		Join("JOIN categories AS c ON c.id = cr.category_id").Where("cr.space_id = ?", space).Order("cr.position", "cr.id").Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) AddCategoryRule(ctx context.Context, space string, r domain.CategoryRule) error {
	_, err := s.db.NewInsert().Model(&categoryRuleRow{ID: r.ID, SpaceID: space, CategoryID: r.CategoryID, Note: r.Note}).
		Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM category_rules WHERE space_id = ?)", space).Exec(ctx)
	return mapErr(err)
}

func (s *Store) OrderCategoryRules(ctx context.Context, space string, order []string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for i, id := range order {
			if err := affected(tx.NewUpdate().Model((*categoryRuleRow)(nil)).Set("position = ?", i).
				Where("id = ? AND space_id = ?", id, space).Exec(ctx)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteCategoryRule(ctx context.Context, space, id string) error {
	return affected(s.db.NewDelete().Model((*categoryRuleRow)(nil)).Where("id = ? AND space_id = ?", id, space).Exec(ctx))
}

func (s *Store) EachNotedEntry(ctx context.Context, space string, fn func(domain.Entry)) error {
	rows, err := s.db.NewSelect().Model((*entryRow)(nil)).Column("id", "kind", "date", "amount", "currency", "category_id", "note").
		Where("space_id = ? AND kind IN ('expense', 'income') AND note_key != ''", space).Order("date DESC", "id DESC").Rows(ctx)
	if err != nil {
		return mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var e domain.Entry
		if err := rows.Scan(&e.ID, &e.Kind, &e.Date, &e.Amount, &e.Currency, &e.CategoryID, &e.Note); err != nil {
			return err
		}
		fn(e)
	}
	return rows.Err()
}

func (s *Store) MoveEntries(ctx context.Context, space string, moves []domain.CategoryMove) (int, error) {
	var moved int64
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, m := range moves {
			res, err := tx.NewUpdate().Model((*entryRow)(nil)).Set("category_id = ?", m.To).Set("updated_at = ?", now()).
				Where("id = ? AND space_id = ? AND category_id = ?", m.EntryID, space, m.From).Exec(ctx)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			moved += n
		}
		return nil
	})
	return int(moved), mapErr(err)
}
