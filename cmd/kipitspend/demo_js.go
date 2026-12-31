package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/kipit-labs/kipitidy/demo"
	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// The website's demo: this server built for the browser (make demo), its database in the tab's memory. It answers the
// requests web/src/demo hands it instead of listening. The page's own address and settings are in the environment.

func init() { serveDemo = runDemo }

func runDemo() error {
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
	demo.Serve(ctx, app.handler)
	return nil
}
