package sqlite

import (
	"context"
	"slices"
	"strings"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

var _ domain.CategoryRepository = (*Store)(nil)

type categoryRow struct {
	bun.BaseModel `bun:"table:categories,alias:c"`

	ID       string `bun:"id,pk"`
	SpaceID  string
	Kind     domain.Kind
	Name     string
	NameKey  string
	Icon     string
	Colour   string
	Position int
	Archived bool
	IsOther  bool
}

func newCategoryRow(space string, c domain.Category) categoryRow {
	return categoryRow{ID: c.ID, SpaceID: space, Kind: c.Kind, Name: c.Name, NameKey: strings.ToLower(c.Name), Icon: c.Icon,
		Colour: c.Colour, Position: c.Position, Archived: c.Archived, IsOther: c.Other}
}

func (r categoryRow) domain() domain.Category {
	return domain.Category{ID: r.ID, Kind: r.Kind, Name: r.Name, Icon: r.Icon, Colour: r.Colour, Position: r.Position,
		Archived: r.Archived, Other: r.IsOther}
}

func (s *Store) ListCategories(ctx context.Context, space string) ([]domain.Category, error) {
	var rows []categoryRow
	if err := s.db.NewSelect().Model(&rows).Where("space_id = ?", space).Order("kind", "position", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Category, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) SeedCategories(ctx context.Context, space string, cs []domain.Category) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var have []domain.Kind
		if err := tx.NewSelect().Model((*categoryRow)(nil)).ColumnExpr("DISTINCT kind").Where("space_id = ?", space).Scan(ctx, &have); err != nil {
			return mapErr(err)
		}
		var rows []categoryRow
		for _, c := range cs {
			if !slices.Contains(have, c.Kind) {
				c.ID = ids.New()
				rows = append(rows, newCategoryRow(space, c))
			}
		}
		if len(rows) == 0 {
			return nil
		}
		_, err := tx.NewInsert().Model(&rows).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) GetCategory(ctx context.Context, space, id string) (domain.Category, error) {
	var r categoryRow
	err := s.db.NewSelect().Model(&r).Where("id = ? AND space_id = ?", id, space).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) CreateCategory(ctx context.Context, space string, c domain.Category) (domain.Category, error) {
	c.ID = ids.New()
	r := newCategoryRow(space, c)
	_, err := s.db.NewInsert().Model(&r).
		Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM categories WHERE space_id = ? AND kind = ?)", space, c.Kind).
		Returning("position").Exec(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) UpdateCategory(ctx context.Context, space string, c domain.Category) error {
	r := newCategoryRow(space, c)
	return affected(s.db.NewUpdate().Model(&r).Column("name", "name_key", "icon", "colour", "archived").
		Where("id = ? AND space_id = ?", c.ID, space).Exec(ctx))
}

func (s *Store) OrderCategories(ctx context.Context, space string, order []string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for i, id := range order {
			if err := affected(tx.NewUpdate().Model((*categoryRow)(nil)).Set("position = ?", i).
				Where("id = ? AND space_id = ?", id, space).Exec(ctx)); err != nil {
				return err
			}
		}
		return nil
	})
}
