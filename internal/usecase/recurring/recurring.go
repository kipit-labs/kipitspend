// Package recurring holds the templates that make entries on their own: every N days, weeks or months.
package recurring

import (
	"context"
	"errors"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
)

const (
	// MaxEvery is the longest period: 1000 days, weeks or months.
	MaxEvery = 1000
	// MaxRun is how many entries one template makes in one run at most; the next run goes on.
	MaxRun = 400
)

// ErrInvalid names the field in params.field.
var ErrInvalid = domain.Coded(domain.ErrInvalid, "invalid_recurring", "a template repeats every 1 to 1000 days, weeks or months")

type Service struct {
	repo    domain.RecurringRepository
	entries *entries.Service
	clock   domain.Clock
}

func NewService(repo domain.RecurringRepository, es *entries.Service, clock domain.Clock) *Service {
	return &Service{repo: repo, entries: es, clock: clock}
}

// Input is a template as the person types it: an entry, its Date the first one, and its period.
type Input struct {
	entries.Input
	Every int         `json:"every"`
	Unit  domain.Unit `json:"unit"`
}

func (s *Service) List(ctx context.Context, ac domain.Access) ([]domain.Recurring, error) {
	return s.repo.ListRecurring(ctx, ac.Space.ID)
}

// Create adds a template to ac's space, its first entry on in.Date, its entries made by the person's today.
func (s *Service) Create(ctx context.Context, ac domain.Access, in Input) (domain.Recurring, error) {
	return s.put(ctx, ac, domain.Recurring{ID: ids.New(), CreatedBy: ac.User.ID}, in)
}

// Replace changes the template of id; its next entry is on in.Date.
func (s *Service) Replace(ctx context.Context, ac domain.Access, id string, in Input) (domain.Recurring, error) {
	old, err := s.repo.GetRecurring(ctx, ac.Space.ID, id)
	if err != nil {
		return domain.Recurring{}, err
	}
	return s.put(ctx, ac, old, in)
}

func (s *Service) put(ctx context.Context, ac domain.Access, r domain.Recurring, in Input) (domain.Recurring, error) {
	if in.Every < 1 || in.Every > MaxEvery {
		return domain.Recurring{}, invalid("every")
	}
	if in.Unit != domain.Day && in.Unit != domain.Week && in.Unit != domain.Month {
		return domain.Recurring{}, invalid("unit")
	}
	kept := r.CategoryID
	e, err := s.entries.Check(ctx, ac, in.Input, func() string { return kept })
	if err != nil {
		return domain.Recurring{}, err
	}
	r.Kind, r.Amount, r.Currency, r.Rate, r.CategoryID, r.MethodID, r.Note = e.Kind, e.Amount, e.Currency, e.Rate, e.CategoryID,
		e.MethodID, e.Note
	r.Every, r.Unit, r.NextDate = in.Every, in.Unit, e.Date
	r.AnchorDay = dayOf(e.Date)
	return r, s.repo.PutRecurring(ctx, ac.Space.ID, r)
}

// Pause stops the template of id, or starts it again: from its next date after today, without the ones missed.
func (s *Service) Pause(ctx context.Context, ac domain.Access, id string, paused bool) (domain.Recurring, error) {
	if err := entries.Writable(ac); err != nil {
		return domain.Recurring{}, err
	}
	r, err := s.repo.GetRecurring(ctx, ac.Space.ID, id)
	if err != nil || r.Paused == paused {
		return r, err
	}
	r.Paused = paused
	if !paused {
		today := s.today(ac.User.TimeZone)
		for r.NextDate <= today {
			r.NextDate = Next(r.NextDate, r.Every, r.Unit, r.AnchorDay)
		}
	}
	return r, s.repo.PutRecurring(ctx, ac.Space.ID, r)
}

func (s *Service) Delete(ctx context.Context, ac domain.Access, id string) error {
	if err := entries.Writable(ac); err != nil {
		return err
	}
	return s.repo.DeleteRecurring(ctx, ac.Space.ID, id)
}

// Run makes the entries due up to each template's today, of space or of every space for "", and tells how many. Each date
// is made once whatever runs at the same time; a template that can't make its entries (its currency without a rate
// in a space's currency changed since) is skipped, the others still run.
func (s *Service) Run(ctx context.Context, space string) (int, error) {
	// The latest today anyone can have: UTC+14.
	latest := s.clock.Now().Add(14 * time.Hour).Format(time.DateOnly)
	due, err := s.repo.DueRecurring(ctx, space, latest)
	if err != nil {
		return 0, err
	}
	made, errs := 0, []error{}
	for _, d := range due {
		n, err := s.make(ctx, d)
		made += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	return made, errors.Join(errs...)
}

// make makes d's entries due by its today.
func (s *Service) make(ctx context.Context, d domain.Due) (int, error) {
	today := s.today(d.TimeZone)
	home, rate := d.Amount, d.Rate
	if d.Currency == d.SpaceCurrency {
		rate = ""
	} else {
		from, ok1 := money.Digits(d.Currency)
		to, ok2 := money.Digits(d.SpaceCurrency)
		var err error
		if home, err = money.Convert(d.Amount, from, to, d.Rate); !ok1 || !ok2 || err != nil || home < 1 || home > money.MaxAmount {
			return 0, errors.Join(errors.New("recurring "+d.ID+": no rate to the space's currency"), err)
		}
	}
	made := 0
	for made < MaxRun && d.NextDate <= today {
		at := s.clock.Now()
		e := domain.Entry{ID: ids.New(), Kind: d.Kind, Date: d.NextDate, Amount: d.Amount, Currency: d.Currency, Rate: rate,
			HomeAmount: home, CategoryID: d.CategoryID, MethodID: d.MethodID, Note: d.Note, NoteKey: entries.NoteKey(d.Note), RecurringID: d.ID,
			CreatedAt: at, UpdatedAt: at}
		next := Next(d.NextDate, d.Every, d.Unit, d.AnchorDay)
		moved, err := s.repo.MakeRecurring(ctx, d, e, next)
		if err != nil || !moved { // another run moved it: that one goes on
			return made, err
		}
		d.NextDate = next
		made++
	}
	return made, nil
}

// today is the date now in zone, UTC for "" or a zone the system doesn't know.
func (s *Service) today(zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return s.clock.Now().In(loc).Format(time.DateOnly)
}

// Next is the date after date of a template every every units; a monthly one falls on anchor, or on the month's last
// day when it is shorter.
func Next(date string, every int, unit domain.Unit, anchor int) string {
	d, _ := time.Parse(time.DateOnly, date)
	switch unit {
	case domain.Day:
		d = d.AddDate(0, 0, every)
	case domain.Week:
		d = d.AddDate(0, 0, 7*every)
	default:
		first := time.Date(d.Year(), d.Month()+time.Month(every), 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1).Day()
		d = first.AddDate(0, 0, min(anchor, last)-1)
	}
	return d.Format(time.DateOnly)
}

func dayOf(date string) int {
	d, _ := time.Parse(time.DateOnly, date)
	return d.Day()
}

func invalid(field string) error {
	err := *ErrInvalid
	err.Params = map[string]any{"field": field}
	return &err
}
