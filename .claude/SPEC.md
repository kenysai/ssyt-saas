# SPEC.md — 当前需求规格说明书（模板）

与 `CLAUDE.md`（讲"如何工作"）不同，本文件讲"这次具体做什么"。每次开始一个新的迭代/功能前，复制本模板内容填写，或直接在本文件中替换为当前任务的规格；任务结束后可以清空/归档，不需要长期维护历史记录（历史需求见 `doc/ai/requirement/`）。

---

## 1. 背景 / 目标

<!-- 这个功能是为了解决什么问题？属于哪个模块（employee / project / allocation / recruitment / report / ...）？ -->

## 2. User Story

作为 <角色>，我希望 <做什么>，以便 <达成什么目的>。

## 3. 验收标准（Acceptance Criteria）

- [ ] <可验证的条件 1，例如："员工列表支持按部门筛选，切换部门后分页重置为第 1 页"> 
- [ ] <可验证的条件 2>
- [ ] <边界情况，例如："部门被删除后，该部门下员工的 department_id 显示为空而不是报错">

## 4. UI/UX 边界

<!-- 涉及哪些页面/组件？是否需要新增路由？是否有现成的类似页面可参考（给出 file_path:line_number）？ -->

## 5. 数据 / 接口边界

<!-- 涉及哪些表？是否需要新迁移（backend/migrations/）？新增/变更哪些 API？请求/响应字段用 snake_case。 -->

## 6. 优先级 / 范围

<!-- 本次必须做的（Must）与明确不做的（Won't，用于防止范围蔓延）。 -->

**本次做：**
-

**本次不做：**
-

## 7. 关联规范

- 后端约定见 `.claude/rules/backend.md`
- 前端约定见 `.claude/rules/frontend.md`
- Git 提交规范见 `.claude/rules/git.md`
- 核心业务规则（分配率、审计日志等）见 `doc/ai/guide/global-context.md`
