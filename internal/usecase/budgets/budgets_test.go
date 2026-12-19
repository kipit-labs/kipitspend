package budgets

import (
	"github.com/kipit-labs/kipitid/accounts"

	"context"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type fake struct {
	domain.CategoryRepository
	set []domain.Budget
}

func (f *fake) GetCategory(_ context.Context, _, id string) (domain.Category, error) {
	switch id {
	case "food":
		return domain.Category{ID: id, Kind: domain.Expense}, nil
	case "salary":
		return domain.Category{ID: id, Kind: domain.Income}, nil
	}
	return domain.Category{}, domain.ErrNotFound
}

func (f *fake) ListBudgets(context.Context, string) ([]domain.Budget, error) { return f.set, nil }

func (f *fake) SetBudget(_ context.Context, _ string, b domain.Budget) error {
	f.set = append(f.set, b)
	return nil
}

func TestSet(t *testing.T) {
	f := &fake{}
	s := NewService(f, f)
	ctx := context.Background()
	for _, b := range []domain.Budget{{MonthLimit: 100}, {CategoryID: "food", MonthLimit: 5}, {CategoryID: "food"}} {
		if err := s.Set(ctx, me, b); err != nil {
			t.Errorf("%+v: %v", b, err)
		}
	}
	for b, want := range map[domain.Budget]error{
		{MonthLimit: -1}:                         ErrLimit,
		{MonthLimit: 1e13}:                       ErrLimit,
		{CategoryID: "salary", MonthLimit: 1}:    ErrCategory,
		{CategoryID: "someone's", MonthLimit: 1}: ErrCategory,
	} {
		if err := s.Set(ctx, me, b); !errors.Is(err, want) {
			t.Errorf("%+v: %v, want %v", b, err, want)
		}
	}
	if got, _ := s.List(ctx, me); len(got) != 3 {
		t.Fatalf("stored %+v", got)
	}
}

var me = domain.PersonalAccess(domain.User{Account: accounts.Account{ID: "me"}})
