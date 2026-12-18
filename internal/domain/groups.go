package domain

import (
	"context"
	"time"
)

// GroupKind is what a group is for; it only picks the icon.
type GroupKind string

const (
	Couple     GroupKind = "couple"
	Flat       GroupKind = "flat"
	Trip       GroupKind = "trip"
	OtherGroup GroupKind = "other"
)

// Group is a common pot: its members put money in and spend from it, in Currency. Starts, Ends ("" for none) and
// Budget (0 for none) are optional; a closed group is over, folded away in the list. A Monthly one is read month by
// month.
type Group struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Kind      GroupKind  `json:"kind"`
	Currency  string     `json:"currency"`
	Starts    string     `json:"starts,omitempty"`
	Ends      string     `json:"ends,omitempty"`
	Budget    int64      `json:"budget"`
	Monthly   bool       `json:"monthly"`
	ClosedAt  *time.Time `json:"closedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	Members   []Member   `json:"members"`
}

// Member is a person of this instance (UserID) or a guest (UserID ""), with their part: a Weight among the members'.
// Name is the person's current name, or the guest's.
type Member struct {
	ID     string `json:"id"`
	UserID string `json:"userId,omitempty"`
	Name   string `json:"name"`
	Weight int64  `json:"weight"`
}

// Mine is a member's own settings for a group: the category of theirs ("" for their Shared one) and the rate to their
// home currency ("" for none) of the entries the group writes for them.
type Mine struct {
	CategoryID string `json:"categoryId"`
	Rate       string `json:"rate"`
}

// GroupCategory is one of a group's own expense categories.
type GroupCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Colour   string `json:"colour"`
	Position int    `json:"position"`
}

// Person is someone of this instance who can be made a member.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupRepository keeps the groups. Every method takes the person asking, user: a group they aren't a member of is
// ErrNotFound, admins included.
type GroupRepository interface {
	ListGroups(ctx context.Context, user string) ([]Group, error)
	GetGroup(ctx context.Context, user, id string) (Group, error)
	// CreateGroup adds g, its members (user among them) and its categories, and returns it as stored.
	CreateGroup(ctx context.Context, user string, g Group, cs []GroupCategory) (Group, error)
	// UpdateGroup saves g's name, kind, dates, budget, whether it is monthly and its closed time.
	UpdateGroup(ctx context.Context, user string, g Group) error
	DeleteGroup(ctx context.Context, user, id string) error
	// AddMember adds m last and returns it; ErrConflict for a person already a member.
	AddMember(ctx context.Context, user, group string, m Member) (Member, error)
	// UpdateMember saves m's weight, and a guest's name or the person it becomes; ErrConflict for a person already a
	// member.
	UpdateMember(ctx context.Context, user, group string, m Member) error
	// RemoveMember removes a member; ErrConflict while the group's entries name them.
	RemoveMember(ctx context.Context, user, group, member string) error
	// LeaveGroup makes user a guest of the group by their name; a group nobody of this instance is left in goes.
	LeaveGroup(ctx context.Context, user, group string) error
	Mine(ctx context.Context, user, group string) (Mine, error)
	SetMine(ctx context.Context, user, group string, m Mine) error
	GroupCategories(ctx context.Context, user, group string) ([]GroupCategory, error)
	// Rules are the group's rules, in order.
	Rules(ctx context.Context, user, group string) ([]Rule, error)
	// PutRule adds r last or replaces the group's rule of its id (ErrNotFound when the id is another group's); a
	// default r makes the others not.
	PutRule(ctx context.Context, user, group string, r Rule) (Rule, error)
	// DeleteRule deletes it; the entries shared by it keep their shares.
	DeleteRule(ctx context.Context, user, group, id string) error
	// ListPeople are everyone of this instance not banned, by name.
	ListPeople(ctx context.Context) ([]Person, error)
}

// Rule says what the members a spent entry is for owe, instead of their weights: Brackets of the amount, applied as
// tax brackets. The payer's own part is the rest. Default is the one the app preselects.
type Rule struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Brackets []Bracket `json:"brackets"`
	Default  bool      `json:"default"`
}

// Bracket is a slice of an amount, up to UpTo minor units from the previous bracket's (0: no limit, the last one), at
// BP basis points (10000 is 100 %).
type Bracket struct {
	UpTo int64 `json:"upTo"`
	BP   int64 `json:"bp"`
}

// GroupEntryKind is what a group's entry does to the pot.
type GroupEntryKind string

const (
	// PutIn is money a member puts in the pot.
	PutIn GroupEntryKind = "put_in"
	// Spent is money spent for the group: from the pot, or paid by a member, who puts it in at once.
	Spent GroupEntryKind = "spent"
	// Transfer is money paid from a member, or the pot, to another member: evening up, or closing the group.
	Transfer GroupEntryKind = "transfer"
)

// GroupEntry is one of a group's entries, Amount in the group's currency. MemberID is who put in, paid, or paid the
// transfer ("" for the pot); ToMemberID a transfer's receiver. A spent entry has a CategoryID of the group's and
// Shares, each For member's part: they add up to Amount, by the members' weights or by RuleID's rule ("" for weights).
type GroupEntry struct {
	ID         string         `json:"id"`
	Kind       GroupEntryKind `json:"kind"`
	Date       string         `json:"date"`
	Amount     int64          `json:"amount"`
	CategoryID string         `json:"categoryId,omitempty"`
	Note       string         `json:"note"`
	MemberID   string         `json:"memberId,omitempty"`
	ToMemberID string         `json:"toMemberId,omitempty"`
	Shares     []Share        `json:"shares,omitempty"`
	RuleID     string         `json:"ruleId,omitempty"`
	CreatedBy  string         `json:"createdBy,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
}

// Share is a member's part of a spent entry.
type Share struct {
	MemberID string `json:"memberId"`
	Amount   int64  `json:"amount"`
}

// Mirror is an entry of a member's own that a group's entry writes: what they put in, or got back.
type Mirror struct {
	Owner string
	Entry Entry
}

// GroupEntryRepository keeps the groups' entries and the entries of their members' own they write. Every method takes
// the person asking: a group they aren't a member of is ErrNotFound.
type GroupEntryRepository interface {
	// ListGroupEntries are all the group's entries, newest first.
	ListGroupEntries(ctx context.Context, user, group string) ([]GroupEntry, error)
	GetGroupEntry(ctx context.Context, user, group, id string) (GroupEntry, error)
	// PutGroupEntry adds e or replaces the group's entry of its id, its shares, and the members' own entries it writes
	// with mirrors, at once; ErrNotFound when the id is another group's.
	PutGroupEntry(ctx context.Context, user, group string, e GroupEntry, mirrors []Mirror) (GroupEntry, error)
	// DeleteGroupEntry deletes it with its shares and the members' own entries it wrote.
	DeleteGroupEntry(ctx context.Context, user, group, id string) error
	// SetMirrors replaces the entries of user's own the group's entries wrote with es.
	SetMirrors(ctx context.Context, user, group string, es []Entry) error
}
