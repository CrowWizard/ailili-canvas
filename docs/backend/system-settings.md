---
title: 系统配置数据结构
description: 公开配置关系表、私有配置及 HTTP 对象结构说明
---

# 系统配置数据结构

公开配置按明确字段存入 `public_configs`，模型列表存入 `public_model_options`，价格和档位分别存入 `model_prices`、`image_price_tiers`、`video_price_tiers`，均不使用 JSON 列。`settings` 表只读写 `private` JSON 配置。详细字段见 [数据库结构](./backend-database.md#public_configs)。

后台公开配置分为「模型与默认值」「模型算力点」「系统提示词」「访问控制」，每组有独立保存按钮，只提交本组内容；没有公开配置总保存按钮或整体 JSON 编辑。其他组未保存的草稿不会被提交或回填覆盖。私有配置保留原编辑方式，但只保存私有配置。

私有配置中的 `usageReport` 用于 new-api 上游消耗同步和日报 Webhook。同步任务复用每个渠道的 API Key，请求渠道根地址下的 `/api/log/token`，只查询 `type=2` 消费记录。`dailyCron` 默认每天 09:00，按 `Asia/Shanghai` 统计前一天；`syncCron` 默认每 10 分钟。`dailyEnabled` 和 `thresholdAlertsEnabled` 分别控制日报与告警（未设置时默认开启），`overlapMinutes` 是默认重叠窗口（1–1440 分钟，默认 10）。渠道的 `upstreamUsage.dailyThreshold` 只比较 new-api 原始 `quota`，不换算货币单位；渠道可覆盖重叠分钟数。`pageSize` 达到返回上限时会记录同步错误、保留游标以便重试，避免静默漏算。管理员可手动同步并查看各渠道最近状态及错误。

`GET /api/settings` 和管理员 `GET /api/admin/settings` 的读取对象不变，HTTP 响应仍为 `{ code, data, msg }`。写入使用 `POST /api/admin/settings/public/models|pricing|prompts|access` 及 `/api/admin/settings/private`，请求和响应只包含本组；旧整体写入入口已移除。字段见 [接口约定](./api-response.md#系统配置)。

读取配置以一条 PostgreSQL 聚合查询获取私有配置、公开字段、模型及价格档位，使用同一语句快照，减少串行数据库往返；不增加进程缓存，其他实例成功保存的设置在下一次读取可见。保存计价时批量读取模型类型，避免逐模型查询。普通用户响应仍不包含渠道密钥。

**切换提醒：不兼容或自动导入旧 `settings.public` JSON，需重新填写并保存公开配置及价格；未定价模型保持拒绝调用，不会默认免费。**

## 公开配置 HTTP 对象

```json
{
  "modelChannel": {
    "availableModels": ["gpt-5.5", "gpt-image-2", "video-example"],
    "modelCosts": [
      { "model": "gpt-5.5", "type": "text", "reserveCredits": 0, "text": { "inputCredits": 1000, "outputCredits": 4000, "cachedInputCredits": 100 } },
      { "model": "gpt-image-2", "type": "image", "reserveCredits": 0, "image": { "rules": [{ "size": "1024x1024", "quality": "high", "credits": 10 }] } },
      { "model": "video-example", "type": "video", "reserveCredits": 0, "video": { "unit": "second", "rules": [{ "size": "720p", "audio": "any", "credits": 2 }] } }
    ],
    "defaultModel": "gpt-image-2",
    "defaultImageModel": "gpt-image-2",
    "defaultTextModel": "gpt-5.5",
    "systemPrompt": "",
    "allowCustomChannel": true
  },
  "auth": {
    "allowRegister": true
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `modelChannel` | object | 模型渠道公开配置组 |
| `auth` | object | 认证相关公开配置 |

`modelChannel` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `availableModels` | string[] | 公开渠道模型列表；保存设置时会自动合并所有已启用私有渠道的模型，不替代 `ai_models` 的全局启用校验 |
| `modelCosts` | object[] | 按全局模型类型配置计价规则；调用前冻结、完成后按实际用量结算，未定价拒绝共享渠道调用，显式填写 0 才表示免费 |
| `defaultModel` | string | 默认模型，从 `availableModels` 中选择；为空或失效时优先选择文本模型 |
| `defaultImageModel` | string | 默认图片模型，从 `availableModels` 中选择；为空或失效时优先选择 `seedream`、`image`、`gpt-image` 模型 |
| `defaultVideoModel` | string | 默认视频模型，从 `availableModels` 中选择；为空或失效时优先选择 `seedance`、`video` 模型 |
| `defaultTextModel` | string | 默认文本模型，从 `availableModels` 中选择；为空或失效时优先选择非图片/视频模型 |
| `systemPrompt` | string | 系统提示词 |
| `allowCustomChannel` | boolean | 保留的本地渠道偏好开关；不能绕过登录账号的全局模型启用校验和后台私有渠道 |

系统默认模型在「系统设置 → 公开配置 → 模型与默认值」选择，点击「保存模型与默认值」后生效，不需要在每个模型上额外添加默认开关。新账号或尚未保存个人模型偏好的账号直接继承；已保存且仍可用的个人选择优先。个人未指定或原选择已停用时，使用对应类型的有效系统默认值，再回退到可用模型；没有可用模型则保持未配置，不虚构模型。加载模型目录不会把临时回退值保存为个人选择，目录和系统设置的返回顺序不改变最终结果。

个人配置的云端读取为权威结果：确认未配置某类个人模型时，清除该类本地缓存选择，继续继承系统默认；读取失败仍提示失败，不将失败当作空配置。打开表单、刷新配置和保存成功使用同一应用边界，未保存的表单草稿不写入已确认配置。

### 模型算力点

后台入口为「系统设置 → 公开配置 → 模型算力点」。每项包含 `model`（实际调用模型 ID）、`type`（与模型管理一致）、`reserveCredits`（非零视频 Token 计价的固定预冻结点数；文本保存为 0），以及且仅有一个对应类型的价格对象。文本不再配置固定预扣，其他已知数量的类型按请求报价冻结。

| 类型 | 配置 | 结算规则 |
| --- | --- | --- |
| 文本 `text` | `text.inputCredits`、`outputCredits`、`cachedInputCredits`，单位均为点/百万 Token | `(总输入−缓存输入)×输入单价＋缓存输入×缓存单价＋输出×输出单价`，最后统一除以一百万 |
| 图片 `image` | `image.unit`：`request` 按次、`image` 按条（缺省）；`image.rules[]`：`size`、`quality`、`credits` | 精确尺寸／质量优先，`auto` 为通用回退；按次在成功输出至少一张时收一次，按条按实际成功输出张数收费；零输出不收费，参考图不计数 |
| 视频 `video` | `video.unit` 为 `second`、`request` 或 `token`；`rules[]` 为 `size`、`audio`、`credits` | 分别为点/实际秒数、点/完成视频、点/百万视频 Token；Token 模式的 `tokenField` 必须明确为 `output` 或 `total` |
| 音频 `audio` | `audio.credits`（点/次成功请求） | 保留明确的成功请求按次计费，不引入音频时长或 Token 计价 |

- 所有单价及冻结点数必须为非负整数；余额和实际账单使用整数点。一次请求先精确合计，再向上取整一次，最低结算单位为 1 点；不按流式片段取整。可通过更细的积分兑换比例表达较低货币单价。
- 图片按次模式预冻结一份档位单价，成功返回多张也只结算一份；按条模式预冻结请求张数乘单价，再按实际成功输出张数结算。画布批量生成若拆成多个服务端请求，每个请求独立计费，不把一次界面点击视为一次请求。已冻结账单使用包含 `image.unit` 的原价格快照，修改配置不重算历史费用。
- 价格字段必须显式填写，遗漏或 `null` 不会转为免费。文本按服务端预计输入 Token × 输入单价报价，一次向上取整；任一文本费率非零时至少冻结 1 点，全部显式为 0 才零冻结。`reserveCredits` 不参与文本报价，保存文本价格时归零。非零视频 Token 计价仍必须配置大于 0 的 `reserveCredits`；图片冻结请求张数报价，按秒视频冻结请求时长报价，按条视频冻结一条报价。冻结不是最终费用或消费上限。
- 图片规则的 `auto` 是该维度的通用匹配：依次选择精确尺寸＋精确质量、精确尺寸＋通用质量、通用尺寸＋精确质量、全通用。缺省请求参数仍记为 `auto`，不会反向匹配某个具体规格。视频依次选择精确尺寸＋精确音频、精确尺寸＋`any`、通用尺寸＋精确音频、通用尺寸＋`any`；`1280x720` 与 `720p` 等价。采用报价时的明确规格；上游明确报告冲突规格则进入人工核对，不执行完成后擅自涨档位价格。
- 只填写通用价格时，图片仅保存一条 `auto/auto`、视频仅保存一条 `auto/any` 规则，不展开全部规格；手动配置的精确覆盖保留。预冻结与结算使用同一套匹配及账单快照；请求未指定规格时，上游返回具体规格不导致补套更贵精确档，最终仍按实际成功张数／时长结算。
- Chat/Responses 的输出包含推理 Token，不再重复加算；Gemini 输出按候选输出与 thoughts 合计。缓存属于总输入的一部分，先从非缓存输入中扣除。视频只使用实际计费单位用量，不用请求时长冒充最终生成时长，也不默认选择总 Token。
- 文本优先按供应商明确报告的 usage 结算，包括明确的零用量；仅在完全未提供 usage 且响应完整成功时，才用本地估算的输入与输出结算，并记录 `estimated: true, reported: false`。usage 为 `null`、缺字段、非法、传输中断、截断或失败均不得转为本地估算。流式文本和工具参数先聚合再分词，不逐片段计数。
- 本地估算采用内置词表的 `tiktoken-go/tokenizer`：旧 GPT 使用 cl100k，新 GPT 及其他模型使用 o200k 近似；消息、工具定义、工具参数及可见推理文本纳入估算。图片／音视频／文件输入使用固定预算，不下载 URL，也不按 base64 字节计文本 Token。本地估算不是供应商原生统计，不推测缓存或不可见推理用量；估算结算的缓存输入为 0。
- Wan3 请求的分辨率读取 `metadata.parameters.resolution`，例如 `720P`；支持读取该参数组的音频标记。已有顶层参数优先；具体规格没有匹配规则且未配置通用规则时仍拒绝报价，不会自动免费。
- 每个账单保存当时价格、请求规格（含 `estimatedInputTokens`）及用量来源快照。改价不影响已冻结账单；文本成功推理即使随后动作 JSON/工作流草稿校验失败，也按本次用量结算，纠错请求独立计量。

### 冻结、结算与人工核对

用户 `credits` 是总余额，`frozenCredits` 是暂占金额，`availableCredits = credits − frozenCredits`。冻结不改变总余额；结算解除冻结并扣实际费用；明确失败退款只解除冻结，不增加总余额。

账单状态为 `reserved`（已冻结）、`awaiting_usage`（用量/结果不确定）、`awaiting_payment`（实际费用超出剩余可用余额）、`settled`、`refunded`。文本仅按上述完整成功且未提供 usage 的边界允许本地估算；其他缺失/无效用量、传输超时和断连保留冻结，不自动免费或退款。视频受理不算完成，供应商终态和内容下载/持久化状态独立。重复轮询、终态回调及人工重复操作不能重复扣费或退费。

无法可靠结算的用量、未知结果和崩溃遗留冻结由管理员在「算力点日志 → 模型账单核对」查看价格、用量及来源快照，填写核对原因后补录真实用量结算，或确认失败后退还冻结。待补款账单保留原冻结和已知费用及用量来源，禁止该用户发起新的共享调用；补足余额后可重试原用量结算。管理员不能把总余额调到冻结金额以下。预授权不自动过期释放，避免上游仍在执行时被免费化。

该改造不包含在线充值、订单、会员或套餐。画布、服务端 Agent 和 AI 请求均需要真实账号，不再提供访客本地画布或访客 BYOK 服务端执行入口。

用户侧请求模式：

| 模式 | 说明 |
| --- | --- |
| 后台私有渠道 | 所有已登录账号统一使用后端 `/api/v1/*` 代理接口；校验模型全局启用状态后，按模型 ID 匹配 `private.value.channels` 中的可用渠道，不进行逐用户模型授权 |

登录账号的可用模型由后台 `/admin/models` 维护的全局启用状态统一决定，对新注册用户、现有用户和管理员一致生效。新用户无需预先创建 `user_ai_models` 记录即可查询和使用模型；用户管理不提供逐用户模型授权入口。账号登录和禁用、计费及限流规则不变。

在“全局模型”新增或编辑文本模型时配置“上下文窗口（tokens）”，默认 32768、至少 4096，须按供应商真实能力填写。Agent 每次执行读取当前所选文本模型的后台窗口；保存后无需重启，不再从环境变量读取窗口或模型 profile。Agent 面板的模型选择只影响当前画布，不改个人全局默认模型；执行中不能切换。

个人设置仍可选择文本、图片、视频、音频四类默认模型，`user_ai_models` 仅保存这些默认偏好，不保存 `is_enabled` 或权限。保存时仅允许全局启用且类型匹配的模型，无需预先授权；默认偏好不会改变模型可用范围或后台私有渠道选路。

配置弹窗以 `/api/models` 返回的全局已启用目录为可选项和校验依据，目录加载完成后再允许提交。显示和保存使用同一份生效配置：失效的旧默认值不再提交，无可用音频模型时音频默认值为空，不要求管理员额外添加音频模型才能保存其他偏好。用户配置不保存或恢复全局派生模型列表和公开渠道目录；旧目录缓存不能覆盖当前后台目录，后端模型有效性校验保持不变。

`auth` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `allowRegister` | boolean | 是否允许用户注册，默认允许；关闭后注册入口隐藏，注册接口拒绝新用户创建 |

账号使用本地用户名和密码登录；当前不提供 Linux.do 登录、用户级 NewAPI 登录、Token 管理或同步接口。

无有效 token 时保持未登录，不能使用画布；有效 token 恢复真实账号并跨标签同步，任一标签页登出后其他标签页同样隐藏业务界面并要求登录。`GET /api/settings` 需要登录；未登录表单仅通过公开 `/api/auth/options` 读取注册开关，完整认证约定见 [接口响应](./api-response.md#登录与接口鉴权)。


## private.value

```json
{
  "channels": [
    {
      "protocol": "openai",
      "name": "默认渠道",
      "baseUrl": "https://api.example.com",
      "apiKey": "sk-xxx",
      "models": ["gpt-5.5", "gpt-image-2"],
      "weight": 1,
      "enabled": true,
      "remark": ""
    }
  ],
  "promptSync": {
    "enabled": true,
    "cron": "0 0 * * *"
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `channels` | object[] | 模型渠道列表 |
| `promptSync` | object | GitHub 远程提示词定时同步配置 |

`channels` 每项字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `protocol` | string | 协议，支持 OpenAI、Gemini、H32API、APIMart、MiMo |
| `name` | string | 渠道名称 |
| `baseUrl` | string | 渠道接口地址 |
| `apiKey` | string | 渠道密钥 |
| `models` | string[] | 该渠道可用模型 |
| `weight` | number | 渠道权重；同一模型有多个可用渠道时按权重随机 |
| `enabled` | boolean | 是否启用 |
| `remark` | string | 备注 |

后端调用模型时，会从已启用、已配置 `baseUrl` 和 `apiKey`、且 `models` 包含目标模型的渠道中选择一个。

登录账号的渠道选择由服务端统一处理，渠道密钥不返回普通用户浏览器。共享 AI 请求使用 Redis 用户频率限制及按文本、图片、视频、音频划分的每实例并发池；具体合入验收项见待测试文档。

对象存储统一读取 `STORAGE_*` 环境变量，不从管理页面或个人设置接受 S3/WebDAV 凭据。数据库保留的存储配置结构不代表当前开放个人存储入口。

`promptSync` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `enabled` | boolean | 是否开启定时同步，默认开启 |
| `cron` | string | Cron 表达式，默认每天 0 点 |

## 数据库慢查询日志

`DATABASE_SLOW_QUERY_THRESHOLD_MS` 默认 `200`，必须为可表示的正整数毫秒。达到阈值的 GORM 查询独立写入 `AI_LOG_DIR` 同级的 `database-slow/database-slow-YYYY-MM-DD.jsonl`；默认目录为 `data/logs/database-slow/`，按 UTC 日期切分，写入时保留当天及此前 13 天文件，不与 AI 请求正文混存。

每行包含耗时、阈值、行数、调用位置、SQL 模板、失败标记及可用的请求 ID。绑定参数不展开；PostgreSQL 词法分析器移除原始 SQL 的字面量和注释，超长或无效 SQL 不记录正文；数据库错误仅保留 SQLSTATE 或错误类型，不写令牌、密钥、提交 JSON 或错误详情。目录权限 `0700`、文件权限 `0600`；启动时目录不可写则明确失败，运行时追加失败写入普通服务日志。该日志记录数据库查询耗时，不代表整个 HTTP 请求或上游 AI 耗时。

