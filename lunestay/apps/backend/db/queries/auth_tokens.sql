-- name: CreateAuthToken :one
INSERT INTO auth_tokens (user_id, purpose, token_hash, expires_at)
VALUES (@user_id, @purpose, @token_hash, @expires_at)
RETURNING *;

-- name: ConsumeAuthToken :one
-- Claiming and checking happen in one statement, so two requests racing with
-- the same token cannot both succeed.
UPDATE auth_tokens
SET used_at = @now::timestamptz
WHERE token_hash = @token_hash
  AND purpose = @purpose
  AND used_at IS NULL
  AND expires_at > @now::timestamptz
RETURNING user_id;

-- name: InvalidateUserTokens :exec
UPDATE auth_tokens
SET used_at = @now::timestamptz
WHERE user_id = @user_id
  AND purpose = @purpose
  AND used_at IS NULL;
