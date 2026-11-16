-- 000241: an entry of the base-city list becomes a preference pointing at the dictionary (000236) instead of a
-- hand-typed name.
--
-- Why: the list (000048/000049) was written by hand and a name in it meant nothing to the rest of the system --
-- renaming or deleting an entry never touched anybody, and the settings page could offer a city the employee form
-- did not know. From here on a row carries `district_code`, the code the employee, candidate, vacancy and workplace
-- tables go by: the name it shows comes from the dictionary (the API joins it), and what is left is what really is a
-- preference of this company -- its place in the list and whether it is on.
--
-- `name` stays. This is a live list an admin keeps, and production may hold a name the dictionary does not carry (an
-- alias, an overseas city): those rows keep their text, are served as "not in the dictionary" and are counted by
-- their text as before. Nothing is guessed and no row is lost.
--
-- The link matches by name with the rule the employees migration (000237) used: text_key (000052: case and
-- whitespace ignored), and the city level first -- a name that is both a province and a city under it (吉林) means
-- the city -- then the provinces that are a whole region (北京/天津/上海/重庆, 香港/澳门) for the rows the first
-- pass did not match. A row that already carries a code keeps it: neither statement overwrites.
--
-- This file is replayed, so it is written to be: reset.sql (the Go test harness and scripts/test-db.sh) empties
-- base_cities and replays the seed (000049), which writes names only -- the harness runs this file right after it to
-- link the list again. ADD COLUMN / CREATE INDEX are IF NOT EXISTS and both UPDATEs only touch rows without a code,
-- so a second run changes nothing.
ALTER TABLE base_cities ADD COLUMN IF NOT EXISTS district_code VARCHAR(6) REFERENCES districts(code);

-- The cities first (see the header): 吉林 here is 220200, not the province above it.
UPDATE base_cities b
SET district_code = d.code
FROM districts d
WHERE d.level = 2
  AND d.deleted_at IS NULL
  AND b.district_code IS NULL
  AND text_key(d.name) = text_key(b.name);

-- Then the provinces that are a whole region, for the entries no city matched.
UPDATE base_cities b
SET district_code = d.code
FROM districts d
WHERE d.level = 1
  AND d.deleted_at IS NULL
  AND b.district_code IS NULL
  AND text_key(d.name) = text_key(b.name);

-- A linked row is written with the dictionary's own spelling, so its code and its text agree: the name of a row in
-- the dictionary is the dictionary's, not what somebody typed before.
UPDATE base_cities b
SET name = d.name
FROM districts d
WHERE d.code = b.district_code
  AND b.name <> d.name;

-- One row per city: the same city offered twice would be a list that contradicts itself. It is built last, so a
-- link that did collide fails here instead of being stored.
CREATE UNIQUE INDEX IF NOT EXISTS idx_base_cities_district_unique
    ON base_cities (district_code) WHERE deleted_at IS NULL AND district_code IS NOT NULL;
