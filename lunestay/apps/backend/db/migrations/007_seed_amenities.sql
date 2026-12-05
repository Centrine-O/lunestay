-- +goose Up
-- Migration 007: the amenity list.
--
-- Fixed and seeded, not host-entered. Phase 3 filters search results on these,
-- and free text cannot be filtered: "WiFi", "wifi", "Wi-Fi" and "internet"
-- would be four different amenities to a database and one to a guest.
--
-- ON CONFLICT keeps this safe to re-run and safe to extend: a later migration
-- adding amenities does not have to know what this one inserted.

INSERT INTO amenities (name, category, icon) VALUES
    ('WiFi',                  'essentials', 'wifi'),
    ('Backup power',          'essentials', 'zap'),
    ('Water tank',            'essentials', 'droplet'),
    ('Air conditioning',      'essentials', 'wind'),
    ('Heating',               'essentials', 'flame'),
    ('Workspace',             'essentials', 'laptop'),
    ('TV',                    'essentials', 'tv'),

    ('Kitchen',               'kitchen',    'cooking-pot'),
    ('Refrigerator',          'kitchen',    'refrigerator'),
    ('Microwave',             'kitchen',    'microwave'),
    ('Coffee maker',          'kitchen',    'coffee'),
    ('Dishes and cutlery',    'kitchen',    'utensils'),

    ('Hot water',             'bathroom',   'shower-head'),
    ('Towels',                'bathroom',   'bath'),
    ('Washing machine',       'bathroom',   'washing-machine'),
    ('Hair dryer',            'bathroom',   'wind'),

    ('Free parking',          'outdoor',    'car'),
    ('Garden',                'outdoor',    'trees'),
    ('Balcony',               'outdoor',    'building'),
    ('Pool',                  'outdoor',    'waves'),
    ('BBQ grill',             'outdoor',    'flame'),

    ('Smoke alarm',           'safety',     'alarm-smoke'),
    ('Fire extinguisher',     'safety',     'fire-extinguisher'),
    ('First aid kit',         'safety',     'briefcase-medical'),
    ('Security guard',        'safety',     'shield'),
    ('Gated compound',        'safety',     'fence')
ON CONFLICT (name) DO NOTHING;

-- +goose Down
DELETE FROM amenities WHERE name IN (
    'WiFi', 'Backup power', 'Water tank', 'Air conditioning', 'Heating',
    'Workspace', 'TV',
    'Kitchen', 'Refrigerator', 'Microwave', 'Coffee maker', 'Dishes and cutlery',
    'Hot water', 'Towels', 'Washing machine', 'Hair dryer',
    'Free parking', 'Garden', 'Balcony', 'Pool', 'BBQ grill',
    'Smoke alarm', 'Fire extinguisher', 'First aid kit', 'Security guard',
    'Gated compound'
);
