# Jenkins 容器化测试门禁

## #1899 失败原因

`Test Gate` 调用的旧 `scripts/ci-test.sh` 要求 Jenkins 宿主环境安装 Go、Node、npm 和 migrate。实际 Jenkins 只具备部署所需的 Docker 工具，因此在 `Required CI tool missing: go` 处退出。后续准备环境、备份、构建、部署均未执行；日志中的无备份提示是失败后的处理结果，不是起因。

## 修复

- Jenkins 入口仍是 `bash scripts/ci-test.sh`，宿主只需 Bash、Docker CLI、Compose v2 和 OpenSSL。
- runner 镜像提供 Go 1.24.1、Node 24、migrate 4.17.0 和 Docker CLI；浏览器版本由前端锁文件中的 Playwright 决定。
- PostgreSQL、Redis、runner 共用独立网络命名空间，不发布宿主端口。各构建使用独立 Compose 项目和随机测试密码，不读取生产环境文件。
- 源码进入 runner 镜像；真实转换器测试使用 Docker API 复制源码，不要求 Jenkins 容器与 Docker 宿主机拥有相同工作区路径。
- CI 并行度限制为 2，避免共享宿主机报告较多 CPU、实际可用内存不足时测试进程被杀。
- 清理仅针对本次 CI 项目，保留原失败退出码。未跳过测试、审计、数据库迁移或构建。
- Dockerfile 专用忽略文件排除 `.env*`、本地依赖、测试登录态及输出。

## 验证中发现的夹具问题

恶意稀疏 Excel 测试原先通过 `SetCellValue` 在每行第 16384 列写入数据，生成阶段就分配大量空单元格；Linux 容器运行 race 检测时被系统终止。现直接写入相同的 1000 行 XFD 列工作表 XML，保留错误类型、100 MB 分配上限和 5 秒耗时上限断言。

## Linux 时间精度回归

首次签发面试反馈链接使用 `time.Now()` 的纳秒精度，而 PostgreSQL 保存微秒精度，导致同一有效链接再次获取时的过期时间字符串不同。签发时统一到 UTC 微秒精度，保留重复获取的令牌/过期时间完全相等断言，并补充微秒精度断言。

## Linux 中文下载文件名

runner 基础镜像默认使用 POSIX locale，Chromium 将中文下载文件名回退为 `download`。在同一容器中最小复现：英文名正常，中文名失败；仅设置 `LANG=C.UTF-8`、`LC_ALL=C.UTF-8` 后，原有 Blob 下载代码正确返回 `通报.pdf`。Debian 镜像自带该 locale，无需额外生成语言包。

修复仅在 CI Dockerfile 设置 UTF-8 环境，不更改前端下载逻辑，也不放宽 E2E 的中文文件名断言。

## 初次本地验证记录

- 无宿主 Go/Node/npm/migrate 的启动器回归通过，测试失败退出码及清理行为通过。
- 本轮实际 runner 为 Linux arm64：Go 1.24.1、Node 24.22.2、migrate 4.17.0，`locale charmap` 返回 UTF-8；生产环境文件未进入镜像，浏览器登录态由隔离测试自行生成。
- 后端单元测试（含 race）、前端 183 文件/1739 项测试通过。
- 本轮完整执行 `bash scripts/ci-test.sh`：依赖安装及 npm 审计通过（0 项告警）；后端 race 测试、真实转换器测试、从零迁移至 233、API / posting 集成测试全部通过。
- 浏览器 E2E **208/208 通过**（12.7 分钟），包含原先失败的中文附件下载，未跳过或放宽断言。
- TypeScript 和前端生产构建通过；仍有部分分块超过 500 kB 的性能提示。
- 测试后 PostgreSQL、Redis 容器和独立网络已清理。脚本语法检查及 `git diff --check` 通过。
- 完整日志保存在主工作区 `.local/jenkins-container-gate-final.log`（本地验证产物，不入库）。
- 该次为本机 Docker 的 Linux arm64 验证，当时尚未在真实 Jenkins 节点执行或部署生产；后续真实发布结果见下文。Jenkins 节点仍须能访问 Docker daemon、镜像源、npm 审计服务和浏览器下载源。

参考：[Compose 服务网络命名空间](https://docs.docker.com/reference/compose-file/services/)、[Docker 构建上下文忽略文件](https://docs.docker.com/build/concepts/context/#dockerignore-files)。

## #1900 超时排查

90 分钟总超时触发时，E2E 完成 118 项，其中 29 通过、89 失败；前端单元测试及接口集成测试已通过，生产部署尚未开始。旧 runner 自动删除，未导出 trace，无法从该日志确认首个失败的断言。

在同一 Jenkins 主机使用相同 CI 镜像和独立 PostgreSQL/Redis，仅运行 allocation-changes.spec.ts，7/7 通过（32.1 秒）。该节点原生 arm64，Docker 可用总内存约 3.8 GiB，Jenkins 约占 830 MiB；资源压力是待验证假设，并非已确认根因。

诊断调整：CI 在 3 项 E2E 失败后停止；runner 清理前通过 Docker API 导出 test-results、HTML 报告、后端日志及 runner 日志至 .local/ci-artifacts，由 Jenkins 归档。保留构建缓存，移除每次流水线结束的全局 prune。启动器退出码回归通过；本轮仅重跑上述 7 项 E2E，未宣称完整 208 项重新通过。

## #1901 测试端口冲突

本轮前端 1739 项测试及接口测试通过，E2E 启动前 Fake AI 绑定 127.0.0.1:38190 失败（address already in use）。Linux 临时端口范围 32768–60999 覆盖测试固定端口，原先没有保留端口；出站连接占用是待验证原因，原容器已删除，无法确认当时进程。

在共享网络命名空间的拥有者 PostgreSQL 服务设置 ip_local_reserved_ports，保留 35273、38110、38170、38190，避免出站连接自动分配这些端口。已通过 ssh lunar 在独立容器确认该 sysctl 可用；后续 #1908、#1909 的完整测试及实际发布均成功，未再遇到该绑定失败。原冲突进程仍无法追溯。

## #1902–#1905 实际 Jenkins 验证

#1902 npm 审计连接中断，#1903 Docker Hub 元数据查询超时，已为外部步骤加入最多 3 次重试，失败仍阻止发布。

#1904 原 E2E 故障复现：前两项 page.goto 在 30 秒内未完成；现场可用内存约 193 MiB，内存 full pressure 约 38%，Vite 占约 1 GiB，tmpfs 测试数据库占约 604 MiB。测试数据库改用构建独立、退出删除的磁盘卷后，#1905 达到 206/208 通过（16.7 分钟），但还有两个 30 秒超时。

为降低共享节点中的开发模块转换成本，CI 改为先生产构建；2 项 Host/CORS 检查仍使用开发服务器，206 项业务测试使用生产预览及相同 API 代理。保持原业务断言、单 worker、零重试及超时。本地 TypeScript/构建与 206 项业务测试清单验证通过；后续 #1906、#1907 的剩余问题及真实发布结果见下文。

Jenkins 备份目录已准备于持久化挂载 /var/jenkins_home/deploy-backups/dgt-saas（工作区之外），默认 /var/backups/dgt-saas 指向该目录；重建 Jenkins 容器时须恢复该路径或设置 DEPLOY_BACKUP_DIR 指向持久化目录。

## CI 依赖复用

- Dockerfile 在复制业务源码前，仅复制 frontend/package.json、package-lock.json、.npmrc，安装锁定依赖和相应 Chromium 及系统库。PLAYWRIGHT_BROWSERS_PATH 固定为 /opt/playwright，随镜像保留。源码变化不会使依赖安装层失效；锁文件、Node/基础镜像或安装步骤变化会重新安装。
- npm 下载使用 BuildKit 缓存（dgt-ci-npm）；锁文件变化仍能复用已下载且校验完整性的包。
- Go 编译使用外部命名卷 dgt-ci-go-build-cache。launcher 自动创建；compose down --volumes 只移除本轮测试数据卷，不移除此缓存。Go 自身按工具链、平台及源码校验缓存。
- 单元测试添加 -count=1，接口和转换器原本已有 -count=1；持久化编译缓存不代表跳过测试。每轮仍联网执行 npm audit。
- 浏览器、系统库和 node_modules 不再在 runner 启动时重复安装；E2E 前已完成 TypeScript 和生产构建，移除门禁结束后的重复构建。生产镜像仍按原流程独立构建。
- 首次构建或依赖变更需要填充缓存。缓存是可丢弃的提速数据，不能保存数据库、登录态或生产配置。磁盘维护时可在 CI 空闲期间清理 BuildKit 缓存和 Go 缓存卷，下次会重建。

### 实测结果（2026-11-10）

缓存改动提交 `56d7d0c` 已合并并推送两个远端的 main；真实 Jenkins **#1909：SUCCESS**。

| 验证项 | 结果 |
| --- | --- |
| 首次 npm、系统库、Chromium 安装层 | 279.8 秒 |
| 仅增加临时源码文件后的独立镜像构建 | 安装层全部 `CACHED`，整个探针构建 10 秒 |
| 前端单元/组件测试 | 183 文件、1,739 项通过 |
| 开发服务器 Host/CORS 检查 | 2/2 通过 |
| 生产预览业务 E2E | 206/206 通过，6.8 分钟 |
| 后端 race、真实转换器、迁移及 API/posting 集成测试 | 全部通过 |
| 生产发布 | 数据库备份校验、镜像构建、部署、就绪检查和 smoke 全部通过 |
| 清理后缓存与数据 | Go 缓存卷保留，本轮测试数据库卷删除 |

10 秒是源码变化后的**镜像构建探针耗时**，不是整次部署耗时，也不是第二次完整流水线计时。探针镜像未部署，临时文件和镜像标签已清理。完整 E2E 仍然执行，不能把安装提速理解为省掉测试时间。

独立复核线上 `/ready` 返回 ready。证据保存在 Jenkins #1909 控制台及归档，以及主工作区本地文件（不入库）：`.local/jenkins-1909-success.log`、`.local/ci-cache-warm-probe.log`、`.local/ci-cache-verification.md`。

### 维护规则

普通业务源码修改会复用依赖层；修改 package.json、锁文件、.npmrc、安装脚本或基础镜像会使相关层重新构建。Playwright 的版本由锁文件决定，对应浏览器随依赖层一起更新，避免浏览器版本与测试包错配。

保留 Docker/BuildKit 构建缓存及外部卷 `dgt-ci-go-build-cache`，不要在每次发布结束时执行全局 prune。需要回收磁盘时，在 CI 空闲期间按容量清理；缓存删除后下次安装、编译会重新填充，不影响源码和测试数据正确性。节点迁移时缓存可以不迁移，但数据库备份必须独立保留。

## #1906–#1909 最终故障闭环

- #1906、#1907 生产模式暴露了 MUI 图标开发专属 data-testid 定位问题，改用按钮可访问名称；侧栏折叠/展开按钮补充中英文可访问名称，保留原操作和视口断言。
- #1907 的导航超时 trace 确认 Google Fonts 外部样式请求一直未完成，阻塞页面 load。改用锁文件固定的 `@fontsource/plus-jakarta-sans`，400/500/600 字重随应用打包，页面加载不再依赖 Google Fonts 网络可达。
- #1908：真实 Jenkins 完整 208 项 E2E、生产部署及独立就绪核验成功，发布提交 `0c61312`。
- #1909：在依赖预装、Go 编译缓存和去除重复构建后，再次完整测试和真实部署成功，发布提交 `56d7d0c`。缓存优化验证没有跳过用例或放宽断言。
