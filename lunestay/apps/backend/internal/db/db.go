// Package db owns the Postgres connection pool and schema migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	assets "github.com/Centrine-O/lunestay/apps/backend/db"
)

const migrationsDir = "migrations"

// Connect opens a pgx pool and verifies the database is reachable.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Migrate applies every pending migration.
func Migrate(ctx context.Context, url string) error {
	return withGoose(ctx, url, func(db *sql.DB) error {
		return goose.UpContext(ctx, db, migrationsDir)
	})
}

// MigrateTo applies migrations up to and including version.
func MigrateTo(ctx context.Context, url string, version int64) error {
	return withGoose(ctx, url, func(db *sql.DB) error {
		return goose.UpToContext(ctx, db, migrationsDir, version)
	})
}

// MigrateDown rolls back down to toVersion. Use 0 to undo everything.
func MigrateDown(ctx context.Context, url string, toVersion int64) error {
	return withGoose(ctx, url, func(db *sql.DB) error {
		return goose.DownToContext(ctx, db, migrationsDir, toVersion)
	})
}

// LatestVersion is the highest migration version embedded in the binary.
func LatestVersion() (int64, error) {
	entries, err := assets.MigrationsFS.ReadDir(migrationsDir)
	if err != nil {
		return 0, fmt.Errorf("read migrations: %w", err)
	}
	var latest int64
	for _, e := range entries {
		v, err := goose.NumericComponent(e.Name())
		if err != nil {
			continue
		}
		if v > latest {
			latest = v
		}
	}
	if latest == 0 {
		return 0, fmt.Errorf("no migrations found in %s", migrationsDir)
	}
	return latest, nil
}

// withGoose runs fn against a database/sql handle configured for goose.
func withGoose(ctx context.Context, url string, fn func(*sql.DB) error) error {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()

	goose.SetBaseFS(assets.MigrationsFS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return fn(sqlDB)
}
