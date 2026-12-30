# 用 MCP 记录项目工作

在资源库的 MCP 服务中搜索 **Better Workspace**，安装时只勾选需要记录工作的本机助手。重启助手或重新连接 MCP 后，检查工具列表。使用内置路由时工具名为 `better-workspace__workspace_track`，直接连接时为 `workspace_track`。

服务随本机网关运行。它按助手调用保存记录，不监听目录、读取对话内容或自动执行 Git 操作。工具可用后，是否会自动调用取决于助手及其指令。希望多个助手遵循相同规则时，可以在共享指令里加入这一段。

> 有明确项目和成果目标时，开始前用 workspace_track 查询并接续原任务。仅在开工、方案确定、有新进展、阻塞、验证、交付和收尾时记录变化。保留 taskId，重试沿用同一 eventId。开发完成后单独报告实际验证结果和证据。无项目、闲聊、重复操作、用户要求跳过或服务拒绝记录时跳过。不要发送密钥和完整对话。

## 手动连接

| 方式 | 设置 |
| --- | --- |
| stdio | 使用本机可执行文件的完整路径，参数为 `["mcp","workspace"]`。以项目目录为工作目录启动。 |
| Streamable HTTP | 使用 `http://127.0.0.1:3425/mcp/magpie/workspace`，修改过网关端口时替换为实际端口。若启用了本机密钥要求，通过客户端的凭据配置提供网关授权。 |

仅允许本机助手访问。网页、代理转发、其他电脑和受到模型、账号或预算限制的网关密钥不能访问。MCP 工具范围继续遵循网关密钥设置。资源库中的助手选择决定向谁分发配置。直接调用遵循本机网关的访问规则。

## 从开工到交付

下例是 `tools/call` 的 `arguments`。按行调用，将 `TASK_ID` 换成开工时返回的 `taskId`。助手已传递唯一工作目录时可省略 `directory`。有多个工作目录时显式指定本次工作的目录。已有项目和子任务可分别使用 `projectId` 和 `parentId`。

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
