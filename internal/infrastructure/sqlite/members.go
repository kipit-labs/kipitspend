package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"
)

// HandOver links i to account i.UserID in place of the person kipitid's sync made for i, who never signed in here, if
// any: their profile, kipitid's, becomes the account's, in this transaction, so no later sync has to bring it back.
// The account then owes kipitid the link.
func (s *Store) HandOver(ctx context.Context, i accounts.ExternalIdentity) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var person userRow
		err := tx.NewSelect().Model(&person).Where("u.email IS NULL").Where(of("u.id"), i.Issuer, i.Subject).Scan(ctx)
		found := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return mapErr(err)
		}
		if found {
			if err := replacePerson(ctx, tx, person.ID, i.UserID); err != nil {
				return err
			}
		}
		q := tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 1")
		if found {
			q = q.Set("name = ?", person.Name).Set("language = ?", person.Language).
				Set("picture = ?", person.Picture).Set("avatar_id = ?", person.AvatarID).
				Set("kipitid_banned = ?", person.KipitidBanned).Set("sessions_revoked_at = ?", person.SessionsRevokedAt)
		}
		if err := affected(q.Where("id = ?", i.UserID).Exec(ctx)); err != nil {
			return err
		}
		_, err = linkFirst(ctx, tx, i)
		return err
	})
}

// replacePerson deletes person, whom kipitid's sync made and who never signed in here, for account, theirs too: the
// shared spaces they were added to, their friendships and their blocks become the account's. Where both are members, person stays as a
// guest.
func replacePerson(ctx context.Context, tx bun.Tx, person, account string) error {
	if _, err := tx.NewRaw("UPDATE OR IGNORE space_members SET user_id = ? WHERE user_id = ? AND space_id != ?", account, person, person).
		Exec(ctx); err != nil {
		return mapErr(err)
	}
	if _, err := tx.NewRaw("UPDATE space_members SET was_user_id = ? WHERE was_user_id = ?", account, person).Exec(ctx); err != nil {
		return mapErr(err)
	}
	if err := moveFriendships(ctx, tx, person, account); err != nil {
		return err
	}
	if err := moveBlocks(ctx, tx, person, account); err != nil {
		return err
	}
	_, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", person).Exec(ctx)
	return mapErr(err)
}

func (s *Store) OwedLinks(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.NewSelect().Model((*userRow)(nil)).Column("id").Where("link_owed = 1 AND email IS NOT NULL").Order("id").Scan(ctx, &ids)
	return ids, mapErr(err)
}

func (s *Store) SettleLink(ctx context.Context, id string) error {
	return affected(s.db.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 0").Where("id = ?", id).Exec(ctx))
}

// LeaveUser deletes the user, which every table with a user column cascades, and makes them again as kipitid's
// person, with their identity, friendships, blocks and places in kipitid's spaces, kipitid's too: what they had on kipitspend goes. An account with no
// identity, or only one kept from a kipitid the app left, is only deleted. One transaction reads the identities and
// decides, so a link at the same time can't turn a leave into a deletion. ErrConflict for the last admin
// (keepsAdmin).
func (s *Store) LeaveUser(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var u userRow
		if err := tx.NewSelect().Model(&u).Where("id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		// Transactions run one at a time (one connection): nothing changes the admins between this check and the delete.
		var keeps bool
		if err := tx.NewRaw("SELECT "+keepsAdmin, id).Scan(ctx, &keeps); err != nil {
			return mapErr(err)
		} else if !keeps {
			return accounts.ErrConflict
		}
		var is []identityRow
		if err := tx.NewSelect().Model(&is).Where("user_id = ? AND issuer NOT LIKE ?", id, keptIssuers).Scan(ctx); err != nil {
			return mapErr(err)
		}
		var fs []friendshipRow
		if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		var bs []blockRow
		if err := tx.NewSelect().Model(&bs).Where("? IN (blocker_id, blocked_id)", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		// Who is in kipitid's spaces is kipitid's too.
		var ms []memberRow
		if err := tx.NewSelect().Model(&ms).Where("user_id = ?", id).
			Where("space_id IN (SELECT id FROM spaces WHERE kipitid_space IS NOT NULL)").Scan(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx); err != nil || len(is) == 0 {
			return mapErr(err)
		}
		person := userRow{ID: u.ID, Name: u.Name, Language: u.Language, CreatedAt: u.CreatedAt, Picture: u.Picture,
			AvatarID: u.AvatarID, SessionsRevokedAt: u.SessionsRevokedAt, KipitidBanned: u.KipitidBanned}
		if _, err := tx.NewInsert().Model(&person).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewInsert().Model(&is).Exec(ctx); err != nil {
			return mapErr(err)
		}
		for _, m := range ms {
			if _, err := tx.NewUpdate().Model(&m).Column("user_id", "role").WherePK().Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if len(fs) > 0 {
			if _, err := tx.NewInsert().Model(&fs).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if len(bs) > 0 {
			if _, err := tx.NewInsert().Model(&bs).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}
