# Git 提交规范

基于本仓库现有 commit 历史提炼，新提交须保持一致。

## 格式

```
<type>: <subject>
```

或带作用域：

```
<type>(<scope>): <subject>
```

- `type`：`feat` | `fix` | `chore` | `refactor` | `docs`
- `scope`：可选，标注模块名，如 `(report)`、`(pages)`、`(backend)`
- `subject`：祈使句、小写开头、不加句号，直接描述改动本身或修复的问题
- 不使用 emoji，不使用 Conventional Commits 之外的前缀
- 通常不写 body；如需说明原因，用一行补充说明，不要写长篇 changelog

## 真实示例（来自本仓库 git log）

```
fix: close pgx rows per iteration in export to avoid connection pool exhaustion
feat: add in-app data export/import for admin, remove shell scripts
fix: normalize gender values (男/女 → male/female) on CSV import, add department_ids hint
fix: implement server-side pagination for employee list to support >100 records
feat(report): chart-driven dashboard, report table restyle, theme tuning
feat(i18n): add react-i18next infrastructure with zh/en locales
refactor: reorganize settings page with left-side navigation and version display
```

## 要点

- **subject 要说清楚改的是什么、为什么**，避免 "update code"、"fix bug" 这类空泛描述。
- **一次提交只做一件事**；跨前后端的大改动可以拆成多个 commit，而不是一个巨大 commit。
- **IMPORTANT**：涉及数据库 schema 的改动必须通过 `backend/migrations/` 下的迁移文件完成，不要在 commit 里直接改线上数据或绕过迁移工具手动改表结构。

## 过程性/调试产物与敏感本地文件

**IMPORTANT**：调试日志、手动测试用的临时文件（如手动造的 `.docx`/`.pdf` 测试样本）、含真实用户数据或密码 hash 的本地种子脚本，一律不要提交到 git，也不要散落在仓库根目录或 `backend/scripts/` 这类会被扫描进 git 的位置。

- 统一放进仓库根目录的 `.local/` 目录，该目录已在根 `.gitignore` 里忽略。
- 需要临时排查问题时新建的文件（截图、console 日志、手写测试 fixture 等）优先放这里，而不是 repo 里随手建。
- 判断标准：这个文件是"帮助开发/调试的过程产物"还是"功能本身需要的代码/配置"——只有后者才进 git。不确定就询问用户，不要替用户决定敏感数据（真实姓名、密码 hash、token 等）能不能提交。
