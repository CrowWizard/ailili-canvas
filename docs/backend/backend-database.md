---
title: 数据库说明
description: 当前后端主要数据表与字段说明
---

# 数据库说明

本文档只记录后端当前已经使用的主要数据表。

## 数据库

后端使用 GORM 管理数据库连接和表结构迁移。

当前 PostgreSQL 专用构建使用：

- `postgresql`

当前启动时执行 `AutoMigrate`，自动维护以下表：

- `users`
- `credit_logs`
- `prompts`
- `assets`
- `settings`
- `video_tasks`
- `video_generation_logs`
- `image_generation_logs`
- `canvas_image_tasks`
- `canvas_audio_tasks`
- `canvas_projects`
- `flows`
- `flow_versions`
- `user_configs`
- `storage_objects`
- `storage_object_refs`
- `pending_storage_uploads`
- `ai_models`
- `user_ai_models`
- `agent_skills`
- `agent_skill_files`
- `canvas_assistant_sessions`
- `canvas_agent_runs`
- `canvas_agent_events`
- `canvas_agent_guests`
- `canvas_agent_workspaces`

后续新增表时再同步补充本文档，未实际使用的规划表不提前写入。

### canvas_projects

画布项目元数据和工作区状态。当前项目的 Flow 不再作为完整 `project_data` 的长期事实源。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 所属用户，与 `id` 组成复合主键 |
| `id` | string | 画布项目 ID |
| `title` | string | 项目标题 |
| `workspace_data` | text | UI 状态和 Agent 配置 JSON；Agent 会话消息以 `canvas_assistant_sessions` 为事实源 |
| `created_at` / `updated_at` | string | 项目时间 |
| `deleted_at` | string | 软删除时间 |

`project_data` 是旧版本迁移遗留列。启动时会从其中提取 Flow 和工作区数据；新保存路径不再写入该列。

### flows

当前可编辑 Flow。一个用户项目当前对应一个 Flow，节点和连线仍保存在 `data` JSON 中，不拆成节点表。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | Flow 主键 |
| `user_id` | string | 所属用户 |
| `project_id` | string | 所属画布项目 |
| `name` | string | Flow 名称 |
| `data` | text | `nodes`、`connections` 和 Flow 配置 JSON |
| `revision` | number | 当前乐观锁版本 |
| `created_at` / `updated_at` | string | Flow 时间 |

唯一约束：`(user_id, project_id)`。

### flow_versions

重要 Flow 版本的不可变快照。自动保存只更新 `flows.data` 和 `revision`，不会默认创建历史行。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 版本主键 |
| `flow_id` | string | 所属 Flow |
| `revision` | number | 对应 Flow revision |
| `data` | text | 仅 Flow JSON，不含视口、侧栏和聊天会话 |
| `created_by` | string | 创建用户 |
| `change_type` | string | `manual`、`publish`、`execution`、`checkpoint`、`restore` 等 |
| `created_at` | string | 创建时间 |

唯一约束：`(flow_id, revision)`。

### pending_storage_uploads

浏览器已获得 MinIO/S3 直传签名、但尚未调用完成登记接口的临时上传记录。过期后，后台任务会先删除对应对象，成功后再删除记录，避免产生无数据库引用的孤儿对象；删除对象失败时保留记录以便后续重试。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 直传对象 ID，主键 |
| `object_key` | string | MinIO/S3 Object Key，唯一索引 |
| `created_by` | string | 请求签名的用户 ID，索引 |
| `expires_at` | string | 上传完成有效期，索引 |
| `created_at` | string | 记录创建时间 |

### ai_models / user_ai_models

管理员维护全局 AI 模型，所有已登录账号直接使用其中已启用的模型，无需逐用户授权。现有 `user_ai_models` 表仅保存文本、图片、视频、音频四类个人默认模型选择，不保存 `is_enabled` 或授权状态；新注册用户没有该表记录也能查询和使用全局已启用模型。

`ai_models.id` 是服务端生成的数据库主键，编辑时保持不变；`model_id` 对应 API 的 `modelId`，是发送给上游的调用名称，具有数据库唯一索引且不能为空。后台编辑允许修改 `modelId`，保存时仍按原 `id` 更新并保留创建时间；重复名称会被拒绝。个人默认模型通过 `ai_model_id` 关联主键，修改调用名称不改变该关联。后台渠道的可用模型名称需与新的 `modelId` 一致。

### agent_skills

Agent Skill 系统或用户级内容。系统 Skill 不绑定用户，用户 Skill 通过 `owner_user_id` 隔离；正文最多 20000 个 Unicode 字符。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `owner_user_id` | string | 用户 Skill 所属用户，系统 Skill 为空 |
| `source` | string | `system` 或 `user` |
| `name` | string | Skill 名称 |
| `description` | string | 描述 |
| `cover_url` / `cover_storage_key` | string | 封面信息 |
| `content` | text | Skill 正文 |
| `enabled` | boolean | 是否启用 |
| `sort` | number | 展示顺序 |
| `created_at` / `updated_at` | string | 时间 |

### agent_skill_files

Skill 的受限 Markdown/文本附属文件。`skill_id` 与 `path` 构成联合主键，删除 Skill 时同步删除。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `skill_id` | string | 所属 Skill |
| `path` | string | 安全的相对路径 |
| `kind` | string | 当前仅保存 `file` |
| `content` | text | 文件内容 |
| `sort` | number | 展示顺序 |

### canvas_assistant_sessions

服务端 Agent 会话的展示与业务绑定。按用户或临时令牌哈希、项目和本地工作区类型隔离；`messages` 保存展示消息，`agent_state` 保存创作状态，`active_run_id` 和 `last_run_id` 分别用于当前运行和终态媒体观察。临时会话带 `expires_at`。

不保存模型凭据、浏览器协议历史或第二套上下文 checkpoint；执行上下文由 Harbor 的身份隔离存储负责。

### canvas_agent_runs / canvas_agent_events

`canvas_agent_runs` 保存运行所属会话、用户/临时身份、项目、状态、文本、画布结果、创作状态、审批投影和事件游标。`canvas_agent_events` 以 `(run_id, id)` 为复合主键保存按序追加的 UI 事件。提交画布与发布成功结果必须以实际业务保存结果为依据。

`canvas_agent_runs.blocks` 保存有序公开过程块 JSON，包含稳定块 ID、runId、顺序、种类、状态、文字、工具摘要、节点/任务关联和媒体结算计数；`plan` 保存本轮结构化计划 JSON。`text` 仅作为最终答复摘要，不再承载或覆盖所有过程。会话 assistant 消息同步投影 `runId`、数字 `eventId`、`blocks`、`plan`，历史请求互不覆盖。模型凭据、隐藏推理和原始协议不进入过程块。

服务重启将未结算的 Agent 运行标记为中断，不自动重放外部操作。已提交媒体任务独立保存和查询。

### canvas_agent_guests / canvas_agent_workspaces

`canvas_agent_guests` 只保存临时令牌哈希和有效期。`canvas_agent_workspaces` 以 `(scope, project_id)` 隔离本地画布的临时服务端投影，包含画布 JSON、revision 和有效期；账号 Flow 与临时工作区分别校验 revision。

临时媒体结果可使用 data URL 返回浏览器 localforage；账号同步项目使用现有对象存储。临时工作区不表示永久账号云保存。

### Harbor 执行存储

Harbor v1.32.1 使用同一 PostgreSQL DSN 的自身驱动表保存状态、Artifacts、会话上下文和任务机制。其表由固定版本驱动管理，业务 Repository 不直接操作 Harbor 内部表；运行配置与 API Key 只保留在本轮执行内存中。


### users

系统用户表。用户基础信息、角色和算力点余额放在该表中。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `username` | string | 用户名，唯一索引 |
| `password` | string | 密码哈希 |
| `email` | string | 邮箱 |
| `display_name` | string | 昵称 |
| `avatar_url` | string | 头像地址 |
| `role` | string | 角色：`user`、`admin` |
| `credits` | number | 算力点余额 |
| `aff_code` | string | 用户自己的邀请码，唯一索引 |
| `aff_count` | number | 已邀请用户数量，冗余统计字段 |
| `inviter_id` | string | 邀请人用户 ID |
| `github_id` | string | GitHub 用户 ID |
| `wechat_id` | string | 微信用户 ID |
| `status` | string | 用户状态：`active`、`ban` |
| `last_login_at` | string | 最近登录时间 |
| `extra` | json | 扩展信息 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

### user_configs

用户级模型偏好和同步数据表，每个用户一行。生成参数使用 JSONB，渠道选择使用独立字段；登录账号实际调用由全局模型启用状态和后台私有渠道决定，个人偏好不构成权限。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 用户 ID，主键 |
| `model_config` | text | 旧配置读取字段；新生成参数不再写入此字段 |
| `generation_options` | jsonb | 生成参数和画布偏好配置 |
| `active_channel_id` / `image_channel_id` / `video_channel_id` / `text_channel_id` / `audio_channel_id` | text | 保存的渠道选择标识，不包含后台渠道 API Key |
| `storage_provider` | text | 保留的旧用户存储配置列；当前不允许用户提交个人对象存储配置 |
| `image_history` | text | 用户图片历史同步数据 |
| `asset_data` | text | 用户素材同步数据 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

四类默认模型由 `user_ai_models` 的类型默认标记管理；保存时仅允许全局启用且类型匹配的模型，无需预先创建用户模型关联记录。对象存储当前统一读取服务端环境变量，不从用户配置启用个人 S3/WebDAV，也不保存用户级 NewAPI 登录凭据或 Token。

### storage_objects

服务端 S3/MinIO 媒体文件索引表，不保存画布、素材列表或生成记录；对象的业务引用单独保存在 `storage_object_refs`。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 文件 ID，前端存储 key 使用 `server:<id>` |
| `provider_id` | string | 创建文件时使用的服务端 Provider ID，当前为 `server-s3` |
| `bucket` | string | S3/MinIO Bucket |
| `object_key` | string | Provider 内相对对象路径，唯一索引 |
| `public_url` | string | 对象相对路径；接口响应时按 `STORAGE_PUBLIC_BASE_URL` 组装公开直链 |

| `mime_type` | string | 媒体 MIME 类型 |
| `bytes` | number | 文件字节数 |
| `width` | number | 预留字段，当前上传链路未写入，默认 `0` |
| `height` | number | 预留字段，当前上传链路未写入，默认 `0` |
| `sha256` | string | 文件内容摘要 |
| `direct` | boolean | 是否由登录用户浏览器预签名直传 |
| `created_by` | string | 创建用户 ID |
| `source_project_id` | string | 最近一次出现在画布中的项目 ID，删除节点后仍保留，供可清理文件还原 |
| `source_title` | string | 来源画布标题 |
| `prompt` | text | 来源节点提示词 |
| `origin_json` | text | 来源快照：画布、提示词，以及连入的参考图/文/视频/音频 |

| `created_at` | string | 创建时间 |
| `deleted_at` | string | 预留字段；当前删除链路直接删除索引记录 |

旧绝对地址仅在设置 `STORAGE_NORMALIZE_PUBLIC_URLS=true` 后的下次服务启动时归一化为相对路径；完成后应关闭该环境变量。

### storage_object_refs

对象与画布项目、素材、生图/视频历史、画布任务的多对多引用。画布项目引用由当前 `canvas_projects.workspace_data` 和关联 `flows.data` 合并计算，不读取已清空的旧 `project_data`。启动时全量重建，保存和删除时增量覆盖。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `object_id` | string | `storage_objects.id`，联合主键 |
| `ref_type` | string | `project`、`asset`、`image_log`、`video_log`、`canvas_image_task`、`canvas_audio_task` |
| `ref_id` | string | 项目、素材、记录或任务 ID |
| `user_id` | string | 所属用户，联合主键；画布项目 ID 由前端生成，不同用户可以相同 |

联合主键 `(object_id, ref_type, ref_id, user_id)`。索引：`(user_id, ref_type, ref_id)`、`(user_id, object_id)`。只收录 `server:<id>` 引用；上传当时不写引用。


### prompts

提示词表。用于保存公开提示词、内置 GitHub 系统提示词、分类和预览内容。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `title` | string | 标题 |
| `cover_url` | string | 封面图 |
| `prompt` | string | 提示词内容 |
| `tags` | json | 标签列表 |
| `category` | string | 分类标识 |
| `preview` | text | Markdown 展示内容，可包含文本、图片、视频链接等 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

`github_url` 仅用于接口返回，不写入数据库。

### assets

素材表。当前用于后台素材库。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `title` | string | 标题 |
| `type` | string | 素材类型：`text`、`image`、`video` 等 |
| `cover_url` | string | 封面图 |
| `tags` | json | 标签列表 |
| `category` | string | 分类标识 |
| `description` | string | 描述 |
| `content` | text | 文本或 Markdown 内容 |
| `url` | string | 图片、视频等媒体地址 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

### video_tasks

视频生成任务表。后端创建视频任务后写入该表，后台轮询器每 5 秒统一查询未完成任务并更新进度、完成地址或失败详情；前端刷新、切换页面或关闭浏览器不会影响后端继续轮询。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键，本地任务 ID，优先使用上游 task ID |
| `user_id` | string | 用户 ID |
| `user_display_name` | string | 用户显示名 |
| `model` | string | 模型名称 |
| `channel_id` | string | 模型渠道 ID |
| `channel_name` | string | 模型渠道名称 |
| `source` | string | 任务来源：`video-workbench`、`canvas` |
| `source_id` | string | 来源内 ID，画布任务记录画布节点 ID，视频创作台为空 |
| `upstream_task_id` | string | 上游任务 ID |
| `upstream_video_id` | string | 上游视频 ID，例如 Agnes 的 `video_...` |
| `status` | string | 状态：`queued`、`processing`、`completed`、`failed` |
| `progress` | number | 生成进度，0-100 |
| `seconds` | string | 视频秒数 |
| `size` | string | 视频尺寸 |
| `video_url` | text | 完成后的视频地址，优先对象存储公开链 |
| `storage_key` | string | 对象存储键，形如 `server:<id>` |
| `error` | text | 失败摘要 |
| `error_detail` | text | 失败详情或最近一次轮询错误详情 |
| `request_body` | text | 创建任务时的请求摘要 |
| `response_body` | text | 创建任务时的响应摘要 |
| `last_response` | text | 最近一次状态响应摘要 |
| `credits` | number | 创建任务时预扣算力点 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `started_at` | string | 上游开始时间 |
| `completed_at` | string | 完成时间 |
| `last_polled_at` | string | 最近轮询时间 |

后台轮询器按 `status + created_at` 查询未完成任务；旧数据库中如果残留废弃列，不再参与代码查询。

### video_generation_logs

视频创作台成果历史表。该表保存用户视频生成成果卡片的完整 JSON，并用独立字段做多设备去重、软删除和查询；它不是运行态轮询表，运行态仍由 `video_tasks` 负责。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键，对应前端生成记录 ID |
| `user_id` | string | 用户 ID，多用户数据隔离 |
| `task_id` | string | 后端或上游视频任务 ID |
| `video_id` | string | 上游视频 ID 或生成结果 ID |
| `status` | string | 记录状态：`生成中`、`成功`、`失败` |
| `payload_json` | text | 完整成果卡片 JSON。删除记录会清空该字段 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `deleted_at` | string | 软删除时间，空字符串表示未删除 |

删除成果记录时只软删除当前用户对应记录，并清空该行 `payload_json`；软删除记录保留 7 天用于阻止旧浏览器缓存把已删除记录恢复回来。

### image_generation_logs

生图工作台成果历史表。当前先提供后端表和接口，前端生图工作台后续再接入；字段设计和软删除策略与 `video_generation_logs` 一致。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键，对应前端生成记录 ID |
| `user_id` | string | 用户 ID，多用户数据隔离 |
| `task_id` | string | 图片任务 ID，可为空 |
| `image_id` | string | 图片结果 ID、存储 key 或 URL |
| `status` | string | 记录状态 |
| `payload_json` | text | 完整成果卡片 JSON。删除记录会清空该字段 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `deleted_at` | string | 软删除时间，空字符串表示未删除 |

### canvas_image_tasks

画布图片生成任务表。只用于画布节点生成恢复，不影响生图工作台原接口。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键，本地任务 ID |
| `user_id` | string | 用户 ID |
| `source` | string | 固定为 `canvas` |
| `source_id` | string | 画布来源 ID |
| `node_id` | string | 画布节点 ID |
| `model` | string | 模型名称 |
| `channel_id` | string | 模型渠道 ID |
| `status` | string | 状态：`queued`、`processing`、`completed`、`failed` |
| `progress` | number | 生成进度 |
| `prompt` | text | 提示词 |
| `generation_type` | string | `generation` 或 `edit` |
| `image_url` | text | 完成后图片 URL或第一张图片 URL |
| `image_urls` | JSON | 完成后全部图片 URL，第一项与 `image_url` 一致 |
| `storage_key` | string | 存储对象 key |
| `error` | text | 失败摘要 |
| `error_detail` | text | 失败详情 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `started_at` | string | 开始时间 |
| `completed_at` | string | 完成时间 |

索引：`idx_canvas_image_tasks_user_source_node (user_id, source, source_id, node_id)`

### canvas_audio_tasks

画布音频生成任务表。只用于画布节点生成恢复，不影响原 `/audio/speech` 接口。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键，本地任务 ID |
| `user_id` | string | 用户 ID |
| `source` | string | 固定为 `canvas` |
| `source_id` | string | 画布来源 ID |
| `node_id` | string | 画布节点 ID |
| `model` | string | 模型名称 |
| `channel_id` | string | 模型渠道 ID |
| `status` | string | 状态：`queued`、`processing`、`completed`、`failed` |
| `progress` | number | 生成进度 |
| `prompt` | text | 提示词 |
| `audio_url` | text | 完成后音频 URL |
| `storage_key` | string | 存储对象 key |
| `error` | text | 失败摘要 |
| `error_detail` | text | 失败详情 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `started_at` | string | 开始时间 |
| `completed_at` | string | 完成时间 |

索引：`idx_canvas_audio_tasks_user_source_node (user_id, source, source_id, node_id)`


### settings

系统配置表，只保存两行数据：`public` 放前端可读取的公开配置，`private` 放仅后端和管理员可读取的私有配置，配置值都用 JSON。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `key` | string | 主键：`public`、`private` |
| `value` | json | 配置内容 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |

`public.value` 常放前端展示和可公开读取的配置，例如模型列表、登录开关等。  
`private.value` 常放后台模型渠道密钥、提示词同步与日志配置。对象存储读取环境变量，不通过管理页面修改。

当前系统设置接口会按后端结构体序列化和反序列化已知字段；数据库 JSON 中额外存在的旧字段会被忽略。

`public.value` 当前字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `modelChannel` | object | 模型渠道公开配置组 |
| `auth` | object | 公开登录配置 |

`modelChannel` 当前字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `availableModels` | string[] | 系统可用模型列表 |
| `modelCosts` | object[] | 模型算力点配置 |
| `defaultModel` | string | 默认模型 |
| `defaultImageModel` | string | 默认图片模型 |
| `defaultVideoModel` | string | 默认视频模型 |
| `defaultTextModel` | string | 默认文本模型 |
| `systemPrompt` | string | 系统提示词 |
| `allowCustomChannel` | bool | 保留的本地渠道偏好开关；不能绕过登录账号的全局模型启用校验和后台私有渠道 |

`modelCosts` 每项字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 模型名称 |
| `credits` | number | 每次后端模型接口调用前预扣的算力点，未配置默认不扣除 |


`private.value` 当前字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `channels` | object[] | 模型渠道配置列表 |
| `promptSync` | object | GitHub 远程提示词定时同步配置 |
| `aiLog` | object | AI 调用日志上报与清理配置 |
| `storage` | object | 保留的存储配置结构；当前对象存储实际使用环境变量配置 |

`channels` 每项字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `protocol` | string | 协议，支持 OpenAI、Gemini、H32API、APIMart、MiMo；不恢复 KIE、Grok2API 或旧 MiniMax 专用协议 |
| `name` | string | 渠道名称 |
| `baseUrl` | string | 渠道接口地址 |
| `apiKey` | string | 渠道密钥 |
| `models` | string[] | 渠道可用模型列表 |
| `weight` | number | 渠道权重，同一模型命中多个渠道时按权重随机 |
| `enabled` | bool | 是否启用 |
| `remark` | string | 备注 |

`promptSync` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `enabled` | bool | 是否开启定时同步，默认开启 |
| `cron` | string | Cron 表达式，默认每天 0 点 |


后端请求模型时，先按模型名筛选启用且包含该模型的渠道，再按 `weight` 加权随机选择一个渠道。

### credit_logs

用户算力点变更流水表。当前记录后台手动调整、模型调用预扣和模型调用失败返还。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `user_id` | string | 关联用户 ID |
| `type` | string | 类型：`admin_adjust`、`ai_consume`、`ai_refund` |
| `amount` | number | 本次变动数量，增加为正，扣减为负 |
| `balance` | number | 变动后的用户算力点余额 |
| `related_id` | string | 关联业务 ID，可为空 |
| `remark` | string | 备注 |
| `extra` | json | 扩展信息 |
| `created_at` | string | 创建时间 |

`type` 当前取值：

| 值 | 说明 |
| --- | --- |
| `admin_adjust` | 后台手动调整 |
| `ai_consume` | 调用后端模型接口消费 |
| `ai_refund` | 后端模型接口调用失败返还 |


## 全局模型与个人默认偏好

- `ai_models` 保存管理员配置的全局模型 ID、显示名称、类型、Provider、启用状态、排序和 Capabilities JSON；全局启用或禁用对新注册用户、现有用户和管理员一致生效。
- `user_ai_models` 仅保存个人四类默认模型偏好，不保存 `is_enabled` 或权限状态；`user_id` 与 `ai_model_id` 组成唯一约束，不冗余保存模型 ID 字符串。它不是模型可用目录，没有记录不会阻止使用全局已启用模型。
- 保存个人默认模型时可直接建立所需偏好记录，无需预先授权；默认模型必须全局启用且类型匹配，同一用户每种类型最多一个默认值，不同类型互不影响。读取个人配置时从这些默认标记恢复四类偏好；默认偏好不能让已全局禁用的模型继续可用。
- 模型请求由后端按模型 ID 从私有渠道中选择匹配模型，用户默认偏好不参与权限判断；渠道 API Key 不会返回给浏览器。计费、限流及账号登录和禁用规则保持不变。
- 用户级 NewAPI 登录凭据和 Token 表不再属于当前模型；启动不再创建 `user_newapi_credentials` 或 `user_new_api_tokens`，个人默认偏好与后台私有渠道分开管理。
