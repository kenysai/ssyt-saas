-- 000052: one meaning of "the same text, ignoring case and whitespace" for Go and SQL.
-- The whitespace set is exactly Go's unicode.IsSpace (internal/pkg/textkey): U+0009-U+000D, U+0020, U+0085, U+00A0,
-- U+1680, U+2000-U+200A, U+2028, U+2029, U+202F, U+205F, U+3000. The old expression ([[:space:]] plus U+3000) missed
-- NBSP and the other Unicode spaces, so Go and the unique index disagreed about what was a duplicate.
CREATE FUNCTION text_key(s text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT lower(regexp_replace(s, '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]', '', 'g')) $$;

-- text_clean is what is stored (textkey.Clean): trimmed, every run of whitespace one ASCII space.
CREATE FUNCTION text_clean(s text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$ SELECT btrim(regexp_replace(s, '[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+', ' ', 'g'), ' ') $$;

DROP INDEX idx_base_cities_name_unique;

-- ==== clean ====
-- Rows stored before the API cleaned its input. A city that is now a duplicate of an older one (it differed only by
-- such a space) is soft-deleted: the list only feeds suggestions, no employee points at it.
UPDATE base_cities b SET deleted_at = NOW(), updated_at = NOW()
WHERE b.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM base_cities o WHERE o.deleted_at IS NULL AND o.id < b.id AND text_key(o.name) = text_key(b.name));
UPDATE base_cities SET name = text_clean(name), updated_at = NOW() WHERE name <> text_clean(name);
UPDATE employees SET base_city = NULLIF(text_clean(base_city), '') WHERE base_city <> text_clean(base_city);
-- ==== end clean ====

CREATE UNIQUE INDEX idx_base_cities_name_unique ON base_cities (text_key(name)) WHERE deleted_at IS NULL;
