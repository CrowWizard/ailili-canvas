---
title: 接口响应约定
description: 业务接口统一响应结构与前端处理约定
---

# 接口响应约定

## 渠道模型名称映射

- 私有渠道 models 保存上游名称，modelAliases 为“上游名称 → 平台名称”对象，例如 {"wan3.0-video":"wan3.0-video-pro"}。未配置时保持原名；别名必须非空且无首尾空白，键须属于该渠道模型，同渠道最终平台名称不能重复。不同渠道可暴露同名平台模型，沿用权重选择。
- 模型管理 modelId、公开候选、默认模型、价格、VIP 授权、客户端请求及历史账单使用平台名称。配置别名后原名不再作为该渠道路由入口；公开渠道不返回映射或凭据。
- 服务端完成平台授权及选渠道后，仅在供应商请求体、协议判断和 URL 构造时解析上游名称。JSON／multipart 只替换模型字段；Agent 降级和重试沿用上游名，日志保留平台名并记录实际上游名。
- 视频受理保存原渠道 ID 与上游模型快照，派发、查询、下载及关系视频恢复不随别名修改重新选渠道。快照不冻结 URL、密钥或协议；原渠道禁用／删除时返回不可用，不自动换渠道或重新生成。

## Seedance 视频渠道协议（已实施，待验收）

- `openai-seedance` 使用 `POST /v1/videos`，顶层为 `model`、必填 `prompt`、`seconds` 和 `metadata`。metadata 支持 `resolution`、`ratio`、`generate_audio`、`watermark`、`omni_reference_task_type`、`content`；参考图片／视频／音频使用带 role 的 image_url／video_url／audio_url 对象。
- 现有 content 文本转为 prompt，duration 转为 seconds，参考项进入 metadata.content；已按 metadata 格式传入的请求仍经过相同白名单。空提示词、错误对象／数组结构和缺失素材地址返回本地错误，不发送上游。此协议仅接受 JSON；平铺 `openai-seedance-tun` 保持原契约。
- 两种显式协议均查询 `GET /v1/videos/{id}`，必要时读取 `GET /v1/videos/{id}/content`；取得任务 ID 不表示生成完成。metadata 直属分辨率和音轨开关参与计价，参考视频按原递归识别逻辑计价。

## 视频能力限制一期（已实施，待验收）

模型管理的 `capabilities` 仍是 JSON 字符串，后台保留 JSON 编辑入口。普通平台视频模型显式配置 `video` 才启用限制；王牌普通生成模型默认启用 `wangpai-wan3` 并按目录收紧。其他顶层能力（例如 `imageOperations`）原样保留。以下是编辑器中的对象内容，不是将 `capabilities` 接口字段改成对象：

```json
{
  "video": {
    "template": "wan3.0-openai",
    "output": { "maxSeconds": 12 },
    "inputs": { "reference_image": { "maxCount": 3 } }
  }
}
```

- 模板为 `wan3.0-openai`、`seedance-2.0-openai`、`seedance-2.0-fast-openai`、`seedance-2.0-mini-openai`、`seedance-2.5-openai`。保存时展开完整 v1 规则；部分覆写深合并，只允许收紧模板，未知嵌套字段、`null`、重复列表值及扩大能力均拒绝。`maxCount=0` 禁用对应素材角色。
- `openai-seedance` 另有上述四种 Seedance 型号对应的 `*-metadata` 模板，允许参考音频，BYOK 按协议选择。平台可以保留更严格的 `*-openai` 规则；不会自动放宽已保存规则或任务快照。metadata 模板不能用于平铺协议。音频沿用适配器最多 40 项、单文件 100 MB 硬帽及模型总素材数约束，不代表供应商上限；未推定供应商音频时长限制，仍不允许仅参考音频。
- 输出支持分辨率、比例、秒数、智能时长和音轨限制。收紧时长／分辨率／比例后必须显式指定相应参数，避免供应商默认值越界；关闭 `generateAudio` 后必须显式传 `generate_audio=false`。本例应传例如 `seconds=6`，不能省略或用智能时长 `-1` 绕过上限。能力不修改独立的价格规则。

### 按模型配置时长和比例

各协议可复制的模型配置及声音、素材限制说明见[视频模型配置手册](video-model-settings.md)，包含 Wan 3、王牌 AI `wangpai-wan3` 和 Seedance 2.0／2.5 metadata／tun；王牌保持独立协议，不使用 `wan3.0-openai` 模板。

在管理后台的模型管理中编辑目标视频模型，将规则写入“Capabilities JSON”的 `video` 对象；已有其他顶层能力须保留。模型分别保存自己的规则，不能只改价格档位来限制时长或比例。

| 设置 | JSON 路径 | 含义 |
| --- | --- | --- |
| 生成时长 | `video.output.minSeconds`／`maxSeconds` | 本次要求生成的视频秒数范围 |
| 生成比例 | `video.output.ratios` | 可用比例，例如 `["16:9", "9:16"]`；`adaptive` 表示自适应 |
| 生成清晰度 | `video.output.resolutions` | 可用档位，例如 `["720p", "1080p"]` |
| 参考视频时长 | `video.inputs.reference_video.minSeconds`／`maxSeconds` | 每条参考视频的时长范围 |
| 参考视频累计时长 | `video.inputs.reference_video.maxTotalSeconds` | 全部参考视频的累计秒数，不是生成时长 |
| 参考音频时长 | `video.inputs.reference_audio.minSeconds`／`maxSeconds`／`maxTotalSeconds` | 每条和全部参考音频的秒数限制，仅适用于允许音频参考的模板 |
| 输入加输出总时长 | `video.combinations.maxInputVideoAndOutputSeconds` | 启用时限制参考视频累计时长与生成时长之和，例如 Wan 模板为 30 秒 |

以下是 `openai-seedance` 的 Seedance 2.0 模型收紧示例：生成 4–10 秒、仅横竖屏、参考视频每条 2–8 秒且全部不超过 12 秒。未写出的字段沿用模板，不表示关闭限制。

```json
{
  "video": {
    "template": "seedance-2.0-metadata",
    "output": {
      "minSeconds": 4,
      "maxSeconds": 10,
      "ratios": ["16:9", "9:16"],
      "resolutions": ["720p", "1080p"]
    },
    "inputs": {
      "reference_video": {
        "minSeconds": 2,
        "maxSeconds": 8,
        "maxTotalSeconds": 12
      }
    }
  }
}
```

Seedance 2.5 对应 `seedance-2.5-metadata`；平铺协议使用对应的 `*-openai` 模板，不支持参考音频；Wan 使用 `wan3.0-openai`。只能在当前模板内收紧，不能通过填写更大值扩展供应商能力，也没有任意模型通用的自定义模板。Seedance 2.5 平铺供应商实测仅接受 720p／1080p，默认模板仍含 480p，使用该渠道时应显式收紧，不能把模板默认值当作已验证契约。

前端从 `/api/models` 保留完整能力目录，按平台 `modelId` 精确读取服务端保存并展开的 v1 video 规则，不依赖别名包含供应商名称。视频工作台与画布共用设置面板，生成时长滑块、比例、清晰度、智能时长及参考素材提示按规则渲染；没有有效规则时保留现有模型分支。切换模型后，越界时长收敛到范围，失效比例／清晰度选用规则中的首个有效值，不在渲染期间改写已保存偏好。共享请求构造器再次应用同一规则，避免显示值与提交值不一致；明确使用 Seedance 平铺渠道时不显示其不支持的生成音频开关。

前端在提交前检查参考素材数量、可取得的字节数、已知单条／累计时长及组合，未知时长仍由服务端读取缓存或探测后最终校验。后台保存能力 JSON 后，需要刷新用户页面或重新加载模型目录，当前没有新增轮询、推送或跨页面即时刷新机制。结构化后台表单仍未实现。

### 请求校验与规则快照

- 平台模型保存、私有渠道保存和受理时检查所有关联启用渠道的上游身份与模板一致。模板只适用于 OpenAI／newapi 兼容协议；平台别名不参与供应商族识别。识别到 Wan／Seedance 上游名的兼容协议 BYOK 使用模板，未知 BYOK 不增加该限制；不自动给所有平台模型启用模板。
- 输入按首帧、尾帧、普通参考图片／视频／音频校验数量、字节上限、单段和累计时长及组合。参考素材的格式、尺寸、像素、比例、FPS 和透明度不再本地预检拦截，交给模型／供应商判断；输出参数限制仍有效。首尾帧与普通参考素材互斥，尾帧需要首帧；`input_reference` 根据托管素材 MIME 或外部字节的最小类型识别确定首帧／视频角色，再复查组合。Wan 允许仅参考音频；Seedance 的 `*-openai` 模板禁用参考音频，metadata 模板按独立契约启用，不直接照搬 Ark 原生能力。
- JSON 与 multipart 共用校验。时长使用 `seconds`／`duration`，冲突输出别名、`frames`／`num_frames`／`durationSeconds` 及影响输出边界的提示词弱参数被拒绝，不能依赖网关优先级绕过限制。请求体最多 80 MiB，素材最多 40 项；单文件读取硬帽 100 MB，模板可以更小。Seedance 图片 20 MB、视频 100 MB 是项目保守大小上限；fast／mini 分辨率仍需实测网关契约。规则中的参考格式／尺寸／FPS 字段不再作为本地拦截依据。
- 平台队列、关系视频与 Agent 接入结构校验及规则快照；执行入口在签发素材地址、计费和供应商 POST 前鉴权并读取托管素材记录。时长已有值时直接复用；缺少值时先关联同所属用户的已完成生成任务，优先取请求时长，再取生成结果时长，仍缺失才使用 FFprobe 并保存。浏览器传入的来源 JSON 不作为权威依据。外部 HTTP(S) 使用 SSRF 受限客户端；外部／内联音视频没有托管缓存时仍需探测。当前不支持原生 OSS／asset／file／link／draft 引用契约。
- 普通上传和预签名上传完成登记后，在同一事务排入独立时长任务，上传响应不等待 FFprobe。素材元数据返回 `durationMs`（毫秒，0 表示尚未取得）及 `durationSource`（`request`／`generated`／`probe`）；上传响应可返回已有 `durationMs`。新生成音视频在登记素材时优先写请求时长，没有有效请求值再用已有成品时长。该值用于素材时长限制，不保证是实际播放长度，不改变账单结算规则。
- 时长队列每进程 2 个 worker，前台补取与后台共享数据库租约；下载／探测共享每进程 2 个槽位，缓存命中不占槽位。校验上下文 2 分钟，单次 FFprobe 30 秒且输出最多 1 MiB。探测仅接受自包含封装，禁止播放列表及网络协议二次读取，这属于读取安全边界，不是模型格式支持判定。上述保护不等于进程隔离或总内存／总下载量硬预算。
- 视频创建 HTTP 拒绝和异步失败将常见格式／编码、尺寸、比例、FPS、时长错误转成中文提示，保留可读中文原因并隐藏地址／凭证；未知英文错误使用通用失败提示。结果或账单未确认时继续显示“勿重复生成”，不因错误翻译自动重发。Seed-Audio 独立参考校验与成品可解码验收保持原规则。
- 任务与关系尝试保存完整规则或显式 `null`；修改模板或后台能力不追溯替换已受理规则。身份快照仍使用原渠道与上游模型，原渠道协议改为非兼容协议时拒绝执行。graph0 Agent 的已准备请求仍在内存中，保存规则不代表新增了重启恢复 POST 能力；恢复查询不重新生成。

**边界：** 当前是素材预检，不是不可变素材托管。外部 URL 校验后仍作为原引用发给供应商，内容可能在两次读取之间变化，不能保证供应商读取的字节与预检相同。真实渠道、对象存储 ACL、数据库快照及进程重启、浏览器尚待验收；前端能力消费已本地实现，结构化后台表单仍属后续工作。

官方边界参考：[Wan 3.0](https://help.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)、[Seedance 原生 API](https://docs.volcengine.com/docs/ark/create-video-generation-task-api?lang=zh)。原生文档不代表部署网关已支持全部能力。

## 算力点查询与刷新

- `GET /api/v1/credits` 独立经过业务鉴权，只查询当前账号，不接受其他用户 ID。成功返回 `{ code: 0, data: { credits, frozenCredits, availableCredits }, msg: "ok" }`，分别为总额、冻结和可用算力点，可用值按总额减冻结计算。响应为 `Cache-Control: no-store`，不返回身份字段，不续写认证 cookie。鉴权中间件已读取最新数据库用户，查询服务复用该上下文，不额外查一次用户。
- 前端普通业务不先请求 `/api/auth/me`；该接口继续用于启动恢复、身份重试和认证 cookie 校正。生成成功、异步任务成功受理及签到／奖励／兑换／转积分／付费克隆／管理端账单处理成功后，改用独立算力点查询。
- 图片、音频和视频任务查询只在成功／失败等终态刷新，`queued`／`processing` 不刷新；批量图片查询遵循同一规则。Agent 运行受理成功刷新一次，后续仅终态快照、状态事件或查询触发，`running`／`waiting`、事件重连和任意连接结束不刷新。视频沿用现有成功／失败别名判断。
- 同一浏览器页面内 100ms 窗口合并刷新，查询进行中出现新事件时补查；按账号、会话和任务类型／ID 去重重复终态，内存记录最多保留最近 1000 个已确认任务。查询失败或响应无效时保留旧余额，后续同任务终态允许再查；切账号丢弃旧响应，不把余额响应中的其他字段写入身份。
- 尚未提交、明确业务拒绝不触发刷新。生成提交超时、传输结果未知或响应明确标记 `X-Billing-State: awaiting_usage` 的相关生成路径可额外刷新，查询失败不自动重提生成；任务轮询网络错误本身不触发刷新。
- 图片／音频受理响应可能早于后台冻结，首次受理刷新也可能早于冻结入账；按终态刷新策略，排队／处理中不会补查该变化，显示可能等到终态才更新。这只调整显示查询，不改变冻结、结算、请求限流、任务执行或工作区保存。

## 作品定价与克隆

- 发布作品接受 `price`，默认 0，只允许 0 到 2147483647 的整数点券。公开列表和详情返回价格；有效登录身份可额外返回本人 `clonedProjectId`，匿名仍可浏览。响应保持 `no-store`，前端查询缓存按账号和会话隔离。
- 克隆 POST 按作品类型返回：画布为 `CanvasProject`，图片／视频为对应工作台的成功历史记录，均含顶层 `id`。列表和详情对当前账号返回画布 `clonedProjectId` 或媒体 `clonedLogId`。首次成功后重复请求复用原副本，不重复收费；已删除的副本返回明确提示，不重新扣款。余额不足、收款账号不可用或任一账本写入失败时不创建购买记录。作者自克隆免费。
- 付费作品（`price > 0`）公开详情在服务端移除提示词、反向提示词、分镜／全景提示词、创作内容、音频指令和文字／配置节点正文；免费作品保持原内容。过滤只作用于公开响应，不修改克隆使用的原始快照；媒体结果仍可公开浏览，不提供媒体 DRM。已购买账号在展示详情中也不返回这些提示词，可进入已克隆画布查看副本。

画布图片任务完成时，`image_urls` 返回本次上游全部已存储图片 URL，`image_url`／`url` 保留首张入口；`storageKey`、尺寸、字节和 MIME 字段描述首张，不应套用为其余图片的文件元数据。前端必须保留并展示完整结果数组，不以首图覆盖其余输出。

画布 Seed-Audio 任务仍返回统一音频任务结构。成功时 `url`／`audio_url`、`storageKey`、`mimeType`、`bytes` 和 `durationMs` 描述可播放的服务端产物；`originalDurationMs` 保存供应商原始生成时长。开启字幕后，`subtitleStorageKey`／`subtitleUrl` 指向服务端保存的 JSON 字幕；请求 PCM 时，`downloadStorageKey`／`downloadUrl`／`downloadMimeType` 指向原始 PCM 下载产物，播放入口仍使用已封装的可播放音频。供应商临时 URL 和 Base64 不作为画布长期结果。明确失败或结果未知不返回伪成功音频。

后端业务接口统一返回 JSON：

```json
{
  "code": 0,
  "data": {},
  "msg": "ok"
}
```

- `code`: 业务状态码，`0` 表示成功，非 `0` 表示失败。
- `data`: 业务数据。失败时通常为 `null`。
- `msg`: 响应消息。成功默认为 `ok`，失败时放错误原因。

前端请求逻辑以 `code` 判断业务是否成功。当前后端业务失败也会返回 HTTP 200，前端不要只依赖 HTTP 状态码判断结果。

接口连接失败、服务不可达、返回体不是约定 JSON 时，前端按网络或接口异常处理。

## 前端请求时限与生成恢复

图片／视频工作台及画布的“停止等待”只结束前台等待，不调用供应商取消、不退款、不删除已提交任务。停止记录先通过历史接口保存 `stoppedAt`，尚未发送 POST 的记录额外带 `stoppedBeforeSubmit` 并在实际提交边界阻止发送；已提交任务继续生成及按原计价规则结算，历史仍按同账号真实任务推进。停止后重新生成使用新任务 ID，旧响应不能覆盖新一轮。画布停止状态另保存在 `generationStoppedAt` 运行元数据中；保存失败不以本地成功兜底。

图片／视频工作台在生成前通过普通历史接口保存提示词、参考素材与客户端任务 ID；服务端任务状态回写已有历史，历史读取／写入按同账号任务校正结果，删除墓碑仍阻止恢复已删除记录。任务与历史不保证原子受理，本地直连请求不具备关闭浏览器后服务端续跑能力。视频工作台终态任务暂保留作为历史恢复依据。

仍受版本保护的资源在缺少 `If-Match` 时返回 HTTP 428，`data` 为 `{ code: "BUSINESS_REVISION_REQUIRED", resource }`。必须定位失败资源及客户端已读版本，不得自动读取新版本后重放旧写入；图片／视频历史接口本身不要求该请求头。

| 请求类型 | 浏览器时限 |
| --- | --- |
| 登录／注册／登出、配置／列表／模型目录读取、任务状态查询 | 15 秒 |
| 画布保存、元数据／工作区补丁及其他普通写入 | 30 秒 |
| 图片／音频／视频异步生成任务提交 | 60 秒 |
| 图片同步生成 | 保留 600 秒；服务端仍遵循管理员渠道／供应商超时 |
| 文件上传、上传完成登记、音频提取 | 独立 300 秒 |
| 程序下载媒体正文 | 独立 300 秒，响应头返回后仍约束正文读取 |
| 视频合成 | 保留 600 秒 |

生成提交使用一次生成的客户端任务 ID。提交超时后先按同一 ID 查询；确认已有任务时恢复真实状态，暂时查询不到或查询失败时保留任务 ID 和当前进度，显示“受理状态待确认”，继续查询且不自动重新提交。视频客户端 ID 查询未落库时返回 `404`，不制造已排队成功响应。普通写入超时不表示服务端一定未保存，仍保留草稿和版本校验，不后台重放写入；必要时先刷新／核对最新状态，再明确重试。
画布图片任务创建先完成参考图与请求体准备再发送任务 POST。请求已发出但响应超时／传输中断时，仅用原客户端任务 ID 查询一次；客户端最多自动确认 30 秒，仍未知则停止自动轮询，保留原 ID 并提供手动查询入口，不自动重提。参考图准备超时发生在 POST 前，返回“尚未提交”状态。图片任务 `GET /api/v1/canvas/image-tasks/:id` 对当前用户不存在或其他用户任务统一返回 HTTP `404` 与 `{ code: 1, data: { code: "IMAGE_TASK_NOT_FOUND" }, msg: "图片任务不存在" }`，不泄露任务归属。

平台视频 `POST /api/v1/videos` 先持久化本地任务、可执行请求和输入引用，再返回 `{code:0,data:{id,status:"queued",...},msg}`，由后台独立派发；相同客户端 ID 只返回已有任务，不替换请求。`GET /api/v1/videos/:id` 只读当前用户的本地状态，不接受 `model`，不直接提交、结算或下载保存；本地 ID 或供应商 ID 均先匹配当前用户任务，未知及无权访问统一 404，不回退通用供应商代理。`GET /api/v1/videos/:id/content` 和 `POST /api/v1/videos/recover` 同样不需要客户端模型，已有任务内容和补回使用原模型、原渠道及供应商 ID，无所属任务时禁止凭当前模型访问供应商。视频前端提交／查询／受保护内容下载统一走本站 API，移除浏览器供应商直连分支；创建仍需模型，状态响应保留任务模型元数据。

视频每次状态读取最长 15 秒。前端对网络错误、408、429 和 5xx 指数退避，最多连续 6 次，间隔上限 60 秒；404、401、403 等确定不可查询响应立即暂停。`submission_unknown` 通过 `status_message` 显式提示待确认，前端每 30 秒查询，最多等待 5 分钟后暂停；保留任务 ID 和运行状态，手动刷新／画布重试仅查询原任务，不自动重提收费请求。正常处理中不设前端总时长限制。后台保留已知供应商任务查询；超过 20 分钟的未完成派发标记改为待确认，缺失供应商 ID 时不发起查询或重发。退出、切账号后旧响应不回写；Agent SSE 仍沿用原取消／恢复逻辑。

画布视频首次加载和持续缓冲使用 30 秒无进展监控；缓冲区增长、元数据／首帧就绪及播放位置／帧数推进延长等待，重复无变化事件不延长。正常播放不设置总时长上限；暂停、取消选中、重试和卸载清理旧监控。上述是浏览器请求时限，不会改写 Nginx 或供应商服务端时限。


图片失败主提示优先展示供应商安全中文 `comment`，支持结构化字段及 `task failed with status: ..., message: ..., comment:...` 包装；原始错误及任务状态不改，完整诊断保留在显式详情和日志。

## VIP 与模型访问控制

- `AuthUser` 返回 `vipExpiresAt` 与服务端计算的 `isVip`；管理员始终拥有 VIP 模型访问权限。权限检查直接基于到期时间，不信任可能过期的客户端 `isVip` 缓存。
- 管理员可在用户管理保存请求中传入 `{ vipDurationDays }` 增加时长，或 `{ clearVip: true }` 清除。续期从未来的既有到期时间续加，已过期时从当前时刻起算；时长限制为 1–3650 天。
- `GET /api/models` 仅返回当前会话有权使用的已启用模型。模型字段 `vipOnly` 为 true 时，非 VIP 用户虽可绕过目录直接提交模型 ID，服务端仍拒绝该模型调用。

## 登录与接口鉴权

画布仅供已登录的真实账号使用，不创建服务端访客身份，也不提供访客本地编辑。`/canvas`、查询参数详情及子路径在登录确认前不挂载业务界面；取消登录保留登录提示，不回退本地画布。有效 JWT 恢复真实账号，同源标签页共享最新登录/登出状态；账号本地缓存不因登出删除。业务 `/api` 独立默认鉴权，未认证返回 HTTP 401 与 `{ code: 1, data: null, msg }`；普通用户访问管理接口返回 403，不作为登出处理。登录框不会自动重放生成或写操作。

公开入口为 `GET /api/health`、`/api/health/live`、`/api/health/ready`、`/api/auth/options`，`POST /api/auth/login`、`/api/auth/register`、`/api/admin/login`、`/api/auth/logout`，以及下述作品演示的精确只读入口。`/api/auth/options` 的 `data` 仅包含 `{ allowRegister }`，供访客登录表单读取注册开关。作品发布、克隆与删除仍独立要求真实账号登录，不因同路径的 GET 公开而开放写入。

登录/注册仍返回 `{ token, user }`，另设置 `infinite_canvas_session` HttpOnly、SameSite=Lax、`Path=/api` cookie，HTTPS 下为 Secure。Bearer 优先于 cookie；显式无效 Bearer 不回退其他身份。服务端按数据库当前用户、角色和禁用状态验证身份。`GET /api/auth/me` 不再返回伪访客，验证后同步 cookie 供原生媒体请求使用；cookie 不延长 JWT 有效期。无有效期的既有合法 token 恢复为浏览器会话 cookie。

`POST /api/auth/logout` 无需已登录，清会话及旧匿名存储 cookie。手动登出等待接口成功后才清本地 token 并同步其他标签页；失败显示错误并保留当前会话。收到当前会话 401 时仍立即清认证，不等待登出请求。两者均不删除账号 IndexedDB 缓存或云端业务数据。Cookie 业务写请求及公开认证 POST 拒绝非同源 Origin，无 Origin 的 CLI 请求仍可使用。受保护控制接口使用 `no-store`；媒体内容走下述私有票据入口。

## 推广、签到、代理与卡密充值

以下接口均使用统一响应；用户接口按当前会话确定用户 ID，管理接口另要求管理员。

| 方法与路径 | 请求／返回 |
| --- | --- |
| GET `/api/v1/promotion` | 邀请码、真实邀请人数、奖励配置、联系二维码图片地址、本人手机及代理状态、当天签到状态、累计返佣积分和已配置充值商品 `{ credits, url }` 列表；不包含短信密钥 |
| POST `/api/v1/promotion/check-in` | `{}`；必须已验证手机，按北京时间每天一次，返回本次签到记录 |
| GET `/api/v1/promotion/invitations` | `page/pageSize`；所有登录用户可查看自己直接邀请的人，返回 `{ items, total }`；条目包含 `id/username/displayName/createdAt/phoneBound/lotteryCredits/drawnAt`，不含手机号及余额 |
| POST `/api/v1/promotion/invitations/draw` | `{ inviteeId }`；本人有效直属邀请且已绑定手机才可抽奖，服务端均匀随机生成 10–50 整数点；返回 `{ credits }`，重复请求返回已入账金额，不重复奖励 |
| POST `/api/v1/promotion/phone/send` | `{ phone }`；按后台选择调用阿里云 Dysmsapi 或号码认证服务 Dypnsapi 发送验证码；两种发送方式都由本站生成并在本站一次性校验验证码 |
| POST `/api/v1/promotion/phone/verify` | `{ phone, code }`；一次性校验并绑定大陆手机号 |
| POST `/api/v1/promotion/agent/apply` | `{ application }`；验证手机后申请；待审核／已通过不能重复申请，驳回后可重新申请 |
| GET `/api/v1/promotion/customers` | `page/pageSize/keyword`；仅审核通过代理查看有效直属客户 ID、账号、显示名、注册时间及积分余额，不暴露密码和手机 |
| POST `/api/v1/promotion/transfer` | `{ customerId, requestId, credits }`；仅向直属有效客户转正整数可用积分，双边余额与流水原子更新 |
| GET `/api/v1/promotion/commissions` | `page/pageSize`；本人充值返佣记录与总数 |
| POST `/api/v1/promotion/redeem` | `{ code }`；48 位十六进制充值卡；返回兑换记录，不返回卡密摘要 |
| GET／POST `/api/admin/promotion/settings` | 奖励、默认返佣 BPS、联系二维码 HTTPS 图片地址、4 档 `{ credits, url }` 充值商品配置及短信配置；`smsSender` 可选 `dysmsapi`／`dypnsapi`，共用 AccessKey 但分别保存普通短信签名模板和号码认证系统赠送签名模板；Dypnsapi 固定使用 `dypnsapi.aliyuncs.com`，须先开通号码认证短信服务；响应 Secret 为空，`smsConfigured` 按所选服务商判断完整性；提交空 Secret 保留原值 |
| GET `/api/admin/promotion/agents` | `page/pageSize/keyword`；代理申请与审核状态 |
| POST `/api/admin/promotion/agents/review` | `{ userId, status, remark, commissionBps }`；`approved/rejected`，只处理待审核申请，通过时冻结代理返佣比例 |
| POST `/api/admin/promotion/cards` | `{ count, credits, batch }`；每批 1–1000 张，返回 `{ codes, batch }`，明文仅此一次供保存并导入寄售平台 |
| GET `/api/admin/promotion/cards` | `page/pageSize/keyword/type` 分页查询卡密库存；`keyword` 搜索批次或内部记录 ID，`type=unused/redeemed` 筛选兑换状态；返回卡密面额、批次、兑换用户及时间，不返回哈希或明文 |

注册 `POST /api/auth/register` 接受可选 `inviteCode`；注册奖励保持后台配置，无效邀请码拒绝注册，成功后一次性绑定推荐关系并增加邀请人数。被邀请人首次绑定手机固定获得 100 算力点，替代而非叠加普通手机验证奖励；无邀请人用户仍按后台普通手机验证奖励配置。每个手机号只能绑定一个账号，每个账号只能绑定一次手机；归属检查、唯一索引与手机号行锁共同防止复用。邀请人在设置中查看邀请列表，对已绑定手机的好友手动抽奖一次，金额为 10–50 整数点。绑定与奖励、抽奖与余额流水各自同事务提交；验证失败不发奖励，重复验证或抽奖不重复入账。`inviteReward` 固定返回／保存为 100，表示被邀请人绑定奖励；当前用户的 `phoneVerificationReward` 返回其适用金额。邀请链接为 `/login?invite=邀请码`，注册后不能修改推荐人。

转币 `requestId` 必须在同一次操作的显式重试中保持不变，重试相同参数返回原记录，改变金额／客户／代理则失败；成功响应前不能本地扣减或增加积分。充值卡同用户重试返回原兑换记录且不再次发积分／返佣，其他用户使用已兑换卡失败。佣金以积分入账，不提供现金提现；审核通过代理的直属客户兑换充值卡时按核定比例返积分，转币与邀请奖励不触发返佣。

当前卡密购买入口使用管理员在推广配置中保存的四档商品设置，默认对应 10000／2000／1000／200 点商品。用户购买后取得卡密，再通过 `POST /api/v1/promotion/redeem` 兑换；用户页读取服务端已保存配置，不再硬编码商品链接。购买支付和站内兑换仍是分开的步骤，不按浏览器返回或商品订单自动入账；商户支付回调与查单未接入。

## 算力点明细

`GET /api/v1/credit-logs?page=1&pageSize=10` 按当前登录会话返回本人分页流水，不能指定其他用户；字段包含总余额变化、冻结变化、变更后的余额快照、说明和时间。预冻结及释放只改变冻结余额，模型实际消费才改变总余额。

## 服务端优先写入

画布创建/导入/重命名/编辑/删除、我的素材、图片/视频生成历史、图片分类、工作流及用户配置均先等待对应业务 API 成功，再更新本地已确认状态、IndexedDB 缓存和成功提示。失败不修改已确认数据，不回退为“本地已保存”；对话框及编辑草稿保留，供用户明确重试。无服务端接口的纯界面偏好及编辑过程预览不在此约束内。

文本节点及生成配置表单单独保存未提交的界面草稿，避免等待网络时把新输入刷回旧确认值；失败保留输入并提示未保存。文本“保存并关闭”和生成配置提交须等待成功，生成前也先确认配置写入，不将草稿直接计为持久业务数据。

画布内容按项目串行提交，基于最新已确认 `flowRevision` 校验节点内容、执行参数、连线和 Agent 配置；实际内容变化推进 revision 并创建不可变历史快照，无变化不新增版本。HTTP 409 保留已确认数据和被拒绝的真实候选草稿，不自动套新版本覆盖远端。用户可明确“加载最新”或“另存草稿”；加载／另存失败继续保留草稿。已删除项目返回 404，停止向原 ID 保存，不能用旧内容或布局补丁复活。Agent 快照及远端刷新直接应用，不反向保存。

写入响应只可提交给发起时的账号/会话；账号切换后晚到的成功响应不能更新新账号。生成任务与历史记录分别确认，历史保存失败不冒充供应商失败，也不重新提交收费生成。图片分类继续使用 `/api/v1/user-data/image-history`，生成历史 GET/保存不再清空该分类快照。

多个 API 之间不是事务；前一步已成功、后一步失败时，服务端可能已有部分变更，需要刷新核对，不能声称整体已回滚或本地全部成功。不新增 CRDT、自动合并或多人实时协作。

### 关系画布增量接口（部分切换，未部署／回填）

所有接口要求真实账号，路径前缀 `/api/v1/canvas`，保持 `{ code, data, msg }`。项目 `graphVersion=1` 才使用关系接口；`0` 保留下节既有模式。不能依据内容版本猜测模式。列表／详情返回关系项目的服务端展开投影及原始 `graphState`，不将投影写回 Flow；版本索引另含 `runtimeRevision`。

| 方法与路径 | 请求／返回与边界 |
| --- | --- |
| POST `/graphs` | `{ projectId, title, change, view?, metadata? }`，显式创建关系项目，目标 ID 必须不存在；初始视图、元数据与内容、引用、版本同事务提交 |
| GET／POST `/projects/:id/graph` | GET 只读一致快照；POST 接受 `expectedRevision`、节点／连线增量及配置，原子写入内容、引用和版本 |
| POST `/projects/:id/graph/view` | `{ expectedRevision, view }`，完整界面状态替换，独立 CAS；不接受节点任务事实 |
| POST `/projects/:id/graph/audio` | `{ nodeId, requestId, request }`，保存不可变请求及输入引用后才执行；重复 ID 拒绝再次派发，不自动收费重提 |
| POST `/projects/:id/graph/image` | `{ nodeId, requestId, endpoint, request }`，仅 JSON；支持 images generations／edits、chat completions、responses 路径；逐个解码并保存实际图片输出，multipart 尚未支持 |
| POST `/projects/:id/graph/video` | `{ nodeId, requestId, request }`，仅服务端视频模型及 video 节点；保存请求／输入引用后单次派发，后台 GET 查询，实际文件保存后提交输出；graph1 前端与非本地 Agent 已接入，普通新建仍为 graph0 |
| GET `/projects/:id/graph/attempts/:id` | 同账号、同项目任务及输出快照，只读，不暴露原始请求／凭据／供应商原始响应 |
| POST `/projects/:id/graph/attempts/:id/stop` | 仅持久化取消意图；派发前可阻断请求，派发后仍保留真实运行事实，不保证供应商取消或退款 |
| GET `/projects/:id/graph/revisions` 及 `/:revision` | 内容／布局历史，不含任务指针、运行状态或输出 |
| POST `/projects/:id/graph/restore` | `{ revision, expectedRevision }`，推进内容与任务快照版本，不回滚任务、输出及账单 |

graph 响应的业务 `data` 含 `project/nodes/edges/view/attempts/outputs`，另含 `data` 字段作为供当前 UI 使用的展开项目。内容、视图、元数据和任务版本独立，不用任务进度推进内容历史。元数据沿用原接口，对关系项目不要求存在 Flow。内容冲突 HTTP 409／`CANVAS_REVISION_CONFLICT`；新旧接口混写 HTTP 409／`CANVAS_STORAGE_MODE_CONFLICT`。请求最多 16 MiB，未知字段及多个 JSON 值拒绝。普通错误仍须同时判断业务 `code`。

创建时的 `metadata` 仅允许布尔 `autoTitlePending` 和 `cover`：封面为 `{mode:"canvas"}`，或 `{mode:"image",nodeId}` 且引用本次创建的 image／panorama 节点；不接受任意文件键、任务事实或其他字段。前端复制／导入显式调用创建接口，不继承原内容／视图／元数据／任务版本或权威 graph 行，不在失败后回退 Flow 或自动重放 POST。普通新建仍保持原有模式，未默认开放所有关系项目。

关系视频接口保存不可变请求及输入引用，派发认领绑定账单；后台只 GET 查询原供应商任务。先保存供应商任务 ID／状态再结算或退款，退款失败、查询超时、文件读取／上传失败保留 `processing`／`VIDEO_RESULT_UNCONFIRMED`，不自动重新生成。任务 ID 不得变更，完成响应省略 ID 时沿用原 ID。明确失败优先于附带视频地址。文件最多 50 MiB，仅 MP4／WebM，实际 MIME、尺寸及时长验证后上传，成功输出及引用仍由关系结果事务提交。文件请求不跟随跳转，只向渠道同源地址发送凭据，其他地址使用受限客户端。仅支持直接视频响应字节，返回 JSON 文件链接或重定向的内容接口尚未适配。

视频切换保护：关系 video 尝试只允许绑定 video 节点。旧视频公共保存入口新建 canvas 任务时，在项目锁内要求同账号、未删除且 `graphVersion=0`；已有任务的用户、来源、项目不可更换。项目删除或模式切换后仍允许原旧任务保存真实结果，不创建新画布任务或复活项目，不把记录取消意图视为退款。

关系视频同节点重试只允许已有视频尝试全部为服务端 failed/cancelled 时创建新 ID。受理事务在项目锁内查询该节点的全部视频尝试，不依赖可被内容恢复清空的当前指针；queued、processing、未确认、仅取消意图及 completed 均不能被新视频尝试替换。completed 应查询原结果，新创作用新节点。相同 requestId 沿用既有重复受理拒绝语义，客户端只 GET 原 attempt，不自动重放；音频／图片的既有替换语义不变。

关系图片输出的实际宽高投影为节点媒体 `naturalWidth/naturalHeight`，不替换用户布局宽高或手动媒体。前端未编辑的生成尺寸不回写语义内容或撤销快照。历史列表客户端按每批 4 个详情 GET 读取，保持顺序且不返回部分成功；批次间验证账号会话，失败或会话变化不发后续批次，目前未实现分页或总读取量限制。恢复时重新校验版本中语义文件的所有权及未删除状态，补引用与内容、版本号、历史写入共享事务，校验失败全部回滚。

前端关系页面已接音频／图片／视频提交、GET 快照刷新及节点内容历史，跳过旧任务轮询回写；刷新或不确定提交只查询原 ID。处理中或已派发但未终态的当前任务不能被替换，取消意图不解除限制。批量根节点只投影所选且反向归属一致的子节点输出和状态，不持久化子节点任务指针。关系分镜仅逐镜生成，没有 compose/final output；普通新建仍为 graph0，不代表全站切换。

关系视频启动即扫描 queued/processing，此后按 30 秒 ticker 调度；16 个 worker 逐批等待再翻页，每个上限 15 分钟，不保证所有任务每 30 秒扫描。仅 queued 且没有派发／账单／供应商事实可首次 POST；processing 即使只有 StartedAt 也保留未确认。派发、账单或供应商事实存在时只用原渠道与原 ID 恢复，缺 ProviderTaskID 可从已保存响应提取；缺 ID 或账单不能放行完成。没有按 request/generation ID 查询供应商原任务与账单的自动对账接口。音频／图片的进程内执行不因此获得视频恢复能力。

graph1 非本地 Agent 的媒体请求先保存语义节点，再转换 multipart 为 JSON 并调用关系入口；禁用自动提交时只创建 idle 节点。读取返回校验 node/kind 后的 attempt/output；BYOK 拒绝。server: 内部素材先鉴权，inline/multipart 构造路径从服务端读取字节并按协议发送给上游，不承诺参考文件不外传。构造层测试不是 Agent 视频端到端验收。

图片操作、生命周期、未知结果对账和账单原子受理仍有缺口，不能声称认证 HTTP＋DB、浏览器 GET-only 或生产验收通过。POST 响应不明只核对原任务；账单、对象上传与输出不是跨系统事务，失败可留下待核对账单或对象。部分写入后的投影／重新读取失败不表示先前事务未提交。

### 既有 Flow 模式的内容、工作区与元数据

| 方法与路径 | 写入范围 | 确认与版本 |
| --- | --- | --- |
| GET `/api/v1/canvas/projects` | 当前账号的展开项目快照 | 返回 `flowRevision`、`metadataRevision`、`workspaceRevision`；节点合并布局和运行状态供渲染 |
| GET `/api/v1/canvas/projects/:id/revision` | 当前编辑项目的轻量版本 | `{ id, flowRevision, metadataRevision, workspaceRevision, runtimeRevision }`；只查询 ID 和版本；不存在、已删除或属于其他账号均返回 404 |
| GET `/api/v1/canvas/projects/:id` | 当前账号单个展开项目快照 | 单语句读取项目与 Flow 的一致快照；不存在、已删除或属于其他账号均返回 404 |
| POST `/api/v1/canvas/projects` | 创建／导入项目，或修改已有项目内容 | `{ data, flowRevision, changeType? }`；已有项目只保存语义内容，新节点初始布局随创建写入；服务器确认后才更新已确认内容与缓存 |
| POST `/api/v1/canvas/projects/:id/workspace` | 持久布局、运行状态和显式工作区字段补丁 | 即时本地预览、异步合并同步；仅推进内部 `workspaceRevision`，不改变内容版本和历史 |
| POST `/api/v1/canvas/projects/:id/metadata` | 项目 `title`、`cover`、`autoTitlePending` | 请求携表单打开时的 `metadataRevision`；独立 CAS，过期返回 409／`CANVAS_METADATA_CONFLICT`，不变成内容冲突 |
| GET `/api/v1/canvas/projects/:id/flow/versions` 及 `/:revision` | 内容历史及具体快照 | 快照不含节点布局、运行进度、设备偏好或聊天 |
| POST `/api/v1/canvas/projects/:id/flow/restore` | 恢复指定内容快照 | `{ revision, expectedRevision }`；内容发生变化才生成新 revision，保留当前布局和项目元数据 |

首次账号加载仍读取项目列表，但列表页和普通页面不检查画布版本。仅在已存在项目的编辑器打开后立即检查一次，随后每 5 秒检查当前项目；编辑器中的焦点／可见性通知及匹配当前项目的跨标签通知也触发同一检查。版本未高于已确认数据及保留的远端快照时不读取正文；任一版本变高只读取该项目，不导入其他项目。404 进入当前项目删除／草稿保护流程并停止检查。并发检查共用在途请求，离开编辑器清理定时器和监听，账号切换及旧响应不回写新状态。素材、Skill、个人配置和生成历史不随画布版本检查刷新。

内容包括节点增删、文字／媒体／提示词、模型和生成参数、媒体实际 `durationMs`、参考和组成员关系、连线及合成顺序。位置、显示尺寸、字号、自由缩放和展开／折叠独立存储；拖动造成分组或连线变化时仍是内容提交。任务 `status`／`progress`／`startedAt`／`generationDurationMs` 等不进内容历史，生成结果写入节点才形成内容变化。旧 `createVersion` 开关和整表 `/sync` 写入入口已移除，客户端不能关闭内容历史。

工作区请求只接受指定字段，示例：`{ nodeLayouts: { 节点ID: { position: { x, y }, width, height, fontSize, freeResize, imageBatchExpanded, sequenceExpanded } }, nodeRuntime: { 节点ID: { status, progress, generationDurationMs } } }`。未提供字段不修改，允许清空的可选字段以 `null` 清除；未知字段、内容字段、已删除／不存在节点返回 400，项目不可用返回 404。服务器在同一项目锁内合并补丁，不用客户端整份旧节点覆盖内容。不同设备改不同字段可共存，同一字段按服务端接受顺序生效，不承诺多人实时协作。

拖动帧和缩放过程只更新本地预览，结束后提交最终布局；工作区失败保留内存草稿并显示明确重试入口，不自动重试、不写入已确认业务缓存。响应按各自域合并，旧内容响应不覆盖较新布局，非内容响应不悄悄推进内容基线。视口、侧栏／助手面板、背景和图片信息开关按账号＋项目存于本机 localforage，打开、刷新、平移不触发这些偏好的云端保存。选择、悬停、菜单和播放预览等临时交互不写服务器；聊天及任务继续使用各自接口／表。

前后端必须同批发布。本次改动不提供旧项目字段或旧接口的兼容／迁移兜底；历史媒体由项目引用持续保留，存储用量包含可恢复历史占用。


同源判定同时比较协议、主机和端口（省略端口按 HTTP 80／HTTPS 443 处理）。反向代理必须保留完整请求 Host，例如 `10.0.11.6:82`，使用 `proxy_set_header Host $http_host`，并覆盖 `X-Forwarded-Proto $scheme`；仅传 `$host` 会丢失非默认端口并误拒绝登录。修复代理配置，不通过删除浏览器 Origin 或接受任意 `X-Forwarded-Host` 来绕过校验。

## 云存储用量与分页明细

以下接口全部鉴权并返回 `{ code, data, msg }`。总量与明细分开，进入“我的画布”不再追加存储明细请求；侧栏只请求总量。

| 方法与路径 | `data` 与用途 |
| --- | --- |
| GET `/api/v1/storage/usage` | `{ usedBytes, objectCount }`，只聚合当前账号对象索引，不含分类、项目或文件列表 |
| GET `/api/v1/storage/categories` | `[{ category, bytes, objectCount }]`，云存储面板打开时读取分类汇总，无文件正文 |
| GET `/api/v1/storage/projects?page=1&pageSize=20` | `{ items: [{ id, title, referencedBytes, exclusiveBytes, objectCount }], total, page, pageSize }`，按占用降序的项目页 |
| GET `/api/v1/storage/files?category=assets&page=1&pageSize=20` | `{ items, total, page, pageSize, bytes, objectCount }`，当前分类文件页；`bytes/objectCount` 是整个筛选结果的汇总 |
| GET `/api/v1/storage/files?projectId=...&page=1&pageSize=20` | 同上，展开某个项目后才请求；验证当前账号拥有且未删除的项目 |
| GET `/api/v1/storage/delete-preview?ids=a,b&page=1&pageSize=20` | 同上，按整组选中项目去重估算可释放文件；项目最多 500 个，全部验证归属；预估不执行删除 |
| POST `/api/v1/storage/cleanup` | 显式清理当前账号未引用文件，保持原删除时的引用校验 |

分类为 `canvas/assets/images/videos/showcase/other/orphans`，每个对象只归一个类别，优先级按此前顺序；缺少对象的类别可不返回。画布类包含旧任务、图片操作和关系任务输入／输出引用。任何账号的引用均阻止文件归为可清理。项目占用可重叠，不能相加当成总量；单项目及整组删除预估均排除素材、其他项目、作品、跨账号及保留的关系任务历史引用。预估与实际删除之间仍可能发生引用变化，实际释放以删除时校验为准。

列表沿用 `model.Query.Normalize`，默认每页 20、最大 500，在 SQL 中分页；仅当前页读取已存来源快照，不扫描画布／视频历史或补写来源。前端仅挂载当前 Tab 的查询，项目折叠后卸载文件查询；查询缓存按账号和会话隔离。分类和明细刷新不会要求总量接口返回完整对象数据。前后端需同批更新，旧全账号版本索引接口已移除。

## 图片高级操作

以下路径前缀为 `/api/v1/canvas/image-operations`，全部需要真实账号认证，沿用 `{ code, data, msg }`：

| 方法与路径 | 用途 |
| --- | --- |
| `GET /models` | 返回已启用、具备操作能力且渠道／计费可用的模型 |
| `GET ?projectId=...&limit=...` | 按当前用户和项目查询操作 |
| `POST` | 创建冻结操作及对应任务／节点 |
| `GET /:id` | 查询状态、输入快照、结果与失败原因 |
| `POST /:id/complete-local` | 确认本地切分成功或登记失败 |
| `POST /:id/retry` | 使用冻结输入创建新操作，保留原失败事实 |
| `DELETE /:id` | 删除无结果节点依赖的终态记录 |

创建提交 `projectId`、`expectedFlowRevision`、`sourceNodeId`、`sourceStorageKey`、`kind`、`parameters`，模型操作另带 `model/channelId`，附加输入使用 `inputs[{storageKey,role}]`。源与输入必须是当前账号拥有、可解码的 `server:` 对象；规格由服务端重新读取。创建／本地完成／重试成功返回 `{ operation, project }`，前端只在确认后应用项目快照。Flow CAS 冲突返回 409，不重放收费请求。

本地完成提交 `expectedFlowRevision`、`outcome=completed|failed`；成功另带 `results[{storageKey,cellIndex}]`，失败带 `errorMessage`。服务端核对格索引、数量与实际解码尺寸，不接受客户端自报成功状态。重试提交当前 `expectedFlowRevision`；新操作保留 `retryOfId`。浏览器关闭不会继续执行本地切分，用户可主动重新执行未完成记录。

高清增强提交 `kind=enhance`、`parameters={}`，使用前端已解析的用户默认图片模型（未单独设置时继承系统默认），由服务端重新校验启用状态、共享渠道和计费。该动作复用普通参考图生成，不要求 `capabilities.imageOperations`，不接受倍率参数，也不宣称严格 2×／4×；同尺寸结果可以成功，但必须是实际可解码、已托管的图片。操作冻结提交时的模型和渠道，手动重试不随之后的默认模型变化。已移除专用超分请求及其模型版本／倍率字段。

元素编辑提交 `kind=element_edit`，`parameters.selections` 仅支持框选 `rect` 和笔刷／橡皮擦 `stroke`；修改需指令，移动需目标。使用前端已解析的用户默认图片模型，不要求专用 `capabilities.imageOperations` 声明；仍通过 OpenAI 兼容原生 mask 编辑协议提交独立原图 PNG 与同尺寸蒙版，由服务端校验模型、渠道、账号所有权和非空编辑区域，并转换 mask 极性／alpha。不支持原生 mask 时明确失败，不降级整图重绘，不下载或调用分割模型。重试使用冻结模型、输入和蒙版。

机位、打光和九宫格仍需 `capabilities.imageOperations` 声明 `adapter/kinds/maxPixels/maxEdge/maxInputs/mimeTypes`，使用 `openai-image-edit`。坏图或仅成功文本均失败，不以本地插值伪造产图。

## 业务版本与跨标签通知

以下接口沿用 `{ code, data, msg }` 正文，成功读取／写入同时返回强 `ETag: "<非负整数版本>"`。客户端写入必须发送实际编辑快照对应的 `If-Match`；新建也先读取对应列表版本。不能保存前临时读取最新版本，再用它提交旧草稿。

| 资源 | 读取／写入入口 | 版本范围 |
| --- | --- | --- |
| `assets` | `/api/v1/user-data/assets` | 当前账号素材快照 |
| `config` | GET `/api/v1/user-config`／`/api/v1/user-config/model`，POST `/api/v1/user-config/model` | 当前账号模型偏好与生成配置 |
| `workflows` | `/api/v1/workflows` 及删除入口 | 公共工作流可被其他账号读取，因此共用全局版本；读写所有权不变 |
| `skills` | `/api/v1/agent-skills` 及个人删除入口 | 当前账号个人 Skill |

- 缺少 `If-Match` 返回 HTTP `428`；不是单个强整数 ETag 时返回 `400`。版本过期返回 `409`，`data` 为 `{ code: "BUSINESS_REVISION_CONFLICT", resource, currentRevision, deleted }`；删除身份冲突的 `deleted` 为 `true`。
- 同资源快照、版本和业务／引用写入在同一事务内协调；校验失败、HTTP 错误或 `code != 0` 回滚，不先发送成功正文。配置默认模型一起提交，其他配置字段不因素材或分类写入被整行覆盖。
- 图片／视频生成历史及图片分类接口不要求 `If-Match`，也不返回 `ETag`；前端不维护历史版本，不因尚未加载历史或其他窗口更新而阻止生成、保存或删除。生成记录按记录提交，分类仍使用分类快照保存，同一分类的并发编辑以后一次成功保存为准。
- 历史接口仍在事务内协调记录与存储引用，保留账号鉴权及删除身份保护。刷新只更新历史列表并恢复待处理任务，不清空提示词、参考素材、未保存结果或分类编辑草稿。生成结果与历史保存分开确认，保存失败不重复调用收费供应商。画布 Flow CAS 和内容版本不变。
- 素材／分类保存持久删除标记；历史、工作流及 Skill 保留软删身份。即便提交最新版本，也不能重新 upsert 已删除 ID；新内容使用新 ID。
- `GET /api/v1/user-config` 不再混入 `imageHistory`、`assetData`，它们通过专用资源接口读取，避免一个 ETag 对应不同资源的混合快照。

成功写入后，通过 `BroadcastChannel` 发布当前账号的资源／ID／版本／删除标记；不发送业务正文、媒体或凭据。无该 API 时仅以临时 storage 事件传递相同元数据。浏览器拒绝通知传输时记录警告，但不把已经提交的业务写入改判为失败；其他窗口可明确刷新。接收端重新调用自己的鉴权 API：空闲视图刷新，正在编辑、拖动、等待写入或存在草稿的视图保留输入并提示更新。窗口重新获得焦点时也复核远端，用于发现其他设备的修改；不承诺后台跨设备实时推送。退出或切换账号清除旧版本与冲突状态，旧会话晚到响应不能回写。

前后端必须配套发布；旧客户端缺少条件头时会被拒绝，不能只更新 API 或复用旧前端产物。


## 私有媒体访问

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/files/:id` | 已登录用户的对象元数据及浏览器 `{ url, expiresAt }` |
| GET | `/api/files/:id/access?purpose=browser\|upstream` | 为可读对象申请指定用途的 `{ url, expiresAt }` |
| POST | `/api/files/access` | 浏览器批量申请；`{ ids }` 含 1～100 个唯一文件 ID，返回逐对象 `items` 与 `errors` |
| POST | `/api/files/thumbnails/status` | 按相同 ID 上限批量查询派生状态；只读，不创建或重启任务 |
| GET / HEAD | `/api/files/:id/content?ticket=...` | 浏览器读取：同时验证登录、会话绑定、对象权限和短期票据 |
| GET / HEAD | `/api/files/:id/thumbnail?size=160\|640\|1600&ticket=...` | 浏览器读取私有 JPEG 缩略图／视频首帧：复用源对象票据、会话绑定和 ACL；HEAD 只查已有缓存，不触发生成 |
| GET / HEAD | `/media/files/:id/content?ticket=...` | 上游 AI 读取：无需 Cookie，验证独立导出票据及签发用户当前的对象权限 |

对象仅允许创建者、管理员，以及有权读取已发布素材/视频目录的账号访问；未发布的其他账号对象不可读。上传完成响应同样返回 `url`、`expiresAt`，不返回 `publicUrl`。`expiresAt` 为 UTC RFC3339 时间；票据不是账号 JWT，浏览器与上游用途不可互换。浏览器入口拒绝跨站嵌入；上游入口不施加浏览器 CORP 限制。

`MEDIA_BROWSER_TTL_SECONDS` 默认 `1800`，范围 `1..86400`；`MEDIA_UPSTREAM_TTL_SECONDS` 默认 `7200`，范围 `1..604800`。上游绝对链接以 `PUBLIC_BASE_URL` 为根地址。浏览器有效会话下票据过期返回 HTTP `410` 与 `{ code: 1, data: { code: "MEDIA_TICKET_EXPIRED" }, msg }`，不作为登出；未登录为 `401`，越权、伪造或用途不符为 `403`。导出票据过期同样返回 `410`。

原始媒体由 Go 鉴权并返回 `X-Accel-Redirect`，字节由 Nginx 内部代理读取私有 S3；必须同时部署对应 Nginx 模板。原生 `Range`、`If-Range`、ETag 和条件请求保留 `206/304/416`。媒体内容为 `Cache-Control: private, no-cache`、`Referrer-Policy: no-referrer`，浏览器入口另有 `Cross-Origin-Resource-Policy: same-origin`。对象公开路径禁止 GET/HEAD，预签名 PUT 和 OPTIONS 仍可用；内部代理路径不允许客户端直访。

缩略图缓存位于私有持久数据目录，不加入静态目录或对象公开桶；键包含源对象内容身份及尺寸档位。每次缓存读取前仍验证当前用户会话、源对象 ACL 和浏览器票据，图片及视频首帧保持比例且不放大；必须显式提供 `size=160|640|1600`，省略、重复或其他值返回 `400`。缓存未就绪时 `GET`／`HEAD` 立即返回 HTTP `202`、`Retry-After: 2` 与 `{ code: 1, data: null, msg: "预览正在后台生成" }`；仅授权 `GET` 入队，`HEAD` 不读取源对象、不创建任务。终态失败返回 HTTP `503` 与 `{ code: 1, data: null, msg: "预览后台生成失败" }`。就绪响应为 `private, no-cache`，带 `Last-Modified` 供重新验证。

新图片／视频原文件与持久化任务在同一数据库事务保存；成功后立即返回原文件结果，不等待首帧或缩放。上传响应独立报告 `thumbnailStatus: "pending" | "running" | "ready" | "failed"`；每个进程两个 worker，一次读取／解码生成三档私有 JPEG，单次派生最长 20 秒、单档不超过 8 MiB，失败最多三次并退避。任务使用一分钟租约，进程重启后重新领取待执行或租约过期任务。派生失败不撤销已保存原文件，也不重复收费生成；已完成缓存缺失可由后续授权 `GET` 排队修复。前端收到 `202` 后只为可见预览每两秒批量查询状态，`ready` 后重新取预览，终态失败停止轮询；侧栏／参考小图用 `160`、卡片／封面用 `640`、画布预览用 `1600`，原图预览、编辑和导出仍读原始内容。

画布、任务及历史持久化稳定 `storageKey` 或 `/api/files/:id/content`，不持久化票据与 S3 签名参数。前端按 `expiresAt` 更新运行时地址，切换账号清理访问缓存；IndexedDB 仅保留账号隔离的缓存，不提供访客媒体分区。ZIP 导出和导入均需登录，包内媒体字节和稳定引用不带票据；导入为当前账号创建独立对象，重映射生成参考与合成结果键，不沿用原账号 Flow revision。未新增 Service Worker。

浏览器票据另存于按账号和登录 `sessionId` 隔离的专用 localforage 缓存，同一文件在票据有效期内跨刷新复用完整访问 URL；这类短期凭据不进入业务快照、通用状态缓存或 ZIP，也不缓存上游票据和图片字节。退出、切换账号或重新登录后不复用旧会话票据。缓存不可用时仍通过鉴权接口申请；内容请求继续使用 `private, no-cache` 和 ETag 条件校验，不改为长期免校验缓存。到期／明确的 `410` 允许续签，`403` 不续签、不回退旧媒体。

批量签票保留逐对象实时权限和独立会话绑定，不共享对象票据、不增加权限缓存。响应 `data` 为 `{ items: { [id]: { url, expiresAt } }, errors: { [id]: { status, msg } } }`；状态查询的 `items[id]` 为 `{ status: "pending" | "running" | "ready" | "failed" }`。未知或无权对象只进入其自身的 `errors`，不影响同批可读对象。批量入口只签浏览器用途；上游用途仍单独申请。前端合并并发缺票请求，每批最多 100 个文件，签票和状态查询合计最多两个在途请求；同一文件去重，三档复用一份票据，慢 IndexedDB 读取不阻塞其他文件的尾批发送。

## 作品演示

作品是作者主动发布的不可变公开快照，不是私有画布的实时分享。普通访客可浏览目录和只读画布；所有发布、克隆、下架请求仍走默认账号鉴权及 Cookie 同源写入保护，不自动重放登录前的写操作。

| 方法 | 路径 | 权限与响应 data |
| --- | --- | --- |
| GET | `/api/showcase` | 公开；`{ items: ShowcaseWork[], total }` |
| GET | `/api/showcase/:id` | 公开；`ShowcaseDetail = ShowcaseWork & { project: CanvasProject }` |
| GET / HEAD | `/api/showcase/:id/files/:objectId/content` | 公开但每次校验作品、活跃作者和专用文件成员关系；仅传输该作品独立副本 |
| GET / HEAD | `/api/showcase/:id/files/:objectId/thumbnail?size=160\|640\|1600` | 公开且逐次校验作品文件成员关系；GET 仅返回 JPEG 缩略图，缓存缺失时排队并返回 `202`；HEAD 只检查缓存，不触发生成 |
| POST | `/api/showcase` | 已登录；发布并返回 `ShowcaseDetail` |
| POST | `/api/showcase/:id/clone` | 已登录；画布返回 `CanvasProject`，图片／视频返回当前账号对应工作台历史记录，不提交生成任务 |
| DELETE | `/api/showcase/:id` | 作者或管理员；下架成功返回 `true` |

列表沿用 `model.Query` 的 `keyword`、`page`、`pageSize`，`type` 为空或 `canvas`／`image`／`video`。页码默认 `1`，每页默认 `20`，最大 `500`。关键字检索标题、说明和发布作者名称，按发布时间倒序。`ShowcaseWork` 字段为 `{ id, ownerUserId, authorName, title, description, type, coverUrl, mediaUrl, createdAt, updatedAt }`；时间为 UTC RFC3339，未设置封面或主媒体时对应 URL 为空字符串，不填充虚假图片。

发布入参为 `{ title, description, type, projectId?, objectId?, coverObjectId?, width?, height? }`。标题必填且最多 120 字，说明最多 4000 字。`canvas` 必须提供当前账号已持久化且未删除的 `projectId`；前端发布前须等待 `flushProjectSave`。`image`／`video` 必须提供当前账号服务器媒体 `objectId`，后端合成一个媒体节点的独立画布。媒体索引未记录原始尺寸时，前端必须从实际文件解码并提供整数 `width`／`height`（均为 `1..65536`）；不能使用 UI 占位尺寸或固定 16:9 替代原始比例。可选 `coverObjectId` 必须是当前账号的安全位图；不提供时取画布首张图片，否则保留无封面画布图标。

发布白名单只保留已校验的节点类型／ID、几何布局、标题、文本／提示词、安全生成设置、分组与合成引用及有效连线；项目内节点 ID 保持一致。不公开源项目或 Flow ID、Flow revision、聊天会话、密钥、私有渠道／端点、Agent 运行与任务状态。导演台支持清洗后的 v1 场景、机位、几何、姿态和动画设置；本地／外部模型资源不能独立复制时明确提示先导出图片／视频，不能静默丢失场景。非服务器、临时、外部或不属于发布者的媒体，以及不支持的节点内容，返回可操作的失败说明。

`thumbnailUrl` 是非权威的派生预览缓存：数据 URL、Blob 或外部缩略图有意不进入快照，不阻断已有服务器视频发布；有效且属于发布者的服务器图片缩略图仍独立复制。主媒体、生成参考、合成输出与导演台资源不适用该缓存例外，必须可以独立复制，否则发布失败。

允许媒体仅为白名单位图图片、音频与视频，拒绝 SVG、HTML、脚本和文档。发布和克隆使用成熟 S3 SDK `CopyObject` 创建独立对象，清除源存储元数据，并用有界 Range 读取校验副本实际字节签名及 MIME 类别，不能通过伪造上传 MIME 公开文档。对象存储仍是私有桶，通用 `/api/files` 不开放匿名访问，管理员素材目录的既有授权不变，任意 `storage_refs` 不授予作品权限。

公共画布原媒体使用 `/api/showcase/:id/files/:objectId/content`；缩略图使用同路径下的 `/thumbnail?size=160|640|1600`。两个入口都逐次校验作品作者状态与专用文件成员关系，不接受私有媒体票据或 S3 凭据。原文件复用内部 S3 签名及 `X-Accel-Redirect`，保留原生 Range 与条件响应。缩略图只返回服务端已生成的 JPEG；GET 遇到未生成缓存时持久排队并返回 `202`，HEAD 只检查缓存、不触发生成，任何情况都不回退传送原图。缩略图响应为 `private, no-cache`，每次请求重新鉴权。

作品、作者不存在或被禁用时公开详情／媒体返回 HTTP `404`；文件 ID 必须精确属于该作品，否则同为 `404`。未登录写入返回 `401`，非作者非管理员下架返回 `403`。删除先撤销作品及文件成员关系，再清理副本，因此后续公开读取立即失效。正常删除源文件／源画布不影响已发布快照；引用重建及孤立文件清理保留作品媒体。克隆再次复制媒体、重映射所有稳定引用，并在一个事务内保存新项目、新 Flow（revision `1`）、新时间及当前账号对象引用；不沿用作者 Flow 或运行信息，作品或源数据删除后克隆仍独立可编辑。


## 媒体音频提取

`POST /api/media/extract-audio` 需要登录，支持两种来源：已保存的视频提交 JSON `{ storageKey: "server:<id>" }`；本地／Blob／外链文件提交 multipart 字段 `file`。JSON 路径先校验当前活跃账号和源对象实时读取权限，仅接受当前服务端私有存储的视频原文件，不接受 URL、首帧、直连 WebDAV 或其他账号未公开对象。服务端直接流式读取原视频，浏览器无须先播放、下载正文或重新上传整段视频；原视频仍须存在且可读取。

已保存来源上限为 `1000 MiB`（最多 20 段各 50 MiB 的合成输入总量），multipart 上传仍为 `50 MiB`；按元数据、响应长度和实际读取检查大小。FFmpeg/ffprobe 只处理自包含视频，提取首条音轨，执行时限 10 分钟，输出小于 `15 MiB` 的 `audio/wav`；时长通过 `X-Audio-Duration-Ms` 返回。无音轨、文件无效、越权或超过限制时返回明确错误，不从首帧生成或伪造音频。该接口不写对象存储，画布随后等待音频上传成功和项目保存成功才提示完成；合成控制节点的音频关联实际成片输出节点，不改变合成的混音策略。

## 系统配置

`GET /api/settings` 返回已登录用户可读的非密钥配置（“公开配置”不表示允许匿名请求），管理员 `GET /api/admin/settings` 返回 `{ public, private }`。响应沿用 `{ code, data, msg }`。写入改为分组接口，旧 `POST /api/admin/settings` 已移除：

| POST 路径 | 请求及返回的 data |
| --- | --- |
| `/api/admin/settings/public/models` | `{ availableModels, defaultModel, defaultImageModel, defaultVideoModel, defaultTextModel, defaultAudioModel }` |
| `/api/admin/settings/public/pricing` | 模型价格数组，清空时显式提交 `[]` |
| `/api/admin/settings/public/prompts` | `{ image, video, text, workflow, workflowAgent }` |
| `/api/admin/settings/public/access` | `{ allowRegister, allowCustomChannel }`，两个开关都需明确填写 |
| `/api/admin/settings/private` | 私有配置对象，不接受公开配置 |
| `/api/admin/upstream-usage/sync`（POST） | 手动同步已启用的上游消耗渠道，成功返回 `true`；任一渠道失败返回统一失败响应，同时在同步状态中记录渠道错误 |
| `/api/admin/upstream-usage/status`（GET） | 返回近两天上游记录及各渠道同步状态 `{ logs, states }`；字段含 `channelId`、`lastSuccess`、`lastError` |

各接口只更新对应组的字段或子表，不用客户端整份快照覆盖其他组；价格与档位在同一事务内提交，失败保持原价格。独立保存成功仅返回本组规范化结果，前端只回填本组，保留其他组未保存的草稿。公开保存不解析私有 JSON，也不校验无关组价格；私有渠道、日志开关与容量统计保存不再写公开配置。公开读取不包含渠道密钥，已冻结账单的价格快照不受改价影响。

新账号或未保存个人配置时，`GET /api/v1/user-config` 正常返回 HTTP `200` 与 `code: 0`，可以不包含 `modelConfig`；初始 ETag 为 `"0"`。不存在个人配置不是读取失败，不因读取而创建个人配置或写入系统默认模型。`GET /api/settings` 返回公共默认音频模型；user-config 响应的 `generationOverrides.audioModel` 标识是否保存了个人音频模型选择。用户个人音频模型优先于公共值；视频参数仍由个人配置或节点 metadata 决定。

## 本地账号注册

`POST /api/auth/register` 接收 `{ username, password }`，沿用现有本地账号注册服务。成功返回 `{ code: 0, data: { token, user }, msg: "ok" }`，创建的账号角色为 `user`，前端保存会话后自动登录。

`public.auth.allowRegister` 关闭时，前端隐藏注册入口，服务端仍会拒绝直接注册请求。用户名已存在、注册关闭或其他校验失败时返回业务失败，前端使用 `msg` 展示原因。

## 文本模型代理

后台文本推理统一请求上游流式响应：Chat Completions 和 Responses 使用 `stream=true`，Gemini 使用 `streamGenerateContent?alt=sse`。图片、视频、语音及媒体生成工具请求保留原传输方式。

调用方未开启流式时，服务端汇总为原协议的完整 JSON，保留正文、推理、工具调用和 usage；开启流式时及时转发片段。非流调用遇到上游错误或截断沿用 `{ code, data, msg }` 失败结构；流式响应已经开始时用 SSE `data: {"error":{"message":"..."}}` 通知失败，并保留供应商 `error.message` 的有界安全文本，不能再统一折叠为无原因的“操作失败”。共享文本成功终态在费用结算完成后才放行，不能先发成功终态再补发计费错误。供应商明确失败解除冻结；传输中断、取消且结果未知或无效用量保留冻结待核对，已开始的响应不重试。仅完整成功且完全未提供 usage 的文本允许按本地 Token 估算结算，不向上游响应伪造 usage。

AI 调用日志在调用结束后写入；运行中不预先产生终态记录，列表通过查询／刷新读取。本地准备／限流／计费拒绝的日志 `status=0`，阶段见 `metadata`，不冒充上游 HTTP 状态；普通共享模型请求在有预冻结账单时写入 `billingId`，管理端 AI 日志支持按账单 ID 精确筛选，账单详情可跳转查看对应请求。正常视频处理中轮询与重复终态不重复记录，视频轮询不继承创建账单的 `billingId`。浏览器本地直连仍由既有上报开关控制，通常没有账单关联。姓名优先昵称、为空回退用户名，列表已有空姓名只读关联当前用户填充响应，不修改原日志或恢复旧文件。multipart 仅记录字段和文件元数据摘要，避免二进制进入文本字段。

画布媒体调用日志在未发送上游时使用原始接收请求的脱敏摘要，`requestBody.requestStage=received`；已发送时记录适配后的出站摘要，`requestStage=upstream`。本地失败的返回详情包含 `phase=local_prepare`、`upstreamRequestSent=false` 与本地错误，后台明确标注“请求未发送至上游”；发送后没有收到响应的情况保留提交结果未知提示。Seed-Audio 参考音频格式／探测／解码失败在诊断中记录 `referenceIndex`、`referenceBytes`、`referenceDeclaredMime` 和 `referenceDetectedMime`，不记录音频内容或 MIME 参数。既有空请求日志不自动恢复。

## 模型账单与余额

计价规则由公开配置 `modelChannel.modelCosts` 提供，结构见[系统设置](system-settings.md#模型算力点)。未配置价格、规格未定价、账户可用余额不足或存在待补款账单时，拒绝发起新的共享渠道调用；不会默认免费。

非 Token 计价支持顶层 `usageSource: "request" | "result"`，未填写默认为 result。request 仅在确认生成成功后使用预授权时固定的请求数量、秒数或一次请求计量，缺少供应商计数不阻止结算；结果未知或处理中仍冻结，明确失败退款。价格快照固定来源，修改设置不会把旧账单切换成 request，也不会追补历史账单。

文本预冻结按服务端估算的输入 Token 与输入单价计算，收费模型至少冻结 1 点，显式全零费率冻结 0 点；不读取文本固定 `reserveCredits`。最终优先采用供应商 usage，明确零值不会被估算覆盖。仅完整成功且未提供任何 usage 时才本地估算输入和聚合后的输出；`null`、字段缺失、无效 usage、截断、超限及网络失败不触发估算，保留冻结待核对。

`/api/auth/me` 和登录返回的用户信息包含 `credits`（总余额）、`frozenCredits`（冻结余额）、`availableCredits`（可用余额）。冻结不扣总余额；终态成功以单条 `ai_settle` 流水结算，`amount` 保存正数最终花费，`frozenChange` 同时记录冻结释放；失败解除冻结仅释放冻结，不增加总余额。历史 `ai_unfreeze` / `ai_consume` 流水保持可读。

| 方法 | 路径 | 权限与用途 |
| --- | --- | --- |
| GET | `/api/v1/billing` | 已登录用户，仅查询自己的账单 |
| GET | `/api/admin/billing` | 管理员查询全部账单 |
| POST | `/api/admin/billing/:id/resolve` | 管理员核对账单、补录用量结算或退还冻结 |
| GET／POST | `/api/admin/users/:id/frozen-cleanup` | 预览／短信验证后一次性清理目标用户全部冻结点及未终态冻结账单；管理员短信发送使用 `/api/admin/billing/phone/send`，允许已绑定管理员手机号接收解冻验证码 |

列表沿用 `keyword`、`page`、`pageSize`，额外支持 `status=reserved/awaiting_usage/awaiting_payment/settled/refunded`；返回 `{ items, total }`。订单含 `reservedCredits`、`actualCredits`、原始价格 `pricing`、请求计价规格 `request`、已知用量 `usage` 和核对原因 `reason`；三个快照字段是 JSON 字符串，不包含渠道密钥、提示词或媒体内容。文本 `request.estimatedInputTokens` 固定本次输入估算，`usage.reported: true` 表示供应商／人工确认用量，`usage.estimated: true` 表示本地估算，两者互斥；本地估算不声明缓存用量。

管理端账单增加 `status=frozen`，包含三种未结状态；条目增加 `userDisplayName`、`aiResults`、`refundAllowed`、`refundBlockedReason`。`aiResults` 同时关联账单的 AILog 请求和视频任务，统一返回 `success/failed/processing/not_accepted/unknown` 结果；请求结果包含接口、模型、上游状态、响应或错误，视频结果保留任务进度和是否已有视频。视频任务仍仅用于视频账单的安全解冻判断。管理端 `/api/admin/credit-logs` 支持 `type=freeze` 或 `ai_freeze/ai_settle/ai_consume/ai_unfreeze/ai_refund` 单类型筛选，保留分页及昵称／用户名／用户 ID／账单 ID 搜索，并返回精简关联 `billing` 状态与 AI 结果。

核对入参为 `{ action: "settle" | "refund", reason: string, usage?: object }`。`reason` 必填；首次人工结算需要确认的真实 `usage`，待补款重试可省略以复用已保存用量及其来源。用量结构包含 `reported`、`estimated`、`inputTokens`、`outputTokens`、`cachedInputTokens`、`totalTokens`、`images`、`durationMillis`、`size`、`quality`、`audio`。视频 Token 输入必须同时设置对应的 `outputTokensReported` 或 `totalTokensReported`，以区分明确零值与未报告。文本 `inputTokens` 包含缓存部分；人工补录真实用量使用 `reported: true`，不能同时声明本地估算。

`usage.requested: true` 表示服务端已确认成功并按原请求快照计量，不能同时设置 reported 或 estimated；供应商 `billingUsage` 不能自行声明 requested 或 estimated 来证明成功。request 账单人工确认成功时仍提交 `usage.reported: true` 和核对原因，服务端据原请求快照生成 requested 用量，忽略人工输入的数量／时长；界面无需补录这些计数。待补款自动重试复用原用量快照及来源。

重复处理同一终态不会重复扣费或解冻；已退款不能再结算，已结算不能用未完成调用退款接口退费。实际费用超过余额时保存 `awaiting_payment` 和用量快照，业务接口返回待补款错误，不把订单改为已结算或负余额。

后台单笔“解除冻结”复用管理员 `action=refund`，需确认账单与填写原因，成功后再刷新；只释放冻结，不增加总余额。账单核对页的单笔手动解除仍执行账龄、待补款和视频结果校验。用户管理的批量清理则在短信验证后锁定目标用户和全部未终态冻结账单，逐笔写入 `manual_unfreeze` 流水，并为无关联账单的历史冻结写独立流水，再将冻结余额清零；此操作明确覆盖单笔资格限制，但不增加总余额。没有冻结点的用户不显示批量清理按钮，空账单列表按空数组处理。管理员解冻短信允许已绑定的管理员手机号接收验证码，仍遵循发送频率、次数、过期和消费校验。

普通共享代理提供 `X-Billing-ID`，非流媒体响应可通过 `X-Billing-State` 查看当次结算状态；流开始时状态可能仍是 `reserved`，最终以账单查询为准。图片/视频实际已生成但费用待核对时保留生成结果和持久账单，不能因费用状态把成功生成伪装成供应商失败或自动再次提交。

## 画布 Agent

画布 Agent 接口使用 `/api/canvas/agent`。普通请求沿用 `{ code, data, msg }`；启动执行返回运行快照，执行与 HTTP/SSE 连接独立，断线不会自动重跑工具。

后台 `/api/admin/models` 保存文本模型的整数 `contextWindowTokens`（至少 4096，新增表单默认 32768），`/api/models` 返回相同字段。Agent 每次运行按实际 `textModel` 查询后台窗口，不接受浏览器提交的窗口值，也不再使用环境变量覆盖；保存后对后续运行立即生效，运行中的配置不变。已登记 BYOK 模型同样使用后台窗口，未登记的自备模型使用独立的 32768 默认预算。

画布 Agent 输入区可选择文本模型，选择保存到当前画布的 `agentConfig.textModel/textChannelId`，不修改个人全局默认模型。发送时 `model` 与 `textModel` 一致，执行期间锁定选择；已停用或移除的模型必须重新选择，不静默替换。

上下文压缩只替换模型可见的历史摘要，不修改原始轨迹或重放工具。大型交换先保存为会话隔离的 artifact；摘要保留有界证据索引，模型需要原文时可通过 `canvas_actions` 中的只读 `read_result` 动作恢复。

`read_result` 参数为 `{ artifactId, offset? }`，`offset` 为非负整数字节位置，默认 0；每页最多 4096 字节，返回 `{ ok, artifactId, text, offset, nextOffset, totalBytes, done }`，UTF-8 字符不会在分页边界被切断。引用只能在相同租户、用户和会话内读取，不受本次 run ID 限制；不存在、跨作用域或非法 offset 均失败。结果原文和 artifact ID 不投影到公开工具进度详情。

证据保存、模型摘要、取消或摘要校验失败时保留原检查点，不提交部分摘要；摘要请求继续经过原 SDK 模型客户端和上游代理的鉴权与计费链。

无工具声明的摘要请求独立保留其结构化输出合同，不应用画布工具提示词回退。Chat 的 `response_format` 转为 Responses 时映射到 `text.format`。上游返回失败终态时不接收部分正文；Agent 公共错误用中文说明容量超限、输出长度限制、安全拦截等已知原因，未知技术错误不直接回传原始调用链。完整脱敏诊断仍保留在服务端日志。

摘要维护默认以 8192 tokens 为输出目标，并按模型安全窗口的三分之一、profile 默认上限与本轮显式上限收窄；输入预算同时扣除该输出预留。维护请求对已声明推理档位的 profile 使用 `low`，其他 profile 显式省略推理控制，不继承主规划的高推理配置。结构化摘要限制列表与字符串长度，并合并旧事实而非持续追加；上游仍返回 `max_output_tokens` 时不能提交部分摘要或重放画布工具。

Agent 的实际出站请求和原始响应写入既有 AI 调用日志：默认路径为 `data/logs/ai-calls/ai-calls-YYYY-MM-DD.log`，可由 `AI_LOG_DIR` 修改。`requestBody` 先记录 `canvas_agent_request parameters`（run/session、模型、真实 stream、各协议输出上限、推理及格式参数，缺省为 null），随后 `body` 为实际请求正文；`responseBody` 先记录 `canvas_agent_response`（上游 HTTP 状态、received、内容类型、bytesRead、truncated、eof/readError），随后为响应正文或 SSE 事件。日志条目的 `status` 仍是本地处理结果，可与上游状态不同。

两类正文各限制 64 KiB，超长保留头尾并显示截断标记；凭据与媒体数据脱敏，普通提示词和摘要内容保留，不记录鉴权头。原生工具回退与纠错分别记录各自的实际请求/响应；日志不预读或延迟等待完整响应后才转发，不改变推理和重试行为。

Agent 在 Harbor 本地拒绝请求时也记录诊断，不再依赖实际 HTTP 出站：进程日志以 `canvas_agent_failure` 开头，同时写入上述 AI 日志文件，条目为 `method=LOCAL`、`endpoint=canvas-agent/local-diagnostic`。记录错误分类、错误链、run/session、模型与渠道；配置、装配及运行失败没有可观测请求时，预算估计保持 `null`，不把未知值写成 0。

本地容量诊断包含窗口、安全预留、请求或 profile 输出预留、可用输入上限和 SDK token 估算分项。拒绝条件为 `estimatedInputTokens >= max(0, contextWindowTokens - ceil(contextWindowTokens * contextWindowReserve) - outputReservationForComparison)`；未声明输出上限时，真实上限未知，但 SDK 在该公式中的输出扣减为 0。`estimateScope` 区分准备前的 canonical 请求与最近重建候选，不能直接当作叶端协议转换、媒体物化后的精确值；SDK 错误链保留其已报告的实际拒绝数字。

`upstreamRequestSent=false` 仅指被本地拒绝的候选，不能用于断言此前重试或维护从未调用上游；`upstreamStatus=null`，本地 400 分类不代表供应商返回 HTTP 400。canonical 正文经过脱敏与 64 KiB 限制，只写 AI 日志文件，不打印到进程日志。前端主要错误提示统一为中文；明确展开的错误详情和开发诊断可以保留技术原文，不能把模型正常输出当作错误翻译。

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| GET / POST | `/sessions` | 列出 / 创建项目会话 |
| PATCH / DELETE | `/sessions/:sessionId` | 重命名 / 删除会话 |
| POST | `/sessions/:sessionId/runs` | `{ prompt, resumeRunId? }`；新运行提交用户请求，恢复时必须指定同用户、同会话最近一次 `error/interrupted` 且存在有效 checkpoint 的原运行；成功、取消、非最近运行或无效 checkpoint 均不可恢复。恢复保留原 prompt，新 run 关联原 run。|
| GET | `/runs/:runId` | 读取完整运行快照及当前画布；快照可包含公开恢复投影 `recovery: { canResume, lastCompletedStep, currentStep, blockedReason? }`，不包含 checkpoint 内部正文。|
| GET | `/runs/:runId/events` | 订阅 SSE 执行结果 |
| POST | `/runs/:runId/cancel` | 停止后续 Agent 操作 |
| POST | `/runs/:runId/approval` | 提交指定 token 的删除审批 |
Agent 请求必须通过真实账号 Bearer 或会话 cookie 认证；`/guest` 发行入口与 `X-Agent-Guest-Token` 授权已移除。已登录账号仍可使用不启用云同步的本地工作区，但“本地”不是匿名授权方式；客户端不得提供用户身份或伪造工具结果。

SSE 每帧包含 `id` 和 `data`，`data` 为 `{ id, kind, data }`，`id` 为递增数字。`snapshot` / `done` 携带完整公开快照（包括 `blocks`、`plan`、可选 `recovery` 和 `eventId`）；`block` 携带 `{ runId, block }`，按稳定块 ID 完整更新当前块；`plan` 携带 `{ runId, plan }`。`canvas` 携带已提交画布与创作状态，`approval` 携带待确认 token。客户端拒绝其他运行与旧游标事件，完整快照用于恢复观察，不触发工具重放。

停止 Agent 保留已经提交的媒体任务。终态 SSE 结束后，客户端仍需查询运行快照直到媒体任务结算。会话的 `lastRunId` 用于刷新后恢复这段观察。

Agent 的规划和压缩摘要等模型推理请求，在尚未向 Harbor 返回响应时遇到上游 HTTP 502、503、504，会对同一请求最多重试两次，分别等待 1 秒、2 秒。重试不重跑整轮 Agent，不重放画布工具或媒体提交；网络异常、其他 HTTP 错误和已经开始的响应流不会自动重试。停止执行会取消退避等待。同一传输重试复用一次预授权，成功后按最终实际 Token 结算；明确拒绝解除冻结，未知结果或缺失用量保留待核对。已完成推理后的 JSON 纠错是新的实际模型调用，单独保留账单，不把前次已消耗用量伪装成免费。

`blocks.kind` 为 `commentary`、`tool`、`plan`、`final`、`error` 或 `stop`。公开文字在当前块内流式更新，模型步骤结束后保留；最终答复、错误和停止不覆盖此前文字。`update_plan` 通过现有 `canvas_actions` 更新本轮计划，不修改 Flow revision；媒体动作可用 `planItemId` 关联计划，只有实际媒体成功才标记完成。计划状态为 `pending/running/waiting/completed/failed/cancelled`。
恢复仅允许对同一用户、同一会话最近的失败或中断运行使用 `resumeRunId`，保留原 prompt 并建立新的关联 run；成功与取消运行不开放恢复。checkpoint 保存版本化 planner 原查询／目标／实际轨迹、待执行决策及步骤／动作日志，正文仅供服务端执行，不投影到浏览器。动作以步骤及步骤内序号区分，复用已有确认结果；相同参数出现在新步骤不构成重复。执行前先持久化 intent；若副作用结果未知则阻止重发并提示用户核对，不推定上游 exactly-once，也不保证媒体账单原子性或自动恢复。
该恢复会以 checkpoint 证据启动新的 planner turn，不反序列化跨进程的 Harbor `RunContext` 或原始模型调用；因此不能把它描述为原 LLM 步骤的精确 redrive。已确认动作只复用持久化结果，未确认动作 fail closed。

画布 revision 冲突使用 HTTP 409；请求失败不能把旧快照重新提交为新的 revision。审批必须属于原用户、会话和运行，过期或重复 token 返回失败。

## 图解项目与 SVG Agent

以下接口均需登录，继续使用 `{ code, data, msg }`。用户 ID 仅从会话取，不接收客户端归属字段。

| 方法与路径 | 请求／结果 |
| --- | --- |
| GET `/api/v1/anatomy/projects` | 当前账号摘要数组 `{id,title,example?,createdAt,updatedAt}` |
| GET `/api/v1/anatomy/projects/:id` | 完整项目，额外含 `prompt,svg,html,report` |
| POST `/api/v1/anatomy/projects` | `{id?,title,prompt,svg,html,report,example?}`；无 ID 新建，有 ID 只能更新自己已有项目，返回完整项目 |
| POST `/api/v1/anatomy/generate` | `{prompt,model?,channelMode?,conversation?,currentArtifact?}`，默认后台文本模型；返回 `{title,svg,html?,report?}` |
| POST `/api/v1/anatomy/generate/stream` | 同请求体；返回 `text/event-stream`，事件为 `{kind:"progress",data:{phase,status,message,entityIndex?,entityTotal?,entityId?,entityName?}}`、`{kind:"done",data:{title,svg,html?,report?}}` 或 `{kind:"error",data:{message}}`；生成期间每15秒发送 SSE 注释心跳保持连接 |
保存标题限100字、提示词限12000字节；SVG 和 HTML 模板分别校验，HTML 最终含内嵌实体图片时最多8MiB。禁止脚本、事件、样式、外链及非白名单 SVG 属性；HTML 仅允许自包含资源并注入禁网 CSP。保存内置示例时仅保留白名单示例标识，忽略 SVG/HTML。生成仅用服务端渠道配置，不接受客户端 API Key 或上游 URL。

生成接口可同步返回或通过 `/stream` 持续返回阶段事件，前端等待最长900秒，无后台任务恢复和自动重试；网络失败、文本生成失败或任一实体图片失败不会覆盖预览或已确认项目。已完成的文本／图片供应商请求按现有规则结算或保留核对状态，不以最终 HTML 校验失败伪造退款或生成成功。

SVG 内部渐变引用仅允许 `fill`／`stroke` 使用精确 `url(#id)`，目标必须为同文档已定义的 `linearGradient`／`radialGradient`，不允许外部 URL、重复 ID 或非渐变目标。允许基础颜色／语义属性并移除无害 XML 注释；校验错误在 `msg` 中指出具体元素、属性或引用失败原因。

### Anatomy 交互 HTML 制作接口

`POST /api/v1/anatomy/generate` 仍接受 `{prompt,model?}`，现在先由文本模型规划1至8个实体，再逐个使用当前账号有效默认图片模型（无个人偏好时继承系统默认）生成统一视角配图，整个受限 HTML 制作循环最多24轮文本模型调用，返回 `title/svg/html/report`，其中新作品使用 `html`，`report` 为实际关卡和未运行验收的字符串数组。实体图片由服务端校验、缩放并以内嵌 `data:image/...` 写入 HTML；图片生成失败直接终止本次制作，不自动重试，不把图片二进制带入文本模型上下文。文本与图片调用均沿用协议、计费及日志；失败不自动重试未知收费结果。未接入 Harbor 调度或浏览器 worker，报告明确 `browser=not_run`。

连续聊天可传 `conversation:[{role:"user"|"assistant",text:string}]`，最多16条、每条12000字节、合计64KiB；本轮需求仍放 `prompt`，不重复放进历史。`currentArtifact:{html?,svg?,example?:"dial-indicator"|"desk-computer"}` 是本轮真实修改输入，优先使用 HTML，其次 SVG、内置示例；HTML 先执行既有安全及8MiB限制，SVG仍限512KiB。HTML 中实际 img src 的内嵌图片被提取为服务端映射和受控占位符，文本模型不接收图片 base64；恢复作品、原设计及参考/实体状态，修改标注和交互复用原图片，不要求配置或调用图片模型。草稿不视作本轮已验收，仍须正常执行结构／安全检查才可 finish。SVG 和内置示例作为修改参考进入正常制作流程。HTTP 请求体上限52MiB，容纳8MiB作品 JSON 最坏转义与有界消息；作品与历史仍分别受上述业务限制。最多24轮、总时限15分钟，SSE progress/done/error 协议不变，不增加聊天持久化或数据库。
函数调用参数由 JSON Schema 约束并经服务端再次校验；实体计划作为 `plan_entities.entities` 原生数组传递。函数调用失败、调用数不为1或上游拒绝 strict Schema 时，本轮不会执行任何工具，也不会降级为自由文本解析或自动重试该模型请求。
Anatomy 每轮不再要求模型把工具调用写在普通文本中，也不使用 JSON 文本提示作为协议。请求按渠道发送原生函数工具：OpenAI Chat Completions 使用 `tools` / `tool_choice:"required"` / `parallel_tool_calls:false`，Responses API 使用原生 function tools 和 required tool choice，Gemini 使用 `functionDeclarations` 和 `functionCallingConfig.mode:"ANY"`。每个函数参数附 JSON Schema；OpenAI/Responses 启用 strict schema，Gemini 使用其 function declaration 参数 Schema。服务端只执行且只接受每轮一个已声明函数及符合参数 Schema 的参数；普通文本、零调用、多调用、未知函数或不支持该协议的渠道明确失败，不回退到提示词 JSON。非 Gemini 渠道的 JSON Schema strict/tool calling 是否可用取决于上游兼容服务；调用遭拒时 AI 调用记录保留上游错误，管理员需改用支持该能力的渠道／模型。

项目保存/读取新增 `html` 与 `report`（保存接口 report 为说明文本字符串）。服务端校验自包含 HTML 并插入禁网 CSP；前端只能使用不含 allow-same-origin 的 `sandbox="allow-scripts"` iframe。不得把 HTML 插入主站 DOM。静态 SVG 仍执行原白名单校验。HTML 模板限制 512 KiB，内嵌图片后的完整作品限制 8 MiB；HTML 中的实体图片只能使用系统替换的 `anatomy-entity:<id>` 占位符。
- Anatomy Agent 的参考资源来自项目内 `web/public/anatomy/references/`、`kit/`、`scripts/`，内容同步自 `../videoskills/anatomy` 的 MIT 许可资源。`read_reference` 仅允许这三个目录及三个内置入口文件，单文件不超过256KiB；不会执行脚本、安装依赖或开放任意文件路径。


## new-api 上游用量同步／Webhook

- `usageReport.dailyEnabled`、`thresholdAlertsEnabled` 与 `overlapMinutes` 可配置；渠道可覆盖重叠窗口。配置未显式提供开关时后端默认开启，原固定窗口默认值为 10 分钟。
- `/api/admin/upstream-usage/sync` 手动同步启用中的渠道，`/api/admin/upstream-usage/status` 返回近两天记录与逐渠道游标和错误；设置页提供同步和状态查看控件。
- Webhook 使用投递键、数据库 claim 和超时 claim 回收，降低并发重复发送；失败保留错误并允许后续重试，2xx 响应中常见错误码会判为失败。

## 老画布视频任务关联恢复

`POST /api/v1/videos/recover-canvas-task` 仅接受 `{projectId,nodeId}`，要求登录。服务端在项目锁内读取当前用户未删除的 graph0 项目及已保存视频节点，合并节点运行信息，提取原上游任务 ID、模型与渠道；不接受客户端指定这些字段。graph1 仍使用关系任务链路。

相同快照生成稳定恢复 ID，重复 POST 不覆盖已有任务；同账号同模型／渠道的已存在原任务优先复用。恢复记录 `recovery_only=true`、没有生成请求或新账单，初始为 `submission_unknown`，后台只查询原供应商任务，不派发生成，不冻结、结算或退款，不参与十分钟终态自动清理。GET 仍只读，不补记录。缺原渠道／上游 ID（只有本地 ID）时拒绝恢复并保留待确认提示。已存本站视频先校验文件 ACL 和视频 MIME 再关联完成结果，不代表本轮验证过实际媒体字节。画布手动重试查询遇 404 才调用恢复接口，自动轮询不触发补建。

画布打开阶段不调用 `/videos/recover`，只解析已有存储媒体。旧画布自动视频轮询要求生成中状态、开始时间和任务 ID 同时存在；空节点不请求任务接口，查询 404 后暂停自动轮询。`POST /videos/recover` 缺任务 ID 或所属任务不存在时返回 HTTP 404，立即停止下载／补存／上游访问，不记作供应商补回失败；已有任务的真实补回错误仍保留日志。显式手动 `/videos/recover-canvas-task` 不受影响。

## 王牌 AI 渠道协议

- 渠道协议值 `wangpai`，BaseURL 接受站点根地址、`/api`、`/api/v1`，出站路径为 `/api/v1/generations`、`/api/v1/generations/{id}`、`/api/v1/usage`，不重复拼接前缀。
- `GET /api/v1/models` 保留完整输入 schema，按地址及 Key 隔离缓存，成功 24 小时、失败 30 秒，后台手动读取强制刷新。短 ID 和 `wp_` ID 均以目录为准；出站只用声明的键名、类型和枚举值。多条参考视频／音频逐槽填充，超出槽位或缺必填参数在计费前拒绝。
- 公共 `/api/models` 的视频能力投影取 `wangpai-wan3` 与供应商目录交集，保留平台别名；多个启用王牌渠道取共同选项。时长枚举通过 `output.secondsOptions` 返回，工作台及画布按离散档位选择；`omitResolution`／`omitRatio` 为 true 时隐藏且不提交目录未声明的控件字段。目录不可用的王牌模型暂不展示，不影响其他协议模型。
- 参考视频及音频按 Wan 3 限制：各最多 5 条，单条 1–15 秒、各类累计最多 15 秒；视频单文件再收紧到 50 MiB，音频保持 15 MB。参考视频累计时长加输出时长最多 30 秒，实际数量再按目录槽位收紧。首尾帧角色禁用；声音开关和智能时长须目录明确支持。`perSecondBilling` 源视频加工模型暂不走普通生成入口，不自动同步价格。
- 业务接口响应结构不变；上游 `generation` 包装在服务端转换为通用视频任务状态。
- 结果判定只看 `generation.status`，HTTP 状态不代表任务结果。
