# 用 MCP 记录项目工作

在**项目管理**或**任务管理**页头点击 **MCP 接入**，开启全局自动记录，勾选需要接入的本机助手，点击**一键应用 MCP 与共享指令**。重启助手或重新连接 MCP 后，检查工具列表。使用内置路由时工具名为 `better-workspace__workspace_track`，直接连接时为 `workspace_track`。

打开项目详情的**项目设置**，可单独允许或暂停这个项目的任务更新。开关即时保存，仍受全局开关、排除目录和 AI 权限限制。保存项目目录后，切换到 **AI 接入指令**，可复制包含项目名、目录和 `projectId` 的提示词。助手配置对本机生效，不限于当前项目。

**设置 → 常规 → 工作管理与 MCP 接入** 中可管理排除范围和权限。手动配置时，在接入面板选择 **HTTP 配置** 或 **stdio 配置**，复制本机实际端口或可执行文件路径对应的 JSON。

服务随本机网关运行。它按助手调用保存记录，不监听目录、读取对话内容或执行提交、推送、合并和部署。工具可用后，是否会自动调用取决于助手及其指令。可以通过应用内装配接口分发共享指令，也可以手动添加以下内容。

> 有明确项目和成果目标时，开始前用 workspace_track 查询并接续原任务。仅在开工、方案确定、有新进展、阻塞、验证、交付和收尾时记录变化。保留 taskId，重试沿用同一 eventId。开发完成后单独报告实际验证结果和证据。无项目、闲聊、重复操作、用户要求跳过或服务拒绝记录时跳过。不要发送密钥和完整对话。

## 手动连接

| 方式 | 设置 |
| --- | --- |
| stdio | 使用本机可执行文件的完整路径，参数为 `["mcp","workspace"]`。以项目目录为工作目录启动。 |
| Streamable HTTP | 使用 `http://127.0.0.1:3455/mcp/magpie/workspace`，修改过网关端口时替换为实际端口。若启用了本机密钥要求，通过客户端的凭据配置提供网关授权。 |

仅允许本机助手访问。网页、代理转发、其他电脑和受到模型、账号或预算限制的网关密钥不能访问。MCP 工具范围继续遵循网关密钥设置。资源库中的助手选择决定向谁分发配置。直接调用遵循本机网关的访问规则。

## 从开工到交付

下例是 `tools/call` 的 `arguments`。按行调用，将 `TASK_ID` 换成开工时返回的 `taskId`。显式 `directory` 优先，其次使用 `_meta["magpie/roots"]` 的唯一文件 URI、当前轮的 `x-codex-turn-metadata.workspaces` 或 `turn.workspaces`、本机桥接目录。路由传来空根列表时不会使用路由进程的目录。多个目录时请明确指定。没有目录或既有关联时跳过，不创建待归类项目。已有项目和子任务可分别使用 `projectId` 和 `parentId`。

```jsonl
{"op":"query","directory":"D:/projects/orders","title":"导出订单"}
{"op":"task","directory":"D:/projects/orders","title":"导出订单","stage":"developing","checks":["导出结果核对"]}
{"op":"progress","taskId":"TASK_ID","stage":"developed","summary":"已实现 CSV 导出","next":"核对筛选范围","eventId":"orders-export-dev-1"}
{"op":"verify","taskId":"TASK_ID","check":"导出结果核对","verdict":"pass","evidence":"筛选后的 3 行订单与导出的 CSV 一致","eventId":"orders-export-check-1"}
{"op":"delivery","taskId":"TASK_ID","repo":"orders","branch":"feat/export","deliveryStatus":"unpushed"}
```

- `query` 只查询指定的任务、项目或当前工作范围，最多返回 8 条。查询结果不带历史证据和附件。重复上报返回 `duplicate: true` 时无需重试。
- 需要选择验证模板时，在查询中加入 `"includeTemplates":true`。助手可在 `task` 或 `progress` 中传入返回的模板名，例如 `"template":"后端"`，并用 `checks` 补充任务特有的检查。系统展开模板并合并同名检查，后续修改模板不会改变已经记录的任务。
- `task` 创建或接续目标，`progress` 只传变化的内容。开发完成用 `developed`。阻塞用 `blocked`，在 `summary` 说明原因，`next` 说明下一步。
- `verify` 使用 `pending`、`pass`、`fail`、`recheck` 或 `skip`。检查尚未执行时保持待验证。明确无需验证时才可用 `skip` 并提供理由。每次新的复验使用新的事件编号。
- 可在 `verify` 中附加 `imageData`。传入 PNG 或 JPEG 的完整 data URL，单张原图不超过 8 MiB 和 3200 万像素。仅在客户端能直接传递图片数据时使用。服务不读取助手指定的本地文件路径，也不下载图片链接。
- `delivery` 单独记录仓库、分支、提交、MR、环境和版本。未推送不影响开发与验证的完成判定。

暂停记录、排除项目或目录、调整权限请在应用内操作。助手不能替用户确认操作或改变这些权限。

## 离线补交

支持暂存的客户端保留原参数和稳定的 `eventId`，恢复后按发生顺序补交。服务端不读取客户端日志。时间须带时区，不能超过服务器当前时间一分钟，按 UTC 保存同一时刻。省略 `at` 时使用接收时间。历史进展保留在原工作时间，不覆盖较新的任务进度。

```json
{"op":"progress","taskId":"TASK_ID","summary":"完成接口设计","eventId":"orders-design-1","at":"2026-12-28T10:15:00+08:00"}
```

## 本机应用接口

以下接口使用应用现有的本地 JSON API 权限。助手不能通过 `workspace_track` 调用装配或同步。POST 请求使用 `application/json`。

| 接口 | 请求与响应 |
| --- | --- |
| `GET /api/workspace/mcp-status` | 只读。返回记录开关 `enabled`、路由开关 `hubEnabled`、`serverName`、`httpEndpoint`、`stdioCommand`、`stdioArgs`、`instructionSnippet`、`instructionApplied` 和 `agents`。 |
| `POST /api/workspace/mcp-setup` | 提交下方选择，返回更新后的完整状态。 |
| `POST /api/workspace/mcp-selftest` | 无需请求体。返回 `ok`、`checkedAt` 和 `steps`，每步含 `name`、`ok`、`detail`。 |
| `POST /api/workspace/sync` | 提交 `{}` 或按 `projectId`、`taskId` 筛选，两个条件同时提供时取交集。 |

```json
{"agents":["codex","claude"],"applyInstructions":true,"enableHub":true}
```

- `agents` 是本机可接收 MCP 的已检测助手。每项含 `id`、`name`、`installed`、`mcpConnected`、`instructionSynced`。后两项反映本机配置文件中的分发结果，助手重载后才能使用。没有共享指令入口的助手可手动配置。
- 装配必须明确提供完整的助手 ID 列表，空数组清除本服务的分发选择。共用 MCP 文件的助手需要一起选择。开启 Hub 是资源库的全局开关，传入 `false` 保持原开关。装配不改变工作记录开关。
- `applyInstructions` 开启时，资源库的 Better Workspace 指令集只分发给勾选且能接收指令的助手。重复装配只更新 `<!-- better-workspace:mcp-guide:begin -->` 和 `<!-- better-workspace:mcp-guide:end -->` 之间的说明。关闭时保留现有指令配置。
- 自测在应用进程内通过本机 MCP HTTP 处理器执行初始化、列工具、查询、写入、重复提交和回读。临时目录独立于正式配置，测试结束后清理。它不检查外部助手是否已重启或网关端口是否可达。

## 交付同步

在 `POST /api/workspace` 使用 `project` 设置模板和环境名。旧数据无需迁移。可通过 `"clear":["deliveryTemplate","environments"]` 清除项目设置。交付字段也可在手动 `delivery` 中用 `clear` 按任务、仓库、环境清除，保留历史快照。

```jsonl
{"op":"project","projectId":"PROJECT_ID","deliveryTemplate":"multi-env","environments":["dev","test","prod"]}
{"op":"delivery","taskId":"TASK_ID","repo":"orders","branch":"feat/export","deliveryStatus":"pushed","mr":"!45","mrUrl":"https://gitlab.example.com/team/orders/-/merge_requests/45","pipelineStatus":"running"}
```

| 模板 | 读取范围 |
| --- | --- |
| `none` | 跳过项目 |
| `local` | 仅本地分支、提交和工作区，干净时为 `committed` |
| `personal` | 加上相对 upstream 的领先提交数和推送状态 |
| `team`、`multi-env` 或未设置 | 再根据 origin 使用已登录的 `gh` 或 `glab` 查询当前分支最新 PR 或 MR 和检查结果 |

调用同步时只检查已关联任务和仓库的最新代码交付记录。单独指定 `taskId` 且尚无记录时，可用项目已关联的仓库建立第一条记录。仓库可用本机绝对路径指定独立工作树，否则使用项目目录。归档项目和环境部署记录不参与同步。分支不一致时保留原记录。仅读取本地 Git 引用，不执行 fetch，远程跟踪分支的时效取决于上次更新。每条命令最多等待 10 秒，全程不调用模型。

- `dirty` 优先显示未提交，`aheadCount` 大于零或确认没有 upstream 时显示未推送。远端合并不能消除本地未交付修改。流水线状态为 `running`、`passed`、`failed` 或 `unknown`，附 `pipelineUrl` 和可用的失败摘要 `pipelineError`。流水线通过不代表已部署。
- `syncSource` 为 `local-git`、`github`、`gitlab`、`manual` 或 `mcp`。助手不能指定同步来源、时间或修改项目模板。读取失败保留已知状态，无记录时为 `unknown`，并记录 `syncedAt` 和 `syncWarning`。
- 响应示例为 `{"synced":3,"updated":1,"warnings":[],"syncedAt":"2026-12-31T02:30:00Z"}`。`synced` 统计已写回检查时间的对象，含查询失败项，`updated` 统计新增的交付快照。只有实质变化追加历史，同步不改变任务完成日期或验证结论。
