// Package imports brings a bank's CSV in: rows the web app parsed and mapped, checked for duplicates and given a
// category, then stored all at once; and the export of every entry.
package imports

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/usecase/categories"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/methods"
)

const (
	// MaxRows is the most rows one call takes.
	MaxRows = 5000
	// MaxMapping is the longest mapping kept, and MaxHeaderKey the longest header key, in bytes.
	MaxMapping   = 8 << 10
	MaxHeaderKey = 2 << 10
)

var (
	ErrTooMany = domain.Coded(domain.ErrInvalid, "too_many_rows", "an import takes 5000 rows at most")
	ErrMapping = domain.Coded(domain.ErrInvalid, "invalid_mapping", "a mapping is 8 KiB at most, its header key 2 KiB")
)

// Row is a row of the file as the web app mapped it. Currency is "" for the home one; another has a Rate, "" for its
// date's.
type Row struct {
	Date       string      `json:"date"`
	Kind       domain.Kind `json:"kind"`
	Amount     int64       `json:"amount"`
	Currency   string      `json:"currency"`
	Rate       string      `json:"rate"`
	Note       string      `json:"note"`
	CategoryID string      `json:"categoryId"`
}

// Checked is what the server says of a row: whether an entry has it already, the category it guesses, and in another
// currency the rate it takes ("" for none known).
type Checked struct {
	Duplicate  bool   `json:"duplicate"`
	CategoryID string `json:"categoryId"`
	Rate       string `json:"rate,omitempty"`
}

type Service struct {
	repo       domain.ImportRepository
	entries    *entries.Service
	categories *categories.Service
	methods    *methods.Service
	clock      domain.Clock
}

func NewService(repo domain.ImportRepository, es *entries.Service, cs *categories.Service, ms *methods.Service,
	clock domain.Clock) *Service {
	return &Service{repo: repo, entries: es, categories: cs, methods: ms, clock: clock}
}

// Check tells, for each row, whether it is a duplicate and the category it goes to: by the space's category rules, else
// the one of the latest entry with the same note, else the kind's Other.
func (s *Service) Check(ctx context.Context, ac domain.Access, rows []Row) ([]Checked, error) {
	// An imported line has no payer nor shares: a personal space's only.
	if err := entries.Plain(ac); err != nil {
		return nil, err
	}
	if len(rows) > MaxRows {
		return nil, ErrTooMany
	}
	rows, err := s.withRates(ctx, ac, rows)
	if err != nil {
		return nil, err
	}
	dups, err := s.duplicates(ctx, ac.Space.ID, rows)
	if err != nil {
		return nil, err
	}
	cs, err := s.categories.List(ctx, ac)
	if err != nil {
		return nil, err
	}
	usable := map[string]bool{}
	other := map[domain.Kind]string{}
	for _, c := range cs {
		usable[c.ID] = !c.Archived
		if c.Other {
			other[c.Kind] = c.ID
		}
	}
	// Later entries overwrite earlier ones: the latest wins.
	guess := map[string]string{}
	err = s.repo.EachNoteCategory(ctx, ac.Space.ID, func(kind domain.Kind, noteKey, category string) {
		if usable[category] {
			guess[string(kind)+"\x00"+matchKey(noteKey)] = category
		}
	})
	if err != nil {
		return nil, err
	}
	rules, err := s.categories.Rules(ctx, ac)
	if err != nil {
		return nil, err
	}
	ruled := domain.RuledCategory(rules)
	out := make([]Checked, len(rows))
	for i, r := range rows {
		out[i] = Checked{Duplicate: dups[i], CategoryID: other[r.Kind], Rate: r.Rate}
		if c, ok := guess[string(r.Kind)+"\x00"+matchKey(r.Note)]; ok {
			out[i].CategoryID = c
		}
		if c := ruled(r.Kind, r.Note); c != "" {
			out[i].CategoryID = c
		}
	}
	return out, nil
}

// Import stores the rows that aren't duplicates, all or none, and keeps the mapping under headerKey ("" for none).
// A bad row refuses the whole call, its number (from 1) in params.row.
func (s *Service) Import(ctx context.Context, ac domain.Access, rows []Row, headerKey, mapping string) (imported, skipped int, err error) {
	if err := entries.Plain(ac); err != nil {
		return 0, 0, err
	}
	if len(rows) > MaxRows {
		return 0, 0, ErrTooMany
	}
	if len(mapping) > MaxMapping || len(headerKey) > MaxHeaderKey {
		return 0, 0, ErrMapping
	}
	if rows, err = s.withRates(ctx, ac, rows); err != nil {
		return 0, 0, err
	}
	dups, err := s.duplicates(ctx, ac.Space.ID, rows)
	if err != nil {
		return 0, 0, err
	}
	at := s.clock.Now()
	var add []domain.Entry
	for i, r := range rows {
		e, err := s.entries.Check(ctx, ac, entries.Input{Kind: r.Kind, Date: r.Date, Amount: r.Amount, Currency: r.Currency,
			Rate: r.Rate, CategoryID: r.CategoryID, Note: r.Note}, func() string { return "" })
		if err != nil {
			return 0, 0, atRow(err, i+1)
		}
		if dups[i] {
			continue
		}
		e.ID, e.CreatedAt, e.UpdatedAt = ids.New(), at, at
		add = append(add, e)
	}
	if err := s.repo.AddEntries(ctx, ac.Space.ID, add); err != nil {
		return 0, 0, err
	}
	if headerKey != "" {
		err = s.repo.SetMapping(ctx, ac.User.ID, headerKey, mapping)
	}
	return len(add), len(rows) - len(add), err
}

// withRates is rows with their currency said, the home one's too, and in another the rate to suggest where they have none
// and one is known.
func (s *Service) withRates(ctx context.Context, ac domain.Access, rows []Row) ([]Row, error) {
	rows = slices.Clone(rows)
	dates := map[string][]string{} // by currency
	for i := range rows {
		r := &rows[i]
		r.Currency = cmp.Or(r.Currency, ac.Space.Currency)
		if _, err := time.Parse(time.DateOnly, r.Date); err == nil && r.Rate == "" && r.Currency != ac.Space.Currency {
			dates[r.Currency] = append(dates[r.Currency], r.Date)
		}
	}
	for currency, days := range dates {
		rates, err := s.entries.Rates(ctx, ac.User.ID, currency, ac.Space.Currency, days)
		if domain.IsKind(err, domain.ErrInvalid) { // not a currency: the import names its row
			continue
		}
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if r := &rows[i]; r.Currency == currency && r.Rate == "" {
				r.Rate = rates[r.Date].Rate
			}
		}
	}
	return rows, nil
}

// duplicates tells which rows the space's entries have already, counted: two identical rows in the file against one
// entry are one duplicate and one new.
func (s *Service) duplicates(ctx context.Context, space string, rows []Row) ([]bool, error) {
	out := make([]bool, len(rows))
	from, to := "", ""
	for _, r := range rows {
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
			continue
		}
		if from == "" || r.Date < from {
			from = r.Date
		}
		to = max(to, r.Date)
	}
	if from == "" {
		return out, nil
	}
	keys, err := s.repo.EntryKeys(ctx, space, from, to)
	if err != nil {
		return nil, err
	}
	have := map[domain.EntryKey]int{}
	for _, k := range keys {
		k.NoteKey = matchKey(k.NoteKey)
		have[k]++
	}
	for i, r := range rows {
		k := domain.EntryKey{Date: r.Date, Kind: r.Kind, Amount: r.Amount, Currency: r.Currency, NoteKey: matchKey(r.Note)}
		if have[k] > 0 {
			have[k]--
			out[i] = true
		}
	}
	return out, nil
}

var digits = regexp.MustCompile(`[0-9]+`)

// matchKey is a note as imports compare it: its key with each run of digits as one mark, so a bank's card numbers
// and references don't tell the same shop apart.
func matchKey(note string) string {
	return digits.ReplaceAllString(entries.NoteKey(note), "#")
}

// atRow is err with the row it came from in its params.
func atRow(err error, row int) error {
	var ce *domain.Error
	if !errors.As(err, &ce) {
		return err
	}
	c := *ce
	c.Params = map[string]any{"row": row}
	for k, v := range ce.Params {
		c.Params[k] = v
	}
	return &c
}

// Mapping is the mapping kept for headerKey, ErrNotFound for none.
func (s *Service) Mapping(ctx context.Context, owner, headerKey string) (string, error) {
	m, err := s.repo.Mapping(ctx, owner, headerKey)
	if err == nil && m == "" {
		err = domain.ErrNotFound
	}
	return m, err
}

// Export calls fn with every entry of the space's, oldest first, and the names of their categories and of the
// person's payment methods ("" for none).
func (s *Service) Export(ctx context.Context, ac domain.Access, fn func(e domain.Entry, category, method string) error) error {
	cs, err := s.categories.List(ctx, ac)
	if err != nil {
		return err
	}
	ms, err := s.methods.List(ctx, ac.User.ID)
	if err != nil {
		return err
	}
	// Ids are ULIDs: a category's and a method's never meet.
	names := map[string]string{}
	for _, c := range cs {
		names[c.ID] = c.Name
	}
	for _, m := range ms {
		names[m.ID] = m.Name
	}
	return s.repo.EachEntry(ctx, ac.Space.ID, func(e domain.Entry) error { return fn(e, names[e.CategoryID], names[e.MethodID]) })
}
