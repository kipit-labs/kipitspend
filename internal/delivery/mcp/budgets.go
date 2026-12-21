package mcp

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type setBudgetIn struct {
	spaceIn
	CategoryID string `json:"categoryId,omitempty" jsonschema:"an expense category of get_space's; all spending when left out"`
	Amount     string `json:"amount" jsonschema:"the monthly limit: a decimal above zero, in the space's currency"`
}

type budgetOut struct {
	spending
	Currency string `json:"currency"`
	Was      string `json:"was,omitempty" jsonschema:"the limit it replaced; left out for none"`
}

func (t *tools) setBudget(ctx context.Context, me domain.User, in setBudgetIn) (budgetOut, error) {
	ac, err := t.access(ctx, me, in.Space)
	if err != nil {
		return budgetOut{}, err
	}
	cur := ac.Space.Currency
	limit, err := parse(in.Amount, cur)
	if err != nil {
		return budgetOut{}, err
	}
	names, err := t.categoryNames(ctx, ac)
	if err != nil {
		return budgetOut{}, err
	}
	old, err := t.Budgets.List(ctx, ac)
	if err != nil {
		return budgetOut{}, err
	}
	if err := t.Budgets.Set(ctx, ac, domain.Budget{CategoryID: in.CategoryID, MonthLimit: limit}); err != nil {
		return budgetOut{}, err
	}
	out := budgetOut{spending: spending{in.CategoryID, names[in.CategoryID], format(limit, cur)}, Currency: cur}
	for _, b := range old {
		if b.CategoryID == in.CategoryID {
			out.Was = format(b.MonthLimit, cur)
		}
	}
	return out, nil
}
