# DGT-SaaS 前端开发规范

本文是前端的入门概览。**具体约定（命名、目录、状态管理、数据请求、页面高度与边距、按钮顺序、i18n 等）以 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 为准**，两者冲突时以它为准。

## 技术栈

- **框架**: React 18 + TypeScript + Vite
- **组件库**: [Ant Design v6](https://ant.design/components/overview-cn)（`antd`），旧 MUI 组件已经全部替换，迁移约定见 [`doc/antd-migration-conventions.md`](./antd-migration-conventions.md)
- **图标**: [@ant-design/icons](https://ant.design/components/icon-cn)（`@/ui` 里保留的 MUI 时代别名如 `AddIcon` 仍可用）
- **数据表格**: `src/components/DataTable.tsx`（封装 antd `Table`），业务页面只用它
- **图表**: [@antv/g2](https://g2.antv.antgroup.com/)
- **拖拽**: [dnd-kit](https://dndkit.com/)（组织架构树、职位配置排序）
- **状态管理**: [Zustand](https://zustand-demo.pmnd.rs/)，只有 `authStore` 一个全局 store
- **数据请求**: [TanStack Query](https://tanstack.com/query/latest) + `src/api/client.ts` 的 axios 实例
- **国际化**: react-i18next（`zh` 默认，`en`）
- **测试**: Vitest + React Testing Library（组件/单元）、Playwright（端到端），见 [`.claude/rules/testing.md`](../.claude/rules/testing.md)

表单用 antd 的 `Form` + `Form.Item`（校验写在 `rules` 里），日期用 antd `DatePicker` 或原生 `type="date"`，按月份范围选择用自己的 `MonthRangePicker`。

## 项目结构

```
frontend/src/
├── app/            # 应用入口：providers.tsx（全局 Provider、主题）、router.tsx（路由、菜单守卫）
├── api/            # axios 实例（client.ts）、SSE（sse.ts）、通用类型
├── components/     # 共享组件，经 index.ts 统一导出（见下表）
├── layouts/        # 页面外框：MainLayout（带菜单，即 AppLayout）、AuthLayout（登录）、PublicLayout（链接打开的公开页）
├── pages/          # 不属于某个业务模块的页面：仪表盘、设置、登录
├── modules/        # 业务模块，每个模块有 api.ts、pages/、必要时 components/
├── store/          # Zustand store
├── theme/          # 主题：theme.ts（组件样式）、palette.ts（色彩）
├── locales/        # zh.json、en.json
└── utils/          # 日期、错误信息、导入文件解析等
```

### 共享组件

| 组件 | 用途 |
|---|---|
| `AppLayout` | 主布局：侧边栏、面包屑、白色内容面板（**页面内边距只在这里设置**） |
| `ListPageShell` | 列表页外壳：筛选行 + 操作按钮 + 撑满剩余高度的内容区（报表页的 `ReportLayout` 也用它） |
| `FilterBar` | 唯一的筛选行：左筛选右操作，换行不裁剪；控件高度只在这里定 |
| `FilterSelect` / `FilterInput` | 筛选控件门面：`label` 必填，名字写在控件里（下拉是 `prefix`，搜索框是 `placeholder`） |
| `DataTable` | 数据表格（封装 DataGrid） |
| `DetailDrawer` / `DetailSection` / `DetailField` | 右侧详情抽屉及其内的分组、"标签 值"行 |
| `ConfirmDialog` / `ImportDialog` | 确认框、批量导入 |
| `PageStats` | 表格上方的一行汇总 |
| `StatusChip` | 状态标签 |
| `NoAccessPage` / `NotFoundPage` | 没权限的页面、地址不存在的页面（antd `Result`） |
| `NoticeScreen` | 公开链接页的「链接不能用」屏（封装的 antd `Result`） |
| `useToast` | 消息提示 |

## 使用约定

### 导入与样式

从 `antd` 具名导入，优先用库本身的组件；`@/ui` 的 `Box`/`Text` 是本仓保留的排版原语（`sx` 写法与旧 MUI 一致，便于逐屏迁移）：

```tsx
// ✅ 推荐
import { Button, Card, Input, Modal, Select } from 'antd'
```

样式用 `sx` 或 antd 的 `style`，颜色和间距取主题值（`'text.secondary'`、`'divider'`、`p: 2`），**不要写死十六进制颜色**（状态色用 `success.main` / `error.main` / `warning.main`，antd 的 token 由 `src/theme/antdTheme.ts` 从 `palette.ts` 派生）：

```tsx
<Box sx={{ display: 'flex', gap: 2, bgcolor: 'background.paper' }}>{/* content */}</Box>
```

### 布局

用 `Box sx` 的 flex/grid（旧 MUI 的 `Grid` 已弃用）：

```tsx
<Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(3, 1fr)' }, columnGap: 2 }}>
  <Form.Item name="a" label={t('x.field.a')}><Input /></Form.Item>
  <Box sx={{ gridColumn: '1 / -1' }}><Form.Item name="b" label={t('x.field.b')}><Input /></Form.Item></Box>
</Box>
```

页面的内边距、高度分配、按钮摆放见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的"页面内边距""页面高度策略""AppBar 操作按钮规范"。

### 列表、详情、弹窗

- **列表页**用 `ListPageShell` + `DataTable`，不要直接写 `DataGrid` 或自己拼外壳。
- **筛选控件**用 `FilterSelect` / `FilterInput`，不要用裸的 `Select` / `Input`：名字是必填的 `label`，它既是读者在控件里看到的那几个字，也是读屏软件读到的名字。
- **表单控件名字写在旁边**（`Form.Item label`，没有 Form 的地方用 `Field label`），弹层（`Popover`）里的筛选面板按表单算：一行一个字段，名字在控件旁边。名字放不进框里的（`Segmented`、`TreeSelect`、`Checkbox`）留一行旁标，不要和“名字在框里”的控件混排（`EmployeeListPage` 的筛选行即此例）。
- **任何控件都必须有名字**：筛选写在框里、表单写在旁边，两条都行，没有名字不行；勾选框的文字若是旁边的兄弟节点，勾选框自己要带 `aria-label`（如 `设置 › 数据管理` 的领域卡片）。`e2e/control-names.spec.ts` 逐屏读无障碍树守着这条（48 屏，不含弹窗），新页面加进那份清单即可被覆盖。
- **别用 `undefined` 撞掉子控件自己的名字**：`Field` 只在自己有名字时才写 `aria-label`——`cloneElement` 连 `undefined` 一起复制，等于把包住的控件自己的名字抹掉（这就是筛选行控件曾经集体匿名、16 个单测变红的原因）。
- **客户名**一律 `ClientName`（桌面简称、hover 全名）或 `clientLabel`；**唯一例外是发票的常用抬头，那里保留法定全名**（抬头是开票对象的正式名称，见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的「客户名的显示」）。
- **只读详情**用 `DetailDrawer`（统一的头部、关闭按钮、滚动内容、可选底栏）；有表单的操作用 `Dialog`/`Modal`。
- **同一张屏只画一份**：没权限（`NoAccessPage`）、地址不存在（`NotFoundPage`）、链接失效（`NoticeScreen`）都用共享组件，不要在页面里再手写一遍标题加段落。
- **消息提示**用 `useToast`：

```tsx
import { useToast } from '@/components'

const toast = useToast()
toast.success('操作成功')
toast.error('操作失败')
```

### 图标

```tsx
import { PlusOutlined as AddIcon, EditOutlined } from '@ant-design/icons'

<Button icon={<AddIcon aria-hidden />}>添加</Button>
```

**装饰性图标写 `aria-hidden`**：antd 图标自带 `role="img"` 和一个英文 `aria-label`（如 `reload`），旁边的文字已经说了它是什么；图标是某条信息唯一的载体时反过来，自己带 `aria-label` 并加 `tabIndex={0}`（详见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的「无障碍」）。

## 主题

主题在 `src/theme/antdTheme.ts`（antd token + 组件级覆盖）、`src/theme/palette.ts`（色彩）与 `src/theme/formConfig.tsx`（表单里那个必填星号），风格是中性灰底加 Indigo 主色，方向是简洁的现代后台：

- 主色 `#4F46E5`（Indigo），辅助色 `#7C3AED`；灰阶是中性 zinc 灰，背景 `#F7F7F9`。
- 圆角、控件高度（32）、字号（13）等由 antd token 决定，不要在页面里逐个覆盖。
- 字体 Plus Jakarta Sans，中文回退到系统字体。

改全站外观只改主题文件。

## 表单

弹窗和页面里的可编辑值用 antd `Form` + `Form.Item`：值、校验（`rules`）、错误信息都归表单，错误显示在字段下面；必填星号由 `formConfig.tsx` 一处画出（antd 默认的 `::before` 星号会被 Chromium 算进字段的可及名）。`Field` 只留给没有 Form 的地方（筛选行等）。完整约定见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的「表单」一节。

## 参考资料

- [Ant Design 组件总览](https://ant.design/components/overview-cn)
- [antd 主题（token）](https://ant.design/docs/react/customize-theme-cn)
- [G2 图表](https://g2.antv.antgroup.com/)
- [TanStack Query 文档](https://tanstack.com/query/latest)
