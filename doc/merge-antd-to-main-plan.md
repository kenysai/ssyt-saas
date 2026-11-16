# 把 `feat/antd-migration` 合并进 `main`：完整方案

日期 2026-11-16。分支 HEAD `e60f3b84`（80 条提交），`main` HEAD `17fad796`（含 12 条分支没有的提交），分叉点 `68529d36`。

## 0. 现状事实（已核对）

| 事实 | 值 |
|---|---|
| `main` 独有提交 | 12 条（其中 **10 条尚未推送到远端**：CI 隔离/缓存/重试、字体本地化、侧边栏控件命名、e2e 定位改可及名） |
| 分支独有提交 | 80 条（antd 迁移 + 城市字典 7 步，每步都有测试） |
| 远端 | `aliyun/main` = `7ee66cd8`（**落后于本地 main** 10 条） |
| 冲突文件 | **10 个**（详见 §3），另有 10 个文件自动合并 |
| 迁移编号冲突 | **无**——`main` 那 12 条没有新增 `backend/migrations/*` |
| `main` 被谁占用 | worktree `.local/dependency-security-completion`（另一个会话，**当前干净**） |
| 工作区未提交文件 | `doc/dependency-security-upgrade.md`、`doc/integrity-fixes.md`（并行会话的，**不进任何提交**），而这两个文件**在 main 的改动范围内** → 合并前必须先 stash |

## 1. 备份（第一步）

```bash
git branch backup/main-before-antd-2026-11-16 main
git tag -a pre-antd-migration -m "main before merging feat/antd-migration" main
git push aliyun backup/main-before-antd-2026-11-16
git push aliyun pre-antd-migration
```

- 备份的是 **main 现在这个状态**（含那 10 条未推送的提交），远端一份、本地一份。
- 为什么两者都要：分支便于以后 `git branch <x> backup/...` 与 diff；tag 不可变、不会被误推。若只想要一个，我建议 **branch**。

## 2. 合并方式

在 **main 上做真正的 merge commit**（`git merge --no-ff feat/antd-migration`），不 squash：80 条提交每条是一个独立小项（各自带测试），压成一条会丢掉「为什么这么改」的线索，而且回退粒度变粗。合并信息里写清「把 antd 迁移与城市字典并入 main」以及冲突解决要点。

**怎么落地（不打扰另一个会话）**：`main` 被 `.local/dependency-security-completion` 这个 worktree 占用，主工作区无法 `checkout main`。方案：

1. 确认那个 worktree 干净（已确认 ✓，否则**停下问你**）；
2. `git worktree remove .local/dependency-security-completion`（临时，稍后原样建回）；
3. 主工作区：`git stash push -- doc/dependency-security-upgrade.md doc/integrity-fixes.md`（保住并行会话的改动）→ `git checkout main`；
4. 备份（§1）→ 合并（§3）→ 验证（§4）→ 推送（§5）；
5. 回到 `feat/antd-migration`，`git stash pop` 把那两个 doc 改动放回工作区；`git worktree add .local/dependency-security-completion main` 原样恢复。

若你不想动那个 worktree，退路是：`git merge-tree --write-tree` 得到合并树 + `git commit-tree` 直接写一条 merge commit 再 `update-ref`——但那样另一个 worktree 的 HEAD 会与分支脱节（它的文件树会显示成大改动），**不推荐**。

## 3. 十个冲突文件怎么解（预演结果）

| 文件 | 冲突 | 解决规则 |
|---|---|---|
| `frontend/src/main.tsx` | 1 | **两侧都要**：main 的 `@fontsource/plus-jakarta-sans/*.css` 本地字体（同时也去掉了外链字体）+ 分支的 `./styles/global.css`。确认 `global.css` 里没有重复的 @font-face。 |
| `frontend/src/components/AppLayout.tsx` | 1 | 同一处 `aria-label` 的两个名字：main 用 `collapsed`、分支用 `rail`。**按合并后的正文实际用的那个标识符统一**（语义相同：收起时读「展开」）。 |
| `frontend/package.json` | 1 | 取分支的依赖集（已无 `@mui/*`），**加回 main 的 `@fontsource/plus-jakarta-sans`**。 |
| `frontend/package-lock.json` | 2 | 手工解冲突无意义：改完 `package.json` 后 **`npm install` 重新生成**，并确认 lock 里没有 `@mui/*`。 |
| `frontend/playwright.config.ts` | 1 | **两者都要**：main 的 `maxFailures: CI ? 3 : undefined` + 分支的 `timeout: 60_000`（含解释注释）。 |
| `frontend/e2e/employees.spec.ts` | 1 | main 把定位改成**可及名**（`getByRole('button', { name })`），分支重写了同一段（antd + 新的城市选择器）。以 **main 的可及名写法 + 分支的流程**合并，不要退回 CSS 选择器。 |
| `frontend/e2e/sidebar-rail.spec.ts` | 2 | 同上（main 的控件命名 + 分支的侧栏行为）。 |
| `frontend/src/modules/employee/pages/EmployeeListPage.tsx` | 3 | **最需要判断的一处**：main 与分支各自加了「候选人草稿链接后不要重复回退导航」的守卫（main 用 `completedCandidateId.current`，分支用 `draftWritten.current`）。要读两侧代码判断是否是同一防护的两种写法——**减成一个**（优先 main 的新修法），若分支的守卫另有职责则两者都留。 |
| `scripts/ci-test.sh` | 1 | main 改成**每次构建独立项目名/端口**（`dgt-ci-${BUILD_NUMBER}`、动态端口、`network_mode: service:postgres`）；分支为了 `scripts/test-backend.sh` 能清限流计数，用了**固定容器名**（`dgt-ci-redis`、`16379`）。解决：**保留 main 的隔离**，并把分支需要的「能按名字找到 redis 容器」用同一个项目名推导出来（与 main 已经在做的 `export PG_CONTAINER` 一致）。 |
| `docker-compose.test.yml` | 1 | 同上：去掉分支的固定 `container_name`/端口，保留 main 的 `network_mode: service:postgres`；redis 的命名机制随脚本一起对齐。 |

⚠️ `scripts/ci-test.sh` + `docker-compose.test.yml` 这对**我在这里无法真跑 CI 验证**（要 Jenkins/Docker 环境），只能保证语法与本地 e2e 路径一致；合并后需要一次 CI 运行或你复核。

自动合并（无需人工）的 10 个文件里包括 `Makefile`、`frontend/vite.config.ts`、`frontend/src/locales/*.json`（两边都加过 key，git 合并后我仍会用 `locales.test.ts` + `errorCodes.test.ts` 复核）。

## 4. 合并后的验证（缺一不可）

```bash
cd frontend && npm install           # 重建 lock，确认无 @mui/*
npx tsc --noEmit && npm run lint
make test                            # 后端单测（36 包）
make test-web                        # 前端全量（当前 205 文件）
./scripts/test-db.sh reset && make test-api TEST_RUN='.'
./scripts/test-db.sh reset && ./scripts/test-backend.sh up   # 起测试后端
cd frontend && npx playwright test   # 全量 e2e（当前 207 条）
```
另外抽查：`git grep -n "@mui/"`（除注释/历史文档应为空）、`backend/migrations` 编号仍连续（000236–000242 在、无重号）、dev 库仍是 242（合并没带来新迁移）。

## 5. 推送与回退

推送顺序（每步都可停）：
```bash
git push aliyun backup/main-before-antd-2026-11-16   # 1 备份先上去
git push aliyun pre-antd-migration
git push aliyun main                                 # 2 发布 main（同时发布 main 上那 10 条本地提交）
```
**注意**：推 `main` 会把 main 上那 **10 条尚未推送**的提交一起发布（它们是另一个会话的 CI/依赖/字体工作）。要不要一起推由你定；不推的替代做法是把合并做成「基于远端 main」的分支先推、由你手动 fast-forward——不推荐，容易两边分叉。

回退（万一合并后发现问题）：
```bash
git checkout main && git reset --hard backup/main-before-antd-2026-11-16
git push --force-with-lease aliyun main
```
`feat/antd-migration` 分支**保留**（不删），随时可以重做；回退后 dev 库不需要动（合并没有新迁移）。

## 6. 执行顺序（我会按这个顺序做，每步汇报）

1. 备份 branch + tag 并推送；
2. 临时腾出 main（移除干净的那个 worktree）→ stash 两个 doc → `checkout main`；
3. `git merge --no-ff feat/antd-migration`，逐个解 §3 的冲突；**解完先停一下**，把「EmployeeListPage 的守卫」和「CI 脚本」两处的解法贴给你确认；
4. 按 §4 全量验证（后端 / 前端 / apitest / e2e）；
5. 推送 main（含那 10 条）；
6. 恢复现场：`feat/antd-migration` 工作区 + `stash pop` + worktree 建回 `.local/dependency-security-completion`。
