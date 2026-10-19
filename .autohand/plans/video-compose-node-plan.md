# 画布视频合成节点实施计划

状态：第一阶段服务端硬切与显式 `videoCompose` 已有实现；第 9 节的 clip 裁剪／音轨混入、时间线、字幕等后续能力尚未实现，保留此计划。当前 `ConcatClip` 只有 `storageKey`／`sourceNodeId`，合成目标仍拒绝 audio 输入；已有节点、播放或隔离预览记录不代表全部合成场景已完成生产验收，人工复核范围仍见 `docs/progress/pending-test.md`。

## 1. 目标

在当前无限画布中增加显式 `videoCompose` 节点，同时保留 Grok 视频序列现有的普通 `video` 成片节点。视频序列结构为：

```text
镜头 1 ─┐
镜头 2 ─┤
镜头 3 ─┼──> videoCompose ───> 普通 video 成片节点
镜头 4 ─┘
```

两种合成模式共用服务端硬切 API：

- **Grok 视频序列**：镜头自动完成后，序列专属 `videoCompose` 自动合成，并将持久化媒体写入指定的普通 `video` 成片节点；该节点继续供视频序列 Group 预览、播放和下载，不再承担 AI 视频生成职责。
- **独立视频合成**：用户从底部工具栏或画布菜单新建 `videoCompose`，手动连接视频并执行；合成结果写入该 `videoCompose` 节点自身。

第一阶段复用当前项目的 Go + ffmpeg + 对象存储链路。后续再增加裁剪、音频混音、时间线编辑和字幕，不引入浏览器 WebAV 编码链路。

## 2. 规划时的实现基线（历史，不代表当前状态）

### 2.1 已有能力

- `CanvasNodeType` 当前有 `video`、`audio`，没有独立的 `videoCompose`。
- 画布连接只保存 `fromNodeId` 和 `toNodeId`，没有端口类型、边角色或顺序字段。
- `normalizeConnection` 目前主要处理 Group、Director、Config 等特殊节点，普通媒体之间基本不做类型限制。
- Grok 超长提示词拆镜已经创建“视频序列” Group、多个 `video` 镜头节点和一个标题为“合成视频”的普通 `video` 输出节点。
- 画布轮询会识别“没有视频任务 ID 且至少有两个上游”的普通 `video` 节点，并调用 `concatCanvasVideos`。
- 前端合成请求只发送 `storageKeys`；后端校验用户拥有对象，使用 ffmpeg concat，成功后直接上传为新的服务端对象。
- 当前合成是同步 HTTP 请求，没有独立的合成任务表或可恢复的合成任务 ID。
- 当前 `audio` 节点已有媒体存储和播放能力，但现有 concat 不会混入音频轨。

### 2.2 与参考项目的主要差异

| 领域 | 参考项目 | 当前项目 | 计划判断 |
| --- | --- | --- | --- |
| 节点协议 | 独立 `videoCompose` | 合成输出仍是普通 `video` | 需要新增节点类型 |
| 连接协议 | 有核心类型矩阵和例外 | 普通节点连接较宽松 | 需要增加按目标节点的规则 |
| 合成输入 | 视频、音频、字幕状态 | 目前只有视频 storage key | 分阶段增加，禁止“可连但不消费” |
| 合成执行 | 浏览器 WebAV + 服务端 concat 两条路径 | 服务端 ffmpeg concat 已可用 | 第一阶段走服务端路径 |
| 结果交付 | 区分 blob 与持久 URL | 当前结果直接是服务端对象 | 保持持久对象为正式结果 |
| 图执行 | 有 DAG 依赖和周期检测 | 主要由画布轮询驱动 | 先补连线图校验，再考虑统一执行器 |
| 时间线 | 裁剪、切分、排序、字幕 | 无时间线编辑器 | 后续阶段，不进入第一阶段 |

## 3. 推荐的产品边界

### 3.1 第一阶段纳入

1. 新增 `videoCompose` 节点类型和“视频合成”创建入口。
2. 明确的连接规则：
   - `video -> videoCompose`：允许。
   - `videoCompose -> videoCompose`：允许。
   - `audio -> videoCompose`：第一阶段暂不开放，直到音频混入完成。
   - `text/image/panorama/config/director/group -> videoCompose`：禁止，避免建立不会被合成消费的边。
3. 合成节点显示上游视频列表、每个来源的标题和完成状态。
4. 至少两个成功且已上传服务端的视频才能开始合成。
5. 按用户指定顺序提交视频，服务端执行硬切拼接。
6. 输出写回 `videoCompose` 节点的 `content`、`storageKey`、媒体元数据和成功状态。
7. 合成失败明确写入 `errorDetails`，支持重新合成，不重复生成上游视频任务。
8. 复用当前对象存储权限校验和服务端返回的持久 URL。
9. 保留 Grok 序列的普通 `video` 成片节点；新增序列专属 `videoCompose` 作为合成步骤，通过 `composeOutputNodeId` 把结果写入成片节点。
10. 对自连接、重复边和环增加统一校验；不改变现有有效的媒体生成引用关系。

### 3.2 第一阶段明确不纳入

- 浏览器 WebAV、WebCodecs、Worker 编码和 blob 临时交付。
- 视频裁剪、切分、时间线拖拽、撤销重做和缩略图轨道。
- 音频 BGM、配音混音、循环、音量和时间偏移。
- 字幕识别、字幕编辑和字幕烧录。
- `reference-only` 边语义；当前连接模型没有边角色，先不伪造该概念。
- 视频分析节点和完整 DAG 执行器。
- 服务端按 `nodeId` 读取 Flow 的编排器；第一阶段仍由前端解析来源并提交已授权的 `storageKey`。
- 访客本地画布和未登录合成不在范围；画布与合成均须登录，来源必须是当前账号有权使用的服务端对象。

## 4. 目标数据契约

### 4.1 节点类型

在 `web/src/app/(user)/canvas/types.ts` 增加：

```ts
VideoCompose = "videoCompose"
```

在 `constants.ts` 增加独立尺寸、标题和初始状态。`videoCompose` 不是视频生成节点，不能进入普通视频生成配置和 AI 提交路径。

### 4.2 合成节点 metadata

沿用当前扁平 metadata 结构，第一阶段只增加合成所需字段：

```ts
{
  status: "idle" | "loading" | "success" | "error",
  content?: string,
  storageKey?: string,
  thumbnailUrl?: string,
  bytes?: number,
  mimeType?: string,
  durationMs?: number,
  progress?: number,
  errorDetails?: string,
  composeSourceIds?: string[],
  composeSourceOrder?: string[],
  composeOutputNodeId?: string,
  composeStartedAt?: number
}
```

约束：

- `composeSourceOrder` 是用户看到和提交的稳定顺序；缺失时按现有连接数组顺序补齐。
- `composeSourceIds` 只保存直接来源，不递归收集祖先。
- `composeOutputNodeId` 可选：Grok 视频序列设为普通 `video` 成片节点 ID；独立合成留空并将结果写在 `videoCompose` 自身。
- 输出媒体的正式标识以目标节点的 `storageKey` 为准，`content` 是播放地址。
- 不用 `durationMs` 保存请求耗时；没有真实输出媒体时长则留空。
- Grok 的输出 `video` 节点是只读成片 sink，不显示普通视频生成/重试设置，也不能作为其自身来源形成回路。
- 任意 `videoCompose` 成片仍可作为另一个独立 `videoCompose` 的来源。

### 4.3 合成 API

将现有 `POST /api/v1/videos/concat` 从单纯 `storageKeys` 请求调整为显式 clip 请求，并同步迁移当前调用方：

```json
{
  "clips": [
    { "storageKey": "server:object-a", "sourceNodeId": "video-a" },
    { "storageKey": "server:object-b", "sourceNodeId": "video-b" }
  ],
  "fileName": "composed-video.mp4"
}
```

第一阶段服务端规则：

- `clips` 最终必须有至少两个不重复的视频对象。
- 每个对象必须属于当前用户；不存在、无权限或不是视频对象时明确失败。
- 任一 clip 无效时整体失败，不静默跳过。
- 默认硬切，不自动叠化、不自动调色。
- 成功返回当前项目已有的 `UploadedStorageObject` 结构：`url`、`storageKey`、`bytes`、`mimeType`。
- 旧的 `storageKeys` 请求体不保留兼容分支；前端现有 Grok 序列调用一并迁移。

`sourceNodeId` 第一阶段用于错误定位和日志，服务端不把它当成权限证明；权限仍由 `storageKey` 对象所有权校验保证。

## 5. 连接规则设计

### 5.1 不采用全局粗粒度矩阵

当前画布的文本、图片、全景图到普通视频节点的连接是生成参考关系，直接套用参考项目的全局矩阵会破坏现有视频生成链路。因此新增 `canConnectCanvasNodes(source, target, nodes, connections)`，按目标节点语义判断：

```text
普通 video 目标：沿用现有生成引用规则
videoCompose 目标：只接受 video / videoCompose
audio 目标、text 目标及其他目标：保持现有行为，除非已有明确规则
```

这只是在合成目标上收紧输入，不顺手重写整个画布连接协议。

### 5.2 图结构校验

在真实创建连接、快捷创建节点和 Agent `create_connection` 共用同一校验：

1. 拒绝自连接。
2. 拒绝相同 `fromNodeId -> toNodeId` 的重复边。
3. 试加新边后执行 DFS/路径检查，拒绝形成环。
4. 目标为 `videoCompose` 时执行上面的来源类型校验。
5. 拒绝不存在节点的边；打开项目恢复时清理无效边或标记错误，不能让它进入合成来源。

来源能否“连接”与来源是否“已完成可消费”分开：连接阶段只判类型和图结构，执行阶段还必须判 `status === success`、存在 `storageKey` 且为服务端对象。

### 5.3 来源顺序

第一阶段不修改 `CanvasConnection` 结构。连接创建时把新来源追加到 `composeSourceOrder`；删除连接时同步移除；打开旧项目时按连接顺序补齐。合成节点面板提供上移、下移和移除操作，顺序变化只更新 metadata，不改变连线方向。

如果后续需要跨节点拖拽排序或复杂时间线，再考虑给边增加 `order` 字段，不在第一阶段提前修改所有边数据。

## 6. 前端实施阶段

### 阶段 A：协议和连接基础

涉及：

- `web/src/app/(user)/canvas/types.ts`
- `web/src/app/(user)/canvas/constants.ts`
- `web/src/app/(user)/canvas/[id]/canvas-client-page.tsx`
- 建议新增 `web/src/app/(user)/canvas/utils/canvas-edge-rules.ts`

动作：

1. 增加 `VideoCompose` 枚举、节点尺寸和默认 metadata。
2. 将 `normalizeConnection` 拆出方向归一化和语义校验，防止规则继续堆在页面大文件中。
3. 在鼠标连接、连接创建菜单和 Agent 工具创建连接时统一调用规则。
4. 增加自连接、重复边和环检测。
5. 增加 videoCompose 创建入口，连接拖放时只展示合法目标。

### 阶段 B：合成节点展示和手动执行

涉及：

- `web/src/app/(user)/canvas/components/canvas-node.tsx`
- `web/src/app/(user)/canvas/components/` 下的合成节点私有内容组件
- `web/src/app/(user)/canvas/[id]/canvas-client-page.tsx`
- `web/src/services/api/video.ts`

动作：

1. 为 `videoCompose` 增加节点预览、来源数量、来源状态、合成按钮、重试和错误展示。
2. 复用画布主题，不新增独立黑白/石板色分支。
3. 选中合成节点时显示来源顺序和持久化状态。
4. 只把已成功且具有 `server:` storage key 的视频提交给合成 API；loading 来源等待，error 来源明确阻断。
5. 合成开始时清理旧输出展示并写入 `loading`，成功后一次性写入新持久结果。
6. 防止轮询、按钮点击和重试并发提交同一个合成节点。
7. 结果播放、下载、保存素材和刷新恢复均按 `videoCompose` 作为视频媒体处理。

### 阶段 C：替换现有隐式合成

涉及现有 Grok 拆镜相关逻辑：

- `web/src/app/(user)/canvas/[id]/canvas-client-page.tsx`
- `web/src/app/(user)/canvas/components/canvas-node.tsx`
- `web/src/app/(user)/canvas/utils/canvas-group.ts`
- `web/src/app/(user)/canvas/components/canvas-node-generation.ts`
- 画布 Agent context、媒体摘要和资源引用工具

动作：

1. Grok 拆镜创建多个普通 `video` 镜头节点、一个序列专属 `videoCompose` 节点和一个普通 `video` 成片 sink；不再把现有输入 video 节点改成合成节点。
2. Group 的 `sequenceOutputId` 始终指向普通 `video` 成片 sink，并新增 `sequenceComposeId` 指向序列专属合成节点。
3. 镜头视频连到 `videoCompose`；`videoCompose` 连到成片 sink。保留 Group 到镜头的辅助边及外部参考到镜头的既有连线，但不保留从成片 sink 指回镜头的边，避免成环。
4. 序列合成器进入 loading 后自动等待镜头成功并服务端持久化，再自动调用 concat；独立合成器只在用户手动点击后执行。
5. `videoCompose` 的 `composeOutputNodeId` 指向 sink；成功时合成器记录 success，sink 接收 content、storage key、MIME、字节数和播放元数据。
6. Group 预览、播放、下载和成片后续引用仍以 `sequenceOutputId` 普通 video sink 为准；sink 被视为只读媒体结果，不调用生成路径。
7. 旧项目中 `video` 或旧版 `videoCompose` 节点若带 `composeSourceIds`，打开时迁移为“原 video sink + 新 videoCompose”；重写来源边并设置 output target，保留既有成片媒体。
8. 独立工具栏创建的 `videoCompose` 不设置 output target；其手动合成结果仍写在自身。

### 阶段 D：存储引用、恢复和文档

涉及：

- `service/storage_origin.go`
- `service/storage_refs.go`
- `web/src/services/file-storage.ts`
- `docs/backend/canvas-data-structure.md`
- `docs/progress/pending-test.md`
- `docs/architecture.md`（只更新确实变化的部分）

动作：

1. 合成输出纳入画布对象引用扫描和清理，避免删除项目后留下或误删媒体。
2. 刷新后通过 `storageKey` 恢复合成结果，不能依赖旧 `blob:` URL。
3. 复制、删除和项目同步正确处理合成来源 ID 与输出媒体引用。
4. 文档写明合成节点是服务端持久化产物，未登录本地画布不能执行服务端合成。
5. 按项目规范将实现完成但仍需人工确认的场景记录到 `pending-test.md`。

## 7. 后端实施阶段

涉及：

- `handler/video_concat.go`
- `service/video_concat.go`
- `web/src/services/api/video.ts`
- 现有路由 `POST /api/v1/videos/concat`

动作：

1. Handler 只解析新的 `clips` 请求并调用 service。
2. Service 校验登录、clip 数量、对象存在性、MIME 和当前用户所有权。
3. 继续使用临时目录和 `context.WithTimeout`，保证 ffmpeg 超时会终止子进程并清理临时文件。
4. 将 clip 顺序原样写入 concat 输入，不在 service 内去重到改变用户顺序；重复来源应由业务校验明确拒绝。
5. 保留 `-c copy` 优先、转码回退的策略，但将错误细节记录到服务端日志，返回稳定的用户可见错误。
6. 生成结果通过现有 `UploadStorageObject` 持久化，不能返回仅浏览器可用的临时 URL。

## 8. 测试和验收

### 8.1 连接规则

- `video -> videoCompose` 成功。
- `videoCompose -> videoCompose` 成功。
- `text/image/panorama/audio -> videoCompose` 在第一阶段按设计拒绝。
- 自连接、重复连接和闭环连接拒绝。
- 普通 `image/text/audio -> video` 的现有生成引用不回归。
- 删除来源连接后不会继续出现在 `composeSourceOrder`。

### 8.2 合成执行

- 少于两个视频时合成按钮不可用，接口也拒绝。
- loading 来源不会提前提交。
- 任一来源失败或缺少服务端 `storageKey` 时明确失败，不静默跳过。
- 多个视频按用户排序硬切拼接。
- 输出节点写入 `server:` storage key，刷新后仍可播放。
- 合成失败可以重试，不重新提交上游视频生成任务。
- 重复点击和轮询不会产生并发合成请求。
- 跨用户 storage key 被服务端拒绝。
- ffmpeg 超时或格式不兼容时节点进入 error，不伪造成功媒体。

### 8.3 现有功能回归

- 普通视频生成仍使用 `video` 节点和原有模型设置。
- 视频参考、续写、分离音频、视频序列 Group 和 Agent 媒体摘要仍可用。
- 合成结果参与项目保存、刷新恢复、复制、删除和对象引用清理。
- 未登录访问画布须进入登录门禁，服务端合成 API 独立拒绝匿名请求。

## 9. 后续阶段：时间线和音频

第一阶段稳定后，再按下面顺序扩展：

### 阶段 E：服务端 clip 规格

把 API 扩展为：

```json
{
  "clips": [
    { "storageKey": "server:a", "inSec": 1.2, "outSec": 4.8, "transition": "cut" }
  ],
  "audioTracks": [
    { "storageKey": "server:music", "volume": 0.8, "loop": true, "inSec": 0, "outSec": 30 }
  ]
}
```

先实现服务端裁剪和音轨混入，再开放 `audio -> videoCompose` 连接。音频连接不能早于消费能力上线。

### 阶段 F：时间线编辑器

只有服务端 clip 规格稳定后，才增加浏览器时间线：

- 片段裁剪和切分。
- 片段顺序拖动。
- 音频音量、循环和起止点。
- 本地预览与服务端正式合成分开表示。
- 本地预览失败不能伪造正式输出。

### 阶段 G：字幕和可恢复执行

- 字幕转写、编辑和烧录独立建模，不塞入普通 prompt。
- 如果同步 concat 请求的时长和失败恢复不足，再增加 `canvas_video_compose_tasks` 任务表，让合成拥有独立 task ID、后台轮询和刷新恢复能力。
- 最终交付判断仍以真实 `server:` 持久 URL 为准，不以 `loading` 消失或节点存在为准。

## 10. 风险和决策记录

1. **直接照搬参考项目的全局连接矩阵会破坏当前生成引用语义。** 采用只收紧 `videoCompose` 目标的规则。
2. **第一阶段开放音频但没有混音实现会造成“能连但不生效”。** 因此先禁止 audio 输入，音频 API 和 ffmpeg filter graph 完成后再开放。
1. **Grok 自动合成与独立手动合成是两种触发/结果模式，不是两种节点协议。** 共用 `videoCompose` 执行逻辑，通过可选 `composeOutputNodeId` 区分写回到 Grok 成片 sink 或写回自身。
2. **Grok 成片必须保持普通 video 身份。** 通过 `sequenceOutput` 标记为只读 sink，屏蔽生成设置和 AI 生成重试，避免合成结果被普通视频任务覆盖。
3. **序列图不能产生回路。** 原输入 video 若作为镜头参考，最终成片必须新建普通 video 节点；不得复用同时仍连接到镜头的源节点作为输出 sink。
4. **浏览器本地 Blob 不能满足跨刷新和正式交付。** 第一阶段只把持久对象视为合成成功结果。
5. **同步 HTTP concat 可能占用较长请求。** 第一阶段复用现有实现；出现超时、刷新丢状态或并发恢复问题后，再引入独立合成任务表。
## 11. 完成定义

第一阶段完成必须同时满足：

- 画布能创建并持久化独立 `videoCompose` 节点。
- 合法视频来源可连接，非法类型、自连接、重复边和环被拒绝。
- 合成来源顺序可见、可调整且刷新后保持。
- 至少两个真实服务端视频可以按顺序合成为新的持久对象。
- 合成失败、来源未完成、权限错误和 ffmpeg 错误均有明确节点状态。
- Grok 拆镜输出不再依赖普通 `video` 节点的隐式合成分支。
- 独立合成按用户顺序写回自身；Grok 序列由独立合成器写回普通 `video` 成片 sink。
- Grok 成片 sink 保持普通 `video` 类型，但不能误进入 AI 视频生成/重试。
- Grok 序列组预览继续使用成片 sink；旧视频序列数据迁移后保留已有媒体和镜头任务状态。
- 独立 `videoCompose` 结果可播放、下载、刷新恢复和继续作为视频来源。
- 播放、下载、项目同步、刷新恢复、复制删除和对象引用清理不回归。
- 文档和待测试清单已按实际实现更新。
