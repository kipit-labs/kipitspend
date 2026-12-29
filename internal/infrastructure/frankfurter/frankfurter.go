// Package frankfurter reads the daily exchange rates of a Frankfurter API (https://frankfurter.dev): free, open source,
// no key, the central banks' published rates. It is told two currency codes and dates, nothing else.
package frankfurter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
)

const (
	timeout = 5 * time.Second
	// rest is how long it isn't asked again after it failed: a form open meanwhile doesn't wait for it.
	rest = time.Minute
	// maxBody is room for the days of a century.
	maxBody = 4 << 20
)

type Source struct {
	base string
	http *http.Client
	log  *slog.Logger
	// restUntil is the end of its rest, in Unix nanoseconds.
	restUntil atomic.Int64
}

var _ domain.RateSource = (*Source)(nil)

// New reads the API at base, its version included (https://api.frankfurter.dev/v2).
func New(base string, log *slog.Logger) *Source {
	return &Source{base: base, http: &http.Client{Timeout: timeout}, log: log}
}

func (s *Source) Rates(ctx context.Context, from, to, start, end string) ([]domain.DayRate, error) {
	if time.Now().UnixNano() < s.restUntil.Load() {
		return nil, fmt.Errorf("exchange rates: %w", domain.ErrUnavailable)
	}
	rs, err := s.fetch(ctx, url.Values{"base": {from}, "quotes": {to}, "from": {start}, "to": {end}})
	if err != nil && ctx.Err() == nil {
		s.restUntil.Store(time.Now().Add(rest).UnixNano())
		s.log.Warn("exchange rates", "err", err)
	}
	return rs, err
}

func (s *Source) fetch(ctx context.Context, q url.Values) ([]domain.DayRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/rates?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kipitspend")
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnprocessableEntity: // no rate then, or a currency it doesn't have
		return nil, nil
	default:
		return nil, fmt.Errorf("%s answered %s", s.base, res.Status)
	}
	var days []struct {
		Date string      `json:"date"`
		Rate json.Number `json:"rate"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&days); err != nil {
		return nil, err
	}
	var out []domain.DayRate
	for _, d := range days {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
			return nil, err
		}
		// One that rounds to nothing is none.
		if rate, err := money.RoundRate(d.Rate.String()); err == nil {
			out = append(out, domain.DayRate{Of: d.Date, Rate: rate})
		}
	}
	return out, nil
}
