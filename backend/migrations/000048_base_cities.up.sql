-- 000048: maintained list of base cities. employees.base_city stays free text (the list only
-- feeds suggestions), so there is deliberately no foreign key from employees.
CREATE TABLE base_cities (
    id          SERIAL PRIMARY KEY,
    name        VARCHAR(50) NOT NULL,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at  TIMESTAMP,
    CONSTRAINT chk_base_cities_name CHECK (btrim(name) <> '')
);
-- unique among non-deleted rows, ignoring case and any whitespace (incl. full-width space)
CREATE UNIQUE INDEX idx_base_cities_name_unique
    ON base_cities (lower(regexp_replace(name, '[[:space:]　]', '', 'g'))) WHERE deleted_at IS NULL;
