# 员工推送企业微信（出站同步）

本系统向企业微信通讯录**写**员工的通道。入站同步（企业微信 → 本系统，人工审核后落库）在
`backend/internal/modules/wecom/org_sync_service.go`，两条通道方向相反、互不替代。

## 待核实（TODO）

- [x] **通讯录同步 secret 能不能读**（2026-11-29 实测，出口 180.112.114.14，该 IP 已加入通讯录同步的可信 IP）：
      **四个读接口全部被拒，写接口通过**，见下表。结论：48009 拦的不只是"成员详情"，而是这个 secret
      从新 IP 对通讯录的**所有读**；双凭证（应用 secret 读 / 通讯录 secret 写）是长期设计，不是临时绕路。
- [ ] **仍待核实**：
      1. 历史 IP（2022 年调整前就在用的出口）上这个 secret 是否仍能读——决定将来是否可能收敛回一把凭证；
      2. 企业微信是否提供把新 IP 加入读取白名单的申请流程（控制台未提供入口，需要向企业微信客服确认）；
      3. 运维文档里要写清：通讯录同步 secret 在这套部署里只有写权限，任何读都不要用它。

实测明细（`go run ./cmd/wecomcheck -probe-reads`，2026-11-29）：

| 接口 | 通讯录同步 secret | 应用 secret（IP 未加入应用可信 IP 时） |
| --- | --- | --- |
| `/department/list` | 48009 | 60020 |
| `/user/simplelist` | 48009 | 60020 |
| `/user/list` | 48009 | 60020 |
| `/user/get`（不存在的 id） | 48009 | 60020 |
| `/user/update`（不存在的 id，写探测） | **60111（通过）** | 48002 |

## 两个凭证

| 凭证 | 环境变量 | 用途 |
| --- | --- | --- |
| 自建应用 secret | `WECOM_SECRET` | 审批、消息、OAuth、回调、**读**通讯录（入站同步、出站预览） |
| 通讯录同步 secret | `WECOM_CONTACTS_SECRET` | 只用于**写**通讯录（出站 apply） |

两者都是同一个 corp，但 token 不能互换：应用 secret 写通讯录报 48002，通讯录 secret 从新 IP 读报 48009。
`backend/cmd/wecomcheck` 是体检命令：

```bash
cd backend && go run ./cmd/wecomcheck              # 两把都测
cd backend && go run ./cmd/wecomcheck -credential contact
```

写权限的探测方式是向一个不存在的 userid 发 `user/update`：有权限时企业微信回 60111（成员不存在），
无权限回 48002/48009/60011。不会新建、改名或删除任何人。

## 预览

`GET /api/wecom/sync/outbound/preview`（权限 `wecom:sync-employees`，只读）

- 范围：`companies.is_wecom_synced = true` 的公司，`deleted_at IS NULL` 的员工。
- 动作：`create`（企业微信没有这个 userid）、`update`（有但字段不同）、`archive`（本地已离职/停用但企业微信还挂着）。
  `status = pending` 的员工不参与；企业微信有、本地没有的成员只计数（`wecom_only`），不碰。
- userid：优先 `employees.wecom_userid`，否则由工号派生（`[A-Za-z0-9._-]`，截 64 字节）；两人撞同一个 userid 时双方都报 problem。
- 字段：只比较可写的字段（姓名、职务、别名、手机、座机、邮箱、性别、部门、主部门、部门负责人）。
  本地为空的值永远不会去清空企业微信；`english_name` 不参与：企业微信没有可写的接口字段。
- **只能写、读不回来的四个字段**（手机、座机、邮箱、性别）：企业微信 2022 年后不再返回它们，读不回来就没法
  用"读"确认写入成功。做法是推送成功后把它们的哈希（`employees.wecom_pushed_fingerprint`，迁移 000245）记在
  员工上；本地值仍与这个指纹一致时，预览不再列出它们，否则每次预览都会把全公司几百人列为"待更新"。
  任何一项变了指纹就变，整组四个字段会再写一遍（值没变的那几个等于空操作）。
- 部门成员的读取按 8 个并发（`memberFetchWorkers`）：75 个部门串行要 ~28 秒，并发后只剩几秒；单个部门读失败
  仍然只计数不中断。
- 部门必须先映射（`departments.wx_dept_id`）；未映射的部门、没有任何已映射部门的员工都作为 problem 列出，不静默丢弃。
- 某个部门读失败（可见范围/权限）不会让整页失败：`summary.read_failures` + 顶层 `problems` 提示预览不完整。

## 应用

`POST /api/wecom/sync/outbound/apply`（权限 `wecom:sync-employees`）

```json
{ "employee_ids": [12, 15] }
```

服务端**重新计算**这一批员工的差异（不信任客户端提交的值），逐人写入，单条失败不影响其他人。
接口不限制人数（企业微信也没有这个限制，每个人本来就是一调用）；页面按 50 人一批发送，避免单个请求超过网关超时。

| 状态 | 含义 |
| --- | --- |
| `applied` | 已写入企业微信（create 成功后回写 `employees.wecom_userid`） |
| `refused` | 预览里的 problem 未解决（部门未映射、userid 重复、姓名为空…），没有调用企业微信 |
| `failed` | 企业微信拒绝了这次写入（错误码只进日志，返回可读提示） |
| `skipped` | 无需变更，或员工不在同步公司/尚未入职 |

已实现的动作：`create`（`user/create`）、`update`（`user/update`，只提交有差异的字段）。
**未实现**：`archive`（企业微信没有停用成员的接口，需要先决定"移入归档部门"还是"删除"）、
新建时设置部门负责人（`is_leader_in_dept` 只在 update 时随部门一起提交）。

### 回环抑制

企业微信会为每一次写入推 `change_contact` 回调。`push_echo.go` 记住刚写过的 userid（进程内，5 分钟），
回调处理器对命中的 userid 只确认、不再 stage 成入站待审变更——否则每推一个人就会在审核页多出一条自己造成的差异。
部署只有一个后端实例，进程内状态够用；重启丢失最多多出一条可驳回的待审项。

## 测试

- `backend/internal/modules/wecom/outbound_diff_test.go`：diff 构建器（纯逻辑）
- `backend/internal/modules/wecom/outbound_apply_test.go`：请求体构造
- `backend/internal/modules/wecom/push_echo_test.go`：回环抑制的过期
- `backend/internal/apitest/wecom_outbound_test.go`：预览与应用的接口链路（假企业微信 + 真实 SQL + 权限）
- `backend/internal/testutil/fakewecom/`：E2E 用的假通讯录（读写都实现，记录后端发来的写入）
- `frontend/e2e/wecom-push.spec.ts`：预览不写 → 确认后写入 → 回写 userid → 再预览无差异；未映射部门不可选
