# MUI → Ant Design 全量替换评估

> 分支：`feat/antd-migration`（自 `codex/security-business-integrity-fixes` HEAD 拉出）
> 盘点时间：2026-11-08；前端基线：`183` 个测试文件 / `1739` 个用例全绿（38.7s）
> 目标库：antd `6.7.0` + `@ant-design/icons` `6.3.4` + `@ant-design/charts` `2.6.7`（peer 要求 React >= 18，当前 18.2 满足）

## 0. 已确认的决策

| 事项 | 决定 |
|---|---|
| 组件库 | **antd 6.7**（对比过程见 `doc/ui-library-comparison.md`：antd / Arco Design / TDesign 三家实测） |
| 图表 | **@ant-design/charts 2.6.7**，替换 3 个 `@mui/x-charts` 包装 |
| 图标 | `@ant-design/icons`（447 个 Outlined 覆盖 131 个需求，约 15 个按语义改名） |
| 遗留的依赖升级 | 已在 `68529d3` 作为干净基线提交到本分支（React Router 7.18.5 / Vite 8.3.6 / Vitest 5.1.0 / xlsx 0.20.3 等 14 个文件），后续 antd 改动与之分离 |
| 本轮交付 | **仅评估报告**，不改源码；下一轮从阶段 1+2 纵切开始 |

---

## 1. 结论摘要

MUI 在前端的实际占用 **比"用了 MUI"这个说法要集中得多**：真正难换的不是 80 个组件，而是
**`Box` + `sx` 这套样式语法（942 个标签 + 1853 处 `sx`）** 和 **4 个 antd 没有对应物的能力**（x-data-grid 的表格行为、x-charts、时间网格日历、拖拽看板）。

按 JSX 标签量（4905 个 MUI 组件标签）分三档：

| 档位 | 含义 | 标签量 | 占比 | 文件量 |
|---|---|---:|---:|---:|
| A. 概念 1:1 | 换 import 名 + 少量 props 即可（Button/Alert/Chip/Tag/Table/Tabs/…） | ≈ 1650 | 34% | 全部 186 |
| B. 概念相近、结构要重写 | Dialog→Modal、TextField→Input/Form.Item、Select+MenuItem→options、Grid 12→24 栅格、Autocomplete、ToggleButton→Segmented | ≈ 1440 | 29% | 全部 186 |
| C. antd 没有对应物 | `Box`（942）、`Typography` 的六级 variant（874）、`sx`（1853）、x-data-grid、x-charts、时间网格日历、看板、拖拽排序 | ≈ 1815 标签 + 1853 处 sx | 37% | 175 |

**可完全移除的依赖**：`@mui/material`、`@mui/lab`、`@mui/icons-material`、`@mui/x-data-grid`、`@mui/x-charts`、`material-react-table`、`@emotion/react`、`@emotion/styled`（项目 0 处 `styled()`，emotion 只是 MUI 的运行时）。

**建议的落地方式**：不要一次性重写 186 个文件。按「基础设施 → 共享组件 → 表格层 → 逐模块」四步走，每步以 `make test-web` 全绿为门禁，MUI 与 antd 允许短期共存（两套 Provider 互不干扰），最后删依赖。

**工作量粗估**：全量替换约 **9–13 人周**（详见 §6）。其中 111 个文件 `sx` 少于 10 处，属于"顺手改"级别；真正的大头是 3 个 1000+ 行页面（EmployeeListPage 2206、ProjectListPage 1991、SettingsPage 1807）和 45 处 `DataTable`。

---

## 2. 现状盘点（可复核）

```
前端源码          441 个 ts/tsx，66,986 行
其中接触 MUI      186 个 tsx（非测试），35,599 行 —— 占源码 61%
测试              183 个 vitest 文件 / 1739 用例；49 个 Playwright spec

import 面
  @mui/material         187 个文件
  @mui/icons-material    90 个文件（131 个图标名，396 次 import）
  @mui/x-data-grid       45 个文件（45 个 DataTable 调用点）
  @mui/x-charts           3 个文件（3 个图表包装组件）
  material-react-table    2 个文件（DepartmentSummaryReport / HeadcountStructureReport）
  @mui/lab                1 个文件（ProjectListPage 的 Timeline）

JSX 标签总量  4905（Top: Box 942 / Typography 874 / Button 422 / TextField 305 / MenuItem 250 / Chip 183 / Grid 176 / Alert 138）
sx 使用       1853 处，分布在 175 个文件
  sx 数量分布：0 处 11 文件 · 1–9 处 111 文件 · 10–29 处 51 文件 · 30–59 处 10 文件 · 60+ 处 3 文件
样式选择器    55 处 `& .Mui*`（26 个文件，主要是 DataGrid/OutlinedInput/ToggleButton）
主题          1 个 createTheme，约 50 个 `MuiXxx` 组件级覆写（theme/theme.ts 600 行）
图标          131 个唯一图标名；@ant-design/icons 有 853 个（447 Outlined），约 15 个需按语义改名
```

---

## 3. 逐组件映射表

### 3.1 A 档：概念 1:1（改名 + 少量 props）

| MUI | 标签数 | 文件 | antd | 备注 |
|---|---:|---:|---|---|
| Button / IconButton | 422 / 122 | 102 / 52 | `Button`（`type="text"` 代 IconButton） | 尺寸 `small/medium/large` → `small/middle/large`；`variant` 词表不同 |
| Chip | 183 | 73 | `Tag` | `color` 语义名 → antd 预设色；`clickable` → `onClick` |
| Alert | 138 | 66 | `Alert` | `severity` → `type`，1:1 |
| CircularProgress | 38 | 29 | `Spin` | |
| Table 系列（表头/行/单元格） | 289 | 14 | `Table` | 14 个手写 `<table>` 报表直接换成 `Table`，列定义更短 |
| Tooltip | 90 | 45 | `Tooltip` | |
| Card / CardContent / CardActionArea | 55 | 20 | `Card` / `Card.Meta` | 阴影/圆角走 token |
| Tabs / Tab | 34 | 9 | `Tabs items` | |
| List / ListItem\* | 70 | 8 | `List` / `Menu` | 侧边栏那套用 `Menu` 更省（见 §4） |
| Checkbox / Radio(Group) / Switch | 31 / 25 / 7 | 18 / 5 / 6 | 同名 | `FormControlLabel` 用 `Form.Item` 或 `label` 包裹 |
| Divider / Avatar / Badge / Skeleton | 13 / 5 / 5 / 7 | 6 / 5 / 5 / 2 | 同名 | |
| LinearProgress | 6 | 6 | `Progress` | |
| Drawer | 4 | 3 | `Drawer` | |
| Popover / Popper | 7 / 2 | 7 / 2 | `Popover` / `Tooltip` | Popper 两处是手写锚定，直接换 Popover |
| Link | 17 | 14 | `Typography.Link` | 站内跳转仍用 react-router 的 `Link`，外观交给 antd |
| Timeline 系列 | 6 | 1 | `Timeline` | 只 ProjectListPage 用 |
| Breadcrumbs | 1 | 1 | `Breadcrumb` | |
| Snackbar | 1 | 1 | `App.useApp().message/notification` | 现有 ToastProvider 可整体删掉 |
| Stack | 11 | 3 | `Flex` / `Space` | `direction`/`spacing` 换算 |
| Container / AppBar / Toolbar | 1 / 1 / 1 | 1 / 1 / 1 | `Layout` | 只在 AppLayout/PublicLayout |
| useMediaQuery | 2 | 2 | `Grid.useBreakpoint()` | |
| ThemeProvider / CssBaseline / createTheme / GlobalStyles | 2 / 1 / 1 / 2 | 2 / 1 / 1 / 2 | `ConfigProvider` + `theme` + `reset.css` | 主题只剩一个文件 |
| `@mui/material/locale` | 1 | 1 | `antd/locale/zh_CN`、`en_US` | |

### 3.2 B 档：概念相近，但一次改动会碰到调用方（需要重写结构）

| MUI | 标签数 | 文件 | antd | 真实工作量 |
|---|---:|---:|---|---|
| Dialog / DialogTitle / DialogContent / DialogActions | 320 | 59（81 个弹窗实例） | `Modal`（`title` + `footer`） | 每个弹窗的头部/底部要合并成 props，`fullWidth/maxWidth` 换 `width`；`ConfirmDialog` 可退化成一个 `modal.confirm` 封装 |
| TextField / InputLabel / FormControl / FormControlLabel / FormHelperText / OutlinedInput / InputAdornment | 516 | 70 | `Input` / `InputNumber` / `Form.Item` | **最大的一块**。项目现在是"手工受控表单 + error/helperText"，antd 的收益在 `Form.Item`+rules，但会改变校验时机与报错文案，测试里 226 处 `getByLabelText` 依赖 label 关联 |
| MenuItem | 250 | 49 | —— | 绝大多数是 `Select` 的子项，换 antd 后**直接消失**（`options` 数组），是净减少的代码 |
| Select | 72 | 28 | `Select` | `MenuProps`/`renderValue`/`multiple` 语义对齐即可 |
| Grid | 176 | 15 | `Row`/`Col` | 12 栅格 → 24 栅格，`size={{xs:12,sm:6}}` → `span={12}`/断点对象；机械但要人眼逐个换算 |
| Autocomplete | 29 | 18 | `Select showSearch` / `AutoComplete` | 5 处 `freeSolo`、4 处 `renderOption`、5 处 `filterOptions` 需要单独处理 |
| ToggleButton(Group) | 35 | 13 | `Segmented` | 全部是 `exclusive` 单选，一个 `options` 数组即可；`aria-label` 保留 |
| Paper | 68 | 32 | `Card` / `div` + token | 有的 Paper 只是"白底容器"，可以退化成 div |
| Menu / MenuItem（下拉菜单） | 6 / — | 6 | `Dropdown` + `menu.items` | |
| Collapse | 3 | 3 | `Collapse` 或条件渲染 + motion | 语义不同（MUI 是显隐动画，antd 是折叠面板），逐处判断 |
| ButtonBase | 2 | 1 | 原生 `button` | 只是去掉默认样式 |

### 3.3 C 档：antd 没有对应物（必须自研 / 保留 / 换第三方）

| 能力 | 证据（文件） | 说明与建议 |
|---|---|---|
| **`sx` 样式语法** | 1853 处 / 175 文件（Box 791、Typography 412 承载其中 65%） | antd 只有 CSS/CSS-in-JS token，没有 `sx`。三种走法见 §5 |
| **`Box` 容器** | 942 标签 / 162 文件 | 本质是"能写 sx 的 div"。可以退化成 `div style`、`Flex`、或保留一个 20 行的本地 `Box` |
| **Typography 六级 variant** | 874 标签 / 137 文件，theme 里已定制 h1–h6/body1/2/caption/button 的字号字重 | antd 只有 `Title level 1-5` + `Text` + `Paragraph`，没有语义化字号梯度；需要一张映射表或一个本地 `<Text>` |
| **可拖拽列宽 + 内置列菜单（排序/筛选/隐藏）** | `DataTable.tsx` + theme 的 `MuiDataGrid` 覆写；`resizable` 默认开启（仅 actions 列关闭）、`disableColumnMenu` 在 3 处使用 | antd `Table`：有 `fixed` 列、`sorter`、`filters`，但**没有列宽拖拽**（需 `react-resizable` 自接 header，约 2–3 天）和开箱列显隐菜单（`filterDropdown` 要写）。**这是三家对比中唯一实质差距**（TDesign 内置 `resizable` 与 `columnController`） |
| **粘性 `actions` 列 + 表格内滚动** | `DataTable.tsx` BASE_SX（sticky right、阴影、选中色） | antd `Table` 的 `fixed: 'right'` 原生支持，**这一块反而变简单**；但要求 `scroll.x`，而 187 处 `flex` 列宽需要改成显式宽度/百分比 |
| **服务端分页/排序的既有契约** | 45 个 `DataTable`：`paginationMode="server"` 16 处、`sortModel`/`onSortModelChange` 60 处、`getRowId` 32 处 | antd `Table` 用受控 `pagination` + `sorter` + `onChange` 重接；`rowKey` 代 `getRowId`。逻辑不变，是纯机械翻译 |
| **树形表格** | 2 文件（DepartmentsPage、DeptDetailPanel）`treeData` | antd `Table` 支持 `children` 树形数据，可换 |
| **动态行高** | `getRowHeight` 1 处、`rowHeight` 6 处 | antd `Table` 无动态行高，固定行高即可（现有一处是简历列表） |
| **图表** | 3 个包装（StackedBarChart / CategoryBarChart / TrendLineChart），Dashboard 4 处调用 | antd 无图表。建议 `@ant-design/charts`（同族、G2 底座）或 ECharts；也可暂留 x-charts 到最后一步再换 |
| **时间网格日历（月/周/日，9:00–22:00，重叠布局）** | `recruit/components/InterviewCalendarBody.tsx`（198 行）+ `InterviewCalendarPage` | antd `Calendar` 只有月/年，无时间轴、无周/日视图、无重叠排布 → **保留自研**，只换外壳控件 |
| **看板（拖拽）** | `recruit/pages/KanbanPage.tsx` + `KanbanColumn` + `KanbanCard` + `@dnd-kit` | antd 无看板/拖拽容器 → **保留 dnd-kit 与自研布局** |
| **部门树拖拽排序** | `organization/components/DepartmentTree.tsx`（161 行） | 这一处 antd `Tree draggable` **可以替换** dnd-kit |
| **设置页拖拽排序** | `pages/SettingsPage.tsx` 内嵌 `SortableContext` | antd 无通用可排序列表 → 保留 dnd-kit |
| **动画 token（FLIP 折叠侧栏）** | `AppLayout.tsx` 用 `theme.transitions.easing/duration` 做 main/AppBar 的位移动画 | antd 有 motion token，但没导出缓动曲线 → 本地常量 |
| **12 栅格断点系统** | 176 处 Grid | antd 24 栅格，需要换算并重看响应式断点 |

---

## 4. 现在手写、但 antd 能直接"接管"的部分（净减少代码）

| 现有组件 | 行数 | antd 方案 | 预计剩余 | 说明 |
|---|---:|---|---:|---|
| `components/AppLayout.tsx` | 790 | `Layout` + `Sider` + `Menu items` + `Breadcrumb` | ~450 | 图标栏 + 悬浮子菜单由 `Menu inlineCollapsed` 原生提供 |
| `components/SidebarFlyout.tsx` | 62 | —— | 0 | 可整文件删除 |
| `components/DepartmentCascader.tsx` | 255 | `Cascader multiple showSearch`（或 `TreeSelect`） | ~60 | 逐级展开+复选+搜索都是内置；`multiple={false}` 用 `TreeSelect` |
| `components/MonthRangePicker.tsx` | 173 | `DatePicker.RangePicker picker="month"` + `presets` + `disabledDate` | ~50 | `maxMonths` 用 `disabledDate` 表达；预设 1/3/6/12 月用 `presets` |
| `components/DataTable.tsx` | 173 | `Table` 包装（fixed 列、分页默认值、空状态） | ~80 | 粘性列与虚拟化配置不再需要 |
| `components/ImportDialog.tsx` | 256 | `Modal` + `Upload.Dragger` | ~140 | 拖拽/文件列表/进度内置 |
| `components/DetailDrawer.tsx` | 88 | `Drawer` | ~60 | |
| `components/ConfirmDialog.tsx` | 46 | `Modal.confirm` 封装 | ~20 | |
| `components/ToastProvider.tsx` | 48 | `App.useApp()` | ~15 | 可保留同名 hook 以不改 100+ 调用点 |
| `components/StatusChip.tsx` | 49 | `Tag` + 颜色映射 | ~25 | |
| `components/MockIdentitySwitcher.tsx` | 92 | `Dropdown` | ~50 | |
| `modules/report/pages/*`（MRT 两页） | 452 | `Table` | —— | 直接删掉 `material-react-table` 依赖 |
| `modules/report/components/charts/*` | 3 文件 | 待定（§3.3） | —— | |
| **合计** | **≈ 2,700** | | **≈ 1,000** | 净减约 1,700 行，同时少 8 个依赖 |

另外还有一批"薄壳"组件（`ListPageShell`、`PageToolbar`、`PageStats`、`SelectionBar`、`DetailField`、`DetailSection`、`InfoHint`、`PageFallback`），它们不含业务逻辑，只需把 MUI 换成 antd + token，属于免费收益。

---

## 5. `sx` 的三种迁移策略（决定总工期）

| 策略 | 做法 | 优点 | 代价 |
|---|---|---|---|
| **S1 翻译层（推荐起步）** | 写一个 ~60 行的本地 `Box`/`Text`：接受 `sx`，把用到的子集（display/flex/gap/p/m/bgcolor/color/border/borderRadius/fontSize/…）翻成 `style`，token 走 antd `theme.useToken()` | 1853 处基本不改，C 档 342 个文件可平滑推进；可随时删除 | 短期"家里有个小 MUI"，需要一份白名单防止扩散 |
| **S2 全量改写** | 逐处改 `style={{}}` 或抽 CSS Module / `*.css` | 最终最干净，零私有语法 | 1853 处 + 55 处 `& .Mui*` 选择器逐个重写与回归，工期 +2–3 周 |
| **S3 混合** | 布局类（display/flex/gap）用 `Flex`/`Space`/`Row`，其余保留 S1 的 `Box`，收尾时删 | 平衡 | 需要强制规范与 lint |

建议 **S1 → S3 → 收尾删**：先让 MUI 消失、antd 接管交互，最后再清理样式语法。若目标是"代码里再也看不到 MUI 味道"，S2 不可避免，但应放在功能迁移之后单独一轮。

---

## 6. 逐模块工作量（按 LOC 与 sx 密度排序）

| 模块 | 文件 | LOC | sx | DataTable | 原表 | 图表 | 复杂度 | 估时 |
|---|---:|---:|---:|---:|---:|---:|---|---:|
| `components`（含 AppLayout、共享壳） | 21 | 2439 | 115 | 1 | 1 | — | 高（所有页面都依赖） | 4–5 天 |
| `modules/recruit` | 66 | 10901 | 783 | 7 | 4 | — | 高（看板/日历/大量弹窗） | 10–14 天 |
| `modules/employee` | 7 | 3272 | 125 | 1 | — | — | 高（2207 行主页 + 时间线/履历） | 4–5 天 |
| `pages`（Dashboard/Login/Settings…） | 4 | 2390 | 141 | — | 1 | 4 处 | 高（SettingsPage 1808 行 + 拖拽） | 3–4 天 |
| `modules/project` | 2 | 2452 | 66 | 2 | 1 | — | 高（1992 行主页 + Timeline） | 3 天 |
| `modules/allocation` | 8 | 2264 | 79 | 2 | — | — | 中 | 2–3 天 |
| `modules/report` | 16 | 1942 | 44 | 7 | — | 3 包装 | 中（+ 图表选型、MRT 两页） | 3–4 天 |
| `modules/recruit_report` | 25 | 1749 | 125 | 10 | — | — | 中（大量 MiniTable） | 2–3 天 |
| `modules/user` | 3 | 1417 | 82 | 2 | — | — | 中 | 2 天 |
| `modules/organization` | 7 | 1289 | 56 | — | 1 | — | 中（部门树可换 antd Tree） | 2 天 |
| `modules/invoice` | 5 | 1204 | 39 | 3 | 1 | — | 中 | 1.5 天 |
| `modules/asset` | 2 | 1146 | 55 | 1 | 1 | — | 中 | 1.5 天 |
| `modules/wecom` | 3 | 892 | 44 | 1 | 2 | — | 中 | 1.5 天 |
| `modules/settlement` | 3 | 599 | 43 | 1 | 2 | — | 中 | 1 天 |
| 其余（audit/company/workplace/basecity/tools/layouts/app） | 9 | 1382 | 50 | 3 | — | — | 低 | 1.5 天 |
| 测试修复与回归（1739 + 49 spec） | — | — | — | — | — | — | — | 6–8 天 |
| **合计** | **186** | **35,599** | **1853** | **42** | **14** | **3** | | **≈ 45–60 人日** |

（区间下限假设需求方接受"外观 95% 一致"，不逐像素比对；上限含 e2e 视口/密度回归。）

---

## 7. 测试面影响（能否守住 1739 个用例是这件事的成败线）

| 断言方式 | 用量 | 风险 | 处理 |
|---|---:|---|---|
| `getByRole('button'/'tab'/'combobox'/'dialog'/'row')` | 1236 / 71 / 113 / 173 / 33 | 低 | antd 同样渲染原生 `button`/`input`/`table`，角色基本保留 |
| `getByLabelText` | 226 | **中** | MUI 的 `TextField label` 自带 `for` 关联；antd 裸 `Input` 不会，必须给 `aria-label` 或用 `Form.Item` |
| `getByTestId` | 236 | 低 | 自研/共享组件上的 testid 要原样保留 |
| `Mui*` class 断言 | 34 | **中** | 7 处 `MuiFormControl-root`、7 处 `MuiCard-root`、6 处 `MuiChip-root`、2 处 `MuiBackdrop-root` 等需要改成结构断言 |
| 依赖 MUI 内建文案（DataGrid `localeText`、分页"每页条数"等） | `DataTable` 的 `noRowsLabel` 等 | 低 | antd 有完整中文 locale，`locale.emptyText` 覆盖"暂无记录" |
| Playwright 布局断言（`layout-padding.spec.ts`、`sidebar-rail.spec.ts`） | 2 spec | **高** | 侧栏收起、内边距、栅格换算是视觉回归重点 |

---

## 8. 分阶段计划（每阶段一个可合并的 PR）

| 阶段 | 内容 | 验收（Gate） |
|---|---|---|
| **0. 评估**（本文件） | 盘点 + 映射 + 选型 | 结论被确认 |
| **1. 地基** | 装 antd/@ant-design/icons；`ConfigProvider`（token 由 `theme/palette.ts` 映射，含中文 locale）；保留 MUI Provider 共存；`reset.css`；vite `manualChunks` 加分包、删掉图标 barrel 插件 | `make test-web` 1739 全绿；构建体积不退化 |
| **2. 共享层** | Toast/StatusChip/ConfirmDialog/DetailDrawer/ImportDialog/ListPageShell/PageToolbar/PageStats/SelectionBar/InfoHint + `DataTable`(→Table) + `MonthRangePicker` + `DepartmentCascader` + `AppLayout` | 同上 + `sidebar-rail.spec.ts`、`layout-padding.spec.ts` 通过 |
| **3. 表格层批量** | 45 个 `DataTable` 调用点（列定义、服务端分页/排序、行选择）+ 14 个手写表格 + 2 个 MRT 页面 | 各列表页 e2e 通过 |
| **4. 表单/弹窗批量** | 81 个弹窗、70 个 TextField 文件；决定是否引入 `Form.Item` 校验 | 同上；`getByLabelText` 全部可定位 |
| **5. 逐模块收尾** | 按 §6 顺序把剩余模块的 MUI 清零；图表换库；`& .Mui*` 选择器清理 | `grep -r '@mui/' src` 为空 |
| **6. 删依赖 + 样式收尾** | 删 8 个包、theme 文件、vite 插件；按 S2/S3 处理 `sx` 的最终形态 | 全量 `make test-all` + 手动冒烟 |

### 8.1 进度（全部 6 个阶段已完成）

| 阶段 | 提交 | 结果 |
|---|---|---|
| 1. 地基 | `7afc74d` | `ConfigProvider` + token 映射 + 分包；183/1739 绿 |
| 2. 共享层 | `0d1e57b` | `@/ui`（`Box`/`Text`/`css`）+ 21 个共享组件；184/1751 绿 |
| 3. 表格层 | `9093bdb` | `DataTable`/`AntDataTable` + 45 个调用点 + 手写表格；187/1763 绿 |
| 4. 表单/弹窗 | `7558866` | `@/ui` `Field` + 70 个表单文件 + 81 个弹窗；189/1770 绿，全量 E2E 208 |
| 5. 逐模块收尾 | `b5f1bbd` | 图表换 `@ant-design/charts`、删 `theme/theme.ts` 与 MUI Provider、`src/styles/global.css` 接管 `CssBaseline`；`grep -rn '@mui/' src` 为空；189/1770 绿，全量 E2E 208 |
| 6. 删依赖 + 收尾 | 本提交 | 删 8 个包（`@mui/*`×5、`material-react-table`、`@emotion/*`×2）、`vite.config.ts` 的 `@mui/icons-material` barrel 插件与 `data-grid` 分包规则、E2E 里 `muiSelect` → `selectControl` 及 MUI 时代的 `formControl` 分支；`make test-all` 全绿（后端 + 189/1770 + API 集成 + 208 E2E） |

§9 第 6 条"图表不做替换"已被后续决策推翻：图表统一换成 `@ant-design/charts`（见
`antd-migration-conventions.md` §6），日历/看板仍是自研，不进 antd。

**`sx` 的最终形态**：停在 S1/S3 的混合（`@/ui` 的 `Box`/`Text`/`css` 就是产品的样式积木，`sx` 是它
自己的 API，不再是"MUI 兼容层"）。S2（把 1853 处 `sx` 改写成 `style`/CSS Module）是独立的一轮，
与"删掉 MUI"无关，所以没有并入阶段 6；要做就单开分支，按模块推进。

---

## 9. 风险与注意点

1. **`sx` 是真正的工期变量**，不是组件数量。若 S1 起步，务必限定白名单，否则会变成事实上的私有设计系统。
2. **`Typography` 874 处**：antd 没有字号梯度，先定一张 `variant → 字号/字重` 映射表，再动手，避免每页各写一套。
3. **`Grid` 12→24 栅格**：176 处，换算错误不易被测试发现，建议做完后过一遍 `layout-padding.spec.ts` 和 3 个宽屏页面。
4. **antd v6 的 CSS 变量模式**：主题切换比 MUI 便宜（无需 emotion），但也意味着 `& .Mui*` 那套选择器全部失效，55 处要逐个换成 antd 语义 class 或结构调整。
5. **`Table` 的列宽策略变化**：`flex` 列（187 处）在 antd 里没有等价物，必须落到 `width`/百分比，否则横向滚动与固定列表现会变。
6. **图表与日历/看板不做替换**：这三块是"换库也换不来"的部分，明确保留自研，避免为了"全换"而硬套 antd。
7. **两套 UI 共存期的体积**：阶段 1–4 会同时打包 MUI 与 antd，首屏预算需要临时放宽；阶段 6 才回落。
8. **不要为了迁就 antd 改业务语义**：分页默认 20 条、表格行高 44、侧栏 220/56 这些既有约定属于产品行为，必须在 antd token 里表达，而不是改数值。

---

## 10. 建议

- **可以换，且值得换**：antd 在表单、弹窗、上传、表格固定列、菜单折叠这些地方直接吃掉约 1,700 行自研代码和 8 个依赖；未来招人/维护的成本明显低于 MUI + emotion + x-data-grid 的组合。
- **不要一次换**：186 个文件、3.5 万行、1739 个用例，一次做完的回归面不可控。按 §8 的 6 个阶段推进，每阶段都能独立合并、独立回滚。
- **先做阶段 1+2 的纵切验证**（地基 + 共享组件 + 一个代表性列表页），用真实 diff 校准 §6 的估时，再决定是否继续全量。
- **明确三处"不换"**：时间网格日历、看板、图表（换第三方库而非 antd）。它们合计约 800 行，是 antd 能力边界，不是迁移失败。
- **把"列宽拖拽"列为阶段 2 的显式验收项**：MUI DataGrid 默认开启，antd 需要 `react-resizable` 补齐；这是本项目唯一需要额外投入的表格能力，务必预算进去而不是遗失。
- **选型依据可复查**：`doc/ui-library-comparison.md` 记录了 antd / Arco / TDesign 的版本、活跃度、能力矩阵与同组件集打包实测（JS+CSS，±15% 以内）。

## 11. 纵切验证：员工列表已改成 antd（2026-11-08）

为了拿真实 diff 校准 §6，只改一个页面：`/employees`（`src/modules/employee/pages/EmployeeListPage.tsx`，2,245 行）。**原地改造**，不做 `?ui=antd` 双实现——两套实现会漂移，看效果只需要一条路径。

### 11.1 这一页换掉了什么

| 原 | 现 | 备注 |
| --- | --- | --- |
| `<DataTable>`（x-data-grid 二次封装） | `<AntDataTable>` | 0-based `page` ↔ `current`、`sort` ↔ `sortOrder`、`selection` ↔ `rowSelection`，行列/分页/空态/选中全部走 antd |
| `GridColDef[]`（含 `renderCell` / `valueGetter`） | `ColumnsType<Employee>`（`render` 返回节点） | 13→15 列（离职视图多 日期 + 司龄） |
| `ListPageShell` / `SelectionBar` | `AntListPageShell` / `AntSelectionBar` | 纯 flex，无 MUI 依赖 |
| `ToggleButtonGroup`（在职/已离职/全部） | `Segmented` | 语义从三个按钮变成 `radiogroup` |
| 筛选 `<Select>` ×4 + `TreeSelect` 部门 | antd `Select` ×4 + `TreeSelect` | 保留「全部」「无数据」选项与 `NO_BASE_CITY` 标志位 |
| `Popover` 锚点（`filterAnchor` state） | `Popover trigger="click"` + `Badge` | 去掉手工锚点状态 |
| `StatusChip` / `WeComStatusChip` | `StatusTag` / `WeComStatusTag` | 同一套颜色映射，改由 antd `Tag` 渲染 |

**故意不换**：详情 `DetailDrawer`、编辑/新增 `Dialog`、批量修改、离职确认、导入对话框——它们只在点击后可见，属于共存阶段，等阶段 2 的 `Drawer` / `Modal` / `Upload.Dragger` 再一起处理。

### 11.2 顺带落地的共享层（阶段 2 会直接复用）

- `src/theme/antdTheme.ts` — palette → antd token（`colorPrimary #4F46E5`、`borderRadius 6`、`controlHeight 32`、`fontSize 13`、Table `headerBg`/`cellPaddingBlock`、Select/Segmented/Tag/Tooltip 覆写）。
- `src/components/antd/AntDataTable.tsx` — 分页/排序/多选/行点击/横向滚动条 + `ResizeObserver` 量高后设 `scroll.y`（jsdom 下不回调，测试不受影响）。
- `src/components/antd/AntListPageShell.tsx`、`AntSelectionBar.tsx`、`AntStatusTag.tsx`。
- `src/utils/rowClick.ts` — 从 `DataTable` 抽出的"点行内按钮不算点行"判断，两个表格实现共用。
- `src/app/providers.tsx` — `ConfigProvider`（theme + `antd/locale` 跟随 `i18n.language`），MUI `ThemeProvider` 之内、`ToastProvider` 之外。

### 11.3 改动量（校准 §6）

| 指标 | 数值 |
| --- | --- |
| 手改代码 | 该页约 350 行（列表外壳 200 + 列定义 150），另加共享层约 260 行 |
| 测试改动 | `EmployeeListPage.test.tsx` 53 例全绿；改 1 个 helper 家族 + 21 处选择器，**没有删改任何断言** |
| 全量门禁 | `make test-web` 183 文件 / 1,739 例全绿（改前/改后一致） |
| 新增依赖 | `antd@6.7.0`、`@ant-design/icons@6.3.4`（63 packages） |

按这个密度外推：§6 里"每页 0.5–1 天"的估计站得住；真正贵的是共享层（一次性）和 `sx`（§5）。

### 11.4 antd 的 DOM 语义坑（测试面必须知道）

实测记录，避免下次重新踩：

1. **`<Select aria-label>` 落在内层 `input[role="combobox"]`** → `getByRole('combobox', { name })` 可用，但该 input 是 `pointer-events: none`，点击要打 `.ant-select` 容器。
2. **下拉有两份 DOM**：`role="option"`（有名字、不可点）和 `.ant-select-item-option[title]`（可点、无 role 名）。测试必须按 `title` 点。
3. **关闭的下拉不会卸载**，且 jsdom 里离场动画不结束，`ant-select-dropdown-hidden` 不一定及时出现 → 用 `input[aria-controls]` 定位"当前这个 Select 的"下拉；aria-controls 依赖唯一 `id`，所以筛选器都显式加了 `id`。
4. **`Escape` 会连 `Popover` 一起关**，读选项列表时不能靠它收尾。
5. **`Segmented`** 是 `role="radiogroup"` + `<label><input type=radio>`，radio 自身 `pointer-events: none` → 点 label 文字。
6. **表格 `<tr>`/`<th>` 只有隐式 role**，`closest('[role="row"]')` 失效 → `closest('tr')`。
7. **带图标的按钮，可及名会混进图标名**（antd 图标带 `role="img" aria-label`）→ 图标按钮统一显式 `aria-label`（也顺带提升了 a11y）。

### 11.5 与 MUI 的差异（需要你拍板的地方）

- **表格宽度**：MUI 用 `flex` 列自适应容器；antd 只有固定 `width`，13 列在 1440 视口下必然横向滚动（MUI 的 `minWidth` 之和也超过容器，其实同样会滚，只是滚得更少）。现在操作列 `fixed: 'right'` 常驻。若在意，阶段 2 配"列显隐 + 列宽拖拽"解决。
- **行内图标按钮**：antd 的 `type="text"` 视觉比 MUI `IconButton` 更轻，hover 底色也小一圈。
- **空态、分页、下拉的默认文案**全部走 `antd/locale`，与 `i18n.language` 联动，不再需要自己翻译分页器。

### 11.6 复现方式

```bash
cd frontend && npm run dev        # http://127.0.0.1:35173
# 登录页 → Mock Login (Dev Only)，或直接写 localStorage 的 access_token=mock-dev-token
# /employees：默认视图、更多筛选、已离职视图、点行开详情抽屉
```

截图见 `frontend/output/playwright/employees-{1-list,2-filters,3-left,4-drawer}.png`（不提交，`.gitignore` 已排除）。
