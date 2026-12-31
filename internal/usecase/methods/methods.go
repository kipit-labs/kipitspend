// Package methods holds each person's payment methods: theirs to add, change and archive.
package methods

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// MaxName is the longest name, in characters.
const MaxName = 40

// Icons are the lucide icons a method shows one of, the first unless told; web/src/lib/icons.ts draws them.
var Icons = []string{"credit-card", "banknote", "landmark", "smartphone", "wallet", "ticket"}

var (
	ErrInvalid = domain.Coded(domain.ErrInvalid, "invalid_method", "a payment method needs a name of 40 characters at most and one of the app's icons")
	// ErrNameTaken is the categories' code: the same message fits.
	ErrNameTaken = domain.Coded(domain.ErrConflict, "name_taken", "another payment method has this name")
)

type Service struct {
	repo domain.PaymentMethodRepository
}

func NewService(repo domain.PaymentMethodRepository) *Service { return &Service{repo: repo} }

// List is every method of the owner's, archived ones too, by position.
func (s *Service) List(ctx context.Context, owner string) ([]domain.PaymentMethod, error) {
	return s.repo.ListMethods(ctx, owner)
}

// Create adds a method; without an icon, it has the first.
func (s *Service) Create(ctx context.Context, owner, name, icon string) (domain.PaymentMethod, error) {
	if icon == "" {
		icon = Icons[0]
	}
	m := domain.PaymentMethod{Name: strings.TrimSpace(name), Icon: icon}
	if err := valid(m); err != nil {
		return domain.PaymentMethod{}, err
	}
	m, err := s.repo.CreateMethod(ctx, owner, m)
	return m, taken(err)
}

// Update renames the method of id, changes its icon or archives it; nil fields stay.
func (s *Service) Update(ctx context.Context, owner, id string, name, icon *string, archived *bool) (domain.PaymentMethod, error) {
	m, err := s.repo.GetMethod(ctx, owner, id)
	if err != nil {
		return domain.PaymentMethod{}, err
	}
	if name != nil {
		m.Name = strings.TrimSpace(*name)
	}
	if icon != nil {
		m.Icon = *icon
	}
	if archived != nil {
		m.Archived = *archived
	}
	if err := valid(m); err != nil {
		return domain.PaymentMethod{}, err
	}
	return m, taken(s.repo.UpdateMethod(ctx, owner, m))
}

func valid(m domain.PaymentMethod) error {
	if n := utf8.RuneCountInString(m.Name); n == 0 || n > MaxName || !slices.Contains(Icons, m.Icon) {
		return ErrInvalid
	}
	return nil
}

func taken(err error) error {
	if domain.IsKind(err, domain.ErrConflict) {
		return ErrNameTaken
	}
	return err
}
