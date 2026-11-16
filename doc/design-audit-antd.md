# antd 迁移后的视觉审计

**日期**：2026-11-09 · **分支**：`feat/antd-migration`（HEAD `04b75bf`）
**视口**：1440×900（`playwright.config.ts` 的默认值）
**方法**：Playwright 逐页在真实浏览器里读 computed style，不靠截图目测。共审计 15 个页面（dashboard / employees / projects / departments / hr-candidates / hr-pool / hr-jobs / hr-kanban / allocation / 4 个报表 / assets / users / settings），另对 6 页做了结构深挖（main/panel 几何、表头列宽、canvas、弹窗）。
**证据文件**：`/tmp/design-audit/{audit,probe2,probe3}.json`、`summary.txt`、15 张整页截图。

> 说明：本审计只覆盖**迁移保留下来的旧视觉决策 + antd 默认值的冲突**，不评判产品信息架构本身。

---

## 1 结论

迁移把"MUI 的组件"换成了"antd 的组件"，但**没有重新定义一套属于这个产品的排版/间距/尺寸标尺**，于是两个系统各自默认值叠加出现在同一屏幕上：

- antd 默认 `controlHeight: 32`，产品旧代码写死 `CONTROL_HEIGHT = 36`，MUI 时代的小按钮是 28/30 → 同一工具条上并存 4 种控件高度。
- antd `Table size="middle"` 的内边距是 `12px 8px`，列宽却按 MUI DataGrid 的旧值硬编码 → 表格要么挤（8px 内边距 + 13px 字），要么横向溢出（employees 需要滚 404px）。
- 旧排版里"页面标题"从来由 breadcrumb 承担（13px），antd 的 `fontSizeHeading1..5`（24/20/18/16/14）在 15 个页面里**一次都没用上**；`@/ui` `Text` 的 24/20/18/16 标题档同样无人使用。
- 侧栏/面包屑的深色壳是自绘的，antd 的 `Breadcrumb.linkColor`（=`colorTextDescription` `#71717A`）在深色底上以更高的选择器权重覆盖了 `sx` 的白色 → 面包屑父级链接 **3.69:1**，在 `#0F172A` 上几乎看不清。

一句话：**组件是对的，标尺是缺的**。

---

## 2 五维评分

| 维度 | 分数 | 依据 |
|---|---|---|
| 理念一致性 | 5.5 | 靛蓝单主色、12px 卡片、16px 圆角白面板、深色 rail 是一套**有**方向的语言；但它在页面层没有落地（无标题、无档位差），页面读起来仍是 antd 默认 |
| 视觉层级 | **4.0** | 10 个页面最大字号 = 13px = 正文字号（title:body = 1.00×，KPI 卡里数字 28px 反而是标题的 1.87×）；4 种字重挤在 12–15px 之间，靠字重而非字号分主次 |
| 工艺质量 | **5.0** | 20 种间距值、32.5% 不在 4 栅格、7px 用了 590 次；8 级圆角；7 种控件高度；64 处对比度不达标；多处文字被硬裁且没有省略号 |
| 功能性 | 7.5 | 表格/筛选/批量选择密度高、动线清楚，每个控件都在干活；这是目前最强的一项 |
| 原创性 | 5.0 | 深色 rail + 白色浮面板有产品感；内容区与 antd 默认几乎无差别 |

**Overall 5.4 / 10 — Needs work（4–5.9）**

---

## 3 硬数据

| 指标 | 实测 | 参考基准 |
|---|---|---|
| 全应用文字字号种类 | 10 / 11 / 11.2 / 11.5 / 12 / 13 / 14 / 15 / 28 | ≤ 6 档且相邻比 ≥ 1.15 |
| 页面标题 : 正文 | **1.00×**（10 页）/ 1.15×（3 页）/ 1.15×（settings）/ 1.87×（KPI 数字，dashboard） | ≥ 2.5×（skill 建议）；B2B 密集界面 1.6× 也可接受 |
| 正文基准 | 13px（antd `fontSize: 13`） | 桌面 ≥ 14px（web 正文 16–18px 为宽松区间） |
| 间距值的种类 | **20 种**；32.5%（1634/5033）不是 4 的倍数；7px×590、2px×277、10px×226、5px×177、6px×154；≤3px 的微调 347 次 | 8 级以内的 4pt 栅格 |
| 控件高度 | 24 / 25 / 27 / 28 / 29 / 30 / 32 / 36（同页最多 4 种） | 3 档：24 / 32 / 40 |
| 表格行高 | 45 / 49 / 53 / 57（同一 `AntDataTable`，5 个页面 4 种） | 全应用 1–2 种密度 |
| 表格内边距 | 表头 `12px 8px`、单元格 `0 8px`（antd middle） | 12–16px inline |
| 表格横向溢出 | employees 列宽合计 **1560** vs 容器 **1156**（滚 404px）；users 1216（滚 60px，只为露出一列尾巴）；candidates 1223 | 列宽自适应容器，或 `tableLayout: fixed` |
| 圆角 | 4 / 6 / 8 / 9 / 12 / 16 / 24 / 50（8 级） | 4 级（4 / 8 / 12 / 16，+ avatar 50） |
| 文字颜色 | 14 种；报表里出现 CSS 关键字 `red/green/orange`（→ `#FF0000` / `#008000` / `#FFA500`） | 1 主色 + 4 语义色（各带深浅两档） |
| 对比度 < 4.5:1 的文字 | **64 处**（users 14、report-bench 11、employees 7、kanban 7、report-alloc 6…） | 0 |
| 被裁切且无省略号的文本 | dashboard KPI 标签 149px 可用 / 179px 需要；users 2 处；employees 1 处 | 0 |

### 3.1 深色壳上的对比度（最刺眼的一类）

| 元素 | 现状 | 对比度 |
|---|---|---|
| 面包屑父级链接（13px） | `#71717A` on `#0F172A` | **3.69 : 1** ✗ |
| 侧栏分组标题（10px, white@0.35） | 合成后 ≈ `#636574` | **≈3.0 : 1** ✗ |
| 侧栏底部身份"admin"（11px, white@0.40） | ≈ `#6F7480` | **≈3.4 : 1** ✗ |
| 面包屑当前页（13px/500, #FFF） | — | 17.8 : 1 ✓ |

根因（已核实源码）：`node_modules/antd/es/breadcrumb/style/index.js:106` 的 `linkColor: token.colorTextDescription`，编译成 `.ant-breadcrumb a`（0,2,1），权重高于 `sx` 生成的 `.ui-4`（0,1,0），所以 `AppLayout.tsx:731` 里写的 `color: 'rgba(255,255,255,0.55)'` 没生效。

### 3.2 语义色对比度（标签与数字）

| 组合 | 对比度 | 出现位置 |
|---|---|---|
| `#10B981` on `#E1FAED`（"正常" Tag 12px） | **2.31** ✗ | users ×14、dashboard、allocation |
| `#0EA5E9` on `#E6FBFF`（info Tag 11.5px） | **2.59** ✗ | dashboard ×3 |
| `#A1A1AA` on `#F4F4F5`（"清除筛选"） | **2.33** ✗ | kanban |
| `#FF0000` on `#FFFFFF`（报表统计数字） | **4.00** ✗ | report-alloc、report-bench |
| `#FFA500` on `#FFFFFF` | **2.15** ✗ | report-bench |
| `#71717A` on `#F4F4F5`（次要文字在灰底上） | 4.40 ✗（临界） | 多页 |

`palette.success.main = #10B981` 在白底上只有 **2.86:1**，本来就不该用于文字；`#059669`（`success.dark`）在白底是 3.75，仍不足 4.5；文字色必须到 `#047857`（4.9）。

---

## 4 问题清单（按严重度）

### P0.1 页面没有标题 → 层级塌成 1:1
- **现状**：`/employees` `/users` `/hr/candidates` `/hr/jobs` `/allocation` 4 个报表 `/assets/list` 共 10 页，内容区最大字号 **13px**，等于正文字号；`headings: []`（一页零个 heading 元素）。唯一的位置提示是 40px 高深色条上的 13px 面包屑。仪表盘唯一有档位差的是 KPI 数字（28px），而页面身份"你好，Developer"只有 15px。
- **为什么是问题**：眼睛没有落点；表格/筛选/空状态/错误状态全在同一个灰度、同一个字号里，"这是哪个页面"要靠读文字。这同时违背 skill 的 `title/body ≥ 2.5×` 和 Apple 的 *wayfinding / 用层级让最重要的先被看见*。
- **改法**：`ListPageShell` 增加标题区（`h1` 20px/600，`letter-spacing:-0.01em`，高 28px，与筛选行间距 16px），副标题（可选的计数/说明）13px `text.secondary`；并删掉面包屑里最后一段重复的页面名（或保留面包屑，标题只写动作短语）。报表页同一套。
- **落点**：`src/components/ListPageShell.tsx`、`src/components/antd/AntListPageShell.tsx`、各报表页页头；`@/ui` `Text` 已支持 `variant="h2"`，零新组件。

### P0.2 深色壳上 antd 把面包屑链接刷成灰色（3.69:1）
- 见 §3.1。**改法**：在 `src/theme/antdTheme.ts` 的 `components.Breadcrumb` 里把 `itemColor` / `linkColor` / `lastItemColor` / `separatorColor` 设成深色壳的色阶（`rgba(255,255,255,0.55)` / `#FFF` / `rgba(255,255,255,0.3)`）——全应用只有这一处面包屑（`grep Breadcrumb src` 仅 `AppLayout.tsx:724`），安全。或者退一步在 anchor 上用 inline `style`（inline 优先于 antd 的类选择器）。同时把 `AppLayout.tsx:352` 的 10px 分组标题改成 11px + `rgba(255,255,255,0.55)`。

### P1.1 字号只有一档，标题档位形同虚设
- **现状**：内容区字号集合 = 11.2 / 11.5 / 12 / 13 / 14 / 15 / 28。`@/ui` `Text` 定义了 24/20/18/16/15/14/13/12 八档（`src/ui/Text.tsx:14-28`），`antdTheme` 也定义了 `fontSizeHeading1..5`（`antdTheme.ts:29-33`），**都没人用**；列表页把内容全塞在 `body2`（13px）。
- **为什么是问题**：档位比 1.08 时，层级只能靠字重（400/500/600/700 四种挤在 12–15px 里）——小字重差在 13px 上几乎读不出，反而让"粗一点"变成噪声。
- **改法**：保留 13px 作为**真正的次要密度**（表格单元格、标签），把页面标题提到 20、区块标题从 14 提到 16、KPI 数字保持 28。11.2 / 11.5 两个意外值（`0.7rem` / `0.71875rem` 反推）归并到 12。

### P1.2 控件高度 7 种，同一条工具条上 4 种
- **现状**：`antdTheme.token.controlHeight = 32`；`PageToolbar.CONTROL_HEIGHT = 36`（`src/components/PageToolbar.tsx:6`）并强制覆盖 `ant-input / ant-select-selector / ant-picker / ant-btn` 为 36；`ListPageShell` 里 `Segmented` 28、`Tag` 24、分页 28；MUI 时代的小按钮残留 27/29/30。实测 `/employees` 工具条：`button 32/28/27/24` + `segmented 28` + 输入 36。
- **为什么是问题**：一行控件底部不齐 = 视觉抖动；36 与 32 混用时，同一行里输入框比按钮高 4px，用户会以为"这个按钮小一号"。
- **改法**：选一个基准（建议 32，B2B 密集界面），`CONTROL_HEIGHT` 改 32，删除 `height: 36` 的强制覆盖，`Segmented` 与按钮统一 32；图标按钮统一 24（小）/32（默认），移动端抽屉内 44。

### P1.3 表格几何：8px 内边距 + 列宽溢出 + 4 种行高
- **现状**：`AntDataTable` 用 `size="middle"`（`src/components/antd/AntDataTable.tsx:121`）→ antd 的 `12px 8px`；`scrollX = Σ column.width`（:110）→ employees 1560 vs 1156；行高 45/49/53/57 随页面内容变化（`rowHeight` prop 只被部分页面用）。
- **改法**：① `components.Table.cellPaddingInline` 明确设 12（或 `size="large"` 的 16 用于宽表），使 8px 不再出现；② 列宽改为权重制（`width` 用百分比或 `tableLayout: 'fixed'` + `minWidth`），保证 14 列在 1156 内可读，超出列放进"…"；③ 行高统一 48（单行）/56（双行），由 `rowHeight` 显式指定而不是内容撑开；④ 数字列加 `font-variant-numeric: tabular-nums`（现在只有 `@/ui` `Text` 的 h1–h4 带，表格里没有，金额/工时列右对齐会抖）。

### P1.4 间距不在栅格上
- **现状**：20 种值，32.5% 非 4 倍数。主要来源不是 antd，而是自绘布局的微调：`ListPageShell` 用 `pt:3px/mt:-3px/pb:3px/mb:-3px/px:3px/mx:-3px` 给焦点环留空间；`AppLayout` 用 `py: 0.875`（7px）×590；`gap: 1.25`（10px）。
- **改法**：焦点环改用 `outline-offset` + 容器 `padding` 4px（而不是 ±3px 抵消），7px → 8px，10px → 12px。整轮 `grep` 掉 `0.875 / 1.25 / 5px / 7px / 10px / 11px / 15px`。

### P2.1 圆角 8 级 + 语义色来自 CSS 关键字
- 圆角 4/6/8/9/12/16/24/50 → 收成 4/8/12/16（pill 与 avatar 例外）。9px 是唯一一处（`0.5625rem` 类），可以直接并入 8。
- 报表 `PageStats` 传 `color: 'red' | 'green' | 'orange'`（`BenchOverloadReport.tsx:176-178`、`CertificationCoverageReport.tsx:153`、`ProjectChurnReport.tsx:148-150`、`EmployeeAllocationReport.tsx:119-120`、`HeadcountStructureReport.tsx:242-243`、`ClientManmonthReport.tsx:181`）→ 浏览器原色 `#FF0000/#008000/#FFA500`，既不在调色板里，`#FFA500` 还是 2.15:1。改成 `palette.error.dark / success.dark / warning.dark` 语义 key。

### P2.2 裁切无省略号
- dashboard KPI 卡 4 列 × 243px，标签可用 149px，长的 14 字标签需要 179px → `overflow: hidden` 直接切断字形（`DashboardKpiCard.tsx` 的 `CARD.overflow: 'hidden'`）。users 两处、employees 一处同类。改法：`text-overflow: ellipsis` + `title`，或 KPI 改 2×2 / 标签两行。

### P2.3 触摸/点击热区与 Dynamic Type
- 24–27px 的图标按钮低于 32px 的可用下限（移动端抽屉里更明显）。
- 字号全部是 px（`antdTheme.fontSize: 13`），浏览器/系统的"增大文字"不会生效（Apple: 尊重用户文字大小；skill: 用 rem/em 让布局随文字缩放）。

### P2.4 动效与减弱动效
- 侧栏折叠是 `225ms cubic-bezier(0.4,0,0.2,1)` 的 `clip-path` 过渡：可用、可中断（CSS transition 从当前值重定向）✓ 保留。
- 但全仓只有 2 处处理 `prefers-reduced-motion`（`AppLayout.tsx:282` 滚动、`SelectionBar.tsx:42`），antd 的 Modal/Drawer/Select 动效不受控。建议在 `src/styles/global.css` 加全局兜底（只把 transform/位移降级为 120ms 淡入，保留透明度变化）。
- 自绘按钮（rail item、KPI 卡、侧栏子项）只有 `:hover`，没有 `:active` → 按下无即时反馈（Apple: 反馈在 pointer-down 就给）。

---

## 5 Apple 视角额外的两点

1. **标题的字距/行高纪律已经有了，只是没扩散**：KPI 数字实测 `28px / lh 1.2 / letter-spacing -0.015em`（`@/ui` `Text` h2 自带），侧栏分组 `10px / ls 0.08em`——这正好是 Apple *size-specific tracking* 的正确做法。把它扩展到页面标题（20px 用 `-0.01em`，`lh 1.3`）即可，不需要新机制。
2. **材料与层级**：深色壳（`#0F172A`）+ 16px 圆角白面板 + 12px 圆角内卡，三层关系清楚，**建议保留**；不要给 40px 顶栏加毛玻璃——内容不从它下面滚过（面板从 y=40 开始），加材质只会增加噪声。真正缺的是"浮层与壳的关系"：Modal 是纯白 + 黑 scrim，在深色壳里显得突然；把 Modal 的 scrim 改成 `rgba(15,23,42,0.45)` 更连贯。

---

## 6 建议的标尺（收敛目标）

| Token | 现值 | 目标 |
|---|---|---|
| 字号 | 11.2 / 11.5 / 12 / 13 / 14 / 15 / 28 | **12 / 13 / 16 / 20 / 28**（+ 侧栏 11） |
| 行高 | 全部 1.5 | 12→1.4、13→1.5、16→1.45、20→1.3、28→1.2 |
| 字距 | 仅 KPI/侧栏有 | 20px+ 用 -0.01em～-0.015em，≤13px 用 0 |
| 面板标题 | 无 | 20px/600，区块 16px/600，正文 13/14 |
| 间距 | 20 种值，32.5% 离栅格 | 4 / 8 / 12 / 16 / 24 / 32 / 48 |
| 控件高度 | 7 种 | 24 / 32 / 40 |
| 表格 | middle 12×8，行高 4 种，列宽硬编码 | 12×12，行高 48/56，列宽权重制 + tabular-nums |
| 圆角 | 8 级 | 4（tag）/ 8（控件）/ 12（卡）/ 16（面板）/ 50（头像、pill） |
| 语义色 | `#10B981` 直接当文字、CSS 关键字 | 文字用 `success #047857`、`warning #B45309`、`error #B91C1C`、`info #0369A1`；底色保持 light |

---

## 7 建议的推进方式（不并入本轮迁移）

每步一个提交、`make test-web` + 目标页 E2E 全绿再进下一步；纯视觉改动不动测试选择器。

| 步骤 | 内容 | 影响面 | 验收 |
|---|---|---|---|
| **S7-a** | 页面标题区（ListPageShell + 报表页）+ 字号档位归并 11.2/11.5→12 | ~25 页 | 每页 `h1 = 20px`，无 11.2/11.5；E2E 文案契约不变 |
| **S7-b** | 深色壳对比度（Breadcrumb token、侧栏 10→11px、0.35→0.55） | `antdTheme.ts` + `AppLayout.tsx` | 实测对比度 ≥ 4.5（可用本审计脚本复测） |
| **S7-c** | 控件高度统一 32、`CONTROL_HEIGHT` 36→32 | 全仓工具条 | 同页控件高度集合 = {24, 32} |
| **S7-d** | 表格几何（12px inline、行高 48/56、列宽权重制、tabular-nums） | `AntDataTable` + 各页列定义 | employees 无横向滚动；5 页行高 1–2 种 |
| **S7-e** | 间距栅格清扫（7→8、10→12、删 ±3px 抵消）、圆角合并、报表语义色 | 全仓 | 非 4 倍数间距 < 5%；圆角 ≤ 5 级 |

建议顺序 a → b → c → d → e：a/b 是"一眼可见"的收益，d 风险最高（列宽），放最后。

## 8 Quick wins（5 分钟能改完的三条）

1. `antdTheme.components.Breadcrumb` 设 `linkColor: 'rgba(255,255,255,0.55)'`（`#71717A` → 3.69:1 → 5.88:1）。
2. 侧栏分组标题 `10px/0.35` → `11px/0.55`（≈3.0:1 → ≈5.9:1）。
3. 报表 `PageStats` 的 `'red' | 'green' | 'orange'` 换成 `palette.error.dark` 等（去掉 2.15:1 的橙色数字）。

---

## 9 执行结果（S7-a…e 之后）

五步各自一个提交：`57b3683` 页面标题读导航 · `ae638e5` 深色壳对比度 · `e5efed5` 控件 32px ·
`8845bd6` 表格几何 · `f7dac70` 间距/圆角/报表语义色。随后跑闸门时又暴露三处，也各自成提交：
`a9d22ac` 筛选条把搜索框压成 0 宽（`AntListPageShell` 缺 `flexShrink: 0`，S7-e 的 10→12 间距把它压到临界）·
`dd7cc72` 折叠栏浮层点完回不到同一入口（React enter 合成在"来源节点刚被移除"时丢事件，迁移前就存在）·
`a3dbbdb` reports 的标题断言改为"页面上恰好一个 `h1` 且等于导航标题"。

### 迁移丢掉的列宽拖拽已补回

迁移前 `DataTable.tsx` 是 MUI X `DataGrid`，列宽把手是它自带的（代码只对 `actions` 列写了 `resizable: false`），
迁移到 antd 时一并丢了；antd 6.7 的 Table 在类型里就没有 `resizable`/`onColumnResize`。现在由 `AntDataTable`
自己在表头右缘画把手：

- 拖过的列以手动宽度为准（下限 64px），没拖过的列继续走 S7-d 的自动适配（小溢出按比例缩，大溢出横向滚动）；
- 宽度只在本次会话有效，刷新复原，与 DataGrid 行为一致；
- 表头 `aria-label`、排序点击、固定列 `position: sticky` 都不受影响（把手 `aria-hidden`，只吃指针）。

### 仍未覆盖（建议 S7-f）

1. KPI 卡数字溢出仍被裁切，没有省略号。
2. 状态 Tag 前景/背景 2.31 / 2.59（`#10B981` on `#E1FAED`、`#0EA5E9` on `#E6FBFF`），属 antd `colorSuccessBg` 系。
3. `h6` 仍是 14px，与正文同号，标题阶梯未合上。
4. 列宽不跨刷新记忆；要持久化就得处理表结构变化与账号切换。

---

## 附：复测脚本

审计用的两个一次性 probe 已删除，复现方式（写成 `frontend/e2e/zz-*.spec.ts` 后跑一次即删）：

```bash
lsof -ti:35273 | xargs -r kill -9
make test-env-up
cd frontend && npx playwright test e2e/zz-design-audit.spec.ts --reporter=line
cd .. && make test-env-down
```

采集项：每个可见文本节点的 `fontSize/fontWeight/lineHeight/letterSpacing/color/背景色 + WCAG 对比度`；每个可见元素的 `padding/margin/gap/borderRadius` 直方图；控件（button/select/input/table 行列表头/tag/pagination）高度与字号集合；`main`/面板/卡片的几何；`scrollWidth > clientWidth` 的裁切清单。
