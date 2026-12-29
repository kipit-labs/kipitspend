package sqlite

import (
	"context"
	"errors"

	"github.com/uptrace/bun"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.GroupEntryRepository = (*Store)(nil)

// A group's entries are its space's entries: spent is an expense there, in the space's currency.

type shareRow struct {
	bun.BaseModel `bun:"table:entry_shares,alias:es"`

	EntryID  string `bun:",pk"`
	MemberID string `bun:",pk"`
	Amount   int64
}

func groupEntry(r entryRow, shares []domain.Share) domain.GroupEntry {
	kind := domain.GroupEntryKind(r.Kind)
	if r.Kind == domain.Expense {
		kind = domain.Spent
	}
	return domain.GroupEntry{ID: r.ID, Kind: kind, Date: r.Date, Amount: r.Amount, CategoryID: r.CategoryID, Note: r.Note,
		MemberID: r.MemberID, ToMemberID: r.ToMemberID, Shares: shares, RuleID: r.RuleID, RecurringID: r.RecurringID,
		CreatedBy: r.CreatedBy, Receipt: r.Receipt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// shares are the shares of the entries of space, or of entry id when not "", by entry, in the members' order.
func shares(ctx context.Context, db bun.IDB, space, id string) (map[string][]domain.Share, error) {
	var rows []shareRow
	q := db.NewSelect().Model(&rows).Join("JOIN space_members AS m ON m.id = es.member_id").Where("m.space_id = ?", space)
	if id != "" {
		q = q.Where("es.entry_id = ?", id)
	}
	err := q.Order("es.entry_id", "m.position", "m.id").Scan(ctx)
	out := map[string][]domain.Share{}
	for _, r := range rows {
		out[r.EntryID] = append(out[r.EntryID], domain.Share{MemberID: r.MemberID, Amount: r.Amount})
	}
	return out, mapErr(err)
}

func (s *Store) ListGroupEntries(ctx context.Context, user, group string) ([]domain.GroupEntry, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []entryRow
	if err := s.db.NewSelect().Model(&rows).Where("space_id = ?", group).Order("date DESC", "id DESC").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	sh, err := shares(ctx, s.db, group, "")
	if err != nil {
		return nil, err
	}
	out := make([]domain.GroupEntry, len(rows))
	for i, r := range rows {
		out[i] = groupEntry(r, sh[r.ID])
	}
	return out, nil
}

func (s *Store) GetGroupEntry(ctx context.Context, user, group, id string) (domain.GroupEntry, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return domain.GroupEntry{}, err
	}
	var r entryRow
	if err := s.db.NewSelect().Model(&r).Where("id = ? AND space_id = ?", id, group).Scan(ctx); err != nil {
		return domain.GroupEntry{}, mapErr(err)
	}
	sh, err := shares(ctx, s.db, group, id)
	return groupEntry(r, sh[id]), err
}

func (s *Store) PutGroupEntry(ctx context.Context, user, group string, e domain.GroupEntry) (domain.GroupEntry, error) {
	kind := domain.Kind(e.Kind)
	if e.Kind == domain.Spent {
		kind = domain.Expense
	}
	r := entryRow{ID: e.ID, SpaceID: group, Kind: kind, Date: e.Date, Amount: e.Amount, HomeAmount: e.Amount, CategoryID: e.CategoryID,
		Note: e.Note, NoteKey: domain.NoteKey(e.Note), MemberID: e.MemberID, ToMemberID: e.ToMemberID, RuleID: e.RuleID, CreatedBy: e.CreatedBy,
		CreatedAt: stamp(e.CreatedAt), UpdatedAt: stamp(e.UpdatedAt)}
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		if err := useKey(ctx, tx, group, e.Key, e.ID); err != nil {
			return err
		}
		// Another space's id updates nothing: no row comes back. An edit keeps who, or which template, made it and when.
		err := tx.NewInsert().Model(&r).Value("currency", "(SELECT currency FROM spaces WHERE id = ?)", group).
			On("CONFLICT (id) DO UPDATE").
			Set("kind = excluded.kind, date = excluded.date, amount = excluded.amount, home_amount = excluded.home_amount").
			Set("category_id = excluded.category_id, note = excluded.note, note_key = excluded.note_key").
			Set("member_id = excluded.member_id, to_member_id = excluded.to_member_id, rule_id = excluded.rule_id").
			Set("updated_at = excluded.updated_at").
			Where("e.space_id = excluded.space_id").Returning("created_by, created_at, recurring_id, receipt").Scan(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*shareRow)(nil)).Where("entry_id = ?", e.ID).Exec(ctx); err != nil {
			return err
		}
		for _, sh := range e.Shares {
			row := shareRow{EntryID: e.ID, MemberID: sh.MemberID, Amount: sh.Amount}
			if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.GroupEntry{}, mapErr(err)
	}
	return groupEntry(r, e.Shares), nil
}

func (s *Store) DeleteGroupEntry(ctx context.Context, user, group, id string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*entryRow)(nil)).Where("id = ? AND space_id = ?", id, group).Exec(ctx))
}

// usedMember maps the failure of removing a member the space's entries name to ErrConflict.
func usedMember(err error) error {
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return domain.ErrConflict
	}
	return mapErr(err)
}
