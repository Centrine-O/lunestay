package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	dbx "github.com/Centrine-O/lunestay/apps/backend/internal/db"
	"github.com/Centrine-O/lunestay/apps/backend/internal/testutil"
)

// pgErrCode returns the SQLSTATE of err, or "" when err is not a Postgres error.
func pgErrCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func TestMigrateRoundTrip(t *testing.T) {
	ctx := context.Background()
	url := testutil.DatabaseURL(t)
	target := testutil.TargetVersion(t, url)

	if err := dbx.MigrateTo(ctx, url, target); err != nil {
		t.Fatalf("first up: %v", err)
	}

	// This test is about the schema, not the data, and an earlier package may
	// have left accounts behind. 002's Down refuses while Google-only accounts
	// exist, which is deliberate - see
	// TestMigrateDownRefusesToDeleteGoogleOnlyAccounts - so start from empty.
	if pool, err := dbx.Connect(ctx, url); err == nil {
		_, err = pool.Exec(ctx, `TRUNCATE users CASCADE`)
		pool.Close()
		if err != nil {
			t.Fatalf("truncate users: %v", err)
		}
	} else {
		t.Fatalf("connect: %v", err)
	}

	if err := dbx.MigrateDown(ctx, url, 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if err := dbx.MigrateTo(ctx, url, target); err != nil {
		t.Fatalf("second up: %v", err)
	}

	pool, err := dbx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	var reg *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('auth_tokens')::text`).Scan(&reg); err != nil {
		t.Fatalf("to_regclass: %v", err)
	}
	if reg == nil {
		t.Fatal("auth_tokens does not exist after migrating up")
	}
}

// The listings schema deliberately does not use PostGIS: a developer without
// Docker cannot install it, so a phase 2 that needed it could not be tested at
// all. Geometry arrives in phase 3, with the search that needs it.
func TestMigrateToHeadWithoutPostGIS(t *testing.T) {
	ctx := context.Background()
	url := testutil.DatabaseURL(t)

	head, err := dbx.LatestVersion()
	if err != nil {
		t.Fatalf("latest version: %v", err)
	}
	if err := dbx.MigrateTo(ctx, url, head); err != nil {
		t.Fatalf("migrate to head %d: %v", head, err)
	}
}

// insertHost adds a user to hang listings off, and returns their id.
func insertHost(t *testing.T, pool *pgxpool.Pool, email string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash, first_name, last_name, is_host)
		 VALUES ($1, 'hash', 'Ann', 'Mwangi', true) RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("insert host: %v", err)
	}
	return id
}

// A draft is a listing someone has started and not finished. The row has to
// exist from the first keystroke - that is what stops a host losing their work
// - so almost every column must accept NULL.
func TestDraftListingAcceptsEmptyColumns(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)
	hostID := insertHost(t, pool, "draft@x.com")

	var id int64
	var status string
	err := pool.QueryRow(ctx,
		`INSERT INTO listings (host_id) VALUES ($1) RETURNING id, status`, hostID).
		Scan(&id, &status)
	if err != nil {
		t.Fatalf("insert empty draft: %v", err)
	}
	if status != "draft" {
		t.Fatalf("want a new listing to be a draft, got %q", status)
	}
}

// The service checks completeness before publishing and names what is missing.
// This constraint is the floor under that check: no code path, in this phase or
// a later one, can publish something phase 3 would render broken.
func TestPublishedListingMustBeComplete(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)
	hostID := insertHost(t, pool, "publish@x.com")

	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO listings (host_id) VALUES ($1) RETURNING id`, hostID).Scan(&id); err != nil {
		t.Fatalf("insert draft: %v", err)
	}

	_, err := pool.Exec(ctx, `UPDATE listings SET status = 'published' WHERE id = $1`, id)
	if code := pgErrCode(err); code != "23514" {
		t.Fatalf("want check violation 23514 publishing an empty draft, got code %q err %v", code, err)
	}

	_, err = pool.Exec(ctx, `
		UPDATE listings SET
			title = 'Quiet garden cottage in Karen',
			description = 'A calm place to work and sleep.',
			property_type = 'house',
			room_type = 'entire_place',
			guest_capacity = 4,
			location_lat = -1.3382,
			location_lng = 36.7073,
			location_address = '12 Marula Lane',
			price_per_night_cents = 450000
		WHERE id = $1`, id)
	if err != nil {
		t.Fatalf("fill the draft: %v", err)
	}

	if _, err := pool.Exec(ctx,
		`UPDATE listings SET status = 'published' WHERE id = $1`, id); err != nil {
		t.Fatalf("publish a complete listing: %v", err)
	}
}

// Amenities are a fixed list, not host-entered: phase 3 filters on them, and
// free text cannot be filtered.
func TestAmenitiesAreSeeded(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)

	var total, uncategorised int
	if err := pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE category IS NULL OR btrim(category) = '')
		FROM amenities`).Scan(&total, &uncategorised); err != nil {
		t.Fatalf("count amenities: %v", err)
	}
	if total <= 10 {
		t.Fatalf("want more than 10 seeded amenities, got %d", total)
	}
	if uncategorised != 0 {
		t.Fatalf("want every amenity in a category, got %d without one", uncategorised)
	}
}

func TestUsersConstraints(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)

	const insert = `INSERT INTO users (email, password_hash, google_sub, first_name, last_name, role)
	                VALUES ($1, $2, $3, 'Ann', 'Mwangi', $4)`

	t.Run("credentials_required", func(t *testing.T) {
		_, err := pool.Exec(ctx, insert, "nocreds@x.com", nil, nil, "user")
		if err == nil {
			t.Fatal("expected an error inserting a user with no password and no google_sub")
		}
		if got := err.Error(); !strings.Contains(got, "users_credentials_check") {
			t.Fatalf("want users_credentials_check violation, got: %v", got)
		}
	})

	t.Run("email_unique_case_insensitively", func(t *testing.T) {
		if _, err := pool.Exec(ctx, insert, "a@x.com", "hash", nil, "user"); err != nil {
			t.Fatalf("first insert: %v", err)
		}
		_, err := pool.Exec(ctx, insert, "A@x.com", "hash", nil, "user")
		if code := pgErrCode(err); code != "23505" {
			t.Fatalf("want unique violation 23505 for A@x.com, got code %q err %v", code, err)
		}
	})

	t.Run("role_is_constrained", func(t *testing.T) {
		_, err := pool.Exec(ctx, insert, "root@x.com", "hash", nil, "root")
		if code := pgErrCode(err); code != "23514" {
			t.Fatalf("want check violation 23514 for role='root', got code %q err %v", code, err)
		}
	})

	t.Run("status_is_constrained", func(t *testing.T) {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (email, password_hash, first_name, last_name, status)
			 VALUES ('st@x.com', 'hash', 'Ann', 'Mwangi', 'deleted')`)
		if code := pgErrCode(err); code != "23514" {
			t.Fatalf("want check violation 23514 for status='deleted', got code %q err %v", code, err)
		}
	})
}

func TestAuthTokenHashUnique(t *testing.T) {
	ctx := context.Background()
	pool := testutil.DB(t)

	var userID int64
	err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, first_name, last_name)
		 VALUES ('tok@x.com', 'hash', 'Ann', 'Mwangi') RETURNING id`).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	const insertToken = `INSERT INTO auth_tokens (user_id, purpose, token_hash, expires_at)
	                     VALUES ($1, 'verify_email', $2, NOW() + INTERVAL '1 day')`
	hash := make([]byte, 32)
	for i := range hash {
		hash[i] = byte(i)
	}

	if _, err := pool.Exec(ctx, insertToken, userID, hash); err != nil {
		t.Fatalf("first token: %v", err)
	}
	_, err = pool.Exec(ctx, insertToken, userID, hash)
	if code := pgErrCode(err); code != "23505" {
		t.Fatalf("want unique violation 23505 for a repeated token_hash, got code %q err %v", code, err)
	}
}

// Rolling back 002 used to delete every Google-only account without a word,
// cascading to everything those people owned. A rollback is something an
// operator reaches for in a hurry during a bad deploy; it must not be the
// thing that destroys the accounts. It should refuse and say why, so the
// operator decides what happens to those rows.
func TestMigrateDownRefusesToDeleteGoogleOnlyAccounts(t *testing.T) {
	ctx := context.Background()
	url := testutil.DatabaseURL(t)
	target := testutil.TargetVersion(t, url)

	if err := dbx.MigrateTo(ctx, url, target); err != nil {
		t.Fatalf("up: %v", err)
	}

	pool, err := dbx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO users (email, first_name, last_name, google_sub, email_verified_at)
		VALUES ('google-only@example.com', 'Ann', 'Mwangi', 'google-sub-rollback', now())`)
	if err != nil {
		pool.Close()
		t.Fatalf("insert google-only user: %v", err)
	}
	pool.Close()

	downErr := dbx.MigrateDown(ctx, url, 1)

	// Whatever happened, the account must still be there.
	pool, err = dbx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	defer pool.Close()

	var survived bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE email = 'google-only@example.com')`,
	).Scan(&survived); err != nil {
		t.Fatalf("count users: %v", err)
	}

	if downErr == nil {
		t.Error("the rollback succeeded; it should have refused while Google-only accounts exist")
	}
	if !survived {
		t.Error("the rollback deleted a real account")
	}

	// Leave the schema rollable-back again for whatever runs next.
	if _, err := pool.Exec(ctx,
		`DELETE FROM users WHERE email = 'google-only@example.com'`); err != nil {
		t.Fatalf("clean up: %v", err)
	}
}
