# AI 协作与 AI 功能开发规范

## 语言

与 Claude 在本项目中的所有对话默认使用中文（除非用户明确要求切换）。代码本身、commit message、变量/文件命名等技术产物仍遵循各自既有规范（如 `git.md` 的英文 commit 格式），不受此项影响。

## TypeSafe 是本项目 AI 功能的默认工具

本项目的 AI 能力按用途分两类，职责边界清晰，新功能默认按此归类，不要混用：

- **判断类**（分类、路由、打分、检索排序、"是否满足某条件"等语义判断）——默认使用 TypeSafe System One（Jev 模型，Choice/Score/Noul 三种 primitive）。
  - 封装在 `backend/internal/infra/typesafe`（`typesafe.Client`），配置项 `TYPESAFE_API_KEY` / `TYPESAFE_BASE_URL` / `TYPESAFE_MODEL`（见 `.env.example`）。
  - 参考实现：`backend/internal/modules/recruitment/stability_assessment.go` 的 `Service.AssessCandidateStability`（Score 判断候选人跳槽风险）。
- **生成类**（自由文本总结、建议、面试问题、报告文案等）——仍使用现有 OpenAI 兼容 chat client `backend/internal/infra/aiclient`，不要强行用 TypeSafe 生成长文本（TypeSafe 返回的是类型化判断，不是生成的文本）。

**IMPORTANT / 对 Claude 的要求**：

- 只要任务涉及 AI/LLM（新增功能、改造现有 AI 链路、或看到"分类/打分/判断"类需求），必须主动使用 `typesafe-ai` skill 评估是否该用 TypeSafe，而不是等用户明确点名 TypeSafe 才想起来。
- 这是方向性默认值，不是"把所有现有 AI 功能推倒重做"。具体某个现有链路（如 `recruitment/ai_analysis.go` 的简历评分）是否/何时迁移到 TypeSafe，属于会改变现有行为的架构决策——按 `CLAUDE.md` 的 "Think Before Coding"，动手前必须先跟用户确认范围（哪个功能、改到什么程度），不要 unprompted large-scope 重构或一次性把多个候选功能都做了。
