# 图片节点高级功能实现指南

> **状态：历史参考指南，已由本项目的[实施计划](image-node-advanced-features-plan.md)取代并归档。** 本文是基于 TapCanvas 的通用迁移方案，不是当前项目实现规格。项目实际决策以归档实施计划、当前代码和[待测试清单](../../../docs/progress/pending-test.md#图片节点高级功能已部署待完整验收)为准：高清采用默认图片模型的生成式增强，不承诺固定 2×／4×；元素编辑采用手动选区，不提供点选分割。文中旧模型、API、组件和数据结构示例仅作历史背景。

本文基于 TapCanvas 当前图片节点实现，提炼出可迁移到 React/TypeScript 项目的工程方案。覆盖：**多角度、打光、九宫格、高清、元素编辑、宫格切分**。

本文不绑定 React Flow、Mantine 或某个图像模型。它们可替换为任意画布框架、组件库和图片编辑服务，但以下约束不能省略：

- 每项操作必须有已存在的、可访问的真实源图片 URL。
- 模型生成与编辑必须创建衍生资产，不能覆盖源资产。
- 每个衍生结果都必须记录输入、参数、执行状态和来源关系。
- 本地像素变换与模型推理必须分开实现和标记。

## 1. 目标、边界与分类

| 功能 | 类型 | 是否需要模型 | 结果 |
| --- | --- | --- | --- |
| 多角度 | 图像重构 | 是 | 指定机位的新图 |
| 打光 | 图像编辑 | 是 | 指定光照的新图 |
| 九宫格 | 预设图像生成 | 是 | 九宫格或设定图 |
| 高清 | 图像放大 | 是 | 2× 或 4× 高清图 |
| 元素编辑 | 掩码图像编辑 | 是 | 修改或移动元素后的新图 |
| 宫格切分 | 本地像素变换 | 否，可选后续高清 | 每个选中格子的独立图 |

### 1.1 不要把“预览”误认为“生成”

多角度和打光界面的即时视觉反馈，只是浏览器端预览。它可以用 CSS、Canvas 或 WebGL 模拟，目的是让用户选择参数。真正改变像素并产出资产的步骤必须由图片编辑模型完成。

同样，宫格切分是确定性的本地动作，可以直接用 Canvas API 得到准确像素结果，不应提交给图像模型。

## 2. 推荐架构

```mermaid
flowchart LR
  UI[工具栏菜单] --> State[编辑器局部状态]
  State --> Validate[源图与参数校验]
  Validate --> Spec[操作契约]
  Spec --> Draft[创建衍生任务]
  Draft --> Run[任务执行器]
  Run --> Asset[托管结果资产]
  Asset --> Result[回写结果节点]
  Draft --> Lineage[来源连线与血缘]
```

职责必须拆开：

1. **工具栏层**：只声明动作、菜单项、禁用与加载状态，不处理模型调用。
2. **编辑器层**：只收集可校验的输入，例如角度、灯光、比例、蒙版和选择区域。
3. **操作契约层**：把用户输入转为可持久化的 `ImageOperationSpec`。
4. **编排层**：创建衍生任务或衍生节点，保留源图关系。
5. **执行层**：调用模型服务、轮询或订阅任务状态、写入结果。
6. **资产层**：上传源图、蒙版和结果，返回稳定 URL 与资产 ID。

### 2.1 为什么要创建衍生节点

直接把新 URL 覆盖在当前图片上会丢失：原图、操作参数、审计记录、再次编辑的来源以及可复用的画布血缘。正确模型是一个有向无环图：

```mermaid
flowchart LR
  A[源图片资产] --> B[图片操作任务]
  B --> C[衍生图片资产]
  C --> D[下一次编辑]
```

即使不使用画布，也应存储 `sourceAssetId` 或 `parentAssetId`，保证版本可追溯。

## 3. 最小数据契约

下面是框架无关的 TypeScript 类型。生产项目可将它们放进共享 schema 包，并在客户端和服务端同时校验。

```ts
export type ImageOperationKind =
  | 'camera_reframe'
  | 'lighting_edit'
  | 'multi_camera_grid'
  | 'upscale'
  | 'element_edit'
  | 'grid_split'

export type ImageExecution = 'image-edit' | 'local-transform'
export type ImageOperationStatus = 'queued' | 'running' | 'succeeded' | 'failed'

export type ImageAsset = Readonly<{
  id: string
  url: string
  mimeType: string
  width?: number
  height?: number
}>

export type ImageOperationSpec = Readonly<{
  id: string
  kind: ImageOperationKind
  execution: ImageExecution
  sourceAsset: ImageAsset
  sourceRevision: number
  inputs?: readonly ImageAsset[]
  parameters: Record<string, unknown>
  output: Readonly<{ mediaType: 'image'; count: number }>
  createdAt: string
}>

export type ImageOperationState = Readonly<{
  status: ImageOperationStatus
  attempt: number
  progress: number
  startedAt?: string
  finishedAt?: string
  resultAssets?: readonly ImageAsset[]
  error?: Readonly<{ code: string; message: string; retryable: boolean }>
}>
```

### 3.1 统一操作创建函数

所有功能都应通过一个构造函数生成契约，而不是在各个 UI 回调中随意拼接对象。

```ts
export function createImageOperation(input: Omit<ImageOperationSpec, 'id' | 'createdAt'>): ImageOperationSpec {
  if (!input.sourceAsset.url.trim()) {
    throw new Error('图片操作需要真实的源图片 URL')
  }

  return {
    ...input,
    id: crypto.randomUUID(),
    createdAt: new Date().toISOString(),
  }
}
```

### 3.2 统一执行接口

```ts
export type CreateDerivativeInput = Readonly<{
  operation: ImageOperationSpec
  prompt: string
  model: string
}>

export interface ImageOperationRuntime {
  createQueuedDerivative(input: CreateDerivativeInput): Promise<{ operationId: string }>
  execute(operationId: string): Promise<void>
  uploadImage(blob: Blob, label: string): Promise<ImageAsset>
}
```

对于画布，`createQueuedDerivative` 还应创建节点、布置坐标并连接源节点。对于普通应用，它可以创建数据库记录和任务队列消息。

## 4. 共同的执行生命周期

所有需要模型的能力应使用同一个生命周期：

```mermaid
stateDiagram-v2
  [*] --> Queued
  Queued --> Running: worker accepts task
  Running --> Succeeded: hosted result returned
  Running --> Failed: explicit provider failure
  Failed --> Queued: user retries
  Succeeded --> [*]
```

建议的执行步骤：

1. 校验源图 URL、权限、模型可用性和参数边界。
2. 构造 `ImageOperationSpec`。
3. 创建 `queued` 衍生任务，不覆盖源图。
4. 使用源图与必要附加资产调用图片编辑模型。
5. 轮询、SSE 或 webhook 获取最终状态。
6. 把结果上传或确认已托管，取得稳定 URL。
7. 写入 `resultAssets`、状态、完成时间与错误信息。
8. 失败时保留失败任务、输入和错误，不进行静默降级。

## 5. 多角度

### 5.1 功能定义

多角度不是把二维图像做 CSS 旋转。它是让模型基于源图，重新生成一个满足指定摄影机方向、俯仰、视野和距离的新画面。

### 5.2 输入与参数

```ts
export type CameraControl = Readonly<{
  enabled: boolean
  presetId?: string
  azimuthDeg: number       // [0, 360)
  elevationDeg: number     // 建议 [-45, 45]
  fovDeg: number           // 建议 [28, 110]
  distance: number         // 建议 [0.7, 3.8]
  prompt?: string
}>
```

UI 应提供：

- 常用机位预设，例如正面、左侧、右侧、俯拍、仰拍。
- 环绕角度（azimuth）、垂直角度（elevation）、远近或 FOV。
- 拖拽预览区修改环绕/俯仰，滚轮修改远近。
- 用户补充的机位意图文本。

TapCanvas 的 `ImageViewEditor.tsx` 使用归一化的摄影机控制，预览区通过 CSS 透视变换进行反馈；最终调用时不把 CSS 结果当作输出，而是把参数交给模型。

### 5.3 操作契约与 Prompt

```ts
const operation = createImageOperation({
  kind: 'camera_reframe',
  execution: 'image-edit',
  sourceAsset,
  sourceRevision,
  parameters: { camera },
  output: { mediaType: 'image', count: 1 },
})

const prompt = [
  '根据参考图重新生成同一场景的单张图像。',
  '保持人物身份、服装、物体、场景布局、材质和光照逻辑一致。',
  `摄影机环绕角：${camera.azimuthDeg}°。`,
  `俯仰角：${camera.elevationDeg}°。`,
  `视野角：${camera.fovDeg}°。`,
  camera.prompt?.trim() ? `补充要求：${camera.prompt.trim()}` : '',
].filter(Boolean).join('\n')
```

模型服务需要接收：

```ts
{
  model,
  prompt,
  referenceImages: [sourceAsset.url],
  operation: 'camera_reframe',
  operationSpec: operation,
}
```

### 5.4 必须处理的限制

- 单张图没有真实三维几何。大角度转向可能出现臆造区域、身份漂移或透视错误。
- 预览只能表达意图，不能承诺最终像素结果。
- 如果需要稳定多视角资产，应使用多图、深度、3D 重建或专门的多视图模型，而非普通图片编辑模型。

## 6. 打光

### 6.1 功能定义

打光基于同一画面重新生成光照，不应改变人物身份、场景构图和物体位置。局部 UI 预览可用径向渐变模拟，但最终交付依赖模型编辑。

### 6.2 参数模型

```ts
export type LightSlot = Readonly<{
  enabled: boolean
  azimuthDeg: number
  elevationDeg: number
  intensity: number        // [0, 100]
  colorHex: string
}>

export type LightingRig = Readonly<{
  main: LightSlot
  fill: LightSlot
  smartPrompt?: string
  referenceImageUrl?: string
}>
```

推荐预设：

- 主光：前方、左前、右前、侧光、逆光、高位、低位。
- 补光/轮廓光：左后、右后、正后、高后。
- 亮度离散档位：暗调、柔和、均衡、明亮、过曝。

将连续滑杆的值转换到有限离散档位，有利于稳定地映射到模型参数和业务统计。

### 6.3 操作契约与 Prompt

```ts
const operation = createImageOperation({
  kind: 'lighting_edit',
  execution: 'image-edit',
  sourceAsset,
  sourceRevision,
  parameters: { lightingRig },
  output: { mediaType: 'image', count: 1 },
})

const prompt = [
  '仅调整参考图的摄影棚光照。',
  '严格保持人物身份、姿态、构图、物体位置、场景内容和镜头机位不变。',
  `主光方位 ${lightingRig.main.azimuthDeg}°，高度 ${lightingRig.main.elevationDeg}°，强度 ${lightingRig.main.intensity}。`,
  lightingRig.fill.enabled
    ? `补光方位 ${lightingRig.fill.azimuthDeg}°，高度 ${lightingRig.fill.elevationDeg}°，强度 ${lightingRig.fill.intensity}。`
    : '',
  lightingRig.smartPrompt?.trim() ? `额外光影要求：${lightingRig.smartPrompt.trim()}` : '',
].filter(Boolean).join('\n')
```

如果允许用户上传打光参考图，先校验文件类型、大小、登录用户所有权，再上传为受控资产。参考图 URL 应以附加输入资产记录在 `operation.inputs`，不能只写入 prompt。

### 6.4 浏览器端预览

可使用下列思路模拟光源位置，注意这只是预览：

```ts
function lightPreviewStyle(light: LightSlot): React.CSSProperties {
  const x = 50 + Math.sin(light.azimuthDeg * Math.PI / 180) * 26
  const y = 50 - light.elevationDeg * 0.45
  const alpha = Math.round(Math.max(0.12, Math.min(0.72, light.intensity / 100)) * 255)
  const alphaHex = alpha.toString(16).padStart(2, '0')

  return {
    background: `radial-gradient(circle at ${x}% ${y}%, ${light.colorHex}${alphaHex}, transparent 42%)`,
    mixBlendMode: 'screen',
  }
}
```

## 7. 九宫格

### 7.1 核心原则：预设数据与执行逻辑分离

九宫格不是单一功能，而是“一个源图 + 一组结构化预设”的入口。不要为每个预设写一个独立按钮处理函数。

```ts
export type ImagePreset = Readonly<{
  key: string
  label: string
  description: string
  prompt: string
  kind: ImageOperationKind
  execution: 'image-edit'
  parameters: Record<string, unknown>
  output: Readonly<{ mediaType: 'image'; count: number; grid?: { rows: number; cols: number } }>
}>

const presets: readonly ImagePreset[] = [
  {
    key: 'multi-camera-9',
    label: '多机位九宫格',
    description: '同一场景的九个空间一致机位',
    kind: 'multi_camera_grid',
    execution: 'image-edit',
    parameters: { grid: { rows: 3, cols: 3 }, cameraCount: 9, preserveSpatialLayout: true },
    output: { mediaType: 'image', count: 1, grid: { rows: 3, cols: 3 } },
    prompt: '基于参考图生成九宫格多机位图。每格摄影机角度不同，但人物、服装、道具、场景布局和光照必须一致。',
  },
]
```

### 7.2 用户流程

```mermaid
sequenceDiagram
  participant U as 用户
  participant M as 菜单
  participant C as 确认栏
  participant R as 任务运行时
  participant P as 图片模型
  U->>M: 选择预设
  M->>C: 展示名称与成本
  U->>C: 确认生成
  C->>R: 创建 queued 衍生任务
  R->>P: 源图 + prompt + 操作参数
  P-->>R: 托管结果或任务 ID
  R-->>U: 衍生图片结果
```

确认步骤很重要。它应展示预设名称、输入图、预计成本和提交按钮，避免悬停菜单直接触发计费模型调用。

### 7.3 生成实现

```ts
async function runPreset(sourceAsset: ImageAsset, preset: ImagePreset, model: string) {
  const operation = createImageOperation({
    kind: preset.kind,
    execution: preset.execution,
    sourceAsset,
    sourceRevision: 1,
    parameters: preset.parameters,
    output: preset.output,
  })

  const task = await runtime.createQueuedDerivative({
    operation,
    model,
    prompt: preset.prompt,
  })
  await runtime.execute(task.operationId)
}
```

模型提示词不能只写“生成九宫格”。必须写明：格数、连续性、不重复机位、身份保持、构图/空间关系保持，以及每格是否为独立完整构图。

## 8. 高清

### 8.1 UI 与数据

高清面板只需选择倍数，例如 `2×`、`4×`。它不应该在浏览器端把 `<img>` 放大后当作真实高清结果。

```ts
export type UpscaleParameters = Readonly<{
  scale: 2 | 4
  preserveComposition: true
  preserveText: boolean
}>
```

### 8.2 任务创建

```ts
const parameters: UpscaleParameters = {
  scale: 2,
  preserveComposition: true,
  preserveText: true,
}

const operation = createImageOperation({
  kind: 'upscale',
  execution: 'image-edit',
  sourceAsset,
  sourceRevision,
  parameters,
  output: { mediaType: 'image', count: 1 },
})

const prompt = `将参考图进行 ${parameters.scale} 倍高清放大。保持构图、主体、文字和颜色不变；恢复真实边缘与材质细节，不增加无关元素。`
```

### 8.3 必须校验

- 源图是否存在、是否可下载、是否属于当前用户。
- 模型是否明确支持 image-to-image upscale。
- 放大倍数是否是模型实际支持的值。
- 是否超出供应商允许的输出边长或像素数。
- 任务完成后是否拿到真实结果 URL，而不是只有任务成功文本。

## 9. 元素编辑

### 9.1 功能模型

元素编辑由两部分组成：**选择对象**和**提交编辑**。选择工具可以是点选分割、矩形框选、笔刷选择；提交动作可以是修改或移动。

```ts
export type NormalizedPoint = Readonly<{ x: number; y: number }>

export type ElementSelection =
  | Readonly<{ kind: 'segment'; point: NormalizedPoint; label: string }>
  | Readonly<{ kind: 'rect'; start: NormalizedPoint; end: NormalizedPoint }>
  | Readonly<{ kind: 'stroke'; points: readonly NormalizedPoint[] }>

export type ElementEditInput = Readonly<{
  action: 'modify' | 'move'
  selections: readonly ElementSelection[]
  label: string
  instruction: string
  moveTarget: NormalizedPoint | null
}>
```

所有坐标必须存储为 `[0, 1]` 归一化坐标。不要存 CSS 像素，因为图片显示尺寸会随缩放、响应式布局和设备像素比变化。

### 9.2 点选分割

点选流程：

1. 图片加载后，在浏览器端预加载对象检测与分割模型，或调用后端检测服务。
2. 用户点击图片，得到归一化点。
3. 用点击点和候选对象执行分割，得到对象标签、边界框和前景蒙版。
4. 将分割结果加入 `selections`，并作为编辑蒙版的一部分。

若分割失败，必须返回明确错误。不要把整个图片作为默认选区，因为那会让“元素编辑”退化成不可控的整图重绘。

### 9.3 从选择导出蒙版

为了让模型精确理解选区，生成 PNG 蒙版。推荐约定：白色表示保留，透明/黑色表示可编辑区域，但最终以模型 API 的 mask 语义为准。

```ts
async function exportMask(source: Blob, selections: readonly ElementSelection[]): Promise<Blob> {
  const bitmap = await createImageBitmap(source)
  try {
    const canvas = document.createElement('canvas')
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas context unavailable')

    context.fillStyle = '#ffffff'
    context.fillRect(0, 0, bitmap.width, bitmap.height)
    context.globalCompositeOperation = 'destination-out'
    context.fillStyle = '#000000'
    context.strokeStyle = '#000000'
    context.lineCap = 'round'
    context.lineJoin = 'round'

    for (const selection of selections) {
      if (selection.kind === 'rect') {
        const x = Math.min(selection.start.x, selection.end.x) * bitmap.width
        const y = Math.min(selection.start.y, selection.end.y) * bitmap.height
        const width = Math.abs(selection.start.x - selection.end.x) * bitmap.width
        const height = Math.abs(selection.start.y - selection.end.y) * bitmap.height
        context.clearRect(x, y, width, height)
      }

      if (selection.kind === 'stroke' && selection.points.length > 1) {
        context.beginPath()
        selection.points.forEach((point, index) => {
          const x = point.x * bitmap.width
          const y = point.y * bitmap.height
          if (index === 0) context.moveTo(x, y)
          else context.lineTo(x, y)
        })
        context.lineWidth = Math.max(12, Math.min(bitmap.width, bitmap.height) * 0.045)
        context.stroke()
      }
    }

    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error('Mask encoding failed')), 'image/png')
    })
  } finally {
    bitmap.close()
  }
}
```

### 9.4 修改与移动 Prompt

```ts
function buildElementEditPrompt(input: ElementEditInput): string {
  const shared = [
    '这是一次基于可见编辑蒙版的精确图像元素编辑。',
    `只允许修改标记区域中的“${input.label || '已选对象'}”及其必须补全的遮挡区域。`,
    '最终图像中不得保留任何蒙版、标记点、边框或辅助线。',
    '未选区域的构图、人物身份、材质、光线、颜色和清晰度必须保持不变。',
  ]

  if (input.action === 'move') {
    if (!input.moveTarget) throw new Error('移动元素需要目标位置')
    return [...shared, `将对象移动到目标点 (${input.moveTarget.x}, ${input.moveTarget.y})，保持尺寸、朝向和透视关系，并自然补全原位置背景与接触阴影。`].join('\n')
  }

  if (!input.instruction.trim()) throw new Error('修改元素需要明确指令')
  return [...shared, `修改要求：${input.instruction.trim()}`].join('\n')
}
```

### 9.5 提交顺序

1. 从源图片生成固定尺寸 PNG，避免 JPEG、EXIF 旋转或不同尺寸导致 mask 对不齐。
2. 上传源 PNG 与蒙版 PNG，获得两个受控资产 URL。
3. 将两者写入 `ImageOperationSpec.inputs`。
4. 创建 `element_edit` 衍生任务。
5. 调用模型的 image-edit/inpaint 接口。

永远不要只把蒙版绘制到 UI 上再调用模型。模型必须获得同尺寸的源图和蒙版文件。

## 10. 宫格切分

### 10.1 这是确定性本地功能

宫格切分只需精确裁剪像素。正确流程是：下载源图 Blob，解码为 `ImageBitmap`，按整数像素边界绘制到 Canvas，导出每格 Blob，再上传为独立资产。

### 10.2 像素边界算法

不能简单用 `width / cols` 后取整，否则会出现 1 像素重叠、间隙或最后一格尺寸不一致。应对每个边界单独舍入：

```ts
export function gridCellBounds(input: {
  index: number
  cols: number
  rows: number
  width: number
  height: number
}): { x: number; y: number; width: number; height: number } {
  const col = input.index % input.cols
  const row = Math.floor(input.index / input.cols)
  if (row >= input.rows) throw new Error('Grid cell index is out of bounds')

  const x0 = Math.round((col * input.width) / input.cols)
  const x1 = Math.round(((col + 1) * input.width) / input.cols)
  const y0 = Math.round((row * input.height) / input.rows)
  const y1 = Math.round(((row + 1) * input.height) / input.rows)

  return { x: x0, y: y0, width: x1 - x0, height: y1 - y0 }
}
```

### 10.3 切图函数

```ts
export async function cropGridCell(source: Blob, rows: number, cols: number, index: number): Promise<Blob> {
  const bitmap = await createImageBitmap(source)
  try {
    const rect = gridCellBounds({
      index,
      rows,
      cols,
      width: bitmap.width,
      height: bitmap.height,
    })
    const canvas = document.createElement('canvas')
    canvas.width = rect.width
    canvas.height = rect.height
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas context unavailable')

    context.drawImage(bitmap, rect.x, rect.y, rect.width, rect.height, 0, 0, rect.width, rect.height)
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error('Grid cell encoding failed')), 'image/png')
    })
  } finally {
    bitmap.close()
  }
}
```

### 10.4 交互模型

推荐支持：

- 2×2、3×3、4×4、5×5 固定布局。
- 最高行/列受限的自定义布局。
- 点击选中单格，`Shift` 多选。
- 预览缩放，但选择仍以格子索引为准。
- “创建图片节点”与“生成高清图片”两项独立动作。

### 10.5 输出与可选高清

创建普通切片时，使用本地操作：

```ts
const operation = createImageOperation({
  kind: 'grid_split',
  execution: 'local-transform',
  sourceAsset,
  sourceRevision,
  parameters: { rows, cols, cell: { row, col }, selectedCellCount },
  output: { mediaType: 'image', count: 1 },
})
```

流程：

1. 对每个选中格调用 `cropGridCell`。
2. 上传 Blob，得到切片资产。
3. 创建一条已完成的衍生记录。
4. 建立源图到每个切片的血缘关系。
5. 多张切片可以在画布中组成组，但分组不应影响资产独立性。

“生成高清图片”应先执行相同的本地裁剪和上传，再为每一张切片创建 `upscale` 模型任务。不能对完整源图放大后再假装得到了每格的独立高清图。

## 11. 服务端接口建议

避免让浏览器直接携带供应商密钥调用模型。客户端只提交当前用户授权范围内的资产 ID、操作契约和模型 ID。

```ts
POST /api/image-operations
{
  "operation": { "...": "ImageOperationSpec" },
  "model": "image-edit-model",
  "prompt": "..."
}

GET /api/image-operations/:id
{
  "state": { "...": "ImageOperationState" }
}
```

服务端必须：

- 从认证上下文读取用户 ID，不信任客户端传入的 owner ID。
- 校验源资产、蒙版、参考图均属于当前用户或当前项目。
- 校验模型的能力、输入数量、图片尺寸和输出限制。
- 将 provider 原始错误规范化为可读的 `code`、`message` 与 `retryable`。
- 只在取得真实结果资产 URL 后把任务标记为成功。

## 12. TapCanvas 代码映射

以下文件是当前项目中的实现证据和迁移参考：

| 能力 | 主要实现文件 | 职责 |
| --- | --- | --- |
| 菜单与编排 | `apps/web/src/canvas/nodes/TaskNode.tsx` | 动态工具栏动作、编辑器状态、创建节点、连线、DAG 启动、结果回写 |
| 工具栏 | `apps/web/src/canvas/nodes/taskNode/components/TopToolbar.tsx` | 普通按钮、悬停菜单、二级 Popover、视口防溢出 |
| 多角度、打光 UI | `apps/web/src/canvas/nodes/taskNode/ImageViewEditor.tsx` | 摄影机/光照参数、预览、上传参考图、提交 |
| 光照参数 | `apps/web/src/canvas/nodes/taskNode/imageViewEditorContract.ts` | 方位预设、亮度离散化、模型参数映射 |
| 九宫格预设 | `apps/web/src/canvas/nodes/taskNode/libTvImagePresets.ts` | 预设清单、Prompt、展示分组 |
| 九宫格操作定义 | `apps/web/src/canvas/nodes/taskNode/imageOperationFactory.ts` | 预设到结构化操作契约的映射 |
| 高清 UI | `apps/web/src/canvas/nodes/taskNode/HdUpscalePanel.tsx` | 2×/4× 选择与提交 |
| 元素编辑 UI | `apps/web/src/canvas/nodes/taskNode/ElementEditEditor.tsx` | 点选分割、框选、笔刷、蒙版生成、移动目标 |
| 宫格切分 UI | `apps/web/src/canvas/nodes/taskNode/components/GridSplitView.tsx` | 格子选择、批量选择、创建与高清入口 |
| 宫格像素切图 | `apps/web/src/utils/imageGridSlicer.ts` | 精确边界计算、Blob 解码、Canvas 切片、URL 回收 |

## 13. 测试与验收清单

### 单元测试

- `gridCellBounds`：奇数尺寸、非正方形图、2×2 到 5×5、边界格必须无空隙和越界。
- 摄影机和灯光参数：边界 clamp、预设映射、离散亮度映射。
- `ImageOperationSpec`：没有源 URL、未知操作类型、无效输出数量必须失败。
- 元素编辑：归一化坐标、空选择、移动未给目标点、修改未给指令必须失败。
- 预设：每个展示预设必须有操作定义、Prompt、输出规格。

### 集成测试

- 任何模型功能都创建衍生记录，源图 URL 不变。
- 任务失败会保留失败状态和错误，且不会产生伪造结果 URL。
- 元素编辑提交时源图与蒙版尺寸一致。
- 宫格多选输出与每个选中索引一一对应。
- 宫格高清先有切片资产，再创建每个切片的高清任务。
- 跨用户尝试引用资产必须被服务端拒绝。

### 手工验收

- 在小屏幕和节点靠近视口边缘时，工具栏和子菜单仍可见。
- 编辑器打开时画布拖拽不会干扰蒙版、机位和灯光交互。
- 图片加载、上传、模型执行失败都有可读错误信息。
- 反复执行同一功能不会覆盖或删除之前的成功资产。

## 14. 迁移顺序

按以下顺序实施，风险最低：

1. 建立资产托管、用户隔离和统一 `ImageOperationSpec`。
2. 先实现宫格切分，因为它不依赖模型且能验证资产、血缘和 UI 流程。
3. 实现高清，验证队列、状态机、模型任务和结果回写。
4. 实现九宫格预设，验证数据驱动的生成入口和确认流程。
5. 实现元素编辑，补齐蒙版资产与图片编辑接口。
6. 最后实现多角度和打光，因为它们需要参数化预览和对模型稳定性的评估。

这样可以先建立可验证的资产与任务基础，再叠加依赖模型语义的高级编辑能力。
