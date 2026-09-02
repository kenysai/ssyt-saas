# PostgreSQL 配置统一修复报告

## 问题根因

### 1. 配置散落且不一致
- `docker-compose.yml` 硬编码 `POSTGRES_PASSWORD: dgt123`
- `docker-compose.prod.yml` 使用 `env_file` 但 healthcheck 硬编码用户名
- `.env.production` 提交了明文密码到仓库
- `reporting/app/config.py` 硬编码默认值
- Frontend 不需要数据库但注入了整个 `.env` 文件（安全风险）

### 2. 多套密码并存
部署后发现两套密码：
- `dgt123`（仓库配置文件）
- `fa891987cea3c7c40730f61d9830f025`（可能是某次手动修改或其他配置源）

### 3. PostgreSQL volume 已初始化
修改 `POSTGRES_PASSWORD` 环境变量不会自动更新已有数据库用户密码，导致：
- `entrypoint.sh` 中的 `migrate` 使用新密码连接
- 但数据库用户密码仍是旧值
- 结果：`password authentication failed`

## 修改清单

### 涉及文件

| 文件 | 修改内容 |
|------|---------|
| `docker-compose.yml` | ✅ postgres 改用 `env_file`，移除硬编码密码<br>✅ backend/reporting 移除 `environment` 中的 `DATABASE_URL`<br>✅ frontend 移除 `env_file`（不需要数据库凭据）<br>✅ healthcheck 使用变量引用 |
| `docker-compose.prod.yml` | ✅ healthcheck 修复为 `pg_isready -U $${POSTGRES_USER:-dgt}` |
| `.env` | ✅ `DATABASE_URL` 改为 `postgres` hostname（容器内使用）|
| `.env.example` | ✅ 添加注释说明容器内/外地址差异 |
| `.env.production` | ✅ 移除明文密码，改为 `<INJECTED_BY_JENKINS>` 占位符<br>✅ 添加 WEBAUTHN 配置占位符 |
| `.env.production.example` | ✅ 同步更新模板 |
| `reporting/app/config.py` | ✅ `database_url` 改为从环境变量构建（优先 `DATABASE_URL`，其次从 `POSTGRES_*` 拼接）<br>✅ 移除硬编码 fallback 密码<br>✅ 启动时验证必需环境变量，缺失时抛出明确错误 |

### 修改后的配置关系

```
Jenkins Credentials (secure storage)
  ├─ POSTGRES_USER=dgt
  ├─ POSTGRES_PASSWORD=<strong-secret>
  ├─ POSTGRES_DB=dgt_saas
  └─ JWT_SECRET_KEY=<strong-secret>
          ↓
  .env.production (injected by Jenkins)
          ↓
  ┌──────────────────────────────┐
  │   docker-compose.prod.yml    │
  └──────────────────────────────┘
          ↓
  ┌─────────────────┬─────────────────┬─────────────────┐
  │   PostgreSQL    │    Backend      │   Reporting     │
  │  (env_file)     │  (env_file)     │  (env_file)     │
  │                 │                 │                 │
  │ POSTGRES_USER   │ DATABASE_URL    │ DATABASE_URL    │
  │ POSTGRES_PASS   │ (from env)      │ (from env or    │
  │ POSTGRES_DB     │                 │  construct)     │
  └─────────────────┴─────────────────┴─────────────────┘
```

## Jenkins 配置指引

### 1. 更新 Jenkins Credentials

在 Jenkins 的 Credentials 中（ID: `4926ec5b-82ee-4c47-bf8f-1a7d71aaa7b0`），确保包含以下变量：

```bash
APP_ENV=production
APP_PORT=8080

# 数据库配置（使用强密码）
POSTGRES_USER=dgt
POSTGRES_PASSWORD=<生产环境强密码>
POSTGRES_DB=dgt_saas
DATABASE_URL=postgres://dgt:<生产环境强密码>@postgres:5432/dgt_saas?sslmode=disable

REDIS_URL=redis://redis:6379/0

# JWT 密钥（使用强随机密钥）
JWT_SECRET_KEY=<强随机密钥>

CORS_ALLOWED_ORIGINS=http://192.168.8.176,http://192.168.51.236

# WeCom 配置
WECOM_CORP_ID=wwecbb1452c0fe14d2
WECOM_AGENT_ID=1000011
WECOM_SECRET=-zJFB12_jWyLq4fIgyrSNLg2YziElhcIGFnMyr_DuX0
WECOM_TOKEN=8VE9UGXDODAa751RHPG4OkC
WECOM_ENCODING_AES_KEY=dp5NHurAfyobDt9lqJh8LRwDOHpqoMmDHLS2vBQUnmI

# AI 配置
AI_API_KEY=sk-W6GEA49cnOr2a7FcqW48q5a6swCdKYMmADEtejNIG35vBxQp
AI_BASE_URL=http://172.16.0.142:3000/v1
AI_MODEL=gemma4:31b

BACKEND_URL=http://backend:8080

# Passkey 配置（根据实际域名修改）
WEBAUTHN_RPID=<实际生产域名>
WEBAUTHN_RPORIGIN=http://<实际生产IP或域名>
WEBAUTHN_DISPLAY_NAME=DGT-SaaS
```

### 2. Jenkinsfile 无需修改

当前 `Jenkinsfile` 的流程已经正确：
1. 从 credentials 注入 `.env.production`
2. Docker Compose 构建镜像
3. 容器启动时 `entrypoint.sh` 自动运行 `migrate up`

**注意**：迁移依赖 `DATABASE_URL` 环境变量，必须确保密码正确。

## 已有 PostgreSQL Volume 兼容处理

### 问题

修改 `POSTGRES_PASSWORD` 环境变量**不会**自动更新已初始化的数据库用户密码。

### 症状

```
FATAL: password authentication failed for user "dgt"
```

### 解决方案（三选一）

#### 方案 A：手动更新数据库密码（推荐）

进入 PostgreSQL 容器，手动将用户密码同步到 `.env.production` 中的值：

```bash
# 进入 PostgreSQL 容器
docker exec -it dgt-postgres psql -U dgt -d dgt_saas

# 更新密码（替换 <新密码> 为 Jenkins credentials 中的实际值）
ALTER USER dgt WITH PASSWORD '<新密码>';

# 退出
\q
```

之后重新部署即可。

#### 方案 B：删除 volume 重建（⚠️ 数据丢失）

**仅适用于测试/开发环境，生产环境禁用**

```bash
docker compose -f docker-compose.prod.yml down -v
docker compose -f docker-compose.prod.yml up -d
```

#### 方案 C：使用现有密码

如果不确定当前数据库的密码是什么，可以：

1. 进入容器尝试连接：
   ```bash
   docker exec -it dgt-postgres psql -U dgt -d dgt_saas
   ```
   （如果能进入，说明容器内环境变量与数据库一致）

2. 将实际可用的密码更新到 Jenkins credentials 和 `.env.production`

## 部署检查清单

### 部署前

- [ ] Jenkins Credentials 已更新，包含所有必需变量
- [ ] `.env.production` 中的占位符已被 Jenkins 正确替换
- [ ] `POSTGRES_PASSWORD` 在 Jenkins credentials 中与数据库实际密码一致

### 部署后

- [ ] `docker compose ps` 显示所有服务 `Up`
- [ ] `docker logs dgt-backend` 无 `password authentication failed`
- [ ] `curl http://localhost/health` 返回 `{"success":true}`
- [ ] Frontend 可访问，登录功能正常

### 如果仍报密码错误

1. 查看 backend 日志确认使用的 `DATABASE_URL`：
   ```bash
   docker logs dgt-backend 2>&1 | grep -i database
   ```

2. 进入 PostgreSQL 验证用户密码：
   ```bash
   docker exec -it dgt-postgres psql -U dgt -d dgt_saas
   ```

3. 如果无法进入，执行方案 A 手动同步密码

## 安全改进

### 已完成

✅ 移除仓库中的明文密码  
✅ Frontend 不再注入数据库凭据  
✅ 配置统一从 Jenkins Credentials 注入  
✅ Reporting 启动时验证必需环境变量（fail-fast）  

### 建议后续改进

- 使用 Docker Secrets 或 Vault 管理敏感配置
- 定期轮换 `JWT_SECRET_KEY` 和 `POSTGRES_PASSWORD`
- 限制 PostgreSQL 仅接受来自 backend/reporting 的连接（Docker 网络隔离）

## 回滚方案

如果新配置导致部署失败，可临时回滚到之前的提交：

```bash
git checkout <上一个稳定的 commit>
docker compose -f docker-compose.prod.yml down
docker compose -f docker-compose.prod.yml up -d
```

然后按本文档重新排查并修复。
