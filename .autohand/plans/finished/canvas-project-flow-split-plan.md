# 画布 Project / Flow 拆分与版本化计划

## 1. 目标

将当前 `canvas_projects.project_data` 中混合保存的项目、Flow、Agent 和 UI 状态拆分为清晰的数据职责：

```text
canvas_projects
  项目元数据、工作区 UI 状态、聊天会话

flows
  当前可编辑 Flow：nodes、connections、Flow 配置、revision

flow_versions
  Flow 的不可变历史快照
```

目标不是拆成节点表，而是先完成 Project 与 Flow 的职责分离，并建立可执行的 Flow revision 和历史快照基础。

计划完成后应满足：

- 项目 UI 状态变化不会写入 Flow 版本历史。
- 每个 Flow 有独立的数字 `revision`。
- 保存 Flow 使用 revision 乐观锁，过期写入返回明确冲突。
- Flow 可以创建不可变历史版本，并可读取、恢复和比较历史数据。
- 当前前端本地画布仍可渐进迁移，不要求一次重写全部 `CanvasProject` 状态。
- 现有对象存储引用、画布任务删除和用户数据隔离语义保持不变。

本计划作为审核和实施依据。实施前不改业务代码。

## 2. 实施边界

### 2.1 纳入

- 将 `canvas_projects.project_data` 拆为项目工作区数据和 Flow 数据。
- 新增 `flows` 表，保存当前 Flow JSON 和 revision。
- 新增 `flow_versions` 表，保存重要的不可变 Flow 快照。
- 为画布保存接口增加 revision 读写和冲突处理。
- 保留当前 JSON 图结构：`nodes` 和 `connections` 仍位于 Flow JSON 内。
- 保留当前用户级项目隔离：`user_id` 仍是权限边界。
- 保留当前项目软删除和对象引用清理逻辑。
- 增加 Flow 历史查询、恢复所需的服务层基础。
- 更新数据库说明、画布数据结构和进度文档。

### 2.2 不纳入

- 不新增 `flow_nodes`、`flow_edges` 节点/连线表。
- 不引入 Book、Chapter、Team、Project Sharing。
- 不实现多人协作、节点级锁或增量同步协议。
- 不把 `CanvasNodeMetadata` 拆成多个类型表。
- 不让每次 400ms 自动保存都生成 `flow_versions` 记录。
- 不改变图片、音频、视频任务表的职责。
- 不把 `workflow_executions`、`workflow_node_runs` 纳入本次改造。
- 不保留 `canvas_projects.project_data` 与 `flows.data` 两份长期事实源。
- 不为未上线数据设计复杂的旧结构兼容和回滚迁移。

## 3. 当前实现映射

| 能力 | 当前实现 | 计划动作 |
| --- | --- | --- |
| 画布项目存储 | `model/canvas_project.go` | 增加工作区数据字段，移除完整 Flow 作为长期事实源 |
| 画布保存 | `service/canvas_project.go`、`repository/canvas_project.go` | 拆解项目与 Flow，使用事务保存 |
| 画布路由 | `handler/canvas_project.go`、`router/router.go` | 扩展保存响应和 revision 冲突响应 |
| 前端项目状态 | `web/src/app/(user)/canvas/stores/use-canvas-store.ts` | 保留渐进兼容形态，增加 `flowRevision` 或独立 Flow 状态 |
| 前端 API | `web/src/services/api/canvas-tasks.ts` | 增加 Flow revision、历史和恢复 API 封装 |
| 数据库初始化 | `repository/db.go` | AutoMigrate 新模型 |
| 对象引用 | `service/canvas_project.go`、`service/storage_refs.go` | 改为从 Flow 数据和工作区数据合并扫描，不改变引用类型 |
| 数据库文档 | `docs/backend/backend-database.md` | 补充 `canvas_projects`、`flows`、`flow_versions` |
| 画布数据文档 | 当前画布数据结构文档 | 明确 workspace 与 Flow 的边界 |
| 待测试文档 | `docs/progress/pending-test.md` | 记录本次可测试变更 |

## 4. 目标数据模型

### 4.1 `canvas_projects`

项目级数据，不再作为完整 Flow 的事实源。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 用户 ID，与 `id` 组成复合主键 |
| `id` | string | 画布项目 ID |
| `title` | string | 项目标题 |
| `workspace_data` | text/jsonb | UI 状态、聊天会话、Agent 配置等 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 项目/工作区更新时间 |
| `deleted_at` | string | 软删除时间 |

`workspace_data` 允许保存：

```text
chatSessions
activeChatId
agentConfig
autoTitlePending
pendingAgentRequest
backgroundMode
showImageInfo
viewport
sidePanel
agentPanel
```

项目标题和时间建议提升为独立列，便于列表查询和排序；前端返回时仍可组合成当前使用的 `CanvasProject` 形状。

### 4.2 `flows`

一个项目当前对应一个 Flow，先不引入多个 Flow 的产品概念。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | Flow 主键 |
| `user_id` | string | 所属用户，权限过滤字段 |
| `project_id` | string | 所属画布项目 |
| `name` | string | Flow 名称，可默认使用项目标题 |
| `data` | text/jsonb | 仅保存 `nodes`、`connections` 和 Flow 配置 |
| `revision` | int | 当前 revision，初始值 `0` |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 最近 Flow 修改时间 |

Flow 数据示例：

```json
{
  "nodes": [],
  "connections": [],
  "config": {}
}
```

第一阶段约束：

```text
UNIQUE(user_id, project_id)
INDEX(user_id, project_id)
INDEX(project_id)
```

`project_id` 是否单独唯一取决于 GORM 对复合用户边界的处理方式；必须保证不同用户可以拥有相同的前端项目 ID，而不能只用全局 `project_id` 做唯一键。

### 4.3 `flow_versions`

不可变 Flow 历史快照。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 版本主键 |
| `flow_id` | string | 所属 Flow |
| `revision` | int | Flow revision |
| `data` | text/jsonb | 仅保存 Flow 数据 |
| `created_by` | string | 创建版本的用户 |
| `change_type` | string | `manual`、`publish`、`execution`、`checkpoint` 等 |
| `created_at` | string | 创建时间 |

约束和索引：

```text
UNIQUE(flow_id, revision)
INDEX(flow_id, created_at)
```

版本数据不得包含：

```text
viewport
sidePanel
agentPanel
chatSessions
activeChatId
```

## 5. Revision 与保存协议

### 5.1 请求结构

第一阶段可以继续接收当前完整项目 JSON，同时允许显式传入 Flow revision：

```json
{
  "data": {
    "id": "project-1",
    "title": "示例画布",
    "nodes": [],
    "connections": [],
    "viewport": { "x": 0, "y": 0, "k": 1 }
  },
  "flowRevision": 12,
  "createVersion": false,
  "changeType": "autosave"
}
```

长期请求结构调整为：

```json
{
  "project": {
    "id": "project-1",
    "title": "示例画布",
    "workspace": {}
  },
  "flow": {
    "nodes": [],
    "connections": [],
    "config": {}
  },
  "revision": 12,
  "createVersion": false,
  "changeType": "autosave"
}
```

### 5.2 保存规则

服务端必须在同一事务内：

1. 校验当前用户身份。
2. 查询 `(user_id, project_id)` 对应的项目和 Flow。
3. 判断客户端 revision 与数据库 revision。
4. 更新项目工作区数据。
5. 使用条件更新写入 Flow：`WHERE flow_id = ? AND revision = clientRevision`。
6. 将 revision 增加为 `clientRevision + 1`。
7. 按策略创建 `flow_versions`。
8. 更新对象存储引用。
9. 提交事务并返回最新项目、Flow 和 revision。

结果规则：

```text
clientRevision == currentRevision
  接受保存，返回 newRevision = currentRevision + 1

clientRevision < currentRevision
  返回 HTTP 409
  code = CANVAS_REVISION_CONFLICT
  currentRevision = currentRevision

clientRevision > currentRevision
  返回 HTTP 409 或 422
  不写入任何数据
```

不能用“先查询、再无条件更新”替代条件更新，否则两个并发请求可能同时通过检查。

### 5.3 第一次保存

对于不存在 Flow 的旧项目：

```text
创建 Flow
revision = 0 或 1，必须全局统一
```

推荐：初始 Flow 使用 `revision = 0`，第一次成功保存后返回 `revision = 1`。

对于项目创建时立即写入空 Flow，也必须保证项目和 Flow 在同一事务内创建。

## 6. Flow 版本快照策略

`flows.data` 保存每次被接受的最新状态；`flow_versions` 只保存重要版本。

默认创建版本的时机：

- 用户明确执行“保存版本”。
- Flow 发布。
- 启动一次需要可恢复的执行前。
- Agent 完成一次结构性修改。
- 定时 checkpoint，例如同一 Flow 一段时间内的首次变更。

自动保存默认不创建历史版本：

```text
autosave -> flows.data + revision
manual/publish/execution/checkpoint -> flows.data + revision + flow_versions
```

如果后续需要完整撤销历史，再增加：

- 全 revision 快照开关；
- 版本保留数量或时间策略；
- 版本清理任务；
- 版本恢复后的新 revision 规则。

恢复历史版本时不能直接覆盖现有 revision。正确流程是：

```text
读取旧版本 N
以当前 revision 为条件
将旧 data 写为新的当前 Flow
revision + 1
changeType = restore
可选写入新的 flow_versions 记录
```

这样不会破坏原始历史。

## 7. 服务端实施步骤

### 阶段 A：模型与数据库

1. 新增 `model.Flow`。
2. 新增 `model.FlowVersion`。
3. 调整 `model.CanvasProject`，增加项目标题和 `WorkspaceData`。
4. 在 `repository/db.go` 中加入新模型 AutoMigrate。
5. 确认复合主键、唯一索引和 PostgreSQL JSON/text 类型与现有 GORM 约定一致。
6. 定义统一 Flow 数据结构解析和序列化函数，至少校验 `nodes`、`connections` 是数组。

### 阶段 B：仓储与事务

1. 新增按用户和项目查询 Flow 的 repository 方法。
2. 新增创建 Flow、条件 revision 更新、读取版本列表和读取指定版本方法。
3. 新增创建版本快照方法。
4. 将项目保存、Flow 保存、版本写入和引用同步纳入同一数据库事务；无法纳入事务的对象存储物理删除仍延后执行。
5. 删除项目时级联软删除或物理删除关联 Flow 和版本，具体策略与当前项目软删除生命周期保持一致。
6. 禁止 repository 只按 `project_id` 查询用户数据，必须带 `user_id`。

### 阶段 C：Service / Handler / API

1. 将当前 raw project 解包为：
   - 项目元数据；
   - workspace 数据；
   - Flow 数据。
2. 首次读取时组合为前端暂时兼容的 `CanvasProject` 返回结构。
3. 保存时根据 revision 执行条件更新。
4. 增加冲突错误类型，包含：
   - 稳定错误码；
   - 当前 revision；
   - 必要时返回服务端最新 Flow。
5. 新增 Flow 历史接口，至少支持：
   - 查询版本列表；
   - 获取指定版本；
   - 从指定版本恢复为新 revision。
6. 保持现有 `/api/v1/canvas/projects` 路由可用，避免第一阶段同时变更前端路由体系。
7. 可以新增明确的 Flow 路由，但不能让同一保存请求分别更新两个事实源。

建议逻辑接口：

```text
GET  /api/v1/canvas/projects
POST /api/v1/canvas/projects
GET  /api/v1/canvas/projects/:id/flow/versions
GET  /api/v1/canvas/projects/:id/flow/versions/:revision
POST /api/v1/canvas/projects/:id/flow/restore
```

具体 URL 以现有路由风格和实现评审为准。

### 阶段 D：对象引用与删除

当前 `storage_object_refs` 的 `project` 引用来自完整项目 JSON。拆分后引用扫描必须同时扫描：

```text
canvas_projects.workspace_data
flows.data
```

版本历史默认不增加长期对象引用，除非版本需要独立保证媒体可恢复；否则删除当前节点引用后，旧版本可能持有已清理的 `storageKey`，恢复时必须做失效引用处理或将版本引用纳入设计。

本计划推荐第一阶段：

- 当前项目引用只由当前 workspace + 当前 Flow 计算；
- `flow_versions` 只保存结构快照；
- 恢复旧版本时校验媒体引用是否仍存在；
- 不因为历史版本阻止当前对象清理。

如果产品要求历史版本永久可恢复，再单独增加 `flow_version` 引用类型。

## 8. 前端实施步骤

### 阶段 A：兼容字段

在当前 `CanvasProject` 上增加：

```ts
flowRevision: number;
flowId?: string;
```

第一阶段仍可保留：

```ts
nodes
connections
```

这样本地 localForage 和现有画布组件不需要一次性改写。

### 阶段 B：API 响应接入

修改画布 API 类型，使保存和列表响应能够携带：

```ts
flowId
flowRevision
```

保存失败时识别：

```text
HTTP 409
code = CANVAS_REVISION_CONFLICT
```

前端必须停止继续覆盖服务端数据，并重新拉取或提示用户处理冲突；不能把冲突当成普通网络失败后静默重试。

### 阶段 C：本地状态拆分

将前端状态逐步调整为：

```ts
type CanvasProject = {
  id: string;
  title: string;
  flowId: string;
  flowRevision: number;
  workspace: CanvasWorkspaceState;
};

type CanvasWorkspaceState = {
  chatSessions: CanvasAssistantSession[];
  activeChatId: string | null;
  agentConfig: CanvasAgentConfig | null;
  autoTitlePending: boolean;
  pendingAgentRequest?: CanvasPendingAgentRequest;
  backgroundMode: CanvasBackgroundMode;
  showImageInfo: boolean;
  viewport: ViewportTransform;
  sidePanel: CanvasSidePanelState;
  agentPanel: CanvasSidePanelState;
};
```

Flow 数据单独维护：

```ts
type CanvasFlow = {
  nodes: CanvasNodeData[];
  connections: CanvasConnection[];
  config?: Record<string, unknown>;
  revision: number;
};
```

不要求本阶段把所有组件改成独立 Flow store；可先在当前画布 store 内完成字段分组，再逐步减少 props 和兼容代码。

### 阶段 D：历史版本 UI

第一阶段只提供恢复所需的 API 和基础入口，不要求完整版本管理器。至少验证：

- 能看到版本号和创建时间；
- 能读取指定版本；
- 能恢复指定版本；
- 恢复后生成新 revision，不覆盖历史记录。

## 9. 迁移策略

项目未上线，不设计复杂旧数据兼容。但迁移仍必须保证已有本地项目和服务端项目可被一次性转换。

### 服务端迁移

对每个未删除 `canvas_projects`：

1. 解析旧 `project_data`。
2. 提取 `id`、`title`、时间字段。
3. 提取 `nodes`、`connections` 和 Flow 配置到 `flows.data`。
4. 其余字段写入 `workspace_data`。
5. 创建对应 Flow，初始 revision 设为 `0`。
6. 可选创建一条初始 `flow_versions`，`change_type = migration`。
7. 校验项目、Flow 和用户边界。
8. 迁移完成后不再依赖 `project_data` 中的 Flow 字段。

### 本地数据迁移

前端 hydration 时识别旧结构：

```text
存在 nodes / connections 且不存在 flow 字段
    提取为 flow
    其余字段归入 workspace
    设置 flowRevision = 0
```

迁移后的本地数据只写新结构，避免每次启动重复转换。

### 删除旧字段

只有服务端读取、写入、对象引用扫描和前端 hydration 都切换完成后，才删除：

```text
canvas_projects.project_data
```

在过渡期间不得同时把 `project_data.nodes` 和 `flows.data.nodes` 当作可写事实源。

## 10. 验收标准

### 数据边界

- 项目列表可以只读取项目元数据和 workspace 摘要。
- Flow 数据只包含 nodes、connections 和 Flow 配置。
- Flow 版本不包含 viewport、sidePanel、chatSessions 等 UI 状态。
- 不存在两个可写的 Flow 数据事实源。

### 并发控制

- revision 相等时保存成功并递增。
- revision 过期时返回 HTTP 409 和 `CANVAS_REVISION_CONFLICT`。
- revision 超前时不会写入。
- 两个相同 revision 的并发保存只能有一个成功。

### 版本历史

- 自动保存不会无条件制造版本记录。
- 手动版本、发布或执行前可以创建不可变快照。
- 恢复旧版本会创建新的 revision。
- 恢复不会修改原历史版本。

### 现有功能

- 未登录本地画布行为不变。
- 登录用户画布同步仍按用户隔离。
- 项目删除仍能清理当前 Flow 引用的对象和相关任务。
- 图片、音频、视频任务状态不受影响。
- 现有画布节点生成、媒体恢复和 Agent 会话不丢失。

### 文档

- `docs/backend/backend-database.md` 与模型一致。
- 画布数据结构文档明确 workspace、Flow、FlowVersion 边界。
- `docs/progress/pending-test.md` 记录待用户确认的迁移、冲突和恢复场景。
- `docs/progress/todo.md` 不保留已完成的临时事项。

## 11. 风险与决策记录

### 风险：版本快照持有媒体引用

如果历史版本仍引用已删除的媒体，恢复时可能出现失效 `storageKey`。第一阶段不让历史版本阻止当前对象回收，恢复时必须校验引用并允许显示失效状态。

### 风险：前端旧结构与服务端新结构短期并存

过渡期只能由服务端负责拆包和组合，不能让前端、服务端分别维护两套不同的 Flow 写入逻辑。

### 风险：revision 与自动保存频率冲突

自动保存每次都递增 revision 是允许的，但不能每次都创建历史版本。前端遇到 409 后必须重新同步 revision，不能用旧 payload 重试覆盖。

### 决策：暂不拆节点表

当前没有节点级查询、局部加载或多人协作需求，节点 metadata 高度异构，继续保留 Flow JSON。未来出现节点级查询、协作或节点级执行账本时，再单独评估 `flow_nodes` / `flow_edges`。
