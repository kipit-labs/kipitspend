package groups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

const (
	// MaxLinkDays is how long a share link lasts at most.
	MaxLinkDays = 365
	// MaxLinks is how many live share links a group has at most.
	MaxLinks = 20
)

// ErrLink names the field in params.field.
var ErrLink = domain.Coded(domain.ErrInvalid, "invalid_link", "a share link lasts 1 to 365 days, 20 of them at most")

// LinkInput is how many days a new link lasts.
type LinkInput struct {
	Days int `json:"days"`
}

// NewLink is a link just made, with its token: the only time it is shown.
type NewLink struct {
	domain.ShareLink
	Token string `json:"token"`
}

// View is what a share link shows.
type View struct {
	Group      domain.Group        `json:"group"`
	Categories []domain.Category   `json:"categories"`
	Rules      []domain.Rule       `json:"rules"`
	Entries    []domain.GroupEntry `json:"entries"`
	Summary    Summary             `json:"summary"`
	ExpiresAt  time.Time           `json:"expiresAt"`
}

// CreateLink makes a link to the group for li.Days, with a token of 32 random bytes kept only as its SHA-256.
func (s *Service) CreateLink(ctx context.Context, ac domain.Access, li LinkInput) (NewLink, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return NewLink{}, err
	}
	if li.Days < 1 || li.Days > MaxLinkDays {
		return NewLink{}, linkErr("days")
	}
	live, err := s.Links(ctx, ac)
	if err != nil {
		return NewLink{}, err
	}
	if len(live) >= MaxLinks {
		return NewLink{}, linkErr("links")
	}
	now := s.clock.Now()
	l := NewLink{ShareLink: domain.ShareLink{ID: ids.New(), CreatedBy: user, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, li.Days)},
		Token: rand.Text() + rand.Text()} // at least 2 × 128 random bits
	return l, s.links.CreateLink(ctx, user, group, l.ShareLink, hash(l.Token))
}

// Links are the group's live links: its owners'.
func (s *Service) Links(ctx context.Context, ac domain.Access) ([]domain.ShareLink, error) {
	user, group, err := s.owner(ac)
	if err != nil {
		return nil, err
	}
	return s.links.Links(ctx, user, group, s.clock.Now())
}

func (s *Service) DeleteLink(ctx context.Context, ac domain.Access, id string) error {
	user, group, err := s.owner(ac)
	if err != nil {
		return err
	}
	return s.links.DeleteLink(ctx, user, group, id)
}

// Shared is the group of a live link's token, without anyone's account id, picture or avatar id nor the photos of receipts, all of it for month "" else the month's
// (MonthOf); ErrNotFound for any other token.
func (s *Service) Shared(ctx context.Context, token, month string) (View, error) {
	if month != "" && !isMonth(month) {
		return View{}, invalid("month")
	}
	sh, err := s.links.Shared(ctx, hash(token), s.clock.Now())
	if err != nil {
		return View{}, err
	}
	g := sh.Group
	g.Linked = false
	g.Members = slices.Clone(g.Members)
	for i := range g.Members {
		g.Members[i].UserID, g.Members[i].Picture, g.Members[i].AvatarID, g.Members[i].Role = "", "", "", ""
	}
	es := slices.Clone(sh.Entries)
	for i := range es {
		es[i].CreatedBy, es[i].RecurringID, es[i].Receipts = "", "", nil
	}
	sum := Summarize(g.Members, es)
	if month != "" {
		es, sum = MonthOf(g.Members, es, month)
	}
	return View{Group: g, Categories: sh.Categories, Rules: sh.Rules, Entries: es, Summary: sum, ExpiresAt: sh.ExpiresAt}, nil
}

func hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func linkErr(field string) error {
	err := *ErrLink
	err.Params = map[string]any{"field": field}
	return &err
}
