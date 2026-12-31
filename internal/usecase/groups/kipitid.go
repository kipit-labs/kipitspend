package groups

import (
	"context"
	"slices"
	"strings"

	"github.com/kipit-labs/kipitid/social/spaces"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// ErrCurrencyLocked is another currency for a space that has money, or an amount set, in its own.
var ErrCurrencyLocked = domain.Coded(domain.ErrConflict, "currency_locked", "the currency changes only before the first entry, budget or recurring expense")

// ErrNeedsKipitid is a space to connect by someone whose account kipitid doesn't know.
var ErrNeedsKipitid = domain.Coded(domain.ErrConflict, "space_needs_kipitid", "your account isn't linked to kipitid")

// Spaces acts on kipitid's spaces, as user by: what it takes is pulled before it returns. The rules are its own.
type Spaces interface {
	Create(ctx context.Context, by string, sp spaces.Space) (string, error)
	Edit(ctx context.Context, by, id string, c spaces.Change) error
	SetMember(ctx context.Context, by, id, person string, role spaces.Role) error
	RemoveMember(ctx context.Context, by, id, person string) error
	Delete(ctx context.Context, by, id string) error
}

// Connect has the shared spaces of people linked to kipitid made there, for every kipit app, and changed there. The
// money, the parts, the guests, the rules and the links stay kipitspend's.
func (s *Service) Connect(there Spaces) { s.kipitid = there }

// linked is whether g is a space of kipitid's.
func (s *Service) linked(g domain.Group) bool { return g.KipitidSpace != "" && s.kipitid != nil }

// createThere makes g's space at kipitid, by me and with the people of g: its id there.
func (s *Service) createThere(ctx context.Context, me string, g domain.Group) (string, error) {
	sp := spaces.Space{Name: g.Name, Kind: spaces.Kind(g.Kind), Starts: g.Starts, Ends: g.Ends}
	for _, m := range g.Members {
		if m.UserID != "" && m.UserID != me {
			sp.Members = append(sp.Members, spaces.Member{PersonID: m.UserID, Role: spaces.Role(m.Role)})
		}
	}
	id, err := s.kipitid.Create(ctx, me, sp)
	return id, stranger(err)
}

// stranger is err, but for someone kipitid doesn't know: as for anyone who isn't a friend.
func stranger(err error) error {
	if domain.IsKind(err, domain.ErrNotFound) {
		return spaces.ErrNotFriend
	}
	return err
}

// Link makes a space of the app's own one of kipitid's, with the people in it, whom the owner is friends with. What
// kipitspend has in it stays as it is.
func (s *Service) Link(ctx context.Context, ac domain.Access) (domain.Group, error) {
	user, id, err := s.owner(ac)
	if err != nil {
		return domain.Group{}, err
	}
	g, err := s.repo.GetGroup(ctx, user, id)
	if err != nil || g.Linked {
		return g, err
	}
	if g.ClosedAt != nil {
		return domain.Group{}, invalid("closed")
	}
	if there, err := s.onKipitid(ctx, user); err != nil {
		return domain.Group{}, err
	} else if !there {
		return domain.Group{}, ErrNeedsKipitid
	}
	space, err := s.createThere(ctx, user, g)
	if err != nil {
		return domain.Group{}, err
	}
	if err := s.repo.LinkGroup(ctx, user, id, space); err != nil {
		_ = s.kipitid.Delete(ctx, user, space)
		return domain.Group{}, err
	}
	return s.repo.GetGroup(ctx, user, id)
}

func (s *Service) onKipitid(ctx context.Context, user string) (bool, error) {
	if s.kipitid == nil {
		return false, nil
	}
	return s.repo.OnKipitid(ctx, user)
}

// Start has a space made in another kipit app used here: the switcher lists it.
func (s *Service) Start(ctx context.Context, ac domain.Access) error {
	user, id, err := in(ac, domain.Editor)
	if err != nil {
		return err
	}
	return s.repo.StartGroup(ctx, user, id)
}

// editThere sends kipitid what of its space changes from g to c.
func (s *Service) editThere(ctx context.Context, user string, g domain.Group, c Change) error {
	var out spaces.Change
	if c.Name != nil {
		if name := strings.TrimSpace(*c.Name); name != g.Name {
			out.Name = &name
		}
	}
	if c.Kind != nil && *c.Kind != g.Kind {
		kind := spaces.Kind(*c.Kind)
		out.Kind = &kind
	}
	if c.Starts != nil && *c.Starts != g.Starts {
		out.Starts = c.Starts
	}
	if c.Ends != nil && *c.Ends != g.Ends {
		out.Ends = c.Ends
	}
	if c.Closed != nil && *c.Closed != (g.ClosedAt != nil) {
		out.Archived = c.Closed
	}
	if out == (spaces.Change{}) {
		return nil
	}
	return s.kipitid.Edit(ctx, user, g.KipitidSpace, out)
}

// addThere adds the person m to kipitid's space, and gives them their part here: the pull made them a member, unless it
// failed.
func (s *Service) addThere(ctx context.Context, user string, g domain.Group, m domain.Member, weighed bool) (domain.Member, error) {
	if isIn(g, m.UserID) {
		return domain.Member{}, ErrMemberTaken
	}
	if err := s.kipitid.SetMember(ctx, user, g.KipitidSpace, m.UserID, spaces.Role(m.Role)); err != nil {
		return domain.Member{}, stranger(err)
	}
	g, err := s.repo.GetGroup(ctx, user, g.ID)
	if err != nil {
		return domain.Member{}, err
	}
	i := slices.IndexFunc(g.Members, func(o domain.Member) bool { return o.UserID == m.UserID })
	if i < 0 {
		return s.repo.AddMember(ctx, user, g.ID, m)
	}
	if !weighed || g.Members[i].Weight == m.Weight { // someone back keeps the part they had
		return g.Members[i], nil
	}
	g.Members[i].Weight = m.Weight
	return g.Members[i], s.repo.UpdateMember(ctx, user, g.ID, g.Members[i])
}

func isIn(g domain.Group, user string) bool {
	return slices.ContainsFunc(g.Members, func(m domain.Member) bool { return m.UserID == user })
}

// changeThere has kipitid take what of a change from was to m it holds: a role, or a guest becoming a person.
func (s *Service) changeThere(ctx context.Context, user string, g domain.Group, was, m domain.Member) error {
	if m.UserID == was.UserID && m.Role == was.Role {
		return nil
	}
	guest := was.UserID == ""
	if guest {
		if isIn(g, m.UserID) {
			return ErrMemberTaken
		}
		// The pull then puts them in the guest's place, not beside it.
		if err := s.repo.ExpectMember(ctx, user, g.ID, m.ID, m.UserID); err != nil {
			return err
		}
	}
	err := s.kipitid.SetMember(ctx, user, g.KipitidSpace, m.UserID, spaces.Role(m.Role))
	if err != nil && guest {
		_ = s.repo.ExpectMember(ctx, user, g.ID, m.ID, "")
	}
	return stranger(err)
}
