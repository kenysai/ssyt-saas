-- 000239: a vacancy's Base城市 (base_location) becomes a code of the dictionary (000236), the hand-typed text kept
-- as the second, exclusive channel -- the same shape employees took in 000237 and candidates in 000238.
--
-- Why: base_location was free text, so "杭州", " 杭州 " and "杭州市" were three places to the database and no vacancy
-- could be grouped or matched by province. From here on the field is either a row of `districts` (a province or the
-- city under it) or the text of the "other" channel, never both -- see chk_job_vacancies_district_exclusive.
--
-- base_location was NOT NULL DEFAULT '' (000044): for a code to be the one answer the text channel has to be able to
-- be empty, so the NOT NULL goes. A vacancy that keeps a text is unchanged; one that gets a code stores NULL there.
--
-- The backfill matches by name with the same rule the rest of the repo uses for names (text_key, migration 000052)
-- and matches the city level first (吉林 = 220200, not the province 220000 above it); the province level follows for
-- the regions that have no city level and never overwrites the first pass. A text that matches no district keeps its
-- text: the field means "other", not "illegal". The display name is COALESCE(district, text).

ALTER TABLE job_vacancies ADD COLUMN district_code VARCHAR(6) REFERENCES districts(code);

ALTER TABLE job_vacancies ALTER COLUMN base_location DROP NOT NULL;

ALTER TABLE job_vacancies ADD CONSTRAINT chk_job_vacancies_district_exclusive
    CHECK (district_code IS NULL OR base_location IS NULL);

-- Cities first (see the header).
UPDATE job_vacancies j
SET district_code = d.code, base_location = NULL
FROM districts d
WHERE d.level = 2
  AND d.deleted_at IS NULL
  AND j.base_location IS NOT NULL
  AND text_key(d.name) = text_key(j.base_location);

-- Then the provinces that are a whole region.
UPDATE job_vacancies j
SET district_code = d.code, base_location = NULL
FROM districts d
WHERE d.level = 1
  AND d.deleted_at IS NULL
  AND j.base_location IS NOT NULL
  AND j.district_code IS NULL
  AND text_key(d.name) = text_key(j.base_location);
