# 后端（Go）开发规范

基于 `backend/internal` 现有代码提炼，新代码遵循同一层次结构与错误处理方式。

## 模块结构

模块位于 `internal/modules/<name>/`，扁平结构（不分子目录），按文件名区分层次：

- `handler.go` — 解析 gin 请求，调用 service，把 sentinel error 映射为 HTTP 响应
- `service.go` — 业务逻辑、校验、编排多个 repository 调用、写审计日志
- `repository.go` — 原始 SQL（pgx），一个方法对应一个查询
- `model.go` / `models.go` — 结构体 + `Create*Request`/`*Response`/`*Filter` DTO，`json` tag 用 snake_case

路由注册两种写法并存（`RegisterRoutes(router, handler)` 独立函数 或 `(h *Handler) RegisterRoutes(rg)` 方法），新模块任选一种即可，不必强改老模块。

**IMPORTANT**：业务逻辑必须留在 service 层，handler 保持"薄"（只做参数解析与响应映射），这是仓库既有约定（见 `.claude/rules/domain.md`）。

## 数据库访问

- 驱动：`pgx v5` + `pgxpool`，全局唯一 `*pgxpool.Pool` 注入各 Repository。禁止引入 gorm/sqlx/ent 等其他 ORM。
- **事务模式**：统一手动 `Begin`/`defer tx.Rollback(ctx)`/`tx.Commit(ctx)`：

```go
tx, err := r.pool.Begin(ctx)
if err != nil {
    return err
}
defer tx.Rollback(ctx)

if _, err := tx.Exec(ctx, `...`, args...); err != nil {
    return err
}
return tx.Commit(ctx)
```

- 动态 WHERE 子句用 `fmt.Sprintf` 拼接片段没问题，但**参数值永远通过 `$1, $2...` 占位符 + `pool.Query(ctx, query, args...)` 传递**，不要把用户输入拼进 SQL 字符串。
- **IMPORTANT / 历史踩坑**：`pool.Query` 返回的 `rows` 必须在每条退出路径（正常结束、error return、循环内下一次查询前）都调用 `rows.Close()`，否则连接不会归还连接池，会导致连接池耗尽（`git log`: "close pgx rows per iteration in export to avoid connection pool exhaustion"）。单次查询优先用 `defer rows.Close()`；如果一个请求里循环发起多次 `Query`（如导出多张表），必须在每次循环体内显式 `rows.Close()`，不能只在函数末尾 defer 一次。

## 错误处理

优先使用 sentinel error（package 级 `var ErrXxxNotFound = errors.New(...)`），handler 用 `switch err { case ErrX: response.NotFound(...) }` 映射状态码。`internal/pkg/errors.AppError`（`Code`/`Message`/`Details`/`Err`）也存在，适合需要结构化 `Details` 的场景，两种风格都可用，但同一模块内不要混用。

HTTP 响应统一走 `internal/pkg/response` 的 helper（`OK`/`Created`/`NotFound`/`BadRequest`/`ValidationError`/`InternalError` 等），响应体固定：

```json
{ "success": true, "data": {...} }
{ "success": false, "error": { "code": "NOT_FOUND", "message": "...", "details": null } }
```

不要手写 `c.JSON(...)` 绕开 response helper。

## 软删除

所有带 `deleted_at` 的表禁止真删（`DELETE FROM`），一律走 `UPDATE ... SET deleted_at = $n WHERE id = $1 AND deleted_at IS NULL`。**IMPORTANT**：每一个针对可软删表的 `SELECT`/`UPDATE` 查询，只要没有专门理由要看到已删除记录，必须带上 `deleted_at IS NULL`——这里没有 ORM 全局 scope 兜底，漏写是最容易犯的错。

## 迁移

使用 `golang-migrate`，文件放在 `backend/migrations/`（不在 `internal/` 下），命名 `NNNNNN_description.up.sql` / `.down.sql`（6 位数字前缀 + snake_case 描述）。**IMPORTANT / 禁令**：数据库 schema 变更必须通过新增迁移文件完成，禁止手动改线上表结构或跳过迁移工具。

## 参考数据与「字典 + 手填」型字段

`districts`（省/市，GB/T 2260 码，`backend/migrations/000236_districts.up.sql` 头部写了数据集来源与再生成办法）是本仓唯一的城市字典。业务字段用「**码 + 文本**」两条通道表达「选字典 / 其他（手填）」：`district_code` 外键 + 原文本列，外加 `CHECK (district_code IS NULL OR base_city IS NULL)` 保证两者互斥（employees/candidates/job_vacancies 即此例；workplaces 只有码，因为它没有文本通道）。

- 回填迁移的固定写法：`text_key(d.name) = text_key(列)`，**先 level 2（市）再 level 1（省）且不覆盖已填的**，未命中（`未知`、海外、别名）保留文本——不要猜别名，也不要 NULL 掉匹配不上的值。
- 写入时同样二选一（给码就清文本、给文本就清码），数据库约束的错误码要映射成与预检相同的业务码（`EMPLOYEE_CITY_CONFLICT` / `RECRUIT_CITY_CONFLICT` / …），否则并发下同一种错会说出两种话。
- 显示名一律走 `district.DisplayNames`（省份拼成 `省 / 市`），查询里用 `COALESCE(base_city, '')` 防 NULL 扫描崩。
- **新加引用列时，`backend/internal/testutil` 与 `scripts/test-db.sh` 的「重置后重放」机制要一起考虑**：`reset.sql` 会 TRUNCATE 业务表并按文件名重放 `*_seed.up.sql`，所以把 `base_cities` 指向字典的那种「后加列 + 回填」要写成可重放的文件（`000241_base_cities_district.up.sql` 即此例），否则重置后的库会全部退化成「不在字典中」。

## 鉴权

- gin `AuthMiddleware.RequireAuth()` 校验 `Authorization: Bearer <token>`（或 query/cookie），JWT 用 `golang-jwt/jwt/v5`。
- **开发模式特例**：`isDevMode` 且 token 前缀为 `mock-dev-token` 时会注入 `admin` 角色的假 claims，跳过真实校验——这只应存在于本地开发环境，任何生产相关配置改动都要确认 `isDevMode` 为 false。
- `RBACMiddleware.RequireRole`/`RequireDBPermission` 做角色与权限校验，handler 内判断单个权限用 `HasDBPermission`；`InjectDataScope()` 只负责把 `data_scope`（`all`/`department`）注入 context，具体过滤逻辑要在 handler 里手动应用（如 `if auth.GetDataScope(c) == "department" { filter.DepartmentIDs = auth.GetScopeDeptIDs(c) }`），不是自动生效的，新增按部门过滤的接口时别忘了加这一步。

## 日志

`app/router.go` 等中间件层用 `zap` 结构化日志；部分模块（如 `employee`）残留 `log.Printf`/`fmt.Printf` 调试输出。新代码统一用 `zap`，不要再引入 `log`/`fmt.Printf`。

## 已知隐患（写代码时注意，不必主动修复）

- `employee/service.go` 中存在忽略错误的 best-effort 模式（`emp.Departments, _ = s.repo.GetEmployeeDepartments(...)`），新代码不要照抄这个模式；如确实需要 best-effort，至少要记录日志。
