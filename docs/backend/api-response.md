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

## 画布 Agent

画布 Agent 接口使用 `/api/canvas/agent`。普通请求沿用 `{ code, data, msg }`；启动执行返回运行快照，执行与 HTTP/SSE 连接独立，断线不会自动重跑工具。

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

`blocks.kind` 为 `commentary`、`tool`、`plan`、`final`、`error` 或 `stop`。公开文字在当前块内流式更新，模型步骤结束后保留；最终答复、错误和停止不覆盖此前文字。`update_plan` 通过现有 `canvas_actions` 更新本轮计划，不修改 Flow revision；媒体动作可用 `planItemId` 关联计划，只有实际媒体成功才标记完成。计划状态为 `pending/running/waiting/completed/failed/cancelled`。

画布 revision 冲突使用 HTTP 409；请求失败不能把旧快照重新提交为新的 revision。审批必须属于原用户、会话和运行，过期或重复 token 返回失败。
