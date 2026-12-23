package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitspend/internal/domain"
)

// A request the client gave up on is no server error: it isn't logged as one.
func TestFailCanceled(t *testing.T) {
	var buf bytes.Buffer
	a := &API{log: slog.New(slog.NewTextHandler(&buf, nil))}
	a.fail(httptest.NewRecorder(), fmt.Errorf("list channels: %w", context.Canceled))
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("canceled request logged as an error: %s", buf.String())
	}
	a.fail(httptest.NewRecorder(), fmt.Errorf("upload: %w", io.ErrUnexpectedEOF))
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("a body cut short logged as an error: %s", buf.String())
	}
	a.fail(httptest.NewRecorder(), errors.New("disk full"))
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Error("a real failure isn't logged")
	}
}

// kipitid down, or refusing a change, is no error of kipitspend's; the social rules' own errors keep their code.
func TestFailKipitid(t *testing.T) {
	var buf bytes.Buffer
	a := &API{log: slog.New(slog.NewTextHandler(&buf, nil))}
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: refused", client.ErrUnavailable), "503 kipitid_failed"},
		{&client.APIError{Status: http.StatusForbidden}, "503 kipitid_failed"},
		{social.ErrUnblockFirst, "400 unblock_first"},
	} {
		w := httptest.NewRecorder()
		a.fail(w, c.err)
		var body struct{ Code string }
		_ = json.NewDecoder(w.Body).Decode(&body)
		if got := fmt.Sprint(w.Code, " ", body.Code); got != c.want {
			t.Errorf("%v: %s, want %s", c.err, got, c.want)
		}
	}
	if strings.Contains(buf.String(), "level=ERROR") {
		t.Errorf("logged as an error: %s", buf.String())
	}
}

// Each kind of failure answers its status: a server too busy for it now, 503.
func TestStatus(t *testing.T) {
	for kind, want := range map[error]int{domain.ErrUnavailable: http.StatusServiceUnavailable, domain.ErrLimited: http.StatusTooManyRequests,
		domain.ErrNotFound: http.StatusNotFound, domain.ErrInvalid: http.StatusBadRequest} {
		if got := status(kind); got != want {
			t.Errorf("%v: %d, want %d", kind, got, want)
		}
	}
}
