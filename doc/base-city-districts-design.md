# Base 地 / 城市：从自由文本迁到「省-市」受控字典

状态：**第 1～7 步全部已实施**（字典表 + 数据集；员工/候选人/岗位/职场四处 `district_code`；前端 `CityField` 与四处表单、筛选、显示；职场省市 + 员工继承；报表/反馈页/导出用显示名）。**第 7 步之后又删掉了「常用城市清单」本身**（下面的 §10）：它没有消费方，只是自己在维护自己。决策已定：**存 id/code（不是名字）**、**省+市两级**、**保留「其他（手填）」**、**职场一起改成省+市+详细地址**。

## 1. 为什么改

- `base_cities`（migration 000048/000049）是一份**人工维护的建议清单**（115 城），`employees.base_city` 是自由文本且没有外键 —— 列表只喂建议，改名/停用不影响任何员工。
- 同一个「城市」概念在四处各存一份文本：`employees.base_city`(50)、`candidates.base_city`(64，来自简历录入/滚动导入；本仓库没有候选人表格导入)、`jobs.base_location`、`workplaces.address`（职场只有一行手填地址，没有省市）。
- 后果：筛选/匹配只能靠文本（`textkey` 忽略大小写与空白后的**精确相等**；人才库匹配用 `includes` 模糊），跨页面口径不统一，也无法按省汇总。
- 迁移所依赖的仅有的归一化是 `text_key()/text_clean()`（migration 000052），"杭州市" 与 "杭州" 在系统里是两个人。

## 2. 参考表 `districts`（已建，migration 000236）

```sql
CREATE TABLE districts (
    code        VARCHAR(6) PRIMARY KEY,   -- GB/T 2260 六位行政区划码
    name        VARCHAR(50)  NOT NULL,    -- 北京 / 杭州（去尾缀的短名）
    level       SMALLINT     NOT NULL,    -- 1 = 省/直辖市/特别行政区, 2 = 市
    parent_code VARCHAR(6) REFERENCES districts(code),  -- level 2 指向省
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at, updated_at, deleted_at
);
CREATE UNIQUE INDEX idx_districts_unique ON districts (parent_code, text_key(name)) WHERE deleted_at IS NULL;
```

- **主键就是区划码**（`code`），所以「存 code」是直接存这个键，不需要另加自增 id。
- 数据集：**34 个省级 + 342 个地级市**，生成一次、以一条 `INSERT` 写进 migration（不是运行时依赖）。
- **`en_name` 已有**（migration 000243）：英文界面显示的城市名，绝大多数是拼音（Hangzhou、Shijiazhuang），英文另有叫法的 19 个地名单独写（Hong Kong、Macao、Taiwan、Inner Mongolia、Tibet、Shaanxi、Xi'an、Lu'an、Hohhot、Urumqi、Lhasa、Harbin、Taipei、New Taipei、Taichung、Kaohsiung、Keelung、Hsinchu、Chiayi）；超过四个字的自治州/地区留空，界面回落中文。生成方式与例外表写在迁移头部。
- 直辖市（北京/天津/上海/重庆）与**香港/澳门**只有 level 1（允许只选到这一级）；**台湾有 9 个市级行**。
- 名称去尾缀：城市去「市」（石家庄市 → 石家庄），省级去省/市/自治区/特别行政区并连同民族修饰（内蒙古自治区 → 内蒙古、广西壮族自治区 → 广西）；**地区/自治州/盟 保留全名**（阿坝藏族羌族自治州、大兴安岭地区）。
- 同名不冲突：「吉林」既是省 220000 又是其下的市 220200，唯一性规则是 (parent_code, 名称)。

## 3. 四处字段怎么改（存 id，文本列留作「其他」）

| 位置 | 现在 | 改成 |
|---|---|---|
| `employees` | `base_city VARCHAR(50)` | `+ district_code VARCHAR(6) REFERENCES districts(code)`；`base_city` 保留为「其他（手填）」通道 |
| `candidates` | `base_city VARCHAR(64)` | 同上（`+ district_code`） |
| `jobs` | `base_location VARCHAR(…)` | `+ district_code`，`base_location` 保留为手填/降级 |
| `workplaces` | 只有 `address` | `+ district_code`（可指省或市）+ 现有 `address` 存详细地址 |

约束与显示：
- `CHECK (district_code IS NULL OR base_city IS NULL)` —— 两者互斥，避免两套真值。
- 展示名统一用 `COALESCE(d.name, e.base_city)`（省可选："浙江 / 杭州" 用 `/` 拼）；导出列仍是「Base 地」，值同展示名。
- 「未知」保持原样（文本），不判非法。

## 4. 迁移与回填

1. ✅ 建表 + 灌数据集（一条 `INSERT`，可重放；`make migrate-up/down` 可逆，见 §2）。
2. 把 `base_cities` 的 115 城认到字典里：**先在查询/接口层按 `text_key` 关联**（字典是真相，清单只是“本公司常用”的偏好）；若以后要把关联固化到列上，注意 `reset.sql` 会清空 `base_cities` 并只重放 `*_base_cities_seed.up.sql`，得同时把链接语句做成可重放的文件（现为第 7 步的事）。已验证：我们维护的 115 个城市全部能在字典里找到。
3. ✅ 四处文本列回填（员工/候选人/岗位；**职场不回填**——地址是自由文本）：`UPDATE … SET district_code = (SELECT code FROM districts d WHERE d.level = 2 AND text_key(d.name) = text_key(col))`，命中就写 code 并把文本列置 NULL；**未命中的保留文本**（= 其他/海外/别名），并输出一份未命中清单供人工确认。
4. 「杭州市」这类别名：只做能确定的映射（`杭州`+`市`/`Beijing`→`北京` 之类），其余进未命中清单，不猜。

## 5. 接口与前端

- `GET /api/districts` 返回整棵树（id/name/pinyin/level/parent_id，只含在用），前端缓存；选择控件用 antd `Cascader` + `changeOnSelect`（允许只选到省）。
- 四处请求体新增 `district_code`（与文本二选一）；响应同时给 `district_code`、`district_name`（已拼省）、`base_city`（其他文本）。
- 筛选：员工/候选人按 `district_code` 精确，且**选省含其所有市**（按码前缀）——这是改用码的主要收益。人才库匹配的 `city` 一项改为「同城，或候选人所在省与岗位所在省相同」。
- 报表/导出/列表列：显示名走 §3 的 `COALESCE`，表格排序按 `sort_order` 再按名称。
- 系统设置 →「Base 地」页：从「手打城市名 + 排序/启停」改为**城市字典的常用排序/启停**（`base_cities` 保留为「本公司常用城市」= 指向 `districts.id` 的偏好行：`sort_order`、`is_active`、`employee_count` 统计），不再允许手打名字（手填走员工表单的「其他」）。

## 6. 测试计划

- 后端 `internal/apitest`（集成，独立测试库）：districts 树 API；员工/候选人/岗位/职场带 `district_code` 的增改查；筛选「选省含所有市」；「其他（手填）」与 `district_code` 互斥被拒。
- Go 单测：`text_key` 回填匹配、展示名拼接（省/市、其他、未知）、匹配规则（job ↔ candidate 同城的判定）。
- 前端单测：`DistrictCascader`（只选省、拼音搜索、选「其他」出输入框）、四处表单与筛选的用例更新；`poolMatch` 城市权重单测。
- e2e：扩 `employees.spec.ts`（选省→市、只选省、其他手填、按省筛选含子级）、`candidates.spec.ts`（候选人城市与导入）、`workplaces.spec.ts`（省+市+详细地址）、`recruit-config.spec.ts`（岗位 Base 城市）。
- 门禁：`make test` + `make test-web` + 全量 e2e（测试库先 reset）。

## 7. 数据集与区划码（已定）

来源：[`mumuy/data_location`](https://github.com/mumuy/data_location)，**MIT 许可**（Copyright (c) 2024 Haole Zheng），其数据整理自民政部/国务院公告/国家统计局。

- **用法：只用它生成一次静态种子**（`list.json` 里取码尾 `0000` 的省级与尾 `00` 的市级），写进 migration；**运行时与依赖里都不出现它**。
- 再生成的办法写在 migration 头部注释里（取 list.json → 过滤两级 → 去尾缀 → 拼 `INSERT`）。
- 一点差异：该项目对港澳台自定编码（**台湾 = 830000**，GB/T 2260 是 710000），我们沿用它的码，以便以后继续从它更新；若要和外部系统对齐，另加一列 `gb_code` 即可，不动结构。

## 8. 提交切分（每步一提交，逐步可验证）

1. ✅ `districts` 表 + 数据集（34 省 + 342 市）+ 重放/回滚测试（`backend/internal/apitest/districts_migration_test.go`，含「每个市都有省、市码与省码同前两位、维护清单的 115 城全部能找到、同名唯一规则忽略大小写与空白」）
2. ✅ 后端：`GET /api/districts` + 员工 `district_code`（列/互斥约束/回填迁移 000237）+ 按省筛选 + apitest（含回填的 down/up 重放与生产形状数据）
3. ✅ 前端：`CityField`（省-市 Cascader + 「其他（手填）」+ 「未填」哨兵）+ 员工表单/批量调整/筛选/列显示（组件与页面测试、e2e 已更新并通过）
4. ✅ 候选人（表单/筛选/字典匹配）+ 岗位 Base 城市（同一次提交，与第 5 步共用错误码与文案）
5. ✅ 职场省市+详细地址 + 员工 Base 地默认继承职场的市
6. ✅ 报表/导出/反馈页：`district_name` 带出（`report`、`interview_public`）、漏斗导出与复制文本用显示名；人才库匹配的同城判定在第 4 步已落地
7. ✅ 设置页「常用城市」先改成指向字典的偏好（`district_code` 唯一、名字来自字典、PUT 只改排序/启停、旧行只可删），删掉无人读的 `GET /employees/base-cities`；随后该面板与 `base_cities` 表**整体删除**（见 §10）；文档见 `.claude/rules/frontend.md` 的「城市（Base 地）」与 `.claude/rules/backend.md` 的「参考数据与字典型字段」

## 10. 为什么最后又把「常用城市清单」删掉（migration 000242）

第 7 步把它改成了「指向字典的偏好」，但改完就看清了：**它没有任何消费方**——选城市的地方全部直接读字典，这份清单只有它自己的设置面板在读，也就是在为自己维护自己。于是连表一起删（`000242_drop_base_cities`，down 只恢复结构不恢复数据）。

顺便否掉了一个当时顺口提出的方案：**给 `districts` 加「常用排序 / 启停」两列**。理由：

- 「排序」在**手打城市名**的时代才是刚需（那时靠排序少打字）。现在是「省 → 市」两级点选 + 搜索，排序省的力气很小，代价却让参考数据表带上公司偏好（数据集刷新、环境同步都要带着走）。
- 「启停」**有害**：旧语义是「不要再建议这个城市」，而字典是事实来源——停用等于让某些员工无法如实登记 Base 地，只能退到「其他（手填）」，是在造错误数据。
- 唯一还站得住的需求是「各城市在册人数」，那是**报表**，该长在报表模块里，不该长在字典表上。

结论：**参考数据表不放公司偏好与业务统计**。真出现「每次都要在列表里找省」这类抱怨时，先做界面层的小事（选择器记住最近使用），并且要有真实反馈再动手。

## 9. 明确不做

- 不做区县（三级）；不改 `employee_count`/统计口径。**英文名已补上**：`districts.en_name`（000243）给字典，四条业务响应的 `district_name_en` 给每条记录（同一个 `district` 拼接函数，缺英文名回落中文名），前端 `CityName`/`cityLabel` 按界面语言取——英文界面从字典到列表全是英文城市名。
- 不动 `candidates`/`jobs` 之外的城市类文本（客户/项目无城市字段）。
