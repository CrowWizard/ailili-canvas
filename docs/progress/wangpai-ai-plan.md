---
title: 王牌 AI 接入计划
description: 王牌 AI 独立生成协议、渠道类型、视频任务适配与用量对账的实施计划
---

# 王牌 AI 接入计划

## 决策摘要

- 新增渠道协议 `wangpai`，不复用 openai、newapi、apimart。王牌 AI 是 modelId + inputs 的 schema 化异步生成协议，路径、请求体、状态和结果字段都与现有协议不同。
- 复用现有视频任务、存储转存、算力点计费和渠道模型别名体系；只新增协议适配层。上游 `wp_` 模型 ID 通过渠道别名暴露为平台模型名，业务层、定价、VIP、日志仍用平台名，只有出站时解析为 `modelId`。
- 任务结果只看 `generation.status`，不看 HTTP 状态。200 也可能是 failed；processing、progress 99 且 resultUrl 为空仍未交付。
- 上游成本是飞行币，平台收费是算力点，两者分开记录，不做换算假设。退款到账以上游余额或账本为准，不以 failed 条数推断。

## 协议要点

- 提交：`POST /api/v1/generations`，body 为 `modelId`、`inputs`，可选顶层 `callbackUrl`；强烈建议带 `Idempotency-Key`。
- 查询：`GET /api/v1/generations/{id}`，每 5 到 10 秒轮询；终态为 done 或 failed。failed 不计费。
- 列表：`GET /api/v1/generations`，按 cursor 分页，只返回本 key 的任务，不触发收尾。
- 账户：`GET /api/v1/account` 返回 credits、dailyCap、usedToday、remainingToday、webhookSecret。
- 对账：`GET /api/v1/usage?month=YYYY-MM`，按北京时间日界返回逐日 done、failed、processing、byDuration、byTier、creditsSpent。
- 模型目录：`GET /api/v1/models` 返回各模型 inputs schema、options、priceTiers；本计划尚未拿到其真实响应，鉴权头格式也待确认。
- resultUrl 约 5 天过期，done 且有有效 resultUrl 后必须及时下载转存。

## 现状与差异

- `model.ModelChannel` 已有 `Protocol`、`Models`、`ModelAliases`，`UpstreamModel(platform)` 可把平台名解析为上游名，`wp_xxx` 直接作为上游模型名即可。
- `model.VideoTask` 已有 `UpstreamTaskID`、`ChannelID`、`UpstreamModel`、`RequestPayload`、`VideoURL`、`StorageKey`、`MediaExpiredAt` 等字段，可承载王牌任务；是否需要新增幂等键字段见步骤 2。
- 现有协议分支主要在 `service/media_provider.go`、`service/canvas_agent_media_request.go` 及视频派发与轮询代码中；`service/settings.go` 对 Protocol 做默认值处理。
- 现有上游用量同步 `service/upstream_usage.go` 针对 new-api 的 `/api/log/token`，不适用于王牌 AI，需要按协议分流。

## 实施步骤

1. **渠道类型与配置**：在渠道协议枚举、设置校验和管理端渠道表单增加 `wangpai`；BaseURL 填站点根地址，出站统一拼 `/api/v1/...`。模型列表可手填，也可后续用 `/api/v1/models` 拉取。
2. **创建任务适配**：在视频创建出站处按 `wangpai` 分支，把平台请求转换为 `modelId` 加 `inputs`。参数名按目标模型 schema 的 input id 映射，枚举值使用模型 options 内的值，参考素材使用站内或公网 URL，提示词的 `@N` 引用沿用文档规则。为每个任务生成并持久化一个 Idempotency-Key，网络超时只用同一 key 与同一请求重发。冲突 409 或带 generationId 的错误保留原任务身份，不换 key 重投。
3. **轮询与状态映射**：`wangpai` 分支用 `GET /api/v1/generations/{id}` 轮询，解析 `generation` 包装。processing 继续轮询；done 且 resultUrl 有效才进入转存；failed 按 `error` 码分支，不按 errorMessage 文案匹配。区分可重试（generation_rejected、reference_sync_pending）与不可原样重试（real_person_rejected、invalid_params、invalid_input 等），并保留 rejectedReferences 供前端提示。
4. **结果转存**：下载 resultUrl 并保存到项目存储，沿用有界下载、不泄露凭据、不跟随重定向的现有约束；转存成功后再结算算力点。超过 mediaExpiresAt 仍未取回视为失败并记录。
5. **计费**：平台算力点仍按平台模型定价和现有预扣、结算、退款流程。上游 `generation.cost`（飞行币）单独保存为上游成本，不混入算力点。上游 failed 时平台按现有失败规则退还算力点。创建前可调用 `/account` 自检余额与当日额度，402 与 429 映射为明确的渠道不可用错误。
6. **对账**：新增按渠道的王牌用量同步，调用 `/api/v1/usage` 按月拉取，保存日快照（done、failed、processing、creditsSpent）。与本地视频任务按日比对：本地 done 数、本地记录的上游飞行币成本之和对比上游 creditsSpent。注意上游 done 按数据库状态统计，可能含媒体未入库任务，creditsSpent 含进行中任务，差异需标注原因而非直接判错。补单时用 `GET /api/v1/generations` 分页列出，不带 status 全量翻页，逐条查单任务确认交付。
7. **定时与告警**：复用现有上游用量调度，按协议分流；余额与每日上限低于阈值时告警，沿用现有阈值与通知通道。
8. **Webhook（可选后置）**：首期仍以轮询为主。若后续启用 callbackUrl，需 https 回调地址、按 webhookSecret 验签、幂等处理重试；回调只作触发，最终状态仍以查询结果为准。
9. **前端与管理端**：渠道表单增加王牌类型；视频页按模型 schema 或现有能力配置展示时长、分辨率、比例选项；失败展示中文 errorMessage。无增量进度的模型用时长估算进度条。
10. **测试与文档**：用 httptest 覆盖创建体转换、幂等重放与 409、200 加 failed、processing 加 99 加空 resultUrl、done 转存、各 error 码分支、usage 解析与对账差异。更新 `docs/backend/backend-database.md`、`docs/backend/api-response.md`、`docs/progress/pending-test.md`、`docs/progress/todo.md` 与 CHANGELOG 的 Unreleased。

## 待确认事项

- 官方文档与 `/api/v1/models` 的真实响应，当前环境访问被 Cloudflare 拦截，字段以用户提供的文档片段为准。
- 鉴权方式（例如 Bearer API Key）与 key 级别权限未在片段中给出。
- 是否需要同步模型目录与 priceTiers 到平台定价，还是仍由管理员手动配置。
- 首期是否包含视频超分、增强、白膜等 perSecondBilling 模型，其计费秒数由上游读取视频后确定，平台预扣需要估算与事后校正策略。
- 图片、音频等非视频 outputType 是否纳入首期。

## 验收标准

- 王牌渠道任务全流程可创建、轮询、转存、结算，并且只按 `generation.status` 判定结果。
- 同一幂等键重发不重复扣费，冲突不换 key 盲目重投。
- 平台模型别名、定价、VIP 授权不受影响，出站使用 `wp_` modelId。
- 对账能按日展示本地与上游差异并给出原因分类，上游成本与平台算力点分开显示。
- 仅完成代码与单元测试不等于真实上游、浏览器与生产部署验收，未验证项在 pending-test 中标注。