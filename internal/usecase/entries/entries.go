// Package entries holds each space's expenses and incomes, their totals, and the month's overview.
package entries

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
)

const (
	// MaxNote is the longest note, in characters.
	MaxNote = 200
	// PageSize is how many entries a page lists.
	PageSize = 100
)

var (
	// ErrInvalid names the field in params.field.
	ErrInvalid          = domain.Coded(domain.ErrInvalid, "invalid_entry", "an entry needs a kind, a date and a category, and a note of 200 characters at most")
	ErrAmount           = domain.Coded(domain.ErrInvalid, "invalid_amount", "an amount is a whole number of minor units from 1 to 10^13 - 1")
	ErrRate             = domain.Coded(domain.ErrInvalid, "invalid_rate", "another currency needs a rate above 0, 6 decimals at most")
	ErrKindMismatch     = domain.Coded(domain.ErrInvalid, "category_kind_mismatch", "the category is of the other kind")
	ErrCategoryArchived = domain.Coded(domain.ErrInvalid, "category_archived", "the category is archived")
	// ErrShared is an entry without who paid in a shared space: its entries are added in its ledger.
	ErrShared = domain.Coded(domain.ErrConflict, "shared_space_entry", "a shared space's entries say who paid: add them in its ledger")
)

type Service struct {
	entries    domain.EntryRepository
	categories domain.CategoryRepository
	budgets    domain.BudgetRepository
	methods    domain.PaymentMethodRepository
	clock      domain.Clock
	source     domain.RateSource // nil: no rates but the ones people type
}

func NewService(entries domain.EntryRepository, categories domain.CategoryRepository, budgets domain.BudgetRepository,
	methods domain.PaymentMethodRepository, clock domain.Clock) *Service {
	return &Service{entries: entries, categories: categories, budgets: budgets, methods: methods, clock: clock}
}

// Input is an entry as the person types it.
type Input struct {
	Kind       domain.Kind `json:"kind"`
	Date       string      `json:"date"`
	Amount     int64       `json:"amount"`
	Currency   string      `json:"currency"`
	Rate       string      `json:"rate"`
	CategoryID string      `json:"categoryId"`
	// MethodID is one of the person's payment methods, an archived one too, or "" for none.
	MethodID string `json:"methodId"`
	Note     string `json:"note"`
	// RecurringID is the template that made a deleted entry, for Put to put back; nothing else reads it.
	RecurringID string `json:"recurringId"`
	// Sent is a new entry's; Put ignores it.
	Sent
}

// Get is the entry of id in ac's space.
func (s *Service) Get(ctx context.Context, ac domain.Access, id string) (domain.Entry, error) {
	return s.entries.GetEntry(ctx, ac.Space.ID, id)
}

// Add adds a new entry to ac's space, once for its key.
func (s *Service) Add(ctx context.Context, ac domain.Access, in Input) (domain.Entry, error) {
	if err := Plain(ac); err != nil {
		return domain.Entry{}, err
	}
	return AddOnce(ctx, in.Sent, s.entries, ac,
		func(id string) (domain.Entry, error) { return s.entries.GetEntry(ctx, ac.Space.ID, id) },
		func() (domain.Entry, error) { return s.put(ctx, ac, ids.New(), in, false) })
}

// Put adds the entry of id or replaces it: Undo puts a deleted entry back with its id.
func (s *Service) Put(ctx context.Context, ac domain.Access, id string, in Input) (domain.Entry, error) {
	if !ids.Valid(id) {
		return domain.Entry{}, domain.ErrNotFound
	}
	return s.put(ctx, ac, id, in, true)
}

// Plain is ErrShared in a shared space: an entry there has who paid and shares, written by its ledger.
func Plain(ac domain.Access) error {
	if ac.Space.Kind != domain.Personal {
		return ErrShared
	}
	return nil
}

func (s *Service) put(ctx context.Context, ac domain.Access, id string, in Input, mayExist bool) (domain.Entry, error) {
	if err := Plain(ac); err != nil {
		return domain.Entry{}, err
	}
	if in.Rate == "" && in.Currency != ac.Space.Currency {
		var err error
		if in.Rate, err = s.missingRate(ctx, ac, id, in, mayExist); err != nil {
			return domain.Entry{}, err
		}
	}
	e, err := s.Check(ctx, ac, in, func() string {
		if old, err := s.entries.GetEntry(ctx, ac.Space.ID, id); mayExist && err == nil {
			return old.CategoryID
		}
		return ""
	})
	if err != nil {
		return domain.Entry{}, err
	}
	e.ID = id
	if mayExist {
		e.RecurringID = in.RecurringID
	} else {
		e.Key = in.Key
	}
	e.UpdatedAt = s.clock.Now()
	e.CreatedAt = e.UpdatedAt
	e, err = s.entries.PutEntry(ctx, ac.Space.ID, e)
	if err != nil {
		return domain.Entry{}, err
	}
	if e.Rate != "" {
		err = s.entries.RememberRate(ctx, ac.User.ID, e.Currency, ac.Space.Currency, e.Rate)
	}
	return e, err
}

// Check checks in as an entry of ac's space in one of its categories, and of the person's payment methods if any, its
// home amount worked out. An archived category passes only when kept, asked then, is the category of what is edited:
// it keeps it.
func (s *Service) Check(ctx context.Context, ac domain.Access, in Input, kept func() string) (domain.Entry, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Entry{}, err
	}
	e, err := Make(ac.Space.Currency, in)
	if err != nil {
		return domain.Entry{}, err
	}
	c, err := s.categories.GetCategory(ctx, ac.Space.ID, e.CategoryID)
	switch {
	case domain.IsKind(err, domain.ErrNotFound):
		return domain.Entry{}, invalid("categoryId")
	case err != nil:
		return domain.Entry{}, err
	case c.Kind != e.Kind:
		return domain.Entry{}, ErrKindMismatch
	case c.Archived && kept() != c.ID:
		return domain.Entry{}, ErrCategoryArchived
	}
	if e.MethodID != "" {
		_, err := s.methods.GetMethod(ctx, ac.User.ID, e.MethodID)
		if domain.IsKind(err, domain.ErrNotFound) {
			return domain.Entry{}, invalid("method")
		}
		if err != nil {
			return domain.Entry{}, err
		}
	}
	return e, nil
}

// Make is in as an entry of a space in currency, checked, its home amount worked out; its category isn't
// looked at.
func Make(currency string, in Input) (domain.Entry, error) {
	e := domain.Entry{Kind: in.Kind, Date: in.Date, Amount: in.Amount, Currency: in.Currency, CategoryID: in.CategoryID,
		MethodID: in.MethodID, Note: strings.TrimSpace(in.Note)}
	switch {
	case e.Kind != domain.Expense && e.Kind != domain.Income:
		return e, invalid("kind")
	case !validDate(e.Date):
		return e, invalid("date")
	case utf8.RuneCountInString(e.Note) > MaxNote:
		return e, invalid("note")
	case e.Amount < 1 || e.Amount > money.MaxAmount:
		return e, ErrAmount
	}
	from, ok := money.Digits(e.Currency)
	if !ok {
		return e, domain.ErrUnknownCurrency
	}
	e.NoteKey = NoteKey(e.Note)
	if e.Currency == currency {
		e.HomeAmount = e.Amount
		return e, nil
	}
	to, ok := money.Digits(currency)
	if !ok {
		return e, domain.ErrUnknownCurrency
	}
	home, err := money.Convert(e.Amount, from, to, in.Rate)
	if err != nil || home < 1 || home > money.MaxAmount {
		return e, ErrRate
	}
	e.Rate, e.HomeAmount = in.Rate, home
	return e, nil
}

func (s *Service) Delete(ctx context.Context, ac domain.Access, id string) error {
	if err := Plain(ac); err != nil {
		return err
	}
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	return s.entries.DeleteEntry(ctx, ac.Space.ID, id)
}

// Page is a page of entries with the totals of every entry the filter picks; Next is the cursor of the page after,
// "" for the last.
type Page struct {
	Entries []domain.Entry `json:"entries"`
	Totals  domain.Totals  `json:"totals"`
	Next    string         `json:"next,omitempty"`
}

// List is a page of the space's entries f picks, newest first; before is the Next of the page before.
func (s *Service) List(ctx context.Context, ac domain.Access, f domain.EntryFilter, before string) (Page, error) {
	if f.Month != "" && !validMonth(f.Month) {
		return Page{}, invalid("month")
	}
	if f.Kind != "" && f.Kind != domain.Expense && f.Kind != domain.Income {
		return Page{}, invalid("kind")
	}
	if before != "" {
		date, id, ok := strings.Cut(before, "_")
		if !ok || !validDate(date) || !ids.Valid(id) {
			return Page{}, invalid("before")
		}
		f.Before = &domain.Cursor{Date: date, ID: id}
	}
	f.Query = NoteKey(f.Query)
	list, err := s.entries.ListEntries(ctx, ac.Space.ID, f, PageSize+1)
	if err != nil {
		return Page{}, err
	}
	p := Page{Entries: list}
	if len(list) > PageSize {
		p.Entries = list[:PageSize]
		last := p.Entries[PageSize-1]
		p.Next = last.Date + "_" + last.ID
	}
	p.Totals, err = s.entries.EntryTotals(ctx, ac.Space.ID, f)
	return p, err
}

// NoteKey is a note as compared: lowercased, its spaces collapsed.
func NoteKey(note string) string { return domain.NoteKey(note) }

func invalid(field string) error {
	err := *ErrInvalid
	err.Params = map[string]any{"field": field}
	return &err
}

func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func validMonth(s string) bool {
	_, err := time.Parse("2006-01", s)
	return err == nil
}
