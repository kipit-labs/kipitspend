package domain

import (
	"context"
	"time"
)

// Kind is what an entry or a category is: money out or in.
type Kind string

const (
	Expense Kind = "expense"
	Income  Kind = "income"
)

// Category groups a person's entries of one kind. Archived, it leaves the choices but keeps its entries; the Other
// one of each kind is never archived.
type Category struct {
	ID       string `json:"id"`
	Kind     Kind   `json:"kind"`
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Colour   string `json:"colour"`
	Position int    `json:"position"`
	Archived bool   `json:"archived"`
	Other    bool   `json:"other"`
}

// Entry is an expense or an income: Amount (positive, minor units) in Currency as typed, and HomeAmount, the same in
// the owner's home currency (Amount × Rate, Rate "" in the home currency).
type Entry struct {
	ID         string `json:"id"`
	Kind       Kind   `json:"kind"`
	Date       string `json:"date"`
	Amount     int64  `json:"amount"`
	Currency   string `json:"currency"`
	Rate       string `json:"rate,omitempty"`
	HomeAmount int64  `json:"homeAmount"`
	CategoryID string `json:"categoryId"`
	Note       string `json:"note"`
	NoteKey    string `json:"-"`
	// RecurringID is the template that made the entry, "" for none.
	RecurringID string `json:"recurringId,omitempty"`
	// MethodID is the payment method, "" for none.
	MethodID string `json:"methodId,omitempty"`
	// GroupEntryID is the group's entry that wrote it, read-only then, and GroupID its group; "" for none.
	GroupEntryID string    `json:"groupEntryId,omitempty"`
	GroupID      string    `json:"groupId,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// EntryFilter picks entries; zero fields pick all. Month is YYYY-MM; Query is matched in the notes' keys; Before is
// the date and id of the last entry of the page before.
type EntryFilter struct {
	Month      string
	CategoryID string
	Kind       Kind
	Query      string
	Before     *Cursor
}

// Cursor is where a page of entries, newest first, ends.
type Cursor struct{ Date, ID string }

// Totals add home amounts: income in, expense out.
type Totals struct {
	Income  int64 `json:"income"`
	Expense int64 `json:"expense"`
}

// MonthTotals are a month's (YYYY-MM) totals.
type MonthTotals struct {
	Month string `json:"month"`
	Totals
}

// CategoryTotal is what entries of a category add up to.
type CategoryTotal struct {
	CategoryID string `json:"categoryId"`
	Amount     int64  `json:"amount"`
}

// CategoryRepository keeps each person's categories. Every method takes the owner: another's is ErrNotFound.
type CategoryRepository interface {
	ListCategories(ctx context.Context, owner string) ([]Category, error)
	// SeedCategories adds cs when the owner has none yet, else nothing.
	SeedCategories(ctx context.Context, owner string, cs []Category) error
	GetCategory(ctx context.Context, owner, id string) (Category, error)
	// CreateCategory adds c last of its kind and returns it; ErrConflict for a name the kind has.
	CreateCategory(ctx context.Context, owner string, c Category) (Category, error)
	// UpdateCategory saves c's name, icon, colour and archived; ErrConflict for a name the kind has.
	UpdateCategory(ctx context.Context, owner string, c Category) error
	// OrderCategories sets the positions of the categories ids, in that order.
	OrderCategories(ctx context.Context, owner string, ids []string) error
}

// EntryRepository keeps each person's entries. Every method takes the owner: another's is ErrNotFound.
type EntryRepository interface {
	GetEntry(ctx context.Context, owner, id string) (Entry, error)
	// PutEntry adds e or replaces the owner's entry of its id, and returns it as stored; ErrNotFound when the id is
	// another person's.
	PutEntry(ctx context.Context, owner string, e Entry) (Entry, error)
	DeleteEntry(ctx context.Context, owner, id string) error
	// ListEntries are the entries f picks, newest first, at most limit.
	ListEntries(ctx context.Context, owner string, f EntryFilter, limit int) ([]Entry, error)
	// EntryTotals add up every entry f picks, Before aside.
	EntryTotals(ctx context.Context, owner string, f EntryFilter) (Totals, error)
	// MonthTotals are the totals of the months from from to to (YYYY-MM, both included) that have entries.
	MonthTotals(ctx context.Context, owner, from, to string) ([]MonthTotals, error)
	// CategoryTotals add up the month's entries of kind by category, the largest first.
	CategoryTotals(ctx context.Context, owner, month string, kind Kind) ([]CategoryTotal, error)
	// LastRate is the rate the owner last used from one currency to another; ErrNotFound for none.
	LastRate(ctx context.Context, owner, from, to string) (string, error)
	RememberRate(ctx context.Context, owner, from, to, rate string) error
}

// ErrUnknownCurrency is a currency code money doesn't know.
var ErrUnknownCurrency = Coded(ErrInvalid, "unknown_currency", "unknown currency")

// Budget is a monthly limit in the home currency on a spending category, or on all spending for CategoryID "".
type Budget struct {
	CategoryID string `json:"categoryId"`
	MonthLimit int64  `json:"monthLimit"`
}

// BudgetRepository keeps each person's limits. Every method takes the owner.
type BudgetRepository interface {
	ListBudgets(ctx context.Context, owner string) ([]Budget, error)
	// SetBudget adds or replaces the limit of b's category; a MonthLimit of 0 removes it.
	SetBudget(ctx context.Context, owner string, b Budget) error
}
