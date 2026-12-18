// Package groups holds the groups: common pots for a couple, a flat or friends on a trip, their members and parts.
package groups

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

const (
	// MaxName is the longest group or guest name, in characters.
	MaxName = 60
	// MaxWeight is the largest part a member has.
	MaxWeight = 100
	// MaxMembers is how many members a group has at most.
	MaxMembers = 50
	maxBudget  = 1e13 - 1
)

var (
	// ErrInvalid names the field in params.field.
	ErrInvalid = domain.Coded(domain.ErrInvalid, "invalid_group", "a group needs a name of 60 characters at most, a kind, a currency, and dates in order")
	// ErrMember names the field in params.field.
	ErrMember      = domain.Coded(domain.ErrInvalid, "invalid_member", "a member is a person of this instance or a guest's name, with a part from 1 to 100")
	ErrMemberTaken = domain.Coded(domain.ErrConflict, "member_taken", "this person is already a member")
	ErrMemberUsed  = domain.Coded(domain.ErrConflict, "member_used", "the group's entries name this member")
)

var kinds = []domain.GroupKind{domain.Couple, domain.Flat, domain.Trip, domain.OtherGroup}

type Service struct {
	repo    domain.GroupRepository
	entries domain.GroupEntryRepository
	users   domain.UserRepository
	// categories checks a person's own category; cats lists theirs (seeded the first time) and adds the Shared one.
	categories domain.CategoryRepository
	cats       *categories.Service
	// ledger is the people's own entries: the rate they last used.
	ledger domain.EntryRepository
	links  domain.LinkRepository
	clock  domain.Clock
}

// Repos are the repositories the groups use.
type Repos struct {
	Groups     domain.GroupRepository
	Entries    domain.GroupEntryRepository
	Users      domain.UserRepository
	Categories domain.CategoryRepository
	Ledger     domain.EntryRepository
	Links      domain.LinkRepository
}

func NewService(r Repos, cats *categories.Service, clock domain.Clock) *Service {
	return &Service{repo: r.Groups, entries: r.Entries, users: r.Users, categories: r.Categories, cats: cats, ledger: r.Ledger, links: r.Links, clock: clock}
}

// Input is a group as typed. Members are the others besides the person creating it, who joins with Weight. Monthly
// nil is month by month for any group but a trip.
type Input struct {
	Name     string           `json:"name"`
	Kind     domain.GroupKind `json:"kind"`
	Currency string           `json:"currency"`
	Starts   string           `json:"starts"`
	Ends     string           `json:"ends"`
	Budget   int64            `json:"budget"`
	Weight   int64            `json:"weight"`
	Members  []MemberInput    `json:"members"`
	Monthly  *bool            `json:"monthly"`
}

// MemberInput is a person of this instance (UserID) or a guest (Name), and their part; a zero Weight is 1.
type MemberInput struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Weight int64  `json:"weight"`
}

// Card is a group in the list: its summary's totals and where user stands.
type Card struct {
	domain.Group
	In      int64 `json:"in"`
	Spent   int64 `json:"spent"`
	Left    int64 `json:"left"`
	Balance int64 `json:"balance"`
}

// List is user's groups, each with its totals.
func (s *Service) List(ctx context.Context, user string) ([]Card, error) {
	gs, err := s.repo.ListGroups(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]Card, len(gs))
	for i, g := range gs {
		es, err := s.entries.ListGroupEntries(ctx, user, g.ID)
		if err != nil {
			return nil, err
		}
		sum := Summarize(g.Members, es)
		out[i] = Card{Group: g, In: sum.In, Spent: sum.Spent, Left: sum.Left}
		for j, m := range g.Members {
			if m.UserID == user {
				out[i].Balance = sum.Balances[j].Balance
			}
		}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, user, id string) (domain.Group, error) {
	return s.repo.GetGroup(ctx, user, id)
}

func (s *Service) People(ctx context.Context) ([]domain.Person, error) { return s.repo.ListPeople(ctx) }

func (s *Service) Categories(ctx context.Context, user, id string) ([]domain.GroupCategory, error) {
	return s.repo.GroupCategories(ctx, user, id)
}

// Create makes a group of me's with the members of in, me first, and the group's categories in me's language.
func (s *Service) Create(ctx context.Context, me domain.User, in Input) (domain.Group, error) {
	g := domain.Group{Name: strings.TrimSpace(in.Name), Kind: in.Kind, Currency: in.Currency, Starts: in.Starts, Ends: in.Ends,
		Budget: in.Budget, Monthly: in.Kind != domain.Trip, CreatedAt: s.clock.Now()}
	set(&g.Monthly, in.Monthly)
	if err := valid(g); err != nil {
		return domain.Group{}, err
	}
	if len(in.Members) >= MaxMembers {
		return domain.Group{}, memberErr("members")
	}
	people, err := s.people(ctx)
	if err != nil {
		return domain.Group{}, err
	}
	g.Members = []domain.Member{{UserID: me.ID, Name: me.Name, Weight: or1(in.Weight)}}
	for _, mi := range in.Members {
		m, err := member(mi, people)
		if err != nil {
			return domain.Group{}, err
		}
		if m.UserID != "" && slices.ContainsFunc(g.Members, func(o domain.Member) bool { return o.UserID == m.UserID }) {
			return domain.Group{}, ErrMemberTaken
		}
		g.Members = append(g.Members, m)
	}
	if !validWeight(g.Members[0].Weight) {
		return domain.Group{}, memberErr("weight")
	}
	return s.repo.CreateGroup(ctx, me.ID, g, categories.GroupSeed(me.Language))
}

// Change is what Update changes; nil fields stay. The currency stays what it was made with.
type Change struct {
	Name    *string           `json:"name"`
	Kind    *domain.GroupKind `json:"kind"`
	Starts  *string           `json:"starts"`
	Ends    *string           `json:"ends"`
	Budget  *int64            `json:"budget"`
	Closed  *bool             `json:"closed"`
	Monthly *bool             `json:"monthly"`
}

func (s *Service) Update(ctx context.Context, user, id string, c Change) (domain.Group, error) {
	g, err := s.repo.GetGroup(ctx, user, id)
	if err != nil {
		return domain.Group{}, err
	}
	set(&g.Name, c.Name)
	g.Name = strings.TrimSpace(g.Name)
	set(&g.Kind, c.Kind)
	set(&g.Starts, c.Starts)
	set(&g.Ends, c.Ends)
	set(&g.Budget, c.Budget)
	set(&g.Monthly, c.Monthly)
	if c.Closed != nil {
		switch {
		case !*c.Closed:
			g.ClosedAt = nil
		case g.ClosedAt == nil:
			now := s.clock.Now()
			g.ClosedAt = &now
		}
	}
	if err := valid(g); err != nil {
		return domain.Group{}, err
	}
	renamed := c.Name != nil
	if err := s.repo.UpdateGroup(ctx, user, g); err != nil || !renamed {
		return g, err
	}
	// The name is in the notes of the people's own entries.
	for _, m := range g.Members {
		if m.UserID != "" {
			if err := s.resync(ctx, m.UserID, g); err != nil {
				return domain.Group{}, err
			}
		}
	}
	return g, nil
}

func (s *Service) Delete(ctx context.Context, user, id string) error {
	return s.repo.DeleteGroup(ctx, user, id)
}

func (s *Service) Leave(ctx context.Context, user, id string) error {
	return s.repo.LeaveGroup(ctx, user, id)
}

func (s *Service) AddMember(ctx context.Context, user, group string, in MemberInput) (domain.Member, error) {
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return domain.Member{}, err
	}
	if len(g.Members) >= MaxMembers {
		return domain.Member{}, memberErr("members")
	}
	people, err := s.people(ctx)
	if err != nil {
		return domain.Member{}, err
	}
	m, err := member(in, people)
	if err != nil {
		return domain.Member{}, err
	}
	m, err = s.repo.AddMember(ctx, user, group, m)
	return m, taken(err)
}

// MemberChange changes a member's part, a guest's name, or makes a guest the person of UserID; nil fields stay.
type MemberChange struct {
	Weight *int64  `json:"weight"`
	Name   *string `json:"name"`
	UserID *string `json:"userId"`
}

func (s *Service) UpdateMember(ctx context.Context, user, group, id string, c MemberChange) (domain.Member, error) {
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return domain.Member{}, err
	}
	i := slices.IndexFunc(g.Members, func(m domain.Member) bool { return m.ID == id })
	if i < 0 {
		return domain.Member{}, domain.ErrNotFound
	}
	m := g.Members[i]
	set(&m.Weight, c.Weight)
	if !validWeight(m.Weight) {
		return domain.Member{}, memberErr("weight")
	}
	if (c.Name != nil || c.UserID != nil) && m.UserID != "" {
		return domain.Member{}, memberErr("name") // a person's name is theirs
	}
	if c.Name != nil {
		m.Name = strings.TrimSpace(*c.Name)
		if !validName(m.Name) {
			return domain.Member{}, memberErr("name")
		}
	}
	if c.UserID != nil {
		people, err := s.people(ctx)
		if err != nil {
			return domain.Member{}, err
		}
		name, ok := people[*c.UserID]
		if !ok {
			return domain.Member{}, memberErr("userId")
		}
		m.UserID, m.Name = *c.UserID, name
	}
	if err := taken(s.repo.UpdateMember(ctx, user, group, m)); err != nil || c.UserID == nil {
		return m, err
	}
	// What the guest put in becomes the person's own.
	g.Members = slices.Clone(g.Members)
	g.Members[i] = m
	return m, s.resync(ctx, m.UserID, g)
}

func (s *Service) RemoveMember(ctx context.Context, user, group, id string) error {
	err := s.repo.RemoveMember(ctx, user, group, id)
	if domain.IsKind(err, domain.ErrConflict) {
		return ErrMemberUsed
	}
	return err
}

func (s *Service) Mine(ctx context.Context, user, group string) (domain.Mine, error) {
	return s.repo.Mine(ctx, user, group)
}

// SetMine sets me's category and rate for the group: an expense category of theirs, not archived, and a rate when
// the group's currency isn't their home one (none otherwise).
func (s *Service) SetMine(ctx context.Context, me domain.User, group string, m domain.Mine) (domain.Mine, error) {
	g, err := s.repo.GetGroup(ctx, me.ID, group)
	if err != nil {
		return domain.Mine{}, err
	}
	if m.CategoryID != "" {
		c, err := s.categories.GetCategory(ctx, me.ID, m.CategoryID)
		if domain.IsKind(err, domain.ErrNotFound) || err == nil && (c.Kind != domain.Expense || c.Archived) {
			return domain.Mine{}, memberErr("categoryId")
		}
		if err != nil {
			return domain.Mine{}, err
		}
	}
	m.Rate = strings.TrimSpace(m.Rate)
	switch {
	case g.Currency == me.HomeCurrency:
		m.Rate = ""
	case m.Rate != "":
		if _, err := money.ParseRate(m.Rate); err != nil {
			return domain.Mine{}, entries.ErrRate
		}
	}
	if err := s.repo.SetMine(ctx, me.ID, group, m); err != nil {
		return domain.Mine{}, err
	}
	return m, s.resync(ctx, me.ID, g)
}

// people are the names of everyone who can be made a member, by id.
func (s *Service) people(ctx context.Context) (map[string]string, error) {
	list, err := s.repo.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(list))
	for _, p := range list {
		out[p.ID] = p.Name
	}
	return out, nil
}

func member(in MemberInput, people map[string]string) (domain.Member, error) {
	m := domain.Member{UserID: in.UserID, Weight: or1(in.Weight)}
	if !validWeight(m.Weight) {
		return domain.Member{}, memberErr("weight")
	}
	if m.UserID != "" {
		name, ok := people[m.UserID]
		if !ok {
			return domain.Member{}, memberErr("userId")
		}
		m.Name = name
		return m, nil
	}
	m.Name = strings.TrimSpace(in.Name)
	if !validName(m.Name) {
		return domain.Member{}, memberErr("name")
	}
	return m, nil
}

func valid(g domain.Group) error {
	_, known := money.Digits(g.Currency)
	switch {
	case !validName(g.Name):
		return invalid("name")
	case !slices.Contains(kinds, g.Kind):
		return invalid("kind")
	case !known:
		return invalid("currency")
	case !isDate(g.Starts) || !isDate(g.Ends) || g.Starts != "" && g.Ends != "" && g.Ends < g.Starts:
		return invalid("dates")
	case g.Budget < 0 || g.Budget > maxBudget:
		return invalid("budget")
	}
	return nil
}

func validName(n string) bool {
	l := utf8.RuneCountInString(n)
	return l > 0 && l <= MaxName
}

func validWeight(w int64) bool { return w >= 1 && w <= MaxWeight }

// isDate is whether s is a calendar date, or "" for none.
func isDate(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func or1(w int64) int64 {
	if w == 0 {
		return 1
	}
	return w
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func taken(err error) error {
	if domain.IsKind(err, domain.ErrConflict) {
		return ErrMemberTaken
	}
	return err
}

func invalid(field string) error {
	err := *ErrInvalid
	err.Params = map[string]any{"field": field}
	return &err
}

func memberErr(field string) error {
	err := *ErrMember
	err.Params = map[string]any{"field": field}
	return &err
}
