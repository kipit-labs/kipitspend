package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

var _ domain.GroupRepository = (*Store)(nil)

// A group is a shared space: the spaces' rows but personal ones.

type spaceRow struct {
	bun.BaseModel `bun:"table:spaces,alias:p"`

	ID           string `bun:"id,pk"`
	KipitidSpace string `bun:",nullzero"`
	Waiting      bool
	Name         string
	Kind         domain.GroupKind
	Currency     string
	Starts       string `bun:",nullzero"`
	Ends         string `bun:",nullzero"`
	Budget       int64
	Monthly      bool
	ClosedAt     *time.Time
	CreatedAt    time.Time
}

func newSpaceRow(g domain.Group) spaceRow {
	return spaceRow{ID: g.ID, KipitidSpace: g.KipitidSpace, Name: g.Name, Kind: g.Kind, Currency: g.Currency, Starts: g.Starts, Ends: g.Ends, Budget: g.Budget,
		Monthly: g.Monthly, ClosedAt: tsp(g.ClosedAt), CreatedAt: stamp(g.CreatedAt)}
}

func (r spaceRow) domain(members []domain.Member) domain.Group {
	return domain.Group{ID: r.ID, KipitidSpace: r.KipitidSpace, Linked: r.KipitidSpace != "", Name: r.Name, Kind: r.Kind, Currency: r.Currency, Starts: r.Starts, Ends: r.Ends, Budget: r.Budget,
		Monthly: r.Monthly, ClosedAt: r.ClosedAt, CreatedAt: r.CreatedAt, Members: members}
}

type memberRow struct {
	bun.BaseModel `bun:"table:space_members,alias:sm"`

	ID        string `bun:"id,pk"`
	SpaceID   string
	UserID    string `bun:",nullzero"`
	Name      string
	Role      domain.Role `bun:",nullzero"`
	Weight    int64
	Position  int
	CreatedAt time.Time
}

// mine limits q, on spaces as p, to the shared spaces user is a member of.
func mine(q *bun.SelectQuery, user string) *bun.SelectQuery {
	return q.Where("p.kind != 'personal' AND EXISTS (SELECT 1 FROM space_members m WHERE m.space_id = p.id AND m.user_id = ?)", user)
}

// isMember is ErrNotFound unless user is a member of the shared space group.
func isMember(ctx context.Context, db bun.IDB, user, group string) error {
	ok, err := db.NewSelect().TableExpr("space_members AS m").Join("JOIN spaces AS sp ON sp.id = m.space_id AND sp.kind != 'personal'").
		Where("m.space_id = ? AND m.user_id = ?", group, user).Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound
	}
	return nil
}

// members are the members of the spaces of ids, by space, in order: a person by their current name.
func members(ctx context.Context, db bun.IDB, ids ...string) (map[string][]domain.Member, error) {
	var rows []struct {
		SpaceID  string
		ID       string
		UserID   sql.NullString
		Name     string
		Picture  string
		AvatarID string
		Role     sql.NullString
		Weight   int64
	}
	err := db.NewSelect().TableExpr("space_members AS sm").
		ColumnExpr("sm.space_id, sm.id, sm.user_id, coalesce(u.name, sm.name) AS name, coalesce(u.picture, '') AS picture, "+
			"coalesce(u.avatar_id, '') AS avatar_id, sm.role, sm.weight").
		Join("LEFT JOIN users AS u ON u.id = sm.user_id").
		Where("sm.space_id IN (?)", bun.List(ids)).Order("sm.space_id", "sm.position", "sm.id").Scan(ctx, &rows)
	out := map[string][]domain.Member{}
	for _, r := range rows {
		out[r.SpaceID] = append(out[r.SpaceID], domain.Member{ID: r.ID, UserID: r.UserID.String, Name: r.Name, Picture: r.Picture,
			AvatarID: r.AvatarID, Role: domain.Role(r.Role.String), Weight: r.Weight})
	}
	return out, err
}

func (s *Store) GetGroup(ctx context.Context, user, id string) (domain.Group, error) {
	var r spaceRow
	if err := mine(s.db.NewSelect().Model(&r), user).Where("p.id = ?", id).Scan(ctx); err != nil {
		return domain.Group{}, mapErr(err)
	}
	ms, err := members(ctx, s.db, id)
	return r.domain(ms[id]), err
}

func (s *Store) CreateGroup(ctx context.Context, user string, g domain.Group, cs []domain.Category) (domain.Group, error) {
	g.ID = ids.New()
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if g.KipitidSpace != "" {
			if err := dropCopy(ctx, tx, g.KipitidSpace); err != nil {
				return err
			}
		}
		p := newSpaceRow(g)
		if _, err := tx.NewInsert().Model(&p).Exec(ctx); err != nil {
			return err
		}
		for i := range g.Members {
			g.Members[i].ID = ids.New()
			m := g.Members[i]
			r := memberRow{ID: m.ID, SpaceID: g.ID, UserID: m.UserID, Name: m.Name, Role: m.Role, Weight: m.Weight, Position: i, CreatedAt: p.CreatedAt}
			if _, err := tx.NewInsert().Model(&r).Exec(ctx); err != nil {
				return err
			}
		}
		if err := addCategories(ctx, tx, g.ID, cs); err != nil {
			return err
		}
		return isMember(ctx, tx, user, g.ID)
	})
	if err != nil {
		return domain.Group{}, mapErr(err)
	}
	return s.GetGroup(ctx, user, g.ID)
}

func addCategories(ctx context.Context, tx bun.Tx, space string, cs []domain.Category) error {
	if len(cs) == 0 {
		return nil
	}
	rows := make([]categoryRow, len(cs))
	for i, c := range cs {
		c.ID = ids.New()
		rows[i] = newCategoryRow(space, c)
	}
	_, err := tx.NewInsert().Model(&rows).Exec(ctx)
	return err
}

func (s *Store) UpdateGroup(ctx context.Context, user string, g domain.Group) error {
	if err := isMember(ctx, s.db, user, g.ID); err != nil {
		return err
	}
	r := newSpaceRow(g)
	q := s.db.NewUpdate().Model(&r).Column("budget", "monthly")
	if g.KipitidSpace == "" { // else the rest is its sync's to write
		q = q.Column("name", "kind", "starts", "ends", "closed_at")
	}
	return affected(q.Where("id = ?", g.ID).Exec(ctx))
}

func (s *Store) DeleteGroup(ctx context.Context, user, id string) error {
	if err := isMember(ctx, s.db, user, id); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*spaceRow)(nil)).Where("id = ?", id).Exec(ctx))
}

func (s *Store) AddMember(ctx context.Context, user, group string, m domain.Member) (domain.Member, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return domain.Member{}, err
	}
	m.ID = ids.New()
	r := memberRow{ID: m.ID, SpaceID: group, UserID: m.UserID, Name: m.Name, Role: m.Role, Weight: m.Weight, CreatedAt: now()}
	_, err := s.db.NewInsert().Model(&r).
		Value("position", nextPosition, group).Exec(ctx)
	return m, mapErr(err)
}

func (s *Store) UpdateMember(ctx context.Context, user, group string, m domain.Member) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	r := memberRow{ID: m.ID, UserID: m.UserID, Name: m.Name, Role: m.Role, Weight: m.Weight}
	return affected(s.db.NewUpdate().Model(&r).Column("user_id", "name", "role", "weight").
		Where("id = ? AND space_id = ?", m.ID, group).Exec(ctx))
}

func (s *Store) RemoveMember(ctx context.Context, user, group, member string) error {
	return usedMember(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		if err := affected(tx.NewDelete().Model((*memberRow)(nil)).Where("id = ? AND space_id = ?", member, group).Exec(ctx)); err != nil {
			return err
		}
		return dropIfNobody(ctx, tx, group)
	}))
}

func (s *Store) LeaveGroup(ctx context.Context, user, group string) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		res, err := tx.NewUpdate().Table("space_members").
			Set("name = (SELECT name FROM users WHERE id = ?)", user).Set("user_id = NULL, role = NULL").
			Where("space_id = ? AND user_id = ?", group, user).Exec(ctx)
		if err := affected(res, err); err != nil {
			return err
		}
		return dropIfNobody(ctx, tx, group)
	}))
}

// dropIfNobody deletes group once no person of this instance is a member: nobody could see it anymore.
func dropIfNobody(ctx context.Context, tx bun.Tx, group string) error {
	_, err := tx.NewDelete().Model((*spaceRow)(nil)).Where("id = ? AND kind != 'personal'", group).
		Where("NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = ? AND user_id IS NOT NULL)", group).Exec(ctx)
	return err
}

func (s *Store) GroupCategories(ctx context.Context, user, group string) ([]domain.Category, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	cs, err := s.ListCategories(ctx, group)
	out := []domain.Category{}
	for _, c := range cs {
		if c.Kind == domain.Expense {
			out = append(out, c)
		}
	}
	return out, err
}

func (s *Store) ListPeople(ctx context.Context, user string) ([]domain.Person, error) {
	var out []domain.Person
	err := noBlock(s.db.NewSelect().TableExpr("users AS u"), user).Column("u.id", "u.name", "u.picture", "u.avatar_id").Where("u.banned_at IS NULL").
		OrderExpr("u.name COLLATE NOCASE, u.id").Scan(ctx, &out)
	if errors.Is(err, sql.ErrNoRows) || out == nil {
		return []domain.Person{}, nil
	}
	return out, mapErr(err)
}
