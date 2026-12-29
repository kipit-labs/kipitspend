package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.ReceiptRepository = (*Store)(nil)

func (s *Store) Receipt(ctx context.Context, space, entry string) (*domain.Receipt, error) {
	var r entryRow
	err := s.db.NewSelect().Model(&r).Column("receipt").Where("id = ? AND space_id = ?", entry, space).Scan(ctx)
	return r.Receipt, mapErr(err)
}

func (s *Store) SetReceipt(ctx context.Context, space, entry string, r *domain.Receipt) error {
	row := entryRow{Receipt: r}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model(&row).Column("receipt").Where("id = ? AND space_id = ?", entry, space).Exec(ctx)); err != nil || r == nil {
			return err
		}
		return affected(tx.ExecContext(ctx, "DELETE FROM loose_receipts WHERE id = ?", r.ID)) // swept already: no file
	})
}

func (s *Store) AddLooseReceipt(ctx context.Context, id string, due time.Time) error {
	_, err := s.db.NewRaw("INSERT INTO loose_receipts (id, due_at) VALUES (?, ?)", id, stamp(due)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) LooseReceipts(ctx context.Context, limit int) ([]string, error) {
	var ids []string
	err := s.db.NewRaw("SELECT id FROM loose_receipts WHERE due_at <= ? ORDER BY due_at LIMIT ?", now(), limit).Scan(ctx, &ids)
	return ids, mapErr(err)
}

func (s *Store) ForgetLooseReceipts(ctx context.Context, ids []string) error {
	_, err := s.db.NewRaw("DELETE FROM loose_receipts WHERE id IN (?)", bun.List(ids)).Exec(ctx)
	return mapErr(err)
}
