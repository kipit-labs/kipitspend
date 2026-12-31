package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"syscall/js"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// The website's demo: this server built for the browser (make demo), its database in the tab's memory. It answers the
// requests web/src/demo hands it instead of listening.

func init() { demo = serveDemo }

// serveDemo calls the page's kipitReady(handle) once it can answer; handle(method, url, headers, body) is a promise
// of {status, headers, body}. The page's own address and settings are in the environment.
func serveDemo() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx := context.Background()
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	app, err := wire(ctx, cfg, st, log)
	if err != nil {
		return err
	}
	// The browser keeps no cookie of an answer made by a page.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	handle := js.FuncOf(func(_ js.Value, args []js.Value) any {
		return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, settle []js.Value) any {
			go func() {
				res, err := answer(ctx, app.handler, jar, args)
				if err != nil {
					settle[1].Invoke(err.Error())
					return
				}
				settle[0].Invoke(res)
			}()
			return nil
		}))
	})
	js.Global().Call("kipitReady", handle)
	select {}
}

func answer(ctx context.Context, h http.Handler, jar http.CookieJar, args []js.Value) (js.Value, error) {
	u, err := url.Parse(args[1].String())
	if err != nil {
		return js.Value{}, err
	}
	body := make([]byte, args[3].Length())
	js.CopyBytesToGo(body, args[3])
	req := httptest.NewRequestWithContext(ctx, args[0].String(), u.String(), bytes.NewReader(body))
	for i := range args[2].Length() {
		req.Header.Add(args[2].Index(i).Index(0).String(), args[2].Index(i).Index(1).String())
	}
	req.Header.Set("Origin", u.Scheme+"://"+u.Host)
	for _, c := range jar.Cookies(u) {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	jar.SetCookies(u, res.Cookies())
	res.Header.Del("Set-Cookie")

	headers := []any{}
	for k, vs := range res.Header {
		for _, v := range vs {
			headers = append(headers, []any{k, v})
		}
	}
	out := js.Global().Get("Uint8Array").New(rec.Body.Len())
	js.CopyBytesToJS(out, rec.Body.Bytes())
	return js.ValueOf(map[string]any{"status": res.StatusCode, "headers": headers, "body": out}), nil
}
