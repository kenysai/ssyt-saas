---
colors:
  primary:
    value: "#4F46E5"
    light: "#EDE9FE"
    dark: "#4338CA"
    contrastText: "#FFFFFF"
  secondary:
    value: "#7C3AED"
    light: "#EDE9FE"
    dark: "#6D28D9"
    contrastText: "#FFFFFF"
  success:
    value: "#10B981"
    light: "#D1FAE5"
    dark: "#059669"
    contrastText: "#FFFFFF"
  warning:
    value: "#F59E0B"
    light: "#FEF3C7"
    dark: "#D97706"
    contrastText: "#000000"
  error:
    value: "#EF4444"
    light: "#FEE2E2"
    dark: "#DC2626"
    contrastText: "#FFFFFF"
  info:
    value: "#0EA5E9"
    light: "#E0F2FE"
    dark: "#0284C7"
    contrastText: "#FFFFFF"
  grey:
    50: "#F5F5F7"
    100: "#F0F0F5"
    200: "#E0E0EA"
    300: "#C7C7D4"
    400: "#AEAEB2"
    500: "#6E6E73"
    600: "#52525A"
    700: "#3A3A42"
    800: "#26262E"
    900: "#0F172A"
  background:
    default: "{colors.grey.50}"
    paper: "#FFFFFF"
  text:
    primary: "#1D1D1F"
    secondary: "{colors.grey.500}"
    disabled: "{colors.grey.400}"
  divider: "{colors.grey.200}"
  sidebar:
    background: "{colors.grey.900}"
    itemHover: "rgba(37, 99, 235, 0.15)"
    itemSelected: "rgba(37, 99, 235, 0.25)"

typography:
  fontFamily: "'Plus Jakarta Sans', Helvetica, Arial, sans-serif"
  h1: { fontSize: "1.5rem", fontWeight: 600, lineHeight: 1.3 }
  h2: { fontSize: "1.25rem", fontWeight: 600, lineHeight: 1.35 }
  h3: { fontSize: "1.125rem", fontWeight: 600, lineHeight: 1.4 }
  h4: { fontSize: "1rem", fontWeight: 600, lineHeight: 1.4 }
  h5: { fontSize: "0.9375rem", fontWeight: 600, lineHeight: 1.4 }
  h6: { fontSize: "0.875rem", fontWeight: 600, lineHeight: 1.5 }
  body1: { fontSize: "0.875rem", fontWeight: 400, lineHeight: 1.5 }
  body2: { fontSize: "0.8125rem", fontWeight: 400, lineHeight: 1.5 }
  caption: { fontSize: "0.75rem", fontWeight: 400, lineHeight: 1.4 }
  button: { fontSize: "0.8125rem", fontWeight: 500, textTransform: "none" }

spacing:
  unit: "8px"
  contentPadding: "16px"
  sidebarExpanded: "220px"
  sidebarCollapsed: "56px"
  appBarHeight: "48px"
  controlHeight: "36px"
  tableRowHeight: "40px"

rounding:
  base: "10px"
  button: "8px"
  buttonSmall: "6px"
  card: "16px"
  paper: "12px"
  dialog: "8px"
  dataGrid: "12px"
  navItem: "6px"
  kpiTile: "10px"

components:
  Button:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primary.contrastText}"
    rounded: "{rounding.button}"
    padding: "6px 12px"
    elevation: "none"
    hover:
      backgroundColor: "{colors.primary.dark}"
  Card:
    backgroundColor: "{colors.background.paper}"
    rounded: "{rounding.card}"
    border: "1px solid {colors.divider}"
    elevation: "0 1px 2px 0 rgba(16,24,40,0.04), 0 4px 12px -2px rgba(16,24,40,0.05)"
  TextField:
    rounded: "{rounding.button}"
    padding: "8px 12px"
    fontSize: "0.8125rem"
    hover:
      borderColor: "{colors.primary}"
  Chip:
    rounded: "999px"
    height: "24px"
    fontSize: "0.75rem"
  Dialog:
    rounded: "{rounding.dialog}"
    titlePadding: "16px 20px"
  DataGrid:
    rounded: "{rounding.dataGrid}"
    border: "1px solid {colors.divider}"
    headerBackground: "{colors.grey.100}"
    rowHover: "#F8F8FC"
    rowSelected: "{colors.primary.light}"
    rowSelectedHover: "#DDD6FE"
---

## Overview

DGT-SaaS 前端是一个内部企业级 SaaS 管理平台，采用 **React 18 + TypeScript + Vite** 构建，UI 组件库为 **Material UI (MUI) v5**，样式引擎为 Emotion（`sx` prop 与主题 `styleOverrides`）。整体设计基调紧凑、克制，接近 Cloudflare 控制台风格：深靛蓝主色、浅灰背景、小号字体、扁平化组件（无强阴影/无高对比度渐变）。

主题唯一真源（source of truth）位于：
- `src/theme/palette.ts` — 色彩定义
- `src/theme/theme.ts` — `createTheme()` 排版、间距、圆角与组件 overrides

项目不使用 Tailwind、不使用全局 CSS 变量、不支持深色模式（无 `palette.mode` 切换）。

## Colors

- **Primary（靛蓝）** `#4F46E5`，用于主按钮、选中态、图表主色。
- **Secondary（紫）** `#7C3AED`，辅助强调色。
- **语义色**：Success `#10B981`、Warning `#F59E0B`、Error `#EF4444`、Info `#0EA5E9`，用于状态标签（`StatusChip`）、提示（`Toast`）、图表。
- **中性灰阶** `grey.50`–`grey.900`，贯穿背景、边框、次要文字、侧边栏底色。
- **背景**：页面背景 `background.default`（浅灰 `#F5F5F7`），卡片/弹层背景 `background.paper`（纯白）。
- **文字**：主文字 `#1D1D1F`（非纯黑，柔和），次要文字与禁用态取自灰阶。

## Typography

字体：**Plus Jakarta Sans**（Google Fonts 引入，仅加载 400/500/600 三个字重），回退 Helvetica/Arial/sans-serif。

字号体系偏紧凑（对标 Cloudflare 控制台），标题最大仅 24px（h1），正文 14px（body1）/13px（body2），说明文字 12px（caption）。标题字重统一为 600，正文为 400，按钮文字为 500 且不做大写转换（`textTransform: none`）。

## Layout

- 间距基准单位 8px（MUI `spacing(1) = 8px`），页面内容内边距 16px。
- 侧边栏：展开 220px / 收起 56px，可折叠。
- 顶部 AppBar 固定高度 48px。
- 工具栏内控件（输入框、按钮）统一高度 36px，保证同一行视觉对齐（见 `PageToolbar`）。
- 表格行高固定 40px，单元格内边距 10px 12px。
- 列表页统一使用「卡片包裹 + 全高 flex」外壳（`ListPageShell`），搜索/筛选区在上、表格区自适应剩余高度。

## Elevation & Depth

整体偏扁平：
- 按钮全局禁用阴影（`disableElevation: true`）。
- AppBar 使用 `elevation={0}`，靠底部 1px 分隔线（`divider`）区分层次，而非投影。
- 唯一保留阴影的是 Card：双层柔和阴影 `0 1px 2px rgba(16,24,40,.04), 0 4px 12px -2px rgba(16,24,40,.05)`，比 MUI 默认阴影更轻。
- Paper 关闭默认的分层叠色（`backgroundImage: none`），避免深色模式遗留的半透明叠加视觉。

## Shapes

全局基础圆角 10px，各组件按层级递减/递增使用：
- 按钮 8px（小尺寸 6px）
- 卡片 16px（最大圆角，强调容器层级）
- Paper / DataGrid 12px
- Dialog 8px
- 导航项、Logo 色块 6px
- Dashboard KPI 图标色块 10px

## Components

- **Button**：无阴影、无大写转换，尺寸响应式内边距（sm/md/lg）。
- **Card / CardHeader / CardContent**：16px 圆角 + 1px 边框 + 轻阴影，是页面主要容器单元。
- **TextField / Select**：13px 字号，8px/12px 内边距，hover 时边框变为主色。
- **Chip（`StatusChip` / `WeComStatusChip`）**：将业务状态字符串映射为 MUI 语义色（success/warning/error/default），高度 24px（紧凑变体 20px）。
- **DataGrid（`DataTable` 封装）**：1px 边框 + 12px 圆角，表头浅灰底色，hover/选中行有专属底色；默认分页 20/50/100 条，禁用点击行选中。
- **Dialog（`ConfirmDialog` 封装）**：统一确认框，支持 `confirmColor` 定制按钮语义色。
- **Toast（`ToastProvider` / `useToast`）**：右上角 Snackbar，4 秒自动消失，提供 success/error/warning/info 快捷方法。
- **AppLayout**：深色侧边栏（`grey.900`）+ 白色顶栏，折叠式抽屉、面包屑、页面级操作插槽（`PageToolbar`）。

## Do's and Don'ts

- ✅ 新增业务色时优先复用 `theme.palette` 中已有语义色（primary/secondary/success/warning/error/info），不要在组件里写新的十六进制值。
- ✅ 圆角、间距、字号统一从主题 token 取值（`theme.spacing()`、`theme.shape.borderRadius`、`typography.*`），不要在业务代码里硬编码 px 值。
- ✅ 状态展示统一走 `StatusChip`，消息提示统一走 `useToast`，弹窗确认统一走 `ConfirmDialog`，保持交互一致性。
- ❌ 避免像侧边栏当前实现那样，在组件里硬编码 `rgba(37,99,235,...)` 蓝色 —— 该色值与主题 `primary.main`（`#4F46E5` 靛蓝）不一致，属于历史遗留的双色问题，新代码不应再引入类似的游离色值。
- ❌ 不要引入 Tailwind、CSS 变量或第二套样式方案 —— 本项目样式方案已收敛为「MUI 主题 + `sx` prop」单一路径。
- ⚠️ 待补齐项：目前无自定义 Logo/Favicon（仅内联 "D" 字母色块 + Vite 默认 favicon），后续如需品牌化需先补充正式品牌资产。
