# 自动化测试规范（上线门禁）

**IMPORTANT**：功能或修复要上线（合并到 `main` 并部署）之前，**相关链路必须有自动化测试且全部通过**。没有测试覆盖的改动不算完成，不能上线。本文件说明测什么、怎么测、怎么跑。

## 一、上线门禁（Definition of Done）

| 改动类型 | 必须补的测试 |
|---|---|
| 新增/修改后端接口、业务规则、SQL | **接口集成测试**（`backend/internal/apitest/`）：覆盖成功路径、校验失败（400）、权限（401/403）、冲突（409）等分支 |
| 新增/修改纯逻辑（算法、校验、格式化、重叠判断等） | **Go 单元测试**（同包 `*_test.go`）或前端 **Vitest 单元测试** |
| 新增/修改前端组件、共享组件 | **Vitest + RTL 组件测试**（`*.test.tsx`，与源码同目录） |
| 新增/修改用户可见的业务流程（表单、弹窗、筛选、状态流转） | **Playwright E2E**（`frontend/e2e/`），至少覆盖主路径 |
| 修复 bug | 先写一个**能复现该 bug 的测试**（它先失败），再修复让它通过；回归测试永久保留 |
| 改数据库 schema | 迁移后 `make test-db` 要能从零建库成功；涉及的链路补接口测试 |

- **链路 = 从用户操作（或接口调用）到数据落库的完整路径**。改了链路上任何一环，整条链路的测试都要跑过。
- 一个功能同时改了前后端：接口测试 + E2E 都要有，单元测试按需。
- 纯文案、样式微调、文档可以不加测试，但仍需 `make test-all` 不回归。
- 提交前本地至少跑：与改动相关的测试 + `make test`、`make test-web`；**合并/上线前跑 `make test-all`，全部通过**。
- 测试失败**不能**靠删除/跳过/放宽断言来"变绿"。确实是测试写错了才改测试，并在提交说明里写明原因。
- 发现已知缺陷暂时不修时，在测试里用明确的 `t.Log("known bug: ...")` 记录并开 issue，修复后立即改成断言。

## 二、测试分层与位置

| 层 | 工具 | 位置 | 是否需要数据库 | 命令 |
|---|---|---|---|---|
| 后端单元 | `go test` | `backend/internal/**/*_test.go` | 否 | `make test` |
| 后端接口集成 | `go test -tags integration` | `backend/internal/apitest/*_test.go`、带 `//go:build integration` 的模块测试（如 `backend/internal/modules/posting/`） | 是（`dgt_saas_test`） | `make test-api` |
| 前端单元/组件 | Vitest + React Testing Library | `frontend/src/**/*.test.ts(x)` | 否 | `make test-web` |
| 端到端 E2E | Playwright Test | `frontend/e2e/*.spec.ts` | 是（测试库 + 真实后端） | `make test-e2e` |
| 全部（上线门禁） | — | — | 是 | `make test-all` |

**测试金字塔**：逻辑尽量下沉到单元测试（快、稳）；接口测试验证真实 SQL 和权限；E2E 只覆盖关键业务主路径，不要用 E2E 去测可以在下层测的细节。

## 三、测试环境（重要：与开发环境完全隔离）

- 测试使用**独立数据库 `dgt_saas_test`**（与开发库 `dgt_saas` 同一个 Postgres 容器 `dgt-postgres`，端口 5433）。**任何测试代码和脚本都不得连接或修改开发库 `dgt_saas`**，`scripts/test-db.sh` 对此做了保护。
- `scripts/test-db.sh create|migrate|seed|reset|url`：建库、跑 `backend/migrations`、加载固定夹具、重置、打印 `TEST_DATABASE_URL`。
- `scripts/test-backend.sh up|down`：编译并启动**真实后端**到 `:38110`（`APP_ENV=development`，`Authorization: Bearer mock-dev-token` 即管理员；Redis 用 DB 14；企业微信密钥是假值，TypeSafe 关闭，不会调用外部服务）。绝不使用 `38010`（开发后端）。同时在 `:38190` 起**假 AI 服务**（`backend/cmd/fakeai`，后端的 `AI_BASE_URL` 指向它；E2E 用 `e2e/fake-ai.ts` 控制：默认像正常模型一样回复，可设为返回空骨架/截断 JSON/500/挂起）。Go 集成测试里是 `env.FakeAI`（见 `internal/testutil/README.md`）。同时在 `:38170` 起**假 TypeSafe 服务**（`backend/cmd/faketypesafe`，后端的 `TYPESAFE_BASE_URL` 指向它，Key 是假值；E2E 用 `e2e/fake-typesafe.ts` 控制，Go 集成测试里是 `env.FakeTS`）。同时在 `:38160` 起**假企业微信通讯录**（`backend/cmd/fakewecom`，后端的 `WECOM_API_BASE_URL` 指向它，读写都走它；E2E 用 `e2e/fake-wecom.ts` 控制，Go 单测在 `internal/testutil/fakewecom`）。**任何测试都不得连真实 AI 服务、真实 TypeSafe 或真实企业微信。**
- E2E 的前端用 Playwright `webServer` 自动起 Vite 到 `:35273`，代理到 `:38110`；不占用开发用的 `35173`。
- 依赖真实转换工具（`pdftotext`/`pdftoppm`/`antiword`）的 Go 测试（简历文本抽取、扫描件渲染）在开发机上因缺少工具会 `Skip`；`make test-tools` 在与后端镜像同版本的 Alpine 镜像里跑它们（需要 Docker，不占数据库和端口），已包含在 `make test-all` 中。
- 常用组合：`make test-env-up`（建库+迁移+夹具+起测试后端）→ `make test-e2e` → `make test-env-down`。
- 接口集成测试串行运行（`-p 1`），每个测试前清空业务表并恢复默认公司"我司"和测试角色，所以**测试之间不能互相依赖**，也不能依赖开发库里的数据。

### 多套测试环境并行（测试槽 `TEST_ENV_SLOT`）

同一台机器上多个 git worktree（或多个终端）要同时跑测试时，每套用一个**测试槽**：`TEST_ENV_SLOT=0..5`，默认 0（即上面的默认值，行为不变）。槽号决定这一套环境用到的所有资源，彼此不共享：

| 资源 | 槽 0（默认） | 槽 N（1..5） |
|---|---|---|
| 测试库 | `dgt_saas_test` | `dgt_saas_test_N` |
| 测试后端端口 | `38110` | `38110+N` |
| 假 AI 服务端口 | `38190` | `38190+N` |
| 假 TypeSafe 服务端口 | `38170` | `38170+N` |
| 假企业微信通讯录端口 | `38160` | `38160+N` |
| E2E 的 Vite 端口 | `35273` | `35273+N` |
| Redis DB | `14` | `14-N`（开发后端用 DB 0） |
| 后端 pid/log/二进制/上传/报表导出 | `.local/` | `.local/test-slot-N/` |
| Playwright 输出 | `frontend/test-results`、`playwright-report`、`e2e/.auth/admin.json` | 同名加后缀 `-slot-N`；Vite 缓存 `node_modules/.vite-slot-N` |

- 唯一的计算处是 `scripts/test-slot.sh`（`make test-slot` 打印当前槽的取值）；`test-db.sh`、`test-backend.sh`、`make test-api`、`frontend/e2e/env.ts`（Playwright）都从它取值，所以所有 `make test-*` 目标只要带上同一个 `TEST_ENV_SLOT` 即可。
- 环境里已有的 `TEST_DATABASE_URL`（`make test-api`、`test-backend.sh` 原样使用它）必须指向本槽自己的测试库（库名等于 `TEST_DB_NAME`），指向开发库或别的槽的库一律被 `test-slot.sh` 拒绝。
- `scripts/test-backend.sh up` 启动前如果测试后端端口或假 AI 端口已被别的进程占用（别的槽、开发后端、残留进程），直接报错退出，不会把对方当成自己的后端；Playwright 的 Vite 也不再复用已在监听的服务。
- 仍可单独用 `TEST_DB_NAME` / `TEST_BACKEND_PORT` / `TEST_WEB_PORT` / `TEST_REDIS_URL` 覆盖，但凡是会撞上开发环境的（库 `dgt_saas`、端口 `38010`/`35173`、Redis DB 0 或 `.env` 里 `REDIS_URL` 的 DB）、槽号超出 0..5、后端与 Vite 端口相同，一律直接拒绝。
- 不经 make 直接跑 `go test -tags integration` 时，槽号非 0 必须同时给出 `TEST_DATABASE_URL` 和 `TEST_REDIS_URL`（否则测试直接失败，防止清空槽 0 的 Redis DB）。
- 新 worktree 里没有根 `.env`（被 gitignore），要把 `POSTGRES_USER`/`POSTGRES_PASSWORD` 放进环境变量，或自行放一份 `.env`；`frontend/` 需要先 `npm ci`。
- Postgres 的 `max_connections` 是 100，开发后端也要占连接，同时跑的槽建议不超过 2～3 个。
- 槽 N 的测试库用完后保留即可，下次 `make test-all` 会先 reset 重建。

示例：主仓库用槽 0、临时 worktree 用槽 1，两套 `make test-all` 同时跑：

```bash
# 终端 1：主仓库，槽 0（默认）
make test-all

# 终端 2：在主仓库目录下建临时 worktree，用槽 1
MAIN=$(pwd)
git worktree add --detach /tmp/dgt-slot1 HEAD
cd /tmp/dgt-slot1 && (cd frontend && npm ci)
# worktree 里没有 .env（被 gitignore）。不要写 export $(grep ...)：grep 没取到时 export 会打印整个环境（含 API Key）
while IFS= read -r l; do export "$l"; done < <(grep -E '^POSTGRES_(USER|PASSWORD)=' "$MAIN/.env")
TEST_ENV_SLOT=1 make test-all
cd "$MAIN" && git worktree remove /tmp/dgt-slot1
```

## 四、怎么写测试

### 后端接口测试（`backend/internal/apitest/`）
- 用 `testutil.New(t)` 获得真实 gin 引擎（复用 `app.Bootstrap`），身份三种：`Anonymous`、`Admin`（mock token）、`User(id)`（真实 JWT + Redis session，预置 `t-none` 无权限、`t-full` 全权限、`t-dept` 部门范围、`t-dept-empty` 无部门）。
- 夹具用 `testutil` 的 builder（`Department`/`DeptTree`/`Company`/`Employee`/`Client`/`Project`/`Assignment`），直接写 SQL，不要通过被测接口造数据。
- 每条链路至少覆盖：成功路径；参数校验 400；权限（匿名 401、无权限 403）；唯一性/占用冲突 409；软删除后的行为。
- 断言要查**数据库最终状态**（是否落库、事务是否整体回滚），不要只看 HTTP 状态码。
- 没有数据库时（`TEST_DATABASE_URL` 未设或连不上）集成测试自动 `t.Skip`，`go test ./...` 仍然是绿的；但上线门禁必须在有库的环境跑 `make test-api`。

### 前端单元/组件测试（Vitest + RTL）
- 用 `src/test/render.tsx` 的渲染助手（已包好 QueryClient、Router、Theme、Toast、i18n），文案用真实的 `zh.json`，所以按中文文本/角色/label 查找元素。
- 查询优先级：`getByRole` → `getByLabelText` → `getByText`；不要用 CSS 类名或内部实现细节。
- 不发真实网络请求：mock `apiClient`/模块 API。
- 可以把业务规则抽成纯函数后单测（如 `shares.ts`），但**不要为了测试而重构生产代码结构**。

### E2E（Playwright）
- 选择器用角色/label/文本（来自真实 `zh.json`），不要用 CSS 类名；组件用的是 MUI，下拉/弹窗按 role 操作。
- 每个 spec 自己通过 API 辅助函数（mock token 调 `/api/...`）造数据，用唯一名称（带时间戳/随机后缀），**不依赖其他 spec 的数据，也不依赖执行顺序**。
- 只覆盖关键主路径；失败时自动保留截图/trace（输出在 `frontend/test-results/`，已被 gitignore）。
- 报表由 Go 后端（`/api/reports/*`）提供，没有独立的报表服务；报表接口测试在 `backend/internal/apitest/report_*_test.go`，E2E 在 `frontend/e2e/reports.spec.ts`。

## 五、禁止事项

- **禁止打印环境变量或 `.env`**：不得运行裸 `export`/`env`/`printenv`/`set`/`declare -x`，不得 `cat`/`head`/`tail` `.env`，不得写 `export $(...)`（命令替换为空时等于裸 `export`）。要确认变量是否存在用 `[ -n "$NAME" ]`。`.claude/hooks/block-secret-dump.py` 会拦截这些命令；给子 agent 派活时也要遵守。
- 禁止测试连接/修改开发库 `dgt_saas`、开发后端 `38010`、开发前端 `35173`。
- 禁止用 `sleep` 等固定时间等待，用 Playwright 自动等待、`expect.poll` 或 RTL 的 `findBy*`/`waitFor`。
- 禁止测试里写死密码、令牌、真实用户数据；凭据一律从根 `.env`/环境变量读取。
- 禁止把测试产物（`test-results/`、`playwright-report/`、`e2e/.auth/`、`.local/`）提交进 git。
- 禁止为了让门禁通过而 `skip`/`only`/`todo` 掉相关测试后上线。

## 六、已知情况

- 部署流水线（`Jenkinsfile`）目前只负责构建与部署，**尚未接入上述测试**；因此"测试通过才能上线"目前靠流程保证：上线前必须在本地或测试机跑过 `make test-all`。把测试接入流水线属于部署/基础设施改动，另行决定。
- 集成测试共用一个库，只能串行；若将来变慢，再考虑按用例拆分库或事务回滚。
- 覆盖缺口（待补）：企业微信同步逻辑、资产模块 CRUD、并发竞态（如 Offer 原子性只测了顺序提交）、非管理员用户的菜单可见性。
