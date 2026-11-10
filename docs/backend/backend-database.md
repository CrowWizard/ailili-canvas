---
title: 数据库说明
description: 当前后端主要数据表与字段说明
---

# 数据库说明

本文档只记录后端当前已经使用的主要数据表。

### 素材时长缓存（已实施，待验收）

- `storage_objects.duration_ms` 保存毫秒数，0／空值表示尚未取得；`duration_source` 为 `request`、`generated` 或 `probe`。请求时长优先，成品／探测值不能覆盖已保存值；缓存不保证等于实际播放长度，也不替代账单时长。
- `storage_duration_jobs` 独立于缩略图队列，`object_id` 为主键；包含 `status`、`attempts`、`lease_id`、`lease_until`、`available_at`、`last_error`、创建／更新时间。普通及预签名上传登记事务内为缺少时长的托管音视频入队，已有时长和直连对象不入队。
- 状态为 `pending`／`running`／`ready`／`failed`；前后台共用 `FOR UPDATE SKIP LOCKED` 认领与 3 分钟租约，过期可接管，旧租约不能发布结果。每次处理上下文 2 分钟，失败最多 3 次；取消不消耗次数。写时长只更新指定对象的时长字段，不整行覆盖其他元数据。
- 旧素材按需关联同用户、同存储对象的已完成 `video_tasks`、关系尝试／输出及 `canvas_audio_tasks`，优先使用生成请求的 `seconds`／`duration`；缺失才使用生成结果或下载探测。没有全库历史素材扫描或数据迁移回填。

## 数据库

后端使用 GORM 管理数据库连接和表结构迁移。

当前 PostgreSQL 专用构建使用：

- `postgresql`

当前启动时执行 `AutoMigrate`，自动维护以下表：

- `users`
- `credit_logs`
- `billing_charges`
- `upstream_usage_logs`
- `upstream_usage_sync_states`
- `usage_report_deliveries`
- `promotion_settings`
- `promotion_accounts`
- `daily_check_ins`
- `phone_verifications`
- `phone_verification_quota`
- `recharge_cards`
- `promotion_transfers`
- `promotion_commissions`
- `prompts`
- `assets`
- `settings`
- `public_configs`
- `public_model_options`
- `model_prices`
- `image_price_tiers`
- `video_price_tiers`
- `video_tasks`
- `video_generation_logs`
- `image_generation_logs`
- `canvas_image_tasks`
- `image_operations`
- `canvas_audio_tasks`
- `anatomy_projects`
- `canvas_projects`
- `canvas_nodes`
- `canvas_edges`
- `canvas_project_views`
- `canvas_generation_attempts`
- `canvas_generation_outputs`
- `canvas_revisions`
- `canvas_revision_nodes`
- `canvas_revision_edges`
- `flows`
- `flow_versions`
- `user_configs`
- `business_revisions`
- `business_tombstones`
- `creative_workflows`
- `storage_objects`
- `storage_thumbnail_jobs`
- `storage_duration_jobs`
- `storage_object_refs`
- `pending_storage_uploads`
- `showcase_works`
- `showcase_files`
- `showcase_clones`
- `ai_models`
- `ai_call_logs`
- `user_ai_models`
- `agent_skills`
- `agent_skill_files`
- `canvas_assistant_sessions`
- `canvas_agent_runs`
- `canvas_agent_events`
- `canvas_agent_guests`
- `canvas_agent_workspaces`

后续新增表时再同步补充本文档，未实际使用的规划表不提前写入。

### 渠道模型映射与视频身份快照

私有渠道 models 保留上游名称，modelAliases 保存“上游名称 → 平台名称”JSON 对象，不新增映射表。全局模型及价格使用平台名称。

video_tasks.upstream_model 与 canvas_generation_attempts.upstream_model 保存创建时解析的上游模型，不返回浏览器；结合原 channel_id 用于派发、轮询、下载与重启恢复。进度保存保留既有视频任务的身份快照。渠道连接配置仍读取当前原渠道，不保存密钥快照，不增加旧数据回填。

### 视频能力规则快照

- `ai_models.capabilities` 沿用 JSON 字符串接口与既有 jsonb 存储；`video` 保存模板展开后的完整 v1 限制，不新增能力表，也不与价格规格合并。
- `video_tasks.video_capability_json`、`canvas_generation_attempts.video_capability_json` 为新增 TEXT 字段，Go 字段为 `VideoCapabilityJSON`，通过 `json:"-"` 隐藏，不返回浏览器。保存完整版本化规则；未启用限制时保存显式字符串 `null`。
- 受理时固定规则，派发时解码快照，不再按当前模板默认值重新展开。视频任务进度保存保留原值，重复队列受理不替换原快照；关系尝试结果更新只写允许字段，不更新规则。
- 字段随现有启动 `AutoMigrate` 维护，本次没有执行业务数据库迁移或旧数据回填。规则快照不保存密钥，也不冻结外部 URL 内容；graph0 Agent 不因新增该字段而获得可执行请求的重启恢复能力。
- 已添加任务与关系尝试快照保留用例，但本轮未配置独立测试 DSN，相关数据库测试跳过，不能视为持久化和真实迁移已验收。

### 用户与模型 VIP 字段

- `users.vip_expires_at`：VIP 到期 RFC3339 UTC 字符串；模型显式指定列名，避免 GORM 将 `VIPExpiresAt` 拆为 `v_ip_expires_at`。是否有效由服务端按当前时间比较，无需定时任务。管理员时长追加在数据库事务内锁定用户记录，避免并发追加互相覆盖。
- `ai_models.vip_only`：布尔值，表示模型是否仅允许 VIP 与管理员使用。



### 关系画布表（已增加，业务切换未完成）

| 表 | 主键／关键约束 | 职责与主要字段 |
| --- | --- | --- |
| `canvas_nodes` | `(user_id, project_id, id)` | `node_type/title/content_json`、位置／尺寸、`layout_json/ordinal`、服务端维护 `current_attempt_id`、节点版本及软删除时间 |
| `canvas_edges` | `(user_id, project_id, id)` | 同项目存活端点、`edge_type/config_json/ordinal` 和软删除时间；事务校验端点，不允许删除后复用 ID |
| `canvas_project_views` | `(user_id, project_id)` | 视口、面板、背景／图片信息偏好、活动聊天、助手草稿及待处理界面上下文；不保存任务进度／耗时／错误 |
| `canvas_generation_attempts` | 全局 `id`；按账号／项目／节点查询 | 类型、状态／进度、上游与账单绑定、不可变请求快照及输入对象 ID、生命周期、替代关系及取消意图；请求／上游原始响应不输出到浏览器 |
| `canvas_generation_outputs` | 全局 `id`；`(attempt_id, role, ordinal)` 唯一 | 主文件、字幕、下载、缩略／预览／附加输出；对象 ID 与内联文本二选一，尺寸／时长／字节及元数据 |
| `canvas_revisions` | 全局 `id`；`(user_id, project_id, revision)` 唯一 | 内容版本、配置、操作者、变更类型与时间 |
| `canvas_revision_nodes` | `(revision_id, node_id)` | 语义内容及布局快照，不含当前任务指针、进度或输出 |
| `canvas_revision_edges` | `(revision_id, edge_id)` | 连线端点、类型、配置及顺序快照 |

节点／连线增量、引用及内容版本同事务提交；视图独立 CAS，创建时提供的初始视图可与项目同事务提交。任务创建、当前指针与输入引用同事务提交，终态／输出／输出引用同事务提交。任务事务同时推进 `runtime_revision`，重复终态通知及回滚不推进；取消仅记录意图，不伪造失败或退款。恢复只恢复内容与布局、产生新版本，并推进任务快照版本以防旧响应重绑指针；不回滚任务／输出／账单，已删除节点不会因旧任务完成复活。

`canvas_generation_attempts.dispatch_started_at` 为不对浏览器返回的派发认领时间，与账单绑定及状态同事务提交；处理中的当前任务，或存在该标记且尚未终态的任务，不允许新 ID 覆盖，取消意图也不能绕过。该标记不提供进程重启恢复或上游 exactly-once 保证。启动删除 `storage_object_refs` 的逻辑已移除；既有主键结构升级与引用重建一致性仍需单独验证。

视频另有更严格的受理保护：持有项目锁时，查询同账号／项目／节点全部 `kind=video` 尝试，存在任何非 failed/cancelled 状态就拒绝新 ID，不只检查当前指针。queued、未确认、仅取消意图及 completed 均受保护；恢复清空节点指针不能绕过。新视频创作用新节点，音频／图片原有 queued 替换语义不变；无需新增表或修改 schema。

`canvas_generation_attempts.channel_id` 在受理时保存选定模型渠道 ID（仅用于服务端恢复，不对浏览器返回）；`repository/canvas_attempt_worker.go` 提供 pg advisory 锁（`hashtextextended('canvas-worker:'+id, 0)`）与可恢复视频列表查询（`ListRecoverableCanvasVideos`）。恢复调度启动即扫描，此后按 30 秒 ticker 调度，16 个 worker 逐批等待、每个最多 15 分钟，后续批次可能延迟。使用原渠道与原供应商 ID，缺单独 ID 时从已保存响应提取；不同 ID 拒绝结算，缺账单保持未确认。`started_at` 是准备标记，不是派发证明；processing 即使没有派发事实也不自动 POST，只有 queued 且没有派发／账单／供应商事实才允许首次执行。无供应商 ID 的未知结果／账单自动对账仍未实现，不能由本地字段推断上游未受理。

新增 `storage_object_refs.ref_type=canvas_generation_attempt` 保护不可变请求输入，`canvas_generation_output` 保护输出；关系项目引用也覆盖当前及保留版本中的用户媒体。既有项目引用扫描不再替换存活关系项目引用。当前引用重建、删除保留策略与空间分类统计仍未完成端到端验证；已删除项目的任务／输出引用仍保留，不承诺自动回收。

`cmd/canvas-graph-backfill` 是独立显式工具，默认 dry-run，使用专用 DSN 并实查数据库／schema。写入要求维护确认及空目标；无法关联的数据返回问题报告，不静默丢弃。本轮只使用临时隔离 PostgreSQL／独立 schema 验证事务，未启动业务应用、未操作线上数据库或对象存储。维护停写强制执行、完整真实样本校验及图片操作映射仍待补齐。

### 推广、手机验证与充值

| 表 | 主要字段与约束 | 职责 |
| --- | --- | --- |
| `promotion_settings` | 单行 `id=1`；`invite_reward`、`check_in_reward`、`commission_bps`、`purchase_url`、`recharge_packages_json`；阿里云 AccessKey、签名和模板 | 推广奖励与短信配置；BPS 为万分比，1000 表示 10%；充值商品配置保存 4 档积分面额与 HTTPS URL 的 JSON |
| `promotion_accounts` | `user_id` 主键；可空 `phone` 唯一；`phone_verified_at`、`agent_status`、`application`、`review_remark`、`reviewed_at`、`commission_bps` | 手机绑定与代理申请；`none/pending/approved/rejected`；审核通过保存代理比例快照 |
| `daily_check_ins` | `id` 主键，`(user_id, day)` 唯一；`reward`、`created_at` | 北京时间日历日签到，记录当次实际奖励 |
| `phone_verifications` | `user_id` 主键；`phone`、`code_hash`、`attempts`、`expires_at`、`sent_at`、`daily_count`、`day` | 六位验证码的带随机 nonce 的 HMAC 摘要；发送成功才激活，验证成功原子消费 |
| `phone_verification_quota` | `phone` 主键；`sent_at`、`daily_count`、`day` | 跨账号的手机号发送频率与每日额度 |
| `recharge_cards` | `id` 主键，`code_hash` 唯一；`batch`、`credits`、`redeemed_by`、`redeemed_at` | 192 位随机卡密仅保存 SHA-256；明文仅生成时返回，单次兑换 |
| `promotion_transfers` | 客户端 `id` 主键；`agent_id`、`customer_id`、`credits`、`created_at` | 转币幂等记录；同编号必须匹配原代理、客户与金额 |
| `promotion_commissions` | `id` 主键，`recharge_id` 唯一；`agent_id`、`customer_id`、`credits`、`rate_bps`、`created_at` | 直属客户充值卡兑换返积分，保留结算比例与金额 |

`users.aff_code/inviter_id/aff_count` 复用为邀请关系：注册时一次性绑定并更新邀请人数，注册奖励保持原配置。受邀用户首次绑定手机固定获得 100 点（不叠加普通手机验证奖励）；邀请人不再自动获得奖励，而是针对每位已绑定手机的受邀用户手动抽取一次 10–50 整数点。抽奖复用 `credit_logs` 的 `invite_reward` 流水，以邀请人 `user_id` 和受邀人 `related_id` 查询已领取结果；用户行锁串行化并发领取，余额和流水同事务提交，重试返回原金额。邀请记录只返回绑定状态，不返回被邀请人手机号。

转币和兑换按用户 ID 升序锁定涉及用户，之后锁推广账号和充值卡；余额、流水、卡密消费和返佣在同一事务中提交。只能向自己的有效直属客户转可用积分，保留冻结余额。返佣仅一层，按兑换时有效代理的审核比例向下取整；同用户重试已兑换卡只返回原记录，跨用户不能兑换。

手机号绑定不可自行换绑；账号与手机号分别限制 60 秒一次、北京时间每日 10 次，验证码 5 分钟有效、最多尝试 5 次。发送失败不激活验证码且保留发送频次。后台配置响应始终不返回短信 Secret，空 Secret 保存时保留已有值。

### image_operations

图片高级编辑的冻结操作记录；模型执行仍关联 `canvas_image_tasks`，不建立第二套任务表。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id`、`user_id` | string | 操作主键与账号范围 |
| `project_id`、`flow_id`、`source_node_id` | string | 所属项目、Flow 与原节点 |
| `result_node_ids` | JSON text | 衍生图片节点 ID |
| `kind`、`execution` | string | 六种操作；`image-edit` 或 `local-transform` |
| `spec` | JSON text | 源对象、Flow revision、角色化输入、参数、最终 prompt、模型／渠道／适配器与输出规格 |
| `task_id` | string | 模型操作关联图片任务，本地切分为空；独立索引 |
| `status`、`results` | string / JSON text | `queued/processing/completed/failed` 与已校验结果对象 |
| `error_code`、`error_message`、`retry_of_id` | string | 失败事实与手动重试来源 |
| `created_at`、`started_at`、`completed_at` | string | 生命周期 |

复合索引为 `(user_id, project_id, created_at)`。创建时将 Flow CAS、操作、衍生节点、图片任务和输入引用放在同一事务；本地切分完成确认才创建结果节点。模型输出先解码、核验规格并保存对象，再更新图片任务及操作状态。

`storage_object_refs.ref_type=image_operation`、`ref_id=操作 ID` 保护源图、标准 PNG、独立 mask、打光参考和结果；加入启动引用重建及项目空间统计。保留失败记录时保留重试输入。终态记录仍有结果节点时禁止显式删除；项目／结果生命周期清理解除其引用，不影响其他项目、历史或素材仍引用的对象。运行中记录不能显式删除。

### canvas_projects

画布项目根与元数据。关系画布按 `graph_version=1` 显式区分，只有新关系项目创建或显式回填才设置该标记；不能根据内容版本是否为零猜测存储模式，也不在读取时自动回填。当前切换尚未完成，不应执行线上回填。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 所属用户，与 `id` 组成复合主键 |
| `id` | string | 画布项目 ID |
| `title` | string | 项目标题 |
| `graph_version` | number | `0` 为既有 Flow 模式，`1` 为关系模式；拒绝新旧内容／workspace 接口混写 |
| `content_revision` | number | 关系节点、连线、布局与配置的 CAS 版本 |
| `view_revision` | number | 关系项目界面状态 CAS 版本 |
| `runtime_revision` | number | 任务事务内递增的快照序号；不推进内容／视图版本，供乱序响应合并 |
| `config_json` | text | 关系项目业务配置，不保存节点或运行事实 |
| `metadata_data` | text | 项目封面、自动标题状态等元数据 JSON |
| `metadata_revision` | number | 独立元数据 CAS 计数，不生成内容历史 |
| `workspace_data` | text | 仅既有 Flow 模式使用；关系项目不以此保存节点或任务事实；聊天以 `canvas_assistant_sessions` 为事实源 |
| `workspace_revision` | number | 工作区变化的内部同步计数，不推进 Flow revision |
| `created_at` / `updated_at` | string | 项目时间 |
| `deleted_at` | string | 软删除时间；删除后清空项目正文并永久保留身份，禁止旧端重建同 ID |

已移除 `project_data` 模型字段、旧快照回退与启动迁移路径，不提供旧数据兼容。编辑器视口、面板、背景和图片信息偏好默认按账号＋项目存于本机 localforage；临时选中／悬停不落数据库。

### flows

仅 `graph_version=0` 项目的可编辑内容。一个既有项目对应一个 Flow；关系项目改读节点、连线与任务表。关系项目返回的展开节点是传输投影，不再写回 Flow。既有 Agent、图片操作、作品克隆等链路尚未全部切换，不能将当前增量实现视为旧表可清理的依据。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | Flow 主键 |
| `user_id` | string | 所属用户 |
| `project_id` | string | 所属画布项目 |
| `name` | string | Flow 名称 |
| `data` | text | 语义 `nodes`、`connections`、`config.agentConfig` JSON；媒体实际时长属于内容，生成耗时属于工作区 |
| `revision` | number | 内容乐观锁版本；布局、任务进度与项目改名不推进 |
| `created_at` / `updated_at` | string | Flow 时间 |

唯一约束：`(user_id, project_id)`。

### flow_versions

既有 Flow 模式的内容快照，包含创建、编辑、撤销／重做、Agent 内容变化和恢复。关系模式使用下述独立版本表，布局属于内容历史，任务状态与输出不属于内容历史。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 版本主键 |
| `flow_id` | string | 所属 Flow |
| `revision` | number | 对应 Flow revision |
| `data` | text | 仅语义 Flow JSON，不含坐标／显示尺寸、运行状态、视口、侧栏、项目元数据和聊天 |
| `created_by` | string | 创建用户 |
| `change_type` | string | `manual`、`publish`、`execution`、`checkpoint`、`restore` 等 |
| `created_at` | string | 创建时间 |

唯一约束：`(flow_id, revision)`。

### showcase_works

`price` 保存非负整数点券价格，默认 0，发布后不提供改价接口。响应中的 `clonedProjectId` 和 `clonedLogId` 仅为当前登录账号计算，不落作品表。

作者明确发布的不可变作品快照，不是原画布的实时分享。公共列表、详情和媒体每次读取都要求作者账号仍存在、角色有效且未禁用；作者或管理员可下架。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 独立作品 ID；公开画布使用此 ID，不暴露源项目或 Flow ID |
| `owner_user_id` | string | 发布者，索引 |
| `author_name` | string | 发布时的公开显示名快照 |
| `title` / `description` | string / text | 作品标题和说明 |
| `type` | string | `canvas`、`image`、`video` |
| `snapshot_json` | text | 白名单清洗后的独立画布 JSON；内部保存复制后媒体的稳定引用，不保存原 Flow、聊天、密钥、渠道端点、任务或 Agent 运行状态 |
| `cover_object_id` / `media_object_id` | string | 本作品独立复制的封面和主媒体对象 ID，可为空 |
| `created_at` / `updated_at` | string | UTC 时间；发布后不提供更新快照接口 |

`coverUrl`、`mediaUrl` 是 service 生成的公开作品文件入口，不落库。图片／视频作品合成一个可编辑媒体节点；源对象没有尺寸时使用发布请求中经校验的原始宽高，复制对象也保留该尺寸。画布快照保留已校验的所有现有节点类型、布局、连线、提示词和安全设置；导演台仅保留 v1 场景、机位、几何与动画白名单，无法独立复制的本地／外部模型资源明确拒绝发布。

派生的本地／外部 `thumbnailUrl` 缓存不进入快照，真实服务器缩略图则独立复制；该规则不放宽主媒体或生成参考的所有权与独立复制要求。

### showcase_files

作品与其专用媒体副本的精确成员关系，是匿名媒体授权的唯一依据；不从用户可提交的 `storage_object_refs` 推导公开权限。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `work_id` | string | 所属作品 ID，与 `object_id` 组成复合主键 |
| `object_id` | string | 专用 `storage_objects` 副本 ID，索引；不复用源对象 |
| `owner_user_id` | string | 原发布者，供存储引用重建使用 |

发布通过成熟 S3 SDK `CopyObject` 独立复制媒体，替换源对象元数据，并校验副本实际字节签名；对象、作品、成员关系和 `showcase` 引用在同一数据库事务创建。正常源文件／源画布删除不影响作品。通用文件删除拒绝仍属于作品的副本；引用重建包括禁用作者的作品，避免孤立清理误删。下架先事务删除作品、成员与作品引用，立即撤销公开读取，再清理专用副本。

克隆再次独立复制媒体。画布在同一事务创建当前用户的新项目、新 Flow（revision `1`）、对象与项目引用；图片／视频改为创建对应生成历史表的成功记录和 `image_log`／`video_log` 存储引用，不创建画布或生成任务。所有服务器媒体引用重映射，因此源项目或作品下架后，副本仍可读取自己的媒体。

### showcase_clones

作品购买另存于 `showcase_clones`：复合主键 `(user_id, work_id)`，字段 `project_id`（画布）、`log_id`（图片／视频）、实际支付 `price`、`created_at`。两种目标字段按作品类型只填写一个。删除副本或下架作品不删除购买归属。首次克隆在同一数据库事务创建购买记录、画布及 Flow 或媒体历史、媒体对象和引用，扣买家可用点券并给作者等额入账，分别写 `showcase_purchase` / `showcase_income` 流水。按用户 ID 排序锁定双方，重复请求返回同一个副本 ID；免费及作者自克隆不转账。媒体复制先于数据库事务，失败或并发输家清理本次副本，不承诺 S3 与数据库跨系统原子提交。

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

`ai_models.id` 是服务端生成的数据库主键，编辑时保持不变；`model_id` 对应 API 的 `modelId`，是平台调用名称（配置渠道别名时使用别名，上游请求再解析原名），具有数据库唯一索引且不能为空。后台编辑允许修改 `modelId`，保存时仍按原 `id` 更新并保留创建时间；重复名称会被拒绝。个人默认模型通过 `ai_model_id` 关联主键，修改调用名称不改变该关联。后台渠道的可用模型名称需与新的 `modelId` 一致。

`ai_models.context_window_tokens` 对应 API 的 `contextWindowTokens`，整数、非空、数据库默认 32768；后台保存文本模型时要求至少 4096。它是管理员按上游实际能力设置的 Agent 操作预算，不会提升供应商真实容量。Agent 每轮按实际文本模型读取该列，客户端不能覆盖；模型切换和后台修改对下一轮生效。非文本模型不展示该配置。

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
| `deleted_at` | timestamp | 软删除时间；活动行为空，删除身份永久保留，个人旧 ID 不能重建 |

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

服务端 Agent 会话的展示与业务绑定。新请求只按真实用户、项目和本地工作区类型隔离；`messages` 保存展示消息，`agent_state` 保存创作状态，`active_run_id` 和 `last_run_id` 分别用于当前运行和终态媒体观察。本地工作区仍可带 `expires_at`，但访问需要账号认证。

会话展示消息不是执行 checkpoint 的事实源；恢复资格、原 prompt 和跨运行关联以 Agent run 持久化数据为准。

### canvas_agent_runs / canvas_agent_events

`canvas_agent_runs` 保存运行所属会话、用户、项目、状态、文本、画布结果、创作状态、审批投影、事件游标及 checkpoint 恢复所需的内部持久化数据；不再使用临时访客令牌授权。`canvas_agent_events` 以 `(run_id, id)` 为复合主键保存按序追加的 UI 事件。提交画布与发布成功结果必须以实际业务保存结果为依据。

`canvas_agent_runs.blocks` 保存有序公开过程块 JSON，包含稳定块 ID、runId、顺序、种类、状态、文字、工具摘要、节点/任务关联和媒体结算计数；`plan` 保存公开计划投影 JSON。`text` 仅作为最终答复摘要，不再承载或覆盖所有过程。会话 assistant 消息同步投影 `runId`、数字 `eventId`、`blocks`、`plan`，历史请求互不覆盖。模型凭据、隐藏推理、原始协议及 checkpoint 内部正文不进入过程块、事件或浏览器快照。

版本化 checkpoint 保存 planner 原查询、目标、实际轨迹、待执行决策及步骤／动作日志；内部正文不向浏览器暴露。步骤与动作序号共同标识动作，已确认结果可复用，不以参数相同作为跨步骤去重依据。执行前持久化 intent；副作用结果未知时记录阻断状态，恢复时不重发并提示核对。恢复以 checkpoint 证据启动新的 planner turn，不反序列化跨进程的 Harbor `RunContext` 或原始模型调用；公开快照仅提供 `recovery: { canResume, lastCompletedStep, currentStep, blockedReason? }` 投影。
恢复限定在同一用户、同一会话最近的失败／中断运行，成功或取消运行不可恢复；恢复保留原 prompt 并创建关联的新 run。该 checkpoint 不提供上游 exactly-once、媒体账单原子性或自动恢复保证。

### canvas_agent_guests / canvas_agent_workspaces

`canvas_agent_guests` 保留历史临时令牌哈希及有效期结构，现有过期清理逻辑仍可清理历史记录；不再发行或接受新访客令牌，也不执行删表迁移。`canvas_agent_workspaces` 以 `(scope, project_id)` 隔离已登录用户的本地工作区服务端投影，包含画布 JSON、revision 和有效期；账号 Flow 与本地工作区分别校验 revision。

本地工作区不表示永久账号云保存；是否启用云同步与接口是否需要登录分别判断。浏览器缓存按账号隔离，登出后不继续提供编辑；历史访客画布不再恢复，也不执行自动迁移或清理。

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
| `credits` | number | 算力点总余额，整数点 |
| `frozen_credits` | number | 预授权冻结点数，默认 0；可用余额为总余额减冻结余额 |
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

### business_revisions

独立业务资源的条件写入版本，不保存业务正文或凭据。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 账号 ID，与 `resource` 组成主键；全局工作流资源使用空字符串 |
| `resource` | string | `assets`、`image-history`、`video-history`、`config`、`skills`、`workflows` |
| `revision` | bigint | 非负递增版本，初值 0；成功写入后推进 |

GET 在资源锁内读取一致快照并返回 ETag，写入在同事务中校验 If-Match、修改业务及对象引用、推进版本。业务失败回滚。公共工作流可被其他账号读取，因此 `workflows` 使用全局版本；其他资源按账号隔离。

### business_tombstones

素材及图片分类整体快照中的持久删除身份，不保存已删除内容。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `user_id` | string | 所属账号 |
| `resource` | string | `assets` 或 `image-history/categories` |
| `entity_id` | string | 已删除的素材／分类 ID |

三列构成联合主键。快照移除实体时与快照写入一起记录；后续即使携带最新版本，也不能将相同 ID 放回。新的实体使用新 ID，不以旧列表自动恢复删除内容。

### creative_workflows

个人／公开创作工作流模板，不是画布模板。列表及 CRUD 通过全局 `workflows` 版本协调，所有权约束保持不变。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 工作流主键 |
| `owner_user_id` | string | 所属账号 |
| `scope` | string | `private` 或 `public` |
| `name` / `category` / `description` | string | 名称、分类与说明 |
| `data` | text | 变量、提示词和生成配置 JSON |
| `created_at` / `updated_at` / `last_run_at` | string | 创建、更新及运行时间 |
| `deleted_at` | timestamp | 软删除时间，活动行为空；保留删除身份阻止旧端重建 |


### storage_objects

服务端 S3/MinIO 媒体文件索引表，不保存画布、素材列表或生成记录；对象的业务引用单独保存在 `storage_object_refs`。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 文件 ID，前端存储 key 使用 `server:<id>` |
| `provider_id` | string | 创建文件时使用的服务端 Provider ID，当前为 `server-s3` |
| `bucket` | string | S3/MinIO Bucket |
| `object_key` | string | Provider 内相对对象路径，唯一索引 |
| `public_url` | string | 内部保存的对象相对路径，不对客户端暴露为公开地址；读取接口按权限返回临时 `url` 与 `expiresAt` |

| `mime_type` | string | 媒体 MIME 类型 |
| `bytes` | number | 文件字节数 |
| `duration_ms` | number | 缓存时长（毫秒），0／空值表示尚未取得 |
| `duration_source` | string | 时长来源：`request`／`generated`／`probe` |
| `width` | number | 媒体原始宽度；一般上传链路未写入时为 `0`，作品媒体副本可保存经校验的发布尺寸 |
| `height` | number | 媒体原始高度；一般上传链路未写入时为 `0`，作品媒体副本可保存经校验的发布尺寸 |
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

文件 `bytes` 已持久化，但账号总量没有独立累计字段或统计表。`GET /storage/usage` 按 `created_by` 在数据库执行 `SUM(bytes)`／`COUNT(*)`，不读取来源 JSON、引用或全部文件正文。分类及项目统计另行按引用聚合，文件详情在数据库 `LIMIT/OFFSET` 分页后才读取当前页的来源字段；读取接口不再扫描画布／视频历史并回写来源。本轮复用对象和引用索引，不增加表、累计计数器或迁移。

### storage_thumbnail_jobs

私有图片／视频预览的持久化任务队列；原文件索引和首次任务在同一事务提交，不保存媒体字节、浏览器票据或 S3 签名地址。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `object_id` | string | 源文件 ID，主键；同一对象只有一个任务 |
| `status` | string | `pending`、`running`、`ready`、`failed` |
| `attempts` | number | 已领取次数，派生失败最多尝试三次 |
| `lease_id` / `lease_until` | string / timestamp | 当前 worker 身份及一分钟租约；过期任务可重新领取 |
| `available_at` | timestamp | 待执行或退避后可领取时间 |
| `last_error` | string | 固定失败分类，不保存 URL、凭据或 FFmpeg 原始输出 |
| `created_at` / `updated_at` | timestamp | 入队及状态更新时间 |

每个进程两个 worker，以 PostgreSQL 行锁和 `SKIP LOCKED` 领取；完成写入校验租约身份，旧 worker 不能覆盖重领后的任务。优雅退出归还未完成任务，异常退出后等待租约过期；已完成缓存缺失时，授权 `GET` 可重置为待执行。只读状态接口和 `HEAD` 不创建任务，终态失败不因轮询无限重试。索引覆盖 `(status, available_at)` 和 `lease_until`。

### storage_object_refs

对象与画布项目、素材、生图／视频历史、画布任务及作品演示的多对多引用。项目引用合并当前 `flows.data`、`canvas_projects.workspace_data`／`metadata_data` 及全部保留的 `flow_versions.data`，在同一项目锁内扫描并替换引用，避免旧响应清掉新历史媒体。启动重建也包含历史；删除项目同时删除其版本及引用。项目引用／独占用量因此包含可恢复历史媒体，不会因删掉当前节点就立即释放历史仍需的对象。作品引用由服务端专用 `showcase_files` 生成，与作者是否活跃无关。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `object_id` | string | `storage_objects.id`，联合主键 |
| `ref_type` | string | `project`、`asset`、`image_log`、`video_log`、`canvas_image_task`、`canvas_audio_task`、`image_operation`、`canvas_generation_attempt`、`canvas_generation_output`、`showcase` |
| `ref_id` | string | 项目、素材、记录、任务或作品 ID |
| `user_id` | string | 所属用户，联合主键；画布项目 ID 由前端生成，不同用户可以相同 |

联合主键 `(object_id, ref_type, ref_id, user_id)`。索引：`(user_id, ref_type, ref_id)`、`(user_id, object_id)`。收录稳定 `server:<id>` 或严格相对 `/api/files/:id/content` 引用，包含生成参考、合成输出及导演台媒体；普通上传当时不写业务引用。引用仅用于生命周期和用量，不授予读取、发布或克隆权限。

用量分类按画布、素材、生图、视频、作品、其他引用、无引用的优先级互斥归类，分类合计等于对象总量。旧任务及图片操作通过所属项目关联，关系输出通过 attempt 关联项目；项目占用对同一对象去重，不同项目可共享对象。删除预估按整组选中项目判断所有引用，任何跨账号、未选中项目或不可随项目删除的引用均阻止释放。关系任务及输出历史当前保留，因此即使所属项目被删除也不计入可释放空间；该统计规则不代表完整关系生命周期已完成。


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

视频生成任务表。平台 `/videos` 在联系供应商前事务保存本地任务、执行请求和输入文件引用，返回 `queued`；后台每 5 秒扫描数据库，原子认领后单次派发，并查询已知供应商任务。重启可接续未派发队列和已有供应商 ID 的查询；派发中断只标记待确认，绝不据缺失供应商 ID 重发。浏览器关闭不影响后台处理；浏览器直连与关系画布任务不在本次队列恢复范围。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键；平台受理使用独立本地客户端 ID，无客户端 ID 时生成 `client_video_task_` ID |
| `user_id` | string | 用户 ID |
| `user_display_name` | string | 用户显示名 |
| `model` | string | 平台模型名称，配置映射时为别名 |
| `upstream_model` | string | 受理时上游模型快照，仅服务端使用，不随映射变更 |
| `channel_id` | string | 模型渠道 ID |
| `channel_name` | string | 模型渠道名称 |
| `source` | string | 任务来源：`video-workbench`、`canvas` |
| `source_id` | string | 来源内 ID，画布任务记录项目 ID，视频创作台为空 |
| `upstream_task_id` | string | 上游任务 ID |
| `upstream_video_id` | string | 上游视频 ID，例如 Agnes 的 `video_...` |
| `status` | string | `queued`、`dispatching`、`submitted`／`processing`、`submission_unknown`、`completed`、`failed`；待确认不是可自动重发的失败 |
| `progress` | number | 生成进度，0-100 |
| `seconds` | string | 视频秒数 |
| `size` | string | 视频尺寸 |
| `video_url` | text | 完成后的视频地址，优先对象存储公开链 |
| `storage_key` | string | 对象存储键，形如 `server:<id>` |
| `error` | text | 失败摘要 |
| `error_detail` | text | 失败详情或最近一次轮询错误详情 |
| `request_body` | text | 创建任务时的请求摘要 |
| `request_payload` | bytea | 不可变可执行请求，仅服务端使用，不含渠道凭据，不返回浏览器 |
| `request_content_type` | string | 执行请求类型，保留 multipart boundary |
| `input_object_ids` | text | JSON 文件 ID 列表，受理同事务检查所有权并建立 `video_task` 引用 |
| `dispatch_started_at` | string | 原子派发认领标记；写入后不自动再次提交供应商 |
| `response_body` | text | 创建任务时的响应摘要 |
| `last_response` | text | 最近一次状态响应摘要 |
| `credits` | number | 已结算的实际算力点；受理和待核对阶段不把冻结金额记为已消费 |
| `billing_id` | string | 持久计费订单 ID，HTTP、Agent、后台轮询共用 |
| `billing_usage_json` | text | 从原始供应商响应保留的规范化用量，防止响应适配丢失 Token/时长 |
| `provider_status` | string | 独立保存供应商权威状态；内容尚未可下载时仍可完成计费，界面任务继续等待内容 |
| `media_expired_at` | string | 原视频地址返回 404／410 且没有本地副本时写入；任务状态与账单不变，后台轮询不再下载，恢复接口返回已过期 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `started_at` | string | 上游开始时间 |
| `completed_at` | string | 完成时间 |
| `last_polled_at` | string | 最近轮询时间 |

后台按最近调度时间和创建时间分批扫描，更新调度时间避免旧任务阻塞后续任务。模型、原渠道、请求及派发标记不允许由后续进度保存覆盖。待确认或仍运行的持久任务不能删除；新持久任务不参与自动十分钟清理，终态显式删除同时释放输入引用。任务认领、账单预留和供应商 HTTP 不是跨系统事务，不保证供应商 exactly-once；崩溃遗留账单或未知结果需核对，不自动重发。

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

删除成果记录时只软删除当前用户对应记录，并清空该行 `payload_json`；永久保留记录 ID、任务 ID 和结果 ID 等删除身份，防止旧端重新 upsert。删除、后台回填、历史内容及对象引用更新共用资源事务和版本，不再按七天物理清理删除身份。

### image_generation_logs

生图工作台成果历史表，前端通过版本化历史接口读取及写入；字段设计和永久软删除策略与 `video_generation_logs` 一致。图片分类快照与此表共用当前账号的 `image-history` 版本。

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
| `prompt` | text | 提交时的音频描述与演绎提示词 |
| `audio_url` | text | 完成后可播放音频 URL；Seed-Audio 完成后为服务端存储地址 |
| `storage_key` | string | 播放音频存储对象 key |
| `mime_type` | string | 播放音频 MIME |
| `bytes` | number | 播放音频字节数 |
| `duration_ms` | number | 实际播放音频时长（毫秒） |
| `original_duration_ms` | number | Seed-Audio 返回的原始生成时长（毫秒），与变速后的播放时长分开保存 |
| `subtitle_storage_key` | string | 可选字幕 JSON 存储对象 key |
| `subtitle_url` | text | 可选字幕 JSON 服务端 URL |
| `download_storage_key` | string | 可选原始下载产物存储对象 key，例如 PCM |
| `download_url` | text | 可选原始下载产物服务端 URL |
| `download_mime_type` | string | 可选原始下载产物 MIME |
| `error` | text | 失败摘要 |
| `error_detail` | text | 失败详情 |
| `created_at` | string | 创建时间 |
| `updated_at` | string | 更新时间 |
| `started_at` | string | 开始时间 |
| `completed_at` | string | 完成时间 |

索引：`idx_canvas_audio_tasks_user_source_node (user_id, source, source_id, node_id)`


### public_configs

公开基础配置表，唯一配置行的 `id = 1`；各类默认模型存为字符串列。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | number | 主键，约束为 1 |
| `default_model` / `default_image_model` / `default_video_model` / `default_text_model` / `default_audio_model` | string | 各类默认模型 |
| `system_prompt` | text | 通用提示词投影 |
| `image_system_prompt` / `video_system_prompt` / `text_system_prompt` | text | 图片、视频、文本系统提示词 |
| `workflow_system_prompt` / `workflow_agent_prompt` | text | 工作流运行与创建提示词 |
| `allow_custom_channel` / `allow_user_remote_channel` / `allow_register` | bool | 本地渠道偏好、共享渠道及注册配置；当前登录账号共享渠道由服务端统一开启 |
| `storage_mode` / `video_reference_input_mode` | string | 公开存储模式及视频参考输入模式 |
| `allow_user_provider` / `allow_user_global_provider` | bool | 存储偏好标记，不替代环境变量的对象存储配置 |
| `created_at` / `updated_at` | string | 创建及最近保存时间 |

### public_model_options

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 主键，公开列表中的模型名 |
| `position` | number | 显示顺序 |

渠道公开信息由私有渠道实时生成，不重复保存公开渠道 JSON。

### model_prices

模型计量价格主表；未出现的模型是未定价，不代表免费。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 主键，实际调用模型名 |
| `type` | string | `text` / `image` / `video` / `audio` |
| `position` | number | 价格显示顺序 |
| `usage_source` | string | `request` 按请求快照计量，`result` 按成功结果计量；空值默认 result，Token 单位不支持 request |
| `reserve_credits` | number | 非零视频 Token 模式的固定预冻结点数；文本保存为 0，按预计输入费用自动冻结 |
| `input_credits` / `output_credits` / `cached_input_credits` | bigint | 文本输入、输出、缓存单价，点/百万 Token |
| `audio_credits` | number | 音频成功请求单价 |
| `image_unit` | string | 图片计费方式：`request` 按次、`image` 按条（每张输出图片）；缺省保持按条 |
| `video_unit` / `video_token_field` | string | 视频计费单位及明确的 Token 字段 |

### image_price_tiers / video_price_tiers

| 表 | 联合主键 | 其他字段 |
| --- | --- | --- |
| `image_price_tiers` | `model, size, quality` | `credits` 按主表的图片单位计价，`position` 档位顺序 |
| `video_price_tiers` | `model, size, audio, ref_video` | `ref_video` 取 `any`、`on`、`off`，表示是否带参考视频；`credits` 按主表的视频单位计价，`position` 档位顺序 |

通用图片计价仅保存一条 `size=auto, quality=auto` 档位，通用视频计价仅保存一条 `size=auto, audio=any, ref_video=any` 档位；不按尺寸、质量或音频组合展开。同一模型另有一条 `model_prices` 主记录。手动增加的精确档位独立保存，即使价格与通用档相同也不折叠；反复保存不增加档位。

公开配置按模型、价格、提示词、访问控制分别保存，只更新本组列和子表；私有配置单独保存。单例配置行串行化公开组的并发写入，读取使用一致性快照，价格及档位在同一事务提交，不会出现新价格配旧档位。价格保存不会改模型列表、提示词、注册开关或私有渠道；移除档位及显式 false、0 均会保存。计费订单仍使用自己的价格快照。

不读取、不迁移旧 `settings.public` JSON，也不在启动时清理历史行。切换新版后需重新填写并保存公开配置和模型价格。

### settings

只读写 `private` 配置行，继续以 JSON 保存私有配置。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `key` | string | 主键，当前仅使用 `private` |
| `value` | json | 私有配置内容 |
| `created_at` / `updated_at` | string | 创建及最近保存时间 |

保存后端渠道密钥、提示词同步与日志配置。对象存储读取环境变量，不通过管理页面修改；公开 HTTP 配置对象的结构见 `system-settings.md`。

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
| `protocol` | string | 协议，支持 OpenAI、Gemini、H32API、APIMart、MiMo、Volcengine Speech；不恢复 KIE、Grok2API 或旧 MiniMax 专用协议 |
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

### ai_call_logs

AI 调用日志表。共享模型请求的 `billing_id` 关联本次预冻结账单；本地直连、前置失败及无账单诊断记录为空。视频轮询是独立请求，不继承创建任务请求的账单 ID。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `billing_id` | string | 可为空，关联 `billing_charges.id`，建立索引 |

### credit_logs

用户算力点变更流水表，记录后台调整、冻结、成功结算及失败解除冻结。余额、冻结额、订单状态和流水在同一数据库事务中更新；`related_id` 关联计费订单，重复终态不重复记账。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 主键 |
| `user_id` | string | 关联用户 ID |
| `type` | string | 类型：`admin_adjust`、`ai_freeze`、`ai_settle`、`ai_unfreeze`、`ai_consume`、`ai_refund` |
| `amount` | number | 本次余额变化；`ai_settle` 记录正数最终花费，其他收入／支出沿用有符号余额变化 |
| `balance` | number | 变动后的用户总余额 |
| `frozen_change` | number | 本次冻结额变化，冻结为正，解冻为负 |
| `frozen_balance` | number | 变动后的冻结余额 |
| `related_id` | string | 关联业务 ID，可为空 |
| `remark` | string | 备注 |
| `extra` | json | 扩展信息 |
| `created_at` | string | 创建时间 |

`type` 当前取值：

| 值 | 说明 |
| --- | --- |
| `admin_adjust` | 后台手动调整 |
| `ai_freeze` | 调用前冻结可用余额，总余额不变 |
| `ai_settle` | 成功结算单条流水；`amount` 为最终花费，`frozen_change` 同时记录释放的预冻结额 |
| `ai_unfreeze` | 旧版结算解除预冻结流水 |
| `ai_consume` | 旧版按快照价格与实际用量消费流水 |
| `ai_refund` | 确认失败或管理员核对后解除冻结，不额外增加总余额 |

### billing_charges

模型调用计费订单。价格和请求规格在预授权时固定，不保存提示词、媒体内容或渠道凭据；以订单主键和用户行锁串行化结算，避免重复回调或并发产生双扣、双退。

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 计费订单主键 |
| `user_id` | string | 用户 ID，索引 |
| `model` / `type` | string | 模型调用 ID 与 text/image/video/audio 类型 |
| `endpoint` | string | 调用入口，区别普通调用、工作流和 Agent 内部推理 |
| `status` | string | reserved / awaiting_usage / awaiting_payment / settled / refunded，索引 |
| `reserved_credits` | number | 冻结点数 |
| `actual_credits` | number | 实际应付点数；待补款时保留已确认的费用，不代表已扣款 |
| `pricing_json` | text | `ModelCost` 价格快照 |
| `request_json` | text | 尺寸、质量、音频档位、数量、预计时长及文本 `estimatedInputTokens` 等计价规格 |
| `usage_json` | text | Token、图片张数、视频时长／规格；`reported`、`estimated`、`requested` 互斥，分别标明确认用量、本地 Token 估算及成功后按请求快照计量；requested 时的时长不是供应商实际时长 |
| `reason` | text | 待核对、退款及人工处理依据 |
| `created_at` / `updated_at` | string | 创建及最近变更时间 |

`awaiting_usage` 和 `awaiting_payment` 保留冻结，预授权不会自动过期释放。管理员可带原因补录真实用量、重试原用量结算或确认失败后解冻；已结算和已退款订单保持终态，不能通过重复处理修改已完成金额。用户余额调整不得低于冻结额，存在待补款订单时禁止新共享调用。



## 全局模型与个人默认偏好

- `ai_models` 保存管理员配置的全局模型 ID、显示名称、类型、Provider、启用状态、排序、Capabilities JSON 和上下文窗口 `context_window_tokens`；全局启用或禁用对新注册用户、现有用户和管理员一致生效。
- `user_ai_models` 仅保存个人四类默认模型偏好，不保存 `is_enabled` 或权限状态；`user_id` 与 `ai_model_id` 组成唯一约束，不冗余保存模型 ID 字符串。它不是模型可用目录，没有记录不会阻止使用全局已启用模型。
- 保存个人默认模型时可直接建立所需偏好记录，无需预先授权；默认模型必须全局启用且类型匹配，同一用户每种类型最多一个默认值，不同类型互不影响。读取个人配置时从这些默认标记恢复四类偏好；默认偏好不能让已全局禁用的模型继续可用。
- 模型请求由后端按模型 ID 从私有渠道中选择匹配模型，用户默认偏好不参与权限判断；渠道 API Key 不会返回给浏览器。计费、限流及账号登录和禁用规则保持不变。
- 用户级 NewAPI 登录凭据和 Token 表不再属于当前模型；启动不再创建 `user_newapi_credentials` 或 `user_new_api_tokens`，个人默认偏好与后台私有渠道分开管理。

## anatomy_projects

账号私有图解项目，主键为 `(user_id, id)`；所有读取与更新必须同时带当前用户 ID。

| 字段 | 用途 |
| --- | --- |
| user_id / id | 当前账号与服务端生成的 UUID |
| title / prompt | 标题与生成需求 |
| svg | 已经服务端安全校验并规范化的 SVG 文本 |
| example | 内置示例标识，只有百分表／桌面电脑；此时 svg 留空，不存可执行交互代码 |
| created_at / updated_at | UTC RFC3339Nano 字符串；按账号及更新时间建立联合索引 |

列表只选摘要字段，打开单个项目才读取 SVG。当前为最后一次保存的快照，不含历史版本或生成任务表。

### Anatomy HTML 作品字段补充

`anatomy_projects` 新增 `html`（text，自包含交互作品，保存前校验并注入 CSP）和 `report`（text，制作与待验收说明）。与 SVG/内置 example 共用账号+项目 ID 权限隔离及更新时间；列表不返回 HTML 正文。新设计直接由 GORM 模型建表/更新，不增加旧数据迁移或兜底。

### 老画布视频恢复标记

`video_tasks.recovery_only` 为布尔列，非空，默认 `false`，只供服务端使用、不输出 JSON。显式恢复旧画布原任务时设为 `true`；没有可执行生成请求，不绑定新账单，派发认领拒绝该标记，计费终态处理直接跳过，终态自动清理排除该记录。恢复仅关联／查询原任务，不推断历史账单已经结算。启动时沿用现有 AutoMigrate 增加列，本轮未启动业务应用或执行业务数据库迁移。

## wangpai_usage_days

王牌 AI 渠道的逐日用量快照，按 `channel_id` + `date` 唯一，来源 `GET /api/v1/usage`。`credits_spent` 为上游飞行币，含进行中任务，不等同平台算力点；`done` 按上游数据库状态统计，可能包含媒体尚未入库的任务，对账差异需标注原因。
