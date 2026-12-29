package entries

import (
	"context"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

var (
	// ErrOtherAccount is an entry typed by one account and sent by another, signed in since on the same device.
	ErrOtherAccount = domain.Coded(domain.ErrConflict, "other_account", "another account wrote this entry: sign in with it to send it")
	// ErrDeleted is an entry sent again after it was added, then deleted.
	ErrDeleted = domain.Coded(domain.ErrConflict, "entry_deleted", "this entry was added already, then deleted")
)

// Sent is what an entry the app may send twice (typed offline, or its answer lost) says of itself; empty otherwise.
type Sent struct {
	// Key is a ULID of the sender's: the space adds one entry for it, however often it is sent.
	Key string `json:"key"`
	// By is the id of the account that typed it.
	By string `json:"by"`
}

// Before is the id of the entry ac's space already added for the key, "" for none.
func (s Sent) Before(ctx context.Context, keys domain.EntryKeys, ac domain.Access) (string, error) {
	switch {
	case s.By != "" && s.By != ac.User.ID:
		return "", ErrOtherAccount
	case s.Key == "":
		return "", nil
	case !ids.Valid(s.Key):
		return "", invalid("key")
	}
	id, err := keys.EntryOfKey(ctx, ac.Space.ID, s.Key)
	if domain.IsKind(err, domain.ErrNotFound) {
		return "", nil
	}
	return id, err
}

// AddOnce is add, unless the entry was added before: it is then what get finds of its id, or ErrDeleted.
func AddOnce[E any](ctx context.Context, s Sent, keys domain.EntryKeys, ac domain.Access,
	get func(id string) (E, error), add func() (E, error)) (E, error) {
	var none E
	again := func() (E, bool, error) {
		id, err := s.Before(ctx, keys, ac)
		if id == "" || err != nil {
			return none, false, err
		}
		e, err := get(id)
		if domain.IsKind(err, domain.ErrNotFound) {
			err = ErrDeleted
		}
		return e, true, err
	}
	if e, sent, err := again(); sent || err != nil {
		return e, err
	}
	e, err := add()
	if domain.IsKind(err, domain.ErrConflict) { // sent twice at once: the other one got in first
		if e, sent, err := again(); sent {
			return e, err
		}
	}
	return e, err
}
