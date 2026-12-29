package categories

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

const (
	// MaxRules is how many category rules a space has at most.
	MaxRules = 200
	// MaxRuleNote is the longest text a rule looks for, in characters.
	MaxRuleNote = 100
	// MaxMoves is how many past entries the rules list, and move, at a time.
	MaxMoves = 5000
)

var ErrRule = domain.Coded(domain.ErrInvalid, "invalid_category_rule",
	"a category rule needs a text of 1 to 100 characters and an active category; a space has 200 at most")

// Rules are the space's category rules, in the order they are tried.
func (s *Service) Rules(ctx context.Context, ac domain.Access) ([]domain.CategoryRule, error) {
	return s.repo.CategoryRules(ctx, ac.Space.ID)
}

// AddRule adds a rule last: entries whose note has note in it go to category.
func (s *Service) AddRule(ctx context.Context, ac domain.Access, note, category string) (domain.CategoryRule, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.CategoryRule{}, err
	}
	r := domain.CategoryRule{ID: ids.New(), Note: strings.TrimSpace(note), CategoryID: category}
	if r.Note == "" || utf8.RuneCountInString(r.Note) > MaxRuleNote {
		return domain.CategoryRule{}, ErrRule
	}
	c, err := s.repo.GetCategory(ctx, ac.Space.ID, category)
	if domain.IsKind(err, domain.ErrNotFound) || err == nil && c.Archived {
		return domain.CategoryRule{}, ErrRule
	}
	if err != nil {
		return domain.CategoryRule{}, err
	}
	rs, err := s.repo.CategoryRules(ctx, ac.Space.ID)
	if err != nil {
		return domain.CategoryRule{}, err
	}
	if len(rs) >= MaxRules {
		return domain.CategoryRule{}, ErrRule
	}
	return r, s.repo.AddCategoryRule(ctx, ac.Space.ID, r)
}

// OrderRules puts the space's rules in the order of order, which lists each of them once.
func (s *Service) OrderRules(ctx context.Context, ac domain.Access, order []string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	rs, err := s.repo.CategoryRules(ctx, ac.Space.ID)
	if err != nil {
		return err
	}
	have := make([]string, len(rs))
	for i, r := range rs {
		have[i] = r.ID
	}
	if !sameIDs(order, have) {
		return ErrOrder
	}
	return s.repo.OrderCategoryRules(ctx, ac.Space.ID, order)
}

func (s *Service) DeleteRule(ctx context.Context, ac domain.Access, id string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	return s.repo.DeleteCategoryRule(ctx, ac.Space.ID, id)
}

// PastEntry is an entry the rules would move, with what tells it apart.
type PastEntry struct {
	domain.CategoryMove
	Kind     domain.Kind `json:"kind"`
	Date     string      `json:"date"`
	Amount   int64       `json:"amount"`
	Currency string      `json:"currency"`
	Note     string      `json:"note"`
}

// Past is what the rules would move of the space's entries, nothing changed: those nobody gave a category (in Other)
// first, then the newest.
func (s *Service) Past(ctx context.Context, ac domain.Access) ([]PastEntry, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return nil, err
	}
	out, err := s.past(ctx, ac)
	// shortcut: 5000 at a time, moving them brings the next ones; page the list if someone leaves more than that unmoved.
	return out[:min(len(out), MaxMoves)], err
}

func (s *Service) past(ctx context.Context, ac domain.Access) ([]PastEntry, error) {
	rs, err := s.repo.CategoryRules(ctx, ac.Space.ID)
	if err != nil || len(rs) == 0 {
		return []PastEntry{}, err
	}
	cs, err := s.repo.ListCategories(ctx, ac.Space.ID)
	if err != nil {
		return nil, err
	}
	other := map[string]bool{}
	for _, c := range cs {
		other[c.ID] = c.Other
	}
	ruled := domain.RuledCategory(rs)
	first, rest := []PastEntry{}, []PastEntry{}
	err = s.repo.EachNotedEntry(ctx, ac.Space.ID, func(e domain.Entry) {
		to := ruled(e.Kind, e.Note)
		if to == "" || to == e.CategoryID {
			return
		}
		p := PastEntry{domain.CategoryMove{EntryID: e.ID, From: e.CategoryID, To: to}, e.Kind, e.Date, e.Amount, e.Currency, e.Note}
		if other[e.CategoryID] {
			first = append(first, p)
		} else {
			rest = append(rest, p)
		}
	})
	return append(first, rest...), err
}

// Move moves the entries the person picked from Past, those it would still answer as they were shown: an entry or a
// rule changed since is left alone. It tells how many moved.
func (s *Service) Move(ctx context.Context, ac domain.Access, moves []domain.CategoryMove) (int, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return 0, err
	}
	past, err := s.past(ctx, ac)
	if err != nil {
		return 0, err
	}
	still := make(map[domain.CategoryMove]bool, len(past))
	for _, p := range past {
		still[p.CategoryMove] = true
	}
	return s.repo.MoveEntries(ctx, ac.Space.ID, slices.DeleteFunc(moves, func(m domain.CategoryMove) bool { return !still[m] }))
}

// sameIDs is whether a lists each of b once, in any order.
func sameIDs(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}
