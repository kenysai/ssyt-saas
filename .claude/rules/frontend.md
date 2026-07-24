# 前端（React）开发规范

MUI 主题/组件用法见 `doc/frontend-guidelines.md`；本文件补充命名、目录结构、状态管理与数据请求约定，基于 `frontend/src` 现有代码提炼。

## 模块目录结构

`src/modules/<name>/` 下没有严格模板，但遵循这个惯例：

- `api.ts` —— 必有。模块内所有 TypeScript 类型 + API 调用函数（`xxxApi`）都写在这一个文件里，写在类型定义下方。**没有单独的 `types.ts`，不要新建**。
- `components/` —— 仅当模块需要可复用子视图组件时才建。
- `pages/` —— 路由页面组件，文件名以 `...Page.tsx` 结尾（如 `EmployeeListPage.tsx`）。
- 纯后端配置类模块（`position_config`、`tech_stack_config`、`wecom`）可以只有 `api.ts`，没有 `pages/`。

## 组件命名

- 文件名 PascalCase，与导出的组件名一致。
- **统一用具名导出** `export function ComponentName(...)`，一个文件一个组件；`App.tsx` 是唯一的 default export 例外。
- 共享组件通过 `src/components/index.ts` 做 barrel re-export。
- 大页面组件（如 `EmployeeListPage.tsx`）把弹窗、抽屉、表格列定义都写在同一个文件里是本仓库现有风格，不必主动拆分成多个小文件。

## 状态管理（Zustand）

只有两个全局 store（`src/store/authStore.ts`、`pageActionsStore.ts`），都用扁平 `create<State>((set, get) => ({...}))`，**不用 `create<T>()(...)` 柯里化写法，不用 `persist`/`devtools` 中间件**——需要持久化时在 action 内手动读写 `localStorage`。

模块内部的 UI 状态（弹窗开关、表单数据等）用组件内 `useState`，**不要为单个模块新建 zustand store**，除非状态确实需要跨多个页面共享。

消费时用 selector：`useAuthStore(s => s.hasPermission)`。

## 数据请求（React Query）

`useQuery`/`useMutation` 直接写在页面组件里调用 `api.ts` 里的函数，**没有 `useEmployees()` 这类自定义 hook 封装**，新代码延续这个写法，不要为每个模块单独造 hooks 层。

Query key **统一用命名空间数组形式**：`['employees', search, paginationModel]`，第一个元素是复数资源名（对应后端路由）。仓库里存在个别历史上的短横线字符串 key（如 `['asset-stats']`），**新代码一律用数组形式，不要再模仿这些旧写法**。`invalidateQueries` 只需匹配 base key（如 `['employees']`），依赖部分匹配。

```ts
const { data } = useQuery({
  queryKey: ['employees', search, paginationModel],
  queryFn: () => employeeApi.list({ ...search, page: paginationModel.page + 1, page_size: paginationModel.pageSize }),
  placeholderData: keepPreviousData,
})
```

`report` 模块用自定义 `useReport()` + 原生 `fetch()`，是历史遗留的例外，不要作为新模块的参考模式。

## API 客户端

统一走 `src/api/client.ts` 的 axios 实例 `apiClient`，请求拦截器自动注入 `Authorization: Bearer <access_token>`（从 `localStorage`），响应拦截器已解包到 `response.data`，401 时自动尝试 `/api/auth/refresh` 后重试一次。**新增模块 API 调用要用 `apiClient`，不要新建 axios 实例或用裸 `fetch`**（`report` 模块的 `fetch` 用法是例外，不是推荐做法）。

返回类型统一走 `src/api/types.ts` 的 `ApiResponse<T>` / `PaginatedResponse<T>`。

## TypeScript 类型命名

类型直接定义在对应模块 `api.ts` 顶部，命名规律：

- 实体：裸名词，如 `Employee`、`Department`
- 创建/更新请求体：`Create<Entity>Request`、`Update<Entity>Request`
- 关联/嵌套类型：`<Entity><Relation>`，如 `EmployeeDepartment`
- 联合类型枚举 + 展示文案：`type BaseLevel = 'intern' | 'junior' | ...` 配对 `const BASE_LEVEL_LABELS: Record<BaseLevel, string>`（全大写下划线命名 label map）
- 批量导入：`Import<Entity>Row`、`Import<Entity>Result`

## i18n

翻译文件是 `src/locales/zh.json`（默认/fallback）与 `en.json`，key 命名规则固定为 `<module>.<category>.<key>`：

- `<module>` 对应模块目录名（`employee`、`report`……），跨模块通用文案放 `common.*`
- `<category>` 从固定小集合里选：`action`/`field`/`filter`/`status`/`dialog`/`drawer`/`toast`/`warning`/`audit`/`import`/`column`/`label`/`placeholder`/`message`
- 插值用 `{{var}}`，如 `t('employee.dialog.deleteConfirm', { name })`

新增文案前先看 `common.*` 里是否已有可复用的通用 key，避免重复翻译。

## 表单（现状说明，非既有规范）

`react-hook-form` + `zod` 已在 `package.json` 里，但**代码里目前零使用**，所有现有表单都是手写 `useState` + 内联 `onChange` + 手动 if 校验。如果新功能要引入 RHF+zod，仓库里没有既有约定可参考，落地前请先和用户确认 schema 文件放哪、命名规则怎么定，不要凭空捏造"现有规范"。
