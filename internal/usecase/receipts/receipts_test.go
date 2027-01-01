package receipts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/money"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

// fake keeps the photos of the one entry "lunch" of the space "ana", the notes of files no entry holds, and the
// files; "bad" is no picture.
type fake struct {
	clock    *clock
	lunch    []domain.Receipt
	text     string
	key      string
	articles []domain.Article
	loose    map[string]time.Time
	files    map[string]string
	err      error // the notes'
	filesErr error
}

func (f *fake) Receipts(_ context.Context, space, entry string) ([]domain.Receipt, error) {
	if space != "ana" || entry != "lunch" {
		return nil, domain.ErrNotFound
	}
	return f.lunch, nil
}

func (f *fake) AddReceipt(ctx context.Context, space, entry string, r domain.Receipt) (domain.Receipt, error) {
	if _, err := f.Receipts(ctx, space, entry); err != nil {
		return domain.Receipt{}, err
	}
	f.lunch = append(f.lunch, r)
	delete(f.loose, r.ID)
	return r, nil
}

func (f *fake) RemoveReceipt(ctx context.Context, space, entry, id string) error {
	_, err := f.Receipts(ctx, space, entry)
	f.lunch = slices.DeleteFunc(f.lunch, func(r domain.Receipt) bool { return r.ID == id })
	f.loose[id] = time.Time{}
	return err
}

func (f *fake) ReceiptText(ctx context.Context, space, entry, _ string) (domain.ReceiptText, error) {
	_, err := f.Receipts(ctx, space, entry)
	return domain.ReceiptText{Text: f.text, Articles: f.articles}, err
}

func (f *fake) SetReceiptText(ctx context.Context, space, entry, id, text, key string) error {
	if rs, err := f.Receipts(ctx, space, entry); err != nil || len(rs) == 0 || rs[0].ID != id {
		return domain.ErrNotFound
	}
	f.text, f.key = text, key
	return nil
}

func (f *fake) SetArticles(_ context.Context, _, _, _ string, as []domain.Article) error {
	f.articles = as
	return nil
}

func (f *fake) AddLooseReceipt(_ context.Context, id string, due time.Time) error {
	if f.err == nil {
		f.loose[id] = due
	}
	return f.err
}

func (f *fake) LooseReceipts(_ context.Context, limit int) (due []string, err error) {
	for _, id := range slices.Sorted(maps.Keys(f.loose)) {
		if len(due) < limit && !f.loose[id].After(f.clock.t) {
			due = append(due, id)
		}
	}
	return due, f.err
}

func (f *fake) ForgetLooseReceipts(_ context.Context, gone []string) error {
	for _, id := range gone {
		delete(f.loose, id)
	}
	return nil
}

func (f *fake) Save(_ context.Context, id string, r io.Reader) (domain.Picture, error) {
	b, err := io.ReadAll(r)
	if err != nil || string(b) == "bad" {
		return domain.Picture{}, domain.ErrInvalidPicture
	}
	f.files[id] = string(b)
	return domain.Picture{Type: "image/png", Width: 4, Height: 3}, nil
}

func (f *fake) Open(_ context.Context, id string) (io.ReadSeekCloser, error) {
	b, ok := f.files[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader(b), io.NopCloser(nil)}, nil
}

func (f *fake) Remove(_ context.Context, id string) error {
	if f.filesErr == nil {
		delete(f.files, id)
	}
	return f.filesErr
}

func newFake() (*Service, *fake) {
	f := &fake{clock: &clock{time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)}, loose: map[string]time.Time{}, files: map[string]string{}}
	return NewService(f, f, f.clock), f
}

func in(space string, role domain.Role) domain.Access {
	return domain.Access{Space: domain.Space{ID: space, Role: role}, User: domain.User{}}
}

func is(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, want %v", what, err, want)
	}
}

func TestAdd(t *testing.T) {
	s, f := newFake()
	r, err := s.Add(ctx, in("ana", domain.Editor), "lunch", "", strings.NewReader("png"))
	if err != nil || r.Width != 4 || !slices.Equal(f.lunch, []domain.Receipt{r}) || f.files[r.ID] != "png" || len(f.loose) != 0 {
		t.Fatalf("set %+v, %v: %+v", r, err, f)
	}
	got, file, err := s.Open(ctx, in("ana", domain.Viewer), "lunch", r.ID)
	is(t, "open", err, nil)
	if b, _ := io.ReadAll(file); got != r || string(b) != "png" {
		t.Errorf("open: %+v %q", got, b)
	}

	_, err = s.Add(ctx, in("ana", domain.Viewer), "lunch", "", strings.NewReader("png"))
	is(t, "a viewer's", err, domain.ErrRole)
	is(t, "a viewer takes it away", s.Delete(ctx, in("ana", domain.Viewer), "lunch", r.ID), domain.ErrRole)
	_, err = s.Add(ctx, in("bo", domain.Owner), "lunch", "", strings.NewReader("png"))
	is(t, "from another space", err, domain.ErrNotFound)
	_, _, err = s.Open(ctx, in("bo", domain.Owner), "lunch", r.ID)
	is(t, "opened from another space", err, domain.ErrNotFound)
	if len(f.files) != 1 {
		t.Errorf("files after refusals: %v", f.files)
	}
	_, err = s.Add(ctx, in("ana", domain.Editor), "lunch", "", strings.NewReader("bad"))
	is(t, "no picture", err, domain.ErrInvalidPicture)
	if !slices.Equal(f.lunch, []domain.Receipt{r}) {
		t.Errorf("with a refused photo: %+v", f.lunch)
	}
	for _, due := range f.loose {
		if due.Before(f.clock.t.Add(UploadTime)) {
			t.Errorf("a photo may be removed at %v, while it may still be coming", due)
		}
	}
	f.err = errors.New("full")
	_, err = s.Add(ctx, in("ana", domain.Editor), "lunch", "", strings.NewReader("png"))
	is(t, "no note, no file", err, f.err)

	is(t, "delete", s.Delete(ctx, in("ana", domain.Editor), "lunch", r.ID), nil)
	_, _, err = s.Open(ctx, in("ana", domain.Viewer), "lunch", r.ID)
	is(t, "open once taken away", err, domain.ErrNotFound)
}

// A photo sent again with its key is the one added, whose file alone is kept and which counts once; a sixth is refused
// before its file is read.
func TestAddOnce(t *testing.T) {
	s, f := newFake()
	add := func(key string) (domain.Receipt, error) {
		return s.Add(ctx, in("ana", domain.Editor), "lunch", key, strings.NewReader("png"))
	}
	key := ids.New()
	first, err := add(key)
	is(t, "first", err, nil)
	for range domain.MaxReceipts - 1 {
		_, err := add(ids.New())
		is(t, "another", err, nil)
	}
	again, err := add(key)
	if err != nil || again != first || len(f.files) != domain.MaxReceipts {
		t.Errorf("sent again: %+v, %v, %d files", again, err, len(f.files))
	}
	_, err = add(ids.New())
	is(t, "one too many", err, domain.ErrReceiptsFull)
	_, err = add("x")
	is(t, "no ULID", err, domain.ErrInvalid)
	if s.sent[""] != domain.MaxReceipts || len(f.files) != domain.MaxReceipts {
		t.Errorf("counted %d, files %d", s.sent[""], len(f.files))
	}
}

func TestText(t *testing.T) {
	s, f := newFake()
	f.lunch = []domain.Receipt{{ID: "r"}}
	editor := in("ana", domain.Editor)
	is(t, "set", s.SetText(ctx, editor, "lunch", "r", "CAFÉ\n Total  3,00"), nil)
	if got, err := s.Text(ctx, in("ana", domain.Viewer), "lunch", "r"); err != nil || got.Text != "CAFÉ\n Total  3,00" || f.key != "cafe total 3,00" {
		t.Errorf("text %+v, key %q, %v", got, f.key, err)
	}
	is(t, "a viewer's", s.SetText(ctx, in("ana", domain.Viewer), "lunch", "r", "x"), domain.ErrRole)
	is(t, "of another photo", s.SetText(ctx, editor, "lunch", "old", "x"), domain.ErrNotFound)
	is(t, "from another space", s.SetText(ctx, in("bo", domain.Owner), "lunch", "r", "x"), domain.ErrNotFound)
	is(t, "as long as it may be", s.SetText(ctx, editor, "lunch", "r", strings.Repeat("é", domain.MaxReceiptText)), nil)
	is(t, "longer", s.SetText(ctx, editor, "lunch", "r", strings.Repeat("é", domain.MaxReceiptText+1)), ErrText)
}

func TestSetArticles(t *testing.T) {
	s, f := newFake()
	set := func(role domain.Role, as ...domain.Article) error {
		return s.SetArticles(ctx, in("ana", role), "lunch", "r", as)
	}
	is(t, "a viewer's", set(domain.Viewer), domain.ErrRole)
	is(t, "none", set(domain.Editor), nil)
	if f.articles == nil {
		t.Error("none kept as not corrected")
	}
	is(t, "one and a discount", set(domain.Editor, domain.Article{Name: " Milk ", Quantity: 2000, Price: 655, Amount: 131}, domain.Article{Name: "Off", Amount: -50}), nil)
	if len(f.articles) != 2 || f.articles[0].Name != "Milk" {
		t.Errorf("kept %+v", f.articles)
	}
	for name, a := range map[string]domain.Article{"no name": {Name: " "}, "a long name": {Name: strings.Repeat("é", maxName+1)}, "a quantity below zero": {Name: "x", Quantity: -1},
		"a price below zero": {Name: "x", Price: -1}, "too much": {Name: "x", Amount: money.MaxAmount + 1}, "too much off": {Name: "x", Amount: -money.MaxAmount - 1},
		"the least integer": {Name: "x", Amount: math.MinInt64}} {
		is(t, name, set(domain.Editor, a), ErrArticles)
	}
	is(t, "too many", set(domain.Editor, make([]domain.Article, maxArticles+1)...), ErrArticles)
}

func TestLimit(t *testing.T) {
	s, f := newFake()
	set := func() error {
		f.lunch = nil // each another entry's
		_, err := s.Add(ctx, in("ana", domain.Editor), "lunch", "", strings.NewReader("png"))
		return err
	}
	for range MaxPhotos {
		is(t, "within the limit", set(), nil)
	}
	is(t, "one more", set(), ErrTooMany)
	f.clock.t = f.clock.t.Add(window)
	is(t, "later", set(), nil)
}

func TestSweep(t *testing.T) {
	s, f := newFake()
	f.files = map[string]string{"gone": "a", "coming": "b", "held": "c"}
	f.loose = map[string]time.Time{"gone": {}, "coming": f.clock.t.Add(time.Hour), "never came": {}}
	f.filesErr = errors.New("read-only")
	is(t, "a file that stays", s.Sweep(ctx), f.filesErr)
	if len(f.loose) != 3 {
		t.Error("forgot a file still there")
	}
	f.filesErr = nil
	// Run sweeps at once, then ends with its context.
	rctx, stop := context.WithCancel(ctx)
	stop()
	s.Run(rctx, slog.New(slog.DiscardHandler))
	if got := slices.Sorted(maps.Keys(f.files)); !slices.Equal(got, []string{"coming", "held"}) || len(f.loose) != 1 {
		t.Errorf("left %v, notes %v", got, f.loose)
	}
	f.err = errors.New("locked")
	is(t, "no notes", s.Sweep(ctx), f.err)
}
