package groups

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

type storedLink struct {
	domain.ShareLink
	hash []byte
}

func (w *world) CreateLink(_ context.Context, _, _ string, l domain.ShareLink, hash []byte) error {
	w.links = append(w.links, storedLink{l, hash})
	return w.err("CreateLink")
}
func (w *world) Links(_ context.Context, _, _ string, now time.Time) ([]domain.ShareLink, error) {
	var out []domain.ShareLink
	for _, l := range w.links {
		if l.ExpiresAt.After(now) {
			out = append(out, l.ShareLink)
		}
	}
	return out, w.err("Links")
}
func (w *world) DeleteLink(_ context.Context, _, _, id string) error {
	w.links = slices.DeleteFunc(w.links, func(l storedLink) bool { return l.ID == id })
	return nil
}
func (w *world) Shared(_ context.Context, hash []byte, now time.Time) (domain.Shared, error) {
	for _, l := range w.links {
		if bytes.Equal(l.hash, hash) && l.ExpiresAt.After(now) {
			return domain.Shared{Group: w.g, Rules: w.rules, Entries: w.es, ExpiresAt: l.ExpiresAt}, nil
		}
	}
	return domain.Shared{}, domain.ErrNotFound
}

// A link lasts 1 to 365 days; its token is long, random and kept only as a hash; it shows the group and its money
// without anyone's account id, until it expires or goes.
func TestShareLinks(t *testing.T) {
	s, w := newWorld()
	for _, days := range []int{0, -1, 366} {
		_, err := s.CreateLink(ctx, anaIn, LinkInput{Days: days})
		var ce *domain.Error
		if !errors.As(err, &ce) || ce.Code != "invalid_link" {
			t.Errorf("%d days: %v", days, err)
		}
	}
	l, err := s.CreateLink(ctx, anaIn, LinkInput{Days: 7})
	now := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	if err != nil || len(l.Token) < 43 || l.CreatedBy != "ana" || !l.ExpiresAt.Equal(now.AddDate(0, 0, 7)) {
		t.Fatalf("link %+v, %v", l, err)
	}
	if other, _ := s.CreateLink(ctx, anaIn, LinkInput{Days: 1}); other.Token == l.Token {
		t.Fatal("the same token twice")
	}
	if bytes.Contains(w.links[0].hash, []byte(l.Token)) || len(w.links[0].hash) != 32 {
		t.Fatalf("kept %x", w.links[0].hash)
	}

	if _, err := s.AddEntry(ctx, anaIn, EntryInput{Kind: domain.PutIn, Date: "2027-01-15", Amount: 500, MemberID: "m-ana"}); err != nil {
		t.Fatal(err)
	}
	w.es[0].RecurringID = "r"
	w.g.Members[0].Picture, w.g.Members[0].AvatarID = "p1", "sub-ana"
	v, err := s.Shared(ctx, l.Token, "")
	if err != nil || v.Group.Name != "Home" || len(v.Entries) != 1 || v.Summary.In != 500 || !v.ExpiresAt.Equal(l.ExpiresAt) {
		t.Fatalf("shared %+v, %v", v, err)
	}
	if v, err := s.Shared(ctx, l.Token, "2026-12"); err != nil || len(v.Entries) != 0 || v.Summary.In != 0 {
		t.Fatalf("december, before it: %+v, %v", v, err)
	}
	if _, err := s.Shared(ctx, l.Token, "2027-13"); err == nil {
		t.Fatal("a bad month read")
	}
	for _, m := range v.Group.Members {
		if m.UserID != "" || m.Picture != "" || m.AvatarID != "" {
			t.Fatalf("who someone is shows: %+v", m)
		}
	}
	if v.Entries[0].CreatedBy != "" || v.Entries[0].RecurringID != "" {
		t.Fatalf("who or what wrote it shows: %+v", v.Entries[0])
	}
	if w.g.Members[0].UserID == "" {
		t.Fatal("the stored group lost its ids")
	}
	for _, bad := range []string{"", "x", strings.Repeat("A", 43), l.Token + "A"} {
		if _, err := s.Shared(ctx, bad, ""); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("token %q: %v", bad, err)
		}
	}

	if ls, _ := s.Links(ctx, anaIn); len(ls) != 2 {
		t.Fatalf("links %+v", ls)
	}
	if err := s.DeleteLink(ctx, anaIn, l.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Shared(ctx, l.Token, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("revoked: %v", err)
	}
	for range MaxLinks - 1 {
		if _, err := s.CreateLink(ctx, anaIn, LinkInput{Days: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateLink(ctx, anaIn, LinkInput{Days: 1}); err == nil {
		t.Fatal("one link too many")
	}
	w.fail = "Links"
	if _, err := s.CreateLink(ctx, anaIn, LinkInput{Days: 1}); !errors.Is(err, errDisk) {
		t.Fatalf("links failing: %v", err)
	}
}
