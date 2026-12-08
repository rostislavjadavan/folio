package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"kibinotes/internal/apikeys"
	"kibinotes/internal/auth"
	"kibinotes/internal/config"
	"kibinotes/internal/db"
	"kibinotes/internal/documents"
	"kibinotes/internal/server"
	"kibinotes/internal/workspaces"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	conn, err := db.Open(cfg.DatabasePath)
	if err != nil {
		slog.Error("open database", "path", cfg.DatabasePath, "error", err)
		os.Exit(1)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn); err != nil {
		slog.Error("migrate database", "error", err)
		os.Exit(1)
	}

	docRepo := documents.NewRepository(conn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Periodically purge trashed documents older than 30 days.
	go func() {
		runPurge := func() {
			n, err := docRepo.PurgeExpired(ctx)
			if err != nil {
				slog.Error("purge expired trash", "error", err)
				return
			}
			if n > 0 {
				slog.Info("purged expired trash documents", "count", n)
			}
		}
		runPurge()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runPurge()
			}
		}
	}()

	app := server.New(
		auth.NewService(conn),
		workspaces.NewRepository(conn),
		docRepo,
		apikeys.NewRepository(conn),
		server.Options{
			CookieSecure:  cfg.CookieSecure,
			DisableSignup: !cfg.AllowSignup,
		},
	)
	if err := app.Start(cfg.Address); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
