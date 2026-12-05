-- name: InsertListingPhoto :one
INSERT INTO listing_photos (listing_id, url, key, sort_order, is_cover)
VALUES (@listing_id, @url, @key, @sort_order, @is_cover)
RETURNING *;

-- name: ListPhotosForListing :many
SELECT * FROM listing_photos
WHERE listing_id = @listing_id
ORDER BY sort_order, id;

-- name: GetPhotoByKey :one
-- Used by the serving route, which has only the key from the URL. It returns
-- the listing's owner and status so the caller can decide who may see it.
SELECT p.*, l.host_id, l.status
FROM listing_photos p
JOIN listings l ON l.id = p.listing_id
WHERE p.key = @key;

-- name: DeleteListingPhoto :one
DELETE FROM listing_photos
WHERE id = @id AND listing_id = @listing_id
RETURNING *;

-- name: ClearPhotoCovers :exec
-- Run before setting the new cover: the partial unique index allows only one
-- is_cover row per listing, so the old one must go first.
UPDATE listing_photos SET is_cover = false
WHERE listing_id = @listing_id AND is_cover = true;

-- name: SetPhotoPosition :execrows
UPDATE listing_photos
SET sort_order = @sort_order, is_cover = @is_cover
WHERE id = @id AND listing_id = @listing_id;

-- name: ListCoverPhotos :many
-- The covers of several listings at once, for the host's list of places. One
-- query rather than one per row.
SELECT listing_id, url FROM listing_photos
WHERE listing_id = ANY(@listing_ids::bigint[]) AND is_cover = true;
