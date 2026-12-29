package domain

import (
	"context"
	"strings"
)

// CategoryRule sends entries whose note has Note in it, however it is written, to a category of its space. Not to
// mix with Rule, which shares an expense between members.
type CategoryRule struct {
	ID         string `json:"id"`
	Note       string `json:"note"`
	CategoryID string `json:"categoryId"`
	// Kind and Archived are its category's: an archived one takes no more entries, its rules wait.
	Kind     Kind `json:"-"`
	Archived bool `json:"-"`
}

// RuledCategory gives an entry of a kind with a note the category of the first of rs that fits, "" for none.
func RuledCategory(rs []CategoryRule) func(kind Kind, note string) string {
	keys := make([]string, len(rs))
	for i, r := range rs {
		keys[i] = NoteKey(r.Note)
	}
	return func(kind Kind, note string) string {
		note = NoteKey(note)
		for i, r := range rs {
			if r.Kind == kind && !r.Archived && strings.Contains(note, keys[i]) {
				return r.CategoryID
			}
		}
		return ""
	}
}

// CategoryMove is an entry to move from a category to another.
type CategoryMove struct {
	EntryID string `json:"entryId"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// CategoryRuleRepository keeps each space's category rules. Every method takes the space: another's is ErrNotFound.
type CategoryRuleRepository interface {
	// CategoryRules are the space's, in their order.
	CategoryRules(ctx context.Context, space string) ([]CategoryRule, error)
	// AddCategoryRule adds r last.
	AddCategoryRule(ctx context.Context, space string, r CategoryRule) error
	// OrderCategoryRules sets the positions of the rules ids, in that order.
	OrderCategoryRules(ctx context.Context, space string, ids []string) error
	DeleteCategoryRule(ctx context.Context, space, id string) error
	// EachNotedEntry calls fn with each of the space's expenses and incomes that has a note, newest first.
	EachNotedEntry(ctx context.Context, space string, fn func(Entry)) error
	// MoveEntries moves the space's entries still in the category they are moved from, all or none on an error, and
	// tells how many moved.
	MoveEntries(ctx context.Context, space string, moves []CategoryMove) (int, error)
}
