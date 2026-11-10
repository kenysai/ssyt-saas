# DGT-SaaS 内网部署计划（Mac mini + Jenkins + Docker）

## 决策摘要

| 项目 | 选择 |
|------|------|
| Git 服务 | GitHub 私有仓库 |
| Migration 时机 | Backend 镜像 entrypoint 自动执行（启动时先跑 migrate 再起服务） |
| 前端 API 地址 | Nginx 反向代理，浏览器只访问一个地址，`/api/` 转发至后端 |

---

## 概览

| 阶段 | 内容 | 预估时间 |
|------|------|---------|
| 1. 代码准备 | 生产 Dockerfile、entrypoint、Nginx 配置、compose.prod | 1-2h |
| 2. Mac mini 环境 | 安装 Docker、Jenkins、配置网络 | 1h |
| 3. Jenkins Pipeline | Jenkinsfile + GitHub 配置 | 1h |
| 4. 首次部署验证 | 跑通全链路 | 1h |

---

## 阶段 1：代码准备（在开发机上完成）

### 1.1 初始化 Git 仓库并推送到 GitHub

```bash
cd /Users/kyu/Projects/DGT-SaaS
git init
# 创建 .gitignore，确保 .env 不被提交
echo ".env" >> .gitignore
git add .
git commit -m "init: initial commit"
```

在 GitHub 上创建私有仓库，然后：

```bash
git remote add origin git@github.com:<your-org>/dgt-saas.git
git push -u origin main
```

### 1.2 创建 backend/entrypoint.sh

Backend 启动时先跑 migration，再启动服务：

```bash
#!/bin/sh
set -e
echo "Running database migrations..."
/usr/local/bin/migrate -path /app/migrations -database "$DATABASE_URL" up
echo "Starting server..."
exec /app/server
```

### 1.3 创建 backend/Dockerfile（生产）

多阶段构建，嵌入 migrate 二进制，最终镜像约 30MB：

```dockerfile
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o server ./cmd/server

# 下载 migrate CLI（arm64 适配 Mac mini M 系列）
RUN ARCH=$(uname -m) && \
    if [ "$ARCH" = "aarch64" ]; then ARCH="arm64"; else ARCH="amd64"; fi && \
    wget -q "https://github.com/golang-migrate/migrate/releases/download/v4.17.0/migrate.linux-${ARCH}.tar.gz" -O /tmp/migrate.tar.gz && \
    tar -xzf /tmp/migrate.tar.gz -C /usr/local/bin && \
    chmod +x /usr/local/bin/migrate

FROM alpine:3.19
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /usr/local/bin/migrate /usr/local/bin/migrate
COPY migrations/ ./migrations/
COPY entrypoint.sh .
RUN chmod +x entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["./entrypoint.sh"]
```

### 1.4 创建 frontend/nginx.conf

SPA 路由 + 反向代理后端，浏览器只需访问一个地址：

```nginx
server {
    listen 80;

    root /usr/share/nginx/html;
    index index.html;

    # SPA fallback
    location / {
        try_files $uri $uri/ /index.html;
    }

    # API 反向代理（同域转发，无跨域问题）
    location /api/ {
        proxy_pass http://backend:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 60s;
    }
}
```

### 1.5 创建 frontend/Dockerfile（生产）

```dockerfile
FROM node:20-alpine AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:alpine
COPY --from=builder /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
```

### 1.6 前端 API 地址配置

创建 `frontend/.env.production`：

```bash
# Nginx 反向代理方案：前端请求走 /api/，Nginx 转发到 backend 容器
# 无需硬编码 IP，部署到任何机器都不用改这个文件
VITE_API_BASE_URL=/api
```

> 确认前端代码里 axios/fetch 的 baseURL 是从 `VITE_API_BASE_URL` 读取的。如果前端代码直接写死了 `localhost:8080`，需要统一改成 `import.meta.env.VITE_API_BASE_URL`。

### 1.7 创建 docker-compose.prod.yml

```yaml
services:
  postgres:
    image: postgres:15-alpine
    container_name: dgt-postgres
    env_file: .env
    volumes:
      - postgres_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER}"]
      interval: 10s
      timeout: 5s
      retries: 5
    restart: unless-stopped

  redis:
    image: redis:7-alpine
    container_name: dgt-redis
    volumes:
      - redis_data:/data
    restart: unless-stopped

  backend:
    build:
      context: ./backend
      dockerfile: Dockerfile
    container_name: dgt-backend
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy
    restart: unless-stopped

  frontend:
    build:
      context: ./frontend
      dockerfile: Dockerfile
    container_name: dgt-frontend
    ports:
      - "80:80"
    depends_on:
      - backend
    restart: unless-stopped

  reporting:
    build:
      context: ./reporting
      dockerfile: Dockerfile
    container_name: dgt-reporting
    env_file: .env
    ports:
      - "8001:8000"
    depends_on:
      postgres:
        condition: service_healthy
    restart: unless-stopped

volumes:
  postgres_data:
  redis_data:
```

> 注意：backend 不再对外暴露 8080 端口，所有 API 请求都经过 frontend Nginx 容器转发。

### 1.8 创建 .env.example

```bash
# 数据库
POSTGRES_USER=dgt
POSTGRES_PASSWORD=<strong-password>
POSTGRES_DB=dgt_saas
DATABASE_URL=postgres://dgt:<password>@postgres:5432/dgt_saas?sslmode=disable

# Redis
REDIS_URL=redis://redis:6379/0

# JWT
JWT_SECRET=<random-64-char-string>

# 应用
APP_ENV=production
APP_PORT=8080
```

在 Mac mini 上创建真实的 `.env`（不提交到 Git）：

```bash
cp .env.example .env
# 编辑填入真实值，生成 JWT_SECRET：openssl rand -hex 32
```

---

## 阶段 2：Mac mini 环境准备

### 2.1 安装 Docker Desktop

从 [docker.com](https://www.docker.com/products/docker-desktop/) 下载 Mac 版本，安装后启动。

```bash
docker --version
docker compose version
```

### 2.2 安装 Jenkins（容器化）

Jenkins 本身也用 Docker 运行，隔离且易升级：

```bash
mkdir -p ~/jenkins_home

docker run -d \
  --name jenkins \
  --restart unless-stopped \
  -p 8090:8080 \
  -p 50000:50000 \
  -v ~/jenkins_home:/var/jenkins_home \
  -v /var/run/docker.sock:/var/run/docker.sock \
  jenkins/jenkins:lts
```

> 挂载 `/var/run/docker.sock` 让 Jenkins 容器内可以调用宿主机 Docker，用于构建和启动项目容器。

测试门禁通过 `bash scripts/ci-test.sh` 启动独立容器。Jenkins 节点需要 Docker CLI、Compose v2、Bash 和 OpenSSL；无需预装 Go、Node、npm、migrate 或浏览器。固定版本工具链见 `scripts/Dockerfile.ci`。测试 PostgreSQL、Redis 和 runner 共用私有网络命名空间，不发布宿主机端口，不读取生产环境文件；每次构建使用独立 Compose 项目并在退出时清理。源码随 runner 镜像复制，不要求 Jenkins 工作区路径与 Docker 宿主机一致。测试构建上下文通过专用 dockerignore 排除环境文件、登录态和本地依赖。CI 的 Go 编译/测试并行度及 Vitest worker 上限设为 2，避免按共享宿主机 CPU 数量启动过多进程。

**依赖和浏览器复用：** npm 依赖、Chromium 及系统库预装在按锁文件构建的 runner 镜像层，普通源码修改不重复安装；npm 下载使用 BuildKit 缓存，Go 编译使用外部卷 `dgt-ci-go-build-cache`。每次仍实际执行全部测试和联网审计，测试数据库按构建隔离并删除。维护与实测数据见 [Jenkins 测试门禁：CI 依赖复用](jenkins-test-gate.md#ci-依赖复用)。#1909 已验证完整测试及实际部署成功；源码变化探针镜像构建 10 秒，业务 E2E 仍约 6.8 分钟，不代表整次发布只需 10 秒。

**初始化 Jenkins：**

1. 访问 `http://localhost:8090`
2. 获取初始密码：`docker exec jenkins cat /var/jenkins_home/secrets/initialAdminPassword`
3. 安装推荐插件
4. 额外安装插件：**Git**（通常已包含）

### 2.3 配置 GitHub 凭据

Jenkins → 凭据 → 全局 → 添加凭据：
- 类型：**SSH Username with private key**（推荐）或 Username/Password
- 在 Mac mini 上生成 SSH key，公钥添加到 GitHub Deploy Keys（仓库 Settings → Deploy keys）

### 2.4 放置 .env 文件

Jenkins 构建时会 checkout 代码到工作目录，`.env` 需要提前放在 Mac mini 上：

```bash
# 在 Mac mini 上创建部署目录
mkdir -p ~/deploy
# .env 放在这里，Jenkins pipeline 里复制过去
cp .env ~/deploy/.env
```

或者在 Jenkins 凭据里配置 `Secret file` 类型，Pipeline 里注入。

### 2.5 网络配置

- Mac mini 在路由器上设置固定内网 IP（DHCP 绑定 MAC 地址）
- 内网用户访问：`http://<mac-mini-ip>`（前端+API 统一入口）
- Jenkins 访问：`http://<mac-mini-ip>:8090`
- 端口 8080 不对外暴露（backend 只在 Docker 网络内）

---

## 阶段 3：Jenkins Pipeline

### 3.1 Jenkinsfile

项目根目录创建 `Jenkinsfile`：

```groovy
pipeline {
    agent any

    environment {
        COMPOSE_FILE = 'docker-compose.prod.yml'
        ENV_FILE     = '/Users/<username>/deploy/.env'
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm
            }
        }

        stage('Prepare Env') {
            steps {
                sh 'cp $ENV_FILE .env'
            }
        }

        stage('Build Images') {
            steps {
                sh 'docker compose -f $COMPOSE_FILE build --no-cache'
            }
        }

        stage('Deploy') {
            steps {
                // down 不加 -v，保留数据库 volume
                sh 'docker compose -f $COMPOSE_FILE down --remove-orphans || true'
                sh 'docker compose -f $COMPOSE_FILE up -d'
            }
        }

        stage('Health Check') {
            steps {
                sh '''
                    sleep 15
                    docker compose -f docker-compose.prod.yml ps
                    curl -f http://localhost/api/health || exit 1
                '''
            }
        }
    }

    post {
        failure {
            sh 'docker compose -f $COMPOSE_FILE logs --tail=100'
        }
        success {
            echo "Deploy succeeded: http://<mac-mini-ip>"
        }
    }
}
```

> Migration 由 backend entrypoint 自动处理，Pipeline 无需单独 stage。

### 3.2 创建 Jenkins Job

1. 新建任务 → **Pipeline**
2. Pipeline → Definition：**Pipeline script from SCM**
3. SCM：**Git**，Repository URL 填 GitHub 仓库地址，凭据选刚配的 SSH key
4. Script Path：`Jenkinsfile`
5. 构建触发器：**Poll SCM** → `H/5 * * * *`（每5分钟检查一次）

---

## 阶段 4：首次部署验证

在 Mac mini 上手动跑一次，确保流程无误：

```bash
cd ~/
git clone git@github.com:<your-org>/dgt-saas.git
cd dgt-saas
cp ~/deploy/.env .env

# 首次构建并启动
docker compose -f docker-compose.prod.yml build
docker compose -f docker-compose.prod.yml up -d

# 查看 backend 日志，确认 migration 和启动都成功
docker logs dgt-backend --follow

# 验证
curl http://localhost/api/health
open http://localhost
```

手动验证通过后，在 Jenkins 里触发一次构建，验证 Pipeline 完整跑通。

---

## 待办清单

> 2026-11-06 核对：以下 15 项均已落地，线上跑的是 Jenkins 流水线（不是手工 `docker compose`）。
> 与文中原始设想的两处差别：仓库托管在 codeup（`ssyuntu/ssyt-core/DGT-SaaS`）而非 GitHub；触发方式是 Jenkins 每 5 分钟轮询 + webhook，镜像由流水线构建后 `docker compose up -d` 重启服务。

- [x] `git init`，创建 `.gitignore`（包含 `.env`），推送到 GitHub 私有仓库
- [x] 创建 `backend/entrypoint.sh`
- [x] 创建 `backend/Dockerfile`（多阶段构建 + migrate 二进制）
- [x] 创建 `frontend/nginx.conf`
- [x] 创建 `frontend/Dockerfile`
- [x] 创建 `frontend/.env.production`（`VITE_API_BASE_URL=/api`）
- [x] 确认前端 axios/fetch baseURL 从 `VITE_API_BASE_URL` 读取
- [x] 创建 `docker-compose.prod.yml`
- [x] 创建 `.env.example`，在 Mac mini 上创建真实 `.env`
- [x] 创建 `Jenkinsfile`，提交到仓库
- [x] Mac mini 安装 Docker Desktop 并启动
- [x] Mac mini 运行 Jenkins 容器，完成初始化
- [x] Jenkins 配置 GitHub SSH 凭据
- [x] Jenkins 创建 Pipeline Job，配置 GitHub 仓库和触发器
- [x] Mac mini 手动首次部署验证
- [x] Jenkins 触发自动部署验证

---

## 注意事项

**数据持久化**：Pipeline 里用 `docker compose down`（不加 `-v`），`postgres_data` volume 保留。

**密钥安全**：`.env` 不提交 Git。Mac mini 上用 `openssl rand -hex 32` 生成 `JWT_SECRET`，数据库密码改掉 `dgt123` 默认值。

**arm64 架构**：Mac mini M 系列是 arm64，Dockerfile 里的 migrate 下载脚本已做架构自动检测。镜像只能跑在 arm64 机器上，无法直接迁移到 x86 服务器。

**前端 baseURL 验证**：部署前检查前端代码确实使用了 `VITE_API_BASE_URL`，否则 Nginx 反代不生效，API 请求会直接打到 `localhost:8080`（容器内找不到）。
