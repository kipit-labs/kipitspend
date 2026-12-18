package domain

import "context"

// EntryKey is what tells an entry the same as an imported row: date, kind, amount, and the note's key.
type EntryKey struct {
	Date    string
	Kind    Kind
	Amount  int64
	NoteKey string
}

// ImportRepository keeps what imports need. Every method takes the owner.
type ImportRepository interface {
	// EntryKeys are the keys of the owner's entries dated from from to to, both included.
	EntryKeys(ctx context.Context, owner, from, to string) ([]EntryKey, error)
	// EachNoteCategory calls fn with the kind, note key and category of each of the owner's entries with a note, oldest
	// first.
	EachNoteCategory(ctx context.Context, owner string, fn func(kind Kind, noteKey, categoryID string)) error
	// AddEntries adds es, all or none.
	AddEntries(ctx context.Context, owner string, es []Entry) error
	// EachEntry calls fn with every entry of the owner's, oldest first; an error from fn stops it.
	EachEntry(ctx context.Context, owner string, fn func(Entry) error) error
	// Mapping is the mapping saved for the header key, "" for none.
	Mapping(ctx context.Context, owner, headerKey string) (string, error)
	SetMapping(ctx context.Context, owner, headerKey, mapping string) error
}
