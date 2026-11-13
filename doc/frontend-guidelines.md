# DGT-SaaS 前端开发规范

本文是前端的入门概览。**具体约定（命名、目录、状态管理、数据请求、页面高度与边距、按钮顺序、i18n 等）以 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 为准**，两者冲突时以它为准。

## 技术栈

- **框架**: React 18 + TypeScript + Vite
- **UI 框架**: [Material UI v9](https://mui.com/material-ui/getting-started/)（`@mui/material`，样式引擎 emotion）
- **图标**: [@mui/icons-material](https://mui.com/material-ui/material-icons/)
- **数据表格**: [@mui/x-data-grid](https://mui.com/x/react-data-grid/)，业务页面通过共享组件 `DataTable` 使用；`material-react-table` 只用在部门汇总报表的树形表格
- **图表**: [@mui/x-charts](https://mui.com/x/react-charts/)
- **拖拽**: [dnd-kit](https://dndkit.com/)（组织架构树、职位配置排序）
- **状态管理**: [Zustand](https://zustand-demo.pmnd.rs/)，只有 `authStore` 一个全局 store
- **数据请求**: [TanStack Query](https://tanstack.com/query/latest) + `src/api/client.ts` 的 axios 实例
- **国际化**: react-i18next（`zh` 默认，`en`）
- **测试**: Vitest + React Testing Library（组件/单元）、Playwright（端到端），见 [`.claude/rules/testing.md`](../.claude/rules/testing.md)

表单、日期没有专门的库：表单是手写的 `useState` 加校验，日期用原生 `type="date"` 的 `TextField`，按月份范围选择用自己的 `MonthRangePicker`。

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
| `useToast` | 消息提示 |

## 使用约定

### 导入与样式

从 `@mui/material` 具名导入，不用深层路径的默认导入：

```tsx
// ✅ 推荐
import { Button, Card, TextField } from '@mui/material'

// ❌ 避免
import Button from '@mui/material/Button'
```

样式用 `sx`，颜色和间距取主题值（`'text.secondary'`、`'divider'`、`p: 2`），**不要写死十六进制颜色**（状态色用 `success.main` / `error.main` / `warning.main`）：

```tsx
<Box sx={{ display: 'flex', gap: 2, bgcolor: 'background.paper' }}>{/* content */}</Box>
```

### 布局

用 `Grid`（v2，`size` 属性）和 `Box`：

```tsx
<Grid container spacing={2}>
  <Grid size={{ xs: 12, md: 6 }}><TextField fullWidth /></Grid>
  <Grid size={{ xs: 12, md: 6 }}><Button fullWidth>Submit</Button></Grid>
</Grid>
```

页面的内边距、高度分配、按钮摆放见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的"页面内边距""页面高度策略""AppBar 操作按钮规范"。

### 列表、详情、弹窗

- **列表页**用 `ListPageShell` + `DataTable`，不要直接写 `DataGrid` 或自己拼外壳。
- **筛选控件**用 `FilterSelect` / `FilterInput`，不要用裸的 `Select` / `Input`：名字是必填的 `label`，它既是读者在控件里看到的那几个字，也是读屏软件读到的名字。
- **表单控件名字写在旁边**（`Field label`），弹层（`Popover`）里的筛选面板按表单算：一行一个字段，名字在控件旁边。名字放不进框里的（`Segmented`、`TreeSelect`、`Checkbox`）留一行旁标，不要和“名字在框里”的控件混排（`EmployeeListPage` 的筛选行即此例）。
- **任何控件都必须有名字**：筛选写在框里、表单写在旁边，两条都行，没有名字不行；勾选框的文字若是旁边的兄弟节点，勾选框自己要带 `aria-label`（如 `设置 › 数据管理` 的领域卡片）。`e2e/control-names.spec.ts` 逐屏读无障碍树守着这条（48 屏，不含弹窗），新页面加进那份清单即可被覆盖。
- **别用 `undefined` 撞掉子控件自己的名字**：`Field` 只在自己有名字时才写 `aria-label`——`cloneElement` 连 `undefined` 一起复制，等于把包住的控件自己的名字抹掉（这就是筛选行控件曾经集体匿名、16 个单测变红的原因）。
- **只读详情**用 `DetailDrawer`（统一的头部、关闭按钮、滚动内容、可选底栏）；有表单的操作用 `Dialog`。
- **消息提示**用 `useToast`：

```tsx
import { useToast } from '@/components'

const toast = useToast()
toast.success('操作成功')
toast.error('操作失败')
```

### 图标

```tsx
import { Add as AddIcon, Edit as EditIcon } from '@mui/icons-material'

<Button startIcon={<AddIcon />}>添加</Button>
```

## 主题

主题在 `src/theme/theme.ts` 与 `palette.ts`，风格是中性灰底加 Indigo 主色，方向是简洁的现代后台：

- 主色 `#4F46E5`（Indigo），辅助色 `#7C3AED`；灰阶是中性 zinc 灰，背景 `#F7F7F9`。
- 圆角：按钮和输入框 10，卡片和表格 16，弹窗 20；主按钮是靠近纯色的轻微渐变。
- 输入框聚焦有 3px 柔和光圈；弹窗背景加深并虚化。
- 字体 Plus Jakarta Sans，中文回退到系统字体。

改全站外观只改主题文件，不要在页面里逐个覆盖。

## 表单

没有表单库，所有表单都是手写的 `useState` 加内联 `onChange` 和手动校验。新功能沿用这种写法；如果需要引入表单库，先和团队确认 schema 放哪里、怎么命名（详见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md)）。

## 参考资料

- [Material UI 官方文档](https://mui.com/material-ui/getting-started/)
- [MUI 主题定制](https://mui.com/material-ui/customization/theming/)
- [MUI Grid](https://mui.com/material-ui/react-grid/)
- [DataGrid 文档](https://mui.com/x/react-data-grid/)
- [TanStack Query 文档](https://tanstack.com/query/latest)
