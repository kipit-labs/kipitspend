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
// day of the month a monthly one falls on, kept across short months.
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
}

// Due is an active template with what its owner's entries need: their home currency, and the time zone their today
// is in ("" for UTC).
type Due struct {
	Recurring
	Owner, HomeCurrency, TimeZone string
}

// RecurringRepository keeps each person's templates. Every method but DueRecurring takes the owner.
type RecurringRepository interface {
	ListRecurring(ctx context.Context, owner string) ([]Recurring, error)
	GetRecurring(ctx context.Context, owner, id string) (Recurring, error)
	// PutRecurring adds r or replaces the owner's template of its id; ErrNotFound when the id is another person's.
	PutRecurring(ctx context.Context, owner string, r Recurring) error
	DeleteRecurring(ctx context.Context, owner, id string) error
	// DueRecurring are the active templates due by date (the latest anyone's today can be), of owner or of everyone
	// for "".
	DueRecurring(ctx context.Context, owner, date string) ([]Due, error)
	// MakeRecurring adds e, the entry of r on r.NextDate (none when it is made already), and moves r to next, in one
	// transaction; false, with nothing done, when r's next date isn't r.NextDate anymore.
	MakeRecurring(ctx context.Context, r Due, e Entry, next string) (bool, error)
}
