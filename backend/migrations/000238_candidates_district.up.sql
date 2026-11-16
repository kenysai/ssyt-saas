-- 000238: a candidate's Base城市 becomes a code of the dictionary (000236), the hand-typed text kept as the second,
-- exclusive channel -- the same shape employees took in 000237.
--
-- Why: base_city was free text, so "杭州", " 杭州 " and "杭州市" were three cities to the database, nothing could be
-- grouped or filtered by province, and the import only ever wrote whatever a spreadsheet happened to hold. From here
-- on the field is either a row of `districts` (a province or the city under it) or the text of the "other" channel,
-- never both -- see chk_candidates_district_exclusive. A code answers by province for all of its cities, which is what
-- the text could never do.
--
-- base_city was NOT NULL DEFAULT '未知' (000044): for a code to be the one answer the text channel has to be able to
-- be empty, so the NOT NULL goes. A candidate that keeps a text is unchanged; one that gets a code stores NULL there,
-- and a candidate nobody filled in keeps reading '未知' as it always did.
--
-- The backfill matches by name with the same rule the rest of the repo uses for names (text_key, migration 000052:
-- case and whitespace ignored) and it matches the city level first: a name that is both a province and a city under
-- it (吉林 = 220000 and 220200) means the city, which is what somebody writing "吉林" meant. The province level
-- follows for the regions that have no city level (北京/天津/上海/重庆, 香港/澳门) and never overwrites a code the
-- first pass set.
--
-- A text that matches no district keeps its text and is left alone: 未知 (the default, "unknown"), an overseas city
-- (London), an alias the data does not carry (杭州市), a typo. The field means "other", not "illegal", so nothing is
-- guessed; the display name of a candidate is COALESCE(district, text).
--
-- The down migration drops the column. The texts the backfill replaced are not recoverable (that is what storing a
-- code instead of a text means), so a rollback puts '未知' back where a code had emptied the text, and the column
-- becomes NOT NULL again.

ALTER TABLE candidates ADD COLUMN district_code VARCHAR(6) REFERENCES districts(code);

ALTER TABLE candidates ALTER COLUMN base_city DROP NOT NULL;

-- One truth per row: a code and a text at the same time would leave every reader to choose.
ALTER TABLE candidates ADD CONSTRAINT chk_candidates_district_exclusive
    CHECK (district_code IS NULL OR base_city IS NULL);

-- Cities first (see the header): 吉林 here is 220200, not the province above it.
UPDATE candidates c
SET district_code = d.code, base_city = NULL
FROM districts d
WHERE d.level = 2
  AND d.deleted_at IS NULL
  AND c.base_city IS NOT NULL
  AND text_key(d.name) = text_key(c.base_city);

-- Then the provinces that are a whole region, for the people whose Base城市 has no city level to match.
UPDATE candidates c
SET district_code = d.code, base_city = NULL
FROM districts d
WHERE d.level = 1
  AND d.deleted_at IS NULL
  AND c.base_city IS NOT NULL
  AND c.district_code IS NULL
  AND text_key(d.name) = text_key(c.base_city);
