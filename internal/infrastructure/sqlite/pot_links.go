package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.LinkRepository = (*Store)(nil)

type potLinkRow struct {
	bun.BaseModel `bun:"table:pot_links,alias:pl"`

	ID        string `bun:"id,pk"`
	PotID     string
	TokenHash []byte
	CreatedBy string `bun:",nullzero"`
	CreatedAt time.Time
	ExpiresAt time.Time
}

func (r potLinkRow) domain() domain.ShareLink {
	return domain.ShareLink{ID: r.ID, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt}
}

func (s *Store) CreateLink(ctx context.Context, user, group string, l domain.ShareLink, hash []byte) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	r := potLinkRow{ID: l.ID, PotID: group, TokenHash: hash, CreatedBy: l.CreatedBy, CreatedAt: stamp(l.CreatedAt), ExpiresAt: stamp(l.ExpiresAt)}
	_, err := s.db.NewInsert().Model(&r).Exec(ctx)
	return mapErr(err)
}

func (s *Store) Links(ctx context.Context, user, group string, now time.Time) ([]domain.ShareLink, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []potLinkRow
	err := s.db.NewSelect().Model(&rows).Where("pot_id = ? AND expires_at > ?", group, stamp(now)).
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
	return affected(s.db.NewDelete().Model((*potLinkRow)(nil)).Where("id = ? AND pot_id = ?", id, group).Exec(ctx))
}

// Shared reads the link's group as one of its members of this instance would: the group's reads are a member's.
func (s *Store) Shared(ctx context.Context, hash []byte, now time.Time) (domain.Shared, error) {
	var l potLinkRow
	if err := s.db.NewSelect().Model(&l).Where("token_hash = ? AND expires_at > ?", hash, stamp(now)).Scan(ctx); err != nil {
		return domain.Shared{}, mapErr(err)
	}
	var user string
	err := s.db.NewSelect().Table("pot_members").Column("user_id").Where("pot_id = ? AND user_id IS NOT NULL", l.PotID).
		Limit(1).Scan(ctx, &user)
	if err != nil {
		return domain.Shared{}, mapErr(err)
	}
	out := domain.Shared{ExpiresAt: l.ExpiresAt}
	if out.Group, err = s.GetGroup(ctx, user, l.PotID); err != nil {
		return domain.Shared{}, err
	}
	if out.Categories, err = s.GroupCategories(ctx, user, l.PotID); err != nil {
		return domain.Shared{}, err
	}
	if out.Rules, err = s.Rules(ctx, user, l.PotID); err != nil {
		return domain.Shared{}, err
	}
	out.Entries, err = s.ListGroupEntries(ctx, user, l.PotID)
	return out, err
}
