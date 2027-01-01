package sqlite

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.ReceiptRepository = (*Store)(nil)

func (s *Store) Receipts(ctx context.Context, space, entry string) ([]domain.Receipt, error) {
	return receiptsOf(ctx, s.db, space, entry)
}

func receiptsOf(ctx context.Context, db bun.IDB, space, entry string) ([]domain.Receipt, error) {
	var r entryRow
	err := db.NewSelect().Model(&r).Column("receipts").Where("id = ? AND space_id = ?", entry, space).Scan(ctx)
	return r.Receipts, mapErr(err)
}

func (s *Store) AddReceipt(ctx context.Context, space, entry string, r domain.Receipt) (domain.Receipt, error) {
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		has, err := receiptsOf(ctx, tx, space, entry)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(has, func(h domain.Receipt) bool { return h.Key != "" && h.Key == r.Key }); i >= 0 {
			r = has[i]
			return nil
		}
		if len(has) >= domain.MaxReceipts {
			return domain.ErrReceiptsFull
		}
		if err := setReceipts(ctx, tx, space, entry, append(has, r)); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, "DELETE FROM loose_receipts WHERE id = ?", r.ID)) // swept already: no file
	})
	return r, err
}

func (s *Store) RemoveReceipt(ctx context.Context, space, entry, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		has, err := receiptsOf(ctx, tx, space, entry)
		if err != nil {
			return err
		}
		return setReceipts(ctx, tx, space, entry, slices.DeleteFunc(has, func(h domain.Receipt) bool { return h.ID == id }))
	})
}

func setReceipts(ctx context.Context, tx bun.Tx, space, entry string, rs []domain.Receipt) error {
	row := entryRow{Receipts: rs}
	if len(rs) == 0 {
		row.Receipts = nil // NULL, not []
	}
	return affected(tx.NewUpdate().Model(&row).Column("receipts").Where("id = ? AND space_id = ?", entry, space).Exec(ctx))
}

func (s *Store) ReceiptText(ctx context.Context, space, entry, id string) (domain.ReceiptText, error) {
	var out domain.ReceiptText
	var articles string
	err := s.db.NewRaw(`SELECT coalesce(t.text, ''), coalesce(t.articles, 'null') FROM entries e, json_each(e.receipts) p
		LEFT JOIN receipt_texts t ON t.receipt_id = p.value ->> 'id'
		WHERE e.id = ? AND e.space_id = ? AND p.value ->> 'id' = ?`, entry, space, id).Scan(ctx, &out.Text, &articles)
	if err != nil {
		return out, mapErr(err)
	}
	return out, json.Unmarshal([]byte(articles), &out.Articles)
}

func (s *Store) SetArticles(ctx context.Context, space, entry, id string, as []domain.Article) error {
	b, err := json.Marshal(as)
	if err != nil {
		return err
	}
	return affected(s.db.ExecContext(ctx, `UPDATE receipt_texts SET articles = ? WHERE receipt_id =
		(SELECT p.value ->> 'id' FROM entries e, json_each(e.receipts) p WHERE e.id = ? AND e.space_id = ? AND p.value ->> 'id' = ?)`,
		string(b), entry, space, id))
}

func (s *Store) SetReceiptText(ctx context.Context, space, entry, id, text, key string) error {
	return affected(s.db.ExecContext(ctx, `INSERT INTO receipt_texts (receipt_id, space_id, text, text_key)
		SELECT p.value ->> 'id', e.space_id, ?, ? FROM entries e, json_each(e.receipts) p WHERE e.id = ? AND e.space_id = ? AND p.value ->> 'id' = ?
		ON CONFLICT (receipt_id) DO UPDATE SET text = excluded.text, text_key = excluded.text_key`, text, key, entry, space, id))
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
