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

type potRow struct {
	bun.BaseModel `bun:"table:pots,alias:p"`

	ID        string `bun:"id,pk"`
	Name      string
	Kind      domain.GroupKind
	Currency  string
	Starts    string `bun:",nullzero"`
	Ends      string `bun:",nullzero"`
	Budget    int64
	Monthly   bool
	ClosedAt  *time.Time
	CreatedAt time.Time
}

func newPotRow(g domain.Group) potRow {
	return potRow{ID: g.ID, Name: g.Name, Kind: g.Kind, Currency: g.Currency, Starts: g.Starts, Ends: g.Ends, Budget: g.Budget,
		Monthly: g.Monthly, ClosedAt: tsp(g.ClosedAt), CreatedAt: stamp(g.CreatedAt)}
}

func (r potRow) domain(members []domain.Member) domain.Group {
	return domain.Group{ID: r.ID, Name: r.Name, Kind: r.Kind, Currency: r.Currency, Starts: r.Starts, Ends: r.Ends, Budget: r.Budget,
		Monthly: r.Monthly, ClosedAt: r.ClosedAt, CreatedAt: r.CreatedAt, Members: members}
}

type potMemberRow struct {
	bun.BaseModel `bun:"table:pot_members,alias:pm"`

	ID         string `bun:"id,pk"`
	PotID      string
	UserID     string `bun:",nullzero"`
	Name       string
	Weight     int64
	CategoryID string `bun:",nullzero"`
	Rate       string `bun:",nullzero"`
	Position   int
	CreatedAt  time.Time
}

type potCategoryRow struct {
	bun.BaseModel `bun:"table:pot_categories,alias:pc"`

	ID       string `bun:"id,pk"`
	PotID    string
	Name     string
	Icon     string
	Colour   string
	Position int
}

// mine limits q, on pots as p, to the groups user is a member of.
func mine(q *bun.SelectQuery, user string) *bun.SelectQuery {
	return q.Where("EXISTS (SELECT 1 FROM pot_members m WHERE m.pot_id = p.id AND m.user_id = ?)", user)
}

// isMember is ErrNotFound unless user is a member of group.
func isMember(ctx context.Context, db bun.IDB, user, group string) error {
	ok, err := db.NewSelect().Table("pot_members").Where("pot_id = ? AND user_id = ?", group, user).Exists(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound
	}
	return nil
}

// members are the members of the groups of ids, by group, in order: a person by their current name.
func members(ctx context.Context, db bun.IDB, ids ...string) (map[string][]domain.Member, error) {
	var rows []struct {
		PotID  string
		ID     string
		UserID sql.NullString
		Name   string
		Weight int64
	}
	err := db.NewSelect().TableExpr("pot_members AS pm").
		ColumnExpr("pm.pot_id, pm.id, pm.user_id, coalesce(u.name, pm.name) AS name, pm.weight").
		Join("LEFT JOIN users AS u ON u.id = pm.user_id").
		Where("pm.pot_id IN (?)", bun.List(ids)).Order("pm.pot_id", "pm.position", "pm.id").Scan(ctx, &rows)
	out := map[string][]domain.Member{}
	for _, r := range rows {
		out[r.PotID] = append(out[r.PotID], domain.Member{ID: r.ID, UserID: r.UserID.String, Name: r.Name, Weight: r.Weight})
	}
	return out, err
}

func (s *Store) ListGroups(ctx context.Context, user string) ([]domain.Group, error) {
	var rows []potRow
	if err := mine(s.db.NewSelect().Model(&rows), user).Order("p.created_at", "p.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	if len(rows) == 0 {
		return []domain.Group{}, nil
	}
	potIDs := make([]string, len(rows))
	for i, r := range rows {
		potIDs[i] = r.ID
	}
	ms, err := members(ctx, s.db, potIDs...)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Group, len(rows))
	for i, r := range rows {
		out[i] = r.domain(ms[r.ID])
	}
	return out, nil
}

func (s *Store) GetGroup(ctx context.Context, user, id string) (domain.Group, error) {
	var r potRow
	if err := mine(s.db.NewSelect().Model(&r), user).Where("p.id = ?", id).Scan(ctx); err != nil {
		return domain.Group{}, mapErr(err)
	}
	ms, err := members(ctx, s.db, id)
	return r.domain(ms[id]), err
}

func (s *Store) CreateGroup(ctx context.Context, user string, g domain.Group, cs []domain.GroupCategory) (domain.Group, error) {
	g.ID = ids.New()
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		p := newPotRow(g)
		if _, err := tx.NewInsert().Model(&p).Exec(ctx); err != nil {
			return err
		}
		for i := range g.Members {
			g.Members[i].ID = ids.New()
			m := g.Members[i]
			r := potMemberRow{ID: m.ID, PotID: g.ID, UserID: m.UserID, Name: m.Name, Weight: m.Weight, Position: i, CreatedAt: p.CreatedAt}
			if _, err := tx.NewInsert().Model(&r).Exec(ctx); err != nil {
				return err
			}
		}
		for _, c := range cs {
			r := potCategoryRow{ID: ids.New(), PotID: g.ID, Name: c.Name, Icon: c.Icon, Colour: c.Colour, Position: c.Position}
			if _, err := tx.NewInsert().Model(&r).Exec(ctx); err != nil {
				return err
			}
		}
		return isMember(ctx, tx, user, g.ID)
	})
	if err != nil {
		return domain.Group{}, mapErr(err)
	}
	return s.GetGroup(ctx, user, g.ID)
}

func (s *Store) UpdateGroup(ctx context.Context, user string, g domain.Group) error {
	if err := isMember(ctx, s.db, user, g.ID); err != nil {
		return err
	}
	r := newPotRow(g)
	return affected(s.db.NewUpdate().Model(&r).Column("name", "kind", "starts", "ends", "budget", "monthly", "closed_at").
		Where("id = ?", g.ID).Exec(ctx))
}

func (s *Store) DeleteGroup(ctx context.Context, user, id string) error {
	if err := isMember(ctx, s.db, user, id); err != nil {
		return err
	}
	return affected(s.db.NewDelete().Model((*potRow)(nil)).Where("id = ?", id).Exec(ctx))
}

func (s *Store) AddMember(ctx context.Context, user, group string, m domain.Member) (domain.Member, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return domain.Member{}, err
	}
	m.ID = ids.New()
	r := potMemberRow{ID: m.ID, PotID: group, UserID: m.UserID, Name: m.Name, Weight: m.Weight, CreatedAt: now()}
	_, err := s.db.NewInsert().Model(&r).
		Value("position", "(SELECT coalesce(max(position) + 1, 0) FROM pot_members WHERE pot_id = ?)", group).Exec(ctx)
	return m, mapErr(err)
}

func (s *Store) UpdateMember(ctx context.Context, user, group string, m domain.Member) error {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return err
	}
	r := potMemberRow{ID: m.ID, UserID: m.UserID, Name: m.Name, Weight: m.Weight}
	return affected(s.db.NewUpdate().Model(&r).Column("user_id", "name", "weight").
		Where("id = ? AND pot_id = ?", m.ID, group).Exec(ctx))
}

func (s *Store) RemoveMember(ctx context.Context, user, group, member string) error {
	return usedMember(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := isMember(ctx, tx, user, group); err != nil {
			return err
		}
		if err := affected(tx.NewDelete().Model((*potMemberRow)(nil)).Where("id = ? AND pot_id = ?", member, group).Exec(ctx)); err != nil {
			return err
		}
		return dropIfNobody(ctx, tx, group)
	}))
}

func (s *Store) LeaveGroup(ctx context.Context, user, group string) error {
	return mapErr(s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().Table("pot_members").
			Set("name = (SELECT name FROM users WHERE id = ?)", user).
			Set("user_id = NULL, category_id = NULL, rate = NULL").
			Where("pot_id = ? AND user_id = ?", group, user).Exec(ctx)
		if err := affected(res, err); err != nil {
			return err
		}
		// What they put in stays theirs, an entry like any other now (in their personal space, whose id is theirs).
		_, err = tx.NewUpdate().Table("entries").Set("pot_entry_id = NULL").Where("space_id = ?", user).
			Where("pot_entry_id IN (SELECT id FROM pot_entries WHERE pot_id = ?)", group).Exec(ctx)
		if err != nil {
			return err
		}
		return dropIfNobody(ctx, tx, group)
	}))
}

// dropIfNobody deletes group once no person of this instance is a member: nobody could see it anymore.
func dropIfNobody(ctx context.Context, tx bun.Tx, group string) error {
	_, err := tx.NewDelete().Model((*potRow)(nil)).Where("id = ?", group).
		Where("NOT EXISTS (SELECT 1 FROM pot_members WHERE pot_id = ? AND user_id IS NOT NULL)", group).Exec(ctx)
	return err
}

func (s *Store) Mine(ctx context.Context, user, group string) (domain.Mine, error) {
	var r potMemberRow
	err := s.db.NewSelect().Model(&r).Column("category_id", "rate").Where("pot_id = ? AND user_id = ?", group, user).Scan(ctx)
	return domain.Mine{CategoryID: r.CategoryID, Rate: r.Rate}, mapErr(err)
}

func (s *Store) SetMine(ctx context.Context, user, group string, m domain.Mine) error {
	r := potMemberRow{CategoryID: m.CategoryID, Rate: m.Rate}
	return affected(s.db.NewUpdate().Model(&r).Column("category_id", "rate").
		Where("pot_id = ? AND user_id = ?", group, user).Exec(ctx))
}

func (s *Store) GroupCategories(ctx context.Context, user, group string) ([]domain.GroupCategory, error) {
	if err := isMember(ctx, s.db, user, group); err != nil {
		return nil, err
	}
	var rows []potCategoryRow
	if err := s.db.NewSelect().Model(&rows).Where("pot_id = ?", group).Order("position", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.GroupCategory, len(rows))
	for i, r := range rows {
		out[i] = domain.GroupCategory{ID: r.ID, Name: r.Name, Icon: r.Icon, Colour: r.Colour, Position: r.Position}
	}
	return out, nil
}

func (s *Store) ListPeople(ctx context.Context) ([]domain.Person, error) {
	var out []domain.Person
	err := s.db.NewSelect().Table("users").Column("id", "name").Where("banned_at IS NULL").
		OrderExpr("name COLLATE NOCASE, id").Scan(ctx, &out)
	if errors.Is(err, sql.ErrNoRows) || out == nil {
		return []domain.Person{}, nil
	}
	return out, mapErr(err)
}
