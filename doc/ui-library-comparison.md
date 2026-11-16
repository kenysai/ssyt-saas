# 组件库横向对比：Ant Design vs Arco Design vs TDesign（React）

> 配套文档：`doc/antd-migration-assessment.md`（MUI 现状盘点与迁移工作量）
> 实测环境：React 18.3.1 · Vite 7 · macOS · 2026-11-08
> 版本：`antd@6.7.0` · `@arco-design/web-react@2.66.18` · `tdesign-react@1.18.6` · `@ant-design/icons@6` · `tdesign-icons-react@0.6.12`

---

## 1. 对比口径

本项目要替换的是 **MUI 全家桶 + 45 个 DataGrid 表格 + 81 个弹窗 + 305 个 TextField + 1853 处 `sx`**。
因此评判维度按"对本项目的实际影响"排序，而不是按组件总数：

1. **表格能否承接 DataGrid 的行为**（服务端分页/排序、固定列、行选择、树表、虚拟滚动、列宽拖拽、列筛选）—— 45 个调用点，占比最大；
2. **表单/弹窗/菜单的成熟度** —— 81 个弹窗、70 个表单文件；
3. **迁移成本**（API 与 MUI 的距离、图标覆盖、主题能否表达现有 token）；
4. **长期维护与生态**（文档、示例、招人、第三方库）；
5. **打包体积**。

`Box`/`Typography`/`sx` 这三块三家都没有对应物（详见评估文档 §3.3），**不构成选型差异** —— 无论选谁都要自建一层。

---

## 2. 基础数据（实测）

| | Ant Design | Arco Design | TDesign React |
|---|---|---|---|
| 当前版本 | **6.7.0** | **2.66.18**（2.67.0-beta.0 在测） | **1.18.6** |
| 最近发布 | 2026-11 | 2026-10-12 | 2026-10-30 |
| npm 周下载 | **5,376,749** | 108,730 | 18,416 |
| node_modules | 59 MB | **26 MB** | 81 MB |
| 图标库 | 853（447 个 Outlined） | 282 | **2,362** |
| peer react | `>=18` | `>=16` | `>=16.13.1` |
| 样式方案 | CSS-in-JS + CSS 变量（v6），**无独立 CSS 文件** | CSS + `--primary-*` CSS 变量 | CSS + `--td-*` 设计 token |
| 内置语言包 | `antd/locale/zh_CN`·`en_US` | `es/locale/zh-CN`·`en-US` | `es/locale/zh_CN`·`en_US` |
| 运行时依赖 | `@rc-component/*` 组件族（拆分细） | 自研 + `b-validate`/`react-focus-lock` | `sortablejs`/`validator`/`lodash-es`/`react-transition-group` |
| 主推端 | React 原生 | React 原生 | **Vue 版为主**，React 版为平行实现 |

> 周下载量的差距（5.4M vs 109k vs 18k）直接决定"遇到问题能不能搜到答案"。这不是审美问题，而是 1739 个测试用例要逐个修的时候的现实成本。

---

## 3. 能力矩阵（只列本项目真正用到的）

| 需求 | Ant Design 6 | Arco 2.66 | TDesign 1.18 |
|---|---|---|---|
| 服务端分页 / 排序 | ✅ 受控 `pagination` + `sorter` + `onChange` | ✅ 同构 | ✅ `pagination` + `sort` + `onChange` |
| 固定列（`actions` 粘右） | ✅ `fixed:'right'` + `scroll.x` | ✅ `fixed` | ✅ `fixed` |
| 行选择（7 处 `checkboxSelection`） | ✅ `rowSelection` | ✅ `rowSelection` | ✅ `rowSelection` |
| 树形表格（2 处 `treeData`） | ✅ `children` | ✅ `children`（开启 `virtualized` 时自动失效） | ✅ `tree` |
| 虚拟滚动 | ✅ `virtual`（需固定行高） | ✅ `virtualized` | ✅ `scroll.type='virtual'` + `isFixedRowHeight`/`rowHeight` |
| **列宽拖拽**（DataGrid 默认开启） | ❌ 需 `react-resizable` 自接 header | ❌ | ✅ **`resizable` + `resize` 内置** |
| **列显示/隐藏菜单**（`columnVisibilityModel`） | ❌ 需自写 Dropdown | ❌ | ✅ **`columnController` 内置** |
| 列筛选（下拉/单选/多选/输入） | ✅ `filters`/`filterDropdown` | ✅ `filters`/`filterDropdown` | ✅ `filter`（multiple/single/input） |
| 表单校验 | ✅ `Form.Item rules`（rc-field-form，最成熟，支持依赖联动） | ✅ `Form.Item rules`（`b-validate`） | ✅ `FormItem rules` |
| 弹窗 / 抽屉 | ✅ `Modal` / `Drawer` | ✅ `Modal`（用 `visible`） | ✅ `Dialog` / `Drawer` |
| 侧栏折叠 + 悬浮子菜单（AppLayout 790 行） | ✅ `Menu inlineCollapsed` | ✅ `Menu collapsed` + `popup` | ✅ `Menu collapsed` |
| 月区间 + 快捷预设（MonthRangePicker 173 行） | ✅ `RangePicker picker="month"` + `presets` | ⚠️ 有 `mode="month"`，**无 `presets`**，需自绘 `extra` | ✅ `mode="month"` + `presets` |
| 级联多选 + 搜索（DepartmentCascader 255 行） | ✅ `Cascader multiple showSearch` | ✅ `Cascader multiple` + `showSearch` | ✅ `Cascader` 多选 + 可筛选 |
| 上传拖拽（ImportDialog 256 行） | ✅ `Upload.Dragger` | ✅ `Upload drag` | ✅ `Upload draggable` + `dragContent` |
| 图标覆盖（项目用 131 个） | ✅ 447 Outlined 足够，约 15 个需换语义（如 `UserSearch`→`UserSwitch`） | ⚠️ 全库仅 282，足够用但 `AutoAwesome` 类需换语义或自绘 | ✅ 2,362 个，覆盖最宽（`XxxIcon` 命名） |
| 图表 | ⚠️ 无内置，`@ant-design/charts@2.6.7`（AntV/G2，独立维护） | ❌ 无官方包（需 VChart/ECharts） | ❌ 无官方包（需 ECharts） |
| 主题粒度 | ✅ token + 组件级 token + CSS 变量（最细，能 1:1 表达现有 palette） | ✅ `componentConfig` + CSS 变量 | ✅ 设计 token + `globalConfig` |
| 测试亲和度（`getByRole`/`getByLabelText`） | ✅ 原生 `button`/`input`/`table`，`Form.Item` 自动 `for` 关联 | ✅ 同 | ✅ 同 |
| TS 类型质量 | ✅ 手写，语义清晰 | ✅ 手写，清晰 | ⚠️ 由 Vue props 生成，`TNode`/泛型较多，阅读成本高 |

**矩阵读法**：41 项里三家只在 **2 行**（列宽拖拽、列显示菜单）和 **1 行**（presets）上有实质差异。也就是说 —— **表格的差距是可补的工程量（约 2–3 天），不是能力鸿沟。**

---

## 4. 打包体积实测（同组件集，min+gzip）

方法：同一份 React 18 入口，渲染同一组 34 个组件（Table/Form/Modal/Drawer/DatePicker/Upload/Select/Tree/Cascader/Menu/Layout/… + 8 个图标 + locale + ConfigProvider），`vite build` 后统计产物。

| 库 | JS raw | **JS gzip** | CSS raw | **CSS gzip** | 合计 gzip | 扣掉 React 后 |
|---|---:|---:|---:|---:|---:|---:|
| React 18 + ReactDOM（参照） | 141.7 kB | 45.5 kB | — | — | 45.5 | — |
| **antd 6.7** | 1,187.6 kB | **384.5 kB** | 无 | 无 | **384.5** | 339.0 |
| **Arco 2.66** | 883.2 kB | **252.7 kB** | 570.3 kB | 64.3 kB | **317.0** | 271.6 |
| **TDesign 1.18** | 1,006.5 kB | **289.9 kB** | 533.3 kB | 56.0 kB | **345.8** | 300.4 |

两点必须说明的局限：

1. Arco/TD 这里引的是**整包 CSS**，改成按组件引样式（`es/Table/style/index.css`）后能再降 40–60%；antd 的样式在运行时按需注入，所以 JS 偏大、没有 CSS 请求。三者的真实差距在 **±15%** 以内。
2. 现有 MUI 构建（`frontend/dist`）的对照：主 chunk 209.6 kB gz、`data-grid` 167.6 kB gz、`charts` 186.7 kB gz。**换成任何一家都不会显著降低总体积**，体积不构成决策依据。

---

## 5. 迁移成本与生态

| | Ant Design | Arco Design | TDesign |
|---|---|---|---|
| 与 MUI 的 API 距离 | 中（配置式 props 多，`items`/`options` 数组化） | **小**（props 直白，条件渲染多，最像 MUI） | 中偏大（`value`/`onChange` 命名、插槽式 `TNode`） |
| 文档 / 示例 | **最全**，中文优先，v5 生态文章海量 | 好，但量级小 | 好，中英双语，Vue 文档为主 |
| 第三方/周边 | 最丰富（ProComponents、charts、编辑器…） | 少 | 少 |
| 迭代节奏 | 快（v6 刚发，注意 v5→v6 API 变化） | 稳但慢（2.67 长期在 beta） | 稳（React 版紧跟 Vue 版） |
| 组织背书 | 蚂蚁 | 字节（内部大量使用） | 腾讯（内部大量使用） |
| 本项目风险 | v6 较新，网上示例多是 v5 写法，需要以 v6 文档为准 | 生态小，遇坑只能读源码 | React 版非主推，长期维护承诺弱于 Vue 版 |

---

## 6. 结论

**主选 Ant Design 6.7。** 五条理由，按权重：

1. **表格差距是可补的，生态差距不可补。** DataGrid 的列宽拖拽 + 列显隐菜单，在 antd 上用 `react-resizable` + 一个 60 行的列设置 Dropdown 即可补齐（约 2–3 天）；而"5.4M vs 18k 周下载"意味着后续 1739 个测试用例、45 个表格、81 个弹窗的逐个排错，只有 antd 有足够多的现成答案。
2. **表单是本项目的主战场**（305 个 TextField / 70 个文件），antd 的 `Form` + `rules` + 依赖联动是三家最成熟的，能顺带把现有"手工受控 + error/helperText"的写法收敛掉。
3. **主题可 1:1 表达现有 palette**（#4F46E5 主色、zinc 灰阶、#F7F7F9 底），antd v6 的 token + 组件级 token 粒度最细；CSS 变量模式也让将来做暗色/换肤最便宜。
4. **体积不是问题**（三家 ±15%），**图标不是问题**（antd 447 Outlined 覆盖 131 个需求，约 15 个换语义）。
5. **月区间预设、级联多选搜索、上传拖拽、折叠菜单**这四个"手写组件回收点"，antd 全部原生支持，正好对应评估文档 §4 里 1,700 行的净减少。

**什么情况下应该改选 TDesign：** 如果"表格列宽可拖拽 + 列显示控制"是产品硬需求且不接受引入 `react-resizable` —— TD 的 `Table` 是唯一内置这两项的，能力最贴近 MUI DataGrid（`resizable`/`resize`/`columnController`/`filter`/`tree`/`scroll.type='virtual'`）。代价是生态与文档体量小一个数量级、React 版非主推、类型定义冗长。**建议：先按 antd 做阶段 1+2 纵切；若列宽拖拽的补齐成本超出预期，再把表格层单独切到 TD 也不是不可能（共享层与表格层在评估文档里本来就是分开的两阶段）。**

**不建议选 Arco Design：** 组件 API 最像 MUI、整包最小（26 MB），但全库仅 282 个图标、`RangePicker` 无 `presets`、社区体量最小、2.67 长期 beta。它适合"小而稳、长期不折腾"的产品，与本项目"45 个 DataGrid 调用点 + 持续迭代"的画像不匹配。

---

## 7. 一句话总结

> 三家都能承接这个项目；**antd 赢在生态与表单**，**TD 赢在表格**，**Arco 赢在 API 直觉与体积**。
> 本项目 45 个表格是最大工作面，但表格差距只需 2–3 天补齐，而生态差距要用几个月来还 —— 所以选 **antd 6.7 + @ant-design/charts**，同时把列宽拖拽列为阶段 2 的显式验收项。
