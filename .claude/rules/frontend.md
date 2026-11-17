# 前端（React）开发规范

组件库（antd）的迁移约定见 `doc/antd-migration-conventions.md`，界面规范见 `doc/frontend-guidelines.md`；本文件补充命名、目录结构、状态管理与数据请求约定，基于 `frontend/src` 现有代码提炼。

## 模块目录结构

`src/modules/<name>/` 下没有严格模板，但遵循这个惯例：

- `api.ts` —— 必有。模块内所有 TypeScript 类型 + API 调用函数（`xxxApi`）都写在这一个文件里，写在类型定义下方。**没有单独的 `types.ts`，不要新建**。
- `components/` —— 仅当模块需要可复用子视图组件时才建。
- `pages/` —— 路由页面组件，文件名以 `...Page.tsx` 结尾（如 `EmployeeListPage.tsx`）。
- 纯后端配置类模块（`position_config`、`tech_stack_config`、`wecom`）可以只有 `api.ts`，没有 `pages/`。

## 组件命名

- 文件名 PascalCase，与导出的组件名一致。
- **统一用具名导出** `export function ComponentName(...)`，一个文件一个组件，不要用 default export。
- 共享组件通过 `src/components/index.ts` 做 barrel re-export。
- 大页面组件（如 `EmployeeListPage.tsx`）把弹窗、抽屉、表格列定义都写在同一个文件里是本仓库现有风格，不必主动拆分成多个小文件。
- **一件事只有一份实现**：同一张屏（403/404、链接失效、列表页外壳、状态标签、选择条……）在多处各画一遍的，合并成一个（`NoAccessPage`、`NotFoundPage`、`NoticeScreen`、`ListPageShell`、`StatusChip`、`SelectionBar`）。发现第二份时先删旧的，再改调用处。

## 城市（Base 地）

**城市一律选字典，不要再新写文本城市字段**：省-市两级来自 `districts`（`GET /api/districts`，GB/T 2260 码），控件用共享的 `CityField`（`@/components`）：

- 值是 `{ code, text }`；`code` 是区划码，`text` 只在没有 code 时才有意义（「其他（手填）」，海外/别名/未知）。提交换城市时用 `cityFields()` 拆成**二选一**的请求参数（有 code 就只发 `district_code`，否则只发文本）。
- `allowOther={false}` 用于没有手填通道的地方（职场：它的详细地址才是自由的）。`includeNone` 给筛选用（「未填」哨兵 `CITY_NONE`）。
- 显示城市一律用共享的 `cityLabel(name, nameEn, text)` 或 `<CityName name nameEn text />`（`@/components`）：英文界面取 `district_name_en`，中文取 `district_name`，两者都没有时回落手填的文本列（英文名缺失就回落中文名）。**不要只看文本列**，否则选了字典的人会显示为空；后端省份已经拼成 `省 / 市`。
- 字典数据集的来源、许可与再生成办法写在 `backend/migrations/000236_districts.up.sql` 头部；不要手改字典，也不要凭记忆加城市码。

## 图标

**图标只从 `@/ui/icons` 取，不要在页面里直接 import `@ant-design/icons`**（`src/components/icons.test.ts` 会把关：既不允许一个词指向两个图形，也不允许别处直接引那个包）。那份文件就是全站的图标词汇表——**一个词一个图形，图形可以共享**，换自绘 SVG 时也只改它一处。

尺寸与颜色同样从那里取，不要在手写魔法数字：

- 尺寸用 `ICON_SIZE`（`widget` 10 密集控件里的小标记 / `sm` 12 配 caption / `md` 14 配正文（默认）/ `lg` 16 配 body1、工具栏、树行 / `xl` 20 弹窗与区块标题、KPI）与 `ICON_DISPLAY`（`tile` 32 拖放区与工具块 / `hero` 64 公开页的大标记）。独立展示类（空态、拖放区）的尺寸属于版面，写 `ICON_DISPLAY`，不要塞进 `ICON_SIZE` 那几档。
- 颜色用 `palette.*` 或 `sx` 里的 token（`'primary.main'` 等），**不要写裸十六进制**（`#F59E0B` 这类一律换成 `palette.warning.main`）。
- 图标是纯装饰时写 `aria-hidden`（见「无障碍」一节）；它是某条信息唯一载体时反过来自己带名字并加 `tabIndex={0}`。

## 无障碍

控件必须有名字那条写在下面「筛选控件的名字写在控件里」一节（逐屏由 `frontend/e2e/control-names.spec.ts` 读无障碍树把关），这里只写其余两条：

- **名字要正好等于标签**：Chromium 把 CSS 生成内容（伪元素）算进 label 文本，星号别用 `::before`/`::after` 画（见「表单」一节的 `formConfig`）。
- **装饰性图标写 `aria-hidden`**：antd 图标渲染成 `role="img" aria-label="reload"`，旁边的文字已经说了它是什么，不写就会被读成「刷新，reload 按钮」——写 `aria-hidden`（**属性写在 `/>` 之前**）。图标是某条信息唯一的载体时（如表格行里的警示图标）反过来：自己带 `aria-label`，并加 `tabIndex={0}`（否则键盘够不到）。

## 状态管理（Zustand）

只有 `authStore` 一个全局 store（`src/store/authStore.ts`），用扁平 `create<State>((set, get) => ({...}))`，**不用 `create<T>()(...)` 柯里化写法，不用 `persist`/`devtools` 中间件**——需要持久化时在 action 内手动读写 `localStorage`。

模块内部的 UI 状态（弹窗开关等）用组件内 `useState`，**不要为单个模块新建 zustand store**，除非状态确实需要跨多个页面共享；表单值交给 antd `Form` 管，不另外摆一份 `useState`。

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

`report` 模块的报表页同样用 `useQuery`；Go 报表接口（`/api/reports/*`）的分页接口每页最多 100 条，需要全量数据（表格 + 汇总统计）时用 `reportApi.getAllPages()`，query key 统一以 `'reports'` 开头。

## API 客户端

统一走 `src/api/client.ts` 的 axios 实例 `apiClient`，请求拦截器自动注入 `Authorization: Bearer <access_token>`（从 `localStorage`），响应拦截器已解包到 `response.data`，401 时自动尝试 `/api/auth/refresh` 后重试一次。**新增模块 API 调用要用 `apiClient`，不要新建 axios 实例或用裸 `fetch`**（唯一例外：需要带请求头的 POST 流式 SSE，如 `exam`、招聘漏斗 AI 洞察，它们自己复用 `apiBaseURL` / `refreshAccessToken`）。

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

**两个文件必须说同样的话**：key 的位置一一对应（英文多出的 `_one`/`_other` 是 i18next 的复数形式，中文不需要），插值名两边一致 —— `src/locales/locales.test.ts` 守着这两条。改语言文件时按行插入，不要用脚本整文件重写（会把无关行的缩进一起洗牌）。

**列表用 `listJoin`**（`src/utils/list.ts`）拼名字，不要写死 `、` 或 `, `：英文界面里的 `、` 是错字，中文界面里的 `, ` 是没写完的句子。例外：拼出来还要被解析回去的（人才库标签输入框、导入告警代码）和后端/SQL 标识符（设置页表名）保留普通分隔符。

## 客户名的显示

客户一律用 `@/components` 的 `ClientName`（或非 JSX 处用 `clientLabel(short_name, name)`）：桌面显示**简称**，`title` 挂了全名，鼠标停一下就能看到法定全称；没有简称的客户回落成全名，不报错也不留空。接口字段名是 `client_short_name`（嵌套时是 `short_name`）。这条与 i18n 的「一个词一份实现」同一个道理：同一个客户在列表、报表、认证、项目里必须读起来是同一个名字。

**唯一的例外是发票的常用抬头（`invoice/components/PartyManager.tsx`）**：那里显示客户的**法定全名**，因为抬头就是开给谁的正式名称（发票是要交给客户与税务的文书），简称在那里是无效的。**不要再把它「对齐」成简称**——想做的话要连同保存时的「按名字反查 client_id」（`clientOptions.find((o) => o.name === client_text)`）一起改，否则选完保存会把 `client_id` 悄悄清空。例外只有这一处；发票之外的任何屏幕都走简称。

## 表单（antd `Form`）

弹窗和页面里的可编辑值用 antd `Form` + `Form.Item`，校验写在 `rules` 里，错误信息显示在字段下面：

```tsx
const [form] = Form.useForm<Values>()

<Modal ... footer={[<Button key="cancel" onClick={onClose} />, <Button key="ok" type="primary" onClick={() => form.submit()}>...]}>
  <Form form={form} layout="vertical" onFinish={save} initialValues={...}>
    <Form.Item name="name" label={t('x.field.name')} rules={[{ required: true, message: t('x.message.nameRequired') }]}>
      <Input />
    </Form.Item>
  </Form>
</Modal>
```

- **校验写在 `rules` 里，不写手动的 `if (!x) return toast.error(...)`**：提示留在字段下面，比弹一次就消失的 toast 好找；提交按钮走 `form.submit()`，校验通过了才进 `onFinish`。
- **必填星号只在 `src/theme/formConfig.tsx` 里画一次**（经 `ConfigProvider form` 生效，测试渲染器同样带上）：antd 默认用 `::before` 的生成内容画星号，Chromium 会把生成内容算进 label 文本，字段的可及名会变成 `* 名称`；那里的星号是 `aria-hidden` 的 `span`，名字仍然正好等于标签。
- **`noStyle` 的 `Form.Item` 不画错误信息**：需要报错的字段不要 `noStyle`；一行并排几个框（如薪资上下限）用 `alignItems: 'flex-start'`，旁的文字和短横按固定控件高度（32）对齐。
- **读表单的值用 `useFormValues(form, initial)`**（`src/hooks/useFormValues.ts`），不要写 `Form.useWatch([], form) ?? initialValues`：表单在字段挂载完之前是未连接的，弹窗的 body 在浏览器里晚一拍才挂，所以第一次读到的是**空对象**（`??` 接不住），照着读 `values.x.trim()` 就整页崩（e2e 抳到过）。这个 hook 把初值垫在下层。
- **跨字段规则**用 `dependencies` + `validator`（如「下限不能大于上限」挂在「上限」上）。
- **`Field` 留给没有 Form 的地方**（筛选行等）；表单控件名字由 `Form.Item label` 写在旁边，它同时把 label 的 `for` 和控件的 `id`、`aria-describedby`/`aria-invalid` 接好。
- 迁移已完成（弹窗与页面内表单全部换完，仍留 `Field` 的只有筛选行、自动保存的设置、只读展示）；迁移里踩到的两个真坑记在 `doc/antd-migration-conventions.md`（读值用 `useFormValues`；必填星号由 `formConfig` 画）。**新写的表单一律用 `Form`**。

## 页面高度策略（IMPORTANT）

**禁止在页面组件里使用 `calc(100vh - Xpx)` 魔法数字。**

### 布局层（AppLayout）

`AppLayout` 的 main 区域已固定为：

```tsx
sx={{
  height: 'calc(100vh - 40px)',  // 40px = AppBar 高度
  overflow: 'auto',
  p: 2,
}}
```

这是唯一允许出现 `100vh` 的地方。main 是整个内容区的滚动根，其内部组件通过 `height: '100%'` 向下传递高度。

### 页面组件（撑满页面型）

页面根 Box 用 `height: '100%'`，内部用 flex column 分配空间：

```tsx
<Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
  <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
    {/* 固定高度区域（筛选栏、Tabs 等）加 flexShrink: 0 */}
    <CardContent sx={{ flexShrink: 0 }}>{filters}</CardContent>
    {/* 可滚动内容区 */}
    <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto' }}>
      {children}
    </Box>
  </Card>
</Box>
```

**关键点：**
- `flex: 1` 的子项必须同时加 `minHeight: 0`，否则浏览器不会 clip（flex 默认 `min-height: auto`）
- 滚动发生在离数据最近的容器上，页面本身不滚动
- `overflow: hidden` 加在 Card 上，`overflow: auto` 加在内容 Box 上
- `ListPageShell` 组件已封装了上述模式，列表页优先使用它

### 嵌入型组件（非全页）

如 `RoleManagement` 这类嵌入在其他页面里的组件，DataTable 容器用固定像素高度（如 `height: 500`），不要用 `calc(100vh - Xpx)`。

### 禁止写法示例

```tsx
// ❌ 禁止 —— 魔法数字，与实际布局偏移无关联
<Box sx={{ height: 'calc(100vh - 80px)' }}>
<Box sx={{ height: 'calc(100vh - 140px)' }}>
<Box sx={{ height: 'calc(100% - 200px)' }}>  // 在 flex 容器内猜测兄弟元素高度

// ✅ 正确
<Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
<Box sx={{ flex: 1, minHeight: 0, overflow: 'auto' }}>
```

## 页面内边距（IMPORTANT）

**页面内容离白色面板边缘的距离只在一个地方设置：`AppLayout` 里包着 `<Outlet />` 的白色面板（`p: { xs: 1.5, sm: 2 }`，窄屏 12px、`sm` 以上 16px）。页面和共享组件一律不再自己加外边距。**

- 页面根节点用 `<Box>` 或 `height: '100%'` 的 flex 容器即可，**不要写 `p: 2` / `px: 2`**；`ListPageShell`、`ReportLayout` 也不带内边距。
- 页面里的标签栏（`Tabs`）同样不加 `px`：它的底部分隔线随面板内边距缩进，与下面的内容左对齐。标签栏下方的间距用 `pt: 2`。
- 要改全站页边距，只改 `AppLayout` 那一处。
- `ListPageShell` 的 Card 不裁剪（`overflow: 'visible'`、无圆角）：它的边缘就是内容边缘，裁剪会切掉边缘控件的聚焦光圈、阴影和浮动标签。
- 回归检查：`frontend/e2e/layout-padding.spec.ts` 量每个页面根节点离面板边缘的距离（桌面 16px、窄屏 12px），新增页面时把路由加进它的 `PAGES`。

## AppBar 操作按钮规范（IMPORTANT）

### 放置机制

顶栏 `AppBar` 只保留面包屑，不放任何操作按钮（`usePageActions`/`pageActionsStore`/`HeaderActionButton` 已删除，不要再使用或重新引入）。页面级操作按钮统一渲染在内容区，放置方式按页面结构选：

1. **`ListPageShell` 的 `actions` prop**（大多数列表页）— 与 `filters` 同一行，靠右显示，内部用普通 MUI `Button`
2. **页面自建的内容区头部行**（没有用 `ListPageShell` 的页面，如 `CandidateKanbanPage`）— 在内容顶部自行加一个 `justifyContent: 'flex-end'` 的 `Box` 放按钮
3. **`ReportLayout`**（报表页）— 基于 `ListPageShell` 封装：`filters` 在左，刷新/导出格式/导出在右，`summary` 放统计行，表格用 `DataTable` 填满剩余高度。页面标题只在 AppBar 面包屑里，页内不再重复渲染标题

**筛选控件（搜索框、下拉筛选）一律放在 `ListPageShell` 的 `filters` prop（或对应内容区头部）**，不要和操作按钮混进同一个 prop；页签（Tabs）、统计行、提示 Alert 不是筛选，放在内容区顶部（固定高度，`flexShrink: 0`），表格容器给 `minHeight`（如 280）并让外层滚动，避免上方内容把表格挤没。表格上方的汇总统计统一用 `PageStats`（一行 "标签: 值"），不要再用大统计卡片。

**筛选控件的名字写在控件里**（`FilterSelect` / `FilterInput` 的必填 `label`，下拉是 `prefix`、搜索框是 `placeholder`）——那几个字既是读者在框里看到的，也是读屏软件读到的；表单控件则把名字写在旁边（`Field label`）。名字放不进框里的（`Segmented`、`TreeSelect`、`Checkbox`）留一行旁标，不要和「名字在框里」的控件混排（`EmployeeListPage` 的筛选行即此例）。**任何控件都必须有名字**，逐屏由 `frontend/e2e/control-names.spec.ts` 读无障碍树把关。

### 按钮顺序（从左到右）

```
[视图切换 text] → [刷新 text] → [次要操作 outlined] → [主操作 contained]
```

- **视图切换**（如"看板视图"）：`variant` 默认（text），带图标，可选
- **刷新**：`variant` 默认（text），`startIcon={<RefreshIcon />}`，几乎所有页面都应有
- **次要操作**（导入、导出、批量上传等）：`variant="outlined"`
- **主操作**（新建、添加）：`variant="contained"`

### 各页面现状（参考）

| 页面 | 按钮顺序 |
|------|---------|
| 员工管理 | 刷新(text) → 导入(outlined) → 添加员工(contained) |
| 客户管理 | 刷新(text) → 导入(outlined) → 新建(contained) |
| 项目管理 | 刷新(text) → 导入(outlined) → 新建(contained) |
| 资产管理 | 刷新(text) → 新建(contained) |
| 用户管理 | 刷新(text) → 新建(contained) |
| 候选人管理 | 看板视图(text) → 刷新(text) → 批量上传简历(outlined) → 新建候选人(contained) |
| 人员分配 | 刷新(text) → 重新计算(outlined) |
| 报表页 | 刷新(text) → 导出格式(select) → 导出(outlined) *(ReportLayout 内置)* |

### 刷新实现

优先用 `queryClient.invalidateQueries`，不需要 `refetch`：

```tsx
import { useQueryClient } from '@tanstack/react-query'
const queryClient = useQueryClient()
// ...
<Button startIcon={<RefreshIcon />} onClick={() => queryClient.invalidateQueries({ queryKey: ['employees'] })}>
  {t('common.action.refresh')}
</Button>
```
