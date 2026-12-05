-- name: CreateListing :one
-- A listing starts as an empty draft so the host's work is on the server from
-- the first keystroke, not held in a browser tab they might close.
INSERT INTO listings (host_id)
VALUES (@host_id)
RETURNING *;

-- name: GetListing :one
SELECT * FROM listings WHERE id = $1;

-- name: ListListingsForHost :many
SELECT * FROM listings
WHERE host_id = @host_id
ORDER BY updated_at DESC;

-- name: DeleteListing :execrows
-- Only a draft may be deleted. A published or unpublished listing has history
-- hanging off it from phase 4 onwards, and comes down by being unpublished.
DELETE FROM listings
WHERE id = @id AND host_id = @host_id AND status = 'draft';
