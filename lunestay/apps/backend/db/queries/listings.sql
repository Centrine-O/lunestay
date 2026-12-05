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

-- name: UpdateListing :one
-- Autosave sends one section at a time, so this must be a partial update: an
-- argument that is NULL means "not mentioned", and COALESCE keeps whatever is
-- already stored. The same pattern as UpdateProfile in users.sql.
--
-- The consequence is that this statement cannot clear a column. Nothing in
-- phase 2 needs to - a host empties a field by typing over it - and making
-- absent and empty the same thing would lose the distinction the draft
-- completion indicators are built on.
UPDATE listings SET
    title                  = COALESCE(sqlc.narg(title), title),
    description            = COALESCE(sqlc.narg(description), description),
    property_type          = COALESCE(sqlc.narg(property_type), property_type),
    room_type              = COALESCE(sqlc.narg(room_type), room_type),
    guest_capacity         = COALESCE(sqlc.narg(guest_capacity), guest_capacity),
    bedrooms               = COALESCE(sqlc.narg(bedrooms), bedrooms),
    beds                   = COALESCE(sqlc.narg(beds), beds),
    bathrooms              = COALESCE(sqlc.narg(bathrooms), bathrooms),
    price_per_night_cents  = COALESCE(sqlc.narg(price_per_night_cents), price_per_night_cents),
    cleaning_fee_cents     = COALESCE(sqlc.narg(cleaning_fee_cents), cleaning_fee_cents),
    security_deposit_cents = COALESCE(sqlc.narg(security_deposit_cents), security_deposit_cents),
    location_lat           = COALESCE(sqlc.narg(location_lat), location_lat),
    location_lng           = COALESCE(sqlc.narg(location_lng), location_lng),
    location_address       = COALESCE(sqlc.narg(location_address), location_address),
    location_city          = COALESCE(sqlc.narg(location_city), location_city)
WHERE id = @id AND host_id = @host_id
RETURNING *;

-- name: DeleteListing :execrows
-- Only a draft may be deleted. A published or unpublished listing has history
-- hanging off it from phase 4 onwards, and comes down by being unpublished.
DELETE FROM listings
WHERE id = @id AND host_id = @host_id AND status = 'draft';

-- name: SetListingStatus :one
UPDATE listings SET status = @status
WHERE id = @id AND host_id = @host_id
RETURNING *;

-- name: CountListingPhotos :one
SELECT count(*) FROM listing_photos WHERE listing_id = $1;
