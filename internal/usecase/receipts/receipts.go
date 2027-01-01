// Package receipts holds the photos of the entries' receipts: who may see and change them, and the removal of the
// files no entry holds any more.
package receipts

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
)

const (
	// MaxPhotos is how many photos a person sends per window at most.
	MaxPhotos = 30
	window    = 10 * time.Minute
	// UploadTime is how long a photo may take to come: past unsentAfter its file goes, as no entry has it.
	UploadTime  = 10 * time.Minute
	unsentAfter = time.Hour
	// maxArticles is how many articles a photo has at most, maxName how many characters one's name, maxThousandths their
	// largest quantity and price.
	maxArticles    = 200
	maxName        = 200
	maxThousandths = 1_000_000_000_000
	// sweepEvery is how often the files no entry holds are removed, sweepBatch at a time.
	sweepEvery = time.Minute
	sweepBatch = 500
)

var (
	ErrTooMany  = domain.Coded(domain.ErrLimited, "too_many_photos", "30 photos per 10 minutes at most: try again later")
	ErrArticles = domain.Coded(domain.ErrInvalid, "invalid_articles", "a receipt has 200 articles at most, each with a name of 200 characters at most")
	ErrText     = domain.Coded(domain.ErrInvalid, "invalid_receipt_text", "a receipt's text is 20000 characters at most")
)

type Service struct {
	repo  domain.ReceiptRepository
	files domain.PictureStore
	clock domain.Clock

	// The photos each person sent since the window began, everyone's at once.
	mu    sync.Mutex
	since time.Time
	sent  map[string]int
}

func NewService(repo domain.ReceiptRepository, files domain.PictureStore, clock domain.Clock) *Service {
	return &Service{repo: repo, files: files, clock: clock}
}

// Add gives the entry of ac's space the photo r streams, after those it has. key, a ULID of the sender's or "", makes
// one sent again the one added the first time.
func (s *Service) Add(ctx context.Context, ac domain.Access, entry, key string, r io.Reader) (domain.Receipt, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Receipt{}, err
	}
	if key != "" && !ids.Valid(key) {
		return domain.Receipt{}, domain.ErrInvalid
	}
	has, err := s.repo.Receipts(ctx, ac.Space.ID, entry)
	if err != nil {
		return domain.Receipt{}, err
	}
	// Told before the photo is read: AddReceipt says it again, for two sent at once.
	if i := slices.IndexFunc(has, func(h domain.Receipt) bool { return key != "" && h.Key == key }); i >= 0 {
		return has[i], nil
	}
	if len(has) >= domain.MaxReceipts {
		return domain.Receipt{}, domain.ErrReceiptsFull
	}
	if !s.take(ac.User.ID) {
		return domain.Receipt{}, ErrTooMany
	}
	// Noted as no entry's before it is written: whatever happens until AddReceipt, the file goes.
	rec := domain.Receipt{ID: ids.New(), Key: key}
	if err := s.repo.AddLooseReceipt(ctx, rec.ID, s.clock.Now().Add(unsentAfter)); err != nil {
		return domain.Receipt{}, err
	}
	if rec.Picture, err = s.files.Save(ctx, rec.ID, r); err != nil {
		return domain.Receipt{}, err
	}
	return s.repo.AddReceipt(ctx, ac.Space.ID, entry, rec)
}

// take counts a photo of user's; false past MaxPhotos.
func (s *Service) take(user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := s.clock.Now(); now.Sub(s.since) >= window {
		s.since, s.sent = now, map[string]int{}
	}
	s.sent[user]++
	return s.sent[user] <= MaxPhotos
}

// Open is the photo of id of the entry of ac's space and its file, for any member; ErrNotFound when the entry hasn't it.
func (s *Service) Open(ctx context.Context, ac domain.Access, entry, id string) (domain.Receipt, io.ReadSeekCloser, error) {
	has, err := s.repo.Receipts(ctx, ac.Space.ID, entry)
	if err != nil {
		return domain.Receipt{}, nil, err
	}
	i := slices.IndexFunc(has, func(h domain.Receipt) bool { return h.ID == id })
	if i < 0 {
		return domain.Receipt{}, nil, domain.ErrNotFound
	}
	f, err := s.files.Open(ctx, id)
	return has[i], f, err
}

// Text is what was read on the photo of id of the entry of ac's space, for any member.
func (s *Service) Text(ctx context.Context, ac domain.Access, entry, id string) (domain.ReceiptText, error) {
	return s.repo.ReceiptText(ctx, ac.Space.ID, entry, id)
}

// SetText keeps what was read on the entry's photo of id: ErrNotFound when it hasn't it any more.
func (s *Service) SetText(ctx context.Context, ac domain.Access, entry, id, text string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	if utf8.RuneCountInString(text) > domain.MaxReceiptText {
		return ErrText
	}
	return s.repo.SetReceiptText(ctx, ac.Space.ID, entry, id, text, domain.ReceiptKey(text))
}

// SetArticles keeps the articles of the entry's photo of id as a person corrected them: ErrNotFound before its text is kept.
func (s *Service) SetArticles(ctx context.Context, ac domain.Access, entry, id string, as []domain.Article) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	if len(as) > maxArticles {
		return ErrArticles
	}
	out := make([]domain.Article, len(as)) // never nil: none is what the person says
	for i, a := range as {
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" || utf8.RuneCountInString(a.Name) > maxName || !within(a.Quantity, maxThousandths) || !within(a.Price, maxThousandths) ||
			!within(max(a.Amount, -a.Amount), money.MaxAmount) {
			return ErrArticles
		}
		out[i] = a
	}
	return s.repo.SetArticles(ctx, ac.Space.ID, entry, id, out)
}

func within(n, most int64) bool { return n >= 0 && n <= most }

// Delete takes the entry's photo of id away, if it has it.
func (s *Service) Delete(ctx context.Context, ac domain.Access, entry, id string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	return s.repo.RemoveReceipt(ctx, ac.Space.ID, entry, id)
}

// Sweep removes the files no entry holds any more, or none came to hold. One that can't be is tried again the next
// time.
func (s *Service) Sweep(ctx context.Context) error {
	for {
		ids, err := s.repo.LooseReceipts(ctx, sweepBatch)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if err := s.files.Remove(ctx, id); err != nil {
				return err
			}
		}
		if err := s.repo.ForgetLooseReceipts(ctx, ids); err != nil {
			return err
		}
	}
}

// Run sweeps the files until ctx ends.
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			log.Warn("removing photos of receipts", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
