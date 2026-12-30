package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

// blockRow is one person's block of another; two people may each block the other.
type blockRow struct {
	bun.BaseModel `bun:"table:blocks,alias:b"`

	BlockerID string `bun:"blocker_id,pk"`
	BlockedID string `bun:"blocked_id,pk"`
	CreatedAt time.Time
}

// noBlock keeps the rows of q, on users as u, whom no block separates from user, whoever made it.
func noBlock(q *bun.SelectQuery, user string) *bun.SelectQuery {
	return q.Where(`NOT EXISTS (SELECT 1 FROM blocks AS b
		WHERE (b.blocker_id = u.id AND b.blocked_id = ?) OR (b.blocked_id = u.id AND b.blocker_id = ?))`, user, user)
}

func (s *Store) CreateBlock(ctx context.Context, b social.Block) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return createBlock(ctx, tx, b) })
}

func createBlock(ctx context.Context, tx bun.Tx, b social.Block) error {
	ua, ub := pair(b.BlockerID, b.BlockedID)
	if _, err := tx.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx); err != nil {
		return mapErr(err)
	}
	_, err := tx.NewInsert().Model(&blockRow{BlockerID: b.BlockerID, BlockedID: b.BlockedID, CreatedAt: stamp(b.CreatedAt)}).
		On("CONFLICT DO NOTHING").Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteBlock(ctx context.Context, blockerID, blockedID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return deleteBlock(ctx, tx, blockerID, blockedID) })
}

func deleteBlock(ctx context.Context, tx bun.Tx, blockerID, blockedID string) error {
	if err := affected(tx.NewDelete().Model((*blockRow)(nil)).Where("blocker_id = ? AND blocked_id = ?", blockerID, blockedID).
		Exec(ctx)); err != nil {
		return err
	}
	ua, ub := pair(blockerID, blockedID)
	_, err := tx.NewDelete().Model((*friendshipRow)(nil)).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, blockedID).Exec(ctx)
	return mapErr(err)
}

func (s *Store) BlocksBetween(ctx context.Context, a, b string) (aBlocked, bBlocked bool, err error) {
	var ids []string
	err = s.db.NewSelect().Model((*blockRow)(nil)).Column("blocker_id").
		Where("(blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?)", a, b, b, a).Scan(ctx, &ids)
	for _, id := range ids {
		aBlocked, bBlocked = aBlocked || id == a, bBlocked || id == b
	}
	return aBlocked, bBlocked, mapErr(err)
}

func (s *Store) ListBlocks(ctx context.Context, blockerID string) ([]social.Person, error) {
	out := []social.Person{}
	err := s.db.NewSelect().TableExpr("blocks AS b").Join("JOIN users AS u ON u.id = b.blocked_id").
		Column("u.id", "u.name", "u.picture", "u.avatar_id").Where("b.blocker_id = ?", blockerID).
		OrderExpr("b.created_at DESC, u.id").Scan(ctx, &out)
	return out, mapErr(err)
}

// moveBlocks gives account to the blocks of person from, theirs and those of them, in the transaction deleting them.
func moveBlocks(ctx context.Context, tx bun.Tx, from, to string) error {
	for _, q := range []string{
		"INSERT OR IGNORE INTO blocks SELECT ?0, blocked_id, created_at FROM blocks WHERE blocker_id = ?1 AND blocked_id != ?0",
		"INSERT OR IGNORE INTO blocks SELECT blocker_id, ?0, created_at FROM blocks WHERE blocked_id = ?1 AND blocker_id != ?0",
	} {
		if _, err := tx.NewRaw(q, to, from).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
