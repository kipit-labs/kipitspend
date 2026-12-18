package sqlite

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.BudgetRepository = (*Store)(nil)

func (s *Store) ListBudgets(ctx context.Context, owner string) ([]domain.Budget, error) {
	out := []domain.Budget{}
	err := s.db.NewSelect().Table("budgets").ColumnExpr("ifnull(category_id, '') AS category_id, month_limit").
		Where("owner_id = ?", owner).OrderExpr("category_id IS NOT NULL, category_id").Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) SetBudget(ctx context.Context, owner string, b domain.Budget) error {
	var category any
	if b.CategoryID != "" {
		category = b.CategoryID
	}
	if b.MonthLimit == 0 {
		_, err := s.db.ExecContext(ctx, "DELETE FROM budgets WHERE owner_id = ? AND category_id IS ?", owner, category)
		return mapErr(err)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO budgets (owner_id, category_id, month_limit) VALUES (?, ?, ?)
		ON CONFLICT (owner_id, ifnull(category_id, '')) DO UPDATE SET month_limit = excluded.month_limit`, owner, category, b.MonthLimit)
	return mapErr(err)
}
