# 画布节点、连线关系型化改造计划

## 目标

把当前 `Flow.data` 和 `canvas_projects.workspace_data` 中的节点、连线、任务运行状态拆开：

- 节点独立成行。
- 连线独立成行。
- 任务状态由服务端任务表维护。
- 生成结果由服务端写入节点输出记录。
- `workspace` 只保存界面状态和节点布局，不再保存任务事实。
- 前端轮询只读，不再把服务端已经知道的任务状态写回 workspace。

本计划已进入增量实施，尚未完成业务切换或验收。已增加八张关系表、显式回填工具、关系读写／历史接口、音频受理执行基础、引用事务、独立任务快照序号及前端增量／只读刷新分支。未执行线上回填、部署或旧表清理。

当前边界：`graph_version=0` 保留既有模式，`1` 仅由关系创建／显式回填设置。内容、视图、元数据与 `runtime_revision` 分域合并；节点布局属于内容历史，workspace 只保存项目界面状态。音频及图片页面已接通关系提交／只读查询基础，旧视频主入口增加派发前隔离，节点内容历史面板读取关系版本，创建 API 支持初始视图原子化。统一视频、Agent、图片操作、作品克隆、创建／复制／导入及完整历史恢复 UI 仍有缺口，不可视为可上线的完整切换。具体实施与验证边界见 [TODO](todo.md) 和 [待测试](pending-test.md)。

本轮补充：撤销快照剔除生成结果与任务指针，布局撤销走内容接口；实际图片尺寸只作输出投影，不改变节点布局。历史详情限制每批 4 个并发并校验会话，但仍需分页／按节点读取以约束总量。恢复重新校验语义文件引用并在同事务补引用，失败回滚；删除节点的撤销恢复及完整浏览器验证仍未完成。

复制／导入增量：关系草稿另存及导入重建节点／连线 ID，清除任务、会话及待执行意图，保留已确认媒体作为副本内容；创建一次提交内容、初始视图和严格校验的封面元数据。压缩包不导出权威 graph 行或任务指针，配置与连线 `configJson` 内已知媒体字段参与收集及上传后重映射，缺失媒体／错误 JSON 在上传前拒绝。画布内关系节点复制等待内容事务成功后才选择新节点。嵌套 director 引用、压缩包总量限制、跨接口上传清理与完整浏览器验收仍未完成，不自动将普通新建改为关系模式。

视频隔离增量：关系 video 尝试限定 video 节点；旧视频公共保存入口的新建路径在项目锁内校验当前账号、未删除及旧存储模式，覆盖 Agent 视频直接创建旧任务的路径。已有任务禁止改换用户／来源／项目，项目删除或切换后仍允许原任务保存真实终态。视频前端与持久化恢复、Agent 关系读写及完整生命周期仍未完成。

视频服务端增量：新增关系视频受理接口，保存不可变请求／输入引用后认领一次派发并绑定账单；后台 GET 查询，先记供应商事实再结算，实际 MP4／WebM 文件校验并保存后提交输出。查询／文件／账单结果不确定时保留原任务，不重新收费生成。前端视频尚未切换，执行仍受进程内 15 分钟期限约束，无重启恢复或自动对账；此项不表示统一视频全链路已完成。

---

## 一、目标表结构

### 1. `canvas_projects`：项目根表

保留项目级信息：

```text
id
user_id
title
content_revision
view_revision
created_at
updated_at
deleted_at
```

调整：

- 删除或停止使用 `workspace_data`。
- `metadata_data` 中需要查询、校验或并发控制的字段迁移到明确列或独立表。
- `content_revision` 用于节点和连线内容的乐观锁。
- `view_revision` 用于项目级界面状态的版本控制。

项目只表示“这个画布是谁的、当前版本是多少”，不再承载整份节点 JSON。

### 2. `canvas_nodes`：节点表

每个画布节点一行：

```text
id
project_id
node_type
title
content_json
position_x
position_y
width
height
layout_json
current_attempt_id
revision
created_at
updated_at
deleted_at
```

字段职责：

- `content_json`：提示词、模型配置、节点业务参数等语义内容。
- `position_x`、`position_y`、`width`、`height`：节点布局。
- `layout_json`：字号、自由缩放、多图展开、序列展开等低频布局选项。
- `current_attempt_id`：当前节点正在使用的生成尝试指针，不保存任务状态副本。
- 不保存 `status`、`progress`、`generationDurationMs`、`errorDetails` 等运行事实。

建议索引：

```text
(project_id, deleted_at, updated_at)
(project_id, id)
```

节点删除采用软删除。旧任务完成后不能通过旧节点 ID 自动复活节点。

### 3. `canvas_edges`：连线表

每条连线一行：

```text
id
project_id
from_node_id
to_node_id
edge_type
config_json
created_at
updated_at
deleted_at
```

约束：

- `from_node_id` 和 `to_node_id` 必须属于同一个项目。
- 禁止连接已删除节点。
- 根据业务决定是否允许相同起点、终点和类型重复。
- 连线增删只修改对应行，不再提交完整 `connections` 数组。

建议索引：

```text
(project_id, deleted_at)
(project_id, from_node_id)
(project_id, to_node_id)
```

### 4. `canvas_project_views`：项目界面状态表

把真正属于 workspace 的项目级界面状态单独保存：

```text
project_id
viewport_json
side_panel_json
agent_panel_json
background_mode
show_image_info
active_chat_id
assistant_draft
pending_agent_request
revision
updated_at
```

这张表只保存：

- 视口。
- 面板开关和尺寸。
- 背景和显示偏好。
- 助手草稿及待处理界面上下文。

不保存：

- 任务状态。
- 任务进度。
- 任务错误。
- 生成耗时。
- 任务 ID 的运行快照。

如果后续需要支持同一项目多设备独立视图，可以再增加 `user_id` 或 `client_id`，当前项目归属单一用户时先保持一对一。

### 5. `canvas_generation_attempts`：统一生成尝试表

当前图片、音频、视频任务都有相同的核心概念，因此为画布生成建立统一的任务主表：

```text
id
user_id
project_id
node_id
kind
provider_task_id
provider_status
status
progress
request_json
provider_response_json
error_code
error_message
billing_id
created_at
started_at
completed_at
updated_at
superseded_by_id
cancel_requested_at
```

字段职责：

- 一次点击生成对应一条 attempt。
- 重试必须创建新的 attempt，不覆盖旧 attempt。
- `status` 是服务端对外的统一状态。
- `provider_status` 保存上游原始状态。
- `request_json` 保存本次请求快照，避免从当前节点内容反推历史请求。
- `progress` 只由服务端真实任务状态更新。
- `current_attempt_id` 只作为节点指针，实际状态从这张表读取。
- `superseded_by_id` 表示旧尝试被新尝试替代。

建议唯一和查询索引：

```text
(project_id, node_id, created_at)
(user_id, status, created_at)
(provider_task_id, kind)
(project_id, node_id, current-active-status)
```

现有 `canvas_image_tasks`、`canvas_audio_tasks` 和画布来源的 `video_tasks` 逐步迁移到这张表。非画布工作台任务可以暂时保留原表，不在第一阶段强行全部合并。

### 6. `canvas_generation_outputs`：生成输出表

不要再把音频主文件、字幕、下载文件、图片多结果、视频文件分别硬编码成任务表字段。每个输出文件一行：

```text
id
attempt_id
node_id
role
ordinal
storage_object_id
inline_value
mime_type
bytes
width
height
duration_ms
metadata_json
created_at
```

`role` 示例：

```text
primary
subtitle
download
thumbnail
preview
additional
```

设计原则：

- 文件优先通过 `storage_object_id` 关联 `storage_objects`。
- 只有确实需要保留的文本或本地结果才使用 `inline_value`。
- 一个任务可以有多个输出。
- 生成结果由服务端在任务完成事务中写入。
- 节点展示结果通过输出表关联，不再把大量 URL 和文件信息复制到多个 JSON 中。

### 7. `canvas_revisions`：画布内容版本表

替代当前只保存完整 Flow JSON 的版本方式：

```text
id
project_id
revision
change_type
created_by
created_at
```

### 8. `canvas_revision_nodes`：版本节点快照

```text
revision_id
node_id
node_type
title
content_json
position_x
position_y
width
height
layout_json
```

### 9. `canvas_revision_edges`：版本连线快照

```text
revision_id
edge_id
from_node_id
to_node_id
edge_type
config_json
```

版本快照只记录项目内容和布局，不记录：

- 运行中的进度。
- 当前任务耗时。
- 临时错误提示。
- 浏览器轮询状态。

恢复版本时，在事务中替换当前节点和连线，并重新生成 `content_revision`。任务表和生成历史不回滚。

### 10. `storage_objects` 与 `storage_object_refs`

这两张表继续保留：

- `storage_objects` 管理文件索引。
- `storage_object_refs` 管理文件引用关系。

需要调整的是引用来源：

```text
project
canvas_generation_output
canvas_generation_attempt
image_operation
asset
```

项目和生成输出不再依赖从多个 JSON 中扫描 `storageKey` 才能维护引用。

---

## 二、明确移除的重复数据

### 从 workspace 中移除

不再保存以下 `nodeRuntime` 字段：

```text
status
errorDetails
generationDurationMs
startedAt
generationStoppedAt
progress
imageTaskId
imageTaskPhase
imageTaskConfirmationStartedAt
imageTaskResultId
videoTaskId
videoTaskVideoId
audioTaskId
audioTaskResultId
sequenceStatus
composeStartedAt
```

其中：

- 任务 ID 改由 `canvas_generation_attempts` 关联。
- 状态、进度、错误和时间改由 attempt 提供。
- 生成耗时由 `started_at` 和 `completed_at` 计算。
- 前端运行中的计时器只做显示，不写数据库。
- “停止等待”改为服务端明确命令和 `cancel_requested_at`，不由前端伪造失败状态。

### 从节点内容中移除

节点的 `content_json` 不再保存：

- 任务当前状态。
- 当前进度。
- 任务错误。
- 轮询时间。
- 重复的音频、图片、视频文件 URL。

节点只保存业务内容和用户编辑内容。结果通过 `canvas_generation_outputs` 读取。

### 历史表的处理

`image_generation_logs` 和 `video_generation_logs` 不再作为任务状态的第二权威来源。

后续分两类处理：

- 任务列表、任务状态、结果查询：直接读取 `canvas_generation_attempts` 和 `canvas_generation_outputs`。
- 用户历史的隐藏、收藏、排序、展示快照：保留独立历史表，但只保存用户历史行为和必要展示引用，不复制整份任务 JSON。

`image_operations` 暂时保留，因为它表达的是图片编辑意图和本地操作，不完全等同于生成任务。它的 `task_id` 改为关联 `canvas_generation_attempts`，操作结果改为引用输出记录。

---

## 三、服务端写入流程

### 1. 创建节点和生成任务

在一个数据库事务中：

1. 锁定项目并读取最新 `content_revision`。
2. 校验用户、项目和节点归属。
3. 校验节点没有被删除。
4. 创建 `canvas_generation_attempts`。
5. 更新节点的 `current_attempt_id`。
6. 写入必要的初始状态。
7. 提交事务后再启动上游生成。

创建接口返回 attempt 和节点的服务端确认快照。

### 2. 任务开始和进度更新

服务端执行器更新 `canvas_generation_attempts`：

- 只有状态或真实进度发生变化时才更新。
- 不更新 `canvas_project_views`。
- 不要求浏览器在线。
- 不依赖前端轮询触发状态落库。

### 3. 任务成功

在一个短事务中：

1. 锁定 attempt 和目标节点。
2. 检查 attempt 仍是节点的 `current_attempt_id`。
3. 检查节点和项目仍存在。
4. 写入 `canvas_generation_outputs`。
5. 更新 attempt 为 `completed`。
6. 更新节点的生成结果引用或语义内容。
7. 更新存储对象引用。
8. 提交事务。

旧任务晚到时：

- 保留旧 attempt 和输出，作为历史记录。
- 不覆盖新 attempt。
- 不复活已删除节点。
- 不覆盖用户后来编辑的节点内容。

### 4. 任务失败

只更新 attempt 的：

```text
status
error_code
error_message
completed_at
updated_at
```

不修改项目视图，不要求前端回写 workspace。

### 5. 前端轮询

保留 GET 查询接口，但改为：

```text
GET task/attempt status
GET project nodes and edges
```

轮询成功后只合并服务端返回的数据到前端状态，不触发：

```text
POST /projects/:id/workspace
POST /projects
```

---

## 四、前端改造范围

### 1. Store 拆分状态

把当前项目 Store 拆为三类：

- `projectContent`：节点、连线、节点业务内容。
- `projectView`：视口、面板、显示偏好、助手草稿。
- `generationAttempts`：服务端返回的任务及输出快照。

### 2. 区分两类更新

用户编辑：

- 节点增删。
- 节点内容编辑。
- 连线增删。
- 拖拽和尺寸调整。

这些通过内容或布局接口提交服务端。

服务端任务更新：

- loading、processing、completed、failed。
- 进度、错误、开始和完成时间。
- 生成输出。

这些只接受服务端响应，不再通过通用 `setNodes` 触发保存。

### 3. 临时状态不落库

以下只保存在前端：

- 当前轮询中的显示状态。
- 实时生成耗时。
- 网络暂时失败提示。
- 尚未提交的按钮 loading。
- 尚未确认的本地交互状态。

刷新页面后，以服务端 attempt 和 output 为准恢复。

---

## 五、迁移顺序

### 阶段一：新增表和数据访问层

新增：

- `canvas_nodes`
- `canvas_edges`
- `canvas_project_views`
- `canvas_generation_attempts`
- `canvas_generation_outputs`
- `canvas_revisions`
- `canvas_revision_nodes`
- `canvas_revision_edges`

实现项目、节点、连线、任务和输出的事务操作与版本校验。此阶段不改变旧接口行为。

### 阶段二：数据回填

从现有数据回填：

- `flows.data.nodes` → `canvas_nodes`。
- `flows.data.connections` → `canvas_edges`。
- `workspace_data.nodeLayouts` → 节点布局字段。
- `workspace_data` 顶层界面字段 → `canvas_project_views`。
- 图片、音频、视频任务 → `canvas_generation_attempts`。
- 任务中的图片、音频、视频结果 → `canvas_generation_outputs`。
- `flow_versions` → 新版本表。

迁移时必须校验：

- 所有节点 ID 唯一。
- 所有连线端点存在。
- 所有任务的项目和节点关联有效。
- 所有存储对象引用可解析。
- 无法关联的任务进入明确的迁移错误报告，不能静默丢弃。

### 阶段三：服务端切换

优先改音频链路：

1. 创建音频 attempt。
2. 服务端保存任务状态。
3. 服务端保存音频输出。
4. 服务端更新节点结果。
5. 前端轮询只读。

然后接入图片和视频。视频必须补齐明确的 `project_id` 和 `node_id` 关联，不能继续只依赖 `source_id` 或上游任务 ID 猜节点。

### 阶段四：前端切换

- 项目详情改为读取节点表和连线表返回的数据。
- 编辑操作改为节点／连线级保存。
- 任务结果改为合并服务端快照。
- 删除前端对任务运行字段的 workspace 写入。
- 删除按轮询触发的 `generationDurationMs` 保存。

### 阶段五：版本与历史切换

- 恢复操作改为恢复节点和连线版本。
- 任务和生成输出不随内容恢复回滚。
- 历史页面改读 attempt 和 output。
- 确认新旧数据一致后，再停止写入 `flows` 和 `workspace_data`。

### 阶段六：清理旧结构

确认以下内容不再被业务读取后，再删除或归档：

- `flows.data` 中的节点和连线。
- `canvas_projects.workspace_data`。
- 画布专用的 `canvas_image_tasks`、`canvas_audio_tasks` 和旧视频任务投影。
- 历史 JSON 中重复保存的任务事实。

清理必须是独立变更，不能和首次切换放在同一个不可回滚的迁移里。

---

## 六、并发和一致性要求

所有服务端任务结果写入必须满足：

- attempt 属于当前用户、项目和节点。
- attempt 仍是节点的当前尝试。
- 节点没有被删除。
- 结果写入和任务完成状态在同一事务中提交。
- 重复完成通知幂等。
- 旧任务不能覆盖新任务。
- 用户修改节点内容时使用项目或节点版本校验。
- 删除节点后任务结果只保留在任务历史，不重建节点。

这套规则可以让生成任务和用户编辑并行发生，而不需要前端把完整画布快照重新提交一次。

---

## 七、验收标准

必须验证：

1. 点击音频生成后，轮询只产生 GET，不再因轮询产生 workspace POST。
2. 关闭浏览器后任务完成，重新打开项目能看到服务端保存的结果。
3. 一个节点重试两次，旧任务晚到不会覆盖新任务。
4. 任务完成时用户同时修改其他节点，双方修改都保留。
5. 删除节点后旧任务完成，不会复活节点。
6. 多个图片输出、音频字幕和下载文件都能正确关联。
7. 恢复旧版本时只恢复节点和连线，不回滚任务计费和生成历史。
8. 存储对象没有重复引用，也不会因删除一个业务入口而误删仍被使用的文件。
9. 服务端数据库写入失败时，接口不返回假成功，也不自动重新提交付费生成。
10. 前端刷新、换标签页和离线后重新打开，均以服务端任务和节点数据为准。

## 最终结论

这次不应只把 `workspace_data` 改成另一份更复杂的 JSON。正确方向是：

```text
项目：canvas_projects
节点：canvas_nodes
连线：canvas_edges
界面状态：canvas_project_views
生成尝试：canvas_generation_attempts
生成输出：canvas_generation_outputs
媒体文件：storage_objects + storage_object_refs
版本：canvas_revisions + revision_nodes + revision_edges
```

其中任务状态不再属于 workspace，生成结果不再依赖前端轮询后回写。建议先按这份计划确认表结构，再进入实现阶段。
