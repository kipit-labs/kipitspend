// Package categories holds each space's categories: seeded on first use in their language, then theirs to rename,
// reorder and archive.
package categories

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// MaxName is the longest name, in characters.
const MaxName = 40

var (
	ErrInvalid       = domain.Coded(domain.ErrInvalid, "invalid_category", "a category needs a kind, a name, an icon and a colour of the palette")
	ErrNameTaken     = domain.Coded(domain.ErrConflict, "name_taken", "another category of this kind has this name")
	ErrOtherRequired = domain.Coded(domain.ErrInvalid, "other_is_required", "the Other category can't be archived")
	ErrOrder         = domain.Coded(domain.ErrInvalid, "invalid_order", "the order lists every category of the kind once")
)

// Palette is the kipit-labs colours a category takes one of (web/src/features/categories has the same).
var Palette = []string{"#ff4fa3", "#8b5cf6", "#3dd6b0", "#f5c518", "#ff6b4a", "#38bdf8", "#a3e635", "#ff9f1c", "#4f6bff", "#e5e5ea"}

// icon is a lucide icon's name.
var icon = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Service struct {
	repo domain.CategoryRepository
}

func NewService(repo domain.CategoryRepository) *Service { return &Service{repo: repo} }

// List is every category of ac's space, archived ones too, by kind and position. The first call seeds them in the
// person's language, and so does one on a space with no category of a kind (a group made before spaces).
func (s *Service) List(ctx context.Context, ac domain.Access) ([]domain.Category, error) {
	cs, err := s.repo.ListCategories(ctx, ac.Space.ID)
	if err != nil || slices.ContainsFunc(cs, isKind(domain.Expense)) && slices.ContainsFunc(cs, isKind(domain.Income)) {
		return cs, err
	}
	if err := s.repo.SeedCategories(ctx, ac.Space.ID, seed(ac.User.Language)); err != nil {
		return nil, err
	}
	return s.repo.ListCategories(ctx, ac.Space.ID)
}

func isKind(k domain.Kind) func(domain.Category) bool {
	return func(c domain.Category) bool { return c.Kind == k }
}

// New is a category to add.
type New struct {
	Kind   domain.Kind `json:"kind"`
	Name   string      `json:"name"`
	Icon   string      `json:"icon"`
	Colour string      `json:"colour"`
}

func (s *Service) Create(ctx context.Context, ac domain.Access, n New) (domain.Category, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Category{}, err
	}
	c := domain.Category{Kind: n.Kind, Name: strings.TrimSpace(n.Name), Icon: n.Icon, Colour: n.Colour}
	if err := valid(c); err != nil {
		return domain.Category{}, err
	}
	c, err := s.repo.CreateCategory(ctx, ac.Space.ID, c)
	return c, taken(err)
}

// Edit is a change to a category; nil fields stay.
type Edit struct {
	Name     *string `json:"name"`
	Icon     *string `json:"icon"`
	Colour   *string `json:"colour"`
	Archived *bool   `json:"archived"`
}

func (s *Service) Update(ctx context.Context, ac domain.Access, id string, e Edit) (domain.Category, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Category{}, err
	}
	c, err := s.repo.GetCategory(ctx, ac.Space.ID, id)
	if err != nil {
		return domain.Category{}, err
	}
	if e.Name != nil {
		c.Name = strings.TrimSpace(*e.Name)
	}
	if e.Icon != nil {
		c.Icon = *e.Icon
	}
	if e.Colour != nil {
		c.Colour = *e.Colour
	}
	if e.Archived != nil {
		if *e.Archived && c.Other {
			return domain.Category{}, ErrOtherRequired
		}
		c.Archived = *e.Archived
	}
	if err := valid(c); err != nil {
		return domain.Category{}, err
	}
	return c, taken(s.repo.UpdateCategory(ctx, ac.Space.ID, c))
}

// Order puts the space's categories of kind in the order of ids, which lists each of them once.
func (s *Service) Order(ctx context.Context, ac domain.Access, kind domain.Kind, ids []string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	cs, err := s.repo.ListCategories(ctx, ac.Space.ID)
	if err != nil {
		return err
	}
	var have []string
	for _, c := range cs {
		if c.Kind == kind {
			have = append(have, c.ID)
		}
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	slices.Sort(have)
	if len(have) == 0 || !slices.Equal(sorted, have) {
		return ErrOrder
	}
	return s.repo.OrderCategories(ctx, ac.Space.ID, ids)
}

func valid(c domain.Category) error {
	n := utf8.RuneCountInString(c.Name)
	if c.Kind != domain.Expense && c.Kind != domain.Income || n == 0 || n > MaxName || !icon.MatchString(c.Icon) ||
		len(c.Icon) > 40 || !slices.Contains(Palette, c.Colour) {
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
