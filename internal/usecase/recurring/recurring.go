// Package recurring holds the templates that make entries on their own: every N days, weeks or months.
package recurring

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
	"github.com/kipit-labs/kipitspend/internal/usecase/entries"
	"github.com/kipit-labs/kipitspend/internal/usecase/groups"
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
	groups  *groups.Service
	clock   domain.Clock
}

func NewService(repo domain.RecurringRepository, es *entries.Service, gs *groups.Service, clock domain.Clock) *Service {
	return &Service{repo: repo, entries: es, groups: gs, clock: clock}
}

// Input is a template as the person types it: an entry, its Date the first one, and its period. In a shared space it
// is an expense in the space's currency, with who pays ("" the pot), the members it is for (all for none) and the rule
// it is shared by ("" the weights), as its ledger's entries.
type Input struct {
	entries.Input
	Every    int         `json:"every"`
	Unit     domain.Unit `json:"unit"`
	MemberID string      `json:"memberId"`
	For      []string    `json:"for"`
	RuleID   string      `json:"ruleId"`
}

func (s *Service) List(ctx context.Context, ac domain.Access) ([]domain.Recurring, error) {
	return s.repo.ListRecurring(ctx, ac.Space.ID)
}

// Create adds a template to ac's space, its first entry on in.Date, its entries made by the person's today.
func (s *Service) Create(ctx context.Context, ac domain.Access, in Input) (domain.Recurring, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Recurring{}, err
	}
	return s.put(ctx, ac, domain.Recurring{ID: ids.New(), CreatedBy: ac.User.ID}, in)
}

// Replace changes the template of id; its next entry is on in.Date.
func (s *Service) Replace(ctx context.Context, ac domain.Access, id string, in Input) (domain.Recurring, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return domain.Recurring{}, err
	}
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
	daily := false
	if in.Rate == "" && in.Currency != ac.Space.Currency {
		q, err := s.entries.Rate(ctx, ac.User.ID, in.Currency, ac.Space.Currency, in.Date)
		// Without daily rates it needs one of its own: Check says so.
		if err == nil && q.Date != "" {
			in.Rate, daily = q.Rate, true
		} else if err != nil && !domain.IsKind(err, domain.ErrNotFound) && !domain.IsKind(err, domain.ErrInvalid) {
			return domain.Recurring{}, err
		}
	}
	e, err := s.entries.Check(ctx, ac, in.Input, func() string { return kept })
	if err != nil {
		return domain.Recurring{}, err
	}
	r.Kind, r.Amount, r.Currency, r.Rate, r.CategoryID, r.MethodID, r.Note = e.Kind, e.Amount, e.Currency, e.Rate, e.CategoryID,
		e.MethodID, e.Note
	if daily {
		r.Rate = ""
	}
	r.Every, r.Unit, r.NextDate = in.Every, in.Unit, e.Date
	r.AnchorDay = dayOf(e.Date)
	r.MemberID, r.For, r.RuleID = "", nil, ""
	if ac.Space.Kind != domain.Personal {
		switch {
		case e.Kind != domain.Expense:
			return domain.Recurring{}, invalid("kind")
		case e.Currency != ac.Space.Currency:
			return domain.Recurring{}, invalid("currency")
		}
		ge, err := s.groups.CheckTemplate(ctx, ac, groups.EntryInput{Kind: domain.Spent, Date: e.Date, Amount: e.Amount,
			CategoryID: e.CategoryID, Note: e.Note, MemberID: in.MemberID, For: in.For, RuleID: in.RuleID})
		if err != nil {
			return domain.Recurring{}, err
		}
		r.MemberID, r.For, r.RuleID = ge.MemberID, in.For, ge.RuleID
	}
	return r, s.repo.PutRecurring(ctx, ac.Space.ID, r)
}

// Pause stops the template of id, or starts it again: from its next date after today, without the ones missed.
func (s *Service) Pause(ctx context.Context, ac domain.Access, id string, paused bool) (domain.Recurring, error) {
	if err := ac.Can(domain.Editor); err != nil {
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
	if err := ac.Can(domain.Editor); err != nil {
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
	for i := range due {
		es, err := s.make(ctx, &due[i])
		made += len(es)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return made, errors.Join(errs...)
}

// RunOne makes the entries of r, a template of ac's space, due by its today, as Run does: r with its next date, and
// the entries made, also those before an error.
func (s *Service) RunOne(ctx context.Context, ac domain.Access, r domain.Recurring) (domain.Recurring, []domain.Entry, error) {
	if err := ac.Can(domain.Editor); err != nil {
		return r, nil, err
	}
	due, err := s.repo.DueRecurring(ctx, ac.Space.ID, r.NextDate)
	if err != nil {
		return r, nil, err
	}
	i := slices.IndexFunc(due, func(d domain.Due) bool { return d.ID == r.ID })
	if i < 0 {
		return r, nil, nil
	}
	made, err := s.make(ctx, &due[i])
	return due[i].Recurring, made, err
}

// make makes d's entries due by its today, and moves its next date.
func (s *Service) make(ctx context.Context, d *domain.Due) ([]domain.Entry, error) {
	today := s.today(d.TimeZone)
	convert, err := s.converter(ctx, *d, today)
	if err != nil {
		return nil, err
	}
	var made []domain.Entry
	for len(made) < MaxRun && d.NextDate <= today {
		home, rate, err := convert(d.NextDate)
		if err != nil {
			return made, err
		}
		shares, err := share(*d, home)
		if err != nil {
			return made, err
		}
		at := s.clock.Now()
		e := domain.Entry{ID: ids.New(), Kind: d.Kind, Date: d.NextDate, Amount: d.Amount, Currency: d.Currency, Rate: rate,
			HomeAmount: home, CategoryID: d.CategoryID, MethodID: d.MethodID, Note: d.Note, NoteKey: entries.NoteKey(d.Note), RecurringID: d.ID,
			MemberID: d.MemberID, RuleID: d.RuleID, CreatedAt: at, UpdatedAt: at}
		next := Next(d.NextDate, d.Every, d.Unit, d.AnchorDay)
		moved, err := s.repo.MakeRecurring(ctx, *d, e, shares, next)
		if err != nil || !moved { // another run moved it: that one goes on
			return made, err
		}
		d.NextDate = next
		made = append(made, e)
	}
	return made, nil
}

// converter gives, for a date d makes an entry on by today, its amount in the space's currency and the rate: d's own, or
// for one without the date's.
func (s *Service) converter(ctx context.Context, d domain.Due, today string) (func(date string) (home int64, rate string, err error), error) {
	if d.Currency == d.SpaceCurrency {
		return func(string) (int64, string, error) { return d.Amount, "", nil }, nil
	}
	var daily map[string]entries.Rate
	if d.Rate == "" {
		var dates []string
		for at := d.NextDate; len(dates) < MaxRun && at <= today; at = Next(at, d.Every, d.Unit, d.AnchorDay) {
			dates = append(dates, at)
		}
		var err error
		if daily, err = s.entries.Rates(ctx, d.CreatedBy, d.Currency, d.SpaceCurrency, dates); err != nil {
			return nil, err
		}
	}
	from, _ := money.Digits(d.Currency)
	to, _ := money.Digits(d.SpaceCurrency)
	return func(date string) (int64, string, error) {
		rate := cmp.Or(d.Rate, daily[date].Rate)
		home, err := money.Convert(d.Amount, from, to, rate)
		if err != nil || home < 1 || home > money.MaxAmount {
			return 0, "", errors.Join(errors.New("recurring "+d.ID+": no rate to the space's currency"), err)
		}
		return home, rate, nil
	}, nil
}

// share is what each member owes of d's entries of amount, in a shared space (none in a personal one): by its rule or
// the weights, as they are now, among the members it is for that are still there.
func share(d domain.Due, amount int64) ([]domain.Share, error) {
	if d.Members == nil {
		return nil, nil
	}
	ids := slices.DeleteFunc(slices.Clone(d.For), func(id string) bool {
		return !slices.ContainsFunc(d.Members, func(m domain.Member) bool { return m.ID == id })
	})
	shares, ok := groups.Shares(d.Members, amount, ids, d.MemberID, d.Rule)
	if !ok || len(d.For) > 0 && len(ids) == 0 {
		return nil, errors.New("recurring " + d.ID + ": nobody left to share it")
	}
	return shares, nil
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
