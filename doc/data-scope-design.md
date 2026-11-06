# 数据权限（两个维度）：实现设计

状态：待评审（未写代码）。对应 `doc/org-project-allocation-design.md` §六「数据权限（两个维度）」与 §七 第 12 项——那份文档已经定了**规则**，这里写规则怎么落地：两个谓词、一张端点矩阵、一份生产影响核算。

## 一、结论

把"能看哪些人"和"能看哪些项目"拆成两个谓词，每请求算一次，每处只引用一次：

| 谓词 | 定义 | 用在哪 |
|---|---|---|
| 人 `PersonScope` | 部门集合（现有 `GetUserDepartmentIDs`） | 员工、薪资、资产、任职、时间线、人员选择器、**人员视图**（月度分配、异常、待调度）、报表的人数 |
| 项目 `ProjectScope` | `project_data_scope='bu'` 时：`bu_id ∈ 本人的 BU 集合` ∨ 我是负责人 ∨ 我是项目经理；`= 'own'` 时只有后两条 | 项目列表/详情/成员、项目视图的月度、项目口径报表 |
| 写入 | 人 ∈ PersonScope（与今天相同）；给项目**新加**人时还要求项目 ∈ ProjectScope | 改占比、离场、转项目、撤回、跟进记录、配人 |

新增一列 `roles.project_data_scope`（`bu`/`own`，多角色取最宽），回填 `manager`/`bu_leader` = `bu`、其余 = `own`。**无数据迁移、无新权限码**，`roles.data_scope` 的三值（`all`/`department`/`own`）不动。

`own` 语义不变：本人，加上本人负责/管理的项目。

## 二、现状（读代码核实）

「能看哪些项目」今天有四个实现，同一个问题四个答案：

| 位置 | 判定 | 差异 |
|---|---|---|
| `project/repository.go` `projectScopeCondition` | `bu_id ∈ 部门集合` ∨ 我的部门的人在项目上当负责人/PM ∨ 我的部门的人在项目里有投入 ∨ 我是负责人/PM | 最宽 |
| `report/repository.go` `projectScope`/`projectScopeCond` | 同上的另一个写法 | 与上面差在 `self` 分支 |
| `datascope.ConditionWithManagedProjects` | 只有"我是负责人/PM" | 最窄，没有 BU |
| `settlement/repository.go` `busOf` | 主部门向上第一个 `kind='bu'` 祖先 ∪ 本人领导的 BU | 结算专用，从员工算而不是从部门算 |

由此带出的问题：

- **BU 分支对多数账号是死代码。** `GetUserDepartmentIDs` 只向下展开（本部门 + 子部门 + 本人领导部门的子树），从不取祖先，所以 `p.bu_id = ANY(deptIDs)` 只在"主部门本身就是 BU"时成立。11 个 `data_scope=department` 的账号里 7 个挂在 BU 下的 delivery 部门（刘超 → Team-Glocal，其上是 BU1，集合里只有 `{Team-Glocal}`），只有 4 个主部门就是 BU（严超 BU3、俞晟达 BU2、徐左林 BU4、田雨 BU1，四人各领导 2–3 个 BU）。这就是设计文档问题 9 的现场。
- **项目成员表按人筛。** `ListAssignmentsByProject` 用 `ConditionWithManagedProjects` 过滤 `employee`，BU 负责人打开自己 BU 的项目只看到本部门的人——违反 §6「能看到所有成员的投入信息，包括借入人员」。
- **明细端点没有对象级校验。** `GET /api/projects/:id`、`/:id/logs`、`/:id/attachments`、`GET /api/allocations/project/:id` 换个 id 就能读；`GET /api/employees/:id` 却有（`checkScopeAccess` → 404）。同类资源两套语义。
- **写只看人。** `requireEmployeeInScope`：BU 负责人**加不进**借入人员（404），同时挡不住把自己的下属加进任何项目（项目不查）。不过"加入项目"的项目选择器（`GET /projects/options`，`JoinProjectDialog`）本身只列可见项目，所以这个洞只有直接调接口才碰得到。
- **`own` 有个人-side 的洞。** `EmployeeInScope` 与 `ListEmployeesForMonths` 的 self 分支：只要本人负责/管理着任意一个项目，就对这些项目里的**所有**员工返回可见。生产 0 个 `own` 账号，一直没暴露，但这是把项目侧的可见性漏进了人员侧。
- **人员选择器两种范围不一致。** `employee/handler.go` 的 `Options`：`department` 只给本部门；`own` + `allocation:edit` 给全公司。

组织侧的维度 1 本身是对的，本次不动。

## 三、规则

### 3.1 BU 集合

`= 主部门向上第一个 kind='bu' 祖先 ∪ 本人领导的 BU`，与结算 `busOf` 逐字一致；两处合并成一个函数，结算改为调用它（行为不变）。

- 只用**主部门**，不用兼岗：兼岗不该再送一个 BU 的项目范围。维度 1 继续用全部成员关系（今天如此）。
- 权限按**现在的**部门算，不按当月任职（与今天一致，本次不改）。

### 3.2 项目谓词

```
project_data_scope = 'bu'  →  p.bu_id = ANY($buIDs) OR p.owner_id = $emp OR p.project_manager_id = $emp
project_data_scope = 'own' →  p.owner_id = $emp OR p.project_manager_id = $emp
```

删掉现有两条："我的部门的人在项目里当负责人/项目经理"、"我的部门的人在项目里有投入"。生产上真正受损的是 6 个账号、15 个已在别的 BU 的项目格（俞晟达是 admin，不计；明细见 §六）。

理由：项目范围若建立在"我的人在里面"，它就是维度 1 的影子——正是 §6 想收的口子；借出的人本来就能通过维度 1 看到（他的行、他行上的项目名），丢掉的只是"这个项目的其他人"。这也是"部门和项目解耦"的第一步：将来一个部门的经理不该因为自己下属碰巧在别的 BU 的项目上，就拿到那个项目的读权限。

### 3.3 两个视图各用各的谓词

- **人员视图**（`/allocations/monthly`、异常、待调度、`/employees/:id` 的投入）：只用 `PersonScope`。借入人员不在这里出现——他们不是读者能调度的人。
- **项目视图**（`/allocations/project/:id`、项目团队页签、项目列表）：只用 `ProjectScope`，**全部成员**都在，包括借入人员；成员带姓名/工号/部门/职级/占比/认证。`GET /employees/:id`、`/salary`、资产、任职、时间线对借入人员仍是 404。
- **扁平投入列表**（`/allocations/assignments`）与**变更记录**：`人 ∈ PersonScope ∨ 项目 ∈ ProjectScope`，只读。
- 已知后果：自己借在别人 BU 项目上的人（例如吕秀在 BU3 的「币安-合规系统」上有投入），在人员视图里看得到自己那一行，但打不开那个项目页。项目页属于项目侧，由负责人/项目经理/BU 负责人看。

### 3.4 写

- 改占比、离场、转项目、撤回、跟进记录：**人 ∈ PersonScope**（与今天一样）。借入人员动不了，连"结束他在我项目上的投入"也不行——他的人事方还在，由那边结束。
- 给项目**新加**人：人 ∈ PersonScope **且** 项目 ∈ ProjectScope。等于把界面已经做到的事（项目选择器只列可见项目）搬到服务端。
- 项目编辑、状态变更、删除、附件、状态日志：项目 ∈ ProjectScope，否则 404（与员工"越权即不存在"同一套语义）。
- 员工侧写（编辑、调岗、离职、资产）只看维度 1。
- 新建项目不改：`bu_id` 由人填，负责人写自己就能看见（今天也如此）。**不做**"只能在自己的 BU 建项目"。

### 3.5 新增 `roles.project_data_scope`

| 项 | 约定 |
|---|---|
| 取值 | `bu` / `own`（`all` 继续由 `roles.data_scope='all'` 表达，不重复定义） |
| 合并 | 多角色取最宽（`bu` > `own`），与 `data_scope`、`recruit_data_scope` 同一套写法 |
| 回填 | `manager`、`bu_leader` → `bu`；`project_manager` 及其余 → `own` |
| 迁移 | `000229_add_project_data_scope`（`ADD COLUMN ... NOT NULL DEFAULT 'own'` + 两条 `UPDATE`），`down` 删列 |
| 界面 | 角色管理里 `data_scope` 旁边加一个下拉（两档 + 文案），随角色保存 |

今天这个列**不改变任何人的可见性**：10 个受影响的账号都持有 `manager`（`bu`）。它的第一次真实生效是"只有 `project_manager` 的人"——那种账号现在一个都没有，而"部门和项目解耦"之后正需要它：经理管人、PM 管项目，两种人看到的东西不一样。

**它不是解耦本身。** 真正解耦要动的是两处：`projects.bu_id` 指向 `departments`（业务单元是不是部门），以及"我是哪个 BU"的来源（现在从部门树推断）。这一列只把"看多宽"从校验代码里搬到角色上，让解耦那天不用再改判定逻辑。

### 3.6 不做

- 不把项目范围带进员工列表、薪资、资产、部门树、人员视图。
- 不改招聘的 `recruit_data_scope`（独立）。
- 不改汇总类指标的口径：仪表盘与月度趋势仍按人算（`report/service.go` 已拒绝非人数指标的部门范围请求）。
- 不改结算的 `Reach`：它本来就是 BU 集合，只是实现合并。
- 不给"我本人在项目上有投入"开项目页：`GET /projects/:id` 带合同额与客户，不该因为一次借出就发给每个成员。

## 四、端点矩阵

| 端点 | 维度 | 今天 | 之后 |
|---|---|---|---|
| `GET /employees`、`/:id`、`/:id/salary`、`/:id/assets`、`/:id/timeline` | 人 | 人 | 人 |
| `GET /employees/options` | 人 | `department` 本部门；`own`+edit 全公司 | 有 `allocation:edit` 全公司，否则范围内（见 5.3） |
| `GET /projects`、`/projects/options`、`/invoice-parties` | 项目 | 项目（含"我的人在里面"） | 项目 |
| `GET /projects/:id`、`/:id/logs`、`/:id/attachments` | 项目 | 无校验 | 项目，否则 404 |
| 项目写（`PUT/POST/DELETE`、附件） | 项目 | 无校验 | 项目，否则 404 |
| `GET /allocations/monthly`、`/anomalies`、`/unallocated` | 人 | 人 | 人（拿掉 self 分支的"我项目上所有人"） |
| `GET /allocations/project/:id` | 项目 | 人（成员被裁掉） | 项目，全部成员 |
| `GET /allocations/assignments`、`/changes` | 人∨项目 | 人 | 人∨项目 |
| `POST /allocations/assignments`（加入项目） | 人 ∧ 项目 | 人 | 人 ∧ 项目 |
| `PUT/DELETE /allocations/assignments/:id`、`leave`、`transfer`、`withdraw`、`rebalance` | 人 | 人 | 人（不变） |
| 报表 · 项目口径（项目汇总、客户人月、项目流失、认证覆盖） | 项目 | 项目（含"我的人在里面"） | 项目 |
| 报表 · 人员口径（部门汇总、人效、人数趋势） | 人 | 人 | 人 |
| 结算（月、明细、导出、关账） | 本人的 BU 集合 | 同 | 同（实现合并） |
| 招聘（候选人、批次、报表） | `recruit_data_scope` | 不动 | 不动 |

## 五、实现

### 5.1 `internal/pkg/datascope`

- `peopleScope` 加 `buIDs` 与 `projectMode`（`bu`/`own`）；新增 `Scope{DeptIDs, BUIDs, EmpID, Self, ProjectMode}` 与 `WithScope`（现有 `With`/`WithDeptAndEmployee`/`WithSelf` 保留，供单测用）。
- 生成器三个：`PersonCondition(scope, col, argIdx)`（现 `Condition`/`ConditionFor` 合并成它）、`ProjectCondition(scope, alias, arrayIdx, empIdx)`、`AssignmentCondition(scope, empCol, projCol, arrayIdx, empIdx)`。
- 删除 `ConditionWithManagedProjects`；`own` 的 self 分支不再附带"我项目上的所有人"。
- 占位符编号仍由调用方给（沿用现在的写法），单测直接比对生成的 SQL 与参数顺序。

### 5.2 `auth`

- `InjectDataScope`：一次查询取回部门集合与 BU 集合——同一条 SQL 里两个递归分支（向下展开子部门 / 向上找 `kind='bu'` 祖先）；`scope_bu_ids` 进 context。
- 新增 `GetUserProjectScope`，照抄 `GetUserRecruitScope` 的形状：只在持有 `project:*`/`allocation:*` 权限的角色里取最宽，没有则 `own`（fail-closed）。结果放 `project_data_scope`，`ScopeContext` 一起塞进 `datascope`。
- 失败仍 fail-closed（500），与今天一致。

### 5.3 调用点

- `project/repository.go`：删 `projectScopeCondition`；列表、选项、发票主体改用共享谓词。行上的 `member_count` 不再按人裁——能看见项目就看见它的人。
- `report/repository.go`：删 `projectScope`/`projectScopeCond`；`ListProjectSummary`、`ListProjectsForManmonth`、`ListCertificationCoverage`、`ListProjectChurn` 四处改共享谓词。
- `allocation/repository.go`：`ListEmployeesForMonths`、`GetMonthlyAllocations` 只按人（删 self 分支的额外条件）；`ListAssignmentsByProject` **去掉**人侧过滤；`ListAssignments` 改 "人∨项目"。
- `assignmentlog/repository.go`：变更记录改 "人∨项目"。
- `project/handler.go`：新增 `requireProjectInScope`（一条 `EXISTS`），挂到 `GET /:id`、`/:id/logs`、`/:id/attachments` 与全部写接口，越权返回 `PROJECT_NOT_FOUND`。
- `allocation/service.go`：`CreateAssignment`（加入项目）要求目标项目 ∈ ProjectScope；`requireAssignmentInScope` 保持人侧不变；`GetProjectAllocations` 加项目侧对象校验 404。
- `employee/handler.go` 的 `Options`：`department` 与 `own` 统一成同一条规则——持有 `allocation:edit` 的人可挑全公司（只出姓名/工号/部门），否则只出范围内的人。

### 5.4 结算

`busOf` 搬到共享函数（主部门祖先 ∪ 领导的 BU），`Reach`/`allows` 不动。这一步只是让"BU 集合"全系统只有一个定义。

### 5.5 前端

- 资源调度页**不改**：人员视图仍只列自己的人，行点击仍是处理抽屉，不会出现"看得见但点不动"的行。
- 项目团队页签已经是"全部状态、全部成员"，服务端放开后自然显示借入人员。
- 角色管理（`RoleManagement.tsx`）加一个 `project_data_scope` 下拉，中英文案两条。
- 没有别的界面改动。

## 六、影响（生产只读核算）

| 项 | 数字 |
|---|---|
| 账号 | 17 个，15 个关联员工；`data_scope=department` 11 个（全部兼任 `manager`）；`own` 0 个 |
| 真正受影响 | 10 个：俞晟达同时是 `admin`（`InjectDataScope` 直接给 `all`），本次改动对他无效 |
| 部门范围 | 11 个里 7 个主部门是 BU 下的 delivery 部门（BU 分支今天恒假），4 个主部门就是 BU |
| BU / 项目 | 12 个 BU、37 个在存项目，每 BU 1–6 个（BU1 4、BU2 4、BU3 5、BU4 6、BU5 5、BU6 2、BU7 4、BU8 2、BU9 1、BU10 1、其他 3） |
| 跨 BU 投入 | 649 条在项目中 41 条（6.3%）是借出/借入，涉及 39 人 |
| 删掉"我部门的人在里面" | 6 个账号共 15 个项目格（夏超 7、张介骏 2、吕秀 2、田雨 2、严超 1、徐左林 1），其中 10 个仍有在项目的人 |
| 跨 BU 的 join 谁做的 | 89 条跨 BU 加入记录里 87 条没有操作人（历史导入），1 条穆晶晶、1 条俞晟达（都是 `all`）；部门范围的账号只在跨 BU 投入上做过 leave/update/withdraw，从没做过 join |
| 「其他（待设置部门）」BU12 | 3 个项目，无负责人、无成员——今天就只有 `all` 能看到，之后不变 |

被删条款丢掉的 15 个项目格，具体是：

| 账号 | 丢掉的项目 | BU | 其中还有在项目的人 |
|---|---|---|---|
| 夏超 | WF-PD、WF-RP、WF-官网、信用卡、现金贷、风控、钱包科技-MTN | BU2/BU6/BU7/BU4 | 前六个（他的人或他部门的 PM 张介骏） |
| 张介骏 | 现金贷、钱包科技-MTN | BU7/BU4 | 现金贷 |
| 吕秀 | 币安-合规系统、钱包科技-MTN | BU3/BU4 | 币安（她本人还在里面） |
| 田雨 | EPOS、钱包科技-钱包产品化 | BU3/BU4 | 两个都在 |
| 严超 | 钱包科技-MTN | BU4 | 无（他的人已全部离场） |
| 徐左林 | 中台营销 | BU5 | 无（张克臻已离场） |

注意夏超那 6 个：它们多半是他的下属张介骏当 PM 的项目。张介骏本人靠 `project_manager_id` 仍然看得见；夏超以"部门经理"身份不再顺带看到下属当 PM 的项目——按解耦的口径，这是对的：项目的可见性由项目侧给。

结论：**变化集中在 10 个 BU 负责人/经理**，方向是"看到自己 BU 的项目（含借入成员的投入）"，代价是"看不到别的 BU 里挂着自己在编人员的项目"。

## 七、上线步骤（每步可单独验证、单独上线）

| 步 | 内容 | 验证 |
|---|---|---|
| 1 | 迁移 000229 + 角色读写 + 角色管理下拉 + `GetUserProjectScope` | 角色页能存能读；现网 9 个角色回填正确 |
| 2 | 共享谓词 + BU 集合 + 单测；调用点先不切 | 现有 apitest 全绿（行为不变） |
| 3 | 项目列表/选项/详情对象级校验 | 刘超（Team-Glocal/BU1）看到 BU1 的 4 个项目、看不到 BU5 的；`GET /projects/<别 BU>` 404；一个纯 PM 只看自己项目 |
| 4 | 投入与项目成员 | BU 负责人打开自己 BU 的项目看到借入人员；人员视图仍是自己的人 |
| 5 | 写：加入项目要求项目可见；项目写加对象校验 | 给别的 BU 的项目加人被拒；结束自己人的跨 BU 投入仍可行 |
| 6 | 结算 `busOf` 换共享实现 | 结算 apitest + E2E 回归（预期零差异） |

## 八、测试计划

- **apitest 新增 `data_scope_test.go`**：
  1. 挂在子部门的人看到本 BU 的项目（问题 9 的回归）
  2. 领导两个 BU 的人看到两个 BU 的项目
  3. `project_data_scope='own'` 的人只看到自己负责/管理的项目（同一 BU 同事的项目看不见）
  4. 负责人、项目经理两列各自单独生效（`bu_id` 在别的 BU）
  5. 越权项目的详情/日志/附件/编辑都是 404
  6. BU 项目里的借入人员出现在项目团队与项目月度视图，但 `GET /employees/:id` 对他仍是 404，人员视图里也没有他
  7. 给别的 BU 的项目加人 → 403/404；结束自己人的跨 BU 投入 → 成功
  8. `own`（人）：只看本人，不再因为管着项目就看到项目里的所有人
  9. 无部门账号（`department` 且没关联员工）看不到任何人（现有用例保留）
- **单测**：三个谓词的 SQL 与占位符编号；BU 集合（主部门祖先 / 领导多个 BU / 没有 BU）；`GetUserProjectScope` 取最宽。
- **回归**：`allocation_scope_test.go` 五条、报表项目口径、结算全量、招聘范围（不动）。
- **E2E**：BU 负责人打开自己 BU 的项目团队页签，看到借入人员；资源调度页行数与今天一致。

## 待你确认

1. **人员视图不列借入人员**（资源调度页保持"只列自己的人"）。这是对你第 5 问的反向建议：既然第 3 问定了借入人员不可操作，把他们放进「待调度」就是给一个点不动的待办；放进「全部人员」则要额外做"只读行"（不可点、无按钮），比现在多一块代码。§6 要的"看到所有成员的投入"由项目视图给。**同意吗？**
2. 借出流程：给项目加人要求项目可见 → 部门经理**不能再把人加到别的 BU 的项目上**（今天实际上也没人这么干，见 §六「跨 BU 的 join 谁做的」）。以后借出要么由该项目的负责人/PM 拉人（人不可见，也不行），要么由 admin/HR 操作。**接受吗？** 若不接受，替代方案是"加入项目"只校验人、不校验项目——洞留着，但界面本来也只列可见项目。
3. `project_manager` 角色默认 `own`（只有自己负责/管理的项目）。今天没有纯 PM 账号，所以零影响；但这一条就是解耦后"PM 只看自己项目"的开关。**确认这个默认值吗？**
