# DGT-SaaS

DGT 内部使用的企业级 SaaS 管理平台，覆盖组织与员工管理、项目管理、人员分配、招聘、资产、报表、权限和企业微信集成等业务场景。

## 功能概览

- **身份与权限**：本地账号登录、JWT 会话、Passkey/WebAuthn、角色与权限、数据范围控制
- **组织与人员**：公司、部门树、员工档案、职级、岗位、工作地点、基础城市和企业微信字段
- **项目与交付**：客户、项目、技术栈、项目等级、人员分配、分配变更记录
- **招聘管理**：候选人、职位、招聘阶段、简历上传与解析、项目团队
- **业务工具**：资产管理、发票 PDF 生成
- **数据与治理**：报表、操作审计日志、数据导入导出、软删除
- **企业微信**：组织同步、OAuth/扫码登录、消息与事件回调、审批及通知能力
- **国际化**：中文与英文界面（i18next）

## 技术栈

| 层级 | 技术 |
| --- | --- |
| 前端 | React 18、TypeScript、Vite、MUI、MUI X Data Grid、TanStack Query、Zustand |
| 后端 | Go 1.24、Gin、模块化单体架构、pgx |
| 数据库 | PostgreSQL 15 |
| 缓存与会话 | Redis 7 |
| AI 能力 | OpenAI-compatible Chat API（生成类）、TypeSafe System One（判断类，客户端见 `backend/internal/infra/typesafe`） |
| 测试 | Go test、Vitest + React Testing Library、Playwright |
| 基础设施 | Docker Compose、golang-migrate |

## 项目结构

```text
.
├── backend/
│   ├── cmd/server/             # 后端服务入口
│   ├── internal/
│   │   ├── app/                # 应用启动、路由和依赖注入
│   │   ├── infra/              # 配置、数据库、Redis、AI 客户端等基础设施
│   │   ├── modules/             # 业务模块
│   │   └── pkg/                 # 公共响应、中间件、审计等工具
│   └── migrations/              # PostgreSQL 迁移文件
├── frontend/
│   ├── src/app/                 # 路由和应用级 Provider
│   ├── src/components/          # 通用组件与布局
│   ├── src/modules/             # 业务模块页面、组件和 API
│   ├── src/api/                 # Axios API 客户端和公共类型
│   └── e2e/                     # Playwright 端到端测试
├── scripts/                     # 测试数据库和测试后端脚本
├── docs/                        # 集成与运维文档
├── doc/                         # 开发规范和部署资料
├── docker-compose.yml           # 本地 Docker 开发环境
└── Makefile                     # 开发、迁移和测试命令
```

## 本地开发

### 环境要求

- Docker 和 Docker Compose
- Go 1.24+
- Node.js 20+
- npm
- golang-migrate

### 方式一：一键启动（推荐）

```bash
cp .env.example .env
make start
```

`make start` 会启动 PostgreSQL 和 Redis，在本机启动后端和前端，并尝试打开浏览器。

- 前端：http://localhost:35173
- 后端 API：http://localhost:38010
- 健康检查：http://localhost:38010/health

### 方式二：分终端启动

先准备环境变量和基础设施：

```bash
cp .env.example .env
make infra
```

然后分别启动后端和前端：

```bash
# 终端一
make backend

# 终端二
make frontend
```

本地开发默认使用 `.env.example` 中的配置。首次使用或数据库结构发生变化时执行：

```bash
make migrate-up
```

### Docker 全量启动

Docker 模式下，前端和后端分别使用容器端口：

```bash
cp .env.example .env
make dev
```

- 前端：http://localhost:5173
- 后端 API：http://localhost:8080
- 健康检查：http://localhost:8080/health

停止服务：

```bash
make down
```

> `make start`/本地混合模式与 `make dev` 使用不同端口，请勿同时启动，以免端口冲突。

## 常用命令

```bash
# 环境与服务
make check             # 检查 Docker、Go、Node、Python 和 migrate
make infra             # 启动 PostgreSQL 和 Redis
make start             # 启动本地开发全栈
make backend           # 本地启动 Go 后端
make frontend          # 本地启动 Vite 前端
make dev               # Docker 启动全套服务
make down              # 停止 Docker 服务

# 数据库
make migrate-up       # 执行全部迁移
make migrate-down     # 回滚最近一次迁移
make migrate-create NAME=add_example_table  # 创建迁移文件

# 质量检查
make test              # Go 单元测试
make test-web          # 前端 Vitest 单元/组件测试
make test-api          # 后端接口集成测试
make test-e2e          # Playwright 端到端测试
make test-all          # 发布前完整测试门禁
make lint              # Go lint
make lint-frontend     # 前端 ESLint
make clean             # 清理容器、构建和测试产物
```

## 测试

测试环境与开发环境隔离，使用独立的 `dgt_saas_test` 数据库。运行接口集成测试或 E2E 测试前，确保 PostgreSQL（`:5433`）和 Redis（`:6379`）可用。

```bash
# 创建测试库、执行迁移并加载固定夹具
make test-db

# 启动测试后端（:38110）
make test-backend-up

# 分层运行
make test
make test-web
make test-api
make test-e2e

# 完整发布门禁：单元测试、接口测试和 E2E
make test-all
```

测试后端和测试数据库可分别停止或清理：

```bash
make test-backend-down
make test-env-down
```

## 配置

复制 `.env.example` 为 `.env` 后按环境修改。常用配置包括：

- `DATABASE_URL`、`REDIS_URL`：数据库和 Redis 连接
- `JWT_SECRET_KEY`、`SESSION_IDLE_TIMEOUT_MINUTES`：登录会话
- `CORS_ALLOWED_ORIGINS`、`TRUSTED_PROXIES`：跨域和反向代理
- `WECOM_*`：企业微信应用、OAuth 和回调配置
- `AI_API_KEY`、`AI_BASE_URL`、`AI_MODEL`、`AI_TIMEOUT`：生成类 AI 功能（`AI_TIMEOUT` 为整数秒，默认 180）
- `TYPESAFE_API_KEY`、`TYPESAFE_BASE_URL`、`TYPESAFE_MODEL`、`TYPESAFE_TIMEOUT_SECONDS`、`TYPESAFE_MAX_RETRIES`：TypeSafe 判断类 AI 功能（超时默认 20 秒，重试默认 2 次）
- `AUDIT_ENABLED`、`AUDIT_LOG_READS`：审计日志

开发环境可以使用 `mock-dev-token` 进行管理员模拟登录；该能力仅在 `APP_ENV=development` 时生效，生产环境会自动关闭。

企业微信配置细节请参阅 [`backend/docs/WECOM_CONFIG.md`](backend/docs/WECOM_CONFIG.md)。

## API

后端提供 `/health` 健康检查和 `/api` 业务接口。除公开认证、健康检查和企业微信回调外，业务接口需要 Bearer Token，并根据角色、权限和数据范围进行访问控制。

统一响应格式：

```json
{
  "success": true,
  "data": {},
  "error": null
}
```

失败响应示例：

```json
{
  "success": false,
  "data": null,
  "error": {
    "code": "NOT_FOUND",
    "message": "resource not found",
    "details": null
  }
}
```

## 相关文档

- [`backend/docs/WECOM_CONFIG.md`](backend/docs/WECOM_CONFIG.md)：企业微信配置
- [`doc/frontend-guidelines.md`](doc/frontend-guidelines.md)：前端开发规范
- [`doc/deployment-plan.md`](doc/deployment-plan.md)：部署计划
- [`employee_import_template_README.md`](employee_import_template_README.md)：员工导入模板说明

## 许可证

Private — DGT Internal Use Only
