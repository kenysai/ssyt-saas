# 员工薪资管理 + 奖惩记录：设计

状态：待评审（未写代码）。已确认的决定：薪资写入用独立权限；奖惩单独权限并按数据范围；薪资旧数据迁成"入职薪资"记录；奖惩带类型/分类、金额、日期事由、附件。

## 现状

- 薪资只有 `employee_hr_profiles`（每人一行：salary / salary_frequency / effective_date / notes），**没有历史**，改一次覆盖一次。
- 读：`GET /employees/:id/hr-profile` 需要 `employee:view-salary`；写：同一个接口 `PUT`，handler 里额外要求 `employee:edit` 且数据范围 `all`（规则藏在代码里）。
- `own` 范围的用户一律看不到薪资。
- 招聘候选人转员工时会写 `employee_hr_profiles`（`recruit/employee_link_service.go` 调 `employee.UpsertHRProfileTx`）。
- 前端薪资只在员工抽屉里（`EmployeeListPage.tsx`，`canViewSalary`）。

## 一、薪资管理

### 数据

新表 `employee_salary_records`（只增不改，和"历史分配记录不能直接修改"的原则一致）：

| 字段 | 说明 |
|---|---|
| id, employee_id | 外键 employees，ON DELETE CASCADE |
| kind | `onboarding`（入职薪资）/ `adjustment`（调薪） |
| salary NUMERIC(12,2) NOT NULL, CHECK > 0 | 金额 |
| salary_frequency | monthly / annual / hourly（沿用现有校验） |
| effective_date DATE NOT NULL | 生效日期 |
| reason VARCHAR(500) | 调薪原因（转正、晋升、年度调薪……）自由文本 |
| created_by, created_at | 录入人和时间 |

- 约束：每人最多一条 `onboarding`（部分唯一索引）；同一员工同一 `effective_date` 不重复。
- **当前薪资** = 该员工 `effective_date <= 今天` 的最新一条；`effective_date` 在未来的记录显示为"待生效"。不存冗余的"当前薪资"列，避免两处不一致。
- **更正录入错误**：记录不提供编辑，提供删除（需 `employee:edit-salary`，写审计日志）+ 重新录入。理由：金额录错是真实场景，但不能静默改历史。（若你想要"只能追加不能删"，告诉我。）

### 迁移 `000218`

1. 建表和索引。
2. `employee_hr_profiles` 里 salary 不为空的行，迁成一条 `onboarding` 记录：effective_date 取原值，原值为空则取员工 `hire_date`，再空则取 `created_at::date`；reason 取原 notes。
3. `employee_hr_profiles` 表保留不删（down 迁移可回退）；之后不再写入它。`hr-profile` 接口保留，改为从新表读出"当前薪资"返回，**响应结构不变**，旧前端和测试不受影响；`PUT hr-profile` 保留为兼容入口，语义等同于追加一条记录（有 effective_date 则按它，否则报 400）——或者直接下线，见"待你确认"。
4. 招聘转员工改写新表（`onboarding` 记录）。

### 接口

| 方法 | 路径 | 权限 |
|---|---|---|
| GET | `/employees/:id/salary-records` | `employee:view-salary`，按数据范围，`own` 不可 |
| POST | `/employees/:id/salary-records` | `employee:edit-salary`，范围 `all` 或在自己部门子树内？见下 |
| DELETE | `/employees/:id/salary-records/:rid` | `employee:edit-salary` |

POST 校验：salary > 0（400）、频率合法、日期格式、`onboarding` 已存在则 409、同日期重复 409。所有写操作写审计日志（员工审计日志里一条，`field_name = salary_record`，remark 不含金额以外的敏感内容——金额本身是否进审计日志要定，见下）。

### 权限

- 新增 `employee:edit-salary`（parent `employee:view-salary`）。迁移里授予：**现在能写薪资的角色**——即同时拥有 `employee:edit` 且 `data_scope = all` 且有 `employee:view-salary` 的角色（admin、hr_director 等），这样上线后行为不变；不授给 hr（它本来就没有 view-salary）、finance、bu_leader、manager（只读）。
- handler 里删除"`employee:edit` + `scope == all`"的隐式规则，改成只认 `employee:edit-salary`；读仍按数据范围过滤。**写不再要求 `all` 范围**：谁被授予 edit-salary，就能在其数据范围内的员工上写。默认只授给全局角色，所以默认行为不变；若管理员给部门范围角色授予，则只能写本部门子树。
- 角色编辑器里该权限出现在员工分组下，依赖 `employee:view-salary`（沿用 parent_code）。

### 前端

员工抽屉的"薪资"区改为：**当前薪资**卡片（金额、周期、生效日期、"下次调薪待生效"提示）+ **薪资记录**时间线/表格（入职薪资标记、调薪幅度 +x%、原因、录入人）+ "调薪"按钮（有 `edit-salary` 才显示）→ 弹窗：新薪资、周期（默认沿用当前）、生效日期、原因。入职薪资在没有任何记录时用同一个弹窗录入（kind 由后端按"是否已有记录"决定，或前端明确传）。

## 二、奖惩记录

### 数据

`employee_discipline_records`：

| 字段 | 说明 |
|---|---|
| id, employee_id | 外键 |
| kind | `reward` / `penalty` |
| category | 固定枚举。奖励：`commendation`嘉奖、`bonus`奖金、`honor`荣誉；处罚：`notice`通报批评、`warning`警告、`demerit`记过、`fine`罚款、`other`其他。分类必须与 kind 匹配（400）|
| amount NUMERIC(12,2) NULL, CHECK >= 0 | 奖金/罚款金额，可空，仅记录，不对接工资 |
| occurred_on DATE NOT NULL | 发生日期（不能晚于今天 +0？允许录未来日期 → 否，校验不晚于今天） |
| reason TEXT NOT NULL, ≤ 2000 | 事由 |
| created_by, created_at | |

附件表 `employee_discipline_attachments`：record_id、file_name、content_type、size、存储路径、uploaded_by、uploaded_at。限制：每条记录最多 5 个，单个 ≤ 10 MB，类型白名单（pdf、png、jpg、docx）。存储沿用招聘 intake 上传的方式（实现前我会读 `recruit` 的上传和存储代码并复用同一机制，而不另起一套）；下载接口带权限校验，不暴露静态路径。

### 接口

| 方法 | 路径 | 权限 |
|---|---|---|
| GET | `/employees/:id/discipline-records` | `employee:view-discipline` + 数据范围 |
| POST | `/employees/:id/discipline-records` | `employee:edit-discipline` + 数据范围 |
| DELETE | `/employees/:id/discipline-records/:rid` | `employee:edit-discipline` + 数据范围（同薪资，不提供编辑，更正 = 删除重录并留审计）|
| POST/GET/DELETE | `.../:rid/attachments[/:aid]` | 同上 |
| GET | `/discipline-records`（可选，跨员工汇总查看，按日期/类型/部门筛选）| `employee:view-discipline` |

范围 `own` 不可看他人的；**员工本人是否能看自己的奖惩**：默认不能（避免 own 范围角色经此泄露）。

### 权限

- 新增 `employee:view-discipline`（parent `employee:view`）、`employee:edit-discipline`（parent `employee:view-discipline`）。
- 默认授予：admin、hr_director、hr：view + edit（全局范围）；manager、bu_leader：view + edit（自己部门子树，由其 `data_scope = department` 自然限制）；finance：不授予。
- 员工敏感程度类似薪资：`employee:view` 的员工列表/详情响应里**不带**奖惩，只有专门接口返回。

### 前端

员工抽屉新增"奖惩"分区（需 view-discipline）：按日期倒序的列表（类型彩色 Chip、分类、金额、事由、附件数、录入人）+ "新增奖惩"按钮（需 edit-discipline）→ 弹窗：类型、分类（随类型变化）、金额（可空）、日期、事由、附件上传。是否另做独立"奖惩汇总"页：本期不做，只留后端汇总接口的位置，需要时再加。

## 三、审计与隐私

- 薪资和奖惩的新增/删除都写审计日志（`audit` 模块的分类需要补 `salary_record`、`discipline_record` 两个 field，见 `pkg/audit/classify.go`）。
- 审计日志里**不记录金额明文**，只记"新增调薪记录 #id"，避免有 `employee:view` 的人通过审计日志间接读到薪资（需要确认现有审计查看接口的权限范围后定）。
- 删除员工（软删除）后，两类记录随员工隐藏；`ON DELETE CASCADE` 只在硬删除时触发。

## 四、测试计划（上线门禁）

- **API 集成**：薪资——入职薪资唯一（409）、调薪追加、当前薪资取生效日≤今天最新、未来日期待生效、金额 ≤0 → 400、非法周期/日期 → 400、删除、旧 `hr-profile` 响应兼容、迁移后从旧表搬过去的数据正确；奖惩——kind/category 不匹配 400、金额负数 400、日期晚于今天 400、附件数量/大小/类型限制；**权限矩阵**——admin / hr_director / hr / manager（部门范围，越出部门 404）/ bu_leader / finance / 无权限用户（401/403）× 薪资读写、奖惩读写；`own` 范围不可读。
- **单元**：当前薪资计算（含同日、未来日期）、分类与 kind 校验。
- **组件（Vitest）**：薪资记录区（有/无 edit 权限的按钮显隐）、调薪弹窗校验、奖惩弹窗分类联动。
- **E2E**：录入入职薪资 → 调薪 → 当前薪资变化；录入处罚并上传附件、列表可见；hr 身份看不到薪资区但能看奖惩；finance 反之。
- 迁移：`make test-db` 从零建库；用带旧薪资数据的库跑 up/down。

## 五、实施顺序（每步可独立验证）

1. 迁移 000218（薪资表+数据迁移+权限）→ `make test-db`
2. 薪资后端（repo/service/handler/routes、`hr-profile` 兼容、招聘转员工改写）+ API 测试
3. 薪资前端 + 组件测试
4. 迁移 000219（奖惩表+权限）+ 奖惩后端 + API 测试
5. 奖惩前端（含附件）+ 测试
6. 审计分类、角色编辑器文案、E2E、`make test-all`

## 待你确认

1. **旧 `PUT /hr-profile`**：保留为兼容入口，还是直接下线？（我倾向下线，前端是唯一调用方，一起改掉；招聘侧改调新表。）
2. **更正方式**：薪资/奖惩记录"可删除重录"，还是"只能追加、不能删"？
3. **审计里不记金额**：同意吗？
4. **奖惩汇总页**：本期不做，同意吗？
5. **员工本人看自己的薪资/奖惩**：本期都不开放，同意吗？
6. **manager / bu_leader 看写奖惩**：默认授予是否符合你们的管理方式？（也可以先只给 hr 系，之后在角色编辑器里按需开。）
