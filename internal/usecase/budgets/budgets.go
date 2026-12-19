// Package budgets holds each person's monthly limits: one per spending category, one overall.
package budgets

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
)

var (
	ErrLimit    = domain.Coded(domain.ErrInvalid, "invalid_limit", "a limit is a whole number of minor units from 1 to 10^13 - 1, or none")
	ErrCategory = domain.Coded(domain.ErrInvalid, "budget_category", "a budget is on one of your spending categories, or overall")
)

type Service struct {
	budgets    domain.BudgetRepository
	categories domain.CategoryRepository
}

func NewService(budgets domain.BudgetRepository, categories domain.CategoryRepository) *Service {
	return &Service{budgets: budgets, categories: categories}
}

func (s *Service) List(ctx context.Context, ac domain.Access) ([]domain.Budget, error) {
	return s.budgets.ListBudgets(ctx, ac.Space.ID)
}

// Set puts the monthly limit of category (overall for "") at limit; 0 removes it.
func (s *Service) Set(ctx context.Context, ac domain.Access, b domain.Budget) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	if b.MonthLimit < 0 || b.MonthLimit > money.MaxAmount {
		return ErrLimit
	}
	if b.CategoryID != "" {
		c, err := s.categories.GetCategory(ctx, ac.Space.ID, b.CategoryID)
		if domain.IsKind(err, domain.ErrNotFound) || err == nil && c.Kind != domain.Expense {
			return ErrCategory
		} else if err != nil {
			return err
		}
	}
	return s.budgets.SetBudget(ctx, ac.Space.ID, b)
}
