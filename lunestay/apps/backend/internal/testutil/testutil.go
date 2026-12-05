// Package testutil provides the shared test fixtures: a migrated Postgres
// database and a Redis client. It is imported only by tests.
package testutil

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	dbx "github.com/Centrine-O/lunestay/apps/backend/internal/db"
)

var (
	migrateOnce sync.Once
	migrateErr  error
)

// DatabaseURL returns TEST_DATABASE_URL, skipping the test when it is unset.
func DatabaseURL(t *testing.T) string {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping database test")
	}
	return url
}

// TargetVersion is the migration the test database runs at: the head of the
// chain. No migration needs an extension beyond uuid-ossp, so there is nothing
// left to probe for - see migration 003 on why the geometry column waits for
// phase 3.
func TargetVersion(t *testing.T, _ string) int64 {
	t.Helper()

	latest, err := dbx.LatestVersion()
	if err != nil {
		t.Fatalf("latest migration version: %v", err)
	}
	return latest
}

// DB returns a pool on a migrated, empty test database. Migrations run once
// per test process; every call truncates the data.
func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := DatabaseURL(t)
	ctx := context.Background()

	target := TargetVersion(t, url)
	migrateOnce.Do(func() {
		migrateErr = dbx.MigrateTo(ctx, url, target)
	})
	if migrateErr != nil {
		t.Fatalf("migrate test database: %v", migrateErr)
	}

	pool, err := dbx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(pool.Close)

	truncateAll(t, pool)
	return pool
}

// truncateAll empties every application table, leaving goose's bookkeeping and
// the reference data migrations seed. `amenities` is a fixed list created by
// migration 007, not something a test writes: truncating it would empty the
// list for every test that runs after the first, and migrations do not re-run
// within a process.
func truncateAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()

	rows, err := pool.Query(ctx, `
		SELECT quote_ident(tablename)
		FROM pg_tables
		WHERE schemaname = 'public'
		  AND tablename NOT IN ('goose_db_version', 'spatial_ref_sys', 'amenities')`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan table name: %v", err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("list tables: %v", err)
	}
	if len(tables) == 0 {
		return
	}

	_, err = pool.Exec(ctx,
		"TRUNCATE "+strings.Join(tables, ", ")+" RESTART IDENTITY CASCADE")
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

// Redis returns a client on an empty Redis. It uses TEST_REDIS_URL when set,
// and an in-process miniredis otherwise, so the suite runs without Docker.
func Redis(t *testing.T) *redis.Client {
	t.Helper()

	if url := strings.TrimSpace(os.Getenv("TEST_REDIS_URL")); url != "" {
		opts, err := redis.ParseURL(url)
		if err != nil {
			t.Fatalf("parse TEST_REDIS_URL: %v", err)
		}
		client := redis.NewClient(opts)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx).Err(); err != nil {
			t.Fatalf("ping test redis: %v", err)
		}
		if err := client.FlushDB(ctx).Err(); err != nil {
			t.Fatalf("flush test redis: %v", err)
		}
		t.Cleanup(func() { _ = client.Close() })
		return client
	}

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return client
}
