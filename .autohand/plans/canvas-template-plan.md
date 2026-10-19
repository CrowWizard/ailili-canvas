# 画布模板能力实施计划

状态：尚未实施。当前代码未接入 `CanvasTemplate`、`canvas_templates` 或模板 API／前端入口；本文保留为待实施计划，不将既有 `creative_workflows` 视为画布模板完成。

## 1. 目标

新增独立的画布模板能力，让用户可以：

```text
当前画布 -> 保存为模板
模板列表 -> 从模板创建新画布
```

模板用于保存可复用的画布结构和创作配置，不等同于当前的 `creative_workflows` 工作流模板。

```text
CanvasTemplate
  画布打开时的结构、节点、连线、提示词和生成配置

CreativeWorkflow
  一组创作步骤或执行配置
```

第一阶段只实现用户私有模板：

- 保存当前画布为模板；
- 查询当前用户模板；
- 修改模板名称、描述和封面元数据；
- 删除模板；
- 从模板创建新的画布项目；
- 模板默认不持有媒体对象引用。

实施前不改业务代码。

## 2. 实施边界

### 2.1 纳入

- 新增 `canvas_templates` 数据表和模型。
- 模板数据使用 JSON 保存，继续保留节点和连线 JSON 结构。
- 从 `CanvasProject` 提取并清洗模板数据。
- 删除项目身份、运行态任务、聊天记录和临时 UI 状态。
- 保存为模板、查询模板、更新模板、删除模板、从模板创建项目。
- 用户级权限隔离：模板只能被创建者读取和修改。
- 前端画布项目列表和画布操作入口接入模板能力。
- 从模板创建项目时重新生成项目、Flow 和节点 ID。
- 模板创建的节点默认处于可编辑、可重新生成状态。
- 更新 API、数据库文档、画布数据文档和待测试文档。

### 2.2 不纳入

- 不复用 `creative_workflows` 表保存画布模板。
- 不实现公开模板、系统模板、模板市场或团队共享。
- 不实现模板分类、搜索、点赞、收藏、使用次数统计。
- 不把 `flow_nodes`、`flow_edges` 拆成关系表。
- 不保存聊天会话、Agent 历史和 `pendingAgentRequest`。
- 不保存 `imageTaskId`、`videoTaskId`、`audioTaskId` 等运行态任务 ID。
- 不让模板默认持有原画布的 `server:<id>` 媒体引用。
- 不复制原项目的 `projectId`、`flowId`、节点 ID。
- 不实现模板版本历史；后续可单独增加 `canvas_template_versions`。
- 不改变当前画布项目、Flow revision 和任务状态机。

## 3. 当前实现映射

| 能力 | 当前位置 | 计划动作 |
| --- | --- | --- |
| 画布项目结构 | `web/src/app/(user)/canvas/stores/use-canvas-store.ts` | 增加模板提取和模板创建所需类型 |
| 画布保存 | `service/canvas_project.go` | 复用项目组合结构，不改变项目保存协议 |
| 画布 API | `web/src/services/api/canvas-tasks.ts` | 新增模板 API 客户端 |
| 画布路由 | `handler/canvas_project.go`、`router/router.go` | 新增模板 Handler 和路由 |
| 数据模型 | `model/` | 新增 `CanvasTemplate` |
| 数据访问 | `repository/` | 新增模板 CRUD 和用户范围查询 |
| 业务逻辑 | `service/` | 新增模板清洗、校验、创建项目逻辑 |
| 数据库初始化 | `repository/db.go` | 加入 `CanvasTemplate` AutoMigrate |
| 对象引用 | `service/storage_refs.go` | 第一阶段不扫描模板媒体引用；清洗后模板默认没有 `server:` 引用 |
| 前端画布列表 | `web/src/app/(user)/canvas/page.tsx` | 增加模板入口或模板弹层 |
| 画布编辑器 | `web/src/app/(user)/canvas/[id]/canvas-client-page.tsx` | 增加保存为模板入口 |
| 文档 | `docs/backend/backend-database.md` 等 | 补充表、数据边界和验收项 |

## 4. 模板数据模型

### 4.1 `canvas_templates`

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 模板主键 |
| `owner_user_id` | string | 创建用户，索引 |
| `name` | string | 模板名称，必填 |
| `description` | string | 模板描述，可空 |
| `cover_url` | string | 模板封面地址，可空 |
| `data` | text | 清洗后的模板 JSON |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

建议索引：

```text
INDEX(owner_user_id, updated_at)
```

第一阶段不需要全局唯一模板名称。相同用户可以创建多个同名模板。

### 4.2 Go 模型

建议新增：

```go
type CanvasTemplate struct {
    ID          string `json:"id" gorm:"primaryKey"`
    OwnerUserID string `json:"ownerUserId" gorm:"index"`
    Name        string `json:"name"`
    Description string `json:"description"`
    CoverURL    string `json:"coverUrl"`
    Data        string `json:"data" gorm:"type:text"`
    CreatedAt   string `json:"createdAt"`
    UpdatedAt   string `json:"updatedAt"`
}
```

模板读取、修改和删除必须始终带 `owner_user_id` 条件，不能只按模板 ID 查询。

## 5. 模板 JSON 边界

模板数据只保存可复用的画布结构：

```json
{
  "title": "产品广告模板",
  "nodes": [],
  "connections": [],
  "config": {},
  "backgroundMode": "lines",
  "showImageInfo": false
}
```

### 5.1 允许保存

节点公共字段：

```text
type
title
position
width
height
groupId
```

节点中可复用的创作字段：

```text
content
prompt
negativePrompt
generationMode
generationType
model
channelId
size
quality
count
seconds
vquality
mode
generateAudio
audioVoice
audioFormat
audioSpeed
audioInstructions
characterOrientation
watermark
cameraControl
shotType
multiShot
klingMultiPrompt
klingElementList
```

连线只保存：

```text
id
fromNodeId
toNodeId
```

### 5.2 必须移除

项目身份：

```text
project.id
flowId
flowRevision
createdAt
updatedAt
```

运行态状态：

```text
status = loading / success / error
errorDetails
progress
startedAt
imageTaskId
imageTaskResultId
audioTaskId
audioTaskResultId
videoTaskId
videoTaskVideoId
```

媒体对象引用：

```text
storageKey
```

第一阶段同时清理依赖媒体 URL 的结果字段：

```text
content 中的 blob: URL
content 中的 data:image/... URL
video/audio 的临时 URL
```

如果节点原本是媒体结果节点，保留其类型、标题、生成配置和提示词，但创建项目后应成为待生成或空内容节点。

会话与临时状态：

```text
chatSessions
activeChatId
pendingAgentRequest
autoTitlePending
viewport
sidePanel
agentPanel
```

`backgroundMode` 和 `showImageInfo` 可以作为模板级显示偏好保存；创建新画布时使用模板值，但 viewport 使用默认值，面板状态使用默认值。

### 5.3 模板清洗原则

清洗必须在 service 层完成，不能依赖前端先传干净数据。服务端应：

1. 解析请求 JSON。
2. 校验 `nodes` 和 `connections` 是数组。
3. 复制允许字段。
4. 删除禁止字段。
5. 清除媒体 URL、storage key 和任务状态。
6. 删除指向不存在节点的连线。
7. 去重节点 ID 和连线 ID 的检查只用于输入校验，不直接复用原 ID。
8. 限制模板大小，避免把大段 base64 或聊天历史写入模板。
9. 序列化清洗结果后保存。

模板数据不得因为用户伪造请求而重新包含 `server:<id>` 引用。服务端保存前应扫描清洗结果，发现媒体对象引用时直接清除或拒绝请求；第一阶段推荐清除并继续保存结构模板。

## 6. 模板 API

所有接口需要登录，继续使用 `{ code, data, msg }` 响应结构。

### 6.1 查询模板

```text
GET /api/v1/canvas/templates
```

返回：

```json
[
  {
    "id": "template-id",
    "name": "产品广告模板",
    "description": "",
    "coverUrl": "",
    "createdAt": "...",
    "updatedAt": "..."
  }
]
```

模板列表默认不返回完整 `data`，避免列表接口传输大量节点内容。

### 6.2 查询模板详情

```text
GET /api/v1/canvas/templates/:id
```

返回模板元数据和清洗后的 `data`。

### 6.3 创建模板

```text
POST /api/v1/canvas/templates
```

请求：

```json
{
  "name": "产品广告模板",
  "description": "产品视频创作起始结构",
  "coverUrl": "",
  "data": {
    "title": "产品广告",
    "nodes": [],
    "connections": [],
    "backgroundMode": "lines",
    "showImageInfo": false
  }
}
```

也可以支持从项目创建模板：

```json
{
  "sourceProjectId": "project-id",
  "name": "产品广告模板",
  "description": ""
}
```

两种输入只能选择一种。服务端从项目创建时必须按当前用户查询项目，不接受客户端提交其他用户项目的完整内容作为权限证明。

### 6.4 更新模板

```text
PUT /api/v1/canvas/templates/:id
```

第一阶段只允许修改：

```text
name
description
coverUrl
data
```

更新 `data` 时重新清洗，不直接覆盖原始 JSON。

### 6.5 删除模板

```text
DELETE /api/v1/canvas/templates/:id
```

第一阶段模板不持有对象存储引用，删除模板只删除数据库行。

### 6.6 从模板创建画布

```text
POST /api/v1/canvas/templates/:id/create-project
```

请求可包含：

```json
{
  "title": "我的产品广告"
}
```

服务端应：

1. 按当前用户读取模板。
2. 解析模板数据。
3. 生成新的项目 ID、Flow ID、节点 ID 和连线 ID。
4. 使用默认时间和默认 Flow revision。
5. 创建 `canvas_projects` 和 `flows`。
6. 不创建历史版本，除非后续产品明确要求。
7. 返回组合后的 `CanvasProject`，保持前端当前打开项目的格式。

项目和 Flow 必须在同一数据库事务中创建。

## 7. 模板 ID 重建

从模板创建项目时，不能保留原模板中的身份 ID。

### 7.1 节点 ID

为每个节点生成新的 ID，并建立映射：

```text
old-node-1 -> new-node-1
old-node-2 -> new-node-2
```

### 7.2 连线 ID

为每条连线生成新的 ID，并用节点映射重写：

```text
fromNodeId
 toNodeId
```

如果连线引用的节点不存在，创建项目时丢弃该连线。

### 7.3 节点内部引用

以下字段如果引用节点 ID，必须通过映射重写：

```text
groupId
batchRootId
batchChildIds
primaryImageId
firstFrameNodeId
lastFrameNodeId
mimoVoiceCloneAudioNodeId
klingImageNodeIds
klingMultiPrompt[].textNodeId
klingElementList[].nodeIds
```

如果引用的原节点没有被保留，删除该引用，不保留失效 ID。

## 8. 媒体和对象存储策略

第一阶段模板不建立 `storage_object_refs` 引用：

```text
canvas_template -> storage_objects
```

模板数据中不保存 `storageKey`，因此不会因为模板长期保存而阻止媒体清理。

模板创建项目后：

- 媒体节点保留节点类型和生成参数；
- 媒体结果字段为空或设置为 idle；
- 用户通过节点生成操作重新生成媒体；
- 新生成结果按普通项目路径写入对象存储和项目引用。

未来如果需要“带成品媒体的模板”，单独增加：

```text
storage_object_refs.ref_type = canvas_template
```

并定义模板删除、对象共享、模板复制和媒体失效策略，不在本计划内隐式实现。

## 9. 服务端实施阶段

### 阶段 A：模型和 Repository

1. 新增 `model.CanvasTemplate`。
2. 在 `repository/db.go` 中加入 AutoMigrate。
3. 新增按用户查询模板列表、详情、创建、更新、删除方法。
4. 所有查询带 `owner_user_id`。
5. 创建和更新使用 service 生成的清洗数据，不让 repository 负责业务清洗。

### 阶段 B：模板 Service

1. 定义模板输入、输出和清洗后的内部结构。
2. 实现模板数据清洗。
3. 实现模板大小限制和 base64/media URL 清理。
4. 实现节点 ID、连线 ID 和节点内部引用重建。
5. 实现从当前项目提取模板。
6. 实现从模板创建项目的事务流程。
7. 确保创建项目时初始化 `flows.revision`，不创建 Flow 历史版本。

### 阶段 C：Handler 和 Router

1. 新增模板 Handler。
2. 新增上述模板路由。
3. JSON 参数错误返回 `400`。
4. 非当前用户模板按现有资源错误策略处理，不泄露模板是否存在。
5. 创建项目失败时不留下半成品项目或 Flow。

### 阶段 D：对象引用和删除

1. 确认清洗后的模板数据不含 `server:` 引用。
2. 不把模板纳入当前项目对象引用扫描。
3. 删除模板时不删除任何 `storage_objects`。
4. 模板创建的新项目按普通 `project` 引用路径处理。

## 10. 前端实施阶段

### 阶段 A：API 类型

在 `web/src/services/api/canvas-tasks.ts` 或独立模板 API 文件中增加：

```ts
listCanvasTemplates
getCanvasTemplate
createCanvasTemplate
updateCanvasTemplate
deleteCanvasTemplate
createProjectFromCanvasTemplate
```

列表类型只包含元数据，详情类型包含完整模板数据。

### 阶段 B：模板入口

第一阶段推荐在画布项目列表增加模板区域或模板弹层：

```text
我的画布
我的模板
```

模板列表提供：

- 新建画布；
- 从模板创建；
- 编辑名称和描述；
- 删除模板。

不新建大型公共组件；页面只有一个主要业务组件时，模板列表逻辑可直接放在当前页面或页面私有组件中。

### 阶段 C：保存为模板

在画布编辑器或项目操作菜单增加：

```text
保存为模板
```

交互：

1. 打开名称、描述和封面信息表单。
2. 展示将保存的节点和连线数量。
3. 提交当前项目数据。
4. 服务端清洗并返回模板元数据。
5. 成功后提示已保存，不修改当前画布项目。

模板保存不应触发 Flow revision 变化，也不应改变项目的 `updatedAt`。

### 阶段 D：从模板创建

模板卡片点击“使用模板”后：

1. 调用创建项目接口。
2. 服务端返回新的组合项目数据。
3. 前端写入当前用户的画布 store。
4. 导航到新项目。
5. 节点 ID、Flow ID 和项目 ID 都必须是新的。
6. 媒体节点不能显示为其他项目的已完成结果。

## 11. 权限和安全

- 所有模板读写接口使用当前登录用户，不接受客户端 `ownerUserId` 作为所有权来源。
- 从项目创建模板时，服务端重新按 `(user_id, project_id)` 查询项目。
- 模板详情和删除接口必须带用户条件。
- 模板 JSON 需要限制最大字节数。
- 服务端清除 `storageKey`、data URL、blob URL 和任务 ID，防止模板成为媒体访问或任务控制的旁路。
- 模板数据中禁止保存 API Key、用户凭据和私有渠道配置。
- 模板名称、描述和节点文本按现有输入长度限制处理，避免异常大 JSON 或日志膨胀。

## 12. 验收标准

### 数据与清洗

- 保存模板后只保留允许的节点、连线和生成配置。
- 模板不包含项目 ID、Flow ID、节点运行任务 ID、聊天记录和 viewport。
- 模板不包含 `server:<id>`、`blob:` 或 base64 媒体数据。
- 模板中的无效连线和失效节点引用被清除。
- 过大的模板请求被拒绝并返回明确错误。

### 权限

- 用户 A 不能查询、修改、删除或使用用户 B 的模板。
- 从项目创建模板时只能读取当前用户项目。
- 删除模板不会删除对象存储文件。

### 创建画布

- 从模板创建项目后，项目 ID、Flow ID、节点 ID 和连线 ID 全部重新生成。
- 连线正确指向新节点。
- Group、批量节点、首尾帧、Kling 元素和其他节点引用正确重写。
- 新项目使用默认 `flowRevision`，不覆盖原模板或其他项目。
- 新项目和 Flow 创建具有事务性，失败时不留下孤立记录。
- 媒体节点不显示模板来源项目的旧成品，用户可以重新生成。

### 现有功能

- 现有画布保存、Flow revision 和版本恢复不受影响。
- 现有 `creative_workflows` API 和页面不受影响。
- 现有对象引用重建不将模板误计入项目用量。
- 未登录不能读写画布或模板，前端登录门禁和服务端独立鉴权保持一致。

### 文档

- `docs/backend/backend-database.md` 补充 `canvas_templates`。
- 画布数据结构文档说明模板与项目、Flow 的边界。
- `docs/progress/pending-test.md` 记录模板人工验收项。
- 实施完成后将本计划移动到 `.autohand/plans/finished/`。

## 13. 后续扩展

不在第一阶段实现，但后续可以单独规划：

- 系统模板和公开模板；
- 团队共享模板；
- 模板分类、搜索、收藏和使用统计；
- 模板版本历史；
- 模板与 `CreativeWorkflow` 关联；
- 模板媒体对象引用和带成品媒体的模板；
- 模板导入导出文件格式。
