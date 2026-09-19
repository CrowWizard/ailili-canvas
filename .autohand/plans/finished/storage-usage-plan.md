# 用户云存储用量与项目空间释放计划

## 1. 目标

登录用户可以：

1. 查看自己在服务端 MinIO/S3（ZS3 兼容）上占用的总空间。
2. 查看每个画布项目引用了多少空间、删除时真正能收回多少。
3. 删除项目时释放仅该项目使用的对象；另可清理没有任何引用的孤儿文件。

本计划作为审核和实施依据。实施前不改业务代码。

## 2. 实施边界

### 2.1 纳入

- 新增 `storage_object_refs` 引用表，不拆、不改 `canvas_projects.project_data`。
- 启动时全量重建引用（中转），之后保存/删除路径增量维护。
- 用户用量、分项目用量、独占可释放量查询接口。
- 删除画布时删除独占对象。
- 清理当前用户无引用对象。
- 画布列表、删除确认、账户入口展示用量。

### 2.2 不纳入

- 给 `storage_objects` 加 `project_id`（文件会被素材/其他项目共用）。
- 拆画布节点表、改项目 JSON 结构。
- 上传时把项目 ID 写入对象 key。
- ListBucket / 现有 `MeasureUserStorageProvider` 扫桶（不准，会算到别人）。
- 用户配额拦截、超限禁传。
- 恢复用户自建 S3/WebDAV。
- 未登录 localforage / `anonymous-*` 用量。
- 管理员整桶容量看板（现有未挂路由的 measure 先不动）。
- 删除项目但保留空画布、7 天回收站恢复媒体。
- 为只有 URL、没有 `storageKey` 的历史节点补索引。

## 3. 当前代码映射

| 能力 | 当前位置 | 计划动作 |
| --- | --- | --- |
| 对象索引 | `model/storage.go`、`repository/storage.go` | 保留；补按 `created_by` 聚合和批量删除 |
| 上传/删除对象 | `service/storage.go`、`handler/storage.go`、`router/router.go` | 删除对象逻辑复用；不在上传时写 ref |
| 画布保存/删除 | `service/canvas_project.go`、`repository/canvas_project.go` | 保存后覆盖项目 refs；删除时连带任务、独占对象 |
| 素材 | `service/user_data.go` `SaveCurrentUserAssetData` | 保存后按素材 ID 覆盖 `asset` refs |
| 生图/视频历史 | `service/generation_log.go` | 保存/软删后覆盖对应 log refs |
| 画布任务 | `model/canvas_image_task.go`、`canvas_audio_task.go` 及对应 service | 完成时写入 `storage_key` 对应 task ref；删除任务时去掉 ref |
| 前端抽 key | `web/src/app/(user)/canvas/utils/canvas-export.ts` `collectStorageKeys` | 后端用同等递归，只收 `server:` |
| 画布列表 | `web/src/app/(user)/canvas/page.tsx`、`canvas-project-card.tsx` | 卡片显示占用 |
| 删除确认 | `canvas-delete-projects-dialog.tsx` | 展示将释放字节 |
| 账户菜单 | `web/src/components/layout/user-status-actions.tsx` | 展示已用空间，打开用量明细 |
| 前端存储 API | `web/src/services/api/storage.ts` | 增加 usage / cleanup |
| AutoMigrate | `repository/db.go` | 加入新模型 |
| 启动 | `main.go` | listen 前跑一次全量重建 |
| 数据库文档 | `docs/backend/backend-database.md` | 实施时补表 |
| 待测试 | `docs/progress/pending-test.md` | 实施完成后写入可测项 |

## 4. 数据设计

### 4.1 `storage_object_refs`

新表，对象与业务的多对多。`canvas_projects` 仍只存完整 JSON。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `object_id` | string | `storage_objects.id`，联合主键 |
| `ref_type` | string | 联合主键 |
| `ref_id` | string | 联合主键，业务 ID |
| `user_id` | string | 冗余，按用户聚合 |

`ref_type` 只允许：

| 值 | 来源 | `ref_id` |
| --- | --- | --- |
| `project` | 未删除的 `canvas_projects.project_data` | 项目 ID |
| `asset` | `user_configs.asset_data` 里每条素材 | 素材 ID |
| `image_log` | `image_generation_logs.payload_json`（及尚未迁走的 `user_configs.image_history`） | 记录 ID |
| `video_log` | `video_generation_logs.payload_json` | 记录 ID |
| `canvas_image_task` | `canvas_image_tasks.storage_key` | 任务 ID |
| `canvas_audio_task` | `canvas_audio_tasks.storage_key` | 任务 ID |

索引：

- 主键 `(object_id, ref_type, ref_id)`
- `(user_id, ref_type, ref_id)` 项目用量
- `(user_id, object_id)` 独占判断

规则：

- 只收录 `storageKey` 形如 `server:<id>` 的对象；`image:` / 本地媒体 key 忽略。
- `object_id` 必须能在 `storage_objects` 找到，对不上的丢掉。
- 上传成功只写 `storage_objects`，不写 ref。被画布/素材/历史/任务引用后才入账。
- 同一对象在同一业务 ID 下只一行。
- 不把后台素材库 `assets` 表算进用户用量。

### 4.2 用量语义

- **用户总用量**：`SUM(storage_objects.bytes) WHERE created_by = 当前用户`。含孤儿，不含别人的对象。
- **项目引用量 `referencedBytes`**：该项目 refs join 对象 bytes（去重 object_id）。共用文件会在多个项目里重复出现，各项目相加可以大于总用量。
- **项目可释放量 `exclusiveBytes`**：该项目引用的对象中，没有任何其它 ref 的那些。删除项目真正能收回的量。
- **素材 / 历史**：按对应 `ref_type` 聚合。
- **孤儿**：`created_by = 当前用户` 且没有任何 ref。

### 4.3 抽取规则

Go 侧实现与前端 `collectStorageKeys` 同类的递归：

- 对象上若有字符串字段 `storageKey`，且以 `server:` 开头，取冒号后 ID。
- 数组/嵌套对象继续走。
- 任务表不走 JSON，直接读 `storage_key` 列。

## 5. 中转（全量重建）

没有独立 `cmd/`。做成 `service.RebuildStorageObjectRefs()`，`main.go` 在 `router.Run` 之前同步调用，避免 listen 后与保存并发。

按用户处理，每个 `(user_id, ref_type, ref_id)` **先删后插**，可重复跑：

1. `deleted_at = ''` 的画布项目 → `project`
2. `user_configs.asset_data` 每条素材 → `asset`
3. 未软删的生图/视频日志 → `image_log` / `video_log`；若 `image_history` 仍有内容也扫
4. 画布图片/音频任务的 `storage_key` → 对应 task 类型
5. 跳过 `created_by` 为 `anonymous-*` 的对象和没有登录用户 ID 的行

失败则启动失败（`log.Fatal`），避免带着空引用表对外服务。

保存路径上线后，重建是兜底，不是列表查询时扫 JSON。数据变大后再改为“仅空表时重建”；第一期每次启动全量即可。

## 6. 增量维护

统一函数：`ReplaceStorageObjectRefs(userID, refType, refID, objectIDs)`，事务内删除该业务旧 refs，插入仍存在的对象 ID。

| 动作 | 维护 |
| --- | --- |
| `SaveCurrentUserCanvasProject` / `SyncCurrentUserCanvasProjects` | 覆盖该项目 `project` refs |
| `DeleteCurrentUserCanvasProjects` | 见第 7 节，不在这里只软删 JSON |
| `SaveCurrentUserAssetData` | 以素材 ID 为 `ref_id`，整包覆盖该用户全部 `asset` refs（素材是一整份 JSON） |
| 生图/视频日志保存、软删 | 覆盖或删除对应 log refs |
| 画布任务完成且写入 `storage_key` | upsert 一条 task ref |
| 删除画布任务 | 删除对应 task refs |

漏写增量时，下次启动重建会补上。不能把列表接口做成现场扫 JSON。

## 7. 删除项目与释放空间

删除项目 = 释放该项目独占对象。不提供“只删文件、留空画布”。

`DeleteCurrentUserCanvasProjects` 在同一用户范围内按事务顺序：

1. 读取这些项目及其 `source_id` 对应画布任务的 object_id 集合。
2. 软删项目行（沿用现有 7 天 JSON 保留）。
3. 删除这些项目的 `project` refs，以及这些项目下的画布任务行和 task refs。前端现有 `deleteCanvasTasks` 并行调用须可重复执行，避免“任务 ref 还在所以文件删不掉”。
4. 对步骤 1 中的每个 `object_id`：若该对象已无任何 ref，且 `created_by` 为当前用户，则删 S3 对象再删 `storage_objects` 行（复用 `DeleteStorageObject`）。
5. 仍被素材、其他项目、历史引用的对象保留。

确认文案必须同时说明：将删除画布，并释放 `exclusiveBytes`；共用文件保留。

7 天定时物理删项目行只删 JSON，不再扫存储；文件在用户确认删除时已经释放。当前没有恢复画布入口，不保留媒体回收站。

孤儿清理接口：删除 `created_by = 当前用户` 且无 ref 的对象（S3 + 索引）。用于节点删了但项目还在、上传完成从未引用、历史删记录之后留下的文件。

## 8. 后端接口

均需登录。响应继续 `{ code, data, msg }`。不要把现有扫桶 measure 挂到用户路由。

### 8.1 `GET /api/v1/storage/usage`

```json
{
  "usedBytes": 0,
  "objectCount": 0,
  "projects": [
    {
      "id": "project-id",
      "referencedBytes": 0,
      "exclusiveBytes": 0,
      "objectCount": 0
    }
  ],
  "assets": { "bytes": 0, "objectCount": 0 },
  "history": { "bytes": 0, "objectCount": 0 },
  "orphans": { "bytes": 0, "objectCount": 0 }
}
```

`history` 为 image_log + video_log 去重后合计。项目标题前端已有，接口不回。未启用服务端存储时 `usedBytes` 为 0，不报错。

### 8.2 `POST /api/v1/storage/cleanup`

清理当前用户孤儿对象。返回 `{ deletedCount, deletedBytes }`。

项目删除仍走 `POST /api/v1/canvas/projects/delete`，不新增单独的按项目释放接口。

repository 需要补：

- `SumStorageBytesByCreator(userID)`
- `ListStorageRefsUsage(userID)`
- `ReplaceStorageObjectRefs(...)`
- `DeleteStorageObjectRefs(...)`
- `ListUnreferencedStorageObjectIDs(userID)`
- 按 ID 批量取对象以便删 S3

## 9. 前端

只对已登录且会走服务端存储的用户展示。文案中文。颜色走现有 `canvasThemes` / 全局 token，不写死黑白。

### 9.1 画布列表

- `CanvasProjectCard` 副标题现为「N 个节点 · M 条连线」，追加「· xx MB」（用该项目 `exclusiveBytes`，没有则为 0）。
- 列表加载后拉一次 usage，按项目 ID 合并；不把 bytes 塞进 canvas store。
- 删除确认：`将删除 N 个画布，并释放约 xx MB 仅这些画布使用的云存储文件。仍被素材或其他画布引用的文件会保留。`

### 9.2 账户菜单

- 在用户名下增加一行「云存储 1.2 GB」，只读展示总用量。
- 点击打开用量明细弹层（不要新页面）：总用量、各项目可释放量、素材、生成历史、可清理孤儿、清理按钮。
- 未登录不显示。

### 9.3 API

`web/src/services/api/storage.ts` 增加 `getStorageUsage`、`cleanupStorageOrphans`。格式化字节用现有或就近的小函数，不新增工具库。

## 10. 实施阶段

### 阶段 A：表、抽取、中转

- `model.StorageObjectRef`
- AutoMigrate
- 抽取 `server:` ID
- `ReplaceStorageObjectRefs`
- `RebuildStorageObjectRefs` 并接入 `main.go`
- 更新 `docs/backend/backend-database.md` 的表清单和字段说明

### 阶段 B：增量维护与删除释放

- 项目保存/同步/删除
- 素材保存
- 生成日志保存/软删
- 画布任务完成/删除
- 删除项目时删独占对象

### 阶段 C：用量接口

- `GET /api/v1/storage/usage`
- `POST /api/v1/storage/cleanup`
- handler / router

### 阶段 D：前端

- storage API
- 画布卡片与删除确认
- 账户菜单与明细弹层
- 清理孤儿

### 阶段 E：文档

- `docs/progress/pending-test.md` 写入可测项
- 确认 `docs/progress/todo.md`：本功能从待办移走，无其它文档承诺变化则不改 `features.md`

阶段 A 可先于 B；C 依赖 A+B 的数据正确；D 依赖 C。

## 11. 验收标准

- 登录用户能看到自己的 MinIO/S3 总用量，数字来自 `storage_objects.created_by`，不是整桶 List。
- 项目卡片显示该项目可释放量；两个项目共用同一 `server:` 文件时，两边引用量都计入，可释放量两边都不计入（或只在删光其它引用后计入）。
- 文件同时在项目和「我的素材」时，删项目不删该文件，总用量只下降该项目的独占部分。
- 删除项目后：项目 JSON 软删、独占对象从 S3 和索引消失、refs 删除；素材仍在的文件还在。
- 清理孤儿只删无 ref 且属于自己的对象。
- 未登录界面不出现云存储用量。
- 启动重建可重复，不复制 ref 行，不改 `project_data`。
- 只有 URL、没有 `storageKey` 的节点本版本可以不计用量。
- 响应结构仍为 `{ code, data, msg }`。
- 不把密钥或 bucket 列表下发浏览器。

## 12. 风险

- 画布保存频繁，每次覆盖 refs 必须按项目局部替换，禁止全用户删光再写。
- 前端删除项目与删除任务目前并行，释放必须以后端事务为准。
- 多图任务目前只留第一张 `storageKey`，其余对象会进孤儿，清理孤儿时会被删。这是现有索引缺陷，本计划不修生成链路，但 cleanup 会暴露它。
- 启动全量重建会拉长启动时间；第一期可接受，变慢再改为条件执行。
- `user_configs.asset_data` / 历史 JSON 很大时抽取要流式或一次 Unmarshal，不要在 handler 里重复扫。

## 13. 完成定义

- 表、中转、增量、删除释放、用量/清理接口、画布与账户 UI 按上线范围做完。
- 数据库文档和待测试文档已按实际变更更新。
- 未登录本地画布行为不变。
