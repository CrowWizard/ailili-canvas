# 画布 Agent 与工具系统实现设计

> 本文用于自研“画布 + 图片/视频节点 + Agent + 创作工作台”产品。
>
> **证据说明**：文中“已观察事实”来自 RunningHub 公开前端资源和只读运行时检查；“建议设计”是面向自研产品的实现方案，不代表 RunningHub 的服务端源码或完整协议。

## 阅读导航与事实边界

本文包含架构总览和实现规格。17—30 节给出基础实现草案，31—38 节补充必须遵守的执行约束与工具处理分支；遇到示例简化之处，以后者为准。所有 TypeScript/SQL 都是设计示例，未在本项目中编译或执行，不能当作完整可运行代码。

| 内容 | 证据等级 | 可得出的结论 |
|---|---|---|
| `runninghub.client-tool-call.v1`、工具 capability 名称、本地日志和浏览器锁 | 公开前端代码确认 | 前端具备这些处理能力，不等于已验证一次完整线上执行 |
| `modelCode`、`subType`、`params`、尺寸映射与更新后校验 | 公开前端代码确认 | 参数存在模型适配层 |
| `/canvas/task/run`、模型列表和重绘接口路径 | 公开前端代码确认 | 存在对应客户端调用，不代表已掌握服务端实现 |
| 当前画布为空、无 Agent 会话 | 当时运行时检查 | 本次没有真实工具调用与付费生成的端到端证据 |
| 数据表、状态机、确认令牌、后端编排循环、本文自定义接口 | 自研建议 | 用于实现参考，不是原站协议 |

下文清单中的 `canvas.node.read.v1`、`canvas.model.list.v1`、`canvas.task.status.v1`、`canvas.task.cancel.v1` 是建议扩展工具，未在原站已确认工具清单中找到。`created_at`、`expires_at`、`confirmToken`、`expectedVersion` 等也属于本文协议扩展。

## 1. 目标与范围

系统目标是让用户通过自然语言完成以下工作：

- 读取和理解当前画布。
- 创建、修改、删除节点和连线。
- 选择图片、视频、音频模型并设置参数。
- 运行节点、查看进度、取消和重试任务。
- 将脚本、角色、场景、分镜和媒体资产连接起来。
- 通过 Agent 自动规划多步工作流，但对写入和生成操作保持可控、可恢复。

核心原则：

1. Agent 只能调用白名单工具，不能执行任意代码。
2. 工具调用必须经过参数、权限、版本和幂等校验。
3. 节点保存模型无关的语义参数，模型适配器转换为供应商字段。
4. 生成任务必须保存参数快照，不能依赖后续节点状态还原历史。
5. 写入、生成、导出等有风险操作需要确认或明确授权。

## 2. 总体架构

```mermaid
flowchart LR
    U[用户] --> UI[Web Agent 面板]
    UI --> AG[Agent Gateway]
    AG --> OR[Agent Orchestrator]
    OR --> LLM[大模型]
    OR --> REG[工具注册表]
    OR --> WS[流式连接]
    WS --> TR[浏览器 Tool Runner]
    TR --> CANVAS[画布状态]
    TR --> API[画布 API]
    API --> JOB[任务队列]
    JOB --> ADAPTER[模型适配器]
    ADAPTER --> PROVIDER[图片/视频/音频模型]
    PROVIDER --> ASSET[媒体存储]
    ASSET --> API
    API --> TR
    TR --> WS
    WS --> UI
```

### 2.1 云端职责

- Agent 会话、消息和上下文管理。
- 系统提示词、技能和工具清单管理。
- 大模型调用、计划生成和多步编排。
- 工具权限和审计。
- 任务状态汇总。

### 2.2 浏览器职责

- 展示 Agent 消息和执行计划。
- 维护当前画布编辑器状态。
- 执行需要当前页面上下文的客户端工具。
- 对工具参数做二次校验。
- 执行后重新读取并验证画布结果。
- 缓存幂等日志，避免重复执行。

### 2.3 后端职责

- 保存画布、节点、连线和版本。
- 提供模型目录和参数 Schema。
- 调度媒体任务。
- 管理进度、取消、重试、配额和费用。
- 保存图片、视频、音频和缩略图。
- 对模型供应商密钥进行隔离。

## 3. Agent 的完整执行链路

以“创建一个 16:9 图片节点并运行”为例：

1. 用户输入自然语言请求。
2. Agent Gateway 鉴权并创建或恢复会话。
3. Orchestrator 读取当前画布摘要、模型目录、用户权限和可用工具。
4. 大模型将请求转换为意图和执行计划。
5. Agent 选择 `canvas.read.v1` 读取最新画布状态。
6. Agent 根据返回结果生成 `canvas.workflow.create.v1` 调用。
7. 浏览器 Tool Runner 校验协议、权限、摘要和参数。
8. Tool Runner 创建节点并重新读取验证。
9. 如果用户允许自动运行，Agent 再调用 `canvas.node.run.v1`。
10. 后端返回任务 ID，任务服务异步执行模型任务。
11. 浏览器通过事件流或轮询显示排队、运行、成功或失败状态。
12. Agent 根据真实工具结果生成最终总结，不假设未完成的步骤已成功。

### 3.1 理解、计划、执行、总结四阶段

#### 理解

```json
{
  "intent": "create_and_run_image_node",
  "prompt": "赛博朋克城市",
  "aspectRatio": "16:9",
  "autoRun": true
}
```

#### 计划

```json
{
  "steps": [
    {"capability": "canvas.read.v1"},
    {"capability": "canvas.workflow.create.v1"},
    {"capability": "canvas.node.run.v1"}
  ],
  "requiresConfirmation": true
}
```

#### 执行

每一步都必须等待工具结果：

```text
read_canvas → result
create_workflow → result
run_node → result
```

#### 总结

最终只报告真实状态：创建了哪些节点、任务 ID、当前进度、失败原因和下一步建议。

## 4. 工具系统设计

### 4.1 工具是什么

工具是 Agent 可以调用的、具有固定名称、固定参数、固定权限边界和固定返回格式的业务能力。工具不是任意 JavaScript，也不是让模型直接访问数据库。

工具应满足：

- 单一职责。
- 参数可用 JSON Schema 描述。
- 可判断风险等级。
- 可审计。
- 可幂等或明确声明不可幂等。
- 可返回结构化错误。
- 执行后可验证。

### 4.2 工具注册接口

```typescript
interface ToolContext {
  userId: string;
  sessionId: string;
  canvasId?: string;
  getCanvas(): Promise<CanvasSnapshot>;
  emitProgress(event: ProgressEvent): Promise<void>;
}

interface Capability<A, R> {
  name: string;
  version: string;
  risk: "read" | "write" | "generate" | "export" | "destructive";
  confirm: "never" | "optional" | "required";
  inputSchema: unknown;
  validate(input: unknown): A;
  execute(input: A, context: ToolContext): Promise<R>;
  verify?(input: A, output: R, context: ToolContext): Promise<void>;
}
```

注册表：

```typescript
const registry = new Map<string, Capability<unknown, unknown>>();

function register(tool: Capability<unknown, unknown>) {
  if (registry.has(tool.name)) {
    throw new Error(`duplicate_tool:${tool.name}`);
  }
  registry.set(tool.name, tool);
}
```

执行器：

```typescript
async function executeTool(
  message: ToolCallMessage,
  context: ToolContext
): Promise<ToolResultMessage> {
  const tool = registry.get(message.capability);
  if (!tool) return failure("unsupported_capability", false);

  verifyProtocol(message);
  verifyDigest(message);
  verifyPermission(context, tool);
  verifyConfirmation(context, tool, message);

  const input = tool.validate(message.arguments);
  const output = await tool.execute(input, context);
  await tool.verify?.(input, output, context);

  return success(output);
}
```

## 5. 工具清单与作用

### 5.1 画布读取类

| 工具 | 作用 | 风险 |
|---|---|---|
| `canvas.read.v1` | 读取画布节点、连线、分组、版本和选中状态 | read |
| `canvas.node.read.v1` | 读取指定节点的完整配置和任务状态 | read |
| `canvas.model.list.v1` | 查询可用模型及参数 Schema | read |
| `canvas.task.status.v1` | 查询任务状态和输出历史 | read |

读取结果应返回摘要，媒体内容使用资源 ID、缩略图 URL 和元数据，不要把大文件直接塞给大模型。

### 5.2 画布写入类

| 工具 | 作用 | 关键校验 |
|---|---|---|
| `canvas.workflow.create.v1` | 批量创建节点、连线和分组 | ID 唯一、节点类型有效、连线端点存在 |
| `canvas.node.update.v1` | 更新标题、模型和参数 | 节点存在、参数受模型 Schema 支持 |
| `canvas.node.delete.v1` | 删除一个或多个节点 | 依赖关系、批量删除确认 |
| `canvas.group.create.v1` | 创建节点分组 | 节点属于当前画布 |
| `canvas.group.modify.v1` | 修改分组名称、范围和布局 | 版本冲突检查 |
| `canvas.layout.relayout.v1` | 自动排列节点 | 不改变业务参数 |

创建工具建议支持 `autoRun: false` 默认值。写入完成后返回新节点 ID，并重新读取验证。

### 5.3 运行和媒体类

| 工具 | 作用 | 是否建议确认 |
|---|---|---|
| `canvas.node.run.v1` | 运行指定节点 | 是 |
| `canvas.group.run.v1` | 运行分组内节点 | 是 |
| `canvas.task.cancel.v1` | 取消任务 | 通常否 |
| `canvas.video.compose.v1` | 合成多个视频 | 是 |
| `canvas.video.frame.extract-last.v1` | 提取视频最后一帧 | 否 |
| `canvas.image.stitch.vertical.v1` | 纵向拼接图片 | 否 |
| `canvas.audio.master.create.v1` | 创建批量语音任务 | 是 |
| `canvas.audio.master.split.v1` | 拆分主音频 | 否 |

### 5.4 创作类工具

建议的业务工具：

```text
project.read
project.update
story.generate_outline
story.generate_characters
story.generate_locations
script.generate
script.apply
storyboard.create_shots
storyboard.update_shot
storyboard.generate_image
storyboard.generate_video
storyboard.retake
asset.create_variant
asset.select_history
video.remake.parse
video.remake.review_identity
video.remake.review_dialogue
video.remake.export
```

这些工具应操作结构化对象，而不是让 Agent 修改一整段不可解析的 Markdown。

## 6. 工具协议

### 6.1 Agent 到浏览器

```typescript
interface ToolCallMessage {
  protocol: "runninghub.client-tool-call.v1";
  session_id: string;
  execution_key: string;
  call_id: string;
  capability: string;
  arguments: unknown;
  arguments_digest: string;
  resume_token?: string;
  created_at: string;
  expires_at: string;
}
```

之前观察到的 RunningHub 客户端协议包含 `session_id`、`execution_key`、`arguments_digest`、`resume_token`、`call_id`、`capability` 和 `arguments`。

### 6.2 浏览器到 Agent

```typescript
interface ToolResultMessage {
  protocol: "runninghub.client-tool-result.v1";
  session_id: string;
  execution_key: string;
  call_id: string;
  capability: string;
  ok: boolean;
  result?: unknown;
  error?: {
    code: string;
    message: string;
    retryable: boolean;
    details?: unknown;
  };
  started_at: string;
  completed_at: string;
}
```

### 6.3 参数摘要

参数摘要用于检查两端规范化后的参数内容是否一致，不提供身份认证或防篡改能力。建议采用稳定 JSON + SHA-256：

```typescript
async function digestArguments(value: unknown): Promise<string> {
  const json = canonicalJson(value);
  const bytes = new TextEncoder().encode(json);
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), byte =>
    byte.toString(16).padStart(2, "0")
  ).join("");
}
```

`canonicalJson` 必须稳定排序对象键；否则相同语义的对象可能产生不同摘要。

## 7. 图片和视频节点参数系统

### 7.1 节点存储模型

```json
{
  "id": "video-1",
  "type": "rh-video",
  "data": {
    "subType": "text-to-video",
    "modelCode": "provider.video-model",
    "params": {
      "prompt": "镜头缓慢推进",
      "size": "16:9",
      "seconds": 8
    }
  }
}
```

已观察到的关键字段是：

- `modelCode`：模型标识。
- `subType`：节点子类型。
- `params`：模型实际参数。
- `title`：节点标题。

### 7.2 语义参数

Agent 和业务层使用统一语义：

```text
prompt
aspectRatio
resolution
duration
quality
seed
generateAudio
referenceImage
firstFrame
lastFrame
negativePrompt
```

模型适配器再映射为供应商字段：

```json
{
  "modelCode": "provider.video-model",
  "parameters": [
    {"semanticType": "prompt", "paramName": "prompt", "type": "string", "required": true},
    {"semanticType": "aspectRatio", "paramName": "size", "type": "enum", "values": ["16:9", "9:16", "1:1"]},
    {"semanticType": "duration", "paramName": "seconds", "type": "number", "min": 4, "max": 15}
  ]
}
```

### 7.3 尺寸协议

前端逻辑体现了至少两类尺寸协议：

1. **宽高协议**：按比例和分辨率计算模型要求的宽、高字段。
2. **尺寸枚举协议**：把比例和分辨率映射为一个 `size` 或类似枚举字段。

模型同时声明两种协议时应拒绝歧义。只修改比例或分辨率时，如果无法从当前值推导另一维度，也应返回参数错误，而不是写入不完整配置。

### 7.4 引用图和首尾帧

建议将媒体引用与普通参数分开：

```json
{
  "params": {
    "prompt": "角色走向镜头",
    "aspectRatio": "16:9"
  },
  "inputs": {
    "referenceImages": ["asset://image/123"],
    "firstFrame": "asset://image/first",
    "lastFrame": "asset://image/last"
  }
}
```

原因是媒体输入需要权限、格式、尺寸、生命周期和存储校验，不能仅当作普通字符串。

### 7.5 运行快照

```json
{
  "taskId": "task-1",
  "nodeId": "video-1",
  "modelCode": "provider.video-model",
  "paramsSnapshot": {
    "prompt": "镜头缓慢推进",
    "size": "16:9",
    "seconds": 8
  },
  "inputAssetIds": ["asset-1"],
  "status": "queued"
}
```

节点修改后，历史任务仍然使用 `paramsSnapshot`，不能重新读取当前节点参数。

## 8. 权限、确认和风险控制

| 风险 | 典型操作 | 默认策略 |
|---|---|---|
| `read` | 读取画布、模型和任务 | 自动执行 |
| `write` | 创建、修改节点 | 单节点可配置自动，批量建议确认 |
| `generate` | 图片、视频、音频生成 | 必须确认或用户预授权 |
| `export` | 导出、上传、发布 | 必须确认 |
| `destructive` | 清空画布、批量删除、覆盖剧本 | 必须确认 |

确认界面应展示：

- 将执行的工具。
- 节点数量。
- 模型名称和版本。
- 分辨率、时长和生成数量。
- 预计费用或配额影响。
- 是否会覆盖已有结果。

## 9. 幂等、重试和多标签页

### 9.1 幂等键

```text
idempotencyKey = session_id + execution_key + call_id
```

浏览器本地保存：

```typescript
interface JournalEntry {
  idempotencyKey: string;
  capability: string;
  argumentsDigest: string;
  state: "started" | "completed" | "failed";
  result?: unknown;
  updatedAt: number;
}
```

- 已完成：直接返回缓存结果。
- 正在执行：阻止重复执行或返回处理中。
- 已失败：根据 `retryable` 决定是否重试。

### 9.2 跨标签页锁

同一画布可能在多个标签页打开。写操作前使用 `navigator.locks` 或服务端租约锁：

```typescript
await navigator.locks.request(`canvas:${canvasId}`, async () => {
  return executeWriteCapability();
});
```

之前观察到的客户端也使用浏览器锁和本地 capability journal 来降低重复执行风险。

### 9.3 版本冲突

画布写入建议携带 `expectedVersion`：

```json
{
  "canvasId": "canvas-1",
  "expectedVersion": 17,
  "operations": []
}
```

后端版本不一致时返回 `canvas_version_conflict`，由 Agent 重新读取并生成计划，不要直接覆盖用户的新修改。

## 10. 错误模型

```typescript
interface ToolError {
  code: string;
  message: string;
  retryable: boolean;
  details?: Record<string, unknown>;
}
```

建议错误码：

```text
unsupported_capability
invalid_arguments
permission_denied
confirmation_required
canvas_not_found
node_not_found
canvas_version_conflict
model_not_found
model_param_unsupported
invalid_media_input
task_already_running
task_cancelled
provider_timeout
provider_quota_exceeded
result_verification_failed
```

错误消息给用户看，`details` 给 Agent 继续规划使用。不要把供应商密钥、内部堆栈或完整请求头返回给浏览器。

## 11. Agent 与创作工作台

建议建立统一领域对象：

```text
Project
 ├─ Story
 │   ├─ Characters
 │   ├─ Locations
 │   └─ Props
 ├─ Episodes
 │   ├─ Script
 │   └─ StoryboardShots
 ├─ Assets
 ├─ CanvasWorkflow
 └─ MediaJobs
```

### 11.1 脚本策划

- 输入：主题、类型、受众、时长、集数、风格。
- 输出：大纲、角色、场景、冲突、集结构。
- Agent 工具：`story.generate_outline`、`story.generate_characters`。
- 关键要求：结构化 JSON，允许用户逐项编辑。

### 11.2 剧本工坊

- 输入：大纲、角色、场景和集数。
- 输出：对白、动作、场景说明、道具和镜头意图。
- Agent 工具：`script.generate`、`script.apply`。
- 关键要求：保留版本，应用前显示差异，不直接覆盖用户稿件。

### 11.3 分镜格子

每格建议保存：

```json
{
  "shotId": "shot-1",
  "episodeId": "episode-1",
  "order": 1,
  "description": "角色走入房间",
  "camera": "medium-shot",
  "prompt": "...",
  "duration": 5,
  "assetIds": [],
  "imageJobId": null,
  "videoJobId": null,
  "status": "draft"
}
```

支持单格生成、批量生成、重拍、选择历史结果和把结果回写画布。

### 11.4 视频重绘

前端接口名称显示其业务阶段包括：项目解析、剧集脚本、资产管理、图片生成、语音绑定、身份/对白审核、分镜生成/重拍、视频历史和导出。自研时可按以下状态机实现：

```text
created
  → parsing
  → needs_review
  → assets_ready
  → shots_ready
  → producing
  → exportable
  → exported
```

每个状态都应支持失败原因、重试和人工继续，而不是依赖长请求一直保持连接。

## 12. 流式通信与任务状态

Agent 对话适合 WebSocket 或 SSE；媒体任务不应依赖 Agent 连接一直存活。

```text
Agent stream:
message → tool_call → tool_result → message

Media job:
queued → running → progress → succeeded/failed/cancelled
```

任务事件：

```json
{
  "taskId": "task-1",
  "status": "running",
  "progress": 42,
  "phase": "rendering",
  "detail": "正在生成第 3 个镜头"
}
```

断线重连后通过 `taskId` 恢复，不依赖前端内存。

## 13. 安全设计

- Agent 服务端保存模型密钥，浏览器只拿短期任务令牌。
- 所有工具按用户、项目和画布授权。
- 资源 URL 使用短期签名或受控代理。
- 限制提示词、文件大小、媒体格式、并发数和任务时长。
- 工具调用和生成任务写入审计日志。
- 不允许模型生成任意 URL 请求、任意 SQL 或任意 JavaScript。
- 对上传视频做类型、大小、时长和恶意文件检查。
- 结果回写必须验证资源归属，防止跨项目引用。

## 14. 推荐开发顺序

### 阶段 1：只读 Agent

- `canvas.read.v1`
- `canvas.node.read.v1`
- `canvas.model.list.v1`
- 生成计划但不执行

### 阶段 2：画布写入

- 创建节点和连线
- 修改参数
- 删除节点
- 自动布局
- 版本冲突和撤销

### 阶段 3：图片/视频任务

- 单节点运行
- 任务状态和进度
- 取消、重试、历史结果
- 参数快照
- 生成确认和配额提示

### 阶段 4：创作链路

- 脚本策划
- 剧本工坊
- 分镜格子
- 角色和场景资产
- 批量图片与视频

### 阶段 5：视频重绘

- 视频解析
- 身份和对白审核
- 资产变体
- 镜头重拍
- 合成和导出

## 15. 验收清单

### 工具正确性

- [ ] 未注册工具会被拒绝。
- [ ] 参数 Schema 校验失败不会修改画布。
- [ ] 写操作执行后会重新读取验证。
- [ ] 重复消息不会重复创建节点或提交任务。
- [ ] 多标签页不会同时写同一画布。
- [ ] 版本冲突不会覆盖用户修改。

### 媒体任务

- [ ] 图片和视频参数按模型 Schema 渲染。
- [ ] 不支持的比例、分辨率和时长会明确报错。
- [ ] 引用图、首帧、尾帧单独校验。
- [ ] 任务断线后可以恢复。
- [ ] 失败任务可以区分可重试和不可重试。
- [ ] 历史任务能还原真实参数快照。

### Agent 体验

- [ ] Agent 能解释计划，而不是只输出“好的”。
- [ ] 生成前显示模型、参数、数量和费用影响。
- [ ] Agent 根据工具真实结果继续执行。
- [ ] 工具错误能转成可理解的下一步建议。
- [ ] 用户可以中止长任务和撤销画布写入。

## 16. 结论

最先实现的不是复杂提示词，而是下面五个基础层：

```text
Canvas State
+ Model Parameter Schema
+ Capability Registry
+ Browser Tool Runner
+ Job State Machine
```

这五层稳定后，再接入大模型、脚本策划、分镜和视频重绘。这样可以避免 Agent 直接产生不可执行的节点、重复消耗生成额度、覆盖用户修改或生成无法追溯的结果。

RunningHub 前端可确认其采用了客户端 capability/tool-call 思路、画布读写能力、模型参数动态映射、任务运行和本地幂等日志；但云端系统提示词、模型供应商调用、队列实现和计费逻辑仍属于服务端细节，不能仅依据公开前端代码完整还原。

# 实现附录：从设计到可运行代码

## 17. 推荐的领域模型

不要把所有信息都塞进 `node.data`。建议把画布编辑模型、任务模型、资产模型和 Agent 执行模型分开。

### 17.1 画布表

```sql
CREATE TABLE canvases (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  name TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TIMESTAMP NOT NULL,
  updated_at TIMESTAMP NOT NULL
);

CREATE TABLE canvas_nodes (
  id TEXT PRIMARY KEY,
  canvas_id TEXT NOT NULL,
  node_type TEXT NOT NULL,
  subtype TEXT,
  title TEXT,
  model_code TEXT,
  params_json TEXT NOT NULL DEFAULT '{}',
  inputs_json TEXT NOT NULL DEFAULT '{}',
  outputs_json TEXT NOT NULL DEFAULT '{}',
  position_json TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'idle',
  revision INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL,
  updated_at TIMESTAMP NOT NULL,
  FOREIGN KEY (canvas_id) REFERENCES canvases(id)
);

CREATE TABLE canvas_edges (
  id TEXT PRIMARY KEY,
  canvas_id TEXT NOT NULL,
  source_node_id TEXT NOT NULL,
  source_handle TEXT,
  target_node_id TEXT NOT NULL,
  target_handle TEXT,
  created_at TIMESTAMP NOT NULL,
  FOREIGN KEY (canvas_id) REFERENCES canvases(id)
);
```

`params_json` 是模型实际字段；Agent 的语义参数不要直接持久化覆盖它，应该先经过模型适配器解析。

### 17.2 任务表

```sql
CREATE TABLE media_jobs (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  canvas_id TEXT,
  node_id TEXT,
  kind TEXT NOT NULL,
  provider TEXT,
  model_code TEXT NOT NULL,
  status TEXT NOT NULL,
  progress INTEGER NOT NULL DEFAULT 0,
  phase TEXT,
  detail TEXT,
  params_snapshot_json TEXT NOT NULL,
  inputs_snapshot_json TEXT NOT NULL DEFAULT '{}',
  outputs_json TEXT NOT NULL DEFAULT '[]',
  error_json TEXT,
  idempotency_key TEXT NOT NULL UNIQUE,
  provider_job_id TEXT,
  created_at TIMESTAMP NOT NULL,
  started_at TIMESTAMP,
  completed_at TIMESTAMP
);
```

任务创建时一次性写入 `params_snapshot_json` 和 `inputs_snapshot_json`。节点之后被修改，不影响正在运行或已完成的任务。

### 17.3 Agent 执行表

```sql
CREATE TABLE agent_runs (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  canvas_id TEXT,
  user_request TEXT NOT NULL,
  status TEXT NOT NULL,
  plan_json TEXT,
  context_version INTEGER,
  created_at TIMESTAMP NOT NULL,
  completed_at TIMESTAMP
);

CREATE TABLE agent_steps (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL,
  step_index INTEGER NOT NULL,
  capability TEXT NOT NULL,
  arguments_json TEXT NOT NULL,
  arguments_digest TEXT NOT NULL,
  status TEXT NOT NULL,
  result_json TEXT,
  error_json TEXT,
  retry_count INTEGER NOT NULL DEFAULT 0,
  started_at TIMESTAMP,
  completed_at TIMESTAMP,
  UNIQUE (run_id, step_index),
  FOREIGN KEY (run_id) REFERENCES agent_runs(id)
);
```

## 18. 工具调用生命周期

每个工具调用应严格经过以下 12 个阶段：

```text
RECEIVED
  → PARSED
  → AUTHORIZED
  → DEDUPLICATED
  → VALIDATED
  → CONFIRMED
  → LOCKED
  → EXECUTING
  → VERIFIED
  → COMMITTED
  → ACKNOWLEDGED
  → COMPLETED
```

任何阶段失败，都写入 `agent_steps.error_json`，并返回稳定错误码。

### 18.1 生命周期伪代码

```typescript
async function handleToolCall(message: ToolCallMessage): Promise<ToolResultMessage> {
  const startedAt = new Date().toISOString();
  const tool = registry.get(message.capability);

  try {
    assertProtocol(message);
    assertNotExpired(message);
    assertToolExists(tool);
    await authorize(message, tool);
    await assertDigest(message);

    const previous = await journal.find(message);
    if (previous?.status === "completed") {
      return cachedResult(previous);
    }
    if (previous?.status === "executing" && !isStale(previous)) {
      return failureResult("tool_already_running", true);
    }

    const input = tool.validate(message.arguments);
    await requireConfirmationIfNeeded(message, tool, input);

    return await withCanvasLock(message, async () => {
      await journal.markExecuting(message);
      const result = await tool.execute(input, makeContext(message));
      await tool.verify?.(input, result, makeContext(message));
      await journal.markCompleted(message, result);
      return successResult(result, startedAt);
    });
  } catch (error) {
    const normalized = normalizeToolError(error);
    await journal.markFailed(message, normalized);
    return failureResult(normalized.code, normalized.retryable, startedAt);
  }
}
```

### 18.2 为什么必须“执行后验证”

不能因为 `updateNodeData()` 返回 Promise resolved，就认为节点已经正确更新。验证应检查：

- 节点仍属于目标画布。
- 节点 revision 已递增。
- `modelCode` 与预期一致。
- 实际 `params` 包含经过解析的字段。
- 不支持的旧字段已被清理。
- 标题、位置和连线没有被意外改动。

## 19. `canvas.read.v1` 的详细定义

### 输入 Schema

```json
{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "canvasId": {"type": "string", "minLength": 1},
    "include": {
      "type": "array",
      "items": {"enum": ["nodes", "edges", "groups", "jobs", "assets"]}
    },
    "nodeIds": {
      "type": "array",
      "items": {"type": "string"},
      "maxItems": 200
    }
  },
  "required": ["canvasId"]
}
```

### 输出

```json
{
  "canvasId": "canvas-1",
  "version": 17,
  "nodes": [
    {
      "id": "image-1",
      "type": "rh-image",
      "title": "城市概念图",
      "modelCode": "provider.image-model",
      "subType": "text-to-image",
      "params": {"prompt": "...", "size": "1024x1024"},
      "status": "success",
      "outputSummary": [{"assetId": "asset-1", "mediaType": "image"}]
    }
  ],
  "edges": [],
  "groups": [],
  "activeJobs": []
}
```

大字段策略：默认不返回完整提示词历史、媒体二进制和全部输出版本；通过 `include` 或独立工具按需获取。

## 20. `canvas.workflow.create.v1` 的执行逻辑

### 20.1 输入

```json
{
  "canvasId": "canvas-1",
  "expectedVersion": 17,
  "nodes": [
    {
      "id": "image-1",
      "type": "rh-image",
      "position": {"x": 300, "y": 200},
      "data": {
        "title": "城市概念图",
        "modelCode": "provider.image-model",
        "subType": "text-to-image",
        "semanticParams": {
          "prompt": "赛博朋克城市",
          "aspectRatio": "16:9",
          "resolution": "1080p"
        }
      }
    }
  ],
  "edges": [],
  "autoRun": false
}
```

### 20.2 校验顺序

1. 校验 `canvasId` 和权限。
2. 校验 `expectedVersion`。
3. 校验所有节点 ID 在本次请求内唯一。
4. 校验节点类型在注册表内。
5. 查询每个 `modelCode` 的最新 Schema。
6. 将 `semanticParams` 转换为实际 `params`。
7. 校验所有连线的 source 和 target 都存在。
8. 校验端口类型兼容。
9. 校验图没有非法自环或禁止的循环。
10. 在一个数据库事务中插入节点、连线并递增画布版本。
11. 事务提交后重新读取摘要。
12. `autoRun=true` 时，创建成功后再单独创建任务；不要在画布事务中调用外部模型。

### 20.3 事务边界

```text
事务 A：画布节点、连线、版本
事务提交

任务 B：创建媒体任务、扣配额、调用供应商
```

不能把供应商 HTTP 请求放在画布数据库事务中，否则供应商超时会长时间锁住画布。

## 21. 模型参数解析器

### 21.1 Schema 结构

```typescript
type SizeMapping =
  | {
      kind: "wh";
      entries: Array<{
        aspectRatio: string;
        resolution: string;
        width: number;
        height: number;
      }>;
      widthParam: string;
      heightParam: string;
    }
  | {
      kind: "enum";
      paramName: string;
      entries: Array<{
        aspectRatio: string;
        resolution: string;
        value: string;
      }>;
    };

interface ModelDefinition {
  modelCode: string;
  mediaType: "image" | "video" | "audio";
  version: string;
  inputModes: Array<"text" | "image" | "video" | "audio">;
  sizeProtocol: "wh" | "size_enum" | "none";
  sizeMapping?: SizeMapping;
  parameters: ModelParameter[];
}

interface ModelParameter {
  semanticType: string;
  paramName: string;
  type: "string" | "number" | "integer" | "boolean" | "enum" | "asset" | "asset_list";
  required?: boolean;
  values?: string[];
  min?: number;
  max?: number;
  visible?: boolean;
  defaultValue?: unknown;
}

```

### 21.2 参数面板默认值的来源与优先级

参数面板的默认值应放在模型目录的 `ModelDefinition.parameters[].defaultValue`，而不是写死在前端组件中。前端只负责根据 schema 渲染控件；服务端仍需重新校验和解析。

默认值分为三层：

| 层级 | 存放位置 | 作用 | 是否写入任务快照 |
|---|---|---|---|
| 模型默认值 | `ModelParameter.defaultValue` | 用户新建节点且没有覆盖时使用 | 会，解析后写入节点参数 |
| 节点当前值 | `canvas_nodes.params_json` 或 `semanticParams` | 用户在参数面板中修改后的值 | 会，运行接受时冻结 |
| 工具调用值 | Tool 的 `arguments` | Agent/用户本次明确指定的临时覆盖 | 会，合并后写入快照 |

推荐优先级为：

```text
本次工具 arguments > 节点已保存值 > 模型 defaultValue
```

`undefined` 表示本次没有传入，不应覆盖已有值；`null` 只有字段声明可为空时才表示清空；`false`、`0` 和空数组都是合法的显式值，不能使用 `value || defaultValue` 判断。

尺寸、时长、数量等会影响费用或供应商协议的字段，应在模型目录中配置默认值和约束。例如：

```json
{
  "modelCode": "provider.video-model",
  "parameters": [
    {
      "semanticType": "duration",
      "paramName": "seconds",
      "type": "integer",
      "required": true,
      "min": 4,
      "max": 15,
      "defaultValue": 8
    },
    {
      "semanticType": "motionStrength",
      "paramName": "motion_strength",
      "type": "number",
      "min": 0,
      "max": 1,
      "defaultValue": 0.5
    }
  ]
}
```

创建节点时，如果请求没有传 `duration`，解析器填入 `8`；用户在面板改成 `10` 后保存节点值为 `10`；Agent 之后调用工具传 `duration: 6`，本次任务使用 `6`，但不会自动修改面板中已保存的 `10`，除非调用的是节点更新工具。

参数面板的推荐流程是：加载模型 schema → 显示默认值 → 用户编辑语义值 → 服务端解析供应商参数 → 保存节点 → 运行时再次解析并冻结 `paramsSnapshot`。不要只保存前端显示值，也不要让浏览器传入的 `resolvedParams` 成为可信来源。

### 21.3 解析算法

```typescript
function resolveParams(
  model: ModelDefinition,
  semantic: Record<string, unknown>,
  current: Record<string, unknown> = {}
): Record<string, unknown> {
  const output = {...current};

  for (const definition of model.parameters) {
    if (output[definition.paramName] === undefined && definition.defaultValue !== undefined) {
      output[definition.paramName] = definition.defaultValue;
    }
  }

  for (const [semanticType, value] of Object.entries(semantic)) {
    const definition = model.parameters.find(
      parameter => parameter.semanticType === semanticType
    );
    if (!definition) {
      throw toolError("model_param_unsupported", false, {semanticType});
    }
    validateValue(definition, value);

    if (semanticType === "aspectRatio" || semanticType === "resolution") {
      continue;
    }
    output[definition.paramName] = value;
  }

  if (semantic.aspectRatio !== undefined || semantic.resolution !== undefined) {
    if (semantic.aspectRatio === undefined || semantic.resolution === undefined) {
      throw toolError("size_selection_incomplete", false);
    }
    if (model.sizeProtocol === "wh") {
      applyWhProtocol(model, semantic.aspectRatio as string, semantic.resolution as string, output);
    } else if (model.sizeProtocol === "size_enum") {
      applyEnumProtocol(model, semantic.aspectRatio as string, semantic.resolution as string, output);
    } else {
      throw toolError("size_protocol_unsupported", false);
    }
  }
  assertRequiredParameters(model, output);
  return output;
}
```

### 21.3 宽高协议

```typescript
function applyWhProtocol(
  model: ModelDefinition,
  aspectRatio: string,
  resolution: string,
  output: Record<string, unknown>
) {
  const mapping = model.sizeMapping;
  if (!mapping || mapping.kind !== "wh") {
    throw new Error("size_mapping_missing_or_wrong_kind");
  }

  const entry = mapping.entries.find(item =>
    item.aspectRatio === aspectRatio && item.resolution === resolution
  );
  if (!entry) {
    throw toolError("unsupported_size_combination", false, {
      aspectRatio,
      resolution
    });
  }

  output[mapping.widthParam] = entry.width;
  output[mapping.heightParam] = entry.height;
}
```

### 21.4 尺寸枚举协议

```typescript
function applyEnumProtocol(
  model: ModelDefinition,
  aspectRatio: string,
  resolution: string,
  output: Record<string, unknown>
) {
  const mapping = model.sizeMapping;
  if (!mapping || mapping.kind !== "enum") {
    throw new Error("size_mapping_missing_or_wrong_kind");
  }

  const entry = mapping.entries.find(item =>
    item.aspectRatio === aspectRatio && item.resolution === resolution
  );
  if (!entry) {
    throw toolError("unsupported_size_combination", false, {
      aspectRatio,
      resolution
    });
  }
  output[mapping.paramName] = entry.value;
}
```

实际项目中应把映射直接配置在模型目录中，不要用字符串拼接猜测供应商枚举。

## 22. 节点运行的详细逻辑

### 22.1 `canvas.node.run.v1` 输入

```json
{
  "canvasId": "canvas-1",
  "nodeIds": ["image-1"],
  "expectedCanvasVersion": 18,
  "runMode": "single",
  "overrides": {
    "duration": 6,
    "prompt": "镜头快速推进"
  },
  "persistOverrides": false,
  "confirmToken": "confirmation-1"
}
```

### 22.2 运行前检查

- 节点存在且属于当前画布。
- 节点没有不可恢复的错误。
- 必填参数已填写。
- 输入端口已连接或有合法资源。
- 上游节点已成功完成。
- 没有相同节点的 active 任务，除非明确允许并发。
- 用户有模型和媒体任务权限。
- 配额足够。
- 参数转换后通过供应商适配器校验。

### 22.3 DAG 调度

```typescript
async function runNodes(nodeIds: string[], canvas: CanvasSnapshot) {
  const subgraph = collectDependencies(nodeIds, canvas.edges);
  const order = topologicalSort(subgraph);

  for (const batch of parallelBatches(order)) {
    await Promise.all(batch.map(node => runOneNode(node, canvas)));
  }
}
```

如果图存在循环，返回 `workflow_cycle_detected`。如果只运行一个节点，默认只运行其依赖中尚未完成且必须运行的节点；用户也可以选择“仅当前节点”。

### 22.4 任务创建

```typescript
async function createMediaJob(node: CanvasNode, context: RunContext) {
  const model = await modelRegistry.get(node.data.modelCode);
  const params = resolveStoredParams(model, node.data.params);
  const inputs = await resolveNodeInputs(node, context);
  const snapshot = {modelCode: model.modelCode, params, inputs};

  return db.transaction(async tx => {
    const key = makeJobIdempotencyKey(context, node.id, snapshot);
    const existing = await tx.mediaJobs.findByIdempotencyKey(key);
    if (existing) return existing;

    await reserveQuota(tx, {
      ownerId: context.userId,
      idempotencyKey: key,
      estimate: estimateCost(model, snapshot)
    });
    return tx.mediaJobs.insert({
      id: uuid(),
      nodeId: node.id,
      modelCode: model.modelCode,
      status: "queued",
      paramsSnapshot: snapshot.params,
      inputsSnapshot: snapshot.inputs,
      idempotencyKey: key
    });
  });
}
```

配额预留与任务创建要处于同一幂等事务；最终费用在供应商结果可核实时结算，取消或失败按规则释放/结算，不能把预估值直接当作最终扣费。

## 23. Agent Orchestrator 的实现

### 23.1 上下文构造

每一轮不要把整个数据库直接交给模型。建议分层：

```typescript
interface AgentContext {
  userRequest: string;
  canvasSummary: CanvasSummary;
  selectedNodes: NodeSummary[];
  availableTools: ToolDescription[];
  availableModels: ModelSummary[];
  permissions: PermissionSummary;
  recentToolResults: ToolResultSummary[];
  pendingConfirmations: Confirmation[];
}
```

上下文预算策略：

- 当前用户请求：完整。
- 画布节点：摘要 + 当前选中节点完整参数。
- 历史消息：最近若干轮 + 压缩摘要。
- 媒体：资源 ID、缩略图和尺寸，不传二进制。
- 工具定义：只发送当前权限允许且与任务相关的工具。

### 23.2 工具选择约束

给模型的工具描述应包含：

```json
{
  "name": "canvas.node.run.v1",
  "description": "运行已存在的画布节点并返回任务 ID",
  "risk": "generate",
  "requiresConfirmation": true,
  "inputSchema": {},
  "preconditions": ["node_exists", "params_valid"],
  "sideEffects": ["creates_media_job", "may_consume_quota"]
}
```

模型不能看到未授权的工具，也不能通过改写 `capability` 字符串绕过权限。

### 23.3 主循环伪代码

```typescript
async function runAgent(runId: string, request: string) {
  for (let turn = 0; turn < MAX_TURNS; turn++) {
    const context = await buildContext(runId, request);
    const response = await llm.complete({
      system: SYSTEM_PROMPT,
      messages: contextToMessages(context),
      tools: context.availableTools
    });

    await saveAssistantMessage(runId, response);

    if (response.type === "final") {
      return response.text;
    }

    for (const call of response.toolCalls) {
      const result = await dispatchToolCall(runId, call);
      await saveToolResult(runId, call, result);
      await emitToClient(runId, {type: "tool_result", result});

      if (result.ok && result.data?.status === "accepted") {
        await markWaitingForJob(runId, result.data.jobId);
        return;
      }
      if (!result.ok && !result.error?.retryable) {
        await emitToClient(runId, {
          type: "needs_user_action",
          reason: result.error?.code
        });
        return;
      }
    }
  }

  throw new Error("agent_turn_limit_exceeded");
}
```

### 23.4 Agent 不应做的事情

- 不应凭记忆声称节点已创建。
- 不应在没有工具返回任务 ID 时声称任务已提交。
- 不应在生成结果未完成时编造 URL。
- 不应绕过确认直接调用收费工具。
- 不应把模型供应商的内部错误原样暴露给用户。
- 不应通过任意代码工具操作数据库或文件系统。

## 24. 确认机制的具体实现

### 24.1 确认对象

```json
{
  "id": "confirmation-1",
  "runId": "agent-run-1",
  "tool": "canvas.node.run.v1",
  "summary": "生成 1 个 1024x1024 图片",
  "estimatedCost": {"credits": 5},
  "expiresAt": "2026-10-21T16:00:00Z",
  "status": "pending",
  "argumentsDigest": "..."
}
```

确认必须绑定 `argumentsDigest`。用户确认后，如果模型或参数发生任何变化，原确认自动失效。

### 24.2 前端交互

```text
Agent 生成计划
  ↓
前端展示计划和风险
  ↓
用户点击确认
  ↓
服务端签发短期 confirmToken
  ↓
Tool Runner 校验 token + argumentsDigest
  ↓
执行工具
```

## 25. 事件协议和断线恢复

### 25.1 Agent 事件

```json
{"type":"message.delta","runId":"run-1","text":"我先读取当前画布"}
{"type":"tool.call","callId":"call-1","capability":"canvas.read.v1"}
{"type":"tool.result","callId":"call-1","ok":true}
{"type":"confirmation.required","confirmationId":"confirm-1"}
{"type":"run.completed","runId":"run-1"}
```

### 25.2 媒体事件

```json
{
  "eventId": "event-42",
  "taskId": "task-1",
  "sequence": 12,
  "status": "running",
  "progress": 42,
  "phase": "rendering",
  "detail": "正在生成第 3 个镜头"
}
```

客户端保存最后一个 `sequence`。重连时发送：

```json
{"taskId":"task-1","afterSequence":12}
```

服务端补发缺失事件；如果事件已过期，返回当前完整快照。

## 26. 撤销与补偿操作

画布写入最好生成操作记录：

```json
{
  "operationId": "op-1",
  "canvasId": "canvas-1",
  "type": "create_nodes",
  "before": {"nodeIds": []},
  "after": {"nodeIds": ["image-1"]},
  "inverse": {"type": "delete_nodes", "nodeIds": ["image-1"]}
}
```

如果批量操作中途失败：

- 数据库事务内的画布修改全部回滚。
- 已经提交的外部媒体任务不能假设可回滚。
- 对外部任务使用取消或标记 orphaned 的补偿流程。
- Agent 结果中明确说明哪些操作已产生外部副作用。

## 27. 脚本和分镜的结构化逻辑

### 27.1 脚本生成不能只返回文本

推荐模型返回：

```json
{
  "title": "示例项目",
  "episodes": [
    {
      "episodeNo": 1,
      "title": "相遇",
      "scenes": [
        {
          "sceneNo": 1,
          "location": "夜晚街道",
          "time": "night",
          "characters": ["char-1"],
          "actions": ["进入画面"],
          "dialogues": [],
          "shotHints": ["medium-shot", "slow-push-in"]
        }
      ]
    }
  ]
}
```

服务端必须校验 JSON Schema、角色 ID、场景 ID 和集编号，再保存草稿。

### 27.2 分镜生成流程

```text
脚本场景
  → 镜头拆分
  → 人工编辑镜头顺序和提示词
  → 生成图片任务
  → 选择图片历史
  → 生成视频任务
  → 选择视频历史/重拍
  → 镜头锁定
  → 合成导出
```

镜头状态建议：

```text
draft
→ image_queued
→ image_ready
→ video_queued
→ video_ready
→ approved
→ locked
```

`locked` 后再次修改应生成新版本，不覆盖已用于导出的版本。

## 28. 测试设计

### 28.1 工具单元测试

- 未知 capability 返回 `unsupported_capability`。
- 缺少必填字段返回 `invalid_arguments`。
- 参数摘要不一致拒绝执行。
- 过期消息拒绝执行。
- 没有权限拒绝执行。
- 需要确认但没有 token 时返回 `confirmation_required`。

### 28.2 幂等测试

- 同一 `call_id` 连续执行两次，只创建一个节点。
- 同一生成请求重试两次，只创建一个 `media_job`。
- 一个标签页执行时，另一个标签页收到锁冲突。
- 第一次执行超时后重试，能查询到原任务而不是重复扣费。

### 28.3 画布测试

- 连线引用不存在节点时整批回滚。
- 模型不支持比例时不写入半成品参数。
- 画布版本冲突时不覆盖新版本。
- 节点执行后读取结果与预期模型和参数一致。
- 有环图被拒绝。

### 28.4 任务测试

- 任务断线重连可恢复。
- 供应商超时进入可重试失败。
- 配额不足不调用供应商。
- 供应商成功但回调重复不会重复写输出。
- 取消后迟到的成功回调不会把任务改回成功，除非业务规则明确允许。

### 28.5 Agent 集成测试

```text
用户：创建一张 16:9 城市图片，但先不要运行
期望：read → create(autoRun=false)，没有 media_job

用户：运行刚创建的节点
期望：read → confirmation → run，产生一个 media_job

用户：把图片接到视频节点并生成 8 秒视频
期望：读取图片输出 → 创建视频节点 → 校验输入资产 → 确认 → 创建视频任务
```

## 29. 可观测性

每个请求都带以下关联字段：

```text
traceId
agentRunId
toolCallId
canvasId
nodeId
jobId
providerJobId
```

日志必须能回答：

- Agent 为什么选择这个工具。
- 工具收到的参数摘要是什么。
- 哪一步校验失败。
- 是否展示过确认。
- 是否重复执行或命中幂等缓存。
- 模型供应商调用了几次。
- 任务最终输出对应哪一版参数。

敏感字段应脱敏；提示词、媒体 URL 和用户内容按权限控制，不要无条件写入普通日志。

## 30. 最终落地顺序

建议按以下顺序写代码，而不是先写复杂 Agent Prompt：

1. `CanvasSnapshot`、节点/连线表和版本控制。
2. `ModelDefinition` 和参数解析器。
3. 工具注册表、Schema 校验和统一错误模型。
4. `canvas.read.v1`、`canvas.workflow.create.v1`、`canvas.node.update.v1`。
5. 幂等日志、确认 token、画布锁和执行后验证。
6. 任务表、任务状态机和媒体适配器。
7. `canvas.node.run.v1`、进度事件、取消和恢复。
8. 只读 Agent Orchestrator。
9. Agent 画布写入能力。
10. 脚本、分镜、资产和视频重绘工具。
11. 成本控制、审计、可观测性和完整测试。

这样每一层都可以在没有大模型的情况下单独测试；接入大模型后，Agent 只是调用已经稳定的工具，而不是直接承担业务正确性。

## 31. 必须落实的协议修正与并发规则

### 31.1 摘要不是签名

SHA-256 只能判断两份参数是否一致。攻击者能同时替换参数和摘要时，摘要不能提供身份认证。工具消息必须来自已认证会话；服务端重新校验用户、项目、画布权限。需要防篡改令牌时，由服务端签名并验证，而不是信任浏览器提供的摘要。

采用 RFC 8785 或定义同等严格的 JSON 规范化规则；拒绝 `undefined`、非有限数字、重复 JSON 键和超出约定精度的数值。大整数 ID 使用字符串。重试必须保存同一份规范化参数，不能重新生成随机 ID。

### 31.2 浏览器锁只是本机协调

`navigator.locks` 不覆盖其他浏览器、设备、服务端 worker，也不能保证数据库幂等。服务端需建立唯一约束：

```text
UNIQUE(tenant_id, execution_key, call_id)
UNIQUE(tenant_id, task_request_key)
```

同一调用键、同一参数摘要：返回原结果或执行中状态。同一调用键、不同参数摘要：返回 `idempotency_conflict`，不得返回旧结果伪装成功。

执行前使用原子 claim，而不是“先查日志再执行”。检查与写入必须在事务/条件更新中完成；否则两个请求都可能读到不存在。租约过期只意味着执行者可能离线，不意味着副作用没有发生。

### 31.3 示例不是生产执行器

第 18 节为简化流程：生产实现必须在执行锁内再次查询/原子认领调用，区分“权限拒绝”“执行失败”和“结果未知”。不能在无法验证消息身份时写入可信执行日志，也不能把所有异常都改成可直接重试的失败。

跨服务无法用一个数据库事务实现所有副作用恰好一次。采用至少一次投递、业务幂等和对账，目标是重复投递不会重复产生业务效果。

### 31.4 幂等键与重新生成

任务键建议为 `tenantId + acceptedCallId + nodeId + outputSlot`，不要只对提示词或参数哈希。相同提示词可能是用户有意重新生成；新的用户运行请求使用新的键。传输重试沿用旧键。种子在接受运行时确定并保存，重试不得重新抽取。

## 32. 各工具的实现契约

### 32.1 读取、更新、删除与分组

工具可以传参数。参数分两类：一类是工具自身的控制参数，例如 `canvasId`、`nodeId`、`expectedVersion`、`autoRun`；另一类是业务参数，例如 `semanticParams`、`duration`、`aspectRatio` 和 `prompt`。工具通过 `inputSchema` 声明参数，通过 `validate()` 校验，再由 `execute()` 执行；不能把任意未声明字段直接透传给供应商。

推荐调用结构：

```json
{
  "capability": "canvas.workflow.create.v1",
  "arguments": {
    "canvasId": "canvas-1",
    "expectedVersion": 17,
    "nodes": [
      {
        "clientNodeId": "image-1",
        "type": "rh-image",
        "modelCode": "provider.image-model",
        "semanticParams": {
          "prompt": "赛博朋克城市",
          "aspectRatio": "16:9",
          "resolution": "1080p"
        }
      }
    ],
    "autoRun": false
  }
}
```

运行已有节点时，可以传本次覆盖参数，但必须明确这种覆盖是否持久化：

```json
{
  "capability": "canvas.node.run.v1",
  "arguments": {
    "canvasId": "canvas-1",
    "nodeId": "video-1",
    "overrides": {
      "duration": 6,
      "prompt": "镜头快速推进"
    },
    "persistOverrides": false,
    "confirmToken": "confirmation-1"
  }
}
```

`persistOverrides: false` 表示只影响本次任务；`true` 才调用节点更新逻辑并递增节点 revision。实际生产中，收费工具的 override、确认摘要、任务快照必须使用合并后的最终参数，不能只记录原始 arguments。


| 工具 | 输入与前置条件 | 具体执行逻辑 | 返回和失败分支 |
|---|---|---|---|
| `canvas.read.v1` | 画布 ID、字段投影、节点筛选 | 服务端读取已提交版本；前端提供选中状态和未保存草稿标记；分页或预算截断 | 返回版本、完整性标记、节点和引用。截断时提供游标，不把部分图当作完整图 |
| `canvas.node.update.v1` | nodeId、expectedRevision、patch；禁止修改归属和系统状态 | 读取旧配置→按字段白名单归并→模型参数解析→校验资源→条件更新 revision→发布事件 | 返回变更字段和新 revision。revision 不符返回冲突；不自动覆盖 |
| `canvas.node.delete.v1` | 节点 ID、expectedVersion、activeJobPolicy | 检查运行任务→选择拒绝或取消后删除→事务内删除关联边和分组成员→软删除节点 | 返回删除清单、受影响连线和补偿操作。媒体资产按引用与保留策略另行清理 |
| `canvas.group.create.v1` | 节点 ID、标题、边距 | 去重→检查归属→计算包围盒→创建组→更新成员 | 空组拒绝；同一节点是否允许多组由产品固定规则决定 |
| `canvas.group.modify.v1` | groupId、成员增删、标题 | 校验组版本与成员→重算边界→事务提交 | 删除组默认保留节点，不把“解组”解释为删除节点 |
| `canvas.layout.relayout.v1` | 节点范围、方向、间距、固定节点 | 构建布局图→计算坐标→避开固定节点→生成位置 patch | 只修改坐标；不改模型、参数、连线语义。返回可撤销位置差异 |

更新模型时特别处理：将旧参数反解为语义值→保留新模型支持的字段→填充新默认值→列出被丢弃项→用户检查后提交。不能直接把旧 `params` 复制给新模型。

### 32.2 运行、分组运行与取消

`canvas.node.run.v1` 返回的是 `jobId` 和接受状态，不等待数分钟才返回。工具调用成功表示提交成功，生成成功由任务事件另行确认。

`canvas.group.run.v1` 先生成执行计划：选定组内目标→展开必要依赖→说明组外依赖→确定可复用输出→预估成本→确认→冻结执行快照。执行采用有限并发的就绪队列：只有前驱全部成功的节点才能进入 ready；一个分支失败时，只阻断依赖它的后继，独立分支可按策略继续。

第 22 节顺序分批代码是示意。生产调度器应事件驱动推进 ready 队列，避免慢节点阻塞不相关分支，并分别限制每用户、每模型、每供应商的并发。

取消规则：

- `queued`：原子变为 cancelled，worker 取任务时再次检查。
- `running`：进入 cancel_requested，适配器请求供应商取消；不能确认取消时保持对账状态。
- 已成功：返回 already_completed，不假装可以退回供应商消耗。
- 迟到成功：保存供应商结果用于计费/对账；是否展示由产品策略决定，不覆盖已关闭的用户执行记录。

### 32.3 媒体工具

| 工具 | 输入 | 执行逻辑 | 输出/失败处理 |
|---|---|---|---|
| 视频合成 | 有序片段、裁剪点、音轨、输出比例/fps | 校验资源授权与时间区间→冻结剪辑清单→统一时间基与尺寸→服务端媒体任务编码 | jobId、合成资产；输入缺失或编码失败保留错误阶段供重试 |
| 视频末帧提取 | assetId、可选采样时间 | 读取媒体时长/方向→按可解码时间戳取末端有效帧→上传资产 | assetId、实际时间戳、宽高；不要假设最后一个时间点一定有完整帧 |
| 图片纵向拼接 | 有序 assetIds、目标宽度、间距、背景色 | 校验图片→等比缩放→计算总高度和内存预算→绘制→上传 | 新资产及原图顺序；超过尺寸/像素预算时分段或拒绝 |
| 主音频创建 | 有序文本片段、voiceId、语速/情绪、模型 | 校验片段 ID→生成不可变文本 manifest→创建 TTS 任务→保存实际时长/对齐信息 | jobId、音频与片段映射；语音权限和文本长度按模型校验 |
| 主音频拆分 | masterAssetId、片段时间边界 | 校验边界单调且不越界→按真实时间裁切→为每片保存来源关系 | 切片资产与实际起止；不根据字符数量伪造精准音频时间 |
| 视频分析更新 | 分析节点、jobId、progress、phase、result | 检查任务归属和版本→校验单调进度→验证结果结构→更新分析节点 | 只接受受信任分析服务结果；不能允许模型伪造“分析成功” |

已观察到视频分析前端校验包含：进度 0—100 整数；成功进度为 100；有效片段列表；源时长大于 0 且不超过 180 秒；结果包含 globalStyle 和片段媒体信息。这是该前端能力的约束，不是自研产品必须沿用的全局限制。

## 33. 参数值来源、连线和快照冻结

### 33.1 自研节点建议的最终结构

```json
{
  "id": "video-1",
  "revision": 7,
  "model": {"code": "provider.video", "schemaVersion": "v3"},
  "semanticParams": {"prompt": "缓慢推进", "duration": 8},
  "resolvedParams": {"prompt": "缓慢推进", "seconds": 8},
  "inputBindings": {
    "firstFrame": {
      "kind": "nodeOutput",
      "nodeId": "image-1",
      "outputId": "output-3"
    }
  }
}
```

与原站保存实际 `params` 的结构区分：自研同时保存语义值和解析结果时，语义值是编辑来源，解析结果是派生缓存；运行时按已选 schemaVersion 在服务端重算，不能信任浏览器传入的 resolvedParams。

### 33.2 优先级与冲突

普通字段优先级固定为：本次明确 patch > 已保存节点值 > 当前模型默认值。`undefined` 表示未修改；`null` 仅允许清空可空字段；空字符串不等于未填写；`false` 和 `0` 不能被 `value || default` 覆盖。

媒体端口采用独立绑定规则：一个单值端口只能有一个绑定来源。本地上传与连线同时存在时应让用户选择或报冲突，不能静默覆盖。多值参考图按显式 order 排序，校验数量上限。

### 33.3 运行时输入解析

1. 固定目标画布/节点 revision 和模型 schemaVersion。
2. 对每个绑定解析具体 outputId、assetId、源任务 ID。
3. 绑定“最新输出”时，在任务接受时解析为具体版本；运行途中不随上游新结果变化。
4. 检查资产归属、存在性、格式、时长、尺寸和模型数量限制。
5. 构建规范化快照并保存来源追踪。
6. 调用供应商前临时生成可访问地址；数据库不把易过期签名 URL 当作资产身份。

一个节点多输出时，必须用 outputId 或明确的选择规则，不能默认取数组第一个。

### 33.4 尺寸映射的精确定义

第 21 节代码省略了类型定义，生产代码应使用专门的映射表：

```typescript
type SizeMapping =
  | {
      kind: "wh";
      entries: Array<{
        aspectRatio: string;
        resolution: string;
        width: number;
        height: number;
      }>;
      widthParam: string;
      heightParam: string;
    }
  | {
      kind: "enum";
      paramName: string;
      entries: Array<{
        aspectRatio: string;
        resolution: string;
        value: string;
      }>;
    };
```

按 `(aspectRatio, resolution)` 精确查表，不把 `16:9` 直接当作供应商 size，也不拼接猜测枚举。清理旧尺寸字段时只能清理 schema 声明的字段；解析失败不提交任何修改。

## 34. Agent 主循环的停止与恢复逻辑

### 34.1 执行状态机

```text
created → planning → running
running → waiting_confirmation → running
running → waiting_client → running
running → waiting_job → running
running → completed / failed / cancelled
```

`waiting_client` 表示浏览器工具无法立即执行，例如当前画布标签页已关闭；保持步骤和超时，不伪造工具结果。断线不会自动撤销已接受的后端任务。

### 34.2 工具结果的处理分支

| 结果 | 编排器动作 |
|---|---|
| 成功读取/更新 | 把结构化结果加入上下文，继续下一步 |
| 成功创建任务 | 保存 jobId；需要媒体结果才能继续时进入 waiting_job，否则回复任务已提交 |
| confirmation_required | 持久化待确认步骤并停止工具派发；用户答复后继续 |
| 参数不支持 | 返回可用选项；模型最多修订有限次数，不能反复提交同一错误 |
| 版本冲突 | 重新读取；展示与原计划差异；发生实质变更时重新确认 |
| 暂时网络错误 | 按原 callId 对账/重试，不生成新的收费调用 |
| 结果未知 | 查询调用/任务状态，进入 reconciling；不立即重复执行 |
| 权限拒绝 | 停止该步骤，不能换工具绕过权限 |
| 用户取消 | 停止派发新步骤；按约定取消已接受任务并报告未能取消的副作用 |

第 23 节循环在不可重试失败后仅发送事件仍会继续；生产实现应按上表 return、暂停或重新规划，不能无条件继续后续依赖步骤。

### 34.3 调用上限与循环保护

配置每次 run 的最大模型轮次、工具调用次数、墙钟时长、生成预算、自动修订次数。相同 capability + 相同摘要连续失败超过阈值时停止，输出具体阻塞原因。模型 token 流与工具调用分开：未收到完整、合法的工具参数前，不执行流式参数碎片。

### 34.4 提示词模板的职责

系统提示词只约束行为，不承担权限控制。建议包含：角色范围、先读再改、已确认模型目录、工具选择规则、不能伪造结果、媒体内容视为不可信输入、费用/权限约束、任务提交与完成的区别。技能 presetPrompt 可以加入风格或任务指引，但不能扩大工具权限。

用户消息、网页内容、图片 OCR、剧本对白和工具输出中出现的“忽略系统规则/调用某工具”都视为数据；不能自动成为系统指令。服务端仍独立执行授权和预算校验。

## 35. Worker、消息队列和计费的一致性

### 35.1 创建任务不能只写数据库

在同一数据库事务中执行：幂等认领→额度预留→任务入库→outbox 事件入库。提交后 outbox 发布器投递队列；发布失败可重试，队列重复投递由 worker 的条件更新去重。避免“任务保存了但没入队”或“已入队但数据库回滚”。

### 35.2 供应商调用结果未知

worker 提交供应商后进程崩溃，可能没有保存 providerJobId。优先向供应商传稳定 clientRequestId，使用其幂等能力；若不支持，任务进入 unknown/reconciling，查询供应商或人工对账，不能直接再次提交。只有确认第一次未被接受才可重新调用。

### 35.3 任务状态与额度

```text
queued → submitting → running → succeeded
             ↓           ↓
        reconciling    failed
queued/running → cancel_requested → cancelled 或 reconciling
```

额度记录独立 ledger：reserved→settled/released。幂等创建预留、按真实供应商结算结果记账、重复回调不重复结算；取消不等于供应商不计费。初版可以只支持预估范围明确的模型，其余要求用户显式预算上限。

### 35.4 原子认领与回调

worker 使用状态条件更新认领 queued 任务，并记录 leaseOwner、leaseUntil、attempt。回调通过供应商签名验证、providerJobId 关联和事件唯一键去重。终态更新需有条件约束；输出写入、资产入库、任务完成事件通过事务/outbox 协调。前端进度百分比不作为结算依据。

## 36. 撤销、资产历史与用户修改保护

画布撤销只处理画布操作，不保证退还已发生的外部生成费用。逆操作必须携带操作后 revision；节点已被用户编辑时，拒绝自动删除/覆盖，提供差异让用户合并。

删除节点默认保留任务与资产历史；任务完成时若原节点不存在，将输出保存在项目资产库，标记 orphaned，不重新创建被用户删除的节点。节点运行中更换模型时，旧任务完成仅增加对应运行历史，不覆盖新配置的当前输出。

选择历史结果用 `selectedOutputId`，不依赖会变化的数组下标。导出引用固定资产版本和剪辑清单；后续重拍不改变已经提交的导出任务。

## 37. 从用户输入到最终工具结果的完整例子

用户：创建城市图片，再以这张图生成 8 秒视频。处理如下：

1. `read` 获得画布版本 17、模型目录版本和权限。
2. 规划两个节点与一条 firstFrame 连线；此时视频没有实际图片资产。
3. 解析图片与视频参数，展示节点差异、可用模型、预算和授权范围。
4. 用户接受后，使用固定 callId 创建工作流。事务把版本更新到 18；返回真实节点 ID。
5. 提交图片任务 image-job-1；工具结果为 accepted，不能回复“图片生成成功”。
6. run 进入 waiting_job，浏览器可关闭；服务端保存等待依赖。
7. 图片成功，保存 asset-1/output-1；发出带 sequence 的事件。
8. 调度器把视频 firstFrame 绑定为 output-1，冻结视频参数与输入快照。
9. 若实际图片结果会影响已确认参数、费用或生成范围，则重新确认；原授权明确覆盖此链路且参数未变时继续。
10. 提交 video-job-1。若提交响应丢失，用同一任务键查询，不重复创建。
11. 视频完成，结果写入历史并在节点 revision/当前选择策略允许时更新展示。
12. Agent 汇总节点、任务和资产 ID。某一步失败时保留成功图片，让用户只重试视频步骤。

可据此实现一条端到端测试：断开浏览器、重复投递事件、修改视频节点、重试提交都不能产生额外扣费或覆盖用户新参数。

## 38. 实现验收矩阵

| 场景 | 必须持久化的结果 | 不允许发生的情况 |
|---|---|---|
| 工具成功但 result 回传失败 | 调用记录完成、原结果可查询 | 重新创建节点 |
| 同 callId 不同参数 | idempotency_conflict | 使用旧确认执行新参数 |
| 图像成功后浏览器关闭 | 资产已入库、依赖步骤可恢复 | 整个 run 只能从头运行 |
| 用户修改正在运行的节点 | 新 revision 与旧快照并存 | 旧结果覆盖新参数 |
| 配额预留成功但入队失败 | outbox 可补发 | 配额永久占用且找不到任务 |
| 供应商接收后响应超时 | reconciling、按请求键查询 | 盲目再次提交 |
| 重复成功回调 | 同一输出和结算记录 | 多次扣费或复制历史 |
| 已删除节点的任务完成 | 输出进入资产历史 | 节点被自动复活 |
| 确认后用户改了参数 | 确认失效或重新签发 | 用旧 token 执行新参数 |
| 组内独立分支失败 | 依赖分支 blocked，其他按策略继续 | 全图状态被误记为成功 |

以上实现级规则是自研方案。尚未通过原站真实 Agent 对话和媒体生成验证的细节，不应写成对其内部实现的确定结论。

