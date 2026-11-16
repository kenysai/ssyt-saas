-- 000237: an employee's Base地 becomes a code of the dictionary (000236), with the hand-typed text kept as the
-- second, exclusive channel.
--
-- Why: base_city was free text, so "杭州", " 杭州 " and "杭州市" were three cities to the database, nothing could be
-- grouped or filtered by province, and the maintained list of cities only ever fed suggestions. From here on the
-- field is either a row of `districts` (the province or the city under it) or the text of the "other" channel,
-- never both -- see chk_employees_district_exclusive. A code is a code: a province under it answers for all of its
-- cities ("浙江" finds 杭州, 宁波, ...), which is what the text could never do.
--
-- The backfill matches by name with the same rule the repository uses for cities (text_key, migration 000052:
-- case and whitespace ignored), and it matches the city level first: a name that is both a province and a city
-- under it (吉林 = 220000 and 220200) means the city, which is what somebody writing "吉林" for their Base地
-- meant. The province level follows for the regions that have no city level (北京/天津/上海/重庆, 香港/澳门) and
-- never overwrites a code the first pass set. Level-2 names are unique in the dataset, so a name can only match
-- one city and the order of the two statements is the whole precedence rule.
--
-- A text that matches no district keeps its text and is left alone: 未知 (unknown), an overseas city (London), an
-- alias the data does not carry (杭州市), a typo. The field means "other", not "illegal", so nothing is guessed:
-- who those people are is a person's job to map, and the texts stay readable until then -- the display name of an
-- employee is COALESCE(district, text).
--
-- The down migration drops the column. The texts the backfill replaced are not recoverable (that is what storing a
-- code instead of a text means), so a rollback leaves Base地 empty for exactly the employees that were matched.

ALTER TABLE employees ADD COLUMN district_code VARCHAR(6) REFERENCES districts(code);

-- One truth per person: a code and a text at the same time would leave every reader to choose.
ALTER TABLE employees ADD CONSTRAINT chk_employees_district_exclusive
    CHECK (district_code IS NULL OR base_city IS NULL);

-- Cities first (see the header): 吉林 here is 220200, not the province above it.
UPDATE employees e
SET district_code = d.code, base_city = NULL
FROM districts d
WHERE d.level = 2
  AND d.deleted_at IS NULL
  AND e.base_city IS NOT NULL
  AND text_key(d.name) = text_key(e.base_city);

-- Then the provinces that are a whole region, for the people whose Base地 has no city level to match.
UPDATE employees e
SET district_code = d.code, base_city = NULL
FROM districts d
WHERE d.level = 1
  AND d.deleted_at IS NULL
  AND e.base_city IS NOT NULL
  AND e.district_code IS NULL
  AND text_key(d.name) = text_key(e.base_city);
