-- 000052: back to the old unique key of base_cities; cleaned texts stay cleaned.
DROP INDEX idx_base_cities_name_unique;
CREATE UNIQUE INDEX idx_base_cities_name_unique
    ON base_cities (lower(regexp_replace(name, '[[:space:]　]', '', 'g'))) WHERE deleted_at IS NULL;
DROP FUNCTION text_clean(text);
DROP FUNCTION text_key(text);
