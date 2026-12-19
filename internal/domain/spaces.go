package domain

import "context"

// SpaceKind is what a space is for. A personal space is made with its person, has them alone, and goes with them.
type SpaceKind string

const Personal SpaceKind = "personal"

// Role is what a person member may do in a space.
type Role string

const Owner Role = "owner"

// Space is what money belongs to: entries, categories, budgets, recurring templates. Currency is what its totals are
// in. Role is the reader's in it.
type Space struct {
	ID       string    `json:"id"`
	Kind     SpaceKind `json:"kind"`
	Name     string    `json:"name"`
	Currency string    `json:"currency"`
	Role     Role      `json:"role"`
}

// Access is a person in a space they're a member of, as GetSpace found them: every use case that reads or writes a
// space's money takes one, so membership is checked before anything is read.
type Access struct {
	Space Space
	User  User
}

// PersonalAccess is u in their personal space, whose id is theirs: the groups' entries write there.
func PersonalAccess(u User) Access {
	return Access{Space: Space{ID: u.ID, Kind: Personal, Currency: u.HomeCurrency, Role: Owner}, User: u}
}

// SpaceRepository keeps the spaces and who is a member of which.
type SpaceRepository interface {
	// ListSpaces are the spaces user is a member of, their personal one first.
	ListSpaces(ctx context.Context, user string) ([]Space, error)
	// GetSpace is the space id with user's role in it; ErrNotFound when they aren't a member, or no such space.
	GetSpace(ctx context.Context, user, id string) (Space, error)
}
