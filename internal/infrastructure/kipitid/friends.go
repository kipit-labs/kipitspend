package kipitid

import (
	"context"
	"errors"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// Friends is kipitid's friends service, but for what kipitid can't know: a friendship or a block with an account not
// linked to it (kept from before kipitspend left kipitid and came back) is the app's alone. Removing one, blocking and
// unblocking go to Local, the app's own; linking the account later takes its blocks to kipitid.
type Friends struct {
	*client.Friends
	Local  *social.Service
	People client.People
}

// Profile is a name, a picture and how the two relate: a person shows nothing else here, friend or not. Saying so of
// everyone keeps a block, which hides the rest, from showing.
func (f Friends) Profile(ctx context.Context, viewerID, id string) (social.Profile, error) {
	p, err := f.Friends.Profile(ctx, viewerID, id)
	p.Visibility, p.CanView = social.VisibilityPrivate, false
	return p, err
}

func (f Friends) AddFriend(ctx context.Context, viewerID, otherID string) (social.Relation, error) {
	rel, err := f.Friends.AddFriend(ctx, viewerID, otherID)
	if errors.Is(err, social.ErrNotFound) {
		return "", domain.ErrFriendsNeedKipitid
	}
	return rel, err
}

func (f Friends) RemoveFriend(ctx context.Context, viewerID, otherID string) error {
	return f.write(ctx, viewerID, otherID, f.Friends.RemoveFriend, f.Local.RemoveFriend)
}

func (f Friends) Block(ctx context.Context, viewerID, otherID string) error {
	return f.write(ctx, viewerID, otherID, f.Friends.Block, f.Local.Block)
}

func (f Friends) Unblock(ctx context.Context, viewerID, otherID string) error {
	return f.write(ctx, viewerID, otherID, f.Friends.Unblock, f.Local.Unblock)
}

// write is local when kipitid doesn't know one of the two, else there.
func (f Friends) write(ctx context.Context, viewerID, otherID string, there, local func(ctx context.Context, viewerID, otherID string) error) error {
	for _, id := range []string{viewerID, otherID} {
		if _, err := f.People.Subject(ctx, id); errors.Is(err, social.ErrNotFound) {
			return local(ctx, viewerID, otherID)
		} else if err != nil {
			return err
		}
	}
	return there(ctx, viewerID, otherID)
}
