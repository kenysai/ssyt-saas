-- 000213_decouple_workplace_company (up)
--
-- 目标：own / isv 职场归属 company_id；onsite 职场归属 client_id；员工与 Offer 可选任意在职职场；
--       职场名称从「公司内唯一」改为「全局唯一」。
--
-- 权威数据源：~/Downloads/项目人员管控表/职场地址汇总-惠文.xlsx —— 我们实际的职场只有 12 个。
-- 本迁移据此把 workplaces 收敛到恰好 12 行，并修正 4 处类型/归属错误。
-- 业务边界（用户原话）：「合同是合同，公司是公司，职场是职场，分清楚。」
--   * own / isv -> companies
--   * onsite    -> clients（滴滴的 fintech / food 只是内部业务线，职场属于整个滴滴，统一挂 DiDi Global）
--
-- 已核实的环境事实：
--   * text_key(text) / text_clean(text) 已存在（000052）；唯一性一律用 text_key。
--   * sort_key 不在这里算：后端 workplace.RefreshSortKeys 启动时回填，插入 '' 即可（见 000057）。
--   * workplaces 上没有触发器、没有视图依赖。
--   * workplaces.address 是 NOT NULL，新增行必须给地址。
--
-- ⚠️ 配套代码改动（不改这些，迁移后会出错）：
--   * backend/internal/modules/workplace/repository.go:26 是 `JOIN companies c ON c.id = w.company_id`（内连接），
--     onsite 职场 company_id 为 NULL 后会从列表里整条消失 —— 必须改 LEFT JOIN 并 join clients。
--   * backend/internal/modules/employee/repository.go:712 constraintError 依赖 fk_employees_workplace_company，
--     该约束在本迁移中被替换，需同步改判定的约束名。

-- ============================================================================
-- 1. 结构：company_id 可空，新增 client_id
-- ============================================================================

ALTER TABLE workplaces ADD COLUMN client_id INTEGER;

ALTER TABLE workplaces ALTER COLUMN company_id DROP NOT NULL;

ALTER TABLE workplaces
    ADD CONSTRAINT workplaces_client_id_fkey
    FOREIGN KEY (client_id) REFERENCES clients(id) ON DELETE RESTRICT;

-- ============================================================================
-- 1b. 先解耦员工 / Offer 的职场外键
--    原来 (workplace_id, company_id) 复合外键要求「职场必须属于员工所在公司」。
--    ⚠️ 必须先删，再动数据：第 6 段把员工改道到同名职场、第 9 段按清单改职场归属，
--    两者都会让「员工公司 ≠ 职场公司」而撞上复合外键（生产 635 名在职员工、459 人已挂职场，
--    实测触发；本地库员工 workplace_id 全为 NULL，测不出来）。
-- ============================================================================

ALTER TABLE employees DROP CONSTRAINT fk_employees_workplace_company;
ALTER TABLE employees DROP CONSTRAINT chk_employees_workplace_has_company;
ALTER TABLE offers DROP CONSTRAINT fk_offers_workplace_company;
ALTER TABLE workplaces DROP CONSTRAINT uq_workplaces_id_company;

-- ============================================================================
-- 2. 运行环境判定
--    本迁移的数据部分只对「真实数据环境」生效：清单里那 3 家公司都在。
--    全新的数据库（测试库 / 空库）一家都没有，整段数据收敛跳过 —— 否则 make test-db 会失败。
--    只有一部分在，说明环境异常，直接中止。
-- ============================================================================

CREATE TEMP TABLE _env ON COMMIT DROP AS
SELECT (
    SELECT count(*) FROM companies
    WHERE deleted_at IS NULL
      AND name IN ('江苏盛世云图数字科技有限公司', '北京独创时代科技有限公司', '常州程耀数字科技有限公司')
) = 3 AS canonical_data;

DO $$
DECLARE n int;
BEGIN
    SELECT count(*) INTO n FROM companies
    WHERE deleted_at IS NULL
      AND name IN ('江苏盛世云图数字科技有限公司', '北京独创时代科技有限公司', '常州程耀数字科技有限公司');
    IF n NOT IN (0, 3) THEN
        RAISE EXCEPTION '000213: 清单里的公司只存在 % 家（应为 3 家），环境异常，请人工检查', n;
    END IF;
END $$;

-- ============================================================================
-- 3. 客户 DiDi Global（onsite 职场的归属方）
-- ============================================================================

INSERT INTO clients (name, status)
SELECT 'DiDi Global', 'active'
WHERE (SELECT canonical_data FROM _env)
  AND NOT EXISTS (
    SELECT 1 FROM clients WHERE text_key(name) = text_key('DiDi Global') AND deleted_at IS NULL
);

-- ============================================================================
-- 4. 权威职场清单（12 条，来自惠文的表）
--    名称沿用现有「城市-场所」格式；地址按表中原值写入。
-- ============================================================================

CREATE TEMP TABLE _canonical (
    name       TEXT PRIMARY KEY,
    type       TEXT NOT NULL,
    owner_kind TEXT NOT NULL,          -- 'company' | 'client'
    owner_name TEXT NOT NULL,
    address    TEXT NOT NULL
) ON COMMIT DROP;

INSERT INTO _canonical (name, type, owner_kind, owner_name, address) VALUES
    ('无锡-天鹅座',       'own',    'company', '江苏盛世云图数字科技有限公司', '天鹅座C-22楼'),
    ('杭州-西溪首座',     'own',    'company', '江苏盛世云图数字科技有限公司', '西溪首座-B1-2-207'),
    ('西安-泰华金贸国际', 'own',    'company', '江苏盛世云图数字科技有限公司', '泰华金贸国际6号楼28层2805室'),
    ('徐州-矿大软件园',   'own',    'company', '江苏盛世云图数字科技有限公司', '矿大软件园'),
    ('常州-创研港',       'own',    'company', '常州程耀数字科技有限公司',     '科教城创研港3号楼A座802-1'),
    ('北京-首开Long街',   'isv',    'company', '北京独创时代科技有限公司',     '首开Long街智能物联产业园N5-B2层201'),
    ('天津-中电科创园',   'isv',    'company', '北京独创时代科技有限公司',     '中电科创新园5号楼东塔1105室'),
    ('杭州-西溪首座B2',   'isv',    'company', '北京独创时代科技有限公司',     '西溪首座-B2-2-205'),
    ('杭州-云启西溪谷',   'onsite', 'client',  'DiDi Global',                  '云启西溪谷22-23楼'),
    ('北京-天空之城',     'onsite', 'client',  'DiDi Global',                  '天空之城A、B座'),
    ('上海-鸿寿坊',       'onsite', 'client',  'DiDi Global',                  '鸿寿坊'),
    ('成都-华润大厦',     'onsite', 'client',  'DiDi Global',                  '华润大厦A座');

-- 归属方必须存在，否则直接中止（宁可失败，不可静默写错归属）。
-- 不在真实数据环境时（见第 2 段）清空清单，后面的收敛语句就全部变成空操作。
DO $$
DECLARE
    n_missing int;
    r         record;
BEGIN
    IF NOT (SELECT canonical_data FROM _env) THEN
        DELETE FROM _canonical;
        RAISE NOTICE '000213: 不是真实数据环境（清单里的公司都不存在），跳过职场清单收敛与员工回填';
        RETURN;
    END IF;

    SELECT count(*) INTO n_missing FROM _canonical c
    WHERE (c.owner_kind = 'company' AND NOT EXISTS (SELECT 1 FROM companies WHERE name = c.owner_name AND deleted_at IS NULL))
       OR (c.owner_kind = 'client'  AND NOT EXISTS (SELECT 1 FROM clients   WHERE name = c.owner_name AND deleted_at IS NULL));

    IF n_missing > 0 THEN
        FOR r IN SELECT c.owner_kind, c.owner_name FROM _canonical c
                 WHERE (c.owner_kind = 'company' AND NOT EXISTS (SELECT 1 FROM companies WHERE name = c.owner_name AND deleted_at IS NULL))
                    OR (c.owner_kind = 'client'  AND NOT EXISTS (SELECT 1 FROM clients   WHERE name = c.owner_name AND deleted_at IS NULL))
                 ORDER BY 1, 2 LOOP
            IF r.owner_kind = 'company' THEN
                RAISE EXCEPTION '000213: 公司「%」不存在，无法确定职场归属', r.owner_name;
            END IF;
            RAISE EXCEPTION '000213: 客户「%」不存在，无法确定职场归属', r.owner_name;
        END LOOP;
    END IF;
END $$;

-- ============================================================================
-- 5. 报告：将被移除的职场若仍被员工 / Offer 引用，先提示（软删不会破坏外键，但需人工确认）
-- ============================================================================

DO $$
DECLARE r record;
BEGIN
    FOR r IN
        SELECT w.name, w.type, w.company_id,
               (SELECT count(*) FROM employees e WHERE e.workplace_id = w.id AND e.deleted_at IS NULL) AS emp,
               (SELECT count(*) FROM offers o WHERE o.workplace_id = w.id) AS ofr
        FROM workplaces w
        WHERE w.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM _canonical c WHERE text_key(c.name) = text_key(w.name))
        ORDER BY w.id
    LOOP
        IF r.emp > 0 OR r.ofr > 0 THEN
            RAISE WARNING '000213: 职场「%」(type=%) 不在权威清单内，但仍有 % 名员工 / % 份 Offer 引用，请人工确认',
                r.name, r.type, r.emp, r.ofr;
        END IF;
    END LOOP;
END $$;

-- ============================================================================
-- 6. 同名职场合并：保 id 最小者，引用先改道
--    （现有重名：无锡-天鹅座 / 北京-首开Long街 / 成都-华润大厦 / 杭州-绿地中央广场）
-- ============================================================================

UPDATE employees e
SET workplace_id = s.keep_id, updated_at = NOW()
FROM workplaces w
JOIN (SELECT text_key(name) k, min(id) keep_id
      FROM workplaces WHERE deleted_at IS NULL GROUP BY 1 HAVING count(*) > 1) s
  ON s.k = text_key(w.name)
WHERE e.workplace_id = w.id
  AND w.deleted_at IS NULL
  AND w.id <> s.keep_id;

UPDATE offers o
SET workplace_id = s.keep_id, updated_at = NOW()
FROM workplaces w
JOIN (SELECT text_key(name) k, min(id) keep_id
      FROM workplaces WHERE deleted_at IS NULL GROUP BY 1 HAVING count(*) > 1) s
  ON s.k = text_key(w.name)
WHERE o.workplace_id = w.id
  AND w.deleted_at IS NULL
  AND w.id <> s.keep_id;

UPDATE workplaces w
SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
FROM (SELECT text_key(name) k, min(id) keep_id
      FROM workplaces WHERE deleted_at IS NULL GROUP BY 1 HAVING count(*) > 1) s
WHERE w.deleted_at IS NULL AND text_key(w.name) = s.k AND w.id <> s.keep_id;

-- ============================================================================
-- 7. 软删不在权威清单内的职场
--    实测这些是从管控表「办公场所」列误导入的客户现场驻点（润美大厦 / 数字山谷 / 湾流大厦 /
--    同道猎聘大厦 / 橙色时光大厦 / 绿地中央广场），生产库 0 名员工引用。
--    ⚠️ 若报告出仍有引用，先停下来确认，再执行本段。
-- ============================================================================

UPDATE workplaces w
SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
WHERE w.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM _canonical)
  AND NOT EXISTS (SELECT 1 FROM _canonical c WHERE text_key(c.name) = text_key(w.name));

-- ============================================================================
-- 8. 补齐清单中缺失的职场
-- ============================================================================

INSERT INTO workplaces (company_id, client_id, name, address, type, is_active)
SELECT co.id, cl.id, c.name, c.address, c.type, TRUE
FROM _canonical c
LEFT JOIN companies co ON c.owner_kind = 'company' AND co.name = c.owner_name AND co.deleted_at IS NULL
LEFT JOIN clients   cl ON c.owner_kind = 'client'  AND cl.name  = c.owner_name AND cl.deleted_at IS NULL
WHERE NOT EXISTS (
    SELECT 1 FROM workplaces w WHERE w.deleted_at IS NULL AND text_key(w.name) = text_key(c.name)
);

-- ============================================================================
-- 9. 按权威清单修正类型 / 归属 / 地址
--    现有数据里 4 处与惠文的表不一致，这里一律以表为准：
--      常州-创研港        isv/盛世云图  -> own/程耀
--      西安-泰华金贸国际  isv/盛世云图  -> own/盛世云图
--      杭州-西溪首座B2    own/盛世云图  -> isv/独创时代
--      北京-天空之城      地址           -> 天空之城A、B座
-- ============================================================================

UPDATE workplaces w
SET type       = c.type,
    company_id = co.id,
    client_id  = cl.id,
    address    = c.address,
    is_active  = TRUE,
    updated_at = NOW()
FROM _canonical c
LEFT JOIN companies co ON c.owner_kind = 'company' AND co.name = c.owner_name AND co.deleted_at IS NULL
LEFT JOIN clients   cl ON c.owner_kind = 'client'  AND cl.name  = c.owner_name AND cl.deleted_at IS NULL
WHERE w.deleted_at IS NULL
  AND text_key(w.name) = text_key(c.name)
  AND (w.type IS DISTINCT FROM c.type
    OR w.company_id IS DISTINCT FROM co.id
    OR w.client_id  IS DISTINCT FROM cl.id
    OR w.address    IS DISTINCT FROM c.address);

-- ============================================================================
-- 10. 建解耦后的职场外键（旧约束已在第 1b 段删掉，这里只校验职场存在）
-- ============================================================================

ALTER TABLE employees
    ADD CONSTRAINT fk_employees_workplace
    FOREIGN KEY (workplace_id) REFERENCES workplaces(id);

ALTER TABLE offers
    ADD CONSTRAINT fk_offers_workplace
    FOREIGN KEY (workplace_id) REFERENCES workplaces(id);

-- ============================================================================
-- 11. 归属约束 + 全局唯一名称
--     约束只约束「在职」职场：软删的历史行保留原样，不受归属规则限制。
-- ============================================================================

ALTER TABLE workplaces
    ADD CONSTRAINT chk_workplaces_owner CHECK (
        deleted_at IS NOT NULL
        OR (type IN ('own', 'isv') AND company_id IS NOT NULL AND client_id IS NULL)
        OR (type = 'onsite' AND client_id IS NOT NULL AND company_id IS NULL)
    );

DROP INDEX IF EXISTS idx_workplaces_company_name_unique;

CREATE UNIQUE INDEX uq_workplaces_name_key
    ON workplaces (text_key(name)) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_workplaces_client
    ON workplaces (client_id) WHERE deleted_at IS NULL;

-- ============================================================================
-- 12. 回填 employees.workplace_id / base_city（本次留空，数据单独补）
--     本地库 315 名员工 workplace_id / base_city 原本全为空，纯增量。
--     生产快照 625 人里 453 人已有职场，172 人待补 —— 这批数据要从管控表来，不属于本迁移。
--     生成方式：用脚本把「工号 -> 职场名 / 城市」导成下面的 VALUES 列表再落库，不要手写。
--     注意：管控表里「办公场所」是客户驻点的员工，多数不在权威 12 条之内，不要硬套。
-- ============================================================================

CREATE TEMP TABLE _emp_workplace (
    employee_no    TEXT PRIMARY KEY,
    workplace_name TEXT,
    base_city      TEXT
) ON COMMIT DROP;

-- 全量数据未就绪：这里故意不写任何行，下面的 UPDATE 因而不会改动任何员工
-- INSERT INTO _emp_workplace (employee_no, workplace_name, base_city) VALUES
--     ('工号', '职场名', '城市');

UPDATE employees e
SET workplace_id = w.id,
    base_city    = COALESCE(NULLIF(btrim(b.base_city), ''), e.base_city),
    updated_at   = NOW()
FROM _emp_workplace b
JOIN workplaces w
    ON text_key(w.name) = text_key(b.workplace_name)
   AND w.deleted_at IS NULL
   AND w.is_active
WHERE e.employee_no = b.employee_no
  AND e.deleted_at IS NULL;

DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT b.employee_no, b.workplace_name
             FROM _emp_workplace b
             WHERE NOT EXISTS (SELECT 1 FROM workplaces w
                               WHERE w.deleted_at IS NULL AND text_key(w.name) = text_key(b.workplace_name))
             ORDER BY b.employee_no LOOP
        RAISE NOTICE '000213: 工号 % 的职场 "%" 不在权威清单内，未回填', r.employee_no, r.workplace_name;
    END LOOP;
END $$;

-- ============================================================================
-- 13. 收尾自检：在职职场应恰好是权威清单的 12 条
-- ============================================================================

DO $$
DECLARE
    n_live    int;
    n_onsite  int;
    n_missing int;
    n_extra   int;
BEGIN
    SELECT count(*) INTO n_live   FROM workplaces WHERE deleted_at IS NULL;
    SELECT count(*) INTO n_onsite FROM workplaces WHERE deleted_at IS NULL AND type = 'onsite';
    SELECT count(*) INTO n_missing FROM _canonical c
        WHERE NOT EXISTS (SELECT 1 FROM workplaces w WHERE w.deleted_at IS NULL AND text_key(w.name) = text_key(c.name));
    SELECT count(*) INTO n_extra FROM workplaces w
        WHERE w.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM _canonical c WHERE text_key(c.name) = text_key(w.name));

    IF NOT EXISTS (SELECT 1 FROM _canonical) THEN
        RAISE NOTICE '000213: 新库，跳过职场清单自检（在职 % 条）', n_live;
        RETURN;
    END IF;

    RAISE NOTICE '000213: 在职职场 % 条（期望 12），其中 onsite % 条（期望 4），缺 % 条，多余 % 条',
        n_live, n_onsite, n_missing, n_extra;

    IF n_live <> 12 OR n_missing > 0 OR n_extra > 0 THEN
        RAISE EXCEPTION '000213: 职场清单未收敛到 12 条（实际 % 条），请检查上方 NOTICE', n_live;
    END IF;
END $$;
