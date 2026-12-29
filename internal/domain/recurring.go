package domain

import "context"

// Unit is how a template's period is counted.
type Unit string

const (
	Day   Unit = "day"
	Week  Unit = "week"
	Month Unit = "month"
)

// Recurring is a template that makes an entry every Every Units, from NextDate on, while not Paused. AnchorDay is the
// day of the month a monthly one falls on, kept across short months. In another currency than the space's, its entries
// take Rate, or for "" each its date's.
type Recurring struct {
	ID         string `json:"id"`
	Kind       Kind   `json:"kind"`
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
	Rate       string `json:"rate,omitempty"`
	CategoryID string `json:"categoryId"`
	MethodID   string `json:"methodId,omitempty"`
	Note       string `json:"note"`
	Every      int    `json:"every"`
	Unit       Unit   `json:"unit"`
	AnchorDay  int    `json:"-"`
	NextDate   string `json:"nextDate"`
	Paused     bool   `json:"paused"`
	// A shared space's: who pays ("" the pot), the members it is for (all for none), and the rule it is shared by.
	MemberID string   `json:"memberId,omitempty"`
	For      []string `json:"for,omitempty"`
	RuleID   string   `json:"ruleId,omitempty"`
	// CreatedBy is the person whose today its entries are made by, "" once they're gone (UTC then).
	CreatedBy string `json:"-"`
}

// Due is an active template with what its entries need: its space and the space's currency, and the time zone its
// today is in ("" for UTC); in a shared space, its members and its rule (nil for the weights) to share them by.
type Due struct {
	Recurring
	Space, SpaceCurrency, TimeZone string
	Members                        []Member
	Rule                           *Rule
}

// RecurringRepository keeps each space's templates. Every method but DueRecurring takes the space.
type RecurringRepository interface {
	ListRecurring(ctx context.Context, space string) ([]Recurring, error)
	GetRecurring(ctx context.Context, space, id string) (Recurring, error)
	// PutRecurring adds r or replaces the space's template of its id (its CreatedBy kept); ErrNotFound when the id is
	// another space's.
	PutRecurring(ctx context.Context, space string, r Recurring) error
	DeleteRecurring(ctx context.Context, space, id string) error
	// DueRecurring are the active templates due by date (the latest anyone's today can be), of space or of every space
	// for "".
	DueRecurring(ctx context.Context, space, date string) ([]Due, error)
	// MakeRecurring adds e, the entry of r on r.NextDate (none when it is made already), with its shares in a shared
	// space, and moves r to next, in one transaction; false, with nothing done, when r's next date isn't r.NextDate
	// anymore.
	MakeRecurring(ctx context.Context, r Due, e Entry, shares []Share, next string) (bool, error)
}
