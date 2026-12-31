package methods

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
)

var ctx = context.Background()

// fakeRepo is one owner's methods in memory.
type fakeRepo struct{ ms []domain.PaymentMethod }

func (f *fakeRepo) ListMethods(context.Context, string) ([]domain.PaymentMethod, error) {
	return slices.Clone(f.ms), nil
}

func (f *fakeRepo) GetMethod(_ context.Context, _, id string) (domain.PaymentMethod, error) {
	if i := slices.IndexFunc(f.ms, func(m domain.PaymentMethod) bool { return m.ID == id }); i >= 0 {
		return f.ms[i], nil
	}
	return domain.PaymentMethod{}, domain.ErrNotFound
}

func (f *fakeRepo) taken(m domain.PaymentMethod) bool {
	return slices.ContainsFunc(f.ms, func(o domain.PaymentMethod) bool { return o.ID != m.ID && strings.EqualFold(o.Name, m.Name) })
}

func (f *fakeRepo) CreateMethod(_ context.Context, _ string, m domain.PaymentMethod) (domain.PaymentMethod, error) {
	if f.taken(m) {
		return domain.PaymentMethod{}, domain.ErrConflict
	}
	m.ID, m.Position = strconv.Itoa(len(f.ms)+1), len(f.ms)
	f.ms = append(f.ms, m)
	return m, nil
}

func (f *fakeRepo) UpdateMethod(_ context.Context, _ string, m domain.PaymentMethod) error {
	if f.taken(m) {
		return domain.ErrConflict
	}
	for i := range f.ms {
		if f.ms[i].ID == m.ID {
			f.ms[i] = m
		}
	}
	return nil
}

func TestMethods(t *testing.T) {
	s := NewService(&fakeRepo{})
	for _, bad := range []string{"", "   ", strings.Repeat("é", MaxName+1)} {
		if _, err := s.Create(ctx, "me", bad, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	card, err := s.Create(ctx, "me", " Card ", "")
	if err != nil || card.Name != "Card" || card.Icon != "credit-card" {
		t.Fatalf("created %+v, %v", card, err)
	}
	// The categories' code: one translation for both.
	if _, err := s.Create(ctx, "me", "CARD", ""); !errors.Is(err, ErrNameTaken) || !errors.Is(err, categories.ErrNameTaken) {
		t.Fatalf("same name: %v", err)
	}
	if _, err := s.Create(ctx, "me", "Gold", "gold"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown icon: %v", err)
	}
	cash, _ := s.Create(ctx, "me", "Cash", "banknote")

	name, archived := "Visa", true
	if card, err = s.Update(ctx, "me", card.ID, &name, nil, &archived); err != nil || card.Name != "Visa" || !card.Archived {
		t.Fatalf("updated %+v, %v", card, err)
	}
	wallet, unknown := "wallet", ""
	if cash, err = s.Update(ctx, "me", cash.ID, nil, &wallet, nil); err != nil || cash.Name != "Cash" || cash.Icon != "wallet" {
		t.Fatalf("new icon %+v, %v", cash, err)
	}
	if _, err := s.Update(ctx, "me", cash.ID, nil, &unknown, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no icon: %v", err)
	}
	empty := " "
	if _, err := s.Update(ctx, "me", card.ID, &empty, nil, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty name: %v", err)
	}
	if _, err := s.Update(ctx, "me", cash.ID, &name, nil, nil); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("rename onto another: %v", err)
	}
	if _, err := s.Update(ctx, "me", "nope", nil, nil, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no such: %v", err)
	}
	if list, err := s.List(ctx, "me"); err != nil || len(list) != 2 || list[1].Name != "Cash" {
		t.Fatalf("list %+v, %v", list, err)
	}
}
