-- 000213_decouple_workplace_company (down)  —— 骨架，待填 TODO 后复制到 backend/migrations/
--
-- 结构性回滚：把 workplaces 恢复成「必须挂在某公司下、名称按公司唯一」，
-- 并把 employees / offers 的职场外键恢复成 (workplace_id, company_id) 复合外键。
--
-- ⚠️ 回滚是有损的，且刻意大声报告，不静默改数据：
--   1) onsite 职场原来的 company_id 在 up 里被清空，这里用「该职场在职员工最多的公司」回填，
--      推不出来时退回 id 最小的公司，并逐条 RAISE NOTICE。
--      如果这个猜测对业务有影响，请在回滚前手工 UPDATE 指定。
--   2) 解耦期间产生的「员工公司 ≠ 职场公司」的数据，在恢复复合外键前必须先清掉，
--      否则 ALTER TABLE 直接失败。这里选择把 workplace_id 置 NULL（不静默改公司），并报告条数。
--   3) up 里合并掉的重复职场无法自动还原（哪条被并、并到哪条没有留痕），需人工处理。
--   4) TODO-E 回填的 workplace_id / base_city、以及本迁移软删的 10 条职场一律不撤销
--      （与 000206 的约定一致：数据回填 down 不回滚，避免误删真实数据）。


-- ============================================================================
-- 1. 恢复 onsite 职场的 company_id
--    先删归属约束：onsite 限定 company_id 必须为 NULL，不回填就无法满足它。
-- ============================================================================

ALTER TABLE workplaces DROP CONSTRAINT chk_workplaces_owner;

UPDATE workplaces w
SET company_id = COALESCE(
        (SELECT e.company_id
         FROM employees e
         WHERE e.workplace_id = w.id AND e.deleted_at IS NULL AND e.company_id IS NOT NULL
         GROUP BY e.company_id
         ORDER BY count(*) DESC, e.company_id
         LIMIT 1),
        (SELECT min(c.id) FROM companies c WHERE c.deleted_at IS NULL)
    ),
    updated_at = NOW()
WHERE w.client_id IS NOT NULL AND w.company_id IS NULL;

DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT id, name, company_id FROM workplaces
             WHERE client_id IS NOT NULL AND deleted_at IS NULL ORDER BY id LOOP
        RAISE NOTICE '000213 down: onsite 职场 % "%" 的 company_id 猜为 %，请核对', r.id, r.name, r.company_id;
    END LOOP;
END $$;

-- 仍然推不出公司（公司表为空）则无法回滚，直接报错
ALTER TABLE workplaces ALTER COLUMN company_id SET NOT NULL;


-- ============================================================================
-- 2. 撤掉解耦后的外键与索引
-- ============================================================================

ALTER TABLE employees DROP CONSTRAINT fk_employees_workplace;
ALTER TABLE offers    DROP CONSTRAINT fk_offers_workplace;

DROP INDEX IF EXISTS uq_workplaces_name_key;
DROP INDEX IF EXISTS idx_workplaces_client;


-- ============================================================================
-- 3. 恢复「名称按公司唯一」
--    up 已把名称全局唯一，所以按公司唯一必然成立，可直接建回。
-- ============================================================================

CREATE UNIQUE INDEX idx_workplaces_company_name_unique
    ON workplaces (company_id, text_key(name)) WHERE deleted_at IS NULL;


-- ============================================================================
-- 4. 清理「员工/Offer 公司 ≠ 职场公司」的数据，再恢复复合外键
-- ============================================================================

UPDATE employees e
SET workplace_id = NULL,
    updated_at   = NOW()
FROM workplaces w
WHERE e.workplace_id = w.id
  AND e.company_id IS DISTINCT FROM w.company_id;

DO $$
DECLARE n int;
BEGIN
    SELECT count(*) INTO n FROM employees e JOIN workplaces w ON w.id = e.workplace_id
    WHERE e.company_id IS DISTINCT FROM w.company_id;
    IF n > 0 THEN
        RAISE NOTICE '000213 down: % 名员工的职场已清空（公司不匹配）', n;
    END IF;
END $$;

UPDATE offers o
SET workplace_id = NULL,
    updated_at   = NOW()
FROM workplaces w
WHERE o.workplace_id = w.id
  AND o.company_id IS DISTINCT FROM w.company_id;

DO $$
DECLARE n int;
BEGIN
    SELECT count(*) INTO n FROM offers o JOIN workplaces w ON w.id = o.workplace_id
    WHERE o.company_id IS DISTINCT FROM w.company_id;
    IF n > 0 THEN
        RAISE NOTICE '000213 down: % 份 Offer 的职场已清空（公司不匹配）', n;
    END IF;
END $$;

ALTER TABLE workplaces
    ADD CONSTRAINT uq_workplaces_id_company UNIQUE (id, company_id);

ALTER TABLE employees
    ADD CONSTRAINT fk_employees_workplace_company
    FOREIGN KEY (workplace_id, company_id) REFERENCES workplaces(id, company_id);

ALTER TABLE employees
    ADD CONSTRAINT chk_employees_workplace_has_company
    CHECK (workplace_id IS NULL OR company_id IS NOT NULL);

ALTER TABLE offers
    ADD CONSTRAINT fk_offers_workplace_company
    FOREIGN KEY (workplace_id, company_id) REFERENCES workplaces(id, company_id);


-- ============================================================================
-- 5. 去掉 client_id
-- ============================================================================

ALTER TABLE workplaces DROP CONSTRAINT workplaces_client_id_fkey;
ALTER TABLE workplaces DROP COLUMN client_id;
