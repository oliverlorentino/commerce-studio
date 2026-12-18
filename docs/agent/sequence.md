# Commerce Studio · Agent 全链路时序与稳定性设计

[横版图册 PDF](agent-sequence.pdf) · [架构提案](README.md) · [上下文](context.md) · [执行协议](execution.md) · [故障验收](validation.md)

**RFC 001 补充设计，待评审。** 下面按 Temporal Go 作为候选执行引擎推演，所有 ID、尺寸、次数和金额都是示例。现有 Go 服务使用 SQLite 和进程内任务，启动时标记中断，前端轮询进度。多轮自主搜索、持久化恢复、SSE 与异步生成模型属于目标实现。

> 用户想给美国市场做宠物纪念品，商品形式交给调研。查到第一批候选后，用户要求只做桌面摆件，生产单价不超过 8 美元。选定方向、确认规格和成本之后，提交一次 3D 生成。服务恰好在供应商接单后重启。

## 总览 · 从用户消息到可验收的样品

```mermaid
flowchart LR
    U[工作台与助手] -->|命令| API[Go API]
    API -->|事务| DB[(业务账本与事件)]
    DB -->|Outbox| T[Temporal 调度]
    T --> W[Go 工作流 Worker]
    W -->|安排 Activity| A[活动 Worker]
    A --> C[上下文与权限]
    A --> G[模型与工具网关]
    G --> S[模型 / 搜索 / 3D]
    A -->|结果引用与用量| DB
    A --> O[(私有对象存储)]
    S -->|异步回调| I[验签与收件箱]
    I --> DB
    DB -->|SSE 事件| U
```

| 跟踪对象 | 用途 |
|---|---|
| P1 · R1 · R2 | 项目 P1。需求任务 R1 委托公开调研子任务 R2，两者共享费用上限，隔离可见资料 |
| R3 · S4 · Q2 | 拟案与成本任务 R3 由用户发起，采纳规格 S4 后，按对应报价 Q2 测算 |
| R4 · O7 · J9 | 设计任务 R4 的付费提交 O7，对应供应商作业 J9。网络重试不能换成新订单 |
| M7 · A1 | 模型版本 M7 通过几何复检和人工审阅后进入打样，样品验收记录 A1 由人签署 |

**读图约定**　实线是请求或命令，虚线是结果、回执或通知，叉号表示回执丢失。时间向下。图中的“工作流”指 Temporal 调度下在 Go Worker 中执行的确定性代码。数据库、模型和网络操作均通过活动执行。API 的控制命令统一经数据库发件箱送达，后图合并了部分中转步骤。

## 01 · 从一句话启动可恢复任务

用户说“美国市场的宠物纪念品，形式你来调研”。先登记任务，再判断输入是否充分、授权是否覆盖这次检索。

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户与工作台
    participant A as Go API
    participant D as PostgreSQL
    participant T as 工作流 R1
    participant W as 活动 Worker
    U->>A: 发起需求任务，提交幂等键 K1
    A->>D: 同一事务写入 R1、命令和 Outbox
    D-->>A: 提交成功，保存请求摘要
    A-->>U: 202 已受理，返回 R1
    D->>T: 转发器按稳定 ID 启动 R1
    T->>W: 编译需求上下文并识别意图
    W-->>T: 形式交给调研，费用授权不足
    T->>W: 持久化等待点 W1 和授权请求
    W->>D: 写入 waiting_approval 及事件
    D-->>U: 经 SSE 展示范围与费用上限
    U->>A: 确认 W1，允许最多 3 次检索
    A->>D: 绑定金额、用途、接收方和有效期
    D-->>T: 转发授权事件，恢复原任务
    T->>W: 为子任务 R2 编译公开字段
```

**如何防重复**　K1 在租户、项目与命令类型内唯一。同键同参数取回 R1，同键不同载荷返回冲突。API 返回 202 只代表命令已落库。转发器宕机可重新投递，接收端按命令 ID 去重。

**何时等待用户**　若目标品类未知，先写 waiting_input 并只问缺口。明确“不确定”记为 deferred，明确“交给调研”记为 delegated。启动子任务后 R1 等待 R2 的成果引用，等待不消耗推理并发。

## 02 · 搜索结果如何回到下一轮

R2 只读取公开品类、地区、渠道和待验证目标。模型先看搜索结果，再决定保留哪些证据以及下一次要查什么。

```mermaid
sequenceDiagram
    autonumber
    participant T as 工作流 R2
    participant W as 活动 Worker
    participant D as 业务账本
    participant M as 决策模型
    participant S as 搜索服务
    T->>W: 第 1 轮，读取目标与允许工具
    W->>D: 固定上下文清单并预留推理费用
    W->>M: 公开需求、工具契约与剩余额度
    M-->>W: act · web_search，比较商品形式
    W-->>T: 落库后返回结构化决策引用
    T->>W: 校验参数、权限和停止条件
    W->>D: 登记检索操作，原子预留费用
    W->>S: 发出经检查的当地语言关键词
    S-->>W: 返回商品页、摘要与链接
    W->>D: 保存候选 E1 至 E3，结算用量
    W-->>T: 返回观察引用和剩余额度
    T->>W: 第 2 轮，带回工具调用和结果
    W->>M: 提供证据片段、来源编号与缺口
    M-->>W: 保留 E1，排除附加费，需查当地价格
    W-->>T: 提交 record_evidence 决策引用
```

**可用证据**　活动校验并执行 record_evidence。E1 是在售摆件，E2 只有配件附加费，E3 已下架。保存取舍理由和快照引用，模型不能自行签发 URL。原始网页既不能授权调用工具，也不能改变费用上限。

**继续还是结束**　每次观察后重新编译上下文。仍缺关键证据就允许换词再查，证据足够就 deliver，预算用尽就交付已有结论和明确缺口。各轮模型调用同样登记费用，后续图省略重复记账步骤。

## 03 · 用户暂停、改目标，再恢复

用户补充“只看桌面摆件，生产单价不超过 8 美元”。暂停阻止新派发，已经在途的结果按原版本归档。生产成本限制只留在私有任务。

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户与工作台
    participant A as Go API
    participant D as 业务账本
    participant T as 父子工作流
    participant W as 活动 Worker
    U->>A: 暂停 R1，覆盖子任务 R2
    A->>D: 原子关闭派发并递增控制版本
    D-->>T: 通知暂停，目标仍为 v1
    W->>D: 如有迟到结果，记入 v1 并结算
    T-->>U: 经活动与事件流确认已暂停
    U->>A: 补充桌面用途和生产成本上限
    A->>D: 写入目标 v2，原授权不扩大
    U->>A: 确认恢复 v2
    A->>D: 校验控制版本并解除暂停
    D-->>T: 按序送达目标变更与恢复指令
    T->>W: 重算有效输入，仅沿用相关证据
    W-->>T: E1 可复用，剩余 2 次检索
    T->>W: 按新范围继续第二次检索
    W-->>T: E5 补齐证据，模型提出交付
    T->>W: 验收并发布报告，唤醒 R1
```

**并发边界**　这里假设只有第一次检索已收费。控制版本与目标版本分别递增。每次获取派发权都核对祖先任务的暂停、取消与版本，避免子任务等到信号送达才停。旧决策不得触发新调用。

**暂停与取消**　暂停保留等待点、剩余额度和数据引用。取消禁止恢复原任务，迟到回执仍须对账。重新探索可创建关联任务并引用有效资料。超出原授权的目标变更需要重新批准。

## 04 · 报告如何转成规格和成本

报告已经出现在“市场调研”，竞品库仍可为空。用户选定方向后才进入拟案，生产成本由可核实报价和确定性代码计算。

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户与工作台
    participant A as Go API
    participant D as 成果与账本
    participant T as 工作流 R3
    participant W as 活动 Worker
    U->>A: 选定报告中的桌面摆件，确认需求
    A->>D: 校验候选集，采纳需求与方向
    U->>A: 请求拟案与成本测算
    A->>D: 登记 R3 及输入版本
    D->>T: 发件箱启动 R3
    T->>W: 根据已采纳方向和 E1、E5 拟案
    W->>D: 保存候选 S4 及规格检查报告
    D-->>U: 展示 100 mm 规格与待确认项
    U->>A: 采纳 S4，录入并选用报价 Q2
    A->>D: 校验版本、计量单位和报价归属
    D-->>T: 对应等待点已确认
    T->>W: 调用成本工具，按单件口径核算
    W->>D: 持久化 S4、Q2 与测算假设
    D-->>U: 展示是否满足 8 美元生产单价上限
    U->>A: 确认测算，并单独授权一次生成
```

**三种决定**　调研交付、成果采纳和批准花费分别记录。授权一次 3D 生成绑定 S4、素材摘要、供应商、金额上限和有效期。用户确认规格不会自动触发扣费。

**缺少数据时**　未取得同规格报价就暂停测算并列出缺口。零售价不能代替生产成本。若生产单价超限，返回方案修订或用户明确批准的例外。以下假设 S4 和 Q2 已通过核对。

## 05 · 3D 已接单，回执却丢了

R4 已登记一次生成操作 O7。供应商创建了 J9，Worker 在保存回执前退出。恢复时最重要的问题是外部是否已经受理。

```mermaid
sequenceDiagram
    autonumber
    participant T as 工作流 R4
    participant W as 活动 Worker
    participant D as 操作账本
    participant P as 3D 供应商
    T->>W: 请求执行 O7，引用规格 S4
    W->>D: 校验授权，预留费用并取得派发权
    D-->>W: 已记录 dispatching
    W->>P: 提交生成，携带客户请求号 O7
    P--xW: 已创建 J9，回执未能持久化
    Note over T,P: Worker 重启，Temporal 重放已确认的历史
    T->>W: 安排核对 O7，禁止直接重新生成
    W->>D: 查询原操作和未结算预留
    D-->>W: 已派发，作业号未知
    W->>P: 用 O7 查单，确认受理事实
    P-->>W: 返回已有作业 J9
    W->>D: 唯一绑定 O7 与 J9
    W-->>T: 等待 J9，释放执行资源
    P-->>W: 经回调入口验签并去重
    W->>D: 核实结果并幂等结算
    D-->>T: 通过发件箱唤醒 R4
```

**没有查单能力时**　没有有效幂等保证，也无法确认是否受理，就保留预留额度并转人工对账。普通“查无记录”可能源于延迟。仅在权威确认未受理或同键幂等仍有效，且权限仍允许时重新派发。

**Temporal 的边界**　工作流重放可以恢复进度。外部是否扣费仍由操作账本和供应商回执共同确认。付费提交禁用默认自动重试。回调丢失时用持久定时器查单，等待过程中不调用模型。

## 06 · 复检、采纳与断线补读

生成成功只代表拿到了文件。几何检查、人工外观审核与实物验收各自绑定具体版本，工作台和侧栏通过同一事件流同步。

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户与工作台
    participant A as Go API
    participant D as 成果与事件
    participant T as 工作流 R4
    participant W as 几何 Worker
    T->>W: 隔离读取 J9 产物，核对规格 S4
    W-->>T: 高度 103 mm，超出示例公差
    T->>W: 在授权范围内修复并重新测量
    W->>D: 写入 M7 哈希、测量和预览引用
    W-->>T: 达到几何要求，等待人工审阅
    T->>D: 经活动写入验收请求与事件 42
    U->>A: 断线重连，从事件 41 之后补读
    A->>D: 校验访问范围，读取后续事件
    A-->>U: SSE 返回 42，展示预览与实测
    U->>A: 确认模型哈希与输入版本 S4
    A->>D: 原子复核依赖，采纳 M7 并发布事件
    D-->>T: 已采纳，完成设计任务 R4
    A-->>U: 助手和工作台同步到打样阶段
    U->>A: 打样后签署实物验收 A1
    A->>D: 绑定样品编号、M7 和验收结论
```

**版本冲突**　若规格已经换成 S5，采纳事务返回 409 和差异清单。M7 仍可回看，复核前无法作为 S5 的正式模型。实际样品未通过时，新建关联修订任务，不覆盖旧验收记录。

**恢复显示**　事件序号按 Run 单调递增，客户端按 run_id 和 seq 去重。游标过期时先取带高水位的快照再补读。关网页不取消任务。没有原子采纳事件，界面就不打勾。

## 07 · 核心实现边界

以下是**设计伪代码**。接口名用于说明事务和执行责任，不能直接作为 Temporal SDK 示例编译。核心逻辑保持与引擎解耦。纯函数负责根据状态产生命令，适配层把命令映射为工作流等待、子任务或活动。

### 决策与执行分离

```go
func Advance(s State, e Event) (State, Command) {
    s = ApplyOnce(s, e) // 已分配序号，纯状态转移
    return s, Route(s)
}

func Route(s State) Command {
    switch {
    case s.Terminal:
        return Noop()
    case s.Cancelled:
        return StopAndReconcile(s.Pending)
    case s.UnknownCharge:
        return ReconcileOnly(s.OperationID)
    case s.Expired:
        return CloseWithGaps(s.Evidence)
    case s.Paused || s.Waiting:
        return Await(s.Cursor, s.Deadline)
    case s.InputChanged:
        return RebuildContext(s.GoalVersion)
    case s.Exhausted:
        return CloseWithGaps(s.Evidence)
    case s.Decision == nil:
        return CompileAndDecide(s.ManifestRef)
    default:
        return ValidateAndRoute(s.Decision)
    }
}
```

暂停与等待是正交状态，暂停期间仍处理回调、结算和到期事件。恢复只解除暂停，原来的等待条件仍然生效。旧目标下的决策作废，重编上下文后再决定能否复用旧观察。工作流只使用确定性 API，所有外部读写通过活动完成。

### 付费操作的最后一道检查

```sql
BEGIN;
-- 固定顺序锁定根任务、子任务、授权、账户与操作
-- 同一事务校验权限、期限、请求摘要、输入版本及额度
-- operation_id 已有预留，重复提交不再冻结
UPDATE operations
   SET state = 'dispatching', attempt_id = :attempt
 WHERE tenant_id = :tenant AND run_id = :run
   AND operation_id = :op AND state = 'reserved'
   AND request_hash = :hash
   AND control_version = :current_control
   AND goal_version = :current_goal
RETURNING operation_id;
-- 仅取得一行且提交确认成功的本次尝试可以发送
COMMIT;
```

`:current_control` 和 `:current_goal` 取自本事务锁定的最新控制记录。若本任务或祖先已暂停、取消，授权过期或输入版本变化，在 UPDATE 前拒绝。零行更新则读回原记录并按原状态处理，不能再次发送。提交结果未知时也先查账本。数据库事务不跨网络请求。

### Go 与 Temporal 的对应关系

| 技术位置 | 落地方式 | 不可破坏的约束 |
|---|---|---|
| API 与发件箱 | 提交命令后，转发器调用 ExecuteWorkflow 或 SignalWorkflow | 启动使用稳定 Workflow ID，重投按 command_id 去重。禁止已结束任务因旧消息重启 |
| 工作流与控制 | GetSignalChannel、Selector、持久定时器、ExecuteChildWorkflow | 只送命令引用，乱序先补缺。子任务继承祖先栅栏和剩余预算 |
| 活动与供应商 | ExecuteActivity，明确设置超时、重试类型及心跳 | 非幂等收费提交的 MaximumAttempts 设为 1。独立对账活动负责查询 |
| 持久化结果 | PostgreSQL 记录决策、引用、费用和用户事件，私有对象存储保留大文件 | 只把受控引用和安全状态写入工作流历史。敏感载荷加密，凭据仅 Worker 可取 |
| UI 恢复 | GET /runs/{id} 与 GET /runs/{id}/events | 先展示已受理，再显示实际生效状态。对话和工作台按相同成果 ID 更新 |

### 对现有接口的补充提案

`POST /runs/{id}/controls` 接受 pause、steer 和 resume，沿用 Idempotency-Key。取消继续使用 [执行协议](execution.md) 的 cancel 端点。以下示例假设先暂停再修改，暂停前后原来的等待点仍有效。

```json
{
  "command_id": "cmd-15",
  "kind": "steer",
  "expected_control_version": 6,
  "expected_goal_version": 1,
  "patch": {
    "usage": "桌面展示",
    "unit_production_cost_ceiling": {"currency": "USD", "amount_minor": 800}
  }
}
```

接收后控制版本变为 7、目标版本变为 2，任务保持暂停。恢复命令携带这两个新版本。旧窗口仍提交 6 和 1 时返回 409。一次指令不能同时扩大费用许可。只将“桌面展示”投影到公开调研任务，成本限制留在后续私有测算。

### 验收这条链路

1. 两次提交 K1，只有一个 R1，首次提交成功但 HTTP 断线也能取回。
2. 首次观察后模型可选择早停或改词。用出站测试标记验证 R2 看不到私有成本。
3. 暂停后旧决策无法取得新派发权，恢复后同一旧观察不会二次结算。
4. 模拟 O7 已受理但丢失回执，最多一次实际受理。无法确认时冻结额度并升级对账，不假定供应商提供幂等。
5. 从事件 41 重连，两次收到 42 只展示一份候选。将 S4 更新为 S5 后，旧采纳请求必须失败。
6. 实际投产前按[故障验收表](validation.md)在测试环境执行重放、故障注入和恢复演练。图中链路仅为设计推演。
