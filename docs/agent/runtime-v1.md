# 通用 Agent 运行时 V1

当前交付覆盖项目助手任务和联网调研。完整目标见 [RFC 001](README.md)。这版仍以单用户、单工作区为边界。HTTP、Outbox 转发器和 Temporal Worker 运行在同一个 Go 进程中，数据库与 Temporal 独立运行。

## 用户可以验证什么

打开项目助手，启用联网，选择「按需检索，最多 3 次」。发送「比较美国宠物纪念品的佩戴和摆放两种用途，缺少零售价格时再补查」。执行中可以暂停、继续或停止。展开执行步骤查看检索词、新增来源数和保留数量，进入市场调研核对最终报告。只有通过审批的竞品和方案才会改变项目。部署测试使用替身，实际发送会产生费用。

- 默认只允许一次搜索工具调用。手动选择的多轮授权只对本次发送有效。调研模型每轮接收已观察的结果、来源编号及剩余次数，选择换词或提交保留的编号。服务端限制次数、拒绝重复查询、过滤链接并校验编号。不能保证模型一定选择最好的证据。
- 公开调研与项目内部分析使用独立的工具集合和历史。公开调研只收到品类、市场、渠道和检索要求。普通联网任务的本轮问题也会提供给检索规划模型，请勿填写敏感信息。分析模型仅能以本次入选链接拟定竞品草稿。修改设计参数需要进入设计空间。
- 暂停阻止后续调用，已经登记发出的请求可能继续计费。继续使用原快照和剩余次数。停止是终态，已发出的请求仍可能产生费用。手动重新执行会创建新任务并重新计费。
- SSE 传输任务状态与进度。完整回答和来源在完成后读取，不含逐字输出或模型内部推理。

## 启动与迁移

先按根目录 README 构建。以下命令用于本机验证。准备独立的 PostgreSQL 16 数据库和 Temporal CLI，各工作区应使用独立的 Temporal 服务或隔离环境。当前使用默认命名空间与固定队列 `commerce-studio-v1`，Temporal 连接仅适合可信私网或本机。

```sh
# 终端 1
mkdir -p data
temporal server start-dev --ip 127.0.0.1 --headless --db-filename "$PWD/data/temporal.db"

# 终端 2，使用本机已配置好认证的 PostgreSQL
createdb commerce_studio
export STUDIO_DATABASE_URL='dbname=commerce_studio host=127.0.0.1 sslmode=disable'
export STUDIO_TEMPORAL_ADDR='127.0.0.1:7233'
./studio
```

两个变量同时为空时使用 SQLite 和进程内执行器。只设置其中一个时拒绝启动。私有云部署通过环境注入服务端供应商密钥，禁止将其写入版本库。启用持久化模式后，本地助手工具和已配置服务端密钥的模型任务进入 Temporal。只提供浏览器临时密钥的任务使用进程内执行器，重启后标为中断。密钥字段不会写入快照或工作流历史。概念图、余额查询仍使用同步接口。

已有 SQLite 项目时，先停止旧服务，确认没有运行中任务，用 SQLite 在线备份生成副本。在空 PostgreSQL 库**第一次启动时**将上面的 `./studio` 换为以下命令。

```sh
sqlite3 data/studio.db ".backup data/import.db"
STUDIO_IMPORT_SQLITE=data/import.db ./studio
```

程序会先升级该副本，再用一个事务导入项目、上传文件和历史任务。目标库已有项目时拒绝合并。后续启动不要再提供导入变量。切回 SQLite 只能访问原有快照，迁移后新增的数据需要单独备份。云电脑停止后需恢复 PostgreSQL、Temporal 及应用进程。预览环境不提供高可用或异地备份。

## 一次任务的执行路径

```mermaid
sequenceDiagram
    participant UI as 项目助手
    participant API as Go 服务
    participant DB as PostgreSQL
    participant R as 转发器
    participant T as Temporal
    participant W as Worker
    participant M as 模型或搜索
    UI->>API: 提交任务 ID、项目版本、检索上限
    API->>DB: 同一事务写任务、快照、Outbox、初始事件
    API-->>UI: 返回任务 ID
    R->>DB: 领取到期命令并设置租约
    R->>T: 使用固定工作流 ID 启动
    R->>DB: 标记已投递
    loop 每次推进最多新增一次外部调用
        T->>W: Advance 仅传项目与任务 ID
        W->>DB: 加载快照、控制版本和回执
        alt 已暂停
            W-->>T: 等待唤醒信号或定时复查
        else 可以执行
            W->>DB: 锁定任务行并登记操作
            W->>M: 发送一次请求
            M-->>W: 模型决策或搜索观察
            W->>DB: 保存回执、更新进度
        end
        API-->>UI: SSE 推送已提交事件
    end
    UI->>API: 取回报告或待审批草稿
```

| 故障点 | 行为 |
| --- | --- |
| 写入 Outbox 失败 | 任务、快照与事件随本次事务回滚 |
| 启动成功但确认丢失 | 租约到期后再次使用同一工作流 ID，核对工作流类型、队列和状态 |
| Worker 重启 | Temporal 重投 Activity，本地逻辑从快照重算，按位置、类型和输入摘要复用回执 |
| 已登记操作但缺少回执 | 标为中断，需人工核对账单。即使实际尚未发出，也不会自动重发 |
| 快照与当前调用不匹配 | 停止执行，避免跨版本误用旧回执 |
| 暂停和提交结果竞争 | 控制版本与运行状态共同约束写入，过期结果不能覆盖控制决定 |
| 已投递但工作流记录缺失 | 转发器空闲时检查已投递的活动任务。查无记录时按原 ID 恢复，明确终止时标记中断 |
| 断网或刷新 | 重新读取任务。事件端点支持 Last-Event-ID，前端遇到持续断流时回退为轮询 |

`internal/agentloop` 定义模型、工具和历史协议。`internal/agent` 负责业务策略和观察结果。`internal/durable` 负责调度、操作回放和核对。`internal/storage` 负责提交边界。供应商不参与数据库事务，无法承诺外部请求精确计费一次。

## 自动验证

使用独立测试库，连接串采用 PostgreSQL 关键字格式。测试会在库内创建并清理独立 schema，实际启动测试工作流，模型和搜索均使用固定响应。未设置对应变量时会跳过这些集成测试。

```sh
createdb commerce_test
export STUDIO_TEST_DATABASE_URL='dbname=commerce_test host=127.0.0.1 sslmode=disable'
export STUDIO_TEST_TEMPORAL_ADDR=127.0.0.1:7233
make verify
```

本版尚未实现外部 3D 生成作业、执行中改写目标、按金额预留额度、自动查账、跨租户隔离或自动清理历史快照。项目快照、模型输出与搜索摘录保存在数据库中，应限制数据库及备份访问，并规划保留周期。
