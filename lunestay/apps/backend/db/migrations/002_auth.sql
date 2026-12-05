-- +goose Up
-- Migration 002: Everything accounts need beyond the bare users table —
-- Google-only users, email verification, roles, suspension and auth tokens.

-- Google-only users have no password at all.
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

ALTER TABLE users
    ADD COLUMN email_verified_at TIMESTAMPTZ,
    ADD COLUMN phone_verified_at TIMESTAMPTZ,
    ADD COLUMN google_sub        TEXT,
    ADD COLUMN role              VARCHAR(20) NOT NULL DEFAULT 'user',
    ADD COLUMN status            VARCHAR(20) NOT NULL DEFAULT 'active';

ALTER TABLE users ADD CONSTRAINT users_google_sub_key UNIQUE (google_sub);

ALTER TABLE users ADD CONSTRAINT users_credentials_check
    CHECK (password_hash IS NOT NULL OR google_sub IS NOT NULL);

ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('user', 'admin'));

ALTER TABLE users ADD CONSTRAINT users_status_check
    CHECK (status IN ('active', 'suspended'));

-- Emails are compared case-insensitively everywhere, so the uniqueness
-- guarantee has to be case-insensitive too.
ALTER TABLE users DROP CONSTRAINT users_email_key;
DROP INDEX idx_users_email;
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

-- Single-use, expiring tokens for email verification and password reset.
-- Only the SHA-256 of the token is stored; the raw token lives in the email.
CREATE TABLE auth_tokens (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose     VARCHAR(20) NOT NULL,
    token_hash  BYTEA NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT auth_tokens_purpose_check
        CHECK (purpose IN ('verify_email', 'reset_password'))
);

CREATE INDEX idx_auth_tokens_user_id_purpose ON auth_tokens (user_id, purpose);

-- +goose Down
DROP TABLE IF EXISTS auth_tokens;

DROP INDEX IF EXISTS users_email_lower_idx;
CREATE INDEX idx_users_email ON users(email);
ALTER TABLE users ADD CONSTRAINT users_email_key UNIQUE (email);

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_status_check;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_credentials_check;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_google_sub_key;

ALTER TABLE users
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS role,
    DROP COLUMN IF EXISTS google_sub,
    DROP COLUMN IF EXISTS phone_verified_at,
    DROP COLUMN IF EXISTS email_verified_at;

-- password_hash can only go back to NOT NULL once the rows that rely on it
-- being nullable (Google-only users) are gone. Deleting them is not this
-- migration's call to make: a rollback is reached for in a hurry, and those
-- are real accounts with real data cascading off them. Refuse, and say what
-- the operator has to decide first.
-- +goose StatementBegin
DO $$
DECLARE
    google_only bigint;
BEGIN
    SELECT count(*) INTO google_only FROM users WHERE password_hash IS NULL;
    IF google_only > 0 THEN
        RAISE EXCEPTION
            'refusing to roll back: % account(s) sign in with Google and have no password. '
            'Rolling back would delete them and everything they own. '
            'Give them passwords or delete them deliberately, then run this again.',
            google_only;
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;
