// Command api serves the Lunestay HTTP API and applies database migrations.
//
//	api serve      start the HTTP server (default)
//	api migrate    apply every pending migration
//	api migrate --to N
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Centrine-O/lunestay/apps/backend/internal/auth"
	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
	dbx "github.com/Centrine-O/lunestay/apps/backend/internal/db"
	"github.com/Centrine-O/lunestay/apps/backend/internal/mail"
	"github.com/Centrine-O/lunestay/apps/backend/internal/server"
	"github.com/Centrine-O/lunestay/apps/backend/internal/storage"
)

// shutdownGrace is how long in-flight requests get to finish on SIGTERM.
const shutdownGrace = 15 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 && !isFlag(args[0]) {
		command, args = args[0], args[1:]
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := newLogger(cfg)

	switch command {
	case "serve":
		return serve(cfg, log)
	case "migrate":
		return migrate(cfg, log, args)
	default:
		return fmt.Errorf("unknown command %q (want serve or migrate)", command)
	}
}

func isFlag(s string) bool { return len(s) > 0 && s[0] == '-' }

func migrate(cfg config.Config, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	to := fs.Int64("to", 0, "migrate up to this version instead of the latest")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if *to > 0 {
		if err := dbx.MigrateTo(ctx, cfg.DatabaseURL, *to); err != nil {
			return fmt.Errorf("migrate to %d: %w", *to, err)
		}
		log.Info("migrations applied", slog.Int64("to_version", *to))
		return nil
	}
	if err := dbx.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	log.Info("migrations applied")
	return nil
}

func serve(cfg config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := dbx.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(redisOpts)
	defer func() { _ = rdb.Close() }()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("connect to redis: %w", err)
	}

	// Photo storage: the filesystem in development, an S3-compatible bucket
	// in production. Which one is settled here and nowhere else.
	store, err := newStorage(ctx, cfg)
	if err != nil {
		return err
	}

	// Google is optional: without credentials the routes 404 and the
	// frontend hides the button.
	var google auth.GoogleProvider
	if cfg.GoogleEnabled() {
		google, err = auth.NewGoogleProvider(ctx,
			cfg.GoogleClientID, cfg.GoogleClientSecret,
			cfg.AppBaseURL+"/api/v1/auth/google/callback")
		if err != nil {
			return fmt.Errorf("configure google sign-in: %w", err)
		}
		log.Info("google sign-in enabled")
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.New(server.Deps{
			Config:  cfg,
			DB:      pool,
			Redis:   rdb,
			Mailer:  mail.NewSMTP(cfg.SMTP, cfg.MailFrom),
			Log:     log,
			Now:     time.Now,
			Google:  google,
			Storage: store,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", cfg.HTTPAddr), slog.String("env", cfg.Env))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		log.Info("shutting down", slog.Duration("grace", shutdownGrace))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

// newLogger gives JSON in production, which log collectors parse, and
// human-readable text everywhere else.
func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if cfg.IsProd() {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

// newStorage builds the photo store the configuration asks for.
func newStorage(ctx context.Context, cfg config.Config) (storage.Storage, error) {
	switch cfg.Storage.Backend {
	case "s3":
		store, err := storage.NewS3(ctx, storage.S3Config{
			Endpoint:        cfg.Storage.Endpoint,
			Region:          cfg.Storage.Region,
			Bucket:          cfg.Storage.Bucket,
			AccessKeyID:     cfg.Storage.AccessKeyID,
			SecretAccessKey: cfg.Storage.SecretAccessKey,
		})
		if err != nil {
			return nil, fmt.Errorf("configure s3 storage: %w", err)
		}
		return store, nil
	default:
		store, err := storage.NewFilesystem(cfg.Storage.Path)
		if err != nil {
			return nil, fmt.Errorf("configure filesystem storage: %w", err)
		}
		return store, nil
	}
}
