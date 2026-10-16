---
title: 接口响应约定
description: 业务接口统一响应结构与前端处理约定
---

# 接口响应约定

后端业务接口统一返回 JSON：

```json
{
  "code": 0,
  "data": {},
  "msg": "ok"
}
```

- `code`: 业务状态码，`0` 表示成功，非 `0` 表示失败。
- `data`: 业务数据。失败时通常为 `null`。
- `msg`: 响应消息。成功默认为 `ok`，失败时放错误原因。

前端请求逻辑以 `code` 判断业务是否成功。当前后端业务失败也会返回 HTTP 200，前端不要只依赖 HTTP 状态码判断结果。

接口连接失败、服务不可达、返回体不是约定 JSON 时，前端按网络或接口异常处理。

## 本地账号注册

`POST /api/auth/register` 接收 `{ username, password }`，沿用现有本地账号注册服务。成功返回 `{ code: 0, data: { token, user }, msg: "ok" }`，创建的账号角色为 `user`，前端保存会话后自动登录。

`public.auth.allowRegister` 关闭时，前端隐藏注册入口，服务端仍会拒绝直接注册请求。用户名已存在、注册关闭或其他校验失败时返回业务失败，前端使用 `msg` 展示原因。

## 文本模型代理

后台文本推理统一请求上游流式响应：Chat Completions 和 Responses 使用 `stream=true`，Gemini 使用 `streamGenerateContent?alt=sse`。图片、视频、语音及媒体生成工具请求保留原传输方式。

调用方未开启流式时，服务端汇总为原协议的完整 JSON，保留正文、推理、工具调用和 usage；开启流式时及时转发片段。非流调用遇到上游错误或截断沿用 `{ code, data, msg }` 失败结构；流式响应已经开始时用 SSE `data: {"error":{"message":"..."}}` 通知失败，不返回成功终态。失败和取消沿用退款，已开始的响应不重试。

## 画布 Agent

画布 Agent 接口使用 `/api/canvas/agent`。普通请求沿用 `{ code, data, msg }`；启动执行返回运行快照，执行与 HTTP/SSE 连接独立，断线不会自动重跑工具。

上下文压缩只替换模型可见的历史摘要，不修改原始轨迹或重放工具。大型交换先保存为会话隔离的 artifact；摘要保留有界证据索引，模型需要原文时可通过 `canvas_actions` 中的只读 `read_result` 动作恢复。

`read_result` 参数为 `{ artifactId, offset? }`，`offset` 为非负整数字节位置，默认 0；每页最多 4096 字节，返回 `{ ok, artifactId, text, offset, nextOffset, totalBytes, done }`，UTF-8 字符不会在分页边界被切断。引用只能在相同租户、用户和会话内读取，不受本次 run ID 限制；不存在、跨作用域或非法 offset 均失败。结果原文和 artifact ID 不投影到公开工具进度详情。

证据保存、模型摘要、取消或摘要校验失败时保留原检查点，不提交部分摘要；摘要请求继续经过原 SDK 模型客户端和上游代理的鉴权与计费链。

无工具声明的摘要请求独立保留其结构化输出合同，不应用画布工具提示词回退。Chat 的 `response_format` 转为 Responses 时映射到 `text.format`。上游返回失败终态时不接收部分正文；Agent 错误只附加允许公开的终态及已知原因 `max_output_tokens` / `content_filter`，不返回供应商原始错误消息或未知原因文本。

摘要维护默认以 8192 tokens 为输出目标，并按模型安全窗口的三分之一、profile 默认上限与本轮显式上限收窄；输入预算同时扣除该输出预留。维护请求对已声明推理档位的 profile 使用 `low`，其他 profile 显式省略推理控制，不继承主规划的高推理配置。结构化摘要限制列表与字符串长度，并合并旧事实而非持续追加；上游仍返回 `max_output_tokens` 时不能提交部分摘要或重放画布工具。

Agent 的实际出站请求和原始响应写入既有 AI 调用日志：默认路径为 `data/logs/ai-calls/ai-calls-YYYY-MM-DD.log`，可由 `AI_LOG_DIR` 修改。`requestBody` 先记录 `canvas_agent_request parameters`（run/session、模型、真实 stream、各协议输出上限、推理及格式参数，缺省为 null），随后 `body` 为实际请求正文；`responseBody` 先记录 `canvas_agent_response`（上游 HTTP 状态、received、内容类型、bytesRead、truncated、eof/readError），随后为响应正文或 SSE 事件。日志条目的 `status` 仍是本地处理结果，可与上游状态不同。

两类正文各限制 64 KiB，超长保留头尾并显示截断标记；凭据与媒体数据脱敏，普通提示词和摘要内容保留，不记录鉴权头。原生工具回退与纠错分别记录各自的实际请求/响应；日志不预读或延迟等待完整响应后才转发，不改变推理和重试行为。

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| POST | `/guest` | 创建有效期内的临时本地工作区令牌 |
| GET / POST | `/sessions` | 列出 / 创建项目会话 |
| PATCH / DELETE | `/sessions/:sessionId` | 重命名 / 删除会话 |
| POST | `/sessions/:sessionId/runs` | 提交一轮用户请求 |
| GET | `/runs/:runId` | 读取完整运行快照及当前画布 |
| GET | `/runs/:runId/events` | 订阅 SSE 执行结果 |
| POST | `/runs/:runId/cancel` | 停止后续 Agent 操作 |
| POST | `/runs/:runId/approval` | 提交指定 token 的删除审批 |

登录请求使用 `Authorization: Bearer <JWT>`；临时工作区请求使用 `X-Agent-Guest-Token`。临时令牌只在服务端保存哈希，过期后不可读取该工作区；客户端不得提供用户身份或伪造工具结果。

SSE 每帧包含 `id` 和 `data`，`data` 为 `{ id, kind, data }`，`id` 为递增数字。`snapshot` / `done` 携带完整快照（包括 `blocks`、`plan` 和 `eventId`）；`block` 携带 `{ runId, block }`，按稳定块 ID 完整更新当前块；`plan` 携带 `{ runId, plan }`。`canvas` 携带已提交画布与创作状态，`approval` 携带待确认 token。客户端拒绝其他运行与旧游标事件，完整快照用于恢复，不触发工具重放。

停止 Agent 保留已经提交的媒体任务。终态 SSE 结束后，客户端仍需查询运行快照直到媒体任务结算。会话的 `lastRunId` 用于刷新后恢复这段观察。

Agent 的规划和压缩摘要等模型推理请求，在尚未向 Harbor 返回响应时遇到上游 HTTP 502、503、504，会对同一请求最多重试两次，分别等待 1 秒、2 秒。重试不重跑整轮 Agent，不重放画布工具或媒体提交；网络异常、其他 HTTP 错误和已经开始的响应流不会自动重试。停止执行会取消退避等待。一个模型请求只预扣一次算力点，重试成功不再扣费，最终失败沿用退款流程；重试耗尽保留最终上游状态码。

`blocks.kind` 为 `commentary`、`tool`、`plan`、`final`、`error` 或 `stop`。公开文字在当前块内流式更新，模型步骤结束后保留；最终答复、错误和停止不覆盖此前文字。`update_plan` 通过现有 `canvas_actions` 更新本轮计划，不修改 Flow revision；媒体动作可用 `planItemId` 关联计划，只有实际媒体成功才标记完成。计划状态为 `pending/running/waiting/completed/failed/cancelled`。

画布 revision 冲突使用 HTTP 409；请求失败不能把旧快照重新提交为新的 revision。审批必须属于原用户、会话和运行，过期或重复 token 返回失败。
