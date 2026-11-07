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

## 验证记录

最终审计与完整门禁结果将在验证完成后记录。所有集成测试使用隔离测试库，不操作本地开发业务数据或生产环境。
