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
- `employee_departments` 保留为**当前视图**：所有写入入口改为调用同一个 `posting.Apply(tx, Change{...})`，在同一事务里关闭旧记录、开新记录、重写当前视图。现有读当前部门的代码不用改。
  - **已落地（迁移 `000223` + `internal/modules/posting`）**：`Apply` 收下"变更后的完整部门集合"（不是差集）、主部门、生效日、来源与原因，先关后开（排他约束不能同时看到两条开区间，也不能看到两个主部门），然后重写视图。入口全部改完：员工新建（并进了创建事务，以前是提交后补写）、员工编辑、单条加入/移出、部门合并、企业微信同步、导入（走新建/编辑，自动覆盖）。
  - **无变化即不写**：集合与主部门都相同则整笔跳过。企业微信每几分钟同步一次，没有这条它会天天写记录。
  - 同一天加入又移出 → 删行而不是留一条空区间：那天他本来就不在这个部门。
  - 主部门变化而部门不变 → 在生效日把记录切成两段（前段是"曾是主部门"，后段不是）。不原地改历史。
  - 表里**不存在** `is_leader`（见 3.2）；`employee_departments.is_leader` 已随之删除，负责人只有 `departments.leader_id` 一处。
  - 审计仍在各入口写（`employee_audit_logs` / 部门审计事件），没有搬进 `Apply`：两者口径不同，一是"谁改了什么"，一是"哪天在哪个部门"，混在一起会让记录表带上人名。
- 生效日：界面默认今天（编辑员工时可补录，新建用入职日；单条加入/移出仍用今天）。规则已定并测：
  - 不得晚于今天（已有记录之后）：未来日期是计划不是变更，当前视图会立刻说谎。**第一条记录例外**——下月入职的人从下月那天开始。
  - 不得早于记录起点：早于它一律记在记录第一天。含义就是"他从入职那天起就是这个部门"，下月入职的人被提前调整分配也是这个口径（不会把用工时间提前到今天）。
  - 不得落在已记录的两个变更之间：那会让同一天有两种说法，拒绝（`REQUEST_FIELD_INVALID`，`field: effective_date`）而不是猜一个。
  - ~~生效日落在已关账月份时界面提示"差额将计入下月结算调整"~~（已做，见第四节）：编辑员工时按所选生效日查 `GET /api/settlement/closed-through`（最新已关账月份 `YYYY-MM`，只读 `MAX(month)`，不触发定价），月份不晚于它就把字段提示换成"{{month}} 已关账：这次变更照常记录，差额将计入下月结算调整"。偏差：提示只给有 `settlement:view` 的人看——这句话讲的是他们打不开的那张页面，没有权限的人看到它只会多一个疑问；因此规则的另一半在服务端：不拦、照写，差额由下一次关账写成调整行。
- 排他约束用 `btree_gist`（`daterange` 的等值比较），迁移里 `CREATE EXTENSION IF NOT EXISTS btree_gist`：两个库的 `dgt` 都是镜像的超级用户，实测可用。

### 3.2 负责人：以本地为准，收敛为一处

- 唯一事实：`departments.leader_id`（单人，现有字段）。BU 负责人 = BU 部门的 `leader_id`。
- 企业微信同步：部门审批时，`department_leader` 只作为**建议值**展示在审批界面，审批人确认后写入 `leader_id`；不确认则本地不变。`department_leader` 文本列保留作为同步原始值，**不再参与任何权限判定**。
- `employee_departments.is_leader`：**已删列**（迁移 `000227`）。它是"谁负责这个部门"的第三份答案，既不参与权限判定也没有任何界面在读，只会和 `leader_id` 各自漂移；`postings.Change` 因此只带部门集合与主部门。
- 一个部门多负责人：先不支持（与 `leader_id` 单值一致）；已确认只有一人，不建关联表。

### 3.3 部门类型

`departments.kind`：`bu` / `delivery` / `function`。（已按下面这条落地，见第七节第 5 项）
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

### 3.5 统一月度计算 `allocation.MonthlyFacts`（已落地）

月度数字（分配页、人月报表、产能/超载、内部结算的输入）只从 `CalculateMonthlyAllocation` 取数，不再各处自己 `SUM(allocation_pct)`。

- 输出每行 `Fact{员工, 项目, 部门, 占比}`：占比是该月内的**归一化**占比（与页面一致），部门是那一行所属时段的部门。人员 BU、职级留到第 8 项（结算真正需要时再加，`EmployeeInfo` 不预存）。
- 分段断点 = 投入的加入/离场/计划离场 **+ 主部门任职变更日**；每段内的占比沿用现有算法（不足 100 补足）。部门边界不改变任何数字（同月内调岗，合计仍是 100），只改变这一行记在哪个部门。
- 月报归属 = **月末那一天的主部门**（不是今天的）：`employee_postings` 里覆盖月末的那条；当月一条都没有则记为空部门，不去猜。
- 员工集合 = [入职日, 离职日) 与月份相交的人，**包括之后已离职的人**（修复问题 3）。`is_project_resource` 只影响利用率的分母，不影响人月。
- **某一天的状态**（超配 / 空闲 / 待重分配）由 `allocation.StateOf` 判一次：`/api/allocations/monthly` 的每行带 `today_state`（范围含今天时才带），仪表盘的三个数字由同一个 `ListStatusOn` 数出来，分配页 `?state=` 只按 `today_state` 过滤。页面上不再有第二套判定。
- 报表仍是 SQL（结构不动），但"某天持有投入"与"某天在职"各自只有一处定义：`allocation.HeldOn` / `EmployedOn`，与 Go 端 `isAssignmentActiveInDateRange`、`ListEmployeesForMonths` 的同一天判定逐条对齐（见 3.1 的日期语义）。

## 四、内部结算

### 4.1 规则

- 结算对象：当月 `人员 BU ≠ 项目 BU` 的每一段投入。
- 金额 = 人月 × 该员工职级在当月的**标准单价**。**项目 BU（借入方）向人员 BU（借出方）支付**：借出方记内部收入，借入方记内部成本。
- 人员没有任职部门、或项目没有 BU 的行列为异常，**有异常的月份不能关账**。
- 首个结算月 = 上线当月，不追溯以前的月份。
  已落地：`settlement.LaunchMonth`（默认 `2026-11`，迁移与页面都在这个月上线）。早于它的月份照样能看见草稿金额——那个月本来会花多少钱是诚实的数字——但视图给出 `blocked_reason: before_launch`，关账返回 409 `SETTLEMENT_BEFORE_LAUNCH`（带 `month` 与最早可关的 `first`），一行都不写。测试套件要结算比上线更早的月份（那是唯一没有被别的用例数据碰过的月份），所以 `SETTLEMENT_LAUNCH_MONTH` 可以把它前移：E2E 用 `2023-01`（`scripts/test-backend.sh`），API 套件的 `TestMain` 直接改这个变量。生产不设这个变量，拿到的是严格的那个默认值。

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
- **单价已落地（迁移 `000225`）**：单价按"只增不改"实现——同职级同一天唯一，新的一条必须严格晚于该职级最新一条，两个写入者靠 `pg_advisory_xact_lock(职级)` 串行化，所以回填不了历史价。
- **关账已落地（迁移 `000226` + `internal/modules/settlement`）**：`GET /api/settlement/months/:month` 是草稿与已关账的同一个视图，`POST /api/settlement/months/:month/close` 在一个事务里写当月 `regular`、各已关账月的差额 `adjustment`、最后写 `settlement_periods` 一行；`pg_advisory_xact_lock(月份)` 让两个关账者不会同时通过，`settlement_lines` 上的唯一键挡住重复写同一笔差额。
  - 重算已关账月时，老键（那个月已经有行）用**它自己固化的职级与单价**，新键（月关闭之后才出现的投入）用当月单价：单价只增不改且 `valid_from` 严格向后，"当月单价"事后不可能变，所以两种取法都不会改写已关账月份。
  - 重算遇到异常同样拦截本次关账，异常行带原月份——钱不会静默消失，要去改组织数据。
  - 已关账月份的视图只读 `month = 该月`：调整属于写下它的那个月，`adjusts_month` 只用于比较。
  - 关账事务里不重新取数：固化的是关账人当时看到的数字。期间别人改了投入，就变成下个月的一条调整——这正是设计要的安全网。
  - 今天只会写 `closed` 的 `settlement_periods`：草稿不落库，`status` 列留给以后。
- 关账后的月份**不能反关账**；要更正，就改投入数据，差额自动在下次关账时进入调整。

### 4.3 界面

菜单"报表 → 经营视角"下新增**内部结算**（`/reports/settlement`，`settlement:view` 可进）：
- 顶部选月份（`type="month"`，默认当月），旁边是状态（草稿 / 已关账 + 关账人与时间），再往右是格式选择、导出、刷新、关账。
- 按 BU 对 BU 汇总的矩阵：行是借出方、列是借入方，同一对只出现一次，带行/列/总计；空单元格显示 `-`。
- 明细（人、项目、人月、单价、金额）与调整明细分开列表，调整行标出原月份。
- 早于内部结算开始月份的那一月显示一条说明（`blocked_reason: before_launch`），关账按钮禁用：那个月不参与结算。
- 异常列表，每条带去修正的链接（`no_department`/`no_supply_bu` → 员工、`project_missing`/`project_without_bu` → 项目、`no_level`/`no_rate` → 系统设置 → 职级单价）。有异常时关账按钮禁用，并说明有几条要处理；看不到全部异常的 BU 负责人看到的是"本月有异常，处理完才能关账"，不会显示成"0 条"。
- 关账按钮只给 `settlement:manage`，点击后二次确认（标题带月份），成功后列表就地刷新成已关账。

已落地记录：
- 页面用 `ListPageShell` 而不是 `ReportLayout`——`ReportLayout` 没有放关账按钮的额外槽位。表格用普通 MUI `Table`（行数少、文档式分段）。
- 矩阵用**可见的全部明细**（regular + adjustment）汇总，回答"这个月谁付谁"；后端 `total` 同样是可见行之和。
- 不做矩阵单元格点击过滤、不做明细抽屉：先要能把月份看懂。
- **已关账到哪个月**：`GET /api/settlement/closed-through` → `{"closed_through": "YYYY-MM"}`（一个月都没关过时为空串），`settlement:view` 即可读。它只回答一个标签，所以不定价、不看权限范围（月份不是谁的钱），员工编辑页的生效日提示是它唯一的读者。
- **导出**：`GET /api/settlement/months/:month/export?format=xlsx|csv`（默认 xlsx），内容就是明细行（含"类型/原月份"两列），不带异常——异常是待办清单，没有金额。复用 `report` 包的 `Table`/`BuildXLSX`/`BuildCSV` 与 `REPORT_FORMAT_UNSUPPORTED`，所以两个导出对错误格式的回答一致；文件按读者权限过滤（BU 负责人导出的只有自己那一侧的行）。GET 不需要审计动词，只写 `Cache-Control: no-store`。
- **单价管理**：放在系统设置下，仅财务和管理员可编辑。已落地：系统设置 → 职级单价（`settlement:manage` 才能新增，`settlement:view` 只读）；财务这个角色因此拿到了系统设置菜单，用户与角色两项只给管理员。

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
| 盯空闲和到期 | 资源调度（由现在的"人员分配"页改造） | 按"当月所在部门"筛选；列出空闲、超配、30 天内到期的人；点进去用同一套弹窗处理。已落地，偏差：不做"30 天内到期"（见 §七 11） |
| 了解一个人 | 员工抽屉 | 新增"任职 + 投入"时间线（只读），附带快捷操作 |
| 看组织 | 部门 | 只放人员与任职信息，不放投入编辑 |
| 对账 | 报表 → 内部结算 | 见第四节 |

所有写投入的入口共用一个后端服务：新建员工、候选人转员工时生成投入，也改为调用 `JoinProject`。

菜单：组织（员工、部门）｜交付（客户、项目、资源调度、变更记录）｜报表（组织视角 / 经营视角 + 内部结算）。

## 六、数据权限（两个维度）

- **组织范围**（可以看谁的人事信息）：本人是某部门的 `leader_id` → 该部门及其所有子部门；本人只是成员 → 所在部门。去掉对 `department_leader` 文本的依赖。
- **项目范围**（可以看哪些项目的投入）：`bu_id` 在本人的 BU 集合里，或本人是项目负责人 / 项目经理。在这些项目上能看到所有成员的投入信息，包括借入人员，但看不到借入人员的人事和薪资信息。
- 修复问题 9：挂在子部门但被设为 BU 部门 `leader_id` 的人，可以看到整个 BU。
- 实现设计（两个谓词、端点矩阵、上线步骤、生产影响核算）：`doc/data-scope-design.md`。

## 七、实施顺序（每步可单独验证、单独上线）

**P0：修错误（界面基本不动）**

1. ~~快速指派~~（已完成）：指派已打开 `JoinProjectDialog` 并固定项目，不再另开页面。
2. ~~离职原子化~~（已完成）：`POST /api/employees/:id/resign` 在一个事务里结束投入（写 leave 变更记录）、归还资产（写 unassign 事件）、改状态、写审计；离职日期之后才开始的投入直接 409 `EMPLOYEE_RESIGN_FUTURE_ASSIGNMENT` 并回滚。
   - ~~前端弹窗只列 `status='active'` 的投入，而后端结束所有未 left 的（planned/suspended 也结束）~~（已修）：弹窗改为取这个人的全部投入（不传 `status`，后端只在给了过滤时才按状态筛），列出 `status <> 'left'` 的那些，非 active 的带一枚状态芯片（`allocation.status.planned`「计划入场」/ `suspended`「暂停」）——看不见的计划就是不能反对的计划。测试：`EmployeeListPage.test.tsx` 断言 active/planned/suspended 三条同时列出、已 left 的不列、小标题的数目跟着变。
   - 仍未覆盖：并发"同时新增投入"没有额外保护；归还资产不校验资产权限（HR 操作）。
3. ~~项目 BU 必填~~（已完成）：`bu_id` 补齐后 `SET NOT NULL`、外键 `RESTRICT`；增删改与导入都必填，不再从负责人推算；换负责人不改 BU；筛选只读 `bu_id`。
   - 上线前需人工处理的：生产库有 5 个在存项目既无 BU 也无负责人（另有 2 个已删除项目由迁移自动填）。迁移会中止并列出它们。**已在生产库补齐**（13 → BU4、28 → BU7 并写入负责人/项目经理，16/33/35 → 「其他（待设置部门）」，状态未动）。
4. ~~部门变更写审计~~（已完成）：员工侧写进 `employee_audit_logs`，部门侧写进审计事件的 `summary`/`details`。
   - 员工侧：编辑表单整体替换部门时，逐条记录增加/移除/主部门变化，记的是**部门名称**（改名或删除后老记录仍可读）；单条指派、移出也改成名称。
   - 部门合并（删除并转移成员）在同一个事务里给每个真正换了部门的人写一条历史，本来就在目标部门里的人不写。
   - 部门侧：新建/修改/移动/删除在请求级审计上补 `summary`（如「修改部门：平台组」）与关键 `details`（改名前后、上级前后、负责人前后、是否隐藏、合并目标）。负责人只记 id，人名不入审计摘要。
   - 仍是过渡措施：审计不是任职记录，没有生效日期，也不参与任何口径计算。

**P1：统一口径（内部结算的前提）**
5. 迁移：`employee_postings` 加基线；`departments.kind`；负责人收敛到 `leader_id`，企业微信审批改为"建议值 → 确认写入"。
   - ~~`departments.kind`~~（已完成）：迁移 `000222` 加列（`CHECK (kind IN ('bu','delivery','function'))`）并把现有顶级部门标为 `bu`。`projects.bu_id` 的校验（`GetBUByID` / `GetBUByName`）与部门侧「有项目的 BU 不能合并、不能移到别的部门之下」的判定都改成 `kind = 'bu'`，不再读层级。
   - 谁来决定 `kind`：还没有界面，所以按旧行为等价推出——新建、导入、企业微信同步的部门，顶级为 `bu`、其余为 `delivery`；移动把部门拖到顶层即 `bu`、拖到别的部门下即 `delivery`；请求里显式给 `kind` 优先，其余值 400 `REQUEST_FIELD_INVALID`（`field: kind`）。界面上了以后 `kind` 改为显式设置，`Move` 与企业微信同步不再改写它。
   - 由此带来的现状：企业微信同步会覆盖同步部门上手工设的 `kind`（同步拥有这些行）；这个限制随界面一起消失。
   - `employee_postings` 的基线与 `postings.Change`（第 6 项）**一起上线**：先建表、过几天再接写入入口，这期间的变更会丢，基线也就不准了。
   - ~~负责人收敛~~（已完成）：`GetUserDepartmentIDs` 只认 `leader_id` + 成员关系，删掉了 `department_leader` 文本分支。生产库 74 个部门里 22 个有 `leader_id`、0 个填了文本列，那行文本在生产上是死代码，删掉不改变任何人的可见范围；企业微信同步照旧把文本列写成建议值，确认之后才进 `leader_id`。
   - ~~`employee_departments.is_leader`~~（已完成，迁移 `000227`）：`employee_postings` 上线后按既定方案**废弃而不是派生**——没有读者就没有派生的意义，而"写入时被整体替换重置"意味着它随时会和 `leader_id` 矛盾。删掉的是：列与索引、`postings.Dept.IsLeader`（含 `Current` 的 SELECT、`Apply` 的写入、无变化判定里的比较）、部门合并时搬运这个标记的逻辑、员工接口的出参与入参、企业微信同步的 `is_leader_in_dept` 解析（`leaderDepartments` 与它那条单测一起消失）。企业微信审批那条集成测试改成断言审批真的写入了两个部门、主部门是 WeCom 的 `main_department`，不再断言负责人标记。
6. ~~所有部门写入入口改走 `postings.Change`~~（已完成）：见 3.1。迁移 `000223` 建表并写基线（开发库 298 条 `employee_departments` → 298 条基线，生产 702 → 702，一人一条主部门，无人有两条）。
   - 基线 `valid_from` 取 `COALESCE(hire_date, 上线日)`；生产有 10 行 `hire_date` 为空，按上线日记。
   - 基线是"上线前的历史一律视为当前部门"这条已接受口径的落地，不追溯，也不进任何口径计算——`MonthlyFacts` 的任职断点在第 7 项。
   - ~~生效日输入框~~（已完成）：补录调岗靠员工编辑表单的 `effective_date`（`employee/service.go` 的 `Update`，前端 `EmployeeListPage` 的部门行右侧），单条 `POST /employees/:id/departments` 与 `DELETE /employees/:id/departments/:dept_id?effective_date=` 同样接受日期——这三条写入路径都不再硬写"今天"。日期本身的合法性仍由 `posting.effectiveDate` 一处判定：未来日 400、落在两条记录中间 400、早于记录起点按起点算。测试见 `apitest/employee_posting_test.go`（补录加入、补录移出、日期被拒三条）。
   - 剩下的：`source='import'` 已预留但没有入口在写，导入走的是新建/编辑。
7. ~~`MonthlyFacts` 加入任职断点；报表、仪表盘、分配页全部切换过来，包含离职人员~~（已完成）。分三次上线，每次都单独部署：
   - **7a 任职断点**（`464121c`）：`MonthlyAllocation` 带 `department_id/name`（月末部门），行内 `Fact` 带部门；分配页的部门筛选改读行上的部门，父部门仍覆盖子部门。生产 0 条已结束任职，所以这一步对历史月份是空操作。
   - **7b 在职窗口**（`e4d9b57`）：员工集合从 `status='active'` 改为 `[hire_date, resign_date)` 与月份相交，`resign_date` 是"不上班的第一天"。生产上只多出一个人月：一名仍在通知期的员工（`resign_date=2026-12-31`），旧口径让他早消失一个月。
   - **7c 状态口径**（本提交）：`HeldOn`/`EmployedOn` 成为"当天持有投入/当天在职"的唯一定义（Go 与 SQL 各一份、逐条对齐），仪表盘三态、项目/部门/单位/客户四张报表、分配页 `?state=` 全部改读它；前端删掉自己算的 `currentTotals`/`isHeldOn`。
   - 偏差记录：`GetStatusOn` 不去取每人每项目的明细（没有消费者），`MonthlyAllocation` 只带 `today_state` 而不是原始合计（页面只需要状态，阈值留在服务端）。
   - ~~人员 BU 与职级~~（已覆盖）：`MonthlyFact` 带 `DepartmentID`（月末部门）与 `BaseLevel`，第 9 项的结算正是按部门解析借出/借入 BU、按职级取当月单价，所以这条旧缺口只在当时的 `Fact` 上成立。
   - 仍未覆盖：项目 BU 进 `Fact`（结算从 `projects.bu_id` 读，不经过 `Fact`）。单日查询 `CalculateAllocationForDateRange` 从未被调用（文档一度写成"只有测试在用"），随 2026-11-06 的死代码清理删除。

**P2：内部结算**
8. 单价、结算期、明细三张表及权限的迁移。（单价表与权限已落地；结算期、明细随第 9 步的关账事务一起建）
9. ~~实时草稿计算、关账、调整差额~~（已完成）。偏差记录：`MonthlyFacts` 不看 `is_project_resource`、不套数据权限（结算要算"当月所有在这里的人"，能看哪些行由结算自己的权限决定）；同一 BU 的人与项目不是结算行，直接跳过、不写；BU 负责人看的范围由 `settlement:manage` 决定（有则全量，没有则只看本 BU 任一侧）。
10. ~~结算页面、单价管理、导出~~（已完成）：单价管理在第 8 步、页面与导出在本步。偏差记录：矩阵不支持下钻；导出只有明细（无异常、无汇总行）；页面按月份单月查看，不做区间对比。

**P3：入口与清理**
11. 项目团队页签、员工时间线、资源调度页、菜单调整。
    - ~~员工时间线 + 补录调岗生效日~~（已完成）：抽屉里新增只读页签「任职与投入」，两段都读记录本身——`employee_postings`（部门、是否主部门、`[from, to)`）与 `project_assignments`（项目、状态、占比、加入/离场/计划离场，`planned_leave` 单独显示，计划不是历史），`GET /api/employees/:id/timeline`。编辑员工的表单加「生效日期」（默认今天），`PUT /api/employees/:id` 收 `effective_date` 并把它交给 `posting`：有记录之后拒绝未来日期、早于记录第一天就夹紧到第一天、严格落在中间则 400（`REQUEST_FIELD_INVALID`，`field: effective_date`）。`POST/DELETE /api/employees/:id/departments` 不开放这个字段——它们代表"现在"，补录只走整体编辑。
    - ~~项目团队页签~~（已完成）：项目抽屉分成「概览 / 团队」两个页签，团队页签用一张表**分组列出全部状态**的投入（在项目 / 计划入场 / 暂停 / 已离场），不再只查 `status='active'`——列表行上的「团队成员」按钮直接落在该页签上，加人、改比例、转项目、离场仍是同一套弹窗。离场的人留在「已离场」组里，最后一列显示离场日（`leave_date`），计划离场的显示「计划 2026-10-01」，没人用计划时显示「长期」；「移出项目」只在在项目的人身上出现，已经结束的投入不能再离一次。抽屉为该表从 560 放宽到 720（`DetailDrawer` 的 `lg`）。偏差记录：空的分组不显示标题行；顶部人数仍只数在项目的人（`共 N 人，合计 X 人`），与列表行的「团队成员」数一致。
    - ~~资源调度页~~（本提交）：「人员分配」改名为「资源调度」（菜单与面包屑），页面按任务重新组织——默认落在「待调度（今天）」页签，只列服务端给了状态的今天不满 100% 的人（空闲 / 超配 / 不满配），上一行是三个可点的计数（`共 N 人` + 空闲 / 超配 / 不满配），点一下收窄到那一态，再点取消；「全部人员」页签保留原来的全量列表，「异常列表」不动。表格新增「当月部门」列（月末部门，和筛选同一口径），删掉行尾的「项目操作」按钮——整行点击直接打开处理抽屉（加入项目 / 调整占比 / 编辑与跟进 / 离场仍是同一套弹窗），抽屉底部一个「查看全部投入记录」打开原来的历史抽屉。筛选行里那个「当前分配」下拉被计数芯片取代。偏差记录：**不做「30 天内到期」**——生产 744 条投入 0 条填了 `planned_leave`、37 个在存项目只有 1 个填了预计结束日，为一个恒空的过滤器改后端不值得，等字段真的有人填再加；计数芯片只统计当页"共 N 人"的口径（关键词 + 部门之后、状态之前），所以点选芯片不会改变数字；范围不含今天的月份不显示「待调度」页签（服务端那时不填 `today_state`），此时没有按状态筛选的入口；行内的「状态」列已随第 13 项删掉——它把任何不是恰好 100% 的人都叫「异常」，包括空闲的人，而空闲正是本页要填的那类人。
12. 数据权限拆成两个维度。（规则见 §六，实现设计见 `doc/data-scope-design.md`）
    - ~~实现~~（已完成）：`roles.project_data_scope`（`000229`，`bu`/`own`，回填 `manager`/`bu_leader` = `bu`）；`datascope` 只留两个谓词（人 = 部门集合，项目 = BU 集合 ∨ 负责人 ∨ 项目经理），删掉 `ConditionWithManagedProjects` 与「我的人在里面」两条；`/projects/:id` 的九条路由共用 `RequireVisibleProject()`，越权一律 404；项目页带全部成员（含借入），资源调度页仍只列自己的人（`/allocations/assignments` 按有没有 `project_id` 分流）；BU 集合的定义搬到 `internal/pkg/orgscope`，结算改为调用它。偏差记录：`GetUserProjectScope` 在全部角色里取最宽（不按权限码筛——报表用 `report:view` 读项目，筛了会让部门范围的账号在报表里看到 0 个项目），`data_scope='own'` 的 self 分支保留「我负责/管理的项目里在册的人」（否则纯 PM 无法结束自己项目的投入）。
13. ~~清理：`allocation_adjustments` 由结算调整取代，前端没有页面在用，下线；删除 `monthly_allocation_snapshots`、`allocation_validation_runs`、`/recalculate`~~（已删除，本提交）；驻场档案经复核**不做**，见下。
    - **先行核对数据**（生产库只读）：`allocation_adjustments`、`monthly_allocation_snapshots`、`allocation_validation_runs` 各 0 行，所以迁移 `000228` 直接 `DROP TABLE`，没有搬运也没有备份；`down` 按 `000004` 的形状原样重建（空表，被删的代码不会再写它）。`000050`/`000055` 的回填读这三张表，但它们在 `000228` 之前执行，重放整条迁移链仍然成立。
    - 删掉的接口：`GET/POST /allocations/adjustments`、`POST /allocations/adjustments/:id/approve`、`POST /allocations/recalculate`（本来就是空操作，分配一律按需计算）。连带删掉 4 个错误码（`ALLOCATION_ADJUSTMENT_*`、`ALLOCATION_ADJUSTED_PCT_OUT_OF_RANGE`）及其中英文文案、`admin` 的清空/导出表清单、测试库 `reset.sql` 的 TRUNCATE 清单、前端的 `recalculate`/`createAdjustment`/`listAdjustments` 与 `AllocationAdjustment` 类型、页面上的「重新计算」按钮和它的三条文案。
    - 文案随参数性质搬动：`adjusted_pct` 的字段文案删掉（已没有请求带它）；`start_month`/`end_month` 从 `errors.field` 搬到 `errors.param`——它们现在只读 `c.Query`，而 `errorCodes.test.ts` 要求每个参数都有标签，一个名字只标签一次。
    - **故意留下的**：`assignmentlog.ActionAdjustmentCreate/Approve`、`ChangeSummary` 的调整语句、`audit.action.recalculate` 的文案与 `AUDIT_ACTIONS` 里的 `recalculate`。历史行（`assignment_change_logs` 的 `adjustment_create`/`adjustment_approve`、旧按钮写下的审计事件）仍在库里，删掉这些词条它们就只能显示原始值。`route-actions.json` 按路由重新生成，已不含 `recalculate`（那条注释写明了为什么还留着它）。
    - 测试：`allocation_adjustment_test.go` 整个删除；`000050`/`000055` 回填的三条测试保留——它们重放的是历史迁移，所以测试里按 `000004` 的形状临时建出 `allocation_adjustments`（`legacyAdjustments`，只给重放读的列）再删掉，回填对加入/离场/撤回的覆盖一分不少；调整相关的用例从 `errors_allocation`、`allocation_validation`、`allocation_scope`、`allocation_changes`、`overlong`、`errors_range`、「范围超长」里去掉（后者改测 `GET /anomalies`），指纹不再包含调整表。新增覆盖：`error_codes.txt` 少 4 个码由 `TestErrorCodesList` 与 `errorCodes.test.ts` 双向卡住。
    - **驻场档案不做**：原计划"员工 × 客户"的档案（外部工号、对接人、导师、客户认证）。生产数据说没必要——718 个员工×客户组合里只有 20 个横跨 2 个以上项目，这 20 个里 0 个外部工号不同、0 个导师不同、1 个对接人不同、1 个业务领域不同；另有 86 个在职员工没有任何投入。为了纠正这 2 行而多加一张表、一次回填、一个界面和第二份真相，不划算。字段继续留在 `project_assignments` 上（一条投入 = 一个人 × 一个项目 × 一个客户），客户认证继续留在 `employee_client_certifications`。
    - ~~行内「状态」列仍是旧的 `is_valid`（是否恰好 100%），空闲的人在那列显示「异常」~~（已删除）：那一列把"不是恰好 100%"一律说成异常，而空闲恰恰是调度页要排的第一种情况——三态芯片上线后它只剩误导。删掉列、导出列、页面自己算的 `is_valid`、两条文案 `allocation.status.normal/abnormal`；服务端仍返回该字段（`EmployeeAllocationReport` 还在读），`abnormal_months` 的悬浮明细随之消失，异常月份仍在「异常」页签里按月份列出。测试：`AllocationListPage.test.tsx` 断言表头「状态」与文字「异常」都不再出现。

## 八、测试计划（上线门禁）

- **单元**：`MonthlyFacts` 的分段：月中调岗、月中转项目、两者同一天、离职当月、计划离场；结算差额（关账后改投入 → 下月出调整，改两次只累计差额）；单价生效日选择。
- **API 集成**：任职变更（生效日校验、重叠拒绝、审计、当前视图一致）；企业微信审批写入成员部门、不写负责人标记；项目 BU 必填与部门删除校验；关账顺序、有异常时拒绝关账、关账后不可重复关账、**六个人同时关同一个月只写一份**；权限矩阵（finance / bu_leader 借出方、借入方 / manager / 无权限）。
- **测试数据选月**：结算 E2E 用 2099 年选月，不借"某一年恰好没有别的用例数据"；上线月之前的用例（2022-06）依赖 `SETTLEMENT_LAUNCH_MONTH`，不依赖数据。
- **E2E**：调岗 → 报表在调岗前后月份归属正确；跨 BU 配人 → 结算草稿出现 → 关账 → 修改投入 → 下月出现调整；快速指派给已有项目的人；移出项目后这个人留在「已离场」组并带离场日，而不是从团队表里消失；资源调度页打开就落在「待调度」，空闲的人在、正好 100% 的人不在，切到「全部人员」才看得到他。
- **迁移**：`make test-db` 从零建库；用开发库副本跑 up/down，核对基线行数等于 `employee_departments` 行数。

## 已确认（第二轮）

1. 部门负责人**只有一人**，`leader_id` 单值即可，不建关联表。
2. 单价**只按职级**（6 档）。
3. BU 负责人**可以看到**单价表本身（只读；编辑仍仅财务和管理员）。
4. 已关账月份允许补录调岗：界面给出提示，差额进下月调整。

## 待你确认

（暂无）
