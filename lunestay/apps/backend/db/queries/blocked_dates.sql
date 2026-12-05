-- name: ListBlockedDates :many
-- Inclusive of both ends: a host asking for March means the 1st and the 31st.
SELECT date FROM blocked_dates
WHERE listing_id = @listing_id AND date BETWEEN @from_date AND @to_date
ORDER BY date;

-- name: BlockDates :exec
-- Blocking a date that is already blocked is the same request, not an error.
INSERT INTO blocked_dates (listing_id, date)
SELECT @listing_id, unnest(@dates::date[])
ON CONFLICT (listing_id, date) DO NOTHING;

-- name: UnblockDates :exec
DELETE FROM blocked_dates
WHERE listing_id = @listing_id AND date = ANY(@dates::date[]);
