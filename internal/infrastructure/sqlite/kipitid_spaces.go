package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social/spaces"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

// SyncedSpaces is the store as kipitid's sync writes the spaces it holds: ids are kipitid's, each space here has its
// own. Seed is a new space's categories in a language.
type SyncedSpaces struct {
	*Store
	Seed func(language string) []domain.Category
}

var _ client.SpaceCopy = SyncedSpaces{}

// PutSpace makes the space here kipitid's s. One not here yet is made waiting, in the currency and the language of its
// first owner.
func (s SyncedSpaces) PutSpace(ctx context.Context, sp spaces.Space) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error {
		var r spaceRow
		err := tx.NewSelect().Model(&r).Where("p.kipitid_space = ?", sp.ID).Scan(ctx)
		known := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return mapErr(err)
		}
		r.Name, r.Kind, r.Starts, r.Ends, r.ClosedAt = sp.Name, domain.GroupKind(sp.Kind), sp.Starts, sp.Ends, tsp(sp.ArchivedAt)
		if known {
			_, err = tx.NewUpdate().Model(&r).Column("name", "kind", "starts", "ends", "closed_at").WherePK().Exec(ctx)
		} else {
			err = s.newCopy(ctx, tx, &r, sp)
		}
		if err != nil {
			return mapErr(err)
		}
		in := []string{}
		for _, m := range sp.Members {
			in = append(in, m.PersonID)
			if err := join(ctx, tx, r.ID, m.PersonID, domain.Role(m.Role)); err != nil {
				return err
			}
		}
		return takeOut(ctx, tx, r.ID, in)
	})
}

func (s SyncedSpaces) newCopy(ctx context.Context, tx bun.Tx, r *spaceRow, sp spaces.Space) error {
	first := sp.Members[0].PersonID
	for _, m := range sp.Members {
		if m.Role == spaces.Owner {
			first = m.PersonID
			break
		}
	}
	var by struct{ Currency, Language string }
	if err := tx.NewRaw("SELECT p.currency, u.language FROM spaces AS p JOIN users AS u ON u.id = p.id WHERE p.id = ?", first).
		Scan(ctx, &by); err != nil {
		return err
	}
	r.ID, r.KipitidSpace, r.Waiting, r.Currency, r.CreatedAt = ids.New(), sp.ID, true, by.Currency, now()
	r.Monthly = sp.Kind != spaces.Trip
	if _, err := tx.NewInsert().Model(r).Exec(ctx); err != nil {
		return err
	}
	return addCategories(ctx, tx, r.ID, s.Seed(by.Language))
}

// EmptySpace takes everyone out of the space: its money stays, for who comes back.
func (s SyncedSpaces) EmptySpace(ctx context.Context, id string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error {
		var here []string
		if err := tx.NewSelect().Model((*spaceRow)(nil)).Column("id").Where("kipitid_space = ?", id).Scan(ctx, &here); err != nil {
			return mapErr(err)
		}
		for _, space := range here {
			if err := takeOut(ctx, tx, space, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s SyncedSpaces) UnlinkSpace(ctx context.Context, id string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return unlinkSpaces(ctx, tx, "kipitid_space = ?", id) })
}

// unlinkSpaces makes kipitid's spaces where holds the app's own, with the members they have. One never used here goes,
// and one with nobody left.
func unlinkSpaces(ctx context.Context, tx bun.Tx, where string, args ...any) error {
	if _, err := tx.NewDelete().Model((*spaceRow)(nil)).Where("waiting = 1").Where(where, args...).Exec(ctx); err != nil {
		return mapErr(err)
	}
	var unlinked []string
	if err := tx.NewUpdate().Model((*spaceRow)(nil)).Set("kipitid_space = NULL").Where(where, args...).Returning("id").
		Scan(ctx, &unlinked); err != nil {
		return mapErr(err)
	}
	for _, id := range unlinked {
		if err := dropIfNobody(ctx, tx, id); err != nil {
			return mapErr(err)
		}
		// Those kipitid lets in here may be without an owner: the first of those with the most to say is one now.
		if _, err := tx.NewRaw(`UPDATE space_members SET role = 'owner' WHERE id = (SELECT id FROM space_members
				WHERE space_id = ?0 AND user_id IS NOT NULL ORDER BY role != 'editor', position, id LIMIT 1)
			AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = ?0 AND role = 'owner')`, id).Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// join has user in the space with role: a member already, back as the guest they were, or new and last.
func join(ctx context.Context, tx bun.Tx, space, user string, role domain.Role) error {
	for _, q := range []*bun.UpdateQuery{
		tx.NewUpdate().Model((*memberRow)(nil)).Set("role = ?", role).Where("space_id = ? AND user_id = ?", space, user),
		tx.NewUpdate().Model((*memberRow)(nil)).Set("role = ?, user_id = was_user_id, was_user_id = NULL", role).
			Where("space_id = ? AND was_user_id = ?", space, user),
	} {
		if err := affected(q.Exec(ctx)); err == nil || !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	r := memberRow{ID: ids.New(), SpaceID: space, UserID: user, Role: role, Weight: 1, CreatedAt: now()}
	_, err := tx.NewInsert().Model(&r).Value("name", "(SELECT name FROM users WHERE id = ?)", user).
		Value("position", nextPosition, space).Exec(ctx)
	return mapErr(err)
}

const nextPosition = "(SELECT coalesce(max(position) + 1, 0) FROM space_members WHERE space_id = ?)"

// takeOut takes the people but those of ids out of the space. Those its money names stay as guests by their name, so
// that the balances still add up, until they're back.
func takeOut(ctx context.Context, tx bun.Tx, space string, ids []string) error {
	const others = "space_id = ? AND user_id IS NOT NULL AND user_id NOT IN (?)"
	in := bun.List(append([]string{""}, ids...)) // NOT IN (NULL), of no ids, holds for nobody
	if _, err := tx.NewDelete().Model((*memberRow)(nil)).Where(others, space, in).
		Where("NOT EXISTS (SELECT 1 FROM entries WHERE member_id = sm.id OR to_member_id = sm.id)").
		Where("NOT EXISTS (SELECT 1 FROM entry_shares WHERE member_id = sm.id)").
		Where("NOT EXISTS (SELECT 1 FROM recurring WHERE member_id = sm.id)").Exec(ctx); err != nil {
		return mapErr(err)
	}
	// Whoever a guest was marked for before, this is the one they were.
	if _, err := tx.NewRaw(`UPDATE space_members SET was_user_id = NULL WHERE space_id = ?0 AND was_user_id IN
		(SELECT user_id FROM space_members WHERE space_id = ?0 AND user_id IS NOT NULL AND user_id NOT IN (?1))`, space, in).Exec(ctx); err != nil {
		return mapErr(err)
	}
	_, err := tx.NewUpdate().Model((*memberRow)(nil)).Set("name = (SELECT name FROM users WHERE id = sm.user_id)").
		Set("was_user_id = user_id, user_id = NULL, role = NULL").Where(others, space, in).Exec(ctx)
	return mapErr(err)
}

func (s *Store) OnKipitid(ctx context.Context, user string) (bool, error) {
	ok, err := s.db.NewSelect().Model((*identityRow)(nil)).Where("user_id = ? AND issuer NOT LIKE ?", user, keptIssuers).Exists(ctx)
	return ok, mapErr(err)
}

func (s *Store) LinkGroup(ctx context.Context, user, group, space string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		if err := dropCopy(ctx, tx, space); err != nil {
			return err
		}
		return affected(tx.NewUpdate().Model((*spaceRow)(nil)).Set("kipitid_space = ?", space).
			Where("id = ? AND kipitid_space IS NULL", group).Exec(ctx))
	})
}

// dropCopy deletes what the sync made of kipitid's space, still waiting, for the one it is made or linked for.
func dropCopy(ctx context.Context, tx bun.Tx, space string) error {
	_, err := tx.NewDelete().Model((*spaceRow)(nil)).Where("kipitid_space = ? AND waiting = 1", space).Exec(ctx)
	return mapErr(err)
}

func (s *Store) StartGroup(ctx context.Context, user, group string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewUpdate().Model((*spaceRow)(nil)).Set("waiting = 0").Where("id = ?", group).Exec(ctx))
}

func (s *Store) ExpectMember(ctx context.Context, user, group, member, person string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	return affected(s.db.NewUpdate().Model((*memberRow)(nil)).Set("was_user_id = CASE WHEN id = ? THEN nullif(?, '') END", member, person).
		Where("space_id = ? AND (id = ? OR was_user_id = ?)", group, member, person).Exec(ctx))
}

func (s *Store) SetGroupCurrency(ctx context.Context, user, group, code string) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	err := affected(s.db.NewUpdate().Model((*spaceRow)(nil)).Set("currency = ?", code).Where("id = ? AND budget = 0", group).
		Where("NOT EXISTS (SELECT 1 FROM entries WHERE space_id = p.id)").
		Where("NOT EXISTS (SELECT 1 FROM budgets WHERE space_id = p.id)").
		Where("NOT EXISTS (SELECT 1 FROM recurring WHERE space_id = p.id)").Exec(ctx))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrConflict
	}
	return err
}
