package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/ids"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/pictures/s3test"
	"github.com/kipit-labs/kipitspend/internal/usecase/receipts"
)

// pngFile is a PNG of w × 3 with a text beside its picture: where it was taken.
func pngFile(t *testing.T, w int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, 3))); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	return s[:33] + "\x00\x00\x00\x10tEXtGPS\x0048.85N 2.29E\x00\x00\x00\x00" + s[33:]
}

// photos are the files of receipts on the disk, once those gone are swept.
func (a *testApp) photos(t *testing.T) (names []string) {
	t.Helper()
	if err := a.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	es, err := os.ReadDir(a.dataDir + "/receipts")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

type withReceipts struct {
	ID       string
	Receipts []domain.Receipt
}

// addPhoto sends a photo w wide to an entry's receipts.
func addPhoto(t *testing.T, c *client, path string, w int) (r domain.Receipt) {
	t.Helper()
	want(t, "photo", c.do("POST", path, pngFile(t, w), &r), http.StatusCreated)
	return r
}

// lunch adds an entry to c's personal space.
func lunch(t *testing.T, c *client) (map[string]any, withReceipts) {
	t.Helper()
	body := map[string]any{"kind": "expense", "date": "2026-12-03", "amount": 1250, "currency": "EUR", "note": "Lunch",
		"categoryId": byName(t, mustCategories(t, c), "expense", "Food")}
	var e withReceipts
	want(t, "lunch", c.do("POST", c.mine("/entries"), body, &e), http.StatusCreated)
	return body, e
}

// Ana's receipt, of two pages, is hers alone, without what its files said beside the pictures. Undo brings both back with
// their entry, in order; taken away, one's file goes.
func TestJourneyReceipts(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitspend.test", "Ana"), app.join(t, adm, "bo@kipitspend.test", "Bo")
	body, e := lunch(t, ana)
	entry := ana.mine("/entries/") + e.ID
	all := entry + "/receipts"

	r, second := addPhoto(t, ana, all, 4), addPhoto(t, ana, all, 5)
	if r.ID == "" || r.Picture != (domain.Picture{Type: "image/png", Width: 4, Height: 3}) || second.Width != 5 {
		t.Fatalf("receipts %+v, %+v", r, second)
	}
	file := all + "/" + r.ID
	both := []domain.Receipt{r, second}
	var page struct{ Entries []withReceipts }
	want(t, "list", ana.do("GET", ana.mine("/entries"), nil, &page), http.StatusOK)
	if len(page.Entries) != 1 || !slices.Equal(page.Entries[0].Receipts, both) {
		t.Errorf("listed %+v", page.Entries)
	}
	got := ana.do("GET", file, nil, nil)
	want(t, "its file", got, http.StatusOK)
	for k, v := range map[string]string{"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "ETag": `"` + r.ID + `"`,
		"Content-Security-Policy": "default-src 'none'; sandbox", "Cache-Control": "private, no-cache"} {
		if got.header.Get(k) != v {
			t.Errorf("%s: %q, want %q", k, got.header.Get(k), v)
		}
	}
	if _, err := png.Decode(bytes.NewReader(got.body)); err != nil || bytes.Contains(got.body, []byte("48.85N")) {
		t.Errorf("file %q: %v", got.body, err)
	}
	if b, err := os.ReadFile(app.dataDir + "/receipts/" + r.ID); err != nil || bytes.Contains(b, []byte("48.85N")) {
		t.Errorf("on the disk %q: %v", b, err)
	}
	for method, path := range map[string]string{"GET": file, "POST": all, "DELETE": file} {
		want(t, "bo's "+method, bo.do(method, path, pngFile(t, 4), nil), http.StatusNotFound, "not_found")
		want(t, "signed out "+method, app.client(t).do(method, path, nil, nil), http.StatusUnauthorized)
	}
	_, bos := lunch(t, bo)
	want(t, "ana's by an entry of bo's", bo.do("GET", bo.mine("/entries/")+bos.ID+"/receipts/"+r.ID, nil, nil), http.StatusNotFound, "not_found")

	want(t, "delete", ana.do("DELETE", entry, nil, nil), http.StatusNoContent)
	want(t, "deleted", ana.do("GET", file, nil, nil), http.StatusNotFound)
	var back withReceipts
	want(t, "undo", ana.do("PUT", entry, body, &back), http.StatusOK)
	if !slices.Equal(back.Receipts, both) || !slices.Equal(app.photos(t), []string{r.ID, second.ID}) {
		t.Errorf("back %+v, files %v", back.Receipts, app.photos(t))
	}
	want(t, "its file, back", ana.do("GET", file, nil, nil), http.StatusOK)

	want(t, "taken away", ana.do("DELETE", file, nil, nil), http.StatusNoContent)
	want(t, "gone", ana.do("GET", file, nil, nil), http.StatusNotFound)
	if got := app.photos(t); !slices.Equal(got, []string{second.ID}) {
		t.Errorf("files %v, want the second's alone", got)
	}
}

// Her phone lost the answer: the page it sends again with the same key isn't added twice. A sixth page is refused.
func TestJourneyReceiptPages(t *testing.T) {
	app := newTestApp(t)
	ana := app.setUp(t)
	_, e := lunch(t, ana)
	all := ana.mine("/entries/") + e.ID + "/receipts"
	key := "?key=" + ids.New()
	first := addPhoto(t, ana, all+key, 4)
	for w := range domain.MaxReceipts - 1 {
		addPhoto(t, ana, all, 5+w)
	}
	if again := addPhoto(t, ana, all+key, 4); again != first {
		t.Errorf("sent again %+v, want %+v", again, first)
	}
	want(t, "one too many", ana.do("POST", all, pngFile(t, 4), nil), http.StatusConflict, "receipts_full")
	want(t, "no key", ana.do("POST", all+"?key=x", pngFile(t, 4), nil), http.StatusBadRequest)
	if got := app.photos(t); len(got) != domain.MaxReceipts {
		t.Errorf("%d files", len(got))
	}
}

// What her device read on Ana's receipt is hers to read and search; AI agents don't find it, and it goes with the photo.
func TestJourneyReceiptText(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitspend.test", "Ana"), app.join(t, adm, "bo@kipitspend.test", "Bo")
	_, e := lunch(t, ana)
	all := ana.mine("/entries/") + e.ID + "/receipts"
	r, second := addPhoto(t, ana, all, 4), addPhoto(t, ana, all, 4)
	file := all + "/" + r.ID
	text := file + "/text"
	var got struct{ Text string }
	want(t, "none yet", ana.do("GET", text, nil, &got), http.StatusOK)
	body := map[string]string{"text": "GOMU\nCheesecake citron 15,80"}
	want(t, "text", ana.do("PUT", text, body, nil), http.StatusNoContent)
	want(t, "read back", ana.do("GET", text, nil, &got), http.StatusOK)
	if got.Text != body["text"] {
		t.Errorf("text %q", got.Text)
	}
	want(t, "bo reads it", bo.do("GET", text, nil, nil), http.StatusNotFound, "not_found")
	want(t, "bo writes it", bo.do("PUT", text, body, nil), http.StatusNotFound, "not_found")
	want(t, "no photo's", ana.do("PUT", all+"/old/text", body, nil), http.StatusNotFound, "not_found")
	want(t, "page 2", ana.do("PUT", all+"/"+second.ID+"/text", map[string]string{"text": "Espresso"}, nil), http.StatusNoContent)
	want(t, "too long", ana.do("PUT", text, map[string]string{"text": strings.Repeat("x", domain.MaxReceiptText+1)}, nil),
		http.StatusBadRequest, "invalid_receipt_text")

	found := func(who *client, q string) int {
		t.Helper()
		var page struct{ Entries []withReceipts }
		want(t, "search", who.do("GET", who.mine("/entries?q=")+q, nil, &page), http.StatusOK)
		return len(page.Entries)
	}
	if n := [...]int{found(ana, "CHEESECAKE"), found(ana, "espresso"), found(ana, "lunch"), found(ana, "tiramisu"), found(bo, "cheesecake")}; n != [...]int{1, 1, 1, 0, 0} {
		t.Errorf("found %v", n)
	}
	// She corrects what it says she bought.
	list := map[string]any{"articles": []domain.Article{{Name: "Cheesecake", Quantity: 2000, Price: 7900, Amount: 1580}}}
	want(t, "articles", ana.do("PUT", file+"/articles", list, nil), http.StatusNoContent)
	var with domain.ReceiptText
	want(t, "with its text", ana.do("GET", text, nil, &with), http.StatusOK)
	if with.Text != body["text"] || len(with.Articles) != 1 || with.Articles[0].Amount != 1580 {
		t.Errorf("text and articles %+v", with)
	}
	want(t, "bo writes them", bo.do("PUT", file+"/articles", list, nil), http.StatusNotFound, "not_found")
	want(t, "without a name", ana.do("PUT", file+"/articles", map[string]any{"articles": []domain.Article{{Amount: 1}}}, nil), http.StatusBadRequest, "invalid_articles")

	want(t, "taken away", ana.do("DELETE", file, nil, nil), http.StatusNoContent)
	if found(ana, "cheesecake") != 0 || found(ana, "espresso") != 1 {
		t.Error("found by the text of a photo taken away, or not by the other page's")
	}
}

// What isn't a photo is refused with its reason, a large one's too, and leaves no file; so is one too many.
func TestJourneyReceiptsRefused(t *testing.T) {
	app := newTestApp(t)
	ana := app.join(t, app.setUp(t), "ana@kipitspend.test", "Ana")
	_, e := lunch(t, ana)
	file, pic := ana.mine("/entries/")+e.ID+"/receipts", pngFile(t, 4)
	for name, c := range map[string]struct{ body, code string }{
		"SVG":             {`<svg xmlns="http://www.w3.org/2000/svg"/>`, "invalid_picture"},
		"nothing":         {"", "invalid_picture"},
		"5 MB of nothing": {strings.Repeat("x", 5<<20), "invalid_picture"},
		"too big":         {pic[:33] + "\x00\xa0\x00\x00tEXt" + strings.Repeat("x", domain.MaxPictureBytes), "picture_too_big"},
		"too wide":        {pngFile(t, domain.MaxPictureSide+1), "picture_too_large"},
	} {
		want(t, name, ana.do("POST", file, c.body, nil), http.StatusBadRequest, c.code)
	}
	if es, _ := os.ReadDir(app.dataDir + "/receipts"); len(es) != 0 {
		t.Errorf("%d files left", len(es))
	}
	for range receipts.MaxPhotos - 5 {
		r := addPhoto(t, ana, file, 4)
		want(t, "taken away", ana.do("DELETE", file+"/"+r.ID, nil, nil), http.StatusNoContent)
	}
	want(t, "one more", ana.do("POST", file, pic, nil), http.StatusTooManyRequests, "too_many_photos")
}

// In a shared space every member sees a receipt, an editor changes it; a share link doesn't show it. It goes with the
// space.
func TestJourneySharedReceipts(t *testing.T) {
	app := newTestApp(t)
	adm := app.setUp(t)
	ana, bo := app.join(t, adm, "ana@kipitspend.test", "Ana"), app.join(t, adm, "bo@kipitspend.test", "Bo")
	var me struct{ ID string }
	want(t, "bo", bo.do("GET", "/api/me", nil, &me), http.StatusOK)
	var g groupJSON
	want(t, "a flat", ana.do("POST", "/api/spaces", map[string]any{"name": "Home", "kind": "couple", "currency": "EUR",
		"members": []map[string]any{{"userId": me.ID, "role": "viewer"}}}, &g), http.StatusCreated)
	base := "/api/spaces/" + g.ID
	var e withReceipts
	want(t, "put in", ana.do("POST", base+"/ledger", map[string]any{"kind": "put_in", "date": "2027-01-15", "amount": 4000,
		"memberId": g.Members[0].ID}, &e), http.StatusCreated)
	all := base + "/entries/" + e.ID + "/receipts"
	r := addPhoto(t, ana, all, 4)
	file := all + "/" + r.ID
	want(t, "bo sees it", bo.do("GET", file, nil, nil), http.StatusOK)
	want(t, "bo reads its text", bo.do("GET", file+"/text", nil, nil), http.StatusOK)
	want(t, "bo writes its text", bo.do("PUT", file+"/text", map[string]string{"text": "x"}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "bo corrects its articles", bo.do("PUT", file+"/articles", map[string]any{"articles": nil}, nil), http.StatusForbidden, "forbidden_role")
	want(t, "bo adds one", bo.do("POST", all, pngFile(t, 4), nil), http.StatusForbidden, "forbidden_role")
	want(t, "bo takes it away", bo.do("DELETE", file, nil, nil), http.StatusForbidden, "forbidden_role")
	want(t, "the admin", adm.do("GET", file, nil, nil), http.StatusNotFound)
	want(t, "by ana's own space", ana.do("GET", ana.mine("/entries/")+e.ID+"/receipts/"+r.ID, nil, nil), http.StatusNotFound)

	var ledger struct{ Entries []withReceipts }
	want(t, "ledger", bo.do("GET", base+"/ledger", nil, &ledger), http.StatusOK)
	if len(ledger.Entries) != 1 || len(ledger.Entries[0].Receipts) != 1 {
		t.Errorf("ledger %+v", ledger.Entries)
	}
	var l struct{ Token string }
	want(t, "share", ana.do("POST", base+"/links", map[string]int{"days": 7}, &l), http.StatusCreated)
	if r := app.client(t).do("GET", "/api/shared/"+l.Token, nil, nil); r.status != http.StatusOK || strings.Contains(r.String(), `"receipts":`) {
		t.Errorf("the link shows %d %s", r.status, r)
	}
	want(t, "delete the flat", ana.do("DELETE", base, nil, nil), http.StatusNoContent)
	want(t, "gone with it", ana.do("GET", file, nil, nil), http.StatusNotFound)
}

// With a bucket, a photo goes there, its members see it through kipitspend, and it leaves the bucket once taken away.
// A bucket that is down fails the photo, not the entry; sent again once it is back, it goes through.
func TestJourneyReceiptsInS3(t *testing.T) {
	b := s3test.New(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "pics", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	})
	ana := app.setUp(t)
	_, e := lunch(t, ana)
	all := ana.mine("/entries/") + e.ID + "/receipts"
	b.Down(true)
	want(t, "to a bucket down", ana.do("POST", all, pngFile(t, 4), nil), http.StatusInternalServerError)
	var page struct{ Entries []withReceipts }
	want(t, "list", ana.do("GET", ana.mine("/entries"), nil, &page), http.StatusOK)
	if len(page.Entries) != 1 || len(page.Entries[0].Receipts) != 0 {
		t.Errorf("kept %+v", page.Entries)
	}
	b.Down(false)
	r := addPhoto(t, ana, all, 4)
	file := all + "/" + r.ID
	if got := b.Keys(); !slices.Equal(got, []string{"receipts/" + r.ID}) || len(app.photos(t)) != 0 {
		t.Errorf("bucket %v, on the disk %v", got, app.photos(t))
	}
	got := ana.do("GET", file, nil, nil)
	want(t, "its file", got, http.StatusOK)
	if _, err := png.Decode(bytes.NewReader(got.body)); err != nil || got.header.Get("Content-Type") != "image/png" {
		t.Errorf("file %q: %v", got.body, err)
	}
	want(t, "taken away", ana.do("DELETE", file, nil, nil), http.StatusNoContent)
	if _ = app.photos(t); len(b.Keys()) != 0 {
		t.Errorf("left in the bucket: %v", b.Keys())
	}
}
