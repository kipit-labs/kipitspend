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
	OwnerID     string
	Kind        domain.Kind
	Date        string
	Amount      int64
	Currency    string
	Rate        string `bun:",nullzero"`
	HomeAmount  int64
	CategoryID  string
	Note        string
	NoteKey     string
	RecurringID string `bun:",nullzero"`
	MethodID    string `bun:",nullzero"`
	PotEntryID  string `bun:",nullzero"`
	// PotID is the group of PotEntryID: withPot selects it.
	PotID     string `bun:"pot_id,scanonly"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r entryRow) domain() domain.Entry {
	return domain.Entry{ID: r.ID, Kind: r.Kind, Date: r.Date, Amount: r.Amount, Currency: r.Currency, Rate: r.Rate,
		HomeAmount: r.HomeAmount, CategoryID: r.CategoryID, Note: r.Note, NoteKey: r.NoteKey, RecurringID: r.RecurringID, MethodID: r.MethodID,
		GroupEntryID: r.PotEntryID, GroupID: r.PotID, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func newEntryRow(owner string, e domain.Entry) entryRow {
	return entryRow{ID: e.ID, OwnerID: owner, Kind: e.Kind, Date: e.Date, Amount: e.Amount, Currency: e.Currency, Rate: e.Rate,
		HomeAmount: e.HomeAmount, CategoryID: e.CategoryID, Note: e.Note, NoteKey: e.NoteKey, RecurringID: e.RecurringID,
		MethodID: e.MethodID, PotEntryID: e.GroupEntryID, CreatedAt: stamp(e.CreatedAt), UpdatedAt: stamp(e.UpdatedAt)}
}

func (s *Store) GetEntry(ctx context.Context, owner, id string) (domain.Entry, error) {
	var r entryRow
	err := withPot(s.db.NewSelect().Model(&r)).Where("e.id = ? AND e.owner_id = ?", id, owner).Scan(ctx)
	return r.domain(), mapErr(err)
}

// withPot selects an entry's columns and the group of the group's entry that wrote it.
func withPot(q *bun.SelectQuery) *bun.SelectQuery {
	return q.ColumnExpr("?TableColumns").ColumnExpr("(SELECT pot_id FROM pot_entries WHERE id = e.pot_entry_id) AS pot_id")
}

func (s *Store) PutEntry(ctx context.Context, owner string, e domain.Entry) (domain.Entry, error) {
	r := newEntryRow(owner, e)
	// Another person's id updates nothing: no row comes back. An edit keeps the template that made the entry.
	err := s.db.NewInsert().Model(&r).On("CONFLICT (id) DO UPDATE").
		Set("kind = excluded.kind, date = excluded.date, amount = excluded.amount, currency = excluded.currency").
		Set("rate = excluded.rate, home_amount = excluded.home_amount, category_id = excluded.category_id").
		Set("method_id = excluded.method_id, note = excluded.note, note_key = excluded.note_key").
		Set("updated_at = excluded.updated_at").
		Where("e.owner_id = excluded.owner_id").Returning("created_at, recurring_id").Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) DeleteEntry(ctx context.Context, owner, id string) error {
	return affected(s.db.NewDelete().Model((*entryRow)(nil)).Where("id = ? AND owner_id = ?", id, owner).Exec(ctx))
}

// filter is the owner's entries f picks, Before aside.
func filter(q *bun.SelectQuery, owner string, f domain.EntryFilter) *bun.SelectQuery {
	q = q.Where("e.owner_id = ?", owner)
	if f.Month != "" {
		q = q.Where("e.date >= ? AND e.date < ?", f.Month+"-01", f.Month+"-32")
	}
	if f.CategoryID != "" {
		q = q.Where("e.category_id = ?", f.CategoryID)
	}
	if f.Kind != "" {
		q = q.Where("e.kind = ?", f.Kind)
	}
	if f.Query != "" {
		q = q.Where(`e.note_key LIKE ? ESCAPE '\'`, "%"+likeEscape.Replace(f.Query)+"%")
	}
	return q
}

func (s *Store) ListEntries(ctx context.Context, owner string, f domain.EntryFilter, limit int) ([]domain.Entry, error) {
	var rows []entryRow
	q := filter(withPot(s.db.NewSelect().Model(&rows)), owner, f)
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

func (s *Store) EntryTotals(ctx context.Context, owner string, f domain.EntryFilter) (domain.Totals, error) {
	var t domain.Totals
	err := filter(s.db.NewSelect().Model((*entryRow)(nil)), owner, f).ColumnExpr(sums).Scan(ctx, &t.Income, &t.Expense)
	return t, mapErr(err)
}

func (s *Store) MonthTotals(ctx context.Context, owner, from, to string) ([]domain.MonthTotals, error) {
	var out []domain.MonthTotals
	rows, err := s.db.NewSelect().Model((*entryRow)(nil)).ColumnExpr("substr(e.date, 1, 7) AS month, "+sums).
		Where("e.owner_id = ? AND e.date >= ? AND e.date < ?", owner, from+"-01", to+"-32").GroupExpr("month").Order("month").Rows(ctx)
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

func (s *Store) CategoryTotals(ctx context.Context, owner, month string, kind domain.Kind) ([]domain.CategoryTotal, error) {
	out := []domain.CategoryTotal{}
	err := filter(s.db.NewSelect().Model((*entryRow)(nil)), owner, domain.EntryFilter{Month: month, Kind: kind}).
		ColumnExpr("e.category_id, sum(e.home_amount) AS amount").Group("e.category_id").
		OrderExpr("amount DESC, e.category_id").Scan(ctx, &out)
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
