# antd 迁移约定（阶段 2 起）

这份文件是给后续所有迁移改动（人或其他 agent）看的硬约束。目标是把 MUI 从代码里彻底拿掉，
同时**不改业务语义、不删测试**。

## 1. 用哪套积木

| 场景 | 用什么 |
| --- | --- |
| 布局容器（原来是 `Box`） | `@/ui` 的 `Box`（保留 `sx`） |
| 文字（原来是 `Typography`） | `@/ui` 的 `Text`（`Typography` 是别名） |
| 按钮 / 输入 / 下拉 / 勾选 | antd：`Button` / `Input` / `Select` / `Checkbox` |
| 标签 | antd `Tag`（状态色见 `components/antd/AntStatusTag.tsx`） |
| 提示条 | antd `Alert` |
| 加载 | antd `Spin`（`size="small"` 对应原来的小号 `CircularProgress`） |
| 图标 | `@ant-design/icons` |
| 浮层 | antd `Popover` / `Tooltip` / `Dropdown` |
| 弹窗 / 抽屉 | antd `Modal` / `Drawer` |
| 表格（数据列表） | `components/antd/AntDataTable`（新代码）或 `components/DataTable`（未迁移的页面；列定义用 `components/table/types` 的 `ColumnDef`） |
| 表格（合并单元格 / 每行带表单控件 / 表头要在滚动容器里吸顶） | `@/ui` 的 `Table` / `Th` / `Td`（原生 `<table>` + 表格 token 的密度） |
| 日期 | antd `DatePicker`；月份区间用现有 `MonthRangePicker` |

`Box` / `Text` 的 `sx` 支持：普通声明、间距简写（`p`/`mx`/`gap`…，1 = 8px）、
调色板路径（`text.secondary`、`grey.50`、`primary.main`、`divider`）、`&:hover` 等嵌套、
`@media`、断点数组。**不支持**主题函数与数组以外的动态值。

断点值（`{ xs, sm, md… }` 对象或数组）一律渲染成 `@media (min-width: Npx)`，包括 `xs`
（生成 `min-width: 0px`）——不产生无条件声明。这样 jsdom 下的、和 MUI 的层叠顺序都一致。

## 2. 不许做的事

- 不许为了迁就 antd 改业务数值：列表默认 20 行、页码从 1 开始、行高、侧栏 220/56、
  `pagePadding` 由 `AppLayout` 单独负责。
- 不许在页面里新增自己的 padding：页面内边距只有 `AppLayout` 的内容面板设置。
- 不许用 `--force` / `--legacy-peer-deps` 装依赖。
- 不许删除、跳过或放宽测试。语义断言的文本（"已选择 3 项"、"关闭"、"无数据"）保持原样，
  只允许改**选择器与结构假设**（如 `.MuiCard-root` → 结构定位）。
- 不许保留 `@mui/*` 的新 import；迁移一个文件就把它的 MUI import 清零。
- 不许用 `styled()` / emotion / 手写 `<style>` 标签；要样式就 `sx` 或 antd token。

## 3. 测试约定

### antd 的 DOM 事实（决定测试怎么写）

- **表格**：列宽合计超过容器时 antd 会把表头单独画成一个 `<table>`，于是页面上有两个
  `role="table"`，`getByRole('table')` 必须 `.first()`；横向滚动器是 `.ant-table-body`
  （或没有纵向滚动时的 `.ant-table-content`）。
- **`data-field`**：`AntDataTable` 按 `key` / `dataIndex` 给每个 `<td>` 注入 `data-field`
  （调用方自己的 `onCell` 优先），`th` 没有 `data-field`，表头用 `getByRole('columnheader', { name })`。
- **`Pagination`**：`showSizeChanger: true` 时 antd 不给每页行数控件任何可及名，选项名还会变成
  "100 条/页"。必须传对象形式，显式给 `aria-label` 和纯数字 `label`（见 `AntDataTable`）。
- **`Modal`**：antd 不给背景加 `aria-hidden`（MUI 会），所以弹窗内外可能有同名按钮；
  一律用 `getByRole('dialog', { name })` 定位到弹窗内部再查。
- **`Drawer`**：`.ant-drawer-section[role="dialog"][aria-modal="true"]`，关闭按钮可及名来自 locale。
  antd 的 Drawer/Modal 共用 `@rc-component/util` 的焦点锁（后注册者胜出），MUI 的 Modal
  不在这条链上 → 抽屉会把焦点从 MUI 弹窗里抢回来。混合期靠 `DetailDrawer` 的
  `focusable={{ trap: !muiLayerAbove }}` 让位，MUI 清干净后连同这段一起删。
- **空状态 / 提示**：toast 在 `[data-testid="toast-region"]`，用 antd `Alert`。

### 其它

- 可及名优先：按钮/输入必须能从 `getByRole(..., { name })` 找到。
  antd 图标会带 `role="img" aria-label`，会污染可及名 → 带图标的按钮显式写 `aria-label`。
- antd `Select`：`aria-label` 落在内层 `input[role="combobox"]`；下拉选项要点
  `.ant-select-item-option[title]`；关闭的下拉不卸载，用 `aria-controls` 定位当前那一个。
- antd `Segmented` 根是 `role="radiogroup"`，每项是 `label>input[type=radio]`。
- 关掉动画相关等待：不要靠固定 `setTimeout` 猜状态，用 `waitFor`。

### 单测门禁

`make test-web` 的 `testTimeout` 是 20s，重页面（员工列表、项目列表）单跑 1–3s，但在**机器负载高**
（`uptime` 的 load 二十几）时会成批超时——这是环境问题，不是回归：先看 `uptime`，再单独重跑
那几个文件确认。

## 4. 提交粒度

每个阶段一个提交，提交信息写清楚"改了什么、为什么、测试怎么验证"。
每个阶段结束必须 `make test-web` 全绿。
