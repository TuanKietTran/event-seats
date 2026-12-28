package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TuanKietTran/event-seats/api/internal/adminauth"
	"github.com/TuanKietTran/event-seats/api/internal/config"
	"github.com/TuanKietTran/event-seats/api/internal/db/migrations"
	"github.com/TuanKietTran/event-seats/api/internal/httpapi"
	"github.com/TuanKietTran/event-seats/api/internal/mail"
	"github.com/TuanKietTran/event-seats/api/internal/queue"
	"github.com/TuanKietTran/event-seats/api/internal/registration"
	"github.com/TuanKietTran/event-seats/api/internal/seed"
	"github.com/TuanKietTran/event-seats/api/internal/webui"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{})).
		With("service", "seats-api")
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Error("db ping", "error", err)
		os.Exit(1)
	}

	if err := migrations.Apply(ctx, cfg.DatabaseURL); err != nil {
		logger.Error("migrations", "error", err)
		os.Exit(1)
	}

	if len(os.Args) > 1 {
		if os.Args[1] != "seed" {
			logger.Error("unknown command", "command", os.Args[1], "usage", "seats [seed]")
			os.Exit(2)
		}
		if err := runSeed(ctx, pool, logger); err != nil {
			logger.Error("seed", "error", err)
			os.Exit(1)
		}
		return
	}

	if err := run(ctx, cfg, pool, logger); err != nil {
		logger.Error("server", "error", err)
		os.Exit(1)
	}
}

// runSeed loads the demo events and exits. It does not start the queue or the
// server, so no notification jobs are created for the demo people.
func runSeed(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	res, err := seed.Load(ctx, registration.NewStore(pool), time.Now())
	if err != nil {
		return err
	}
	logger.Info("seed done", "created", len(res.Created), "already there", len(res.Skipped))
	return nil
}

func run(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) error {
	store := registration.NewStore(pool)
	store.SetHoldTTL(cfg.HoldTTL)

	sender, err := mail.NewSender(cfg.SMTPURL, cfg.MailFrom)
	if err != nil {
		return err
	}
	if cfg.SMTPURL == "" {
		logger.Info("mail disabled")
	} else {
		logger.Info("mail enabled")
	}

	q, err := queue.NewQueue(ctx, pool, store.AllTenants(), sender, logger)
	if err != nil {
		return err
	}
	store.SetEnqueueFunc(q.InsertTx)

	if err := q.Start(ctx); err != nil {
		return err
	}

	go sweepHolds(ctx, store.AllTenants(), logger)
	if cfg.SeedDemo {
		// Beside the server, so a slow or failed seed never keeps it down.
		go func() {
			if err := runSeed(ctx, pool, logger); err != nil && ctx.Err() == nil {
				logger.Error("seed", "error", err)
			}
		}()
	}

	auth := adminHandlerFor(cfg, logger)
	router := httpapi.NewRouterWithOptions(pool, store, q.Started, webui.FS(), auth, httpapi.Options{
		Mail:          sender,
		PublicBaseURL: cfg.PublicBaseURL,
		CancelLinkTTL: cfg.CancelLinkTTL,
	})
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr)
		errCh <- server.ListenAndServe()
	}()

	var runErr error
	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			runErr = err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			runErr = err
		}
		if err := <-errCh; err != nil && err != http.ErrServerClosed && runErr == nil {
			runErr = err
		}
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := q.Stop(stopCtx); err != nil && runErr == nil {
		runErr = err
	}
	return runErr
}

// sweepHolds passes the seats of expired holds on to waiting people. Every
// replica may run it: the event row lock keeps them from handing out a seat
// twice.
func sweepHolds(ctx context.Context, store *registration.Store, logger *slog.Logger) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if n, err := store.SweepHolds(ctx); err != nil && ctx.Err() == nil {
				logger.Error("sweep holds", "error", err)
			} else if n > 0 {
				logger.Info("expired holds went to the waitlist", "promoted", n)
			}
		}
	}
}

// adminHandlerFor builds the admin session handler from config. When no
// password is configured admin access is disabled. Cookie security follows
// COOKIE_SECURE: auto derives it per request from TLS and X-Forwarded-Proto.
func adminHandlerFor(cfg config.Config, logger *slog.Logger) *adminauth.Auth {
	if !cfg.AdminEnabled() {
		logger.Info("admin disabled", "reason", "no password configured")
		return nil
	}
	return adminauth.New(cfg.AdminPassword, cfg.CookieSecure)
}
