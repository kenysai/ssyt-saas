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

## 5. 表单与弹窗（阶段 4）

### 字段一律 `@/ui` 的 `Field` 包一个 antd 控件

```tsx
import { Input, Select } from 'antd'
import { Field } from '@/ui'

<Field label={t('employee.field.name')} required error={!!errors.name} helperText={errors.name}>
  <Input value={form.name} onChange={(e) => …} />
</Field>
```

`Field` 用真的 `<label for>` 指向控件，所以 `getByLabelText('姓名')` 仍然成立；
必填星号是标签的 CSS 装饰（`::after`），**不进可及名**——测试里的 `getByLabelText('姓名')`
和 `getByLabelText('姓名', { exact: false })` 都还能用，可及名保持与文案完全一致。

| MUI | antd |
| --- | --- |
| `TextField`（单行） | `Field` + `Input` |
| `TextField multiline minRows rows maxRows` | `Field` + `Input.TextArea autoSize={{ minRows, maxRows }}` |
| `TextField type="date" \| "number" \| "password"` | `Field` + `Input type=…` / `Input.Password`（保持原生 date，E2E 的 `fill` 才照旧可用） |
| `TextField InputProps={{ startAdornment, endAdornment }}` | `Input prefix / suffix` |
| `TextField InputLabelProps={{ shrink: true }}` | 删掉（antd 没有浮动标签） |
| `TextField select` + `MenuItem` | `Field` + `Select`（`options` 或 `<Select.Option>`） |
| `TextField size="small"` | 删掉（主题 `controlHeight` 已经是 32） |
| `FormControl` + `InputLabel` + `Select` + `MenuItem` | `Field` + `Select` |
| `FormControlLabel control={<Checkbox/>} label={x}` | `<Checkbox>{x}</Checkbox>`（可及名来自子节点文本） |
| `FormControlLabel control={<Switch/>} label={x}` | `<Switch aria-label={x} />` + 旁边的 `<Text>`（Switch 自己不带文案） |
| `RadioGroup` / `Radio` | `Radio.Group` / `Radio` |
| `Autocomplete`（自由输入 + 建议） | `AutoComplete`；只是下拉选择就 `Select showSearch` |
| `ToggleButtonGroup`（互斥） | 一排 antd `Button`，选中项 `type="primary"` 并写 `aria-pressed`——保持 `getByRole('button', { name })` |
| `Slider` | antd `Slider` |
| `Dialog` + `DialogTitle/Content/Actions` | `Modal`（`title`、children、`footer={[<Button key="cancel"/>, <Button key="ok"/>]}`） |
| `Dialog fullWidth maxWidth="xs\|sm\|md\|lg"` | `Modal width={360\|480\|640\|800}` |
| `DialogActions` 里的确认按钮 | `type="primary"`，原来是 `color="error"` 的加 `danger` |
| `onClose` | `onCancel`（antd 的 `Modal` 由 `onCancel` 处理遮罩与 Esc） |

### 不许做的事（阶段 4 增补）

- ~~**不引入 `Form` / `Form.Item` 校验**~~ —— **这条已作废（表单迁移开始时推翻）**：当时的理由是「现有校验是页面自己算的，换掉等于重写业务逻辑」，但代价是校验信息只能弹一次就消失的 toast，字段本身不报错。现在弹窗和页面的可编辑值用 antd `Form`（值 + `rules` + 字段下的错误信息），做法见 [`.claude/rules/frontend.md`](../.claude/rules/frontend.md) 的「表单」一节。`Field` 只留给没有 Form 的地方（筛选行等）。
- **不改必填标记的文案**：星号原来在文案里（`姓名 *` 的 `span`），现在由 `Field` / `formConfig.tsx` 画；不要为了好看把星号从文案里删了又手写一个进可及名。
- **不改按钮文案与 `data-testid`**；弹窗标题仍是可及名，`getByRole('dialog', { name })` 照旧。

### 表单迁移（已迁完）

弹窗和页面里带值的表单已逐个从「组件 `useState` + 提交时手写 `if` 校验 + toast」改成 antd `Form`。每条 `Form.Item` 的写法：

```tsx
<Form form={form} layout="vertical" onFinish={save} initialValues={{ ...表单初值 }}>
  <Form.Item name="name" label={t('x.field.name')} rules={[{ required: true, message: t('x.message.nameRequired') }]}>
    <Input />
  </Form.Item>
</Form>
```

提示文案沿用原来的 key（`x.message.*Required`），只是从 toast 搬到了字段下面；提交按钮由 `onClick={submit}` 改成 `onClick={() => form.submit()}`，弹窗的 `Modal` 外壳、标题、按钮文案一律不动。跨字段规则（如「下限不能大于上限」）挂在被比较的那个字段上，用 `dependencies` + `validator`。

**仍然留着 `Field` 的地方（有意为之，不是漏迁）**：筛选行与「更多筛选」弹层（改一下就查询，没有保存）、失焦/改一下即保存的设置（`RecruitSettingsPage`、`ExamSettingsCard`、`SettingsPage` 的语言选择）、只读展示（详情面板的只读框、角色代码、激活链接）、以及接不住 `Form.Item` 注入的 `value`/`onChange` 的自定义控件（公开页的手机后四位那组格子）。审计日志面板与报表的 `DateField` 也属筛选。

### 表单的两个必踩点

- **读表单的值用 `useFormValues(form, initial)`**（`src/hooks/useFormValues.ts`），不要写 `Form.useWatch([], form) ?? initialValues`：表单在它的字段挂载完之前是「未连接」的，而弹窗的 `Modal` 在浏览器里会晚一拍挂 body，所以第一次读到的是**空对象**（不是 `undefined`，`??` 接不住），照着读 `values.xxx.trim()` 就抛错、整页掉进 ErrorBoundary。单测跑在 `motion: false` 下，字段同一个 commit 就挂好了，所以只有真浏览器才看得到（这是 e2e 抳出来的一个真 bug）。
- **必填星号不要自己画、也不要用 `validator` 绕开 `required`**：星号由 `ConfigProvider form` 指向的 `src/theme/formConfig.tsx` 统一画成没有文字的 svg，字段的可及名正好等于标签（浏览器与 jsdom 都是）。

### antd 6 的坑（踩过的）

- **`Form` 的必填星号会把字段的可及名弄脏**：antd 用 `::before` 的生成内容画星号，Chromium
  把它算进 label 文本——字段在真浏览器里叫 `* 名称`（jsdom 不算伪元素，单测看不出来；用
  Playwright 读无障碍树才看得到）。因此 `ConfigProvider form={{ requiredMark }}` 统一指向
  `src/theme/formConfig.tsx`，星号是 `aria-hidden` 的 `span`，名字仍然正好等于标签。
- **`noStyle` 的 `Form.Item` 不画错误信息**：需要报错的字段不能 `noStyle`，否则规则拦住了
  提交而屏幕上什么都不说。一行并排的几个框（如薪资上下限）改成普通 `Form.Item`，行容器用
  `alignItems: 'flex-start'`，旁边的文字与短横自己对齐 32px 控件高度。
- **`Result` 的 `title` 是 `div`，不是标题**：整页就是这一屏时，标题是读屏软件按标题导航时
  要找的东西，所以 `NoticeScreen` / `NoAccessPage` 把自己的 `h2` 传进 `title`。
- **`Form.Item` 自带下边距（主题里 16px）**：容器已经用 `gap` 排行时，字段要加
  `style={{ marginBottom: 0 }}`（仓里叫 `NO_ITEM_MARGIN`），否则行距翻倍；也可以只留
  `columnGap`、让字段自己撑行距，但别两者同时生效。
- `Alert` 的主文案是 **`title`**，不是 v5 的 `message`（后者 deprecated，会打 warning）。
  `severity` 对应 `type`。
- `Checkbox` **没有 `size`**（那是 MUI 的），也**接不了 `aria-label`**（类型里没有，`title` 也不会成为
  可及名）。表格单元格里那个「只能靠 aria-label 命名」的勾选框，用 `id` + `@/ui` 的 `HiddenLabel`
  （`<label htmlFor>` 视觉隐藏）来命名。
- `Modal` 的关闭按钮自带 `aria-label`（「关闭」/「Close」），不要给自己的取消按钮起同名。
- `Switch` **可以**接 `aria-label`（可及名就是它），所以 `<Switch aria-label={文案} />` 加旁边一行
  `Text` 就是 MUI `FormControlLabel + Switch` 的替代。
- 受控 `Popover`（`trigger="click"` + `open` + `onOpenChange`）的触发器**不要再自己 `onClick` 切换**：
  内部触发器已经切了一次，再切一次就等于「开了又关」，结果面板停在 `leave-start`、`pointer-events:
  none`，测试报 `Unable to perform pointer interaction`。要「更多筛选」按钮上的 `aria-expanded`，
  直接写 `aria-expanded={open}`（`e2e/helpers.ts` 的 `openMoreFilters` 就等这个）。
- 多选 `Select` 的选项点开面板后**不会自动收起**，所以连点两个选项是正常的；但要点选项本身
  （`.ant-select-item-option-content` 的文本或 `[title]`），`role="option"` 那份点击无效。
- `Select` 的 `aria-label` 挂在里面的 `input[role=combobox]` 上，**它的 `value` 永远是空串**：测试里
  原来写 `getByRole('combobox', {name})` 再断言 `toHaveTextContent(选中项)` 的，要改成
  `.closest('.ant-select')` 再断言，否则必失败。
- `Chip color="info"` / `"secondary"` / `"primary"` 在 antd 里没有对应名：`Tag` 认的是
  `success | processing | warning | error | default`（语义色）或色板名（`blue`、`purple`…）。
  映射表：`default→default`、`primary→blue`、`secondary→purple`、`info→processing`、
  `warning/error/success` 同名。
- `Chip disabled`（点击失效的那种「重试中」）→ `Tag` 没有 `disabled`：写
  `aria-disabled` + 不传 `onClick`，测试改成「点了不会调用回调」，这比断言 CSS 类更强。
- `LinearProgress` → `Progress`（`percent` + `size="small"` + `status="exception"|"active"`）；
  antd 的根节点自带 `role="progressbar"`，`aria-label` 不再需要（也没有这个 prop）。
- `CircularProgress size={12}` → `Spin size="small"`；MUI 的 `CircularProgress` 是 `role="progressbar"`，
  `Spin` 不是，所以**只在装饰位置替换**（按钮/标签里的转圈）；页面级加载占位要保留 `role="progressbar"`
  + `aria-label={t('common.label.loading')}`。
- `Paper variant="outlined"` → `Box`（`p` + `border: '1px solid'` + `borderColor: 'divider'` +
  `borderRadius: 1` + `bgcolor: 'background.paper'`）。`Card`/`CardContent` 同理，别再包一层 antd `Card`。
- antd 图标自带 `role="img"` + `aria-label`（`check-circle` 之类），**会进按钮的可及名**：带文案的按钮里
  一律 `<Icon aria-hidden />`，图标按钮一律显式写 `aria-label`。否则 `getByRole('button', { name: '编辑' })`
  会变成 `check-square 编辑`。
- `Divider` 的 `sx` 不接受（antd 的 `Divider` 只有 `style`/`className`），`my: 2` 用
  `style={{ margin: '16px 0' }}`。

- `Alert` 的 `message` 只是 deprecated，编译期不报错、单测里只打 warning（`[antd: Alert] message is
  deprecated`）——但 `npm run lint` 不拦、`make test-web` 也不拦，只有翻日志才看得见。已把 5 个文件
  （`AnalysisTab`、`ActivatePage`、`StabilityPanel`、`OfferPublicPage`、`InterviewFeedbackPage`）的
  `message=` 全改 `title=`；阶段 5/6 收尾时再 `grep -rn '<Alert' -A3 src | grep message=` 复核一次。
- `@/ui` 的 `Text color` 只认调色板**路径**或合法 CSS 颜色：MUI 的 `color="error"` 到这里会编译成
  `color: error`（无效声明，静默失效），要写 `color="error.main"`。已修 `router.tsx`（3 处）与
  `ResumeArchivePage.tsx`（1 处）——换组件时这类"属性对得上、值对不上"的地方不会报错，只能靠肉眼过。
- **antd `Modal` 的入场动画会让"量坐标再拖拽"的用例翻车**（`offers.spec.ts` 签名弹窗，排查了 6 轮）：
  - `-appear-prepare` / `-appear-start` 期间窗口本身**还没有缩放**（布局盒仍是全尺寸），`-appear-active`
    才开始 `scale(0.2→1)`。Playwright 的 `boundingBox()` **没有任何 actionability 等待**，
    很可能在 `-prepare` 那一刻量到"看起来正确、马上要缩"的盒子，随后拖拽坐标在动画期间落到
    `.ant-modal-wrap` 上。
  - `locator.click()` / `hover()` 有 stability 检查，所以点按钮没事，只有 `page.mouse.down/move/up`
    这种裸拖拽会中招。
  - `maskClosable` 默认是 `true`：落在 wrap 上的 down+click 会走 `onWrapperClick` → `onCancel`，
    于是"弹窗自己关了"、"按钮不存在了"，报错长得像定位问题。
  - 修法（两边都要）：弹窗**画布类交互**在 `afterOpenChange` 之前 `pointer-events: none`（`SignaturePad`
    这么做，E2E 用 `await expect(canvas).toHaveCSS('pointer-events', 'auto')` 当同步点，Playwright 的
    actionability 天然会等它）；同时误触空白不该丢数据的地方写 `maskClosable={false}`（签名丢了就没了）。

## 6. 图表与全局样式（阶段 5）

图表换成了 `@ant-design/charts`（底层 `@antv/g2`），三个组件都在
`src/modules/report/components/charts/`：`TrendLineChart`（`Line`）、`CategoryBarChart`
（`horizontal` 时 `Bar`，否则 `Column`）、`StackedBarChart`（`Column` + 转置坐标）。原先的
`@mui/x-charts` 连同 `ThemeProvider` 一起删掉了。

- **颜色一律从 `@/theme/palette` 取**：`useTheme()` 已经不存在，图表也不再读 MUI 主题。单色写
  `style={{ fill }}`；多系列写 `scale={{ color: { domain, range } }}`（顺序即图例顺序）。
- **`style.maxWidth` 就是柱子厚度**：`@antv/g2` 在 transposed 坐标下把它换成了高度
  （`shape/interval/color.js` 里 `tpShape ? clamp(finalHeight, minWidth, maxWidth)`）。
  `ROW_HEIGHT - 8` = 22px，和 MUI 时期一致。
- **横向堆叠条形图用 `Column` + `coordinate={{ transform: [{ type: 'transpose' }] }}`，不要用 `Bar`**：
  堆叠之后 `Bar` 的 `style.maxWidth` 完全不生效，只有一个分类时柱子会长满整个绘图区（实测 122px）。
  数据仍是"一个分段一行"（`xField="category"`、`yField="value"`、`colorField="series"`、`stack`）：
  G2 的 `stack` 只堆 y 通道，转置坐标之后 y 正好是横向长度。
- **`animate={false}`**：进场动画会让截图和 E2E 抖动，产品也没有要求。
- 空状态沿用 MUI 时期的形状：`common.empty.noRecords` 文案 + 260px 高度。
- **全局样式回到 `src/styles/global.css`**（`box-sizing`、`body` 的字体/底色/字色、标题与 `p` 的
  margin 归零），由 `main.tsx` 引入——这就是 `CssBaseline` 当年提供的全部内容，不要再往页面里补。
- `antdTheme.zIndexPopupBase: 1500` 现在是给**侧栏浮层（`SidebarFlyout`，1300）**留的，不是给 MUI 留的；
  侧栏没换 antd `Menu`，所以这个值要留着。
- 体积代价：`@antv/g2` 自成一块（`manualChunks` 规则把 `@antv` 与 `@ant-design/charts|plots` 归到
  `charts`），构建产物 `charts` 约 1.46MB / gzip 428KB，只随 dashboard 路由加载。

### 怎么验证 canvas 图表（没有 DOM 可比对）

图表画在 `<canvas>` 上，`getByText` / `toHaveScreenshot` 都靠不住。一次性 probe（`e2e/zz-probe.spec.ts`，
用完立刻删）里用 `locator('canvas').evaluate` 读 `getImageData`，按"每行彩色像素数 > 40"找出真正的柱子
行、按颜色算 bbox，就能测出厚度、段序与堆叠比例（本轮靠它确认了 22px 厚度、"先 s1 后 s2"的顺序，
以及 5:2 的堆叠长度比）。注意图例色块也是彩色像素：把 `y < 40` 或图例所在的列排除掉，否则 bbox
会把图例和柱子连成一片。
