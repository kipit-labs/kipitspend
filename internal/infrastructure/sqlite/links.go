package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.LinkRepository = (*Store)(nil)

type linkRow struct {
	bun.BaseModel `bun:"table:space_links,alias:sl"`

	ID        string `bun:"id,pk"`
	SpaceID   string
	TokenHash []byte
	CreatedBy string `bun:",nullzero"`
	CreatedAt time.Time
	ExpiresAt time.Time
}

func (r linkRow) domain() domain.ShareLink {
	return domain.ShareLink{ID: r.ID, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt}
}

func (s *Store) CreateLink(ctx context.Context, user, group string, l domain.ShareLink, hash []byte) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	r := linkRow{ID: l.ID, SpaceID: group, TokenHash: hash, CreatedBy: l.CreatedBy, CreatedAt: stamp(l.CreatedAt), ExpiresAt: stamp(l.ExpiresAt)}
	_, err := s.db.NewInsert().Model(&r).Exec(ctx)
	return mapErr(err)
}

func (s *Store) Links(ctx context.Context, user, group string, now time.Time) ([]domain.ShareLink, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []linkRow
	err := s.db.NewSelect().Model(&rows).Where("space_id = ? AND expires_at > ?", group, stamp(now)).
		Order("created_at DESC", "id DESC").Scan(ctx)
	out := make([]domain.ShareLink, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) DeleteLink(ctx context.Context, user, group, id string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*linkRow)(nil)).Where("id = ? AND space_id = ?", id, group).Exec(ctx))
}

// Shared reads the link's space as one of its members of this instance would: the space's reads are a member's.
func (s *Store) Shared(ctx context.Context, hash []byte, now time.Time) (domain.Shared, error) {
	var l linkRow
	if err := s.db.NewSelect().Model(&l).Where("token_hash = ? AND expires_at > ?", hash, stamp(now)).Scan(ctx); err != nil {
		return domain.Shared{}, mapErr(err)
	}
	var user string
	err := s.db.NewSelect().Table("space_members").Column("user_id").Where("space_id = ? AND user_id IS NOT NULL", l.SpaceID).
		Limit(1).Scan(ctx, &user)
	if err != nil {
		return domain.Shared{}, mapErr(err)
	}
	out := domain.Shared{ExpiresAt: l.ExpiresAt}
	if out.Group, err = s.GetGroup(ctx, user, l.SpaceID); err != nil {
		return domain.Shared{}, err
	}
	if out.Categories, err = s.GroupCategories(ctx, user, l.SpaceID); err != nil {
		return domain.Shared{}, err
	}
	if out.Rules, err = s.Rules(ctx, user, l.SpaceID); err != nil {
		return domain.Shared{}, err
	}
	out.Entries, err = s.ListGroupEntries(ctx, user, l.SpaceID)
	return out, err
}
