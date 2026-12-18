package domain

import (
	"context"
	"time"
)

// ShareLink lets people without an account read a group until ExpiresAt; only its token's hash is kept.
type ShareLink struct {
	ID        string    `json:"id"`
	CreatedBy string    `json:"createdBy,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Shared is what a share link shows: the group (its members without their account ids), its categories, rules and
// entries (without who wrote them).
type Shared struct {
	Group      Group
	Categories []GroupCategory
	Rules      []Rule
	Entries    []GroupEntry
	ExpiresAt  time.Time
}

// LinkRepository keeps the groups' share links. Every method but Shared takes the person asking: a group they aren't
// a member of is ErrNotFound.
type LinkRepository interface {
	// CreateLink adds l to the group with the hash of its token.
	CreateLink(ctx context.Context, user, group string, l ShareLink, hash []byte) error
	// Links are the group's links alive at now, newest first.
	Links(ctx context.Context, user, group string, now time.Time) ([]ShareLink, error)
	DeleteLink(ctx context.Context, user, group, id string) error
	// Shared is the group of the link of hash, alive at now; ErrNotFound otherwise.
	Shared(ctx context.Context, hash []byte, now time.Time) (Shared, error)
}
