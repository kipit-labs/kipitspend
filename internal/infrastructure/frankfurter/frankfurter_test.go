package frankfurter

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

func TestRates(t *testing.T) {
	var asked []*http.Request
	status, body := http.StatusOK, `[{"date":"2026-12-24","base":"VND","quote":"EUR","rate":3.594e-05},
		{"date":"2026-12-25","base":"VND","quote":"EUR","rate":0.0000001},{"date":"2026-12-28","base":"VND","quote":"EUR","rate":1.5}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	ctx := context.Background()
	s := New(srv.URL+"/v2", slog.New(slog.DiscardHandler))
	got, err := s.Rates(ctx, "VND", "EUR", "2026-12-24", "2026-12-28")
	if want := []domain.DayRate{{Of: "2026-12-24", Rate: "0.000036"}, {Of: "2026-12-28", Rate: "1.5"}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	// The codes and dates, and nothing that tells who asks.
	r := asked[0]
	if r.URL.String() != "/v2/rates?base=VND&from=2026-12-24&quotes=EUR&to=2026-12-28" || r.UserAgent() != "kipitspend" || len(r.Header) != 2 {
		t.Errorf("sent %s %v", r.URL, r.Header)
	}
	for _, none := range []int{http.StatusNotFound, http.StatusUnprocessableEntity} {
		status = none
		if got, err := s.Rates(ctx, "BGN", "EUR", "2026-12-24", "2026-12-24"); err != nil || got != nil {
			t.Errorf("%d: %+v, %v", none, got, err)
		}
	}

	// The person gone isn't the source down; once it fails, it is left alone a while.
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Rates(gone, "VND", "EUR", "2026-12-24", "2026-12-24"); err == nil {
		t.Error("canceled")
	}
	status = http.StatusBadGateway
	n := len(asked)
	for range 2 {
		if _, err := s.Rates(ctx, "VND", "EUR", "2026-12-24", "2026-12-24"); err == nil {
			t.Error("a 502 taken")
		}
	}
	if len(asked) != n+1 {
		t.Errorf("asked %d times", len(asked)-n)
	}
	status = http.StatusOK
	for _, body = range []string{"<html>", `[{"date":"soon","rate":1}]`} {
		if _, err := New(srv.URL, slog.New(slog.DiscardHandler)).Rates(ctx, "VND", "EUR", "2026-12-24", "2026-12-24"); err == nil {
			t.Errorf("%s taken", body)
		}
	}
}
