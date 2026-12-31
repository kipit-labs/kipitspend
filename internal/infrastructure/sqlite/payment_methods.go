package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

var _ domain.PaymentMethodRepository = (*Store)(nil)

type methodRow struct {
	bun.BaseModel `bun:"table:payment_methods,alias:pm"`

	ID        string `bun:"id,pk"`
	OwnerID   string
	Name      string
	NameKey   string
	Icon      string
	Position  int
	Archived  bool
	CreatedAt time.Time
}

func newMethodRow(owner string, m domain.PaymentMethod) methodRow {
	return methodRow{ID: m.ID, OwnerID: owner, Name: m.Name, NameKey: strings.ToLower(m.Name), Icon: m.Icon, Position: m.Position,
		Archived: m.Archived, CreatedAt: now()}
}

func (r methodRow) domain() domain.PaymentMethod {
	return domain.PaymentMethod{ID: r.ID, Name: r.Name, Icon: r.Icon, Position: r.Position, Archived: r.Archived}
}

func (s *Store) ListMethods(ctx context.Context, owner string) ([]domain.PaymentMethod, error) {
	var rows []methodRow
	if err := s.db.NewSelect().Model(&rows).Where("owner_id = ?", owner).Order("position", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.PaymentMethod, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) GetMethod(ctx context.Context, owner, id string) (domain.PaymentMethod, error) {
	var r methodRow
	err := s.db.NewSelect().Model(&r).Where("id = ? AND owner_id = ?", id, owner).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) CreateMethod(ctx context.Context, owner string, m domain.PaymentMethod) (domain.PaymentMethod, error) {
	m.ID = ids.New()
	r := newMethodRow(owner, m)
	_, err := s.db.NewInsert().Model(&r).
		Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM payment_methods WHERE owner_id = ?)", owner).
		Returning("position").Exec(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) UpdateMethod(ctx context.Context, owner string, m domain.PaymentMethod) error {
	r := newMethodRow(owner, m)
	return affected(s.db.NewUpdate().Model(&r).Column("name", "name_key", "icon", "archived").
		Where("id = ? AND owner_id = ?", m.ID, owner).Exec(ctx))
}
