package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/uptrace/bun"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

var _ domain.GroupEntryRepository = (*Store)(nil)

type potEntryRow struct {
	bun.BaseModel `bun:"table:pot_entries,alias:pe"`

	ID         string `bun:"id,pk"`
	PotID      string
	Kind       domain.GroupEntryKind
	Date       string
	Amount     int64
	CategoryID string `bun:",nullzero"`
	Note       string
	MemberID   string `bun:",nullzero"`
	ToMemberID string `bun:",nullzero"`
	RuleID     string `bun:",nullzero"`
	CreatedBy  string `bun:",nullzero"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type potShareRow struct {
	bun.BaseModel `bun:"table:pot_shares,alias:ps"`

	PotEntryID string `bun:",pk"`
	MemberID   string `bun:",pk"`
	Amount     int64
}

func (r potEntryRow) domain(shares []domain.Share) domain.GroupEntry {
	return domain.GroupEntry{ID: r.ID, Kind: r.Kind, Date: r.Date, Amount: r.Amount, CategoryID: r.CategoryID, Note: r.Note,
		MemberID: r.MemberID, ToMemberID: r.ToMemberID, Shares: shares, RuleID: r.RuleID, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// shares are the shares of the group's entries, by entry, in the members' order.
func shares(ctx context.Context, db bun.IDB, group string) (map[string][]domain.Share, error) {
	var rows []potShareRow
	err := db.NewSelect().Model(&rows).Join("JOIN pot_members AS m ON m.id = ps.member_id").
		Where("m.pot_id = ?", group).Order("ps.pot_entry_id", "m.position", "m.id").Scan(ctx)
	out := map[string][]domain.Share{}
	for _, r := range rows {
		out[r.PotEntryID] = append(out[r.PotEntryID], domain.Share{MemberID: r.MemberID, Amount: r.Amount})
	}
	return out, mapErr(err)
}

func (s *Store) ListGroupEntries(ctx context.Context, user, group string) ([]domain.GroupEntry, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []potEntryRow
	if err := s.db.NewSelect().Model(&rows).Where("pot_id = ?", group).Order("date DESC", "id DESC").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	sh, err := shares(ctx, s.db, group)
	if err != nil {
		return nil, err
	}
	out := make([]domain.GroupEntry, len(rows))
	for i, r := range rows {
		out[i] = r.domain(sh[r.ID])
	}
	return out, nil
}

func (s *Store) GetGroupEntry(ctx context.Context, user, group, id string) (domain.GroupEntry, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return domain.GroupEntry{}, err
	}
	var r potEntryRow
	if err := s.db.NewSelect().Model(&r).Where("id = ? AND pot_id = ?", id, group).Scan(ctx); err != nil {
		return domain.GroupEntry{}, mapErr(err)
	}
	var rows []potShareRow
	err := s.db.NewSelect().Model(&rows).Join("JOIN pot_members AS m ON m.id = ps.member_id").
		Where("ps.pot_entry_id = ?", id).Order("m.position", "m.id").Scan(ctx)
	var sh []domain.Share
	for _, x := range rows {
		sh = append(sh, domain.Share{MemberID: x.MemberID, Amount: x.Amount})
	}
	return r.domain(sh), mapErr(err)
}

func (s *Store) PutGroupEntry(ctx context.Context, user, group string, e domain.GroupEntry, mirrors []domain.Mirror) (domain.GroupEntry, error) {
	r := potEntryRow{ID: e.ID, PotID: group, Kind: e.Kind, Date: e.Date, Amount: e.Amount, CategoryID: e.CategoryID, Note: e.Note,
		MemberID: e.MemberID, ToMemberID: e.ToMemberID, RuleID: e.RuleID, CreatedBy: e.CreatedBy, CreatedAt: stamp(e.CreatedAt), UpdatedAt: stamp(e.UpdatedAt)}
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		// Another group's id updates nothing: no row comes back. An edit keeps who made it and when.
		err := tx.NewInsert().Model(&r).On("CONFLICT (id) DO UPDATE").
			Set("kind = excluded.kind, date = excluded.date, amount = excluded.amount, category_id = excluded.category_id").
			Set("note = excluded.note, member_id = excluded.member_id, to_member_id = excluded.to_member_id, rule_id = excluded.rule_id").
			Set("updated_at = excluded.updated_at").
			Where("pe.pot_id = excluded.pot_id").Returning("created_by, created_at").Scan(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*potShareRow)(nil)).Where("pot_entry_id = ?", e.ID).Exec(ctx); err != nil {
			return err
		}
		for _, sh := range e.Shares {
			row := potShareRow{PotEntryID: e.ID, MemberID: sh.MemberID, Amount: sh.Amount}
			if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
				return err
			}
		}
		if _, err := tx.NewDelete().Model((*entryRow)(nil)).Where("pot_entry_id = ?", e.ID).Exec(ctx); err != nil {
			return err
		}
		for _, m := range mirrors {
			m.Entry.GroupEntryID = e.ID
			row := newEntryRow(m.Owner, m.Entry)
			if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.GroupEntry{}, mapErr(err)
	}
	return r.domain(e.Shares), nil
}

func (s *Store) DeleteGroupEntry(ctx context.Context, user, group, id string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*potEntryRow)(nil)).Where("id = ? AND pot_id = ?", id, group).Exec(ctx))
}

func (s *Store) SetMirrors(ctx context.Context, user, group string, es []domain.Entry) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		// Their personal space's, whose id is theirs.
		_, err := tx.NewDelete().Model((*entryRow)(nil)).Where("space_id = ?", user).
			Where("pot_entry_id IN (SELECT id FROM pot_entries WHERE pot_id = ?)", group).Exec(ctx)
		if err != nil {
			return err
		}
		for _, e := range es {
			row := newEntryRow(user, e)
			if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	}))
}

// usedMember maps the failure of removing a member the group's entries name to ErrConflict.
func usedMember(err error) error {
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return domain.ErrConflict
	}
	return mapErr(err)
}
