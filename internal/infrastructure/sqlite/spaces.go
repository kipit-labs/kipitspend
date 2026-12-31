package sqlite

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.SpaceRepository = (*Store)(nil)

func (s *Store) ListSpaces(ctx context.Context, user string) ([]domain.Space, error) {
	out := []domain.Space{}
	err := s.db.NewRaw(`SELECT sp.id, sp.kind, sp.name, sp.currency, sp.waiting, m.role FROM spaces AS sp
		JOIN space_members AS m ON m.space_id = sp.id AND m.user_id = ?
		ORDER BY sp.kind != 'personal', lower(sp.name), sp.id`, user).Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) GetSpace(ctx context.Context, user, id string) (domain.Space, error) {
	return s.getSpace(ctx, user, "sp.id = ?", id)
}

func (s *Store) GetKipitidSpace(ctx context.Context, user, kipitid string) (domain.Space, error) {
	return s.getSpace(ctx, user, "sp.kipitid_space = ?", kipitid)
}

func (s *Store) getSpace(ctx context.Context, user, where, id string) (domain.Space, error) {
	var sp domain.Space
	err := s.db.NewRaw(`SELECT sp.id, sp.kind, sp.name, sp.currency, sp.waiting, m.role FROM spaces AS sp
		JOIN space_members AS m ON m.space_id = sp.id AND m.user_id = ? WHERE `+where, user, id).Scan(ctx, &sp)
	return sp, mapErr(err)
}
