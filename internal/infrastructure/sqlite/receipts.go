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

func (s *Store) ReceiptText(ctx context.Context, space, entry string) (string, error) {
	var text string
	err := s.db.NewRaw(`SELECT coalesce(t.text, '') FROM entries e LEFT JOIN receipt_texts t ON t.receipt_id = e.receipt ->> 'id'
		WHERE e.id = ? AND e.space_id = ?`, entry, space).Scan(ctx, &text)
	return text, mapErr(err)
}

func (s *Store) SetReceiptText(ctx context.Context, space, entry, id, text, key string) error {
	return affected(s.db.ExecContext(ctx, `INSERT INTO receipt_texts (receipt_id, space_id, text, text_key)
		SELECT ?, space_id, ?, ? FROM entries WHERE id = ? AND space_id = ? AND receipt ->> 'id' = ?
		ON CONFLICT (receipt_id) DO UPDATE SET text = excluded.text, text_key = excluded.text_key`, id, text, key, entry, space, id))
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
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewRaw("DELETE FROM receipt_texts WHERE receipt_id IN (?)", bun.List(ids)).Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewRaw("DELETE FROM loose_receipts WHERE id IN (?)", bun.List(ids)).Exec(ctx)
		return err
	}))
}
