package domain

import (
	"context"
	"strings"
	"time"
)

// Kind is what an entry or a category is: money out or in.
type Kind string

const (
	Expense Kind = "expense"
	Income  Kind = "income"
)

// Category groups a space's entries of one kind. Archived, it leaves the choices but keeps its entries; the Other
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
// the space's currency (Amount × Rate, Rate "" in the space's currency).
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
	// A shared space's expense: who paid ("" the pot) and the rule it was shared by ("" the weights).
	MemberID string `json:"memberId,omitempty"`
	RuleID   string `json:"ruleId,omitempty"`
	// Receipts are the photos of its receipt, in order.
	Receipts []Receipt `json:"receipts,omitempty"`
	// Key is what a new entry was sent with, "" for none: see EntryKeys.
	Key       string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// EntryFilter picks entries; zero fields pick all. Month is YYYY-MM; Query is matched in the notes' keys, and in what was
// read on the receipts with InReceipts;
// RecurringID is the template that made them; Before is the date and id of the last entry of the page before.
type EntryFilter struct {
	Month       string
	CategoryID  string
	Kind        Kind
	Query       string
	InReceipts  bool
	RecurringID string
	Before      *Cursor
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

// CategoryMonth is what a month's (YYYY-MM) entries of a category add up to.
type CategoryMonth struct {
	Month      string
	Kind       Kind
	CategoryID string
	Amount     int64
}

// CategoryRepository keeps each space's categories. Every method takes the space: another's is ErrNotFound.
type CategoryRepository interface {
	CategoryRuleRepository
	ListCategories(ctx context.Context, space string) ([]Category, error)
	// SeedCategories adds those of cs of a kind the space has none of yet.
	SeedCategories(ctx context.Context, space string, cs []Category) error
	GetCategory(ctx context.Context, space, id string) (Category, error)
	// CreateCategory adds c last of its kind and returns it; ErrConflict for a name the kind has.
	CreateCategory(ctx context.Context, space string, c Category) (Category, error)
	// UpdateCategory saves c's name, icon, colour and archived; ErrConflict for a name the kind has.
	UpdateCategory(ctx context.Context, space string, c Category) error
	// OrderCategories sets the positions of the categories ids, in that order.
	OrderCategories(ctx context.Context, space string, ids []string) error
}

// EntryKeys are the keys entries were sent with, each used once in its space.
type EntryKeys interface {
	// EntryOfKey is the id of the entry added with key, deleted since or not; ErrNotFound for none.
	EntryOfKey(ctx context.Context, space, key string) (string, error)
}

// EntryRepository keeps each space's entries. Every method takes the space, but the rates (the person's): another's
// is ErrNotFound.
type EntryRepository interface {
	EntryKeys
	GetEntry(ctx context.Context, space, id string) (Entry, error)
	// PutEntry adds e or replaces the space's entry of its id, and returns it as stored; ErrNotFound when the id is
	// another space's, ErrConflict when its key is used.
	PutEntry(ctx context.Context, space string, e Entry) (Entry, error)
	DeleteEntry(ctx context.Context, space, id string) error
	// ListEntries are the entries f picks, newest first, at most limit.
	ListEntries(ctx context.Context, space string, f EntryFilter, limit int) ([]Entry, error)
	// EntryTotals add up every entry f picks, Before aside.
	EntryTotals(ctx context.Context, space string, f EntryFilter) (Totals, error)
	// MonthTotals are the totals of the months from from to to (YYYY-MM, both included) that have entries.
	MonthTotals(ctx context.Context, space, from, to string) ([]MonthTotals, error)
	// CategoryTotals add up the month's entries of kind by category, the largest first.
	CategoryTotals(ctx context.Context, space, month string, kind Kind) ([]CategoryTotal, error)
	// CategoryMonths add up the expenses and incomes dated from from to to (YYYY-MM-DD, both included), by month and
	// category.
	CategoryMonths(ctx context.Context, space, from, to string) ([]CategoryMonth, error)
	// LastRate is the rate the owner last used from one currency to another; ErrNotFound for none.
	LastRate(ctx context.Context, owner, from, to string) (string, error)
	RememberRate(ctx context.Context, owner, from, to, rate string) error
	// KeptRates are the source's rates kept for the days from start to end, and the latest kept before start; oldest first.
	KeptRates(ctx context.Context, from, to, start, end string) ([]DayRate, error)
	KeepRates(ctx context.Context, from, to string, rates []DayRate) error
}

// DayRate is the rate from one currency to another that holds on Date: the one of the day Of, Date itself or the last
// day before that had one.
type DayRate struct {
	Date, Of, Rate string
	FetchedAt      time.Time
}

// RateSource is where a day's exchange rates come from.
type RateSource interface {
	// Rates are the rates of the days from start to end (one per day that has its own, Date left out), after the one that
	// holds on start; oldest first, none for a pair it doesn't know.
	Rates(ctx context.Context, from, to, start, end string) ([]DayRate, error)
}

// ErrUnknownCurrency is a currency code money doesn't know.
var ErrUnknownCurrency = Coded(ErrInvalid, "unknown_currency", "unknown currency")

// Budget is a monthly limit in the space's currency on a spending category, or on all spending for CategoryID "".
type Budget struct {
	CategoryID string `json:"categoryId"`
	MonthLimit int64  `json:"monthLimit"`
}

// BudgetRepository keeps each space's limits. Every method takes the space.
type BudgetRepository interface {
	ListBudgets(ctx context.Context, space string) ([]Budget, error)
	// SetBudget adds or replaces the limit of b's category; a MonthLimit of 0 removes it.
	SetBudget(ctx context.Context, space string, b Budget) error
}

// NoteKey is a note as compared, in searches and against imported rows: lowercased, its spaces collapsed.
func NoteKey(note string) string {
	return strings.Join(strings.Fields(strings.ToLower(note)), " ")
}

// accents are those of western Europe's languages, on small letters.
var accents = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ç", "c", "è", "e", "é", "e", "ê", "e",
	"ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n", "ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ù", "u", "ú", "u",
	"û", "u", "ü", "u", "ÿ", "y", "œ", "oe", "æ", "ae")

// ReceiptKey is what was read on a receipt, or looked for there, as compared: a NoteKey without accents, which the
// reader often misses.
func ReceiptKey(text string) string { return accents.Replace(NoteKey(text)) }
