# 视频合成节点与画布连接规则

本文说明 TapCanvas 的 `videoCompose`（视频合成）节点从前端到后端的真实实现，以及画布中哪些节点允许连接、哪些连接会被禁止、哪些边可以建立但不会作为合成素材消费。

本文以当前仓库代码为准，重点区分两条成片路径：

1. **普通视频合成**：用户在浏览器中打开时间线编辑器，用 WebAV/WebCodecs 合成 MP4。
2. **服务端编排成片**：视频生产编排器在服务端拼接已生成 clip，写回持久化正式成片。

## 1. 节点协议

`videoCompose` 的 schema 定义在 `apps/web/src/canvas/nodes/taskNodeSchema.ts`：

```ts
videoCompose: {
  kind: 'videoCompose',
  category: 'video',
  label: '视频合成',
  features: ['videoCompose'],
  handles: {
    targets: [{ id: 'in-any', type: 'any' }],
    sources: [{ id: 'out-video', type: 'video' }],
  },
}
```

它的**核心类型**是 `video`，这会影响画布连接规则：

```text
videoCompose -> coreType: video
```

- 输入 handle：`in-any`
- 输出 handle：`out-video`
- 展示功能：`videoCompose`
- 实际消费的资产：上游视频、上游音频，以及字幕状态

`in-any` 只表示连接层可以承载多种关系，不代表所有接入节点都会成为视频时间线素材。

## 2. 节点功能概览

| 功能 | 普通本地合成 | 服务端编排成片 |
| --- | --- | --- |
| 收集上游视频 | 是 | 是，按 clip 节点或 URL |
| 收集上游音频 | 是 | 由各自服务端流程决定 |
| 时间线裁剪 | 是 | 可通过 `inSec`、`outSec` 提交 |
| 片段切分 | 是 | 服务端 concat 接口接受富 clip 规格 |
| 片段排序 | 是，时间线顺序 | 是，传入 clip/node ID 的顺序 |
| 音频混入 | 是，浏览器 WebAV | 不属于 `videoCompose` 本地实现 |
| 字幕识别、编辑、烧录 | 是 | 不属于 concat 工具本身 |
| 即时本地预览 | 是，`blob:` URL | 否，返回持久 URL |
| 持久化交付 | 后台上传后 | concat 接口直接返回 |
| 本地编辑器 | 是 | 否，只读展示 |

## 3. 普通视频合成的前端链路

```mermaid
flowchart LR
  V[上游视频节点] --> S[收集视频源]
  A[上游音频节点] --> T[收集音轨]
  S --> E[时间线编辑器]
  T --> E
  E --> C[WebAV 合成]
  C --> B[MP4 Blob]
  B --> W[立即写回 blob URL]
  W --> U[后台上传资产]
  U --> P[替换为持久 URL]
```

### 3.1 上游视频收集

实现文件：

- `apps/web/src/runner/collectUpstreamComposeSources.ts`
- `apps/web/src/canvas/nodes/TaskNode.tsx`

普通合成只收集同时满足下面条件的来源节点：

1. 边的目标是当前合成节点。
2. 边不是 `reference-only`。
3. 来源节点 schema 的 `category === 'video'`。
4. 来源节点存在真实视频 URL。

视频 URL 的读取优先级：

```ts
videoResults[videoPrimaryIndex]?.url
  ?? videoResults[0]?.url
  ?? videoUrl
```

收集的片段形态：

```ts
export type ComposeVideoSource = {
  url: string
  title?: string
  thumbnailUrl?: string
  durationSec?: number
  trimStart?: number
  trimEnd?: number
  dialoguePrompt?: string
}
```

若一个上游视频节点没有 `videoResults` 和 `videoUrl`，该节点不会进入时间线。

### 3.2 上游音频收集

同一个模块还会收集上游音轨：

```ts
export type ComposeAudioTrack = {
  url: string
  volume?: number
  loop?: boolean
  title?: string
}
```

音频被接纳为合成输入的条件：

1. 边不是 `reference-only`。
2. 来源节点归一化后的 kind 是 `audio`。
3. 来源节点有非空 `audioUrl`。

规则：

- `audioVolume` 缺失时使用 `1`。
- `audioLoop === true` 时循环。
- `audioType === 'music'` 时默认循环，作为 BGM 铺底。
- 音频从最终时间线 0 秒开始混入。
- 长于成片的音轨会被截断。
- 短于成片的 BGM 可以循环铺满。
- 配音默认不循环。

### 3.3 节点内容区

文件：`apps/web/src/canvas/nodes/taskNode/components/VideoComposeContent.tsx`

用户可见功能：

- 未合成时展示首段视频预览和“打开智能剪辑”。
- 没有上游视频时显示“连接至少 1 个视频节点”。
- 展示参考片段缩略图和时长。
- 输入剪辑意图 prompt。
- 打开全屏时间线编辑器。
- 添加参考素材。
- 已合成时播放视频、下载视频、重新编辑。
- 有上游音频时显示已连接音轨数量。

这里的 prompt 是给编辑器或 agents 使用的自然语言剪辑意图，Web 端不对文本做语义路由。

## 4. 时间线编辑器

实现文件：

- `apps/web/src/canvas/nodes/taskNode/components/VideoComposeEditorModal.tsx`
- `apps/web/src/canvas/nodes/taskNode/components/useVideoCompose.ts`

编辑器使用 `@webav/av-cliper` 的 `MP4Clip` 加载媒体。时间统一使用微秒：

```ts
const US_PER_S = 1_000_000
```

片段的核心数据结构：

```ts
type EditableClip = {
  id: string
  clip: MP4Clip
  sourceUrl: string
  sourceMeta: { title?: string; thumbnailUrl?: string }
  duration: number
  trimStart: number
  trimEnd: number
  sourceOffsetUs: number
  thumbs: { ts: number; url: string }[]
}
```

### 4.1 编辑能力

- 并行加载上游视频并读取 MP4 元数据。
- 后台生成缩略图，缩略图失败不阻塞编辑器主流程。
- 播放、暂停和静音预览。
- 拖动播放头。
- 裁剪片段起点和终点。
- 按当前播放头切分片段。
- 删除片段。
- 裁剪撤销和重做。
- 时间线缩放与适配窗口。
- 吸附控制。
- 基于 Canvas 绘制当前帧预览。

裁剪后，每段有效时长至少为 0.5 秒：

```ts
const MIN_USED_US = 500_000
```

### 4.2 字幕

编辑器支持：

- 视频理解模型转写字幕。
- 手动编辑字幕片段。
- 将源视频中的字幕时段投影到裁剪后的全局时间线。
- 配置字幕字号档位。
- 把字幕烧录到最终 MP4。

字幕模型必须来自动态模型目录，并满足：

- 有视频分析能力标签。
- 开启视频分析计费。
- 按视频时长计费。
- 每秒价格大于 0。

单源视频超过 60 秒时，不允许直接提交字幕识别，用户必须先裁剪。

字幕最终以以下结构传给合成核心：

```ts
type ComposeSubtitlesInput = {
  segments: Array<{ startUs: number; endUs: number; text: string }>
  fontSize: SubtitleFontSizeTier
}
```

## 5. 浏览器编码与合成

实现文件：

- `apps/web/src/canvas/nodes/taskNode/components/composeVideosCore.ts`
- `apps/web/src/canvas/nodes/taskNode/components/composeVideos.worker.ts`

### 5.1 合成步骤

```mermaid
sequenceDiagram
  participant E as 编辑器
  participant W as WebAV Worker
  participant V as 视频片段
  participant A as 音频轨
  participant S as 字幕轨
  E->>W: 视频、音频、字幕、裁剪参数
  W->>V: 并行读取并解析 MP4
  W->>A: 并行读取并解码音频
  W->>W: 建立时间线 sprites
  W->>S: 加入字幕 overlay
  W->>W: 编码 MP4
  W-->>E: Blob
```

具体实现：

1. 并行加载所有视频，创建 `MP4Clip`。
2. 并行加载音频，创建 `AudioClip`。
3. 以第一个视频的宽高创建 `Combinator`。
4. 每个视频根据 `trimStart`、`trimEnd` 生成 `OffscreenSprite`。
5. Sprite 按时间线 offset 顺序加入合成器。
6. 字幕使用 `EmbedSubtitlesClip` 叠加在视频顶部。
7. 音频以 offset 为 0 的 sprite 混入。
8. 读取 `combinator.output()` 流，收集编码块。
9. 输出 `video/mp4` Blob。
10. 销毁视频 clip、分割后的临时 clip、音频 clip、字幕 clip。

### 5.2 Worker 策略

合成优先放进 Web Worker，避免视频解码、逐帧处理和编码阻塞画布主线程。

```text
Worker + WebCodecs 可用
  -> Worker 编码

Worker 无法加载或环境缺少 WebCodecs
  -> 主线程内联合成

真实媒体加载、解析或编码错误
  -> 显式失败，不伪造结果
```

Worker 不可用时使用主线程，是运行环境兼容处理。视频损坏、跨域拒绝或编码失败不会用其他媒体验证“兜底成功”。

### 5.3 进度和取消

`useVideoCompose` 提供：

```ts
{
  compose,
  cancel,
  composing,
  progress,
  phase,
  error,
}
```

阶段：

```ts
type ComposePhase =
  | 'preparing'
  | 'loading_media'
  | 'parsing_media'
  | 'initializing_encoder'
  | 'encoding'
```

取消使用 `AbortController`。失败会返回具体错误并由 UI 显示。

## 6. 结果写回与资产持久化

实现文件：

- `apps/web/src/canvas/nodes/TaskNode.tsx`
- `apps/web/src/canvas/nodes/taskNode/components/composeWriteback.ts`

合成完成后先创建临时 URL：

```ts
const blobUrl = URL.createObjectURL(blob)
```

随后立即写回当前合成节点：

```ts
{
  videoUrl: blobUrl,
  status: 'success',
  videoResults: [
    ...existingResults,
    {
      url: blobUrl,
      title: '合成视频',
      uploadToken,
    },
  ],
  videoPrimaryIndex: existingResults.length,
}
```

这样用户不需要等待上传完成即可播放成片。

之后前端在后台调用资产上传接口，将 MP4 上传为项目资产。上传成功时，根据 `blobUrl` 或 `uploadToken` 在**最新节点数据**中精确替换为持久 URL，避免覆盖合成期间其他字段的更新。

```mermaid
sequenceDiagram
  participant E as 编辑器
  participant N as 合成节点
  participant A as 资产服务
  E->>N: 返回 MP4 Blob
  N->>N: 立即写入 blob URL
  N->>A: 后台上传 MP4
  A-->>N: 返回持久 HTTP URL
  N->>N: 精确替换 blob URL
```

如果后台上传失败：

- 本会话中 Blob 仍可播放。
- UI 显示持久化失败原因。
- 刷新页面或换设备后 Blob URL 会失效。
- 不能把该结果视为正式交付资产。

## 7. DAG 执行路径

文件：`apps/web/src/runner/dag.ts`

当用户对视频合成节点发起 DAG 执行时，执行器会：

1. 从上游收集真实视频与音频资产。
2. 将节点状态设为 `running`。
3. 调用本地 `composeVideosToBlob`。
4. 用 `blob:` URL 写入 `videoUrl`、`videoResults`、主索引和 `success` 状态。
5. 失败时标记 `error` 与 `lastError`。
6. 下游节点会因前置失败而被阻塞。

合成节点在 DAG 中明确走本地路径：

```ts
if (normalizedKind === 'videoCompose') {
  await runVideoComposeLocal(id, get, set)
}
```

普通视频合成不走 `remoteRunner` 的图片/视频模型生成路径。

## 8. 服务端编排成片路径

服务端视频生产编排也会创建 `composeVideo` 节点，但语义不同：它是已生成 clip 的正式服务端拼接结果。

主要文件：

- `apps/hono-api/src/modules/task/video-orchestrator.orchestrate.ts`
- `apps/hono-api/src/modules/task/agents-tool-bridge.video-concat.ts`
- `apps/hono-api/src/modules/task/video-orchestrator.completed-film-node.ts`
- `apps/hono-api/src/modules/task/video-orchestrator.status-evidence.ts`

```mermaid
flowchart LR
  C[已完成 clip 节点] --> R[服务端 orchestrator]
  R --> X[concatVideosToCanvas]
  X --> F[媒体拼接服务]
  F --> U[持久 MP4 URL]
  U --> N[composeVideo 成片节点]
  N --> V[交付证据验证]
```

### 8.1 服务端 concat 接口

`concatVideosToCanvas` 支持三种输入方式：

```ts
{
  clips: [{ url?, nodeId?, inSec?, outSec?, transition? }],
  clipUrls: string[],
  nodeIds: string[],
  fileName?: string,
  aspect?: string,
  xfadeSeconds?: number,
  colorMatch?: boolean,
}
```

规则：

- `clips`、`clipUrls` 或 `nodeIds` 必须最终解析为至少两个视频。
- `nodeIds` 会从当前 flow 的节点中解析 `videoUrl` 或 `videoResults[].url`。
- 指定节点没有视频 URL 时返回 `agents_tool_concat_node_no_video`。
- 少于两段时返回 `agents_tool_concat_missing_clips`。
- 拼接成功返回持久 `videoUrl`、对象 key、字节数和 `concatPolicy`。

服务端生产编排默认使用：

```ts
{
  xfadeSeconds: 0,
  colorMatch: false,
}
```

也就是硬切，不自动叠化或自动平均调色。原因是镜间关系已经在 BeatSheet/clip 计划中冻结，拼接阶段不能猜测性改变对白、动作和镜尾时长。

### 8.2 正式成片节点

服务端完成成片后会写入类似数据：

```ts
{
  kind: 'composeVideo',
  label: `成片 ${targetDurationSeconds}s`,
  status: 'success',
  productionLayer: 'results',
  creationStage: 'result_persistence',
  approvalStatus: 'needs_confirmation',
  videoUrl,
  clipRunId,
  aspectRatio,
  concatPolicy,
}
```

前端识别到这是编排产物时，只读展示服务端成片：

- 播放真实 `videoUrl`。
- 不打开浏览器 WebAV 编辑器。
- 不允许本地 blob 结果覆盖正式服务端成片。
- 修订和恢复需通过镜头生产包动作进行。

## 9. 最终交付验收

服务端不会仅凭“运行结束”或“有 compose 节点”判定交付成功。最终状态要求：

```text
成功的 run
+ 对应 runId 的正式成片节点
+ 真实、持久化的 HTTP/HTTPS 视频 URL
```

交付校验结构：

```ts
{
  deliveryVerification: {
    satisfied: boolean,
    expected: 'durable_http_final_video_url',
    missingCriteria: string[],
  }
}
```

`blob:` URL 只能表示浏览器会话里的临时可播放结果，不能满足服务端交付验收。

## 10. 画布连接规则

### 10.1 默认核心类型矩阵

规则定义在 `apps/web/src/canvas/utils/edgeRules.ts`。

| 来源核心类型 | 允许目标核心类型 |
| --- | --- |
| text | image、video、audio |
| image | image、storyboard、video |
| storyboard | image、video |
| video | video |
| audio | video |

因为 `videoCompose` 的核心类型为 `video`，它被视为视频消费者和视频生产者。

### 10.2 精确节点例外

视频分析节点是明确放行的例外：

```text
video -> videoAnalysis
videoCompose -> videoAnalysis
```

`videoAnalysis` 的输入 handle 是：

```ts
{ id: 'in-video', type: 'video' }
```

### 10.3 工作流节点隔离

工作流节点只允许：

```text
workflowTrigger -> workflowStage
workflowStage -> workflowStage
```

其他任意工作流节点连接都禁止，包括：

```text
workflowStage -> workflowTrigger
workflowStage -> text
video -> workflowStage
image -> workflowStage
audio -> workflowStage
```

## 11. 视频合成节点允许接入什么

### 11.1 规则层

由于 `videoCompose` 是 `video` 核心类型，以下连接在画布类型规则中被允许：

| 来源节点 | 到 `videoCompose` | 原因 |
| --- | --- | --- |
| 文本 | 允许 | `text -> video` |
| 图片 / 图片编辑 | 允许 | `image -> video` |
| 分镜编辑 | 允许 | `storyboard -> video` |
| 视频 | 允许 | `video -> video` |
| 视频合成 | 允许 | `video -> video` |
| 音频 | 允许 | `audio -> video` |

### 11.2 实际合成消费层

| 连入来源 | 进入视频时间线 | 进入音频混音 | 说明 |
| --- | ---: | ---: | --- |
| 视频 | 是 | 否 | 必须有真实 `videoUrl` 或主 `videoResults[].url` |
| 视频合成 | 是 | 否 | 它本身属于 video 分类，可继续作为片段 |
| 音频 | 否 | 是 | 必须有真实 `audioUrl` |
| 文本 | 否 | 否 | 可能作为 prompt/上下文关系，但不是时间线素材 |
| 图片 | 否 | 否 | 可作为参考关系，但不是时间线素材 |
| 分镜 | 否 | 否 | 可作为参考关系，但不是时间线素材 |

因此：

```text
可以连接
  不等于
会成为合成媒体输入
```

视频素材需要满足：

```text
非 reference-only 边
+ 来源为 video 分类
+ 存在真实视频 URL
```

音频素材需要满足：

```text
非 reference-only 边
+ 来源 kind 是 audio
+ 存在真实 audioUrl
```

## 12. 明确禁止的连接

### 12.1 常规创作节点

| 来源 | 不能连接到 |
| --- | --- |
| text | text、storyboard、shotTable、工作流节点 |
| image | text、audio、videoAnalysis、shotTable、工作流节点 |
| storyboard | text、audio、videoAnalysis、shotTable、工作流节点 |
| video / videoCompose | text、image、storyboard、audio、shotTable、工作流节点 |
| audio | text、image、storyboard、videoAnalysis、shotTable、工作流节点 |

已有测试覆盖的关键限制：

```text
video -> shotTable      禁止
video -> text           禁止
audio -> videoAnalysis  禁止
video -> workflowStage  禁止
```

测试文件：`apps/web/src/canvas/utils/edgeRules.test.ts`。

### 12.2 图结构限制

无论类型是否兼容，以下情况也禁止：

1. **自连接**

```text
A -> A
```

2. **同一来源到同一目标的重复连接**

自动连接逻辑会阻止已有 `source -> target` 的重复边。

3. **环**

```text
A -> B -> C -> A
```

画布连接时会调用 cycle 检查。DAG 执行前还会再次检查；如果发现环，执行范围内节点会标记为：

```text
Cycle detected in graph
```

4. **新边连接到 text 目标**

Canvas 交互层会明确拒绝目标 kind 为 `text` 的新连接。文本节点承担 prompt/上下文来源职责，不是创作资产的下游消费者。

5. **仅参考边作为执行依赖或合成素材**

`reference-only` 边可以表达引用，但不会：

- 进入 DAG 依赖图。
- 触发或阻塞上游任务。
- 进入视频合成时间线。
- 进入视频合成音频轨。

## 13. 规则分层与维护原则

连接系统至少有四层，不能只改其中一层：

1. **节点 schema 与 handles**：决定端口类型和可视交互。
2. **`edgeRules.ts`**：决定快捷连接、插入菜单和类别兼容性。
3. **消费者的素材筛选**：例如视频合成只读取视频/音频真实资产。
4. **DAG 与后端输入校验**：决定边是否参与执行，以及服务端是否接受素材。

如果只把 `videoCompose.in-any` 改成 `in-video`，但没有同步音频收集与 edgeRules，音频混入功能会失效。如果只放宽 edgeRules 而不改素材收集，用户会看到“可以连但不会被合成”的关系。

修改连接规则时必须同步检查：

- `apps/web/src/canvas/nodes/taskNodeSchema.ts`
- `apps/web/src/canvas/utils/edgeRules.ts`
- `apps/web/src/canvas/Canvas.tsx`
- `apps/web/src/runner/collectUpstreamComposeSources.ts`
- `apps/web/src/runner/dag.ts`
- 服务端 concat 输入校验
- 对应单元测试

## 14. 关键文件索引

| 层 | 文件 | 职责 |
| --- | --- | --- |
| 节点协议 | `apps/web/src/canvas/nodes/taskNodeSchema.ts` | `videoCompose` 类型、端口、特性 |
| 节点内容区 | `apps/web/src/canvas/nodes/taskNode/components/VideoComposeContent.tsx` | 预览、下载、重新编辑、参考入口 |
| 时间线编辑器 | `apps/web/src/canvas/nodes/taskNode/components/VideoComposeEditorModal.tsx` | 裁剪、切分、字幕、预览、合成 |
| 合成状态 | `apps/web/src/canvas/nodes/taskNode/components/useVideoCompose.ts` | 进度、阶段、取消、错误 |
| 编码核心 | `apps/web/src/canvas/nodes/taskNode/components/composeVideosCore.ts` | 视频拼接、混音、字幕、Worker 编码 |
| 合成写回 | `apps/web/src/canvas/nodes/taskNode/components/composeWriteback.ts` | blob URL 立即写回和持久 URL 替换 |
| 节点编排 | `apps/web/src/canvas/nodes/TaskNode.tsx` | 上游收集、编辑器打开、上传与展示 |
| DAG | `apps/web/src/runner/dag.ts` | 合成节点本地执行、依赖、失败阻塞 |
| 素材收集 | `apps/web/src/runner/collectUpstreamComposeSources.ts` | 视频和音频资产筛选 |
| 连接矩阵 | `apps/web/src/canvas/utils/edgeRules.ts` | 核心类型兼容性和例外 |
| 连接测试 | `apps/web/src/canvas/utils/edgeRules.test.ts` | 视频与工作流隔离验证 |
| 服务端 concat | `apps/hono-api/src/modules/task/agents-tool-bridge.video-concat.ts` | clip URL/node ID 解析、持久拼接 |
| 编排器 | `apps/hono-api/src/modules/task/video-orchestrator.orchestrate.ts` | clip 编排、concat 阶段推进 |
| 正式成片节点 | `apps/hono-api/src/modules/task/video-orchestrator.completed-film-node.ts` | 成片节点投影 |
| 交付验收 | `apps/hono-api/src/modules/task/video-orchestrator.status-evidence.ts` | 持久 URL 与交付证据验证 |

## 15. 验收清单

### 普通本地合成

- 至少一个真实上游视频才能打开可用预览。
- 至少两个视频才能点击完整“合成视频”动作。
- 只有真实 `videoUrl` 或 `videoResults[].url` 的视频进入时间线。
- 音频节点没有 `audioUrl` 时不进入混音轨。
- 参考边不进入视频或音频合成输入。
- 裁剪后片段不低于 0.5 秒。
- 字幕与裁剪后时间线一致。
- 编码完成后先能播放 blob，再异步替换为持久 URL。
- 上传失败时不得将 blob 结果标记为持久交付。

### 服务端编排成片

- concat 输入必须有至少两段真实视频。
- node ID 解析失败必须明确报错，不能静默跳过。
- 服务端成片写入真实 HTTP/HTTPS URL。
- 正式成片不允许由本地 WebAV 结果覆盖。
- 最终交付状态必须依赖持久 URL 证据，而不是只依赖任务完成状态。

### 连接规则

- 拒绝自连接、重复边和环。
- `video -> videoCompose`、`audio -> videoCompose` 允许。
- `video -> videoAnalysis`、`videoCompose -> videoAnalysis` 允许。
- `video -> text`、`video -> shotTable`、`audio -> videoAnalysis` 禁止。
- 工作流节点仅允许 `workflowTrigger -> workflowStage` 和 `workflowStage -> workflowStage`。
