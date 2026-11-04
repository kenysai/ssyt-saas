# 组织 / 项目 / 投入 分离 + 跨 BU 内部结算：设计

状态：待评审（未写代码）。

已确认的决定：
1. 任职历史**不回填、不导入**：上线后的调岗才产生历史；上线前一律视为"当前部门"。
2. 跨 BU **做内部结算**：按**职级标准单价**，**财务关账即生效**；关账后改历史投入，差额进下月调整。
3. 组织架构**以本地为准**：企业微信同步时由人确认负责人后写入本地；系统所有"负责人"判定只读本地数据。

## 一、现状问题（已读代码核实）

| # | 问题 | 位置 |
|---|---|---|
| 1 | 员工-部门只存当前值；`Update` 删除全部再重插，**不写审计** | `employee/service.go:711-740` |
| 2 | 报表按员工**当前主部门**归属历史月份；分配页按**当前任一部门**；两者口径不同 | `report/repository.go:34,153,395,538`；`AllocationListPage.tsx:178-187` |
| 3 | 月度计算只取**在职**员工，离职者从历史月份消失 | `allocation/repository.go:860` |
| 4 | 空闲/超配三套算法：月度算法（分段、补足 100）、仪表盘原始求和（忽略计划离场）、前端 `allocationState.ts` | `calculation.go:68-77`；`report/repository.go:250` |
| 5 | 项目 BU：`bu_id` 为空时回退到负责人当前部门；编辑时换负责人会覆盖 BU；部门删除/移动后可能指向非顶级部门 | `project/repository.go:411-445`；`ProjectListPage.tsx:261,279,985` |
| 6 | 项目页"快速指派"不带 `rebalance`，对已有项目的人**必然失败** | `ProjectListPage.tsx:732-745` vs `allocation/service.go:146-157` |
| 7 | 离职由前端 `Promise.allSettled` 依次释放投入、归还资产，非事务 | `EmployeeListPage.tsx:319-337` |
| 8 | 负责人三处：`departments.leader_id`、`department_leader`（企业微信文本）、`employee_departments.is_leader`；本地改部门会把 `is_leader` 重置为 false | `employee/service.go:736` |
| 9 | 数据范围只向下展开子部门；挂在子部门的 BU 负责人匹配不到本 BU 的 `bu_id` | `auth/repository.go:551-571` |
| 10 | `allocation_adjustments` 记录、审批后不进入任何计算；`monthly_allocation_snapshots`、`allocation_validation_runs`、`/recalculate` 为空壳 | `allocation/service.go:873` |

已确认的投入语义（保持不变）：`allocation_pct` 表示**一个人的时间怎么分**——重叠投入合计必须 = 100，单项目强制 100，月度计算不足 100 时补足。所以"人月"= 时间占比，"空闲"= 没有任何投入的天数。

## 二、业务口径（全系统统一）

| 数字 | 归属轴 | 依据 |
|---|---|---|
| 人数、利用率、空闲、离职率、人力成本 | **人员 BU**（供给方） | 当月任职记录（主部门 → 所属 BU） |
| 人月、客户份额、项目人数、产出 | **项目 BU**（需求方） | `projects.bu_id`（必填、人工指定） |
| 内部结算 | 两轴交叉 | 人员 BU ≠ 项目 BU 的投入人月 × 职级单价 |

"当月任职"取法：一个月内调岗，按**天数**拆分（与投入的分段计算一致），保证结算精确。

## 三、数据模型

### 3.1 任职记录 `employee_postings`（新）

| 字段 | 说明 |
|---|---|
| id, employee_id | FK employees |
| department_id | FK departments |
| is_primary | 是否主部门 |
| valid_from DATE NOT NULL | 生效日 |
| valid_to DATE NULL | 失效日（不含）；NULL = 当前有效 |
| source | `baseline` / `manual` / `wecom` / `import` |
| reason, created_by, created_at | 变更说明与操作人 |

- 约束：同一员工同一部门有效区间不重叠（排他约束 `daterange`）；同一员工任一天最多一个主部门。
- **基线（不回填历史）**：迁移时为每条现有 `employee_departments` 生成一条 `source='baseline'`，`valid_from = COALESCE(hire_date, 上线日)`。含义：上线前的历史全部视为"当前部门"，这是已接受的口径，不再追溯。
- `employee_departments` 保留为**当前视图**：所有写入入口（员工编辑、部门页调整、批量编辑、导入、企业微信审批、部门删除并迁移成员）改为调用同一个 `postings.Change(tx, employeeID, depts, primary, effectiveDate, source, reason)`，在同一事务里关闭旧记录、开新记录、重写当前视图、写审计。现有读当前部门的代码不用改。
- 生效日：界面默认今天，允许选过去日期（补录调岗），但不得早于该员工最近一次变更。生效日落在已关账月份时界面提示"差额将计入下月结算调整"（见第四节）。
- 排他约束需要 `btree_gist` 扩展；若生产库不便安装，改为在 `postings.Change` 里加行锁校验。
- `is_leader` 不再存在这张表里（见 3.2），修复问题 8 的重置。

### 3.2 负责人：以本地为准，收敛为一处

- 唯一事实：`departments.leader_id`（单人，现有字段）。BU 负责人 = BU 部门的 `leader_id`。
- 企业微信同步：部门审批时，`department_leader` 只作为**建议值**展示在审批界面，审批人确认后写入 `leader_id`；不确认则本地不变。`department_leader` 文本列保留作为同步原始值，**不再参与任何权限判定**。
- `employee_departments.is_leader`：由 `leader_id` 派生（或废弃）；`GetUserDepartmentIDs` 去掉对 `department_leader` 和 `is_leader` 的依赖，只认 `leader_id` + 成员关系。
- 一个部门多负责人：先不支持（与 `leader_id` 单值一致）；已确认只有一人，不建关联表。

### 3.3 部门类型

`departments.kind`：`bu` / `delivery` / `function`。
- BU 改为显式标记，不再靠"顶级部门"约定；`projects.bu_id` 校验改为 `kind='bu'`。迁移时把现有顶级部门标为 `bu`。
- `is_project_resource` 默认值由部门类型推出（`function` → false），个人仍可覆盖；现有值保留不动。

### 3.4 项目 BU

- 迁移：`bu_id` 为空的按现有规则（负责人主部门的 BU）补齐一次，无法推出的列出来人工处理，然后 `SET NOT NULL`。
  - 已删除的项目没有人能再为它指定 BU，值也不会再被读到，迁移直接给它第一个 BU，而不是停在一条人工处理不了的行上。
  - 外键由 `ON DELETE SET NULL` 改为 `RESTRICT`：BU 不会在项目脚下消失。
- 删除推算回退：列表筛选、显示、数据范围只读 `bu_id`。
- 前端：新建时给一次建议值；**编辑时换负责人不再改 BU**。
- 部门删除/移动：若导致项目的 `bu_id` 不再指向 `kind='bu'` 的部门，拒绝操作并列出受影响项目。
  - `kind` 上线前按"顶级部门 = BU"判定：删除、合并、移动到别的部门之下都返回 409 `DEPARTMENT_HAS_PROJECTS` 与项目数；顶级之间的排序不受影响。

### 3.5 统一月度计算 `allocation.MonthlyFacts`

所有数字（分配页、仪表盘、九张报表、内部结算）只从这一个函数取数，删除各处原始 `SUM(allocation_pct)`。

- 输入：月份（或单日）、数据范围。输出每行：员工、项目、天数加权占比、**当时的任职部门 → 人员 BU**、项目 BU、职级。
- 分段断点 = 投入的加入/离场/计划离场 **+ 任职变更日**；每段内的投入占比沿用现有算法（不足 100 补足）。
- 员工集合 = 当月有投入或当月在职的人，**包括之后已离职的人**（修复问题 3）。`is_project_resource` 只影响利用率的分母，不影响人月和结算。
- 两个派生口径，同一函数给出：
  - **人月** = 规范化后的占比 ÷ 100（现有定义）。
  - **状态**（某一天）= 当天原始合计：0 空闲 / <100 待重分配 / =100 正常 / >100 超配。仪表盘与分配页的"当前状态"改用它（含计划离场判断）。

## 四、内部结算

### 4.1 规则

- 结算对象：当月 `人员 BU ≠ 项目 BU` 的每一段投入。
- 金额 = 人月 × 该员工职级在当月的**标准单价**。**项目 BU（借入方）向人员 BU（借出方）支付**：借出方记内部收入，借入方记内部成本。
- 人员没有任职部门、或项目没有 BU 的行列为异常，**有异常的月份不能关账**。
- 首个结算月 = 上线当月，不追溯以前的月份。

### 4.2 数据

| 表 | 字段 | 说明 |
|---|---|---|
| `internal_rate_cards` | base_level, monthly_rate NUMERIC(12,2), valid_from DATE, created_by/at | 职级单价，只增不改；当月单价 = `valid_from <= 月初` 的最新一条 |
| `settlement_periods` | month DATE PK, status `draft`/`closed`, closed_by, closed_at | 每月一行 |
| `settlement_lines` | month, employee_id, project_id, supply_bu_id, demand_bu_id, base_level, manmonths NUMERIC(6,3), rate, amount NUMERIC(14,2), kind `regular`/`adjustment`, adjusts_month | 关账时固化；只增不改 |

- **草稿不落库**：未关账的月份每次打开都由 `MonthlyFacts` 实时计算，所以投入一改，草稿就跟着变。
- **关账**（财务，需 `settlement:manage`）：
  1. 前一个月必须已经关账（按月顺序关）。
  2. 把当月实时结果写成 `regular` 明细，固化当时的职级与单价。
  3. 对之前每个已关账月份重新计算，与已固化的明细（regular + 历次 adjustment）按 (员工, 项目, 借出 BU, 借入 BU) 比较，差额写成本月的 `adjustment` 明细，`adjusts_month` 记原月份。
  4. 在同一事务里把状态改为 `closed`。
- 职级没有历史记录：未关账时取当前职级；关账时固化在明细里，之后再改职级不影响已关账月份。这符合"不背历史债"。
- 关账后的月份**不能反关账**；要更正，就改投入数据，差额自动在下次关账时进入调整。

### 4.3 界面

- 菜单"报表 → 经营视角"下新增**内部结算**：
  - 月份选择与状态；按 BU 对 BU 汇总的矩阵（行：借出方，列：借入方）；点开看明细（人、项目、人月、单价、金额）。
  - 调整明细单独分组，并标出原月份。
  - 异常列表，带去修正的链接（员工任职、项目 BU）。
  - 财务可看到"关账"按钮；可导出 Excel。
- **单价管理**：放在系统设置下，仅财务和管理员可编辑。

### 4.4 权限

| 权限 | 授予 | 范围 |
|---|---|---|
| `settlement:view` | finance、bu_leader、admin | bu_leader 只看借出方或借入方是本 BU 的明细 |
| `settlement:manage` | finance、admin | 管理单价、关账 |

明细只展示职级单价，不涉及个人薪资，所以 BU 负责人可以看借入人员的结算明细。

## 五、操作路径（入口按任务组织，写入只有一条路径）

| 任务 | 主入口 | 说明 |
|---|---|---|
| 入职 / 调岗 / 离职 | 员工 | 调岗时填生效日，写入任职记录；离职由**后端一个事务**完成：结束投入、归还资产、修改状态，并关闭任职记录 |
| 给项目配人、调人 | 项目 → 团队 | 加人、改比例、转项目、离场，都走 `JoinProjectDialog` / `RemoveAssignmentDialog`；"快速指派"改为打开 `JoinProjectDialog` |
| 盯空闲和到期 | 资源调度（由现在的"人员分配"页改造） | 按"当月所在部门"筛选；列出空闲、超配、30 天内到期的人；点进去用同一套弹窗处理 |
| 了解一个人 | 员工抽屉 | 新增"任职 + 投入"时间线（只读），附带快捷操作 |
| 看组织 | 部门 | 只放人员与任职信息，不放投入编辑 |
| 对账 | 报表 → 内部结算 | 见第四节 |

所有写投入的入口共用一个后端服务：新建员工、候选人转员工时生成投入，也改为调用 `JoinProject`。

菜单：组织（员工、部门）｜交付（客户、项目、资源调度、变更记录）｜报表（组织视角 / 经营视角 + 内部结算）。

## 六、数据权限（两个维度）

- **组织范围**（可以看谁的人事信息）：本人是某部门的 `leader_id` → 该部门及其所有子部门；本人只是成员 → 所在部门。去掉对 `department_leader` 文本的依赖。
- **项目范围**（可以看哪些项目的投入）：`bu_id` 在本人的 BU 集合里，或本人是项目负责人 / 项目经理。在这些项目上能看到所有成员的投入信息，包括借入人员，但看不到借入人员的人事和薪资信息。
- 修复问题 9：挂在子部门但被设为 BU 部门 `leader_id` 的人，可以看到整个 BU。

## 七、实施顺序（每步可单独验证、单独上线）

**P0：修错误（界面基本不动）**

1. ~~快速指派~~（已完成）：指派已打开 `JoinProjectDialog` 并固定项目，不再另开页面。
2. ~~离职原子化~~（已完成）：`POST /api/employees/:id/resign` 在一个事务里结束投入（写 leave 变更记录）、归还资产（写 unassign 事件）、改状态、写审计；离职日期之后才开始的投入直接 409 `EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT` 并回滚。
   - 已知未覆盖：前端弹窗只列 `status='active'` 的投入，后端结束所有未 left 的（planned/suspended 也结束）；并发"同时新增投入"没有额外保护；归还资产不校验资产权限（HR 操作）。
3. ~~项目 BU 必填~~（已完成）：`bu_id` 补齐后 `SET NOT NULL`、外键 `RESTRICT`；增删改与导入都必填，不再从负责人推算；换负责人不改 BU；筛选只读 `bu_id`。
   - 上线前需人工处理的：生产库有 5 个在存项目既无 BU 也无负责人（另有 2 个已删除项目由迁移自动填）。迁移会中止并列出它们。
4. 部门变更写审计（任职记录上线前的过渡措施）。

**P1：统一口径（内部结算的前提）**
5. 迁移：`employee_postings` 加基线；`departments.kind`；负责人收敛到 `leader_id`，企业微信审批改为"建议值 → 确认写入"。
6. 所有部门写入入口改走 `postings.Change`。
7. `MonthlyFacts` 加入任职断点；报表、仪表盘、分配页全部切换过来，包含离职人员。

**P2：内部结算**
8. 单价、结算期、明细三张表及权限的迁移。
9. 实时草稿计算、关账、调整差额。
10. 结算页面、单价管理、导出。

**P3：入口与清理**
11. 项目团队页签、员工时间线、资源调度页、菜单调整。
12. 数据权限拆成两个维度。
13. 清理：`allocation_adjustments` 由结算调整取代，前端没有页面在用，下线；删除 `monthly_allocation_snapshots`、`allocation_validation_runs`、`/recalculate`；拆出驻场档案（员工 × 客户：外部工号、对接人、导师、客户认证）。

## 八、测试计划（上线门禁）

- **单元**：`MonthlyFacts` 的分段：月中调岗、月中转项目、两者同一天、离职当月、计划离场；结算差额（关账后改投入 → 下月出调整，改两次只累计差额）；单价生效日选择。
- **API 集成**：任职变更（生效日校验、重叠拒绝、审计、当前视图一致）；企业微信审批负责人确认；项目 BU 必填与部门删除校验；关账顺序、有异常时拒绝关账、关账后不可重复关账；权限矩阵（finance / bu_leader 借出方、借入方 / manager / 无权限）。
- **E2E**：调岗 → 报表在调岗前后月份归属正确；跨 BU 配人 → 结算草稿出现 → 关账 → 修改投入 → 下月出现调整；快速指派给已有项目的人。
- **迁移**：`make test-db` 从零建库；用开发库副本跑 up/down，核对基线行数等于 `employee_departments` 行数。

## 已确认（第二轮）

1. 部门负责人**只有一人**，`leader_id` 单值即可，不建关联表。
2. 单价**只按职级**（6 档）。
3. BU 负责人**可以看到**单价表本身（只读；编辑仍仅财务和管理员）。
4. 已关账月份允许补录调岗：界面给出提示，差额进下月调整。

## 待你确认

（暂无）
