package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type ruleRow struct {
	bun.BaseModel `bun:"table:space_rules,alias:sr"`

	ID        string `bun:"id,pk"`
	SpaceID   string
	Name      string
	Brackets  string
	IsDefault bool
	Position  int
	CreatedAt time.Time
}

func (s *Store) Rules(ctx context.Context, user, group string) ([]domain.Rule, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []ruleRow
	err := s.db.NewSelect().Model(&rows).Where("space_id = ?", group).Order("position", "id").Scan(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Rule, len(rows))
	for i, r := range rows {
		if out[i], err = r.domain(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r ruleRow) domain() (domain.Rule, error) {
	out := domain.Rule{ID: r.ID, Name: r.Name, Default: r.IsDefault}
	return out, json.Unmarshal([]byte(r.Brackets), &out.Brackets)
}

func (s *Store) PutRule(ctx context.Context, user, group string, r domain.Rule) (domain.Rule, error) {
	b, err := json.Marshal(r.Brackets)
	if err != nil {
		return domain.Rule{}, err
	}
	row := ruleRow{ID: r.ID, SpaceID: group, Name: r.Name, Brackets: string(b), IsDefault: r.Default, CreatedAt: now()}
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		// Another space's id updates nothing: no row comes back.
		err := tx.NewInsert().Model(&row).
			Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM space_rules WHERE space_id = ?)", group).
			On("CONFLICT (id) DO UPDATE").Set("name = excluded.name, brackets = excluded.brackets, is_default = excluded.is_default").
			Where("sr.space_id = excluded.space_id").Returning("id").Scan(ctx)
		if err != nil || !r.Default {
			return err
		}
		_, err = tx.NewUpdate().Table("space_rules").Set("is_default = 0").Where("space_id = ? AND id <> ?", group, r.ID).Exec(ctx)
		return err
	})
	return r, mapErr(err)
}

func (s *Store) DeleteRule(ctx context.Context, user, group, id string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*ruleRow)(nil)).Where("id = ? AND space_id = ?", id, group).Exec(ctx))
}
