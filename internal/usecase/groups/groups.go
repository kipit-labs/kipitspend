// Package groups holds the shared spaces (a group is one): a couple's, a flat's or friends' on a trip, their members,
// roles and parts, the entries' shares, rules, months and share links.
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
	// ErrFriendsLoading is a person looked for before kipitid's friendships are here. Guests need none.
	ErrFriendsLoading = domain.Coded(domain.ErrUnavailable, "friends_loading", "your friends aren't all here yet: try again shortly")
	// ErrPersonal is a shared space's part asked of a personal space: it has its person alone.
	ErrPersonal = domain.Coded(domain.ErrInvalid, "personal_space", "a personal space has no members, rules or links")
	// ErrLastOwner is the last owner leaving, going, or made something else: a space always keeps one.
	ErrLastOwner = domain.Coded(domain.ErrConflict, "last_owner", "a space keeps an owner: make someone else one first")
)

var kinds = []domain.GroupKind{domain.Couple, domain.Flat, domain.Trip, domain.OtherGroup}

type Service struct {
	repo    domain.GroupRepository
	entries domain.GroupEntryRepository
	links   domain.LinkRepository
	clock   domain.Clock
	// friendsOnly is whether only friends can be made members (People).
	friendsOnly bool
	kipitid     Spaces // nil: not connected (Connect)
}

// Repos are the repositories the groups use.
type Repos struct {
	Groups  domain.GroupRepository
	Entries domain.GroupEntryRepository
	Links   domain.LinkRepository
}

// NewService makes the service. friendsOnly is for an app connected to kipitid, where friends come from: alone, nobody
// could make any.
func NewService(r Repos, clock domain.Clock, friendsOnly bool) *Service {
	return &Service{repo: r.Groups, entries: r.Entries, links: r.Links, clock: clock, friendsOnly: friendsOnly}
}

// in is ac's person and space, once the space is a shared one and their role is role or more.
func in(ac domain.Access, role domain.Role) (user, group string, err error) {
	if ac.Space.Kind == domain.Personal {
		return "", "", ErrPersonal
	}
	return ac.User.ID, ac.Space.ID, ac.Can(role)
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

// MemberInput is a person of this instance (UserID) with a Role (an editor for ""), or a guest (Name), and their part;
// a zero Weight is 1.
type MemberInput struct {
	UserID string      `json:"userId"`
	Name   string      `json:"name"`
	Role   domain.Role `json:"role"`
	Weight int64       `json:"weight"`
}

func (s *Service) Get(ctx context.Context, ac domain.Access) (domain.Group, error) {
	user, group, err := in(ac, domain.Viewer)
	if err != nil {
		return domain.Group{}, err
	}
	return s.repo.GetGroup(ctx, user, group)
}

// People are who user can make a member of a shared space: their friends, or everyone where there are none to make, but
// nobody with a block between them, whoever made it. It is the one place that decides it, for the list and for each way in; members already there don't go by it.
func (s *Service) People(ctx context.Context, user string) ([]domain.Person, error) {
	if !s.friendsOnly {
		return s.repo.ListPeople(ctx, user)
	}
	if synced, err := s.repo.FriendsSynced(ctx); err != nil {
		return nil, err
	} else if !synced {
		return nil, ErrFriendsLoading
	}
	return s.repo.ListFriends(ctx, user)
}

// Create makes a shared space with the members of in, me first as its owner, and its categories in me's language.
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
	g.Members = []domain.Member{{UserID: me.ID, Name: me.Name, Role: domain.Owner, Weight: or1(in.Weight)}}
	for _, mi := range in.Members {
		m, err := s.member(ctx, me.ID, mi)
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
	there, err := s.onKipitid(ctx, me.ID)
	if err != nil {
		return domain.Group{}, err
	}
	if there {
		if g.KipitidSpace, err = s.createThere(ctx, me.ID, g); err != nil {
			return domain.Group{}, err
		}
	}
	made, err := s.repo.CreateGroup(ctx, me.ID, g, categories.Seed(me.Language))
	if err != nil && there {
		_ = s.kipitid.Delete(ctx, me.ID, g.KipitidSpace)
	}
	return made, err
}

// Change is what Update changes; nil fields stay. The currency changes only while no amount is in it.
type Change struct {
	Name     *string           `json:"name"`
	Kind     *domain.GroupKind `json:"kind"`
	Starts   *string           `json:"starts"`
	Ends     *string           `json:"ends"`
	Budget   *int64            `json:"budget"`
	Closed   *bool             `json:"closed"`
	Monthly  *bool             `json:"monthly"`
	Currency *string           `json:"currency"`
}

func (s *Service) Update(ctx context.Context, ac domain.Access, c Change) (domain.Group, error) {
	user, id, err := in(ac, domain.Owner)
	if err != nil {
		return domain.Group{}, err
	}
	g, err := s.repo.GetGroup(ctx, user, id)
	if err != nil {
		return domain.Group{}, err
	}
	was := g
	set(&g.Currency, c.Currency)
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
	if g.Currency != was.Currency {
		if err := s.repo.SetGroupCurrency(ctx, user, id, g.Currency); domain.IsKind(err, domain.ErrConflict) {
			return domain.Group{}, ErrCurrencyLocked
		} else if err != nil {
			return domain.Group{}, err
		}
	}
	if !s.linked(g) {
		return g, s.repo.UpdateGroup(ctx, user, g)
	}
	if err := s.editThere(ctx, user, was, c); err != nil {
		return domain.Group{}, err
	}
	if err := s.repo.UpdateGroup(ctx, user, g); err != nil {
		return domain.Group{}, err
	}
	return s.repo.GetGroup(ctx, user, id)
}

// Delete deletes the space and its money. kipitid's goes from every app, each keeping what it has in it.
func (s *Service) Delete(ctx context.Context, ac domain.Access) error {
	user, id, err := in(ac, domain.Owner)
	if err != nil {
		return err
	}
	g, err := s.repo.GetGroup(ctx, user, id)
	if err != nil {
		return err
	}
	if !s.linked(g) {
		return s.repo.DeleteGroup(ctx, user, id)
	}
	if err := s.kipitid.Delete(ctx, user, g.KipitidSpace); err != nil {
		return err
	}
	if err := s.repo.DeleteGroup(ctx, user, id); !domain.IsKind(err, domain.ErrNotFound) { // the pull drops one never used
		return err
	}
	return nil
}

// Leave makes the person a guest of the space by their name; its last owner stays while other people are members.
func (s *Service) Leave(ctx context.Context, ac domain.Access) error {
	user, id, err := in(ac, domain.Viewer)
	if err != nil {
		return err
	}
	g, err := s.repo.GetGroup(ctx, user, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(g.Members, func(m domain.Member) bool { return m.UserID == user })
	if lastOwner(g.Members, i) && slices.ContainsFunc(g.Members, func(m domain.Member) bool { return m.UserID != "" && m.UserID != user }) {
		return ErrLastOwner
	}
	if s.linked(g) {
		return s.kipitid.RemoveMember(ctx, user, g.KipitidSpace, user)
	}
	return s.repo.LeaveGroup(ctx, user, id)
}

// lastOwner is whether members[i] is the only owner.
func lastOwner(members []domain.Member, i int) bool {
	if i < 0 || members[i].Role != domain.Owner {
		return false
	}
	return !slices.ContainsFunc(members, func(m domain.Member) bool { return m.ID != members[i].ID && m.Role == domain.Owner })
}

func (s *Service) AddMember(ctx context.Context, ac domain.Access, in MemberInput) (domain.Member, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return domain.Member{}, err
	}
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return domain.Member{}, err
	}
	if len(g.Members) >= MaxMembers {
		return domain.Member{}, memberErr("members")
	}
	m, err := s.member(ctx, user, in)
	if err != nil {
		return domain.Member{}, err
	}
	if m.UserID != "" && s.linked(g) {
		return s.addThere(ctx, user, g, m, in.Weight != 0)
	}
	m, err = s.repo.AddMember(ctx, user, group, m)
	return m, taken(err)
}

// MemberChange changes a member's part, a person's role, a guest's name, or makes a guest the person of UserID (an
// editor unless Role says); nil fields stay.
type MemberChange struct {
	Weight *int64       `json:"weight"`
	Role   *domain.Role `json:"role"`
	Name   *string      `json:"name"`
	UserID *string      `json:"userId"`
}

func (s *Service) UpdateMember(ctx context.Context, ac domain.Access, id string, c MemberChange) (domain.Member, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return domain.Member{}, err
	}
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
		p, err := s.person(ctx, user, *c.UserID)
		if err != nil {
			return domain.Member{}, err
		}
		m.UserID, m.Name, m.Picture, m.AvatarID, m.Role = p.ID, p.Name, p.Picture, p.AvatarID, domain.Editor
	}
	if c.Role != nil {
		if m.UserID == "" || !slices.Contains(domain.Roles, *c.Role) {
			return domain.Member{}, memberErr("role")
		}
		if *c.Role != domain.Owner && lastOwner(g.Members, i) {
			return domain.Member{}, ErrLastOwner
		}
		m.Role = *c.Role
	}
	if s.linked(g) {
		if err := s.changeThere(ctx, user, g, g.Members[i], m); err != nil {
			return domain.Member{}, err
		}
	}
	return m, taken(s.repo.UpdateMember(ctx, user, group, m))
}

func (s *Service) RemoveMember(ctx context.Context, ac domain.Access, id string) error {
	user, group, err := s.owner(ac)
	if err != nil {
		return err
	}
	g, err := s.repo.GetGroup(ctx, user, group)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(g.Members, func(m domain.Member) bool { return m.ID == id })
	if lastOwner(g.Members, i) {
		return ErrLastOwner
	}
	if i >= 0 && g.Members[i].UserID != "" && s.linked(g) {
		return s.kipitid.RemoveMember(ctx, user, g.KipitidSpace, g.Members[i].UserID)
	}
	err = s.repo.RemoveMember(ctx, user, group, id)
	if domain.IsKind(err, domain.ErrConflict) {
		return ErrMemberUsed
	}
	return err
}

// owner is in(ac, domain.Owner).
func (s *Service) owner(ac domain.Access) (user, group string, err error) {
	return in(ac, domain.Owner)
}

// person is the person of id, whom user can make a member; the same error for someone they can't and for an id
// nobody has.
func (s *Service) person(ctx context.Context, user, id string) (domain.Person, error) {
	people, err := s.People(ctx, user)
	if err != nil {
		return domain.Person{}, err
	}
	i := slices.IndexFunc(people, func(p domain.Person) bool { return p.ID == id })
	if i < 0 {
		return domain.Person{}, memberErr("userId")
	}
	return people[i], nil
}

func (s *Service) member(ctx context.Context, user string, in MemberInput) (domain.Member, error) {
	m := domain.Member{UserID: in.UserID, Role: in.Role, Weight: or1(in.Weight)}
	if !validWeight(m.Weight) {
		return domain.Member{}, memberErr("weight")
	}
	if m.UserID != "" {
		p, err := s.person(ctx, user, m.UserID)
		if err != nil {
			return domain.Member{}, err
		}
		m.Name, m.Picture, m.AvatarID = p.Name, p.Picture, p.AvatarID
		if m.Role == "" {
			m.Role = domain.Editor
		}
		if !slices.Contains(domain.Roles, m.Role) {
			return domain.Member{}, memberErr("role")
		}
		return m, nil
	}
	m.Name, m.Role = strings.TrimSpace(in.Name), ""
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
