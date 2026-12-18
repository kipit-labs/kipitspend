package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type potRuleRow struct {
	bun.BaseModel `bun:"table:pot_rules,alias:pr"`

	ID        string `bun:"id,pk"`
	PotID     string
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
	var rows []potRuleRow
	if err := s.db.NewSelect().Model(&rows).Where("pot_id = ?", group).Order("position", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Rule, len(rows))
	for i, r := range rows {
		out[i] = domain.Rule{ID: r.ID, Name: r.Name, Default: r.IsDefault}
		if err := json.Unmarshal([]byte(r.Brackets), &out[i].Brackets); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) PutRule(ctx context.Context, user, group string, r domain.Rule) (domain.Rule, error) {
	b, err := json.Marshal(r.Brackets)
	if err != nil {
		return domain.Rule{}, err
	}
	row := potRuleRow{ID: r.ID, PotID: group, Name: r.Name, Brackets: string(b), IsDefault: r.Default, CreatedAt: now()}
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		// Another group's id updates nothing: no row comes back.
		err := tx.NewInsert().Model(&row).
			Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM pot_rules WHERE pot_id = ?)", group).
			On("CONFLICT (id) DO UPDATE").Set("name = excluded.name, brackets = excluded.brackets, is_default = excluded.is_default").
			Where("pr.pot_id = excluded.pot_id").Returning("id").Scan(ctx)
		if err != nil || !r.Default {
			return err
		}
		_, err = tx.NewUpdate().Table("pot_rules").Set("is_default = 0").Where("pot_id = ? AND id <> ?", group, r.ID).Exec(ctx)
		return err
	})
	return r, mapErr(err)
}

func (s *Store) DeleteRule(ctx context.Context, user, group, id string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*potRuleRow)(nil)).Where("id = ? AND pot_id = ?", id, group).Exec(ctx))
}
