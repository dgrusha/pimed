// Command pimed is the PiMed server. This file is the composition root: it
// loads configuration and wires adapters, use cases and handlers together.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	httpapi "pimed/internal/adapters/inbound/http"
	"pimed/internal/adapters/outbound/argon2id"
	"pimed/internal/adapters/outbound/setupcode"
	"pimed/internal/adapters/outbound/sqlite"
	"pimed/internal/adapters/outbound/token"
	"pimed/internal/app"
	"pimed/internal/platform/config"
	"pimed/internal/platform/logging"
	"pimed/internal/platform/server"
	"pimed/internal/platform/spa"
	"pimed/web"
)

const sessionCleanupInterval = time.Hour

// version is set at build time by release builds:
// go build -ldflags "-X main.version=v1.2.3" ./cmd/pimed
var version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println("pimed", version)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pimed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	log := logging.New(os.Stderr, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o750); err != nil {
		return fmt.Errorf("create database dir: %w", err)
	}

	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	users := sqlite.NewUserRepository(db)
	codes, err := openSetupCodes(ctx, users, cfg.SetupCodeFile, log)
	if err != nil {
		return err
	}

	svc, err := app.New(app.Deps{
		Users:      users,
		Sessions:   sqlite.NewSessionRepository(db),
		Hasher:     argon2id.New(argon2id.DefaultParams()),
		Tokens:     token.Generator{},
		Features:   sqlite.NewFeatureRepository(db),
		SetupCodes: codes,
		SessionTTL: cfg.SessionTTL,
	})
	if err != nil {
		return err
	}

	dist, err := web.Dist()
	if err != nil {
		return err
	}
	handler := httpapi.NewHandler(svc, httpapi.Options{
		Logger:         log,
		CookieSecure:   cfg.CookieSecure,
		SPA:            spa.Handler(dist),
		TrustedProxies: cfg.TrustedProxies,
	})

	// Background work must finish before the deferred db.Close runs.
	var wg sync.WaitGroup
	defer wg.Wait()
	defer stop()
	wg.Go(func() { cleanupSessions(ctx, svc, log) })

	log.Info("starting pimed", "version", version,
		"addr", cfg.Addr, "dataDir", cfg.DataDir, "dbPath", cfg.DBPath,
		"cookieSecure", cfg.CookieSecure, "sessionTTL", cfg.SessionTTL,
		"trustedProxies", cfg.TrustedProxies)
	if code := codes.Code(); code != "" {
		// Shown even with PIMED_LOG_LEVEL=error: the admin cannot be created without it.
		logging.New(os.Stderr, min(cfg.LogLevel, slog.LevelWarn)).
			Warn("setup code required to create the first admin", "code", code, "file", cfg.SetupCodeFile)
	}
	return server.Run(ctx, server.New(cfg.Addr, handler, log), log)
}

// openSetupCodes returns the first-run setup code store: while no user exists
// it loads (or creates) the code file, otherwise setup is closed and any
// leftover file is removed.
func openSetupCodes(ctx context.Context, users *sqlite.UserRepository, path string, log *slog.Logger) (*setupcode.Store, error) {
	n, err := users.Count(ctx)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		codes := setupcode.Closed(path, log)
		codes.Clear()
		return codes, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create setup code dir: %w", err)
	}
	return setupcode.Load(path, log)
}

// cleanupSessions prunes expired sessions periodically until ctx is done.
func cleanupSessions(ctx context.Context, svc *app.Service, log *slog.Logger) {
	ticker := time.NewTicker(sessionCleanupInterval)
	defer ticker.Stop()
	for {
		n, err := svc.PruneSessions(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.Warn("session cleanup failed", "err", err)
		case n > 0:
			log.Debug("expired sessions pruned", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
