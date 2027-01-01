package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.EntryRepository = (*Store)(nil)

type entryRow struct {
	bun.BaseModel `bun:"table:entries,alias:e"`

	ID          string `bun:"id,pk"`
	SpaceID     string
	Kind        domain.Kind
	Date        string
	Amount      int64
	Currency    string
	Rate        string `bun:",nullzero"`
	HomeAmount  int64
	CategoryID  string `bun:",nullzero"`
	Note        string
	NoteKey     string
	RecurringID string `bun:",nullzero"`
	MethodID    string `bun:",nullzero"`
	// A shared space's: see GroupEntry.
	MemberID   string `bun:",nullzero"`
	ToMemberID string `bun:",nullzero"`
	RuleID     string `bun:",nullzero"`
	CreatedBy  string `bun:",nullzero"`
	// Receipts are written by AddReceipt and RemoveReceipt alone, or put back with a deleted entry.
	Receipts  []domain.Receipt `bun:",nullzero"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r entryRow) domain() domain.Entry {
	return domain.Entry{ID: r.ID, Kind: r.Kind, Date: r.Date, Amount: r.Amount, Currency: r.Currency, Rate: r.Rate,
		HomeAmount: r.HomeAmount, CategoryID: r.CategoryID, Note: r.Note, NoteKey: r.NoteKey, RecurringID: r.RecurringID, MethodID: r.MethodID,
		MemberID: r.MemberID, RuleID: r.RuleID, Receipts: r.Receipts, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func newEntryRow(space string, e domain.Entry) entryRow {
	return entryRow{ID: e.ID, SpaceID: space, Kind: e.Kind, Date: e.Date, Amount: e.Amount, Currency: e.Currency, Rate: e.Rate,
		HomeAmount: e.HomeAmount, CategoryID: e.CategoryID, Note: e.Note, NoteKey: e.NoteKey, RecurringID: e.RecurringID,
		MethodID: e.MethodID, MemberID: e.MemberID, RuleID: e.RuleID, CreatedAt: stamp(e.CreatedAt), UpdatedAt: stamp(e.UpdatedAt)}
}

func (s *Store) GetEntry(ctx context.Context, space, id string) (domain.Entry, error) {
	var r entryRow
	err := s.db.NewSelect().Model(&r).Where("e.id = ? AND e.space_id = ? AND e.kind IN ('expense', 'income')", id, space).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) PutEntry(ctx context.Context, space string, e domain.Entry) (domain.Entry, error) {
	r := newEntryRow(space, e)
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := useKey(ctx, tx, space, e.Key, e.ID); err != nil {
			return err
		}
		// Another person's id updates nothing: no row comes back. An edit keeps the template that made the entry and its
		// photos; one put back gets them again, when the space still has the one and the others' files are still there.
		err := tx.NewInsert().Model(&r).
			Value("recurring_id", "(SELECT id FROM recurring WHERE id = ? AND space_id = ?)", e.RecurringID, space).
			Value("receipts", `(SELECT nullif(json_group_array(json(receipt) ORDER BY id), '[]') FROM loose_receipts
				WHERE entry_id = ? AND space_id = ? AND due_at > ?)`, e.ID, space, now()).
			On("CONFLICT (id) DO UPDATE").
			Set("kind = excluded.kind, date = excluded.date, amount = excluded.amount, currency = excluded.currency").
			Set("rate = excluded.rate, home_amount = excluded.home_amount, category_id = excluded.category_id").
			Set("method_id = excluded.method_id, note = excluded.note, note_key = excluded.note_key").
			Set("updated_at = excluded.updated_at").
			Where("e.space_id = excluded.space_id").Returning("created_at, recurring_id, receipts").Scan(ctx)
		if err != nil || len(r.Receipts) == 0 {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM loose_receipts WHERE id IN
			(SELECT p.value ->> 'id' FROM entries e, json_each(e.receipts) p WHERE e.id = ?)`, e.ID)
		return err
	})
	return r.domain(), mapErr(err)
}

// useKey keeps that the entry of id was sent with key, in the transaction that adds it; nothing for "".
func useKey(ctx context.Context, tx bun.Tx, space, key, id string) error {
	if key == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO entry_keys (space_id, key, entry_id) VALUES (?, ?, ?)", space, key, id)
	return err
}

func (s *Store) EntryOfKey(ctx context.Context, space, key string) (string, error) {
	var id string
	err := s.db.NewSelect().Table("entry_keys").Column("entry_id").Where("space_id = ? AND key = ?", space, key).Scan(ctx, &id)
	return id, mapErr(err)
}

func (s *Store) DeleteEntry(ctx context.Context, space, id string) error {
	return affected(s.db.NewDelete().Model((*entryRow)(nil)).Where("id = ? AND space_id = ?", id, space).Exec(ctx))
}

// filter is the space's entries f picks, Before aside.
func filter(q *bun.SelectQuery, space string, f domain.EntryFilter) *bun.SelectQuery {
	q = q.Where("e.space_id = ?", space)
	if f.Month != "" {
		q = q.Where("e.date >= ? AND e.date < ?", f.Month+"-01", f.Month+"-32")
	}
	if f.CategoryID != "" {
		q = q.Where("e.category_id = ?", f.CategoryID)
	}
	if f.Kind != "" {
		q = q.Where("e.kind = ?", f.Kind)
	} else { // a shared space's pot moves are its ledger's
		q = q.Where("e.kind IN ('expense', 'income')")
	}
	if f.RecurringID != "" {
		q = q.Where("e.recurring_id = ?", f.RecurringID)
	}
	if f.Query != "" {
		like := func(s string) string { return "%" + likeEscape.Replace(s) + "%" }
		if f.InReceipts {
			q = q.Where(`(e.note_key LIKE ?0 ESCAPE '\' OR EXISTS (SELECT 1 FROM json_each(e.receipts) p
				JOIN receipt_texts t ON t.receipt_id = p.value ->> 'id' WHERE t.text_key LIKE ?1 ESCAPE '\'))`, like(f.Query), like(domain.ReceiptKey(f.Query)))
		} else {
			q = q.Where(`e.note_key LIKE ? ESCAPE '\'`, like(f.Query))
		}
	}
	return q
}

func (s *Store) ListEntries(ctx context.Context, space string, f domain.EntryFilter, limit int) ([]domain.Entry, error) {
	var rows []entryRow
	q := filter(s.db.NewSelect().Model(&rows), space, f)
	if f.Before != nil {
		q = q.Where("(e.date, e.id) < (?, ?)", f.Before.Date, f.Before.ID)
	}
	if err := q.Order("e.date DESC", "e.id DESC").Limit(limit).Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Entry, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

// sums are the income and expense columns of a query on entries.
const sums = "coalesce(sum(e.home_amount) FILTER (WHERE e.kind = 'income'), 0) AS income, " +
	"coalesce(sum(e.home_amount) FILTER (WHERE e.kind = 'expense'), 0) AS expense"

func (s *Store) EntryTotals(ctx context.Context, space string, f domain.EntryFilter) (domain.Totals, error) {
	var t domain.Totals
	err := filter(s.db.NewSelect().Model((*entryRow)(nil)), space, f).ColumnExpr(sums).Scan(ctx, &t.Income, &t.Expense)
	return t, mapErr(err)
}

func (s *Store) MonthTotals(ctx context.Context, space, from, to string) ([]domain.MonthTotals, error) {
	var out []domain.MonthTotals
	rows, err := s.db.NewSelect().Model((*entryRow)(nil)).ColumnExpr("substr(e.date, 1, 7) AS month, "+sums).
		Where("e.space_id = ? AND e.date >= ? AND e.date < ?", space, from+"-01", to+"-32").GroupExpr("month").Order("month").Rows(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var m domain.MonthTotals
		if err := rows.Scan(&m.Month, &m.Income, &m.Expense); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CategoryTotals(ctx context.Context, space, month string, kind domain.Kind) ([]domain.CategoryTotal, error) {
	out := []domain.CategoryTotal{}
	err := filter(s.db.NewSelect().Model((*entryRow)(nil)), space, domain.EntryFilter{Month: month, Kind: kind}).
		ColumnExpr("e.category_id, sum(e.home_amount) AS amount").Group("e.category_id").
		OrderExpr("amount DESC, e.category_id").Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) CategoryMonths(ctx context.Context, space, from, to string) ([]domain.CategoryMonth, error) {
	var out []domain.CategoryMonth
	err := s.db.NewSelect().Model((*entryRow)(nil)).
		ColumnExpr("substr(e.date, 1, 7) AS month, e.kind, e.category_id, sum(e.home_amount) AS amount").
		Where("e.space_id = ? AND e.date >= ? AND e.date <= ? AND e.kind IN ('expense', 'income')", space, from, to).
		GroupExpr("month, e.kind, e.category_id").Scan(ctx, &out)
	return out, mapErr(err)
}

func (s *Store) LastRate(ctx context.Context, owner, from, to string) (string, error) {
	var rate string
	err := s.db.NewSelect().Table("rates_used").Column("rate").
		Where("owner_id = ? AND from_currency = ? AND to_currency = ?", owner, from, to).Scan(ctx, &rate)
	return rate, mapErr(err)
}

func (s *Store) RememberRate(ctx context.Context, owner, from, to, rate string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO rates_used (owner_id, from_currency, to_currency, rate, used_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (owner_id, from_currency, to_currency)
		DO UPDATE SET rate = excluded.rate, used_at = excluded.used_at`, owner, from, to, rate, now())
	return mapErr(err)
}
