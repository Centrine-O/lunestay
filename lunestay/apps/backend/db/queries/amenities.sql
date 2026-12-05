-- name: ListAmenities :many
SELECT * FROM amenities ORDER BY category, name;

-- name: CountAmenitiesByID :one
-- How many of the given ids are real amenities. The caller compares this with
-- how many it asked about: anything less means one was invented.
SELECT count(*) FROM amenities WHERE id = ANY(@ids::bigint[]);

-- name: ListAmenityIDsForListing :many
SELECT amenity_id FROM listing_amenities
WHERE listing_id = @listing_id
ORDER BY amenity_id;

-- name: ClearListingAmenities :exec
DELETE FROM listing_amenities WHERE listing_id = @listing_id;

-- name: AddListingAmenities :exec
INSERT INTO listing_amenities (listing_id, amenity_id)
SELECT @listing_id, unnest(@amenity_ids::bigint[])
ON CONFLICT DO NOTHING;
