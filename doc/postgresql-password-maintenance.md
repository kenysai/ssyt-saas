# PostgreSQL 密码维护指南

## 背景

PostgreSQL 官方镜像的密码初始化机制：
- **首次启动**：如果 `/var/lib/postgresql/data` 为空，使用 `POSTGRES_PASSWORD` 环境变量初始化数据库
- **后续启动**：完全忽略环境变量，继续使用已初始化的密码

**结论：修改 `.env.production` 或 Jenkins Credentials 里的 `POSTGRES_PASSWORD` 不会自动更新数据库中的实际密码。**

---

## 密码不匹配的症状

Backend 启动日志：
```
password authentication failed for user "dgt"
```

Backend 容器反复重启，Health Check 失败。

---

## 何时需要修改密码

1. 更换生产环境密码（安全加固）
2. 从测试环境迁移到生产环境（数据卷复用）
3. 密码泄漏后紧急轮换

---

## 修改方法

### 方案 A：手动修改（推荐，无数据丢失）

**步骤 1：在服务器上执行 ALTER USER**

```bash
# 假设新密码是 new_password_here
docker exec -it dgt-postgres psql -U dgt -d dgt_saas -c "ALTER USER dgt WITH PASSWORD 'new_password_here';"
```

**步骤 2：更新配置文件**

修改 `.env.production`：
```bash
POSTGRES_PASSWORD=new_password_here
DATABASE_URL=postgresql://dgt:new_password_here@postgres:5432/dgt_saas?sslmode=disable
```

**步骤 3：更新 Jenkins Credentials**

在 Jenkins UI → Credentials → 编辑 ID `4926ec5b-82ee-4c47-bf8f-1a7d71aaa7b0` 的 Secret File，确保 `POSTGRES_PASSWORD` 和 `DATABASE_URL` 使用新密码。

**步骤 4：重启应用容器**

```bash
docker restart dgt-backend dgt-reporting
```

---

### 方案 B：删除 Volume 重建（测试环境可用，**生产环境会丢失所有数据**）

```bash
docker compose -f docker-compose.prod.yml down -v
docker compose -f docker-compose.prod.yml up -d
```

首次启动时，Postgres 会用 `.env.production` 里的 `POSTGRES_PASSWORD` 初始化数据库。

---

### 方案 C：使用维护脚本（自动化，需要提前准备）

创建 `scripts/sync-postgres-password.sh`：

```bash
#!/bin/bash
set -euo pipefail

ENV_FILE="${1:-.env.production}"

if [[ ! -f "$ENV_FILE" ]]; then
    echo "Error: $ENV_FILE not found"
    exit 1
fi

NEW_PASSWORD=$(grep "^POSTGRES_PASSWORD=" "$ENV_FILE" | cut -d'=' -f2)

if [[ -z "$NEW_PASSWORD" ]]; then
    echo "Error: POSTGRES_PASSWORD not found in $ENV_FILE"
    exit 1
fi

echo "Syncing postgres password to match $ENV_FILE..."
docker exec -i dgt-postgres psql -U dgt -d dgt_saas <<EOF
ALTER USER dgt WITH PASSWORD '$NEW_PASSWORD';
EOF

echo "✓ Password synced successfully"
echo "Now restart backend and reporting:"
echo "  docker restart dgt-backend dgt-reporting"
```

使用：
```bash
chmod +x scripts/sync-postgres-password.sh
./scripts/sync-postgres-password.sh .env.production
```

---

## 为什么不在 CI/CD 里自动同步

曾尝试在 Jenkinsfile Deploy Services 阶段自动同步密码，但存在严重安全问题：

1. **密码暴露在 CI 日志**：Jenkins Console Output 会记录完整命令
2. **SQL/Shell 注入风险**：如果密码包含特殊字符（单引号、分号），会破坏 SQL 语法或 shell 解析
3. **违反最小权限原则**：部署流水线不应拥有修改数据库用户权限

**结论：密码修改是低频维护操作，应该手动执行并审计，不应集成到自动化部署流程中。**

---

## 历史记录

| 日期 | 操作 | 密码（哈希） | 操作人 |
|------|------|-------------|--------|
| 2026-09-03 | 初始化 | `dgt123` | - |
| 2026-09-03 | 手动修改 | `fa891987...` | - |

**建议：** 每次修改密码后更新此表格。
