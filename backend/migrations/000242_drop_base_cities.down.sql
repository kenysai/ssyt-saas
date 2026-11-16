-- 000242 down: the table comes back exactly as 000048/000052/000241 left it. Its rows do not.
--
-- The rows are not recoverable and not worth recovering: they were a preference (which cities a company keeps to
-- hand, in which order, on or off), and the cities themselves -- the only part anything else needs -- are in
-- districts. Nothing points at this table, so an empty one is a working schema: a database that takes this step
-- back gets the table, an empty settings panel, and the dictionary it reads the names from.
--
-- The shape is the one after 000241: 000048's columns and check, the district link 000241 added (with the code kept
-- unique among the live rows), and 000052's unique key on the name -- the definition 000052 created, since it
-- replaced the expression 000048 had.
CREATE TABLE base_cities (
    id            SERIAL PRIMARY KEY,
    name          VARCHAR(50) NOT NULL,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at    TIMESTAMP,
    district_code VARCHAR(6) REFERENCES districts(code),
    CONSTRAINT chk_base_cities_name CHECK (btrim(name) <> '')
);

-- unique among non-deleted rows, ignoring case and every whitespace (000052's text_key)
CREATE UNIQUE INDEX idx_base_cities_name_unique ON base_cities (text_key(name)) WHERE deleted_at IS NULL;

-- one row per city
CREATE UNIQUE INDEX idx_base_cities_district_unique
    ON base_cities (district_code) WHERE deleted_at IS NULL AND district_code IS NOT NULL;
