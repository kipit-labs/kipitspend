package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.ImportRepository = (*Store)(nil)

func (s *Store) EntryKeys(ctx context.Context, space, from, to string) ([]domain.EntryKey, error) {
	var out []domain.EntryKey
	rows, err := s.db.NewSelect().Model((*entryRow)(nil)).Column("date", "kind", "amount", "currency", "note_key").
		Where("space_id = ? AND date >= ? AND date <= ?", space, from, to).Rows(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k domain.EntryKey
		if err := rows.Scan(&k.Date, &k.Kind, &k.Amount, &k.Currency, &k.NoteKey); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) EachNoteCategory(ctx context.Context, space string, fn func(domain.Kind, string, string)) error {
	rows, err := s.db.NewSelect().Model((*entryRow)(nil)).Column("kind", "note_key", "category_id").
		Where("space_id = ? AND note_key != ''", space).Order("date", "id").Rows(ctx)
	if err != nil {
		return mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind domain.Kind
		var key, category string
		if err := rows.Scan(&kind, &key, &category); err != nil {
			return err
		}
		fn(kind, key, category)
	}
	return rows.Err()
}

func (s *Store) AddEntries(ctx context.Context, space string, es []domain.Entry) error {
	if len(es) == 0 {
		return nil
	}
	rows := make([]entryRow, len(es))
	for i, e := range es {
		rows[i] = newEntryRow(space, e)
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// SQLite takes at most 32 766 values a statement: 13 columns, 1 000 rows a batch.
		for i := 0; i < len(rows); i += 1000 {
			batch := rows[i:min(i+1000, len(rows))]
			if _, err := tx.NewInsert().Model(&batch).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

// EachEntry reads a page at a time: fn (a slow download) never holds the database's one connection.
func (s *Store) EachEntry(ctx context.Context, space string, fn func(domain.Entry) error) error {
	var after domain.Cursor
	for {
		var page []entryRow
		q := s.db.NewSelect().Model(&page).Where("space_id = ? AND kind IN ('expense', 'income')", space)
		if after.ID != "" {
			q = q.Where("(date, id) > (?, ?)", after.Date, after.ID)
		}
		if err := q.Order("date", "id").Limit(500).Scan(ctx); err != nil {
			return mapErr(err)
		}
		for _, r := range page {
			if err := fn(r.domain()); err != nil {
				return err
			}
		}
		if len(page) < 500 {
			return nil
		}
		last := page[len(page)-1]
		after = domain.Cursor{Date: last.Date, ID: last.ID}
	}
}

func (s *Store) Mapping(ctx context.Context, owner, headerKey string) (string, error) {
	var m string
	err := s.db.NewSelect().Table("import_mappings").Column("mapping").Where("owner_id = ? AND header_key = ?", owner, headerKey).
		Scan(ctx, &m)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return m, mapErr(err)
}

func (s *Store) SetMapping(ctx context.Context, owner, headerKey, mapping string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO import_mappings (owner_id, header_key, mapping, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (owner_id, header_key) DO UPDATE SET mapping = excluded.mapping, updated_at = excluded.updated_at`,
		owner, headerKey, mapping, now())
	return mapErr(err)
}
