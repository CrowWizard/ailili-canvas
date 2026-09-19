# 接口与数据库字典

> 文档范围：Project、Book、Chapter、Flow/Canvas、Asset、Task、Execution，以及 Web 和 Agents CLI 的持久化边界。
>
> 说明：本文档根据当前 API 模块、Prisma schema、迁移和前端调用链整理。表名和字段名以 `apps/hono-api/prisma/schema.prisma` 为准；接口的精确 URL、HTTP method 和序列化格式应以对应 routes/service 实现为准。未在 route 中逐条确认的内容标记为“逻辑接口”或“建议约定”，不应直接当作已发布的公共 API。

## 1. 系统边界

核心请求链路：

```text
HTTP Request
  -> 认证 middleware
  -> 当前用户上下文 userId
  -> project/chapter/flow 权限解析
  -> module service
  -> repository
  -> Prisma/PostgreSQL
```

资源层级：

```text
User
└── Project
    ├── Book
    │   └── Chapter
    │       └── Flow / Canvas
    ├── Asset
    ├── Task
    └── Execution
```

`projectId`、`chapterId`、`flowId`、`assetId`、`taskId` 和 `executionId` 只是资源定位参数，不是权限证明。服务端必须结合当前认证用户重新校验资源归属或共享权限。

## 2. 通用接口约定

### 2.1 认证与授权

接口通常依赖请求上下文中的：

- `userId`：当前认证用户。
- `sessionId`：当前登录会话或 Agent 会话。
- `teamId`、团队成员关系或项目共享关系：协作访问时使用。

授权逻辑应遵循：

```text
request.userId
  -> 是否拥有 project
  -> 或是否通过 team/project sharing 获得访问权限
  -> 再访问 project 下的 chapter/flow/asset/task/execution
```

子资源不能只按 ID 查询。逻辑上应等价于：

```sql
SELECT child.*
FROM child
JOIN projects ON projects.id = child.project_id
WHERE child.id = :childId
  AND (
    projects.owner_id = :userId
    OR project_has_access(:userId, projects.id)
  );
```

### 2.2 推荐响应结构

单资源：

```json
{
  "data": {
    "id": "...",
    "projectId": "...",
    "createdAt": "...",
    "updatedAt": "..."
  }
}
```

列表：

```json
{
  "data": [],
  "pagination": {
    "page": 1,
    "pageSize": 20,
    "total": 100
  }
}
```

具体 route 也可能直接返回对象或数组，调用方应以实现为准。

错误：

```json
{
  "error": {
    "code": "PROJECT_ACCESS_DENIED",
    "message": "You do not have access to this project"
  }
}
```

建议稳定区分：

| HTTP 状态 | 含义 |
|---|---|
| `400` | 参数缺失、格式错误、请求结构错误 |
| `401` | 未登录或认证信息无效 |
| `403` | 已登录但没有资源权限 |
| `404` | 资源不存在，或出于安全原因隐藏资源存在性 |
| `409` | 唯一约束、版本冲突、幂等或状态冲突 |
| `422` | 业务字段校验失败 |
| `500` | 服务端异常 |
| `502/503` | 外部服务、队列或执行器不可用 |

## 3. 接口目录

下表是按当前模块整理的逻辑接口。若需要生成可直接导入的 OpenAPI 文件，还需要逐个核对 route 注册、HTTP method、路径参数和 schema。

### 3.1 Project

| 逻辑接口 | 作用 | 权限要求 |
|---|---|---|
| `createProject` | 创建项目 | 当前用户；服务端写入 `owner_id` |
| `getProject` | 查询项目 | owner 或项目共享成员 |
| `listProjects` | 查询当前用户可见项目 | 仅返回可访问项目 |
| `updateProject` | 修改名称、描述等元数据 | owner 或具备编辑权限的成员 |
| `deleteProject` | 删除或归档项目 | 通常需要 owner；需确认级联策略 |
| `getProjectDirectory` | 查询项目目录/下属内容索引 | 项目访问权限 |
| `updateProjectSharing` | 修改团队共享关系 | owner 或管理权限 |

创建请求的逻辑字段：

```json
{
  "name": "Project name",
  "description": "Optional description",
  "directoryId": "optional-directory-id"
}
```

客户端不应提交或覆盖 `ownerId`。项目目录约束见迁移：`20260801160000_enforce_single_project_directory`。

### 3.2 Book

| 逻辑接口 | 作用 |
|---|---|
| `createBook` | 在可访问项目下创建书籍 |
| `getBook` | 查询书籍详情 |
| `listBooksByProject` | 查询项目下的书籍 |
| `updateBook` | 修改书籍元数据 |
| `deleteBook` | 删除或归档书籍 |
| `reorderBooks` | 调整书籍顺序，如启用 |

创建请求可能包含：

```json
{
  "projectId": "...",
  "title": "...",
  "description": "...",
  "sortOrder": 0
}
```

必须先校验 `projectId` 的访问权限，再写入 Book。

### 3.3 Chapter

| 逻辑接口 | 作用 |
|---|---|
| `createChapter` | 创建章节 |
| `getChapter` | 查询章节 |
| `listChapters` | 查询某个 Book/Project 的章节 |
| `updateChapter` | 修改标题、摘要、正文/元数据 |
| `deleteChapter` | 删除或归档章节 |
| `reorderChapters` | 调整章节顺序 |
| `getChapterCanvas` | 获取章节画布 |
| `getChapterFlow` | 获取章节 Flow |
| `getChapterIndexContext` | 获取章节在 Book 中的索引上下文 |

创建请求的逻辑字段：

```json
{
  "projectId": "...",
  "bookId": "...",
  "title": "Chapter 1",
  "content": "...",
  "sortOrder": 0
}
```

服务端应验证：

```text
当前用户 -> project 可访问
book -> 属于 project
chapter -> 创建在该 project/book 下
```

### 3.4 Flow / Canvas

| 逻辑接口 | 作用 |
|---|---|
| `getFlow` | 查询 Flow |
| `getFlowByChapter` | 查询章节当前画布 |
| `createFlow` | 创建画布/工作流 |
| `updateFlow` | 保存完整 Flow |
| `patchFlow` | 增量更新节点或边 |
| `createFlowRevision` | 保存新版本 |
| `publishFlow` | 发布可执行版本，如启用 |
| `syncFlowToBook` | 将画布内容同步到书籍/章节索引 |

逻辑 Flow 数据：

```json
{
  "id": "flow-id",
  "projectId": "project-id",
  "chapterId": "chapter-id",
  "revision": 12,
  "nodes": [
    {
      "id": "node-1",
      "type": "text",
      "position": { "x": 100, "y": 200 },
      "data": {}
    }
  ],
  "edges": [
    { "id": "edge-1", "source": "node-1", "target": "node-2" }
  ]
}
```

章节画布保存逻辑：

```json
{
  "chapterId": "...",
  "flow": { "nodes": [], "edges": [] },
  "revision": 12
}
```

`chapters.canvas_flow_revision` 和 `flows.canvas_revision` 用于乐观锁。过期 revision 应返回 `409`，例如：

```json
{
  "error": {
    "code": "CANVAS_REVISION_CONFLICT",
    "currentRevision": 13
  }
}
```

### 3.5 Asset

| 逻辑接口 | 作用 |
|---|---|
| `createAsset` | 创建资产元数据 |
| `getAsset` | 查询资产 |
| `listProjectAssets` | 查询项目资产 |
| `listUserAssets` | 查询用户资产库 |
| `updateAsset` | 修改名称或元数据 |
| `deleteAsset` | 删除资产或解除引用 |
| `attachAssetToProject` | 将用户资产绑定到项目 |
| `detachAssetFromProject` | 移除项目引用 |
| `getAssetDownloadUrl` | 获取访问或下载地址 |

Asset 有两种逻辑语义：

- 用户级资产：`owner_id = userId`，`project_id` 为空或不参与项目绑定。
- 项目级资产：`project_id = projectId`，同时保留创建者/所有者。

查询不能只按 `assetId`，必须结合 `owner_id`、`project_id` 和项目访问权。当前 `assets` 表的实际字段只有 `id`、`name`、`data`、`owner_id`、`project_id`、`created_at`、`updated_at`；文件 MIME、大小、存储 key 等可能保存在 `data` 或其他资产 URI/业务结构中，不能直接假定为独立列。

### 3.6 Task

| 逻辑接口 | 作用 |
|---|---|
| `createTask` | 创建任务 |
| `getTask` | 查询任务状态 |
| `listTasks` | 查询项目、章节或执行下的任务 |
| `cancelTask` | 取消任务 |
| `retryTask` | 重试任务 |
| `getTaskResult` | 查询任务结果 |
| `getTaskStatus` | 查询任务状态记录 |

任务状态应以代码常量/枚举为准，常见逻辑状态包括：

```text
queued -> running -> succeeded
queued -> running -> failed
queued/running -> cancelled
failed -> retrying -> running
```

不能只按 `taskId` 返回结果，应沿 `task -> execution/flow/chapter -> project` 关系校验当前用户权限。

### 3.7 Execution

| 逻辑接口 | 作用 |
|---|---|
| `createExecution` | 创建工作流执行 |
| `startExecution` | 启动执行 |
| `getExecution` | 查询执行详情 |
| `listExecutions` | 查询项目、章节或 Flow 的执行 |
| `cancelExecution` | 取消执行 |
| `retryExecution` | 创建重试/恢复执行 |
| `getExecutionResult` | 查询执行产物 |
| `getExecutionEvents` | 查询执行事件和进度 |
| `resumeExecution` | 根据连续性信息恢复执行 |

典型请求：

```json
{
  "projectId": "...",
  "chapterId": "...",
  "flowId": "...",
  "input": {},
  "idempotencyKey": "..."
}
```

服务端必须验证：

```text
project accessible by user
chapter belongs to project
flow belongs to chapter/project
input conforms to workflow contract
idempotencyKey 未与冲突 payload 重复使用
```

Execution 的重试应新增 attempt 或新的恢复执行记录，不能覆盖原始失败事实。

## 4. Agents CLI 接口边界

关键文件：

- `apps/agents-cli/src/bridge/contracts.ts`
- `apps/agents-cli/src/bridge/chat-lifecycle.ts`
- `apps/agents-cli/src/bridge/event-projector.ts`
- `apps/agents-cli/src/bridge/delivery-contract.ts`
- `apps/agents-cli/src/bridge/harness-runtime.ts`
- `apps/agents-cli/src/bridge/mcp-gateway.ts`
- `apps/agents-cli/src/bridge/http-server.ts`

CLI 负责聊天会话、事件投影、Agent 调用、工具转发以及项目/章节上下文传递。它不是服务端授权中心，也不是数据库事实源。

本地会话通常按以下维度隔离：

```text
userId + sessionId
```

`projectId` 和 `chapterId` 属于请求上下文。服务端每次接收工具调用时仍必须重新执行项目和章节授权校验。

## 5. 数据库字典

以下字段名以 `apps/hono-api/prisma/schema.prisma` 当前模型为准。Prisma 模型使用复数 snake_case 表名。

### 5.1 users

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 用户主键 | PK |
| `login` | String | 登录标识 | 非空 |
| `name` | String? | 显示名称 | 可空 |
| `avatar_url` | String? | 头像 | 可空 |
| `email` | String? | 邮箱 | 可空 |
| `phone` | String? | 手机号 | 可空 |
| `password_hash` | String? | 密码哈希 | 可空 |
| `password_salt` | String? | 密码盐 | 可空 |
| `role` | String? | 角色 | 可空 |
| `disabled` | Int | 是否禁用 | 默认 `0` |
| `deleted_at` | String? | 删除时间 | 可空 |
| `guest` | Int | 是否游客 | 默认 `0` |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

`users` 是所有权和会话授权的起点。

### 5.2 projects

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 项目主键 | PK |
| `name` | String | 项目名称 | 非空 |
| `is_public` | Int | 是否公开 | 默认 `0`；索引 |
| `owner_id` | String? | 所有者 | FK -> `users.id`；索引 |
| `clone_count` | Int | 克隆数 | 默认 `0` |
| `sort_weight` | Int | 排序权重 | 默认 `0` |
| `active_workflow` | String | 当前工作流 | 默认 `free_canvas` |
| `project_kind` | String | 项目类型 | 默认 `creative` |
| `channel_slug` | String? | 发布频道 | 可空；联合索引 |
| `cover_url` | String? | 封面 | 可空 |
| `description` | String? | 描述 | 可空 |
| `published_at` | String? | 发布时间 | 可空 |
| `view_count` | Int | 浏览数 | 默认 `0` |
| `like_count` | Int | 点赞数 | 默认 `0` |
| `favorite_count` | Int | 收藏数 | 默认 `0` |
| `comment_count` | Int | 评论数 | 默认 `0` |
| `hot_score` | Float | 热度分数 | 默认 `0`；联合索引 |
| `forked_from_project_id` | String? | 源项目 | 可空；索引 |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

### 5.3 team_project_shares

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `project_id` | String | 项目 | 复合 PK；FK -> `projects.id` |
| `team_id` | String | 团队 | 复合 PK；FK -> `teams.id` |
| `access` | String | 访问级别 | 默认 `edit` |
| `shared_by_user_id` | String | 分享操作者 | FK -> `users.id` |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

主键为 `(project_id, team_id)`，团队可通过 `team_memberships` 间接获得项目访问权。

### 5.4 chapters

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 章节主键 | PK |
| `owner_id` | String | 所有者 | FK -> `users.id` |
| `project_id` | String | 所属项目 | FK -> `projects.id` |
| `chapter_index` | Int | 项目内章节编号 | `(project_id, chapter_index)` 唯一 |
| `title` | String | 标题 | 非空 |
| `summary` | String? | 摘要 | 可空 |
| `status` | String | 章节状态 | 非空 |
| `sort_order` | Int | 展示顺序 | 非空 |
| `cover_asset_id` | String? | 封面资产 | 可空 |
| `continuity_context` | String? | 连续性上下文 | 可空 |
| `style_profile_override` | String? | 样式覆盖 | 可空 |
| `legacy_chunk_index` | Int? | 旧分块编号 | 可空 |
| `source_book_id` | String? | 来源书籍 | 可空 |
| `source_book_chapter` | Int? | 来源章节号 | 可空 |
| `last_worked_at` | String? | 最近工作时间 | 可空；项目索引 |
| `canvas_flow` | String? | 章节画布 Flow JSON 字符串 | 可空 |
| `canvas_flow_revision` | Int | 画布乐观锁版本 | 默认 `0` |
| `adaptation_contract` | String? | 改编合同 JSON | 可空 |
| `film_spec` | String? | 交付范围/时长等 JSON | 可空 |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

迁移 `20260421000000_chapters_add_canvas_flow` 引入章节画布字段。`canvas_flow = null` 表示尚未初始化画布。

### 5.5 flows

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | Flow 主键 | PK |
| `name` | String | Flow 名称 | 非空 |
| `data` | String | Flow 图数据/JSON | 非空 |
| `owner_id` | String? | 所有者 | FK -> `users.id`；索引 |
| `project_id` | String? | 所属项目 | FK -> `projects.id`；索引 |
| `canvas_revision` | Int | 画布乐观锁版本 | 默认 `0` |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

### 5.6 flow_versions

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 版本主键 | PK |
| `flow_id` | String | 所属 Flow | FK -> `flows.id`；索引 |
| `name` | String | 版本名称 | 非空 |
| `data` | String | 版本数据 | 非空 |
| `user_id` | String? | 创建者 | FK -> `users.id`；索引 |
| `created_at` | String | 创建时间 | 非空 |

### 5.7 assets

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 资产主键 | PK |
| `name` | String | 资产名称 | 非空 |
| `data` | String? | 资产数据或元数据 | 可空 |
| `owner_id` | String | 用户所有者 | FK -> `users.id`；索引 |
| `project_id` | String? | 项目归属 | 可空；FK -> `projects.id`；索引 |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |

当前 schema 没有将 `mimeType`、`size`、`storageKey` 单独定义为列；这些信息可能在 `data`、`asset_uris` 或外部存储元数据中。

### 5.8 asset_uris

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | URI 记录主键 | PK |
| `type` | String | URI 类型 | 非空 |
| `cdn_url` | String | CDN 地址 | 非空 |
| `task_id` | String? | 生成任务 | 可空；索引 |
| `node_id` | String? | 画布节点 | 可空 |
| `user_id` | String | 所有者 | FK -> `users.id`；索引 |
| `created_at` | String | 创建时间 | 非空 |

### 5.9 task_results

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `user_id` | String | 所有者 | 复合 PK；FK -> `users.id` |
| `task_id` | String | 任务 ID | 复合 PK |
| `vendor` | String | 执行供应商 | 非空 |
| `kind` | String | 结果类型 | 非空 |
| `status` | String | 结果状态 | 索引 |
| `result` | String | 结果内容 | 非空 |
| `chapter_id` | String? | 章节 | 可空 |
| `node_id` | String? | 节点 | 可空 |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |
| `completed_at` | String? | 完成时间 | 可空 |

主键为 `(user_id, task_id)`，不是单独的 `task_id`。

### 5.10 task_statuses

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 状态记录主键 | PK |
| `task_id` | String | 任务 ID | `(task_id, provider)` 唯一 |
| `provider` | String | 供应商 | 唯一键组成部分 |
| `user_id` | String? | 用户 | 可空；索引 |
| `status` | String | 当前状态 | 索引 |
| `data` | String? | 状态数据 | 可空 |
| `created_at` | String | 创建时间 | 非空 |
| `updated_at` | String | 更新时间 | 非空 |
| `completed_at` | String? | 完成时间 | 可空 |

### 5.11 workflow_executions

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 执行主键 | PK |
| `flow_id` | String | 执行 Flow | FK -> `flows.id`；索引 |
| `flow_version_id` | String | 执行版本 | FK -> `flow_versions.id`；索引 |
| `owner_id` | String | 执行所有者 | FK -> `users.id`；索引 |
| `status` | String | 执行状态 | 索引 |
| `concurrency` | Int | 并发配置 | 默认 `1` |
| `trigger` | String? | 触发来源 | 可空 |
| `error_message` | String? | 错误信息 | 可空 |
| `error_code` | String? | 稳定错误码 | 可空 |
| `failure_stage` | String? | 失败阶段 | 可空 |
| `project_id` | String? | 项目 | 可空；索引 |
| `canvas_id` | String? | 画布标识 | 可空 |
| `user_input` | String? | 用户输入 | 可空 |
| `project_context` | String? | 项目上下文快照 | 可空 |
| `asset_snapshot` | String? | 资产快照 | 可空 |
| `retry_count` | Int | 重试次数 | 默认 `0` |
| `recovery_of_execution_id` | String? | 被恢复的执行 | 可空；索引 |
| `execution_family_id` | String | 执行族 | 联合索引 |
| `uses_project_assets` | Boolean | 是否使用项目资产 | 默认 `false` |
| `created_at` | String | 创建时间 | 非空 |
| `started_at` | String? | 开始时间 | 可空 |
| `finished_at` | String? | 完成时间 | 可空 |

相关迁移：

- `20260606000000_add_video_orchestrator_runs`
- `20260808060000_unified_video_delivery_graph`
- `20260820120000_workflow_execution_semantics_attempt_ledger`

### 5.12 workflow_execution_events

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 事件主键 | PK |
| `execution_id` | String | 所属执行 | FK -> `workflow_executions.id` |
| `seq` | Int | 执行内序号 | `(execution_id, seq)` 唯一 |
| `event_type` | String | 事件类型 | 非空 |
| `level` | String | 日志级别 | 默认 `info` |
| `node_id` | String? | 节点 | 可空；索引 |
| `message` | String? | 事件消息 | 可空 |
| `data` | String? | 事件数据 | 可空 |
| `created_at` | String | 创建时间 | 非空 |

### 5.13 workflow_node_runs

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | 节点运行主键 | PK |
| `execution_id` | String | 所属执行 | FK；索引 |
| `node_id` | String | Flow 节点 ID | `(execution_id, node_id)` 唯一 |
| `status` | String | 节点状态 | 索引 |
| `attempt` | Int | 当前尝试次数 | 默认 `1` |
| `error_message` | String? | 错误信息 | 可空 |
| `error_code` | String? | 错误码 | 可空 |
| `failure_stage` | String? | 失败阶段 | 可空 |
| `input_refs` | String? | 输入引用 | 可空 |
| `output_refs` | String? | 输出引用 | 可空 |
| `tool_calls` | String? | 工具调用记录 | 可空 |
| `retry_count` | Int | 重试次数 | 默认 `0` |
| `node_type` | String? | 节点类型 | 可空 |
| `tool_name` | String? | 工具名称 | 可空 |
| `model_key` | String? | 模型标识 | 可空 |
| `created_at` | String | 创建时间 | 非空 |
| `started_at` | String? | 开始时间 | 可空 |
| `finished_at` | String? | 完成时间 | 可空 |

### 5.14 workflow_node_attempts

| 字段 | 类型 | 说明 | 约束/索引 |
|---|---|---|---|
| `id` | String | attempt 主键 | PK |
| `execution_family_id` | String | 执行族 | 索引 |
| `execution_id` | String | 所属执行 | FK |
| `node_run_id` | String | 节点运行 | FK |
| `node_id` | String | 节点 ID | 索引 |
| `attempt` | Int | attempt 编号 | `(node_run_id, attempt)` 唯一 |
| `trigger` | String | 触发原因 | 非空 |
| `status` | String | attempt 状态 | 非空 |
| `semantics_snapshot` | String | 语义快照 | 非空 |
| `input_refs` | String? | 输入引用 | 可空 |
| `output_refs` | String? | 输出引用 | 可空 |
| `tool_calls` | String? | 工具调用 | 可空 |
| `provider_receipts` | String? | 外部供应商回执 | 可空 |
| `token_usage` | String? | token 用量 | 可空 |
| `credit_usage` | String? | 额度用量 | 可空 |
| `error_message` | String? | 错误信息 | 可空 |
| `error_code` | String? | 错误码 | 可空 |
| `failure_stage` | String? | 失败阶段 | 可空 |
| `node_type` | String? | 节点类型 | 可空 |
| `tool_name` | String? | 工具名称 | 可空 |
| `model_key` | String? | 模型标识 | 可空 |
| `created_at` | String | 创建时间 | 非空 |
| `started_at` | String? | 开始时间 | 可空 |
| `finished_at` | String? | 完成时间 | 可空 |

### 5.15 video_runs

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | String | 视频编排 run 主键 |
| `owner_id` | String | 所有者 |
| `flow_id` | String? | Flow |
| `project_id` | String? | 项目 |
| `chapter_id` | String? | 章节 |
| `recipe_id` | String? | 配方 |
| `state` | String | 生产状态，默认 `scheduled` |
| `story_plan` | String? | 故事计划 |
| `film_bible` | String? | 全片圣经 JSON |
| `adaptation_strategy` | String? | 改编策略 JSON |
| `beat_sheet` | String? | BeatSheet JSON |
| `authoring_state` | String? | 创作阶段状态 |
| `total_clips` | Int | 总片段数，默认 `0` |
| `clips_done` | Int | 已完成片段数，默认 `0` |
| `error_message` | String? | 错误 |
| `last_drive_at` | String? | 最近驱动时间 |
| `created_at` | String | 创建时间 |
| `updated_at` | String | 更新时间 |
| `completed_at` | String? | 完成时间 |

### 5.16 execution_traces / execution_trace_events

这两张表用于持久化 Agent/公开聊天执行轨迹：

- `execution_traces`：执行根记录、scope、状态、会话 key、父子 trace 关系和事件序号。
- `execution_trace_events`：追加式事件流，按 `(trace_id, seq)` 唯一，保存事件类型、阶段、工具调用、provider task、payload 和截断标志。

它们用于恢复和审计，不应替代 Project/Chapter/Flow 的授权关系。

### 5.17 agent_sessions / agent_session_messages

- `agent_sessions.id`：会话主键。
- `agent_sessions.user_id`：会话用户。
- `agent_sessions.session_key`：唯一会话 key。
- `agent_sessions.last_response_id`：最近响应 ID。
- `agent_sessions.last_sync_index`：最近同步序号。
- `agent_sessions.meta`、`history_snapshot`：JSON 会话元数据和历史快照。
- `agent_session_messages`：以 `(session_id, seq)` 为复合主键保存消息，删除 session 时级联删除。

## 6. 关系与一致性约束

逻辑关系：

```text
User
 ├── owns Project
 ├── owns Asset
 └── belongs to Team

Project
 ├── has Chapter
 ├── has Flow
 ├── has Asset
 ├── has Task/Result
 └── has WorkflowExecution

Chapter
 └── has canvas_flow and/or Flow

Flow
 ├── has FlowVersion
 ├── contains nodes and edges
 └── is executed by WorkflowExecution

WorkflowExecution
 ├── has WorkflowExecutionEvent
 ├── has WorkflowNodeRun
 └── has WorkflowNodeAttempt
```

服务层需要额外保证的跨表一致性：

```text
Chapter.project_id == Project.id
Flow.project_id == Project.id
Flow 所属 Chapter 的 project_id == Flow.project_id
Execution.flow_id 对应的 Flow.project_id == Execution.project_id
Task/Result 的用户或项目 scope 与 Execution/Chapter 一致
```

推荐重点索引：

```text
projects(owner_id)
chapters(owner_id, project_id, sort_order)
chapters(project_id, chapter_index) UNIQUE
flows(owner_id)
flows(project_id)
flow_versions(flow_id)
assets(owner_id)
assets(project_id)
workflow_executions(owner_id)
workflow_executions(project_id)
workflow_executions(flow_id)
workflow_executions(execution_family_id, created_at, id)
workflow_execution_events(execution_id, seq) UNIQUE
workflow_node_runs(execution_id, node_id) UNIQUE
workflow_node_attempts(node_run_id, attempt) UNIQUE
```

## 7. Web 持久化边界

关键文件：

- `apps/web/src/projects/projectFs.ts`
- `apps/web/src/projects/chapterCanvasFlow.ts`
- `apps/web/src/projects/projectChapterBootstrap.ts`
- `apps/web/src/canvas/persistence/saveCurrentCanvasSnapshot.ts`
- `apps/web/src/portal/projectDirectoryRepository.ts`
- `apps/web/src/portal/useProjectDirectory.ts`
- `apps/web/src/canvas/sync/canvasSnapshotCache.ts`
- `apps/web/src/ui/chat/chatSessionKey.ts`

Web 同时存在：

1. 服务端持久化：项目目录、章节、画布 Flow、任务和执行状态。
2. 浏览器本地状态：项目文件系统兼容副本、画布 snapshot cache、聊天会话 key 和 UI 状态。

本地缓存不是权限边界。建议画布缓存 key 至少包含 `userId + projectId + chapterId`，或在账号切换时完整清理相关缓存，避免本地副本串读。

## 8. 当前文档缺口

如需把本文档升级为正式公共 API 文档，还需要逐 route 补齐：

- HTTP method 和完整 URL。
- path/query/body 参数及必填性。
- 精确响应 JSON schema。
- 稳定错误码及触发条件。
- owner、team member、read-only、editor 的权限差异。
- revision/ETag 等并发控制协议。
- create execution/task 的幂等键规则。
- Task/Execution 完整状态机和合法状态转移。
- 删除、归档、级联删除和解除引用语义。
- SSE/WebSocket/事件订阅格式。
- API/schema 版本兼容策略。

## 9. 证据路径

后端：

- `apps/hono-api/prisma/schema.prisma`
- `apps/hono-api/prisma/migrations/20260519000000_team_project_sharing/migration.sql`
- `apps/hono-api/prisma/migrations/20260421000000_chapters_add_canvas_flow/migration.sql`
- `apps/hono-api/prisma/migrations/20260715120000_flow_canvas_revision/migration.sql`
- `apps/hono-api/prisma/migrations/20260606000000_add_video_orchestrator_runs/migration.sql`
- `apps/hono-api/prisma/migrations/20260808060000_unified_video_delivery_graph/migration.sql`
- `apps/hono-api/prisma/migrations/20260820120000_workflow_execution_semantics_attempt_ledger/migration.sql`
- `apps/hono-api/src/modules/project/project.repo.ts`
- `apps/hono-api/src/modules/chapter/chapter.repo.ts`
- `apps/hono-api/src/modules/flow/flow.repo.ts`
- `apps/hono-api/src/modules/asset/asset.repo.ts`
- `apps/hono-api/src/modules/task/task-result.repo.ts`
- `apps/hono-api/src/modules/task/task-status.repo.ts`
- `apps/hono-api/src/modules/execution/execution.project-context.ts`
- `apps/hono-api/src/modules/execution/execution.project-context-runtime.ts`

前端与 CLI：

- `apps/web/src/projects/ChapterCanvasPage.tsx`
- `apps/web/src/projects/ChapterCanvasFullPage.tsx`
- `apps/web/src/projects/chapterCanvasFlow.ts`
- `apps/web/src/projects/chapterCanvasGraphIdentity.ts`
- `apps/web/src/projects/projectFs.ts`
- `apps/web/src/portal/projectDirectoryRepository.ts`
- `apps/web/src/portal/useProjectDirectory.ts`
- `apps/agents-cli/src/bridge/contracts.ts`
- `apps/agents-cli/src/bridge/chat-lifecycle.ts`
- `apps/agents-cli/src/bridge/event-projector.ts`
- `apps/agents-cli/src/bridge/delivery-contract.ts`
- `apps/agents-cli/src/bridge/harness-runtime.ts`
