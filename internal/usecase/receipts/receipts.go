// Package receipts holds the photos of the entries' receipts: who may see and change them, and the removal of the
// files no entry holds any more.
package receipts

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
)

const (
	// MaxPhotos is how many photos a person sends per window at most.
	MaxPhotos = 30
	window    = 10 * time.Minute
	// UploadTime is how long a photo may take to come: past unsentAfter its file goes, as no entry has it.
	UploadTime  = 10 * time.Minute
	unsentAfter = time.Hour
	// sweepEvery is how often the files no entry holds are removed, sweepBatch at a time.
	sweepEvery = time.Minute
	sweepBatch = 500
)

var (
	ErrTooMany = domain.Coded(domain.ErrLimited, "too_many_photos", "30 photos per 10 minutes at most: try again later")
	ErrText    = domain.Coded(domain.ErrInvalid, "invalid_receipt_text", "a receipt's text is 20000 characters at most")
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

// Set gives the entry of ac's space the photo r streams, in place of the one it has.
func (s *Service) Set(ctx context.Context, ac domain.Access, entry string, r io.Reader) (domain.Receipt, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Receipt{}, err
	}
	if _, err := s.repo.Receipt(ctx, ac.Space.ID, entry); err != nil {
		return domain.Receipt{}, err
	}
	if !s.take(ac.User.ID) {
		return domain.Receipt{}, ErrTooMany
	}
	// Noted as no entry's before it is written: whatever happens until SetReceipt, the file goes.
	rec := domain.Receipt{ID: ids.New()}
	if err := s.repo.AddLooseReceipt(ctx, rec.ID, s.clock.Now().Add(unsentAfter)); err != nil {
		return domain.Receipt{}, err
	}
	var err error
	if rec.Picture, err = s.files.Save(ctx, rec.ID, r); err != nil {
		return domain.Receipt{}, err
	}
	return rec, s.repo.SetReceipt(ctx, ac.Space.ID, entry, &rec)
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

// Open is the receipt of the entry of ac's space and its file, for any member; ErrNotFound without one.
func (s *Service) Open(ctx context.Context, ac domain.Access, entry string) (domain.Receipt, io.ReadSeekCloser, error) {
	r, err := s.repo.Receipt(ctx, ac.Space.ID, entry)
	if err == nil && r == nil {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.Receipt{}, nil, err
	}
	f, err := s.files.Open(ctx, r.ID)
	return *r, f, err
}

// Text is what was read on the receipt of the entry of ac's space, for any member; "" for nothing.
func (s *Service) Text(ctx context.Context, ac domain.Access, entry string) (string, error) {
	return s.repo.ReceiptText(ctx, ac.Space.ID, entry)
}

// SetText keeps what was read on the entry's receipt of id: ErrNotFound when it has another by now.
func (s *Service) SetText(ctx context.Context, ac domain.Access, entry, id, text string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	if utf8.RuneCountInString(text) > domain.MaxReceiptText {
		return ErrText
	}
	return s.repo.SetReceiptText(ctx, ac.Space.ID, entry, id, text, domain.ReceiptKey(text))
}

// Delete takes the entry's receipt away, if it has one.
func (s *Service) Delete(ctx context.Context, ac domain.Access, entry string) error {
	if err := ac.Can(domain.Editor); err != nil {
		return err
	}
	return s.repo.SetReceipt(ctx, ac.Space.ID, entry, nil)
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
