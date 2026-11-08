# 依赖安全修复（2026-11-08）

在 `codex/security-business-integrity-fixes` 上继续处理上轮剩余 15 项 npm 告警，包含生产依赖和开发依赖，不使用 `--force`、`--legacy-peer-deps` 或审计忽略列表。

## 逐项处理

| 依赖链 | 修复 | 验证重点 |
| --- | --- | --- |
| SheetJS `xlsx` 0.18.5 | 改用官方 CDN 的 0.20.3，锁文件固定下载地址及完整性摘要 | 原有导入导出接口；新增 XLS/XLSX 前导零、空单元格与日期格式回归 |
| Vite / esbuild | Vite 8.3.6、React 插件 6.2.1，移除旧构建依赖链 | TypeScript、生产构建、浏览器业务流程 |
| Vitest / Tinypool / mocker / vite-node | Vitest 5.1.0 | 全量组件测试；适配重复 `spyOn` 保留调用记录的行为 |
| React Router | 7.18.5 | 页面导航、登录、公共页面、刷新及业务 E2E |
| TypeScript ESLint / minimatch | parser/plugin 8.72.1；仅在 typescript-estree 链中覆盖 minimatch 为 11.0.5 | ESLint 检查、project-service 的 allowDefaultProject 匹配和类型程序构建 |

TypeScript ESLint 上游仍声明 minimatch `^10.2.2`，会解析到受影响版本；限定 override 避免影响其他使用旧版 API 的依赖。待上游采用安全版本后可移除 override。

SheetJS 的 npm 发布停留在旧版本，不能仅靠 `npm update xlsx` 修复。官方 CDN 版本已经跨过两项已知漏洞的修复版本；以后还需关注官方公告，npm 审计不代表覆盖该发布源的所有未来公告。

## 开发与发布配置

- 开发服务器只绑定 `127.0.0.1`，移除 `allowedHosts: true`，恢复 Host 校验；新增不可信 Host 返回 403、任意来源不获得跨域读取授权的测试。
- Node 要求为 22.12+ 的 22.x、24.x 或 26+，推荐 Node 24 LTS；生产构建镜像采用 `node:24-alpine`。
- `.npmrc` 启用 `engine-strict`，不满足 Node 要求时安装失败，避免只留下容易忽略的警告。
- Docker 构建上下文排除本机 node_modules、构建输出、Playwright 登录态与本地环境文件，防止 macOS 依赖覆盖 Linux 安装结果。
- CI 在 `npm ci` 后执行 `npm audit --audit-level=moderate`，审计或网络查询失败会阻止继续发布。
- 笔试刷新测试只清空刷新前的 spy 调用记录，仍断言恢复的答案与严格递增的保存序号；没有放宽业务断言。

## 官方依据

- [SheetJS 安装与官方发布源](https://docs.sheetjs.com/docs/getting-started/installation/nodejs/)
- [SheetJS 原型污染修复公告](https://cdn.sheetjs.com/advisories/CVE-2023-30533)
- [SheetJS ReDoS 修复公告](https://cdn.sheetjs.com/advisories/CVE-2024-22363)
- [Vitest 5 迁移说明](https://vitest.dev/guide/migration/)
- [Vite 8 迁移说明](https://vite.dev/guide/migration.html)
- [React Router 7 迁移说明](https://reactrouter.com/7.18.5/upgrading/v6)

## 路由升级的业务回归

React Router 7 的导航提交时机暴露了候选人转员工的竞态：写入成功后使候选人缓存失效，会在页面切换完成前再次请求已关联的旧草稿，错误处理随后重复后退。现在在创建/关联成功时标记流程已完成，忽略这个旧草稿的错误导航。既有首次草稿加载失败仍正常报错；两条候选人转员工 E2E 保留原路径和数据断言。

验证在基于 `68529d3` 的独立 worktree、测试槽 2 中执行，不混入同时进行的 Ant Design 迁移。

复用测试库时，迁移 224 曾把已有自定义测试角色的招聘范围改为 `all`；三个测试夹具原先 `ON CONFLICT DO NOTHING`，不能恢复其声明的 own/department 范围。现改为显式更新夹具范围，原 404、计数和数据不变断言全部保留。已在错误范围的库上复现失败，修复后这三个接口用例通过。

侧栏 E2E 在冷加载路由时出现时序问题：URL 已改变，但懒加载页面尚未提交，立即再次悬停没有触发菜单打开。测试增加目标页面的项目筛选框可见断言后再操作，保留原有导航、菜单显示/隐藏和 Escape 断言；连续五轮共十项验证通过。生产侧栏代码未修改。

## 验证记录

- `npm audit --json`：总计 0（critical/high/moderate/low/info 均为 0）；范围包含生产与开发依赖。
- 前端单元/组件测试：183 个文件、1739 项通过。
- Go 单元测试（含 race）、真实转换器测试及 API 集成测试全部通过；三个招聘范围夹具在修复后通过完整接口测试。
- 本地前端生产构建、Node 24 Alpine Docker 构建通过。验证镜像为 `dgt-frontend-security-check:verified`。
- 完整 E2E：修复等待时序后，从重置的测试库重跑 208/208 全部通过（12.2 分钟），包含两条候选人转员工流程、结算及开发服务器防护。
- 验证方式：先执行 `TEST_ENV_SLOT=2 make test-all`，单元、转换器及 API 全部通过，E2E 为 207/208；只修改侧栏测试的页面就绪等待后，重复验证侧栏 10/10，再重置测试库重跑完整 E2E 208/208。各门禁阶段均已通过，不宣称最后一次 `make test-all` 单次全绿。

所有集成测试使用隔离测试槽 2，不操作本地开发业务数据或生产环境。0 项审计告警只代表本次依赖审计覆盖范围内没有已知告警，不代表不存在未知漏洞。
