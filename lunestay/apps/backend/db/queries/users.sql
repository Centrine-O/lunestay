-- name: CreateUser :one
INSERT INTO users (email, password_hash, google_sub, first_name, last_name, avatar_url, email_verified_at)
VALUES (lower(trim(@email::text)), @password_hash, @google_sub, @first_name, @last_name, @avatar_url, @email_verified_at)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(trim(@email::text));

-- name: GetUserByGoogleSub :one
SELECT * FROM users WHERE google_sub = $1;

-- name: UpdateProfile :one
UPDATE users
SET first_name = @first_name,
    last_name  = @last_name,
    -- An empty string means "clear this", which the column stores as NULL.
    bio        = NULLIF(@bio::text, ''),
    phone      = NULLIF(@phone::text, ''),
    -- A changed phone number is unverified again until it is re-proven.
    phone_verified_at = CASE
        WHEN NULLIF(@phone::text, '') IS DISTINCT FROM phone THEN NULL
        ELSE phone_verified_at
    END
WHERE id = @id
RETURNING *;

-- name: SetEmailVerified :exec
UPDATE users SET email_verified_at = @verified_at::timestamptz WHERE id = @id;

-- name: SetPasswordHash :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: LinkGoogle :exec
UPDATE users
SET google_sub = @google_sub,
    avatar_url = COALESCE(avatar_url, @avatar_url)
WHERE id = @id;

-- name: ClearPasswordAndLinkGoogle :exec
-- Used when Google proves ownership of an address that an unverified local
-- account claimed first: the unproven password is removed.
UPDATE users
SET google_sub        = @google_sub,
    password_hash     = NULL,
    email_verified_at = @verified_at::timestamptz,
    avatar_url        = COALESCE(avatar_url, @avatar_url)
WHERE id = @id;

-- name: SetHost :exec
UPDATE users SET is_host = true WHERE id = @id;

-- name: SetStatus :exec
UPDATE users SET status = @status WHERE id = @id;

-- name: SetRole :exec
UPDATE users SET role = @role WHERE id = @id;
