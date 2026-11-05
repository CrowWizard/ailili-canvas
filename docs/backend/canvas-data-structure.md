---
title: 画布数据结构
description: 画布本地存储、节点结构、媒体文件与清理机制
---

# 画布数据结构

本文档说明当前画布在前端本地保存的数据结构、服务端 Project/Flow 拆分、Flow revision、图片文件的存储和清理机制。

## 当前存储位置

画布和素材需要登录，浏览器本地数据仅作账号隔离缓存；账号同步可用时，以服务端 Flow 和 revision 协调保存。不再读取或写入访客画布分区，也不自动迁移历史访客数据。当前账号本地结构如下：

- 画布项目 JSON：`localForage`，数据库名 `infinite-canvas`，storeName `app_state`，key 为 `user:<userId>:infinite-canvas:canvas_store`。
- 我的素材 JSON：`localForage`，数据库名 `infinite-canvas`，storeName `app_state`，key 为 `user:<userId>:infinite-canvas:asset_store`。
- 图片 Blob：单独存到 `localForage` 实例，数据库名 `infinite-canvas`，storeName `image_files_<userId>`。
- 视频等媒体 Blob：单独存到 `localForage` 实例，数据库名 `infinite-canvas`，storeName `media_files_<userId>`。

画布 JSON 不直接长期保存大体积 base64 图片或视频。图片节点、视频节点、助手图片和素材媒体只保存展示 URL、`storageKey` 和元信息，真实 Blob 通过 `storageKey` 读取。

业务数据先写服务端、后更新浏览器缓存：创建、导入、重命名、节点/连线编辑、撤销/重做及删除均需等待对应 API 成功。画布按项目串行提交，同批字段合并成一次保存，后续写入使用最新已确认 revision；服务端失败时保持原节点、标题和缓存，不再本地先成功再后台重试。表单输入、拖拽预览及视口等交互状态不表示业务保存成功。


## 画布项目与 Flow 边界

前端本地仍可使用组合后的 `CanvasProject`，服务端持久化拆分为：

```text
canvas_projects.workspace_data
  视口、侧栏、Agent 配置和展示投影等 UI 状态；服务端 Agent 会话消息以 canvas_assistant_sessions 为事实源

flows.data
  nodes、connections 和 Flow 配置

flow_versions.data
  重要 Flow revision 的不可变快照
```

`flowRevision` 是整个项目保存的乐观锁版本；节点／连线、名称、视口、面板及工作区草稿发生变化时均校验并推进版本，默认不创建历史快照。手动保存版本、发布、执行前或恢复可写入 `flow_versions`。409 不自动覆盖：已确认项目仍作事实源，被拒绝候选保存在独立的内存草稿状态中。用户确认后可加载最新，或显式另存为新项目和新 Flow；另存成功才成为已确认数据。

服务端首次启动会从旧 `canvas_projects.project_data` 提取工作区和 Flow 数据。新保存路径不再写入旧列。

跨标签业务通知只传账号、具体资源、项目 ID、revision 和删除标记。仅打开已有画布编辑器后调用 `GET /api/v1/canvas/projects/:id/revision`，进入时一次、随后每 5 秒检查当前项目；编辑器内焦点／可见性及当前项目的跨标签通知共用此检查，离开后清理。列表页及普通页面不检查版本。内容／元数据／工作区／运行四个版本都未变时不读取正文；版本变高只读取当前项目。素材、Skill、个人配置及生成历史不随该检查刷新。空闲编辑器应用远端更新；输入、拖动、运行、待保存或有冲突时不覆盖本地草稿。远端应用不会反向保存。当前项目返回 404 后保留草稿、停止检查并禁止原 ID 写入，可明确另存；服务端永久保留清空内容后的删除身份。

画布冲突候选、普通失败候选和待应用远端快照与已确认 `projects` 分开，不进入已确认缓存。未发送的助手文本／引用可随明确另存的项目保存为 `assistantDraft: { prompt, referenceIds }`；不会自动发送或执行生成。账号切换清除运行中的草稿与冲突状态。

## 画布项目结构

前端组合结构仍可表示为：

```ts
type CanvasProject = {
  id: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  flowId?: string;
  flowRevision?: number;
  nodes: CanvasNodeData[];
  connections: CanvasConnection[];
  chatSessions: CanvasAssistantSession[];
  activeChatId: string | null;
  backgroundMode: "lines" | "dots" | "blank";
  viewport: { x: number; y: number; k: number };
};
```

字段说明：

- `id`：画布项目 ID，当前前端生成。
- `title`：画布名称。
- `createdAt` / `updatedAt`：ISO 字符串。
- `nodes`：画布节点列表。
- `connections`：节点连线列表。
- `chatSessions`：右侧画布助手会话。
- `activeChatId`：当前选中的助手会话 ID。
- `backgroundMode`：画布背景模式。
- `viewport`：视口变换，`x/y` 是屏幕平移，`k` 是缩放比例。

## 节点结构

每个节点是一个 `CanvasNodeData`：

type CanvasNodeData = {
  id: string;
  type: "image" | "text" | "config" | "video" | "videoCompose" | "audio" | "panorama" | "director" | "group";
  title: string;
  position: { x: number; y: number };
  width: number;
  height: number;
  metadata?: CanvasNodeMetadata;
};

通用字段：

- `type`：节点类型，包含图片、全景图、文本、生成配置、视频、视频合成、音频、导演台和组。
- `metadata`：节点内容和业务状态。`videoCompose` 保存 `composeSourceIds`、`composeSourceOrder` 和服务端持久化输出。
- `title`：节点标题。
- `position`：画布世界坐标，不是屏幕坐标。
- `width` / `height`：画布世界坐标下的节点尺寸。
- `metadata`：节点内容和业务状态。

`metadata` 当前常用字段：

```ts
type CanvasNodeMetadata = {
  content?: string;
  prompt?: string;
  status?: "idle" | "success" | "loading" | "error";
  errorDetails?: string;
  fontSize?: number;
  generationMode?: "text" | "image" | "video" | "audio";
  model?: string;
  seedAudio?: {
    referenceMode: "free" | "voice" | "audio" | "image";
    speaker: string;
    format: "mp3" | "wav" | "pcm" | "ogg_opus";
    sampleRate: number;
    speechRate: number;
    loudnessRate: number;
    pitchRate: number;
    enableSubtitle: boolean;
    aigcWatermark: boolean;
    metadataWatermark: boolean;
  };
  seedAudioReferenceNodeIds?: string[];
  seedAudioReferenceDrafts?: { audio: string[]; image: string[] };
  size?: string;
  count?: number;
  naturalWidth?: number;
  naturalHeight?: number;
  freeResize?: boolean;
  storageKey?: string;
  mimeType?: string;
  bytes?: number;
  durationMs?: number;
  originalDurationMs?: number;
  subtitleStorageKey?: string;
  subtitleUrl?: string;
  downloadStorageKey?: string;
  downloadUrl?: string;
  downloadMimeType?: string;
```


`videoCompose` 节点是服务端硬切合成节点：

- `composeSourceIds` / `composeSourceOrder` 保存直接视频来源及其提交顺序。
- 第一阶段只消费状态为成功且具有 `server:` 存储键的视频节点。
- `content` 是当前播放地址，`storageKey` 是刷新和对象引用扫描使用的持久标识。
- 合成失败写入 `status: "error"` 和 `errorDetails`，重试只重新执行合成，不重新生成来源视频。
不同节点的使用方式：

- 图片节点：`content` 是当前可展示的图片 URL，通常是 `blob:` URL；`storageKey` 指向本地图片 Blob；`naturalWidth/naturalHeight/bytes/mimeType` 保存原图信息。
- 视频节点：`content` 是当前可播放的视频 URL，通常是 `blob:` URL；`storageKey` 指向本地视频 Blob；`bytes/mimeType` 保存文件信息。
- 文本节点：`content` 保存文本内容；`fontSize` 保存字体大小；`prompt/status/errorDetails` 保存生成状态。
- 生成配置节点：`generationMode/model/size/count/inputOrder` 保存生成配置；`generationMode` 可选择文本、图片或视频；上游输入通过 `connections` 计算。
- 图片组节点：根节点用 `isBatchRoot/batchChildIds/primaryImageId/imageBatchExpanded` 记录批量生成结果；子图节点用 `batchRootId` 指回根节点。

### 生图类型与 Kinema 提示词

普通图片节点可保存 `imagePromptKind`，取值为 `storyboard`、`character`、`prop`、`scene`、`topview`；全景节点仍走原有全景链路。`imagePromptDraft` 保存该类型的结构化语义与画风，`imagePromptDraftPrompt` 保存应用时的作者正文，`prompt` 是可编辑的作者正文；固定版式、参考职责及负面规则只在生成边界编译，不反复塞回表单。

`imagePromptCompiled` 与 `imagePromptVersion` 记录实际提交的编译文本及规则版本，`imagePromptTemplateIds` 记录所用版式蓝图。`imagePromptGeneration` 保存上一轮请求的提示词、类型、结构化输入、模型／渠道、尺寸／质量和参考图顺序；修改表单不会改写这份快照，显式重试从中恢复原参数，并为新任务分配新 ID。真实参考图使用稳定存储键，蓝图必须先上传成功；重试不重新美化或重新选择模板。类型、草稿与快照均属于 Flow 内容，仍沿用项目 revision 保存与冲突处理，不新增数据表。

角色图固定 16:9，道具图固定 1:1，分镜及场景基准图使用所选画布比例，俯视布局图固定 16:9。场景生成一次创建基准与俯视两个关联节点，`sceneAssetId` 标识本组，`sceneBaseNodeId`／`sceneTopviewNodeId` 保存关系；基准图成功后才允许提交俯视任务。`scenePairStatus` 区分等待、已交付提交动作和前置失败，失败或未知结果不自动重发收费任务。复制节点时重建被同时复制的关联 ID，并清除自动提交标记。

Kinema 规则改编与原始蓝图的来源、AGPL-3.0-or-later 许可证随 `web/public/kinema/` 分发；线上接口和计费仍复用本项目的文本／图片模型与任务接口。


## 连线结构

每条连线是一个 `CanvasConnection`：

```ts
type CanvasConnection = {
  id: string;
  fromNodeId: string;
  toNodeId: string;
};
```

连线只保存节点 ID，不保存端口坐标。渲染时根据节点位置和尺寸计算路径。

删除节点时会同步删除以该节点为起点或终点的连线。删除图片组根节点时，会把对应子节点一起删除。

## 助手会话结构

助手会话保存在画布项目内：

```ts
type CanvasAssistantSession = {
  id: string;
  title: string;
  messages: CanvasAssistantMessage[];
  createdAt: string;
  updatedAt: string;
};
```

消息结构：

```ts
type CanvasAssistantMessage = {
  id: string;
  role: "user" | "assistant";
  mode: "ask" | "image";
  text: string;
  isLoading?: boolean;
  references?: CanvasAssistantReference[];
  images?: CanvasAssistantImage[];
};
```

图片引用和助手生成图片也遵循同一套图片存储规则：

- `dataUrl` 字段当前可能是 `blob:` URL，也可能是旧数据中的 `data:image/...`。
- `storageKey` 存在时，以 `storageKey` 为准读取图片 Blob。
- 发送到 AI 接口前，如果接口需要 base64，会通过 `imageToDataUrl` 临时把 Blob URL 转成 data URL。

## 图片写入流程

所有新增图片应通过 `uploadImage(input)` 写入：

1. 传入 `Blob` 或 data URL。
2. 内部转成 `Blob`。
3. 生成 `storageKey`，格式为 `image:<id>`。
4. 把 Blob 写入 `image_files`。
5. 创建 `blob:` URL，并缓存在内存 `objectUrls`。
6. 读取图片宽高，返回：

```ts
type UploadedImage = {
  url: string;
  storageKey: string;
  width: number;
  height: number;
  bytes: number;
  mimeType: string;
};
```

图片节点会通过 `imageMetadata(image)` 写入：

```ts
{
  content: image.url,
  storageKey: image.storageKey,
  status: "success",
  naturalWidth: image.width,
  naturalHeight: image.height,
  bytes: image.bytes,
  mimeType: image.mimeType
}
```

因此，`content` 只适合当前浏览器会话展示，不能作为长期文件标识；长期标识是 `storageKey`。

## 图片读取和旧数据迁移

打开画布时会执行图片补水：

- 如果图片节点有 `storageKey`，通过 `resolveImageUrl(storageKey, fallback)` 读取 Blob 并生成新的 `blob:` URL。
- 如果图片节点没有 `storageKey`，但 `content` 是旧的 `data:image/...`，会调用 `uploadImage(content)` 迁移到 `image_files`，并补上 `storageKey`。
- 助手消息里的引用图和生成图也会执行同类逻辑。

我的素材读取时也会做迁移：

- 有 `storageKey`：恢复 `coverUrl` 和 `data.dataUrl` 的可展示 URL。
- 无 `storageKey` 且保存了 base64：写入 `image_files`，然后更新素材里的 `storageKey`。

## 图片移除和清理

图片不是在删除节点时立即按节点逐张删除，而是做引用清理：

1. 删除节点、清空画布、删除画布、删除素材、删除助手会话时，会触发 `cleanupImages`。
2. `cleanupImages` 会收集当前仍被画布项目、素材和额外传入数据引用的所有 `storageKey`。
3. `cleanupUnusedImages` 遍历 `image_files` 中的全部图片。
4. 不在引用集合里的图片会被删除。
5. 删除时会同时 `URL.revokeObjectURL`，并从内存缓存 `objectUrls` 移除。

这套方式可以避免同一张图片被画布、素材或助手同时引用时误删。

## 图片高级操作快照

六项图片工具继续产出普通 `image` 节点，不覆盖原节点。`metadata.imageOperation` 保存操作 ID、kind、execution、源节点／存储键与参数快照；完整冻结输入和结果位于服务端 `image_operations`，模型执行关联现有 `canvas_image_tasks`。源身份是 `server:` 存储键，不是过期票据或 `blob:` 地址。

服务端事务确认操作与 Flow 后才应用衍生节点；切分需上传并完成确认后才插入结果。重新打开项目按操作记录恢复仍存在节点的状态，不插回已删除节点。复制／导出清除可控制原任务的 operation/task ID，保留来源显示快照；运行中副本明确为失败，不接管或重放原收费任务。独立 mask、参考和源图由操作引用保护，删除规则见[数据库结构](backend-database.md#image_operations)。

