# Base 地 / 城市：从自由文本迁到「省-市」受控字典

状态：设计待批（未开始改代码）。决策已定：**存 id/code（不是名字）**、**省+市两级**、**保留「其他（手填）」**、**职场一起改成省+市+详细地址**。

## 1. 为什么改

- `base_cities`（migration 000048/000049）是一份**人工维护的建议清单**（115 城），`employees.base_city` 是自由文本且没有外键 —— 列表只喂建议，改名/停用不影响任何员工。
- 同一个「城市」概念在四处各存一份文本：`employees.base_city`(50)、`candidates.base_city`(64, Excel 导入列「Base 城市」)、`jobs.base_location`、`workplaces.address`（职场只有一行手填地址，没有省市）。
- 后果：筛选/匹配只能靠文本（`textkey` 忽略大小写与空白后的**精确相等**；人才库匹配用 `includes` 模糊），跨页面口径不统一，也无法按省汇总。
- 迁移所依赖的仅有的归一化是 `text_key()/text_clean()`（migration 000052），"杭州市" 与 "杭州" 在系统里是两个人。

## 2. 参考表 `districts`

```sql
CREATE TABLE districts (
    id          SERIAL PRIMARY KEY,
    code        VARCHAR(12),                 -- 国标行政区划码（见 §7，先留空）
    name        VARCHAR(50)  NOT NULL,       -- 北京 / 杭州
    pinyin      VARCHAR(50)  NOT NULL DEFAULT '',  -- beijing（搜索与排序）
    level       SMALLINT     NOT NULL,       -- 1 = 省/直辖市/特别行政区, 2 = 市
    parent_id   INTEGER REFERENCES districts(id),  -- level 2 指向省，level 1 为 NULL
    sort_order  INTEGER      NOT NULL DEFAULT 0,
    created_at, updated_at, deleted_at
);
CREATE UNIQUE INDEX idx_districts_unique ON districts (parent_id, text_key(name)) WHERE deleted_at IS NULL;
```

数据源：仓库内一份静态数据集（Go 源码里的 `[]District` 或 `districts_seed.json`，migration 灌进去），**不引第三方依赖**。内容 = 34 个省级（含港澳台）+ 地级市；直辖市与港澳台允许只选到 level 1。

## 3. 四处字段怎么改（存 id，文本列留作「其他」）

| 位置 | 现在 | 改成 |
|---|---|---|
| `employees` | `base_city VARCHAR(50)` | `+ district_id INTEGER REFERENCES districts(id)`；`base_city` 保留为「其他（手填）」通道 |
| `candidates` | `base_city VARCHAR(64)` | 同上（`+ district_id`） |
| `jobs` | `base_location VARCHAR(…)` | `+ district_id`，`base_location` 保留为手填/降级 |
| `workplaces` | 只有 `address` | `+ district_id`（可指省或市）+ 现有 `address` 存详细地址 |

约束与显示：
- `CHECK (district_id IS NULL OR base_city IS NULL)` —— 两者互斥，避免两套真值。
- 展示名统一用 `COALESCE(d.name, e.base_city)`（省可选："浙江 / 杭州" 用 `/` 拼）；导出列仍是「Base 地」，值同展示名。
- 「未知」保持原样（文本），不判非法。

## 4. 迁移与回填

1. 建表 + 灌数据集（幂等，`make migrate-up/down` 可逆）。
2. 把 `base_cities` 的 115 城按名字匹配到 `districts`，为每个城定 `parent_id`（省）。匹配不到的（如有）记入迁移日志注释。
3. 四处文本列回填：`UPDATE … SET district_id = (SELECT id FROM districts d WHERE d.level = 2 AND text_key(d.name) = text_key(col))`，命中就写 id 并把文本列置 NULL；**未命中的保留文本**（= 其他/海外/别名），并输出一份未命中清单供人工确认。
4. 「杭州市」这类别名：只做能确定的映射（`杭州`+`市`/`Beijing`→`北京` 之类），其余进未命中清单，不猜。

## 5. 接口与前端

- `GET /api/districts` 返回整棵树（id/name/pinyin/level/parent_id，只含在用），前端缓存；选择控件用 antd `Cascader` + `changeOnSelect`（允许只选到省）。
- 四处请求体新增 `district_id`（与文本二选一）；响应同时给 `district_id`、`district_name`（已拼省）、`base_city`（其他文本）。
- 筛选：员工/候选人按 `district_id` 精确，且**选省含其所有市**（子查询）——这是改用 id 的主要收益。人才库匹配的 `city` 一项改为「district 相同，或候选人 district 的省市与岗位一致」。
- 报表/导出/列表列：显示名走 §3 的 `COALESCE`，表格排序按 `sort_order` 再按名称。
- 系统设置 →「Base 地」页：从「手打城市名 + 排序/启停」改为**城市字典的常用排序/启停**（`base_cities` 保留为「本公司常用城市」= 指向 `districts.id` 的偏好行：`sort_order`、`is_active`、`employee_count` 统计），不再允许手打名字（手填走员工表单的「其他」）。

## 6. 测试计划

- 后端 `internal/apitest`（集成，独立测试库）：districts 树 API；员工/候选人/岗位/职场带 `district_id` 的增改查；筛选「选省含所有市」；「其他（手填）」与 `district_id` 互斥被拒。
- Go 单测：`text_key` 回填匹配、展示名拼接（省/市、其他、未知）、匹配规则（job ↔ candidate 同城的判定）。
- 前端单测：`DistrictCascader`（只选省、拼音搜索、选「其他」出输入框）、四处表单与筛选的用例更新；`poolMatch` 城市权重单测。
- e2e：扩 `employees.spec.ts`（选省→市、只选省、其他手填、按省筛选含子级）、`candidates.spec.ts`（候选人城市与导入）、`workplaces.spec.ts`（省+市+详细地址）、`recruit-config.spec.ts`（岗位 Base 城市）。
- 门禁：`make test` + `make test-web` + 全量 e2e（测试库先 reset）。

## 7. 唯一需要你给的输入：国标行政区划码

我不会凭记忆编 6 位码（错码是静默的数据污染，且没有任何外部系统会立刻发现）。三种选择：

1. **你给我一份对照表**（省/市名 → 6 位码，CSV/JSON 都行），我把它灌进 `districts.code` 并写进数据集（推荐）。
2. 允许我引一个成熟的数据包（`china-division` 之类）**只用来生成一次静态数据集**，生成后不留在依赖里（需要过一遍依赖评审）。
3. 先不要国标码：`code` 列留空，主键用 `id`，等有权威数据再 `UPDATE` 一列（一次迁移，无结构变更）。

## 8. 提交切分（每步一提交，逐步可验证）

1. `districts` 表 + 数据集（34 省 + 地级市）+ `base_cities` 挂省 + 迁移测试
2. 后端：districts API + 员工 `district_id`（含回填迁移）+ 服务/仓库/apitest
3. 前端：`DistrictCascader` + 员工表单/批量调整/筛选
4. 候选人（表单/筛选/导入解析）+ 岗位 Base 城市
5. 职场省市+详细地址 + 员工 Base 地默认继承职场的市
6. 报表/导出/人才库匹配改用 districts 的显示名与同城判定
7. 设置页「城市字典」改造 + 文档（`.claude/rules/frontend.md`、`doc/antd-migration-conventions.md`、本文件的「已实施」小节）

## 9. 明确不做

- 不做区县（三级）；不改 `employee_count`/统计口径；不为英文界面编城市英文名（现状英文界面也是中文城市名，不是退化，后续可加 `en_name` 一列）。
- 不动 `candidates`/`jobs` 之外的城市类文本（客户/项目无城市字段）。
