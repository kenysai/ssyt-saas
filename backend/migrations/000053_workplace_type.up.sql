-- 000053: a workplace has one name (the alias, what people call the place, becomes the name), no manual order (lists
-- are sorted by name in pinyin order), and a type: 'own' (我司) or 'isv' (ISV), 我司 listed first.

-- ==== merge ====
DROP INDEX idx_workplaces_company_name_unique;

-- The alias becomes the name where it differs, unless another live workplace of the company already has that name or
-- an older one (lower id) takes the same alias; then the name is kept and the notice below reports it.
WITH cand AS (
    SELECT w.id, w.company_id, text_clean(w.alias) AS new_name
    FROM workplaces w
    WHERE text_clean(w.alias) <> '' AND text_key(w.alias) <> text_key(w.name)
), promote AS (
    SELECT c.id, c.new_name FROM cand c
    WHERE NOT EXISTS (SELECT 1 FROM workplaces o
                      WHERE o.company_id = c.company_id AND o.id <> c.id AND o.deleted_at IS NULL
                        AND text_key(o.name) = text_key(c.new_name))
      AND NOT EXISTS (SELECT 1 FROM cand e JOIN workplaces ew ON ew.id = e.id
                      WHERE e.company_id = c.company_id AND e.id < c.id AND ew.deleted_at IS NULL
                        AND text_key(e.new_name) = text_key(c.new_name))
)
UPDATE workplaces w SET name = p.new_name, updated_at = NOW() FROM promote p WHERE w.id = p.id;

-- Only live workplaces are reported: a deleted one simply keeps its name.
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT id, name, alias FROM workplaces
             WHERE deleted_at IS NULL AND text_clean(alias) <> '' AND text_key(alias) <> text_key(name) ORDER BY id LOOP
        RAISE NOTICE 'workplace %: the alias "%" collides with another workplace of the company, the name "%" is kept and the alias dropped',
            r.id, r.alias, r.name;
    END LOOP;
END $$;

-- Names are stored clean and are unique per company ignoring case and whitespace from now on. Live names that only
-- differed by spacing get their id appended (reported) so the new unique index can be built: "name (id)", or
-- "name (id-2)", "name (id-3)", ... when a live workplace of the company already has that name.
UPDATE workplaces SET name = text_clean(name), updated_at = NOW() WHERE name <> text_clean(name);
DO $$
DECLARE
    r record;
    k int;
    renamed text;
BEGIN
    FOR r IN SELECT w.id, w.company_id, w.name FROM workplaces w
             WHERE w.deleted_at IS NULL
               AND EXISTS (SELECT 1 FROM workplaces o WHERE o.deleted_at IS NULL AND o.company_id = w.company_id
                             AND o.id < w.id AND text_key(o.name) = text_key(w.name))
             ORDER BY w.id LOOP
        k := 1;
        renamed := left(r.name, 90) || ' (' || r.id || ')';
        WHILE EXISTS (SELECT 1 FROM workplaces o WHERE o.deleted_at IS NULL AND o.company_id = r.company_id
                        AND o.id <> r.id AND text_key(o.name) = text_key(renamed)) LOOP
            k := k + 1;
            renamed := left(r.name, 90 - length('-' || k)) || ' (' || r.id || '-' || k || ')';
        END LOOP;
        UPDATE workplaces SET name = renamed, updated_at = NOW() WHERE id = r.id;
        RAISE NOTICE 'workplace %: "%" is the same name as an older workplace of the company, renamed to "%"',
            r.id, r.name, renamed;
    END LOOP;
END $$;
-- ==== end merge ====

ALTER TABLE workplaces
    DROP COLUMN alias,
    DROP COLUMN sort_order,
    ADD COLUMN type VARCHAR(10) NOT NULL DEFAULT 'own',
    ADD CONSTRAINT chk_workplaces_type CHECK (type IN ('own', 'isv'));

CREATE UNIQUE INDEX idx_workplaces_company_name_unique
    ON workplaces (company_id, text_key(name)) WHERE deleted_at IS NULL;
