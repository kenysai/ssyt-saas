# 核心业务规则

从旧 `doc/ai/guide/global-context.md` 迁移而来，只保留仍然成立的业务约定；技术栈以代码、README 和 `.claude/rules/` 下的其他文件为准。

## 领域

DGT 管理员工、项目、员工分配（allocation）、招聘和企业微信集成。

## 核心规则

1. 员工每月的分配率合计必须为 100%。
2. 分配按项目加入/离开日期自动计算。
3. 历史分配记录不能直接修改。
4. 所有关键业务操作必须写审计日志。
5. 企业微信只负责审批、日历和通知。
6. SaaS 是业务数据的唯一事实来源。
7. “在职”是业务日（Asia/Shanghai）仍在职，不是 `status = 'active'`：判断一律用 `employment.EmployedOn`，今天用 `employment.TodaySQL`（数据库 `business_today()`），不要用 `CURRENT_DATE`。改前离职的人 `status` 已是 `resigned`，所以两者不等价。
8. 员工状态与离职日期是一体的：`resigned` 必有 `resign_date`，有 `resign_date` 必是 `resigned`，离职日期不早于入职日期（迁移 000231 的 4 条 `CHECK` 兜底）。离职只走 `employee.Resign`，它一次写完两者。
9. “当前”视图与计数只算在职（列表、看板、公司/职场/Base地/部门的员工数、项目成员数；前端调 `employeeApi.list` 要显式传 `employment: 'current'`）；删除守卫、查重、审计日志、历史按全量，因为它们在回答“还有没有记录”。
10. 报表里“库存”按时段末在职、部门归属按当日 `employee_postings`；“事件”（入职、离职）按事件发生日算在期间内。
