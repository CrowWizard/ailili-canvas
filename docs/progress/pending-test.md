---
title: 待测试
description: 当前版本已实现但仍需人工验证的变更项
---

# 待测试

## 协议路由与配置快照测试修正

- 仅修改测试：`newapi`、`openai-seedance`、`openai-seedance-tun` 分别断言创建、查询和内容路径为 `/v1/videos...`；Ark 路径测试保留 `openai`、`doubao` 与空协议，APIMart 原有断言保留。未修改生产路由。
- 配置快照测试的两条视频价格规则显式填写 `RefVideo: "any"`，继续逐字比较完整 JSON、验证一次查询及顺序；独立 `TestPublicVideoRefVideoTiersRoundTrip` 继续覆盖空值转 `any` 和 `on/off` 档位保存。
- 修改前在本机独立 PostgreSQL 复现三项主测试失败；修改后定向回归 9 个主测试、7 个子测试通过，无失败／跳过。日志 `/tmp/canvas-protocol-tests-Ffs6Sh/after.jsonl`，临时 PostgreSQL 只监听本地 Unix socket，已停止；未接触业务数据库。下方历史记录中的这两类失败对当前工作区已不适用。
- 未运行全量测试或生产构建，未部署、改表或重新打包；真实渠道与浏览器验收继续保留在原事项中。

## 视频设置精简（本地完成，未部署）

- 工作台与画布共用视频设置面板已移除“智能时长”按钮、当前智能时长文字及整个参考素材限制说明区；保留时长滑块／数字输入、比例、清晰度和声音等设置。
- 本次只调整设置界面，不移除素材数量／时长／大小等提交校验，也不改变底层已有智能时长协议处理。
- 定向命令 `cd web && node --test --test-timeout=15000 src/components/video-settings-panel.test.mjs src/lib/video-capability.test.mjs`，21／21 通过，无跳过。未执行类型检查、构建、浏览器或部署。
- [ ] 浏览器确认工作台及画布设置弹层已精简，时长滑块和数字输入仍正常。下方智能时长及限制提示的旧记录为此前实现阶段，当前界面以上述说明为准。

## 王牌目录驱动接入（本地完成，未部署）

- 根据用户提供的 `docs/wangpai-api.md` 新增独立 `wangpai-wan3` 模板。普通生成参考视频／音频沿用 Wan 3：各最多 5 条、单条 1–15 秒、各类累计 15 秒，参考视频与输出时长合计最多 30 秒；视频单文件收紧到供应商 50 MiB，音频 15 MB。实际槽位由目录继续收紧，首尾帧角色禁用。
- 上游 ID 支持 `video-1` 等短 ID，字段和枚举以 `inputs[]` 为准；多视频／音频逐槽发送，不再覆盖。UTF-16 文本长度、必填、类型、枚举和槽位在计费前校验，完整 `/api/v1` Base URL 不重复拼接；未知必填字段没有默认值时明确拒绝。源视频超分／白膜等 perSecondBilling 模型暂不接入普通生成，不自动同步价格。
- 目录按地址和 Key 隔离缓存，成功 24 小时、失败 30 秒，首次及过期后按需拉取，后台手动读取强制刷新。目录请求不跟随重定向，BYOK 使用现有 SSRF 防护。公共目录只返回能力交集，不返回 Key 或完整供应商 schema；目录暂不可用的王牌模型不展示，其他模型继续返回。多个启用渠道的选项取交集。
- 工作台与画布按目录收紧时长、清晰度、比例、声音开关和素材槽位；时长只有 5／15 秒时滑块和数字输入只选这两个档位。配置手册已改为可用的王牌 JSON。快照保持受理时规则，出站仍核对当前目录；目录变更不静默覆盖素材或参数。
- 定向 Go 回归 45 项通过，无失败／跳过，覆盖王牌缓存并发／失效／Key 隔离、重定向与 BYOK SSRF、短 ID 和别名、动态 quality 字段、真实 FFmpeg 视频和 MP3 的两视频＋两音频出站、超槽位前置拒绝、6 份文档配置及共享 Wan／Seedance 能力。前端定向 36／36 通过，无跳过，最终约 8.26 秒；一次并行重跑触及 30 秒执行超时，随后同组独立重跑通过。新增模板及离散档位用例均保留修改前失败记录，未放宽原断言。安全审查子任务因模型额度耗尽无产出，当前线程完成自审并禁止目录默认 URL 绕过素材预检。
- [ ] 后台保存、浏览器交互、真实 Key 目录和收费供应商生成／账单验收。未执行类型检查、生产构建、部署、生产配置或数据库写入，未提交／推送；现有更新包不包含本轮变更。供应商格式／图片尺寸规则继续由上游校验。幂等键持久化、飞行币成本、按源视频秒计费入口及 Webhook 保持待办。

## 视频模型配置手册（文档完成）

- 新增[配置手册](../backend/video-model-settings.md)，提供 Wan 3、Seedance 2.0／2.5 metadata 及 tun 共 5 份模型能力 JSON，附声音开关、参考时长、素材组合和协议选择说明。tun 显式禁用首尾帧角色／参考音频，2.5 tun 仅保留已知供应商要求的 720p／1080p；未把模板范围表述为全量真实验收。
- 该手册初版只整理王牌对照；现已由上方“王牌目录驱动接入”替代相关未实现边界，提供专属模板与完整字段映射。未修改线上模型配置。
- [ ] 按目标渠道在后台保存示例并检查真实请求、浏览器选项及供应商边界。本次只做文档示例解析、引用与空白核对，不运行构建或收费提交；文档不代表前端已部署。

## 视频生成时长滑块（本地完成，未部署）

- 视频工作台与画布共用设置面板，Seedance、APIMart Kling 和 CogVideoX3 的时长按钮统一为滑块＋数字输入。Seedance 2.0 为 4–15 秒，2.5 为 4–30 秒；APIMart Kling 3 为 3–15 秒，Kling 2.6 与 CogVideoX3 仅允许 5／10 秒；Grok 保持 1–15 秒，Wan 下限按后端模板改为 2 秒，上限保持 30 秒，其他通用分支保持 1–30 秒。
- 连续范围按整数秒选择；固定档位数字输入吸附到最近有效值。数字输入复用 Ant Design InputNumber，空值不写入配置，超范围收敛至边界；保留既有 videoSeconds 回调与 visualOnly 隐藏行为，不在渲染期间自动保存配置。
- `cd web && node --test src/components/video-settings-panel.test.mjs src/lib/wan3-video.test.mjs`：12 项通过。新增用例修改前 9 项失败；首次修改后 11／12 通过，剩余为测试树遍历器对未找到元素返回 undefined／null 不一致，修正遍历器后原断言通过。测试执行真实面板函数与回调，未挂载浏览器 DOM，不代表键盘、拖拽或真实提交已验收。
- [ ] 浏览器检查视频工作台／画布明暗主题、数字编辑、固定档位键盘与拖拽、模型切换和保存后的真实请求。未执行语法检查、生产构建、部署或供应商收费测试。
- 后续已接通 `/api/models` 能力目录：工作台侧栏／底部设置和画布按平台模型 ID 读取已展开的 v1 video 规则，联动时长滑块、智能时长、比例、清晰度、音轨开关及首尾帧／参考图片／视频／音频的数量、大小和时长提示。不依赖供应商名称识别平台别名；没有有效规则时保留上述原模型分支。
- 切换模型后派生有效配置，不在渲染期间保存偏好；共享请求入口再次校正输出参数，2.5 别名的 30 秒、Wan 自适应比例与智能时长不会被旧转换覆盖。工作台上传／粘贴使用当前素材上限，提交前校验已知单条／累计时长及素材组合；未知时长或缺少大小信息交给服务端最终校验，不新增参考尺寸／FPS 拦截。明确使用 Seedance 平铺渠道时隐藏其不支持的生成音频开关。
- 最终定向命令：`cd web && node --test src/lib/video-capability.test.mjs src/components/video-settings-panel.test.mjs src/stores/use-config-store.test.mjs src/lib/wan3-video.test.mjs src/services/api/canvas-graph-video.test.mjs "src/app/(user)/canvas/utils/canvas-graph-video-submission.test.mjs"`，34／34 通过，无跳过，约 3.40 秒。覆盖规则解析、别名请求体、精确时长边界、素材组合、工作台／画布配置转换、账号目录清理及已有画布重试保护；函数／元素级测试不是浏览器验收。
- [ ] 后台保存收紧规则后刷新用户页面，核对工作台与画布选项、素材提示、越界旧值和真实请求一致；当前无能力目录实时推送或新轮询。结构化后台表单未增加，本次未部署、未重打更新包，未执行类型检查、生产构建、浏览器或供应商收费测试。

## 模型计量数据来源（本地完成，未部署）

- 后台模型定价新增“计量数据来源”：使用请求参数／使用结果数据。图片按条、按次，视频按秒、按条及音频按次均可配置；文本及视频 Token 仍使用结果用量。未填写来源默认 result。
- 请求计量仅在确认生成成功后，使用预授权时的数量、时长和价格快照；成功结果无需重复报告计数，保存 requested=true、reported=false。结果计量按秒缺少实际时长时保留冻结，不再回退请求时长；原 `TestBillingVideoActualDurationAndTokenPresence` 断言通过，未放宽测试。
- 覆盖普通响应、完整 SSE／Gemini 成功流、可信图片成功入口及视频成功终态；失败、处理中、未知、截断、超限不作为成功证据。任务受理及进度 100% 不等于成功。后台账单展示“请求参数计量”，人工核对该策略时无需补录数量／时长，须确认成功并填写依据。
- 独立临时 PostgreSQL 验证了 6 秒 × 16 点=96 点、重复终态只扣一次、处理中保留冻结、失败退款、配置修改不影响已冻结账单、无效计数不阻止请求策略、结果策略缺少用量保留冻结、待补款重试沿用快照及来源持久化。最终相关 Go 回归 service／repository／handler 含子测试分别 123／36／3 条通过，无跳过；model 包在该筛选下无匹配测试。前端计价 Node 测试 12 条通过。
- 完整 TypeScript 检查未通过，报错位于本次计费修改之外，本次修改计价文件无诊断；另有较广配置快照测试的 refVideo 空值与 any 预期差异，详见 operations-log。审核子任务额度耗尽无产出，由当前线程完成自审。
- [ ] 浏览器验证配置保存、切换 Token 单位、账单来源及人工确认；本轮未执行部署、生产构建或真实计费验收。更新时由现有 AutoMigrate 添加 model_prices.usage_source；不重写历史价格快照，不自动切换旧账单或补结三笔既有账单。本轮未改生产配置／数据库、重打更新包、提交或推送。

## Seedance metadata 协议修复（本地完成，未部署）

- `openai-seedance` 创建走 `POST /v1/videos`，查询与内容分别走 `GET /v1/videos/{id}`、`GET /v1/videos/{id}/content`；基础地址已含 `/v1` 时不重复追加。handler 与画布调用共享对应路径。
- 出站顶层保留 `model`、`prompt`、`seconds`、`metadata`；`duration` 转秒数，`content` 文本进入提示词，图片／视频／音频及角色保留在 `metadata.content`。分辨率、比例、音轨、水印和参考任务类型进入 metadata 白名单，保留显式 false；不把站内配置和未知字段透传供应商。
- 计价识别 metadata 直属分辨率和音轨开关，参考视频维度及结算沿用现有规则。`openai-seedance-tun` 仍使用平铺白名单，不增加音频参考或 `generate_audio`。
- 新增 `seedance-2.0-metadata`、`seedance-2.0-fast-metadata`、`seedance-2.0-mini-metadata`、`seedance-2.5-metadata` 能力模板，仅用于 `openai-seedance`，BYOK 自动按协议选择。平台已配置的 `*-openai` 规则和任务快照不自动放宽；如原规则禁用参考音频，需显式改用 metadata 模板并保留需要的收紧项。无 video 配置的平台模型仍沿用原有不启用模板的行为。
- metadata 音频沿用适配器硬帽（最多 40 项、单文件 100 MB，仍受模型总素材数约束），未宣称供应商支持该上限；不推定供应商音频时长限制，仍禁止仅音频参考。真实供应商边界待验收。
- 本地定向测试通过，包含 Ark／metadata 两种输入、2.0／2.5 素材结构、真实 FFmpeg 视频与 MP3 通过请求入口发送到本地模拟上游、协议隔离、路径、音轨开关及计价。修复前已复现请求体未转换、路径和嵌套计价失败；测试子任务额度耗尽无产出，测试由当前线程完成。初次平铺基线启动超时，后续同组平铺回归通过。
- 后续已按用户授权从服务器用 curl 单次提交真实 metadata 请求：Seedance 2.0、6 秒、720p、16:9、仅一张公开图片，generate_audio=false。任务 `task_iqAZvWsq9SBIuZYGzKSno7D9W3UsZrY5` 返回 HTTP 200，并完成至 completed／100%；成品 3534719 字节，H.264 1280×720、6.041667 秒，无音轨。本地全片解码通过，证据见 `.deploy-artifacts/seedance-live-test/metadata-final-result.json`。服务器宿主机缺少 ffprobe，后处理因此中断后改本地核验，没有重提任务；不能据此判断应用容器缺少 FFprobe。
- [ ] 更新后验证真实图片＋视频＋音频组合、2.5 metadata、站内素材与账单。此次仅从服务器直接请求供应商，未部署、未改远端配置或数据库，未运行全量测试、独立构建或浏览器验收。旧更新包不包含本轮新增修复。

## 最新手动更新包（本地打包完成，未部署）

- 最新交付批次 `2c00679c06dd3aa3efed`，目录 `.deploy-artifacts/manual-update/`，总包 `.deploy-artifacts/manual-update.tar.gz` 为 81908397 字节，SHA-256 `871868bb18b998d38e66d0eb9206675351b01e7537a5cc01ed66d7e2ed0a16bf`。冻结当前工作区 1107 个输入，基准提交 `1d03713`、版本保持 `v0.5.5`，快照摘要 `6e1c1737c1692be93b229601853ab949647419b66b7cc646f9cca0eaec055039`。与上一批仅 `handler/h32api_test.go`、`handler/seedance_openai_test.go`、`repository/setting_test.go` 不同；已包含上方协议路由与配置快照测试修正，旧失败说明不再代表当前状态。
- 前端 webpack 生产构建退出 0，647.7 秒、26 页；1107 个输入构建前后及交付时一致。API 源码 780187 字节／435 文件，前端包 81120473 字节／703 文件；安全归档路径、逐文件字节、内外 SHA-256、旧包备份及 Ansible syntax-check 均通过。项目按配置跳过类型检查，本轮未重跑全量测试、浏览器或真实业务验收。
- 云端镜像 `infinite-canvas-api:build-check-2c00679c06dd3aa3efed`，ID `sha256:96d18ad8c1af6ba711e11910dbc287d0c14045e24b6cf3fdb06ab52e1008233a`，linux/amd64，237764060 字节；本批源码摘要 `bfc54b3a6914300204f571de3931a3fc6db1b80da13e83f09dd57a91f9ff437e` 在控制机和服务器一致。Ansible ok=20 changed=5 unreachable=0 failed=0；Docker 复用缓存，产物 ID 与上一批相同。Compose、app.env 和 current 前后核对通过，未启动应用、部署或访问业务数据库／对象存储。
- 镜像证据已合入 UPDATE／manifest／verification 与 api-image-build-result.json；镜像留在服务器，无镜像导出文件，update.yml 仍按源码构建。旧批次 `4418def0f439ad47d2f7` 完整保留在 `.deploy-artifacts/manual-build-refresh/previous-delivery/`，本批补镜像证据前的包在 `before-image-evidence/`；日志和结构化结果位于父目录。未升版本、提交或打 tag。维护、停写、完整备份、`video_price_tiers` 四列主键核对和真实业务验收仍待完成；下方旧批次仅作追溯。

- 本批最新交付为 `4418def0f439ad47d2f7`，目录 `.deploy-artifacts/manual-update/`，总包 81927789 字节，SHA-256 `e7f43e170e7f7ee96b3c47353149fa32f507e31767a56d07f07d90d4609548c8`。冻结 1107 个源码输入（提交 `1d03713`，摘要 `7aa339a24894dbf2b701caffdf7ff4ed313a4977df0a55e86a445fc43940e1b8`）；前端 webpack 构建退出 0、640.51 秒、26 页，类型检查按项目配置跳过。API 源码 787965 字节／435 文件，前端包 81120338 字节／703 文件；归档安全路径、逐文件字节、SHA256SUMS 与 Ansible syntax-check 通过。
- 云端 API 镜像 `infinite-canvas-api:build-check-4418def0f439ad47d2f7`，ID `sha256:96d18ad8c1af6ba711e11910dbc287d0c14045e24b6cf3fdb06ab52e1008233a`，linux/amd64，237764060 字节，源码 SHA-256 与本批归档一致；Ansible ok=20 changed=5 unreachable=0 failed=0，Compose、app.env、current 核对通过，未启动应用或部署。镜像留在服务器，无镜像导出文件，update.yml 仍按源码构建。
- 本批包含 `31cb681391eb28c5c43e` 之后的新增修改，包括王牌目录驱动接入、视频能力前端联动及视频设置面板精简，因此下方多处“现有更新包不包含本轮变更”的说明对本批已不适用，仅作历史追溯。上一批保留于 `.deploy-artifacts/manual-build-rerun1/previous-delivery/`。维护、停写和完整备份、`video_price_tiers` 四列主键核对、既有测试失败及浏览器与真实业务验收仍待完成。

- 本批最新交付为 `31cb681391eb28c5c43e`（用户再次修改代码后重新打包），目录 `.deploy-artifacts/manual-update/`，总包 81908747 字节，SHA-256 `a90eca19d89b794a672a98d2e7b296727e5b8a5fead76987973933c0f7bc3c91`。冻结 1100 个源码输入，摘要 `aedfbfe09061c819c1de5b4c00f4786a9c831cc68ed471b7eb783555ecaa0a6d`；前端 webpack 构建退出 0、342.98 秒、26 页，类型检查按项目配置跳过。API 源码 778025 字节／431 文件，前端包 81123085 字节／703 文件；归档安全路径、逐文件字节、SHA256SUMS 与 Ansible syntax-check 通过。
- 云端 API 镜像 `infinite-canvas-api:build-check-31cb681391eb28c5c43e`，ID `sha256:568a8b8f52e80c78e0d17e94cf8fc6f3e4d9be6e95547078a7bcd94c07a42781`，linux/amd64，237740100 字节，源码 SHA-256 与本批归档一致；Ansible ok=20 changed=5 unreachable=0 failed=0，Compose、app.env、current 前后相同，未启动应用或部署。镜像留在服务器，无镜像导出文件，update.yml 仍按源码构建。本批包含模型计量来源 usageSource 与 Seedance metadata 修复，d2fdd 批次包不含这些修改。
- 上一批 `d2fdd3e16a53004baf59` 及其镜像证据保留于 `.deploy-artifacts/manual-build-repack-c3xcfkw_/previous-delivery/`。以下 d2fdd 批次的“最新”字样已被以上三条取代，仅作追溯；维护、停写和完整备份、`video_price_tiers` 四列主键核对、既有测试失败及浏览器与真实业务验收仍待完成。

- 后续按用户要求已完成本批云端 API Docker 构建：`infinite-canvas-api:build-check-d2fdd3e16a53004baf59`，ID `sha256:960f587fd005d142228cbc514e3cb8e0ffc7512b049d2983805fb81d741cd395`，linux/amd64，237734336 字节。服务器源码 SHA-256 与本地归档一致；Ansible ok=20 changed=5 unreachable=0 failed=0，Compose、app.env 和 current 前后相同，未启动应用或部署。
- 镜像证据已写入配套包，最新总包为 81907756 字节，SHA-256 `43d0a8b43afcc884014647552a045353308ba3209ad31958142c5cb2146b3de9`。镜像留在服务器，无镜像导出文件；update.yml 仍按源码构建。本次补证据前同批包保留于 `.deploy-artifacts/manual-build-current-ld8pygf8/before-image-evidence/`，云端日志和证据在其父目录。下方“未构建 API”与旧总包摘要是打包阶段记录，最新状态以本两条为准；既有测试失败和真实业务验收限制不变。

- 当前交付批次 `d2fdd3e16a53004baf59`，目录 `.deploy-artifacts/manual-update/`，总包 `.deploy-artifacts/manual-update.tar.gz`；基于 `e2c5f1c` 当前工作区，包含最新未提交 Seedance 协议／平铺请求、计价、分辨率和 Ant Design 6.6.1 修改，版本仍为 `v0.5.5`。
- 冻结 1093 个源码输入，构建前后及交付前摘要一致。Node 22.23.3／Next.js 16.2.9 webpack 构建退出 0，耗时 884.97 秒，生成 26 页；TypeScript 检查按项目配置跳过。本批未运行 API 构建或测试，不沿用旧批次镜像结论。
- API 源码包 767635 字节／424 文件，前端包 81121688 字节／703 文件；归档安全路径、逐文件内容、SHA256SUMS 和 Ansible 本地 syntax-check 通过。总包 81906970 字节，SHA-256 `0dca9c2f4cfaa5e283e6ff83e39f5f05c81a52ed982fc38f16d72984017b29a8`。
- 旧交付目录、总包及摘要保留在 `.deploy-artifacts/manual-build-current-ld8pygf8/previous-delivery/`，构建日志与证据在其父目录。未连接服务器、启动应用、部署、访问业务数据库／对象存储、提升版本、提交或打 tag；本节为打包后补充，不在冻结源码中。
- UPDATE 已按当前源码说明移除 `USER_CREDENTIAL_ENCRYPTION_KEY` 必填校验，保留现有 app.env；skill 内旧的必填描述不代表本批代码要求。既有计费实际时长和 handler 路由测试失败、ref_video 主键核对、浏览器与真实业务验收仍待完成。工作区空白检查发现既有 `h3.yaml:173` 行尾空白及 `handler/seedance_openai_test.go:49` 尾部空行，本轮未修改业务文件。
- [ ] 落实维护、停写和完整备份；核对既有 `video_price_tiers` 四列联合主键，再执行更新及真实业务验收。下方旧批次记录仅作追溯。

## 当前手动更新包（构建完成，未部署）

- 最新交付批次为 `95224edb81c3ab6db28b`，目录 `.deploy-artifacts/manual-update/`，总包 `.deploy-artifacts/manual-update.tar.gz`；基于 `e2c5f1c` 的工作区快照，包含尚未提交的参考视频计价修改，版本仍为 `v0.5.5`。
- 同批冻结 1090 个输入，构建前后及交付前逐文件摘要一致。Node 22.23.3／Next.js 16.2.9 直接 webpack 构建退出 0，耗时 561.42 秒、生成 26 个静态页面；项目配置跳过 TypeScript 类型检查。
- API 源码归档 763558 字节／421 文件，前端归档 81120758 字节／703 文件。安全归档路径、逐文件字节一致性、SHA256SUMS 和 Ansible 本地 syntax-check 通过。本批 API 已在服务器独立目录构建成功，镜像 `infinite-canvas-api:build-check-95224edb81c3ab6db28b`，ID `sha256:24a5ea4aafba00d86ae9630598abb21f3309b65c395e3f68863345787afe7b0b`，linux/amd64，237732673 字节；服务器源码摘要与本地归档一致。
- 已将镜像证据补入交付包，总包更新为 81897341 字节，SHA-256 `1a972836b8f91867ce209f6e1019950b99abe7f925a530eaf93e6f2ddd0aa4b0`。镜像保留在服务器，没有镜像导出文件；update.yml 仍按源码构建，不自动复用 build-check 镜像。补证据前同批包保留于 `.deploy-artifacts/manual-build-e2c5f1c-esi8r87o/before-image-evidence/`，上一批包仍在 `previous-delivery/`；日志及结构化证据位于其父目录。本节为打包后补充，不在冻结源码输入中。
- 初次 Turbopack 因外部依赖链接失败，随后 pnpm webpack 在 420 秒超时；直接调用 Next webpack 后成功，未修改业务代码、依赖或构建配置。此前 Node/V8 间歇崩溃及文件系统健康问题未因本次成功而解除。
- [ ] 升级前在维护与完整备份下单独核对 `video_price_tiers` 联合主键的 `ref_video` 维度；AutoMigrate 不会调整既有主键，本包不自动执行破坏性改表。
- 远端仅隔离构建 API runtime 镜像，Ansible ok=20／changed=5／unreachable=0／failed=0；Compose、app.env 摘要和 current 指向前后相同。未启动应用或执行升级，未访问业务数据库／对象存储，未提升版本、提交 Git 或打 tag。
- [ ] 完整类型检查、浏览器和真实媒体／账单／供应商业务验收仍未执行。Docker legacy builder 弃用提示不影响本次构建成功，未升级构建工具；下方旧批次记录仅作追溯。

## 视频计价新增参考视频维度（已实施，待验收）

- 视频计价规则新增 `refVideo`（any／on／off），后台“视频档位”可选“不限／有参考视频／无参考视频”；未声明的旧规则视为 any。
- 报价时按请求体识别参考视频：`input_video`、`content[].video_url`、`metadata.input.media` 中的 `reference_video`，以及 multipart 上传的参考视频文件；仅图片或音频参考不算。结算沿用报价时保存的值。
- 匹配优先级：规格 > 音频 > 参考视频，精确匹配优先于 any；同规格、音频、参考视频组合不能重复（空值与 any 视为同一档）。
- 服务单测覆盖有无参考视频的报价与结算、通配回退和规则校验；未执行构建与测试。
- 规则保存到 `video_price_tiers.ref_video`（联合主键新增该列，空值写入 any）。已有数据库的表主键不会被 AutoMigrate 改动，需要重建该表或手动调整主键后再保存价格；仓储测试覆盖同规格同音频、仅参考视频不同的三档保存与读回。
- [ ] 在后台为 Seedance 模型分别配置有／无参考视频的价格，提交带参考视频与不带参考视频的视频任务，核对预冻结与最终扣费。

## Seedance 平铺格式请求体转换（已实施，待验收）

- 按用户最新插件契约，`openai-seedance-tun` 出站 JSON 仅允许 `model`、`prompt`、`aspect_ratio`、`images`、`videos`、`seconds`、`resolution`；不发送 `generate_audio`、`size`、`input_reference`、`input_video`、`metadata`、`content`、watermark 或 Ark 参数。
- `duration` 改为 `seconds`，`ratio` 改为 `aspect_ratio`，`resolution_name`／`size` 作为分辨率回退；`content` 中的参考图片／参考视频进入 `images`／`videos`，文本项进入 `prompt`。两个数组是普通参考素材，不代表首尾帧，未提供时不补数组。已平铺 JSON 走相同白名单，非 JSON 保持原样。
- 平铺 `images`／`videos`／`audios` 数组内的 data URL 与长 base64 在日志中脱敏，保留模型、秒数等诊断字段，避免内联素材撑满日志后截断。
- 定向回归通过，覆盖图片／视频／文本转换、可选数组、平铺白名单及真实 `ExecuteCanvasMediaRequest` → 本地 HTTP 上游路径、字段精确比对、`seedance-2.0`／`seedance-2.5` 别名映射和一次提交。
- 真实公开素材已下载并 FFprobe 验证：图片 640×669 JPEG；参考视频 1920×1080 H.264，5.758549 秒。真实 Seedance 2.5 以 480p 提交返回 HTTP 400，插件 `doubao@1.2.21` 明确只接受 720p／1080p，未返回任务 ID；同素材改用 720p 后成功生成，任务 `task_QrLPlwWdfcl0nnygYcGFg0fyuWEfH1Tp` 从 queued／in_progress 到 completed／100%。
- 完成查询只含状态，没有视频 URL；通过 `/v1/videos/{id}/content` 下载，HTTP 206 的 Content-Range 为完整 `0-4690935/4690936`。成品 4690936 字节、1280×720 H.264／AAC、5.042 秒，FFmpeg 全片解码退出 0。证据及 MP4 保存在 `.deploy-artifacts/seedance-live-test/`。直接供应商实测成功，本项目转换／发送入口用本地 HTTP 回归覆盖，尚未部署或完成浏览器、真实站内素材及账单验收；未自动改写清晰度、价格或全局能力模板。
- 扩大 handler 路由检查时，现有 `TestSeedanceNewAPIVideoPaths` 与 `TestResolveAIProxyPathSeedanceUsesArkPaths` 对空协议／`newapi` 的预期不一致；本轮未修改 handler 路由或这两项断言，完整 handler 检查未通过。
- 此前真实日志 `billing-115549dc-741f-44af-adef-aa3ca63626ba` 不含 `generate_audio`，返回 503 `model_not_found`，提示该模型在上游 `default` 分组没有启用的服务渠道；该日志早于当前白名单修订，不能作为新请求成功或失败的证据。
- 当前契约支持普通参考图片和视频；参考音频及首尾帧 `content` 明确拒绝，不发送推定字段名。
- [ ] 用 `seedance` 渠道（`openai-seedance-tun`）提交带参考图的视频任务，在调用日志里确认发出的请求体为平铺字段，并确认上游不再因格式被拒。

## 视频分辨率像素容差（已实施，待验收）

- 视频请求同时携带 `size` 像素字段（如 `864x496`）和 `resolution_name` 档位时，后端不再把像素短边作为独立分辨率档位与白名单比对。
- `size` 像素短边与某档位偏差 5% 以内时归入该档位；超出范围时返回"视频输出分辨率不受模型支持"。
- `size` 仍会校验比例（3% 误差以内），比例不符仍返回"视频尺寸比例不受模型支持"。
- 补齐计价链：multipart 读取 `resolution_name`，视频报价优先 `resolution`／`resolution_name`，未声明档位时才回退 `size`。此前能力校验通过后，`864x496` 仍被报价当作 `496p`，导致已有 480p 价格也无法匹配。
- JSON／带参考图文件的 multipart 报价与结算、未配置档位拒绝、既有图片及视频价格匹配定向回归通过。扩大 `TestBilling` 检查时，既有 `TestBillingVideoActualDurationAndTokenPresence` 在同步结果缺少实际时长的断言失败；移除本轮计价修改的临时 overlay 仍复现，未修改该结算行为。
- [ ] 提交带 `size: 864x496` + `resolution_name: 480p` 的 Seedance 视频请求，确认不再被拒；提交 `size: 3840x2160` 确认 4K 仍被拒。

## 王牌 AI 模型列表接口（已实施，待真实上游验收）

- 王牌渠道在后台读取模型时改为请求 `GET /api/v1/models`（Bearer 鉴权），按返回的 `models[].id` 生成 wp_ 模型列表；Base URL 填 `https://wangpaiai.com` 或带 `/api` 后缀均可。其余协议的读取方式不变。
- 服务单测用本地假上游覆盖路径、鉴权头、排序去空和 401 提示；未执行构建与测试。
- [ ] 用真实王牌 Key 在后台点“读取模型”，确认返回的 wp_ 模型 ID 与上游一致。

## Seedance 视频轮询地址重复 /v1 修复（已实施，待真实上游验收）

- `BuildModelChannelURL` 遇到已带 `/v1/` 前缀的路径时不再补 `/v1`，Base URL 末尾的 `/v1` 会先去掉。Seedance（newapi 协议）的创建、状态轮询和内容下载不再请求 `/v1/v1/videos/...`。
- 服务单测覆盖 Base URL 无 `/v1`、有 `/v1`、带大写和尾部斜杠三种写法；未执行构建与测试。
- [ ] 用真实 Seedance 渠道提交视频，确认轮询和成品下载不再报 Invalid URL。

## Seedance 统一 Ark 协议（已实施，待真实上游验收）

- Seedance 所有渠道协议（`openai`、`newapi`、`doubao` 等）统一走火山 Ark 协议：创建走 `/doubao/api/v3/contents/generations/tasks`，轮询走 `/doubao/api/v3/contents/generations/tasks/{id}`（视频地址取 `content.video_url`，`expired` 视为失败），下载仍走 `/v1/videos`。
- 请求体一律按 Ark 格式发送：`content`（首项为 `text` 提示词，素材项带 `role`，支持首尾帧与参考图／视频／音频）、`duration`、`ratio`、`resolution`、`generate_audio`；有尾帧时加 `return_last_frame`，有参考素材时加 `omni_reference_task_type: "reference"`；不再区分渠道协议。
- 未执行构建与测试；格式是否被网关实际接受尚未实测。
- [ ] 用任意渠道协议提交 Seedance 视频任务（含参考图、参考视频、尾帧），确认不再报 `role must be specified`。
- [ ] 渠道 `model_not_found` 仍需在网关后台确认 `doubao-seedance-2-5-260628` 属于 `default` 分组且渠道已启用。

## 视频专用渠道协议与凭据密钥移除（已实施，待验收）

- 新增渠道协议 `openai-wan`、`openai-seedance`、`openai-seedance-tun`，后台渠道协议下拉和前端类型均已加入；三者同时加入视频能力限制白名单（含 BYOK 路径）和画布 Agent BYOK 协议白名单。
- 路由：`openai-seedance-tun` 与遗留 `newapi` 经 `MediaResolveAIProxyPath` 走 `/v1/videos`；`openai-seedance` 及其他 Seedance 渠道走 `/doubao/api/v3/contents/generations/tasks`；`openai-wan` 沿用默认透传路径。
- 删除无调用方的 `USER_CREDENTIAL_ENCRYPTION_KEY` 启动校验、`CredentialKey` 字段和 `service/credential_crypto.go`，同步清理两份 compose、`.env.example` 与三份部署文档。
- 后台渠道表单切换协议时不再改动任何字段，接口地址、模型列表和模型别名都保留，由管理员手动修改。
- 未执行构建与测试。
- [ ] 编辑已有渠道并切换协议，确认接口地址、模型列表和别名保持不变。
- [ ] 后台新建 `openai-seedance-tun` 与 `openai-seedance` 渠道，分别提交 Seedance 视频，确认上游路径与请求格式正确。
- [ ] 新建 `openai-wan` 渠道提交 Wan3.0 视频，确认能力限制校验生效。
- [ ] 不设置 `USER_CREDENTIAL_ENCRYPTION_KEY` 启动 API 与 Docker Compose，确认能正常启动。

## 筷子科技 Seed-Audio 渠道（已实施，待真实上游验收）

- 新增渠道协议 `kuaizi`，默认地址 `https://aiopenapi.kuaizi.cn`，后台限制只配置 `seed-audio-1.0`。服务端用 `ApiKey` 请求头调用 `/ai-open-platform-api/v1/seed_audio/task/create`，再每 3 秒轮询 `/status`；普通音频代理、画布音频任务和画布 Agent 共用同一适配。
- 站内 Seed 原生请求转换为 `text`、`references[].audio_url`、`options`：`@音频N` 改写为“参考录音N”，“声音与演绎说明”不发送，语速／音量百分比换算为 0.5–2.0 倍，PCM 先取 WAV 再派生下载文件。
- 参考音频：站内素材签发上游 ticket 地址（`/media/files/{id}/content`），data URL 先转存再签发；外部地址仅允许 https。要求 `PUBLIC_BASE_URL` 能从公网访问，ticket 有效期沿用 `MediaUpstreamTTLSeconds`。
- 成品下载后沿用 Seed-Audio 的解码、时长探测和转存。站内仍按点／次计费，供应商按时长的费用未另记。
- 错误处理：明确的业务拒绝（含余额不足 `40001`）可退款；创建后结果未知、5xx、连续 10 次状态查询失败均不退款，并提示勿重复提交。
- 已知限制：该渠道必须提供 1–10 条参考音频，不支持固定音色、图片参考、字幕和自由生成；前端设置面板尚未按渠道隐藏这些选项，选择后会在服务端被拒绝。
- 服务单测覆盖请求转换、不支持输入的拒绝和错误信息脱敏；未执行构建与测试。
- [ ] 用真实筷子账号验证创建、轮询、公网参考地址下载、失败原因、余额不足和并发限制提示；核对语速／音量换算与 PCM 下载文件。

## 王牌渠道请求修复与超时收尾（已实施，待真实上游验收）

- 渠道 BaseURL 带 `/api` 后缀时，拼接 URL 自动去掉重复的 `/api`。
- 创建体转为文档要求的扁平 `inputs`：prompt、duration、aspect_ratio、resolution、image_url、image_url_N、video_url、audio_url；上游模型必须是 `wp_` 开头，否则本地拒绝。
- base64 参考图先转存为站内地址再发给上游，不再内联请求体。
- 视频请求失败时，脱敏后的传输错误写入 AI 调用日志 metadata 的 `transportError`；无返回体的传输类错误同时写入返回详情；403 等有返回体的错误沿用“失败原因 + 原始返回”。
- 请求已发出但超时或无响应、且无上游任务 ID：任务标记为失败，ProviderStatus 保持 `submission_unknown`，不退款、不解冻；403 等明确拒绝仍退款并转失败。
- 未验证：真实上游的字段名与鉴权、转存后的素材地址上游是否可访问；未补单元测试。

## 画布视频轮询 404 恢复与重新获取（已实施，待浏览器验收）

- 旧画布（graph0）视频节点轮询遇 404 时，每个节点自动调用一次 `recover-canvas-task`；恢复成功则继续查询原任务，恢复被拒绝（4xx，节点无上游任务 ID）则节点转为失败，可重新生成。
- 连续查询失败（5xx、网络错误）暂停后，节点转为错误态并显示“重新获取”按钮，只查询原任务，不重新提交生成。
- 未覆盖：`submission_unknown` 超时收尾（涉及账单退款，需先核对账单规则）；graph1 画布不受影响。

## 王牌 AI 渠道接入（已实施，待真实上游验收）

- 新增渠道协议 `wangpai`：`/videos` 映射到 `/api/v1/generations`，查询映射到 `/api/v1/generations/{id}`，创建体转换为 `modelId` + `inputs`（`seconds` 转 `duration`），请求带 `Idempotency-Key`（当前取本次请求 ID）。
- 状态只按 `generation.status` 判断：`done` 且有 `resultUrl` 才算完成，`processing`、99% 且无 `resultUrl` 继续轮询，`failed` 读取 `errorMessage`。
- 对账：渠道启用上游统计后调用 `/api/v1/usage`，按渠道和日期覆盖保存到 `wangpai_usage_days`；飞行币与平台算力点分开，差异不自动判错。
- 未验证：鉴权方式沿用 Bearer，真实 `/api/v1/models` schema、各模型参数名、真实创建、轮询、转存和对账均待真实上游验收。

## 素材时长缓存与视频参考校验调整（未部署）

- 普通上传和预签名完成登记在同一事务入独立时长队列，上传不等待 FFprobe；后台 2 worker 写入 `durationMs` 和 `durationSource`。前台缺少时长时共享租约补取，已有值直接复用，终态失败不会无限等待；取消释放租约且不消耗次数。
- 新生成音视频登记前优先记录请求 `seconds`／`duration`；未指定、冲突、智能时长或无效值再用成品时长。旧托管素材优先关联同所属用户、同输出对象的已完成生成任务，没有有效值才探测并保存。时长缓存允许与实际文件存在误差，不修改计费依据。
- 视频参考素材撤去格式、尺寸、像素、比例、FPS、透明度预检；保留 ACL、SSRF 受限下载、大小、数量、组合及单段／累计时长限制，输出参数限制仍生效。托管缓存命中不下载；外部／内联音视频仍需探测，自包含封装限制只用于探测安全。Seed-Audio 原参考与成品验收不放宽。
- 创建 HTTP 拒绝和异步失败的常见素材格式／编码、尺寸、比例、FPS、时长原因显示中文，保留可读中文并隐藏地址／凭证；结果或账单未确认仍提示勿重复生成。
- 时长超限的供应商报错（例如 `duration should be at most 15s, got 25.731s`）改为显示具体上限和实际时长：“参考素材时长超出上限（最长 15 秒，当前 25.731 秒），请裁剪后重新上传”；报错里没有数值时仍显示原通用提示。提示在读取任务时按保存的 `error_detail` 重新生成，按代码路径历史失败任务也会显示新文案；前端 `formatVideoTaskError` 未改，对后端已翻译的中文原样显示。
- 验证：在 HEAD 干净副本中应用本次三个文件的改动后，`TestVideoProviderReadableErrors` 与 `TestVideoProviderReadableHTTPRejection` 通过，新增用例覆盖带地址的真实报错形状。当前工作区因他人未完成的 `resolveWangpaiVideoCapability` 缺失无法编译，未在工作区内跑通；未部署，线上仍是旧文案。
- [ ] 部署后用超过上限的参考音频或视频提交，确认前端失败提示显示具体上限与实际时长，并核对一条历史失败任务的提示。
- 本机临时 UTF-8 PostgreSQL、无 TCP 监听，实查最终 DSN 为 `canvas_relational_test/public`，仓储用例逐次独立 schema；服务集成子进程在最终 DSN 实查独立 schema 后才初始化 AutoMigrate。对象存储使用本机 HTTP 夹具，FFmpeg／FFprobe 实际执行。测试包括后台独立落库、两次缓存复用无下载、旧任务请求值优先、已知生成时长免排队、真实参考入口缓存／匿名拒绝、独立工作索引及租约接管保护。
- [ ] 浏览器和授权隔离渠道验证上传后异步元数据、格式／FPS 供应商拒绝的提示及生成素材再次引用；预签名上传与真实对象存储的完整往返尚未验收。未使用业务数据库、既有桶或收费供应商，未部署／提交／推送。

## 视频文件过期标记与启动回填移除（未部署）

- 服务启动不再自动扫描并补回历史视频，删除 `service/video_backfill.go` 及仅供它使用的 `ListVideoTasksMissingStorage`。历史日志和画布节点里的失效任务引用不再在启动时重试，也不再打印 `recover video failed`。
- 新增 `video_tasks.media_expired_at`：原视频地址下载返回 404 或 410，且任务没有本地副本时写入。任务保持 `completed`，`provider_status` 与账单不变；403 和网络错误仍按临时故障处理，不写入。
- 后台轮询不再取已标记过期的任务；`/api/v1/videos/recover` 对已过期任务返回“视频文件已过期，无法补回”。
- [ ] 隔离数据库验证 AutoMigrate 新增列、404／410 写入、保存任务时不丢标记，以及重启后轮询不再下载。
- [ ] 浏览器验证视频页和画布遇到已过期视频时的提示。未执行构建、测试、真实上游和部署。

## 视频能力限制一期（未部署）

- 已新增 Wan 3.0、Seedance 2.0／fast／mini／2.5 的后端视频能力模板，后台继续使用 JSON 编辑。平台显式启用、BYOK 上游识别、只收紧的部分覆写、所有启用渠道身份一致性与价格独立规则见[接口约定](../backend/api-response.md#视频能力限制一期已实施待验收)。二期结构化表单及前端消费没有实施。
- 平台队列、关系视频、Agent 接入结构预检与固定规则，包含 multipart、输出别名冲突、弱参数绕过、首尾帧判定及平台别名处理。参考素材现行校验已调整为本页“素材时长缓存与视频参考校验调整”，不再做格式／尺寸／FPS 预检；Seedance 兼容契约仍关闭参考音频。
- 最终定向 Go 回归退出 0：service 84 个通过事件、0 失败／跳过；repository 2 通过、21 跳过；handler 2 通过、0 失败／跳过（计数含子用例）。model 没有匹配测试，不宣称模型测试覆盖。日志 `/tmp/canvas-video-capability-final.jsonl`，使用 `CGO_ENABLED=0 GOMAXPROCS=2 go test -p 1 -gcflags=all=-dwarf=false` 运行已记录的筛选，不是全包测试。
- 上述计数是时长缓存调整前的阶段证据；当前 18 个能力用例改为参考图片尺寸／透明度放行、超大小仍在计费前拒绝，并保留真实媒体单段／累计时长、首尾帧组合、输出边界与取消覆盖。当前验证以本页时长缓存记录为准。
- 每进程 2 个下载／探测并发、2 分钟上下文、FFprobe 30 秒／1 MiB 输出；不再完整解码参考图片，没有总下载／内存硬预算或独立探测沙箱。缓存时长不保证实际播放长度，音视频探测也不保证完整解码。
- 外部素材仍出站原 URL，预检与供应商读取不保证同一字节；规则快照不是素材冻结。graph0 Agent 只持久规则，已准备请求仍在内存，不承诺重启恢复 POST。安全审查与文档子任务因 `model_usage_exhausted` 无产出，主会话接手自审与文档，不称独立审查通过。
- [ ] 独立数据库验证模型／渠道保存、AutoMigrate、不可变规则、重复受理和重启续查；使用最终 DSN 实查隔离数据库／schema，不连接业务库。
- [ ] 授权的隔离渠道验证各模板、别名、多模态组合和 fast／mini 分辨率，确认网关真正支持字段、data URL 与响应；不得自动调用收费供应商。
- [ ] 隔离账号／桶验证本站素材 ACL 与真实读取，浏览器验证后台 JSON 保存、失败提示及现有视频调用链。未执行全面构建、浏览器、真实供应商／对象存储、部署、提交或推送，不改变既有计费策略。

## Seed-Audio 本地失败日志详情修复（未部署）

- 修复媒体请求准备失败后 `nil` 覆盖请求体导致日志 `body` 为空；未发送时保留原始脱敏请求，已发送时记录实际适配后的请求，并标记 `requestStage`。
- 后台返回详情区分本地处理失败、上游返回与发送后结果未知；本地错误不再被误认为供应商响应。参考音频错误指出参考序号，诊断记录字节数、声明 MIME 与检测 MIME，不放宽格式校验或保存媒体内容。
- Go 定向回归通过，包含先复现再修复空请求体、无效 JSON、媒体脱敏、MIME 参数不泄露、本机 HTTP 上游拒绝与既有错误映射；前端详情函数 4/4 测试通过。
- [ ] 同批更新 API 和前端后，在后台验证失败请求详情、返回详情及调用诊断；真实参考音频、供应商、浏览器和部署未验收。未修复或导入历史日志，原音频未取得，不能据此确认其实际格式。

## 渠道模型名称映射（未部署）

- 渠道内 modelAliases 将上游名称映射为独立平台名；模型管理、公开候选、价格、VIP 授权及历史账单使用平台名，上游协议与请求使用原名。不同渠道可暴露同一平台名并按权重路由。
- 补齐 Agent 文本协议转换及 Gemini URL 的上游名，账单保留平台名；视频派发响应、Agent 轮询／下载使用上游身份，修复重复解析导致链式别名误选的问题。任务及关系视频尝试保存原渠道和上游模型快照，不冻结渠道连接配置。
- 别名定向 Go 测试通过（model/service），覆盖配置校验、平台路由、JSON／multipart 和 Agent OpenAI／Responses／Gemini 实际本机 HTTP 请求及日志身份；Wan Node 测试 3/3 通过。四包全量测试中 model、handler、repository 通过，service 的既有 TestBillingVideoActualDurationAndTokenPresence 与当前按请求时长回退计费规则冲突而失败，本次不修改无关计费策略或断言。未设置独立数据库 DSN，包级通过不等于数据库用例已执行。
- [ ] 隔离账号浏览器验证 A/B 同名模型、B 别名定价／VIP／显示、原名称不再路由到 B；验证新建视频后修改映射，原任务查询／内容下载仍使用原模型与原渠道。真实供应商、数据库快照持久化与重启、浏览器及部署未验收，不自动使用收费账号。


## VIP 到期字段列名修复（未部署）

- `User.VIPExpiresAt` 显式映射到 `vip_expires_at`，修复 GORM 默认映射为 `v_ip_expires_at`、但 VIP 更新 SQL 使用 `vip_expires_at` 的不一致；管理员嵌套用户模型共用该映射。
- 新增 schema 回归先失败后通过；model、repository 测试通过（未配置账本测试 DSN，数据库用例会跳过）。独立 UTF-8 PostgreSQL、无 TCP 监听的临时库验证已有旧列表的 AutoMigrate 补列、VIP 更新／读取及重复迁移通过，实例已停止。service 全包仍因现有视频计费旧断言失败；VIP 名称筛选没有测试用例，不作为 VIP 行为验证。
- [ ] 更新 API 后核对实际数据库列及 VIP 保存／续期／清除。若旧 `v_ip_expires_at` 已有有效值，先核对备份与数据，再安排保留；本次未自动迁移旧值、部署或操作线上数据库。

## 算力点流水语义修正（未部署）

- 前后台将 `ai_refund` 从“失败返还”改为“失败解除冻结”。新增单条 `ai_settle` 成功结算流水：`amount` 是正数最终花费，`frozenChange` 是释放的预冻结额度；预冻结和失败解冻仍单独留流水。
- 视频按秒计价在供应商没有返回时长时使用已冻结报价的请求时长；按 Token 计价仍要求供应商报告配置的 Token 字段。音频有效成功响应按音频固定单价结算。
- `go test ./repository` 通过；真实 PostgreSQL 账本测试因未设置 `BILLING_TEST_DATABASE_DSN` 而跳过。`go test ./service` 与计价定向测试被现有 `service/auth.go` 两处 `SetUserVIPExpiry` 调用缺少新增参数的编译错误阻断；该 VIP 工作区变更未在本次修改。
- [ ] 部署后核对预冻结、成功结算、失败解冻三种实际流水，检查 `amount`、`frozenChange`、`balance` 与 `frozenBalance`。

## VIP 权限与 Seedance 模型限制（未部署）

- 以下为代码实施和隔离回归结果；未部署，不代表管理员浏览器流程或真实上游通过。

- model、repository、handler 的 Go 测试通过；service 全包测试被工作区既有视频计费行为测试失败阻断（`TestBillingVideoActualDurationAndTokenPresence`，断言同步输出必须缺少实际时长）。尚未执行全量测试。Next.js 生产构建通过，但该构建配置跳过 TypeScript 类型检查。

- 用户以 `vipExpiresAt` 保存 VIP 到期时间，不运行定时过期任务；管理员编辑用户可增加 1–3650 天或清除 VIP，到期后服务端立即按时间比较失去权限。
- AI 模型管理支持“仅 VIP 用户可用”；模型目录隐藏不可用项，服务端模型校验拒绝普通用户直接提交 VIP 模型 ID，管理员仍可使用。
- Seedance 的 `/v1/videos` 是否可与项目 `/videos` 任务代理兼容取决于 new-api 路由与状态／内容响应；OpenAPI 中 Ark `content` 可表达的多模态范围不等同统一协议单一 `input_reference`。不能只依靠文档推断端到端可用。
- [ ] 使用隔离账号验证 VIP 未到期／过期、续期／撤销、普通用户不能直接调用 VIP 模型、管理员可调用、模型目录过滤及切换账号后的客户端显示。
- Seedance 路径映射（创建与轮询统一到 `/doubao/api/v3/contents/generations/tasks`，内容下载仍走 `/v1/videos`）已有 handler 回归覆盖。
- [ ] 使用隔离 new-api 渠道核验创建与轮询响应字段、状态终态及视频内容保存；OpenAPI 文档不能取代对部署版 new-api 插件行为的实测。不得用真实收费账号做未经授权的生成测试。

## Wan 3.0 视频清晰度限制（未打包、未部署）

- Wan 3.0 与 Wan 3.0 Prime 只显示 480p、720p、1080p；旧配置中的 2K/4K 在界面和请求归一化时回落到 720p。视频工作台、通用视频设置面板及请求体共用此限制。
- Wan 3.0 定向 Node 回归 3/3 通过，覆盖模型识别、选项集合、旧配置归一化及两个界面选项来源。未运行生产构建或浏览器验收。
- [ ] 浏览器验证视频创作台和画布配置面板仅显示三档分辨率，并检查发出的 Wan 请求参数。

## 用户冻结点批量清理（未打包、未部署）

- 用户管理仅在 `frozenCredits > 0` 时显示批量清理；弹窗对空账单列表安全渲染。短信验证后，服务端事务锁定用户与全部未终态冻结账单，逐笔写入手动解除流水并将全部冻结余额清零；无关联账单的历史冻结也写入独立解除流水，不再受账单年龄、视频状态或单笔资格限制。
- 管理员解冻短信允许已绑定的管理员手机号发送专用验证码，仍沿用发送频率、每日次数、过期时间和验证码消费校验。
- 已用一次性本机 PostgreSQL、独立临时数据目录与每用例专属 schema 验证多笔冻结、无关联历史冻结、总余额不变、逐笔审计流水、重复清理幂等、其他用户隔离及清理后迟到结算不再扣费。管理员短信仓储边界测试验证只接受管理员本人已验证绑定号码，Go repository/service/handler 定向筛选通过。
- [ ] 使用隔离账号完成浏览器按钮显隐、弹窗、发送真实测试短信及错误提示验收；未执行前端生产构建、浏览器、外部短信供应商、业务数据库或部署验收。全量 `npx tsc --noEmit --pretty false` 被当前 `node_modules/undici-types/formdata.d.ts` 语法解析错误阻断，不能据此确认全仓类型检查。
## 当前配套更新包已交付（前端与 API 镜像构建通过，未执行升级）

- 最新交付：`.deploy-artifacts/manual-update/` 和 `.deploy-artifacts/manual-update.tar.gz` 均已替换为批次 `8793d9fe36a5606b7c6c`，包含同批 API 源码、前端静态包、更新入口、完整说明和验证证据。组装前当前 1085 个业务／构建输入与成功快照一致，无新增、缺失或变化。完整总包 82068750 字节，SHA-256 `f8b948ce9b1fbdb8542bfb47eb3ad9ce42606d759f0adfb3a78ae2d326712eea`；目录所有摘要、总包摘要、安全归档成员及逐文件内容通过，本地更新入口 syntax-check 通过。
- 旧目录与旧总包／摘要已完整备份在 `.deploy-artifacts/manual-build-current-675gy29t/previous-delivery-2ljob197/`。本轮只本地组装，未连接服务器或执行升级；此前独立镜像仍保留服务器，不包含 docker save 导出文件。update.yml 未改，实际执行更新时仍用本包源码构建 API 镜像。下方未组装、旧包未替换等为此前阶段记录，以本段交付结果为准。
- 后续按用户明确授权完成目标机独立 API Docker 构建：批次 `8793d9fe36a5606b7c6c`，镜像 `infinite-canvas-api:build-check-8793d9fe36a5606b7c6c`，ID `sha256:a6febd7065e934948f01d048a5601cb7f502a1cb0c72836525472fd697fdfc10`，linux/amd64，237725055 字节。源码与成功前端使用同一冻结快照，且当前 API 内容核对一致；API／前端归档安全路径及逐文件一致性通过，远端源码 SHA-256 一致。Ansible ok=20 changed=5 unreachable=0 failed=0，Compose／app.env 摘要及 current 指向前后不变。未启动应用、执行更新或业务验收。
- 本轮源码归档、前端归档及 manifest 在 `.deploy-artifacts/manual-build-current-675gy29t/package/`；镜像结果和日志在该构建目录。镜像仅保留服务器，未导出为文件；完整 UPDATE／verification／摘要总包尚未组装，旧 `.deploy-artifacts/manual-update*` 未替换。下方未构建／未连接等内容为此前阶段记录，不代表本次镜像构建状态。
- 最新单次复测通过：同一快照 1085 个输入摘要在构建前后均一致，Node 22.23.3、Next.js 16.2.9 使用正常 webpack 参数、无临时 V8 设置，163.5 秒后退出 0。导出 26 个静态页面、705 个文件、91935847 字节，用户端／管理后台入口与静态资源目录核对通过。日志 `.deploy-artifacts/manual-build-current-675gy29t/retest-k_l3wgih/web-build.log`。项目配置仍跳过 TypeScript 类型检查；未做浏览器或业务验收。此前原生崩溃原因未确认，不表示环境故障已修复。本轮仅复测，未生成或替换更新包；下方失败记录为此前阶段证据。
- 按用户要求单次复测：1085 个冻结输入摘要一致，Node 22.23.3 使用正常 webpack 参数、无临时 V8 设置，59.72 秒后仍为 build worker SIGSEGV、退出 1。日志 `.deploy-artifacts/manual-build-current-675gy29t/retest-dkdxdx2t/web-build.log`；本轮未生成或替换更新包，原阻塞仍存在。
- 本轮冻结基于 `e61df66` 的当前工作区至 `.deploy-artifacts/manual-build-current-675gy29t/source`，包含未提交业务修改；API 构建上下文已准备，但前端生产静态导出未完成，不能交付新的配套更新包。
- Node 22.23.3 与 Node 24.14.1 的 Next.js 16.2.9 webpack 构建均出现 SIGSEGV；core 位于 V8 内部，根因未确认。SWC、Tailwind Oxide、Lightning CSS 三个原生包与官方同版本归档逐字节一致，未修改依赖。保守运行参数先被 NODE_OPTIONS 拒绝，动态 preload 设置后触发另一条 V8 并发标记断言，已停止重试；不能把该断言认定为原始崩溃根因。
- 构建日志、快照与原生依赖比对保留在上述目录。未改业务源码或项目配置，未运行包发布脚本；旧更新目录和总包未替换，最终摘要校验通过。下面旧批次构建成功记录仅适用于旧快照，不代表本轮新增修改已打包。未连接服务器、构建本轮 API 镜像或执行部署。
- [x] 使用已通过构建的同批冻结源码与静态导出生成并校验配套更新包，备份后替换 manual-update 目录和总包。
- [ ] 部署前按 skill 落实维护、停写和一致备份，再验收登录、画布读写、管理后台、私有媒体及任务账单。原生崩溃环境问题继续排查，未完成完整类型检查或浏览器／真实业务验收；后续源码修改需重新冻结与构建，不混入旧静态包。

## 此前配套更新包与服务器镜像（旧批次已构建，未部署）

- 旧批次 `e3ae0a9ab81dcc76d08c`，来源为基于 `ea93897` 的冻结工作区快照，包含当时未提交业务修改；仅该快照内修改已打包，后续工作区修改不在此包内，功能限制和未验收项仍然有效。
- 本地前端生产构建成功，导出 26 个静态页面；按项目配置跳过 TypeScript 类型检查。API 源码与静态包逐文件匹配同批快照／导出，安全归档路径及 SHA-256 校验通过。
- 源码上传 `43.255.159.8` 后在独立 build-checks 目录构建成功，镜像 `infinite-canvas-api:build-check-e3ae0a9ab81dcc76d08c`，linux/amd64，ID `sha256:b0134813b6e4059d0e54a8e61e9f06da31dd3e3397d0fd69912f26676b54f34d`。Ansible 无失败和不可达；未启动应用容器、未修改 Compose/current、未部署或触及业务数据库／对象存储。
- 本地总包 `.deploy-artifacts/manual-update.tar.gz`，82024881 字节，SHA-256 `2bedde3708b38bfa59f19749eb2d453a3ff2b348db374c4f1d93c37ddb8ab612`。包内含源码、静态文件、更新入口及构建证据，不含 Docker 镜像导出文件；服务器镜像为隔离构建标签，update.yml 仍按原流程构建正式更新标签。
- 上一批包保留于 `.deploy-artifacts/manual-build-ea93897-workspace-zq2im6h1/previous-manual-update*`；日志和镜像结果也在该构建目录。打包后文档记录不在冻结源码包内。
- [ ] 实际升级前落实 skill 的维护隔离、停写、一致备份及凭据保留条件；关系画布切换仍未完成，不以构建成功认定可上线。
- [ ] 获准升级后验证登录、画布读写、管理后台、私有媒体真实解码／播放、任务与账单；本次没有浏览器或业务端到端验收。

## 本机 ListToolBar 依赖目录恢复（仅本地环境）

- 已复现 `@ant-design/pro-components@3.1.12-0` 的 `es/table/components/ToolBar/index.js` 无法解析 `../ListToolBar`；对应目录及包内其他部分文件返回 XFS `EUCLEAN`（Structure needs cleaning），不是业务代码导入路径或大小写错误。同版本官方归档包含完整目录，SHA-512 与两份锁文件一致。
- 已从校验后的官方归档完整恢复该包，未修改源码、Next 配置、依赖版本或锁文件，未执行安装生命周期脚本。原目录保留为原路径加 `.euclean-backup-6370dda8f8`，未删除；恢复前可读文件与官方归档均一致。
- 已执行：恢复后 1502 个包文件全部可读且逐字节匹配归档；新 Node 进程从原 ToolBar 位置解析 `../ListToolBar`，es/lib 两套目录均通过。这只证明本机文件完整性与定向模块解析，不代表生产构建或页面验收。直接 Node 导入包根入口曾报 `exports is not defined in ES module scope`，属于另一条入口／模块格式路径，不能当作 Next 构建结果。
- [ ] 重启当前前端开发进程后核对原报错页面；本轮未启动／重启业务应用，未执行完整构建、类型检查或浏览器验收。底层 XFS 健康问题未修复，后续环境排查见 [TODO](todo.md)。

## 关系视频独立审计与恢复查询、Agent 接入（未打包、未部署）

- 关系视频前端：`canvas-client-page.tsx` 新增 `submitGraphVideo` 回调，等待编辑器写入后提交，通过 `graphVideoSubmissions.submit` 绑定会话与节点边界；重试查询 `getCanvasGraphVideo` 获取原始尝试后刷新，不调用旧 API；分镜组原子保存节点与连线后逐镜提交。`video.ts` 新增 `createCanvasGraphVideoTask`，将 FormData 转为 JSON，Blob 以 `base64` dataURL 编码，数组后缀键收集为数组，`multi_prompt`/`element_list` 解析为 JSON 结构，拒绝超过 50 MiB 的附件。`canvas-graph-audio.ts` 扩展 kind 联合体至 `audio|image|video`，新增 `startCanvasGraphVideo`/`getCanvasGraphVideo`；所有媒体提交严格只 POST 一次，未知状态只 GET 原 ID，不重提。
- 重启恢复查询：`StartCanvasGraphVideoRecovery` 启动即扫描，此后按 30 秒 ticker 调度，最多 16 个并发 worker；逐批等待完成再翻页，单个 worker 上限 15 分钟，因此不保证所有任务每 30 秒被扫描。PostgreSQL advisory 锁跨连接互斥，原渠道、原供应商 ID 只用于 GET，不重放已派发 POST；缺少单独的 `ProviderTaskID` 时从已保存响应提取上游 ID，Agnes 优先 video ID。不同上游 ID 拒绝结算；无账单对象不能放行完成。此前将 nil billing 描述为 panic 不准确，相关方法是 nil-safe，实际修复的是静默放行无账单完成结果。
- 派发安全边界：`StartedAt` 只是准备标记，不等于已派发；仅 `queued` 且没有派发、账单或供应商事实时允许首次执行。`processing` 即使只有起始标记也保留 `VIDEO_RESULT_UNCONFIRMED`，不重新 POST、不伪造失败。已知供应商 ID 可继续查询；没有 ID 且响应中也无法提取时只能保留待确认。尚无按 request/generation ID 查询供应商任务／账单的 reconciliation API，不能称为未知接受结果与账单自动对账完成。
- 视频重试门禁：在既有项目锁和创建事务内，按账号／项目／节点检查全部视频尝试，不只依赖 `current_attempt_id`。存在非 failed/cancelled 视频尝试时拒绝新 ID，包括 queued、processing、未确认、仅有取消意图及 completed；已完成视频保留原结果，新创作使用新节点。内容恢复清空指针也不能绕过；音频／图片既有 queued 替换语义不变。新增数据库测试先复现 8 路并发全部受理，修复后只受理 1 个；8 个状态／指针子用例和并发用例通过，拒绝不改变 graph/revision。
- Agent 接入：graph1 非本地项目的媒体生成先提交语义节点，再由 `submitAgentCanvasGraphMedia` 转换 multipart→JSON 并调用关系 image/audio/video 入口；查询刷新 graph 后校验 attempt 的 node/kind 并返回 output。`autoSubmitMedia=false` 只创建待确认节点。内部 `server:` 引用先校验 ACL；需要 inline/multipart 的构造路径再从服务端读取真实字节，按模型协议发送给上游，不是“文件字节不外传”。关系 Agent 不支持 BYOK。请求构造测试覆盖 Gemini inline、视频 multipart、普通 URL 读取及生产客户端拒绝回环地址；用例替换读取器／客户端，不代表真实对象存储或 ACL 集成已验收。
- 范围：仅 `graphVersion=1` 已接上述关系链路，普通新建仍为 graph0；分镜逐镜提交已接通，但关系分支没有创建 compose/final output，不能声称完整序列合成完成。既有关系基础提交已推送，本轮新增恢复／视频／Agent 修改尚未提交或推送。
- 已执行阶段证据：前端十文件 Node 回归 70/70 通过；恢复提取 ID、缺账单保持未确认、准备标记与 queued/processing 分流，以及 Agent 构造层定向 Go 测试通过。未设置 `BILLING_TEST_DATABASE_DSN` 的普通四包回归会跳过数据库用例，不能将包级 `ok` 视为数据库验证；本轮隔离数据库回归结果另行记录。测试专用 PostgreSQL 实查 `canvas_relational_test|public`、空 `listen_addresses`、专属数据目录 `/tmp/canvas-graph-recovery-pg-u1m9FM/data`，仅逐用例 `billing_test_*` schema。Go 使用 `CGO_ENABLED=0 GOMAXPROCS=2 -p 1 -gcflags=all=-dwarf=false`。
- 最终回归：显式设置上述专用 socket DSN，四包筛选 `TestCanvasGraph|TestAgentGraph|TestAgentMedia|TestCanvasMetadata|TestAnonymousBusinessRoutesRejectBeforeHandler|TestVideoTask|TestVideoDispatch`，repository/service/handler/router 均通过，分别记录 64/69/4/199 个通过事件（含子用例），失败和跳过均为 0。日志 `/tmp/canvas-audit-final-go.jsonl`；前端十文件串行 Node 最终 70/70 通过、0 跳过，日志 `/tmp/canvas-audit-final-node.log`。`gofmt` 和 `git diff --check` 通过。恢复不同 provider ID 的测试使用非 nil billing，避免仅因缺账单 guard 通过；独立 TDD 子任务因 model_usage_exhausted 无产出，由主会话补齐数据库 RED/GREEN 与静态边界自审，不称为独立审查通过。
- 边界：完整 TypeScript 检查此前受 undici-types 等诊断阻断，全仓类型正确性未确认。供应商内容 JSON／跳转适配、真实账单、完整旧收费入口隔离、浏览器认证 HTTP＋DB 及 Agent 视频创建 attempt→output 端到端仍未验收。未真实 kill/restart 业务进程、访问业务数据库／对象存储／收费供应商、生产构建、打包或部署。账单、对象上传和输出落库不是跨系统事务，仍可能留下待核对账单或对象。
- [ ] 在获准的隔离环境验收关系视频提交、刷新／重开与重试只查原任务、真正进程重启续查、超时原结果与账单核对，以及 Agent generate_video→节点→attempt→真实 output；未取得供应商事实前不得重新生成。
- [ ] 用独立账号／桶核对内部素材 ACL 与模型协议，确认内部文件路径不被当作外部 URL，授权参考素材可按请求发送给供应商；不使用既有业务桶做故障注入。

## 视频查询去除模型参数（未打包、未部署）

- 视频状态、受保护内容下载及补回不再由浏览器传 `model`；创建请求仍保留模型，状态响应保留模型元数据。查询优先本站任务 ID，服务端也允许按当前用户的供应商 ID 找到原任务。未知／越权任务返回 404，不进入要求模型的通用 GET 代理，不使用当前模型误选渠道。
- 视频前端删除供应商直连 URL、认证、响应适配和本地日志分支；本地渠道模式同样只调用本站 API。补回忽略客户端模型，只按所属任务取原模型与原渠道，无所属任务时不再按客户端指定模型查询供应商。
- 已执行：三文件串行 Node 回归 20/20 通过，覆盖无模型／本地渠道查询、Grok／Gemini 内容请求和已有退避／算力点逻辑；service／handler 定向 Go 测试通过，覆盖补回忽略客户端模型与已有视频解析。不访问业务数据库、对象存储或收费供应商；未执行生产构建、完整类型检查或浏览器验收。独立安全审查因模型额度耗尽无产出，主会话进行静态边界自审。
- [ ] 同批更新前后端后，浏览器验证状态／内容 URL 不带 model、本地渠道模式不请求供应商、原渠道下载及补回可用；未知／跨账号任务为 404，不再提示必须指定模型。

## 平台视频持久化受理与有界查询（未打包、未部署）

- 平台 `/videos` 先事务保存本地任务、可执行请求与当前用户输入文件引用，再返回本地 ID 和 `queued`；相同客户端 ID 读取原任务，不覆盖执行快照。数据库原子认领后单次派发，后台定时扫描支持重启后接续未派发队列与已知供应商 ID 的查询。供应商排队记为 `submitted`，与本地未派发的 `queued` 区分。
- 本地状态 GET 不再触发供应商提交、结算或文件保存，不需要 `model`；未知／无权本地任务统一 404。已有任务内容和补回使用任务原模型、原渠道及供应商 ID，不按当前选择重新加权。模型、渠道、请求、输入引用与派发标记不可被进度覆盖，已知供应商 ID 不能替换；任务被删除后迟到轮询不新建记录。
- 派发超过 20 分钟只标记 `submission_unknown`，缺失供应商 ID 不视为未发送。未知状态不退款、不自动重发，以 `status_message` 提示核对。前端网络／408／429／5xx 连续最多 6 次退避、间隔上限 60 秒，404／401／403 等立即暂停；未知状态每 30 秒查询、5 分钟后暂停并保留任务。画布重试仅查询仍运行的原视频任务，迟到响应校验编辑器与账号会话；视频工作台刷新可重新查询。
- 输入 `video_task` 引用参与引用重建，保护素材不被清理；目前单独引用在空间统计归 `other`。持久运行／未知任务不能删除，终态显式删除释放输入引用，新持久任务不参与十分钟自动清理。后续有界保留与未知结果对账仍在 TODO。
- 已执行：六文件串行 Node 回归 25/25 通过，覆盖本地 ID 优先、原模型、无 model 本地查询、确定错误停止、临时错误退避／恢复、未知状态限时等待、算力点事件和已有重试／停止逻辑。独立临时 PostgreSQL 经 pgx 实查 `canvas_relational_test|public` 且 `listen_addresses=''`，逐用例隔离 schema 下四包定向回归通过：service、repository、router 有用例，handler 当前筛选无用例。包含十路并发单次认领、重复快照保护、跨账号拒绝、输入引用事务及既有画布模式保护；Go 1.27.2 使用 `CGO_ENABLED=0 GOMAXPROCS=2 -p 1 -gcflags=all=-dwarf=false` 绕过本机 DWARF 编译器崩溃。日志 `/tmp/canvas-video-final-go.log`、`/tmp/canvas-video-final-node.log`。
- 边界：任务认领、账单预留／绑定与供应商调用不是一个跨系统事务，崩溃窗口可能留下待核对账单；稳定请求 ID 不等于供应商幂等协议，不承诺 exactly-once。关系画布视频前端及完整后台恢复、Agent 直接任务与浏览器直连未纳入本次队列。未运行生产构建、完整 TypeScript、浏览器、真实供应商收费或业务数据库／对象存储烟测。独立安全审查因模型额度耗尽无产出，主会话完成静态边界核对，不称为独立审查通过。
- [ ] 在隔离账号与供应商环境核对关闭浏览器／重启后的队列、未知提交、原渠道查询及真实冻结／结算，不重复提交收费任务。
- [ ] 浏览器核对 404／权限停止、临时错误退避、未知提示与手动查询、切账号／切项目迟到响应，以及文件保存失败后的原任务保留。

## 当前画布版本检查与存储按需分页（未打包、未部署）

- 旧全账号 `/canvas/projects/revisions` 改为 `/canvas/projects/:id/revision`，只返回当前项目的内容／元数据／工作区／运行版本，服务端验证归属及未删除；关系项目映射 content／view／runtime 版本。已有项目编辑器进入时检查一次、随后每 5 秒及当前项目通知时检查，版本变化才读取该项目正文；列表及普通页面不检查，离开编辑器清理监听和轮询，旧会话响应不回写，远端删除保留编辑草稿并停止检查。
- “我的画布”不再在账号加载后追加用量请求。侧栏 `/storage/usage` 只返回 `{usedBytes,objectCount}`，从已保存的对象字节数聚合，无账号累计计数字段。分类、项目页、分类／项目文件页及整组删除预估分别请求；仅当前云存储 Tab 挂载明细，项目展开才读取文件，折叠／切换用户设置 Tab 后卸载。默认每页 20，后端最大 500，SQL 分页后读取已存来源，不再扫描历史补写来源。
- 分类覆盖作品、关系任务输入／输出与其他引用；总量按对象去重、项目之间可共享。批量删除预估对整组选中项目去重，不累计各项目独占量；素材、其他项目、作品、跨账号或保留的关系任务历史引用均阻止预估释放。预估不是删除锁定承诺，实际释放仍以删除时引用校验为准。
- 已执行：四文件 Node harness 46/46 通过，覆盖 store 合并与草稿保护、编辑器初次检查／轮询／事件筛选／退出及账号切换、总量请求去重／迟到响应／清理后刷新，以及当前 Tab 和折叠行的组件查询边界。独立临时 PostgreSQL `canvas_relational_test|public`、逐用例独立 schema 下 `TestStorageUsage|TestCanvasProjectRevisions` 通过；router 匿名业务路由鉴权用例通过，service／handler 包在该筛选下没有测试用例。Go 1.27.2 链接器曾崩溃，更新到本机已安装的 1.27.3 后完成回归，首次冷编译超时，缓存完成后成功；未修改 go.mod。
- 完整 TypeScript 检查仍未通过，诊断涉及 agent-skills、image-operation、图片／视频工作台、配置 store 等，不能声称全仓类型正确。独立安全审查因 `model_usage_exhausted` 未产出，主会话完成鉴权／参数化查询／跨账号引用静态检查，不代表独立安全审查通过。未执行生产构建、浏览器网络／布局或真实对象存储删除烟测，未部署；既有关系切换限制继续保留。
- [ ] 浏览器核对普通页／列表无版本请求，进入已有编辑器一次并每 5 秒只携当前 ID，退出停止；双标签修改与删除时草稿不被覆盖。
- [ ] 浏览器核对侧栏只读轻量总量，云存储各 Tab／项目展开／翻页按需请求；切换设置 Tab、折叠项目和关闭面板后不再请求隐藏明细，切账号不显示前账号文件。
- [ ] 在隔离文件与账号下验证共享引用、关系历史保留、整组删除预估和实际释放，以及还原／预览／清理后的总量与页码状态。

## 关系画布增量基础（部分实施，未打包、未部署、未线上回填）

以下视频与 Agent“未切换／无恢复”等描述是此前阶段记录，最新 graph1 视频链路及限制以上方独立审计为准；音频／图片不因此自动具备视频的恢复能力。

- 关系视频服务端基础：新增 `POST /api/v1/canvas/projects/:id/graph/video`，请求为 `{nodeId,requestId,request}`，仅服务端视频模型及 video 节点。保存不可变请求／引用后单次认领派发，后台仅 GET 查询原供应商任务，先保存供应商事实再结算或退款；明确失败优先于附带地址，任务 ID 变更拒绝，省略 ID 沿用原任务。超时、账单失败及文件失败保留 `processing`／`VIDEO_RESULT_UNCONFIRMED`，不重提收费请求。前端视频未切换。
- 视频文件使用实际 MP4／WebM 封装、尺寸／时长／字节数，最多 50 MiB，探测限制协议与封装格式；无有效媒体不上传。下载不跟随跳转，渠道凭据仅发同源，其他文件地址使用受限客户端。内容接口返回 JSON 链接或跳转尚未适配。执行仍是 15 分钟进程内任务，无重启或超时后继续查询；账单、上传、最终输出不是跨系统事务，失败可留下待核对账单或对象。
- 最新视频验证：TDD 执行器、异常终态／标识、派发前取消／重复认领、查询临时失败、退款失败、文件失败、真实 ffmpeg 视频元数据、探测参数、凭据隔离／跳转拒绝及匿名接口用例通过。独立临时 PostgreSQL 身份实查 `canvas_relational_test|public`，测试逐次独立 schema；四包 `TestCanvasGraph|TestCanvasMetadata|TestAnonymousBusinessRoutesRejectBeforeHandler|TestVideoTask|TestAgentMedia|TestMediaPreserveBilling|TestExtractAudioWAV` 通过。未进行前端改动，不重复此前 134 项 Node 或完整类型检查；既有类型检查失败未消除。测试设计及安全审查子任务均因模型额度耗尽无产出，由主会话自审，不代表独立审查通过。未认证 HTTP 数据库端到端／真实收费／对象存储／浏览器验收。
- 继续视频边界：关系任务的 `kind=video` 只能绑定 video 节点，拒绝音频／图片／全景／文本／videoCompose 且不改变任务指针或版本。旧视频公共保存入口在新建 canvas 任务时使用项目锁，要求当前账号的未删除 graphVersion=0 项目，Agent 视频直接创建旧任务的路径也受此校验；已有任务不能改换账号、来源或项目。已有旧任务在项目删除／切换后仍可保存真实结果，保留原账单且不复活项目，不代表视频前端及完整恢复已切换。
- 本轮后端验证：新增视频节点类型、旧视频新建项目模式／缺失／跨账号／删除、任务归属不可变及删除后原任务终态用例先失败后通过。临时独立 PostgreSQL／每次独立 schema 下 `go test ./repository ./service ./handler ./router -run 'TestCanvasGraph|TestCanvasMetadata|TestAnonymousBusinessRoutesRejectBeforeHandler|TestVideoTask|TestAgentMedia' -count=1` 四包通过。未改前端，未重复运行此前 134 项前端回归及完整类型检查；既有类型失败状态不变。未认证 HTTP／真实账单／供应商／浏览器验证。
- 关系草稿另存与导入重建节点／连线 ID 及已知类型引用，清除任务指针、运行状态、图片操作身份、聊天与待执行意图，保留已确认媒体和用户布局。显式创建一次提交内容、初始视图和封面元数据；拒绝继承已确认版本／权威行，失败不回退 Flow、不自动重放。服务端严格校验封面所属新图片节点及元数据字段。普通新建未默认切换关系模式。
- 关系压缩包不包含权威 graph 行、任务／输出列表及投影任务指针；保留配置，按已知媒体字段收集及重映射配置／连线 `configJson` 中的文件引用，不替换自由提示词。缺失媒体不再静默导出；导入预检全部已识别引用／文件及 JSON 后再上传。导出会话变化不发布压缩包。上传失败可能留下此前对象，多项目导入可能已创建前序项目，并非整体事务；不透明嵌套配置及包体总量上限待补。
- 画布内关系节点复制清除任务事实及图片操作身份，重映射组内节点／连线，等待内容事务成功后才选择副本；失败不提前发布确认状态，编辑器版本变化不选择旧副本。该证据来自实际页面回调的 Node harness，不等同浏览器验收。
- 本轮最新验证：十一文件串行 Node 回归 134/134 通过，包含压缩包任务脱离、配置／连线文件重映射、字幕与下载文件 URL／键一致、缺失媒体及错误 JSON 上传前拒绝、节点复制服务端确认／失败／编辑器切换边界；后端关系／元数据／匿名鉴权四包定向回归通过。下文 114 项为此前阶段证据。`npx tsc` 曾异常退出 134 且无诊断；改为直接运行本地 TypeScript 入口后正常返回 exit 2，诊断未涉及本轮复制／导入／graph 工具／store／历史 API／页面，但全仓类型检查仍未通过，未经独立基线不能将其余错误全部归为既有。最新 `git diff --check` 通过。独立复制边界审查因 `model_usage_exhausted` 失败，无审查产出。
- 八张关系表及项目 `graphVersion` 标记已增加；内容／布局 CAS、独立视图 CAS、不可变内容历史、任务及输出／引用事务已接通。恢复不回滚任务或账单，旧结果不复活删除节点。元数据接口支持关系项目且只能更新元数据列，不依赖 Flow。
- 任务受理、进度、结果与首次取消意图事务内推进 `runtimeRevision`；重复结果及回滚不推进。历史恢复也推进任务快照版本，清除的节点指针不会被旧响应重新绑定。处理中的任务及已派发但未终态的任务不能被新请求替换，取消意图不会解除该限制；尚未派发的 queued 替换仍保留原有行为。
- 关系音频／图片保存不可变请求及输入引用后后台执行，在 HTTP 派发边界认领一次并绑定账单；重复派发阻断，供应商结果与文件已确认后才保存成功输出。音频使用实际时长，图片校验实际解码及逐文件元数据。执行仍是进程内 goroutine，未知结果可能持续处理中，不具备重启恢复或 exactly-once 保证；取消只记录意图，不保证供应商取消或退款。
- 前端关系分支将节点／连线增量发给 graph 接口，布局归内容，运行快照不写 workspace；音频及图片页面提交／查询／重试已接关系接口，批量图片先原子保存节点和连线再分别提交。刷新后点击生成只查询已知运行任务，查询失败不发新请求。批量根节点可投影选中子节点结果，不伪造自身 attempt 指针；通用 multipart 图片编辑及单任务全部输出的展示仍未完成。
- 页面通过 GET 版本索引及变更项目刷新，跳过旧任务轮询回写；查询失败保留已确认数据。节点内容历史面板按存储模式读取关系历史，恢复 API 传输使用内容 CAS；创建 API 可将初始视图与节点、引用和历史同事务提交，视图引用错误回滚整个创建。尚无浏览器网络证据，不应开放生产关系项目。
- 关系撤销快照只保留语义内容及用户布局，不捕获生成结果或任务指针；布局撤销通过内容接口提交，不再写 workspace 节点布局。图片实际宽高投影为 `naturalWidth/naturalHeight`，不改变用户节点宽高，不将未编辑的生成尺寸复制回语义内容，手动替换媒体保持原有内容及尺寸。
- 历史详情按每批最多 4 个 GET 并发读取，保持全部版本及原顺序；批次失败不返回部分结果，会话变化（包括 token 相同但会话版本变化）后停止后续批次。当前仍读取完整索引与全部快照，并非分页或总量上限。恢复历史时从不可变版本提取配置／节点／连线中的文件 ID，在恢复事务内校验当前账号所有权及未删除状态并补引用；缺失、跨账号或已删除文件导致整个恢复回滚。
- 旧视频主 handler 已使用派发前项目锁和模式校验，画布来源 ID 传项目 ID；校验拒绝不会触发“可能受理”的 fallback。公共保存入口的新建校验已覆盖 Agent 视频旧任务创建；Agent 关系内容写入、视频前端及完整视频重试／账单验收仍待切换，不代表所有旧入口已隔离。
- 显式 backfill 默认 dry-run，独立 DSN／数据库／schema 校验，问题报告阻断写入；未运行真实数据回填。引用新类型覆盖任务输入／输出；完整重建、统计和删除保留策略待完成。
- 已执行：临时独立 PostgreSQL、每次测试独立 schema 下 `go test ./repository ./service ./handler ./router -run 'TestCanvasGraph|TestCanvasMetadata|TestAnonymousBusinessRoutesRejectBeforeHandler' -count=1` 通过；显式回填 CLI 的 `go test ./cmd/canvas-graph-backfill -run '^$'` 编译通过，未运行回填。最新前端九文件串行 Node 回归 114/114 通过，增加撤销快照／布局、实际尺寸和历史并发／失败／会话边界；覆盖页面提交顺序、刷新防重、批量投影、历史传输与面板、停止意图、域合并及算力点刷新。Go 文件已 gofmt，`git diff --check` 通过；Node harness 不替代浏览器或完整类型检查。
- 完整 `npx tsc --noEmit --incremental false` 已执行但未通过，诊断涉及 agent-skills 文件入口类型、image-operation 状态类型、图片／视频工作台、配置 store 等；本轮关系页面／工具／历史传输无诊断。未通过独立基线验证，不能将所有诊断归为既有问题。未执行完整生产构建、认证 HTTP 数据库端到端、真实供应商／收费生成、对象存储烟测、浏览器及线上回填。独立测试／文档审查子任务因 `model_usage_exhausted` 失败，无独立审查通过结论；既有更新包／远端镜像证据不覆盖本轮改动。
- [ ] 在隔离环境验证真实 graph 传输、只读轮询、重开恢复、重试旧结果隔离、并发编辑／恢复、删除不复活、跨账号迟到响应及数据库失败不重放收费调用。未实现的切换范围继续留在 TODO，不列为已完成验收项。

## 登录身份与算力点刷新分离（未打包、未部署）

- 新增独立鉴权的 `GET /api/v1/credits`，只返回当前账号的总额、冻结、可用算力点；成功响应禁止缓存，不携带完整身份或续写认证 cookie，复用鉴权时已读取的数据库用户。
- 生成、任务受理、推广奖励／兑换／转积分、付费克隆和管理端账单处理的余额刷新不再调用 `/api/auth/me`。登录启动恢复、媒体／导出身份恢复、首页身份重试和 cookie 校正保留。工作区保存、任务执行与计费规则未改。
- 单任务／批量图片、音频及视频查询只在终态刷新，`queued`／`processing` 不刷新；Agent 不在运行／等待、事件重连或任意断线时刷新。100ms 合并相邻刷新，查询中有新事件再补查；同任务同会话终态去重，记录有界为最近 1000 个，失败允许后续终态重查。旧账号迟到响应不能覆盖新账号余额。
- 已执行：6 个文件共 36 项 Node 回归全部通过，覆盖刷新合并、去重、失败重试、响应字段限制、账号切换、任务受理与拒绝、未知提交、音视频终态与别名、Agent SSE、既有请求鉴权和视频状态；`go test ./handler ./middleware -run 'TestUserCredits|TestCurrentUserNeverReturnsGuestIdentity|TestShowcasePublicReadBoundary' -count=1` 通过，不访问真实数据库。测试曾因新增 harness 的 Axios 默认导入和 Gemini mock 缺失失败，补全后通过；独立安全审查子任务额度耗尽，无产出，由主会话静态核对鉴权路径。
- [ ] 浏览器网络验收：普通拖拽／工作区保存不增加 `/auth/me`；任务排队／处理中不查询算力点，成功／失败刷新，同批终态合并且重复终态不重复查询。此项尚未实测。
- [ ] 隔离账号验收创建后冻结、终态结算／退还、超时未知、推广入账和切账号。若图片／音频首次受理查询早于后台冻结，按本次约定不在处理中补查，显示可能延迟到终态，实际冻结与计费不变。
- 未运行构建、完整类型／独立语法检查、浏览器、真实收费生成、真实数据库／对象存储烟测；未提交、打包或部署。本地自动回归不替代这些未执行项。

## 公共默认音频模型（未部署）

- “模型与默认值”组新增默认音频模型选择；候选来自公开模型列表，保存时通过音频模型类型校验。公共配置只存模型 ID，不设置音色、格式、语速、声音指令或其他音频生成参数。
- 新账号或未保存个人音频模型的账号使用系统默认音频模型；已有个人音频模型优先。视频参数继续使用个人配置或节点 metadata，不新增公共视频参数默认值。
- [ ] 验收后台只显示一个公共音频模型默认项；音频参数仍由个人配置和画布节点配置控制。
- [ ] 验收新账号继承公共默认音频模型、显式个人音频模型优先、清除个人音频模型后回退，以及切换账号时状态隔离。

## 音频节点 Seed-Audio 1.0（已实施，待真实供应商验收）

- 火山 Seed-Audio 已列出的参数、输入／输出内容审核、声纹、素材下载及内部错误码返回安全中文提示；`40000020` 按已知子原因区分，未知 `450`／`550` 与未知 `40000020` 错误隐藏内部详情。映射仅用于 `volcengine-speech`，其他供应商错误保持原解析行为。服务单测覆盖所列错误码和其他供应商同码不误映射；真实供应商及浏览器验收待执行。
- 音频调用失败补充服务端日志：请求 ID、用户／模型／渠道、阶段、上游 HTTP 状态、耗时、底层传输错误及最多 4096 字符的脱敏响应摘要；Seed-Audio 失败的 AI 调用日志保留脱敏供应商响应，不再统一省略。音频任务失败及失败状态保存异常另记任务／画布／节点关联日志。密钥与音频数据不写入摘要。
- 定向 `TestMediaErrorLogSummary`／`TestSeedAudio` 服务测试通过，handler 包编译通过（筛选未命中 handler 测试），`go build ./...` 通过；未触发真实收费生成、未部署。
- [ ] 重启更新后的后端，复现失败并按 `audio media request failed` 与 `canvas audio task failed` 关联核对供应商错误码／消息和任务；当前尚未取得本次真实失败响应，不能认定生成故障已修复。

- 已接入火山渠道协议 `volcengine-speech` 和 `seed-audio-1.0`：后台限制该协议只配置 Seed-Audio，服务端使用 `X-Api-Key` 调用 `/api/v3/tts/create`；普通音频代理、画布音频任务和画布 Agent 共用 Seed 请求校验、参考准备、响应解码和计费边界。
- 音频节点、生成配置节点和 Agent 支持自由生成、固定 speaker、1–3 条有序参考音频或 1 张参考图片；支持 MP3/WAV/OGG Opus/PCM、采样率、语速、音量、音调、字幕 JSON 和 AIGC 标识设置。参考方式互斥，非当前模式草稿不进入请求；不开放未经验证的 speaker／音频混合。
- Seed 结果先保存服务端对象存储，再写入任务和画布节点；保存输出时长、原始时长、字幕对象和 PCM 原始下载对象。供应商临时 URL、Base64 不作为画布长期媒体；部分产物在后续保存失败时保留已确认引用，供核对。
- 新增 [Seed-Audio 音频节点修改计划](audio-node-seed-audio-plan.md) 的数据结构和响应文档；官方 TTS 2.0 音色列表以快照形式提供，音色权限仍以渠道账号为准。
- 已确认并修复音频节点提示“请求的资源或接口不存在”的路径错误：通用渠道 URL 构造会给非 Gemini 根地址追加 `/v1`，导致 Seed 实际请求错误命中 `/v1/api/v3/tts/create`。`volcengine-speech` 现在使用原生 `/api/v3/tts/create` 路径，并兼容渠道 base URL 以 `/api/v3` 或 `/v1` 结尾；服务级 URL 组装回归通过。有效 X-Api-Key 仍需用于真实供应商端到端验收。
- [ ] 使用有效火山账号和隔离对象存储验证自由生成、一个官方 speaker、参考音频、参考图片、字幕、PCM 下载和实际播放解码；记录真实可用音色、语种和混合参考边界。
- [ ] 使用隔离账号验证普通节点、配置节点、Agent、刷新／重开、任务查询、素材保存、下载、跨账号参考拒绝、账单成功／明确拒绝／结果未知；不重复提交收费任务。
- [ ] 浏览器验收 Seed 设置浮层的明暗主题、390px 窄屏、键盘焦点、参考顺序、模式切换、字幕下载和既有 OpenAI／GLM／Grok／MiMo／Gemini 音频回归。

## 画布 Agent 浮动面板高度调整（未部署）

- 浮动状态下，面板顶部新增垂直拉伸区域；向上拖动可增加面板高度，最大不超过画布容器上边界，最低高度保持 360px。停靠状态不显示该拉伸区域，原有左右宽度调整和拖动行为不变。
- [ ] 在桌面和窄屏画布中验证浮动面板拖到上边界后继续向上拉伸、内容滚动、最低高度限制、停靠模式及触控拖动；不触发真实模型调用。

## 当前工作区前后端配套更新包（未部署）

- 当前包已替换为批次 `75a061d6b6b9d0707d61`，来自干净提交 `b571964095d6ca89eff3eb948a13c83e58bab107`，不含未提交修改。前端构建成功并导出 26 页，类型检查由配置跳过；API 源码 622253 字节／328 文件，前端 81287196 字节／710 文件。总包 81928610 字节，SHA-256 `e954a3da991c72d43537f099787a3952dd43f99652f86220f1f5ef3a6a54bdb8`，归档内容、路径和摘要校验通过。未连接服务器，本批 API Docker 镜像尚未构建，未部署或进行业务验收。下列旧批次记录仅供追溯，旧镜像验证不适用于新批次。
- [x] 本批远端隔离 API 镜像构建成功：`infinite-canvas-api:build-check-75a061d6b6b9d0707d61`，ID `sha256:8d9e22d0e09363603fa348b6c32049c64b3fe6696a51f2378868195657d87b7d`，linux/amd64，237445056 字节；Ansible ok=14 changed=4 unreachable=0 failed=0。未启动应用容器、未部署；上条“尚未构建”为打包时状态，镜像结果以本条为准，总包未修改。
- [ ] 实际升级前落实维护停写及一致备份，再验收登录、画布、账单与私有媒体。

- 批次 `88ee21788c05be237550`，基准提交 `58a0ad788578accb84bd3f672a5dac04dc024234`，冻结并包含当时工作区修改及未跟踪源码文件；工作区状态摘要 `2f23fcb0c4be22987b80aedb8061cfc26ef9af9883f7f1cf5e0668fe7e765ab5`。版本保持 `v0.5.5`。首次冻结归档漏掉账单文件的暂存改动，导致首次 API 编译失败；修复归档后以新批次重建。
- API 源码包 618220 字节／328 文件，SHA-256 `d519cff1b4e69b9ef39048052d070509a0608880016eb18ffb2ccfc4caf93588`；前端静态包 81266236 字节／708 文件，SHA-256 `797b08baaeb82de6ef6345564f3f3e192a727de6512b3779a08d9717fbe31923`。Next.js 构建生成 26 个静态页面，项目配置跳过 TypeScript 检查。
- 远端隔离构建成功：`infinite-canvas-api:build-check-88ee21788c05be237550`，镜像 ID `sha256:a3c5d3a47f3a3a9b17f6451d926725a215ba1eb1466dfbe3c9aec7047529087b`，linux/amd64，237432239 字节；Ansible `ok=14 changed=4 unreachable=0 failed=0`。日志 `.deploy-artifacts/manual-build-58a0ad7-6a5666/api-docker-build-retry.log`。未启动容器、未部署或重启服务、未修改 Compose/current 或操作业务数据库。
- [ ] 确认冻结工作区变更范围；如部署，先维护停写并完成一致备份，再验收真实数据库、账单、视频和媒体行为。

## 生成任务停止等待与重新生成（已打包、未部署）

- 生图、视频工作台和画布图片／视频生成均支持停止当前前台等待并再次发起独立任务。停止状态和 `stoppedBeforeSubmit` 随历史保存；未提交时停止阻断 POST，已提交任务不取消、不退款、不删除，继续由服务器推进并按实际生成结算。
- 工作台停止成功后从前台活动结果中分离，后台轮询及刷新历史仍回填原记录的真实成功／失败结果；停止记录不会因标准化或重复合并丢失标记。单任务可单独停止，批次操作保持并行任务隔离。
- 画布停止标记写入当前用户生成历史与持久运行元数据；保存确认失败保持原等待，迟到响应只推进旧任务历史，不复活节点状态或清除新一轮按钮状态。重新生成使用独立任务 ID。服务端工作台任务回写支持画布来源并保留停止标记。
- 最终 39 项前端行为回归全部通过：覆盖提交前停止、已提交后继续生成、停止后独立新任务、旧响应／finally 隔离、账号切换、历史写失败与缺失停止确认、正常受理任务返回；服务端 5 项工作台历史投影回归通过。清理旧的源码文本／样式文案断言，以可执行行为回归替代。
- 隔离浏览器夹具使用实际画布 LoadingContent／NodeContent 渲染器，点击停止→再次生成→原任务迟到完成通过，新任务保持 `new-task`、旧任务历史保留且迟到响应被隔离；截图已观察。该夹具不代表完整登录业务页端到端验收，完整工作台账号／API 路由拦截未完成；未触发真实模型或修改线上数据。UI 机械检测无发现。
- 最终全量 TypeScript 检查仍未通过，保留既有画布 metadata 推断、账号 store 与 local／remote 配置类型等诊断；图片任务正常受理缺少返回值的路径已补回并有回归覆盖。新增停止协调工具、画布停止渲染器及提交回调未出现类型诊断。未执行生产构建；本轮临时渲染夹具和开发服务均已移除／停止。
- [ ] 使用隔离账号及请求路由验收工作台和画布：停止在参考准备／请求体准备期间不发 POST；请求已提交则可再次开始且旧成功／失败只更新原历史；失败历史保存不伪成功；刷新和账号切换不恢复或覆盖旧任务。全程不得调用真实模型。

## 当前调用日志、失败提示与冻结核对（未打包、未部署）

- 当前带图调用漏记已取得 PostgreSQL `SQLSTATE 22021 / 0x89` 证据：multipart 文件字节误入日志 TEXT。改为字段与文件元数据摘要，二进制响应只记类型／大小；日志统一保证有效 UTF-8、转义 NUL、字符边界截断。补记共享代理／Agent／媒体准备、限流、计费及传输失败，正常处理中视频轮询不重复记录。未恢复、导入或删除历史文件日志。
- 实际 Agent 运行、日志与用户表核对为同一 WPC 账号，昵称和日志姓名为空；新记录昵称为空时回退用户名，列表空姓名只读关联用户填充响应，不改已有记录。成功 LLM 调用在响应结束后记录；指定近期成功调用已查到日志，不能将处理中暂未出现误判为漏记。
- 图片失败主提示优先展示安全中文 comment，支持实际 MJ 包装及结构化错误；画布、生图和工作流保留原错误详情与任务状态。指定审核失败账单已只读核对：冻结 48 点、解除冻结 48 点、实际扣点 0。未手动调整线上账本。
- credit-logs 用户列显示昵称／用户名并保留用户 ID；“AI生成结果”同时展示账单关联的 LLM 请求和视频任务，不再只查视频任务。账单可筛全部未解除冻结，供应商已成功但待结算仍显示成功；无关联结果明确显示未知。
- 后台解除冻结复用管理员退款接口，需确认与填写原因，成功后再刷新。已结算不允许按冻结退款；视频仅全部关联任务明确失败且无输出时允许，处理中／成功／未知／无关联由服务端事务内阻断，重复解除不重复写流水或增加总余额。
- 已通过 14 项前端针对性回归；Go 日志／计费／冻结回归通过，包含独立 PostgreSQL 真实账本事务及 multipart HTTP 请求写入后查询。handler 包同批编译通过，所选正则未执行 handler 测试；另以真实 HTTP 调用管理端流水／账单／退款处理器，验证冻结筛选、姓名搜索、视频结果、处理中／成功阻断、普通用户／空原因拒绝及重复解冻只写一条流水，总余额保持 100、冻结余额 30→20。实际账单 React 组件静态渲染烟测通过，确认 WPC、成功／失败视频、成功待结算提示及解除冻结禁用原因均输出；渲染仍有项目既有 AntD direction／maskClosable 弃用警告。未做生产构建或真实模型生成。浏览器连接多次超时，页面可视与交互尚未验收。
- 共享模型请求 AILog 新增 `billingId`，普通代理、媒体、画布 Agent、工作流 Agent 和 Anatomy 请求在有账单时写入；管理端账单详情可跳转到精确请求日志，旧日志和本地直连日志的关联为空。
- [ ] 使用隔离数据库触发一笔共享文本／图片／视频请求，核对账单 ID 与 AILog 的 `billingId` 一致；从账单详情跳转后只显示该请求日志，并确认视频轮询不错误继承该 ID。
- [ ] 部署后验收当前 LLM 完成后的查询／刷新、失败日志、WPC 姓名、MJ comment 与原始详情；验收冻结筛选、关联视频结果、必填原因、失败保留状态、普通用户拒绝及重复解冻幂等。使用隔离账号／数据库，不触发收费模型。

## 最新已提交源码手动更新包（未部署）

- 后续按用户授权完成本批远端 API Docker 构建：镜像 `infinite-canvas-api:build-check-12fee34218b074645bf8`，ID `sha256:a4c3eafb04ffc7947f4a5a27253b7ed3c49516e9f07791c7a4cd560b80115c36`，平台 linux/amd64；源码本地／远端 SHA-256 一致，Go 编译完成，Ansible failed=0。仅构建，未启动应用容器、未切换 Compose/current、未部署或重启服务。下列未构建／未连接说明为打包时状态；更新包及其摘要未改。

- 按 canvas-manual-update 生成批次 `12fee34218b074645bf8`，来源为 `newui` 提交 `58a0ad788578accb84bd3f672a5dac04dc024234`，版本仍为 `v0.5.5`；不含当前未提交修改。
- 独立源码快照完成 Next.js webpack 生产构建，26 个静态页面导出；项目配置跳过类型检查。API 为源码包，未构建目标 Docker 镜像。
- 两份归档与总包 SHA-256、成员路径安全及总包内容一致性校验通过；旧包备份于 `.deploy-artifacts/manual-build-58a0ad7-7c7fb6/previous-manual-update`。未读取 SSH 密码、未连接服务器或部署。
- [ ] 部署前完成维护停写和一致备份；部署后验收 AI 日志分页清理、视频轮询降噪、媒体预览及原账号业务。

## 管理端用户信息与算力点流水姓名（未部署）

- [ ] 手工解除冻结：后台操作需写入类型“手动解除”的算力点流水，相关账单创建满一小时后才可操作；冻结余额释放时总余额不增加。
- [ ] 为现有冻结余额提供只读核对与显式执行的批量释放办法，逐账单校验，不更新总余额、不自动结算未知账单；部署前先备份并在隔离数据库验证。

- 算力点流水关联用户显示昵称（无昵称时回退用户名），保留用户 ID；关键词可按昵称／用户名搜索。用户管理展示手机号、注册时间、最近登录及邀请人用户名（无邀请人时显示“-”）；未记录登录时间时以注册时间显示。
- 手机号沿 `promotion_accounts.user_id` 关联用户，未增加重复用户字段。后端用户／认证相关测试通过；未验证真实数据库查询、前端构建或浏览器展示，也未部署。
- [ ] 验收有／无昵称、有／无手机号和邀请人的用户、首次登录时间回退、邀请人用户名显示、流水姓名显示及按姓名搜索。

## AI 日志数据库分页与视频轮询降噪（未部署）

- AI 调用日志写入 PostgreSQL `ai_call_logs`，关键词筛选、总数和分页由数据库查询；手动／定时保留期清理按记录时间删除。清理接口返回 `deletedRecords`。现有文件日志保留在原目录，未导入或删除。
- 服务端视频轮询成功返回处理中状态时不再写 AI 调用日志；成功／失败终态及上游 HTTP／网络异常仍记录，视频任务状态与结算更新照常执行。
- 定向 Go 测试使用 mock PostgreSQL 驱动验证 SQL 分页、关键词参数、删除和轮询分类；未连接真实 PostgreSQL、未做历史文件迁移或部署验收。
- [ ] 使用隔离 PostgreSQL 检查新写入、搜索分页、清理保留期及并发视频轮询日志数量；确认历史文件仍可按运维策略归档。

## 任务重试与原任务查询（未打包、未部署）

- 画布节点仍在生成时点击重试，改为按原任务 ID 查询状态，不再次提交生成；查询失败显示错误。失败后重新生成使用新的图片／音频任务 ID，避免后端按旧 ID 复用失败记录。
- 视频工作台历史或失败结果重试前显示重新生成及可能再次计费确认；参数无效、任务提交失败及成功提交均有明确提示。待补款账单错误提示明确新任务未提交，需补足余额并由管理员结算后再重新生成。
本轮补充图生图重试防御：服务端 `server:` 参考键恢复为稳定 `storageKey`；参考图与请求体准备期间不发送任务 POST，准备阶段最多 30 秒，迟到的读取完成也不能继续提交。提交前同步保存唯一客户端任务 ID；响应未知时仅查询该 ID 一次，自动确认期最多 30 秒后停止轮询并保留手动查询入口，不自动重提。节点阶段显式区分准备、提交、已受理和待确认；重复点击、账号／画布切换和旧任务迟到响应均受拦截。任务查询使用 `IMAGE_TASK_NOT_FOUND` 404 机器码；不存在／其他账号的任务都返回相同响应。
- 前端 15 项针对性回归通过，覆盖服务端参考键恢复、准备超时不提交、迟到准备结果屏蔽、同一客户端 ID 查询一次、明确拒绝与受理未知区分、404 机器码识别、30 秒确认边界和旧响应隔离。`git diff --check` 通过；`go test ./handler -run '^$' -count=1` 编译通过（该命令未执行 handler 测试）。全量 `pnpm exec tsc --noEmit` 仍有 111 条仓库错误，本次画布页面只报原有两条 `CanvasNodeData.metadata` 推断错误，新增 API 与状态工具无诊断。未运行生产构建、收费模型或真实浏览器生成。
- [ ] 验收图生图重试恢复服务器参考图；准备失败／超时不发送请求；提交超时仅恢复原任务；连续任务不存在停止自动轮询；点击手动查询不重复提交；快速重复点击、刷新及切账号／切项目时不覆盖或创建重复任务。使用隔离测试账号，不触发收费模型。

## new-api 上游消耗同步、日报与 Webhook 告警（未部署）

- 管理员私有配置增加日报／阈值告警独立开关、默认重叠窗口分钟数；渠道可覆盖重叠窗口。Cron 解析错误记录服务端日志。
- 设置页提供立即同步、渠道同步状态与最近错误展示；Webhook 投递使用数据库 claim 避免并发重复，失败释放 claim 并保留错误，成功读取有限响应并识别常见 `errcode`／`code` 错误。
- [ ] 使用隔离 new-api、PostgreSQL 和 Webhook 验证认证、分页上限、重叠去重、日报开关、告警去重与失败后再次投递；确认绝不连接生产资源。

## 添加节点菜单密度统一（未打包、未部署）

- 添加节点及连线创建菜单从 64px 双行大卡片改为标准右键菜单的 32px 单行选项；菜单宽度统一为 208px，图标缩至 16px，沿用画布主题。说明保留为悬停提示，创建、上传和素材库回调不变。
- 菜单密度源码契约先失败后通过；未执行构建、类型检查或浏览器最终尺寸验收。现有手动更新包不包含本次菜单修改。
- [ ] 验收添加节点与连线创建菜单的高度、文字、悬停和各入口回调。

## 手动更新包已生成（未部署）

- 后续已按用户授权连接目标服务器完成 API Docker 构建，镜像 `infinite-canvas-api:build-check-ebe87bf47b2c4aac99af`，平台 `linux/amd64`，镜像 ID 前缀 `3d498011e5fb`；Go 编译层命中缓存。仅构建，未启动应用容器、未切换服务，运行验收仍未执行。打包时“未连接服务器”的记录仅描述当时状态。

- 批次 `ebe87bf47b2c4aac99af`，版本沿用 `v0.5.5`；来源为 `newui` 基准提交 `e04ba0b` 加本轮未提交业务修改的冻结快照。API 源码与用户端／管理后台静态文件配套，不混用旧产物。
- 首次 webpack 构建发生 SIGSEGV；改用 Node 直接执行并设置 `RAYON_NUM_THREADS=1` 后生产构建和 26 个静态页面导出成功。项目配置跳过类型检查，不能视为类型检查通过；未在本机构建 API Docker 镜像。
- 总包位于 `.deploy-artifacts/manual-update.tar.gz`，目录为 `.deploy-artifacts/manual-update/`；归档摘要、路径安全及总包与目录一致性校验通过，旧包备份保留在本次 manual-build 目录。未连接服务器、未升级版本或提交 Git。
- [ ] 更新前完成维护停写及数据库／对象存储／配置一致备份；部署后验收登录、管理后台、私有媒体、三类作品克隆与付费提示词过滤。

## 付费作品预览隐藏提示词（未部署）

- 付费作品公开详情由服务端过滤提示词相关字段、创作内容、音频指令及文字／配置节点正文，避免从详情接口或节点展开查看；免费作品不变，公开媒体结果保留。
- 只裁剪响应，不改存储快照和购买克隆路径。作者和已购买账号浏览公开详情时同样隐藏，已克隆画布仍保留原快照中的内容。
- 新增测试先失败后通过，定向 `go test ./service -run TestShowcase -count=1` 通过，覆盖付费过滤、免费保留、媒体 URL 保留及原快照不变。未执行构建、类型／独立语法检查、浏览器验收或部署。
- [ ] 验收付费／免费作品的详情接口、文字节点和节点展开面板，以及付费克隆后的画布内容。

## 作品类型克隆落点与详情操作区（未部署）

- 画布作品克隆至画布工作台；图片／视频分别保存为生图／视频工作台成功历史，跳转并打开对应记录，不触发供应商生成。媒体副本及历史引用与购买归属、扣款／作者收入同事务写入。
- 已克隆作品按类型显示打开入口；媒体首次克隆成功后失效账号历史缓存并通知其他窗口。删除副本后保留购买归属，不再次扣款。
- 顶部仅保留“返回作品展示”，名称／作者／发布时间／说明单独显示；克隆、下架、展开／还原、只读及鼠标／键盘提示、缩放操作统一置于底部 dock。加载／失败状态也可返回展示列表。
- 定向 Node 作品回归 8 项通过，Go service 的 Showcase 测试通过；repository 的 4 项购买测试因缺少 `BILLING_TEST_DATABASE_DSN` 全部跳过，未验证真实数据库事务。安全审查子任务因模型额度耗尽失败，已在主会话核对账号查询条件、独立媒体映射与事务路径，不能视为独立审查通过。
- [ ] 在隔离数据库和对象存储验证付费／免费三类克隆、并发仅扣一次、历史删除后不重复收费、下架后副本读取及账号隔离。
- [ ] 浏览器验收宽窄屏底部区域、拖动／缩放、展开／还原，以及图片／视频跳转后的记录展示；未执行构建、类型或独立语法检查、浏览器验收或部署。

## 作品详情大视图与悬浮信息（未部署）

- 作品详情改为占满当前内容区，外侧仅保留 8px 留白，不再由标题、说明和工具栏挤占画布高度；作品列表布局不变。
- 名称、作者、发布时间和说明放入左上悬浮信息窗；返回入口独立置顶，业务操作与只读、视图提示统一放入底部操作区，以上方最新变更为准。
- 浮层使用主题表面和边框，长说明可在信息窗内滚动；窄屏名称与操作纵向排列。保留原价格、克隆、权限、下架及只读交互逻辑。
- 布局源码契约先失败后通过，合并作品发布契约共 6 项通过；未执行构建、类型或独立语法检查、浏览器尺寸／遮挡验收或部署。
- [ ] 验收宽窄屏、深浅色、长标题与说明、画布拖动缩放、展开／还原、克隆及下架浮层，确认不与账户入口或画布工具重叠。

## 工作台媒体操作精简与素材防重复（未部署）

- 生图／视频结果及历史卡移除手动“同步到云端存储”按钮及其专用回调，保留生成流程自动保存与恢复逻辑。
- 下载增加“下载”提示；保存按钮增加“保存到我的素材”提示，已有素材时禁用并提示“已保存到我的素材”，保存中显示加载状态。
- 通过生成结果 ID、同类素材存储键或相同媒体地址识别已保存素材；新保存项记录生成结果 ID，素材 store 串行写入前再次检查，避免同页多个入口重复提交。失败不标记成功，可重试；从我的素材删除后可重新保存。不同浏览器并发去重仍依赖原素材版本冲突保护，不增加服务端唯一索引。
- 新增匹配行为和页面操作源码契约测试，合并定向 Node 回归 27 项通过；未执行构建、类型或独立语法检查、浏览器 Tooltip／禁用最终交互或部署。
- [ ] 验收图片和视频的结果／历史按钮、已保存后刷新、快速连点、保存失败重试、删除素材后重存及切账号。

## 工作台历史缓存与选中反馈（未部署）

- 图片／视频历史及图片分类使用账号隔离的 localforage 快照；进入页面优先复用五分钟内的缓存，过期或缺失才读取服务器。缓存是历史数据与稳定媒体引用，不是完整图片／视频离线副本。
- 手动刷新、已打开页面接收到跨窗口业务变更、工作流回写后强制读取服务器；保存和删除成功后使对应快照失效，不重放缓存到服务器。进行中任务同步及轮询保留。其他设备变更在缓存有效期内可能延迟显示，可手动刷新。
- 两种历史卡选择框与实心删除按钮使用同一主题主色；选中后边框高亮，左上选择／删除按钮鼠标移开仍显示，未选中保留悬停、键盘焦点及触屏入口。
- 定向 Node 行为及源码契约回归 25 项通过，覆盖空缓存复用、强制刷新、过期、账号／会话隔离、失效与旧请求竞态、存储初始化失败降级。未执行构建、类型或独立语法检查、浏览器最终样式或部署。
- [ ] 浏览器验收重复进入页面减少历史请求、刷新获取最新记录、跨窗口删除不复活、切账号、生成中恢复，以及深浅主题选中边框／操作常显和选择框最终颜色。

## 工作台删除样式与访客空页面（未部署）

- 生图／视频历史卡删除按钮改为主色实心，保留悬停、键盘焦点和触屏入口；采用现有主题的高对比配色，不再使用红色透明按钮。
- 视频结果不再显示存储来源标签。代码路径显示，远程视频完成后由服务端 `PersistRemoteVideoURL` 上传到对象存储并写入 `VideoTask.StorageKey`；前端仅保留服务器存储状态用于同步和历史恢复。
- 原先受保护功能不再显示整页登录占位，保留原页面布局。未登录不加载提示词／素材库数据，画布列表为空；点击、输入、粘贴、提交和拖入操作在页面捕获阶段阻止并弹登录。页面按会话重新挂载，避免退出账号后继续显示上一账号的页面草稿；服务端鉴权不变。
- 针对性前端源码契约及请求回归共 20 项通过，不代表浏览器交互验收。未执行构建、类型或独立语法检查，未部署。
- [ ] 验收访客直接打开各功能、输入／点击登录弹窗、取消登录仍保留空页面、登录后数据加载、退出和切账号无旧数据、触屏及键盘、删除按钮最终明暗样式。

## 作品发布入口与点券克隆（未部署）

- 展示页移除发布按钮；当前画布、生图和视频历史结果卡提供发布入口。画布先等待保存；工作台直接使用已同步云端的结果，未同步时发布按钮禁用。图片历史卡当前发布首张，可在发布弹窗另选文件。价格默认 0，整数点券；列表及详情显示免费或价格，付费前确认。
- 首次克隆在数据库事务内扣买家可用余额、给作者等额入账并记录购买归属；双方按 ID 排序锁定。重复克隆复用原项目，作者自克隆免费，删除副本不清除购买归属。已克隆按钮跳转原画布；原画布已删除时不会重新收费，直接跳转的页面表现仍需浏览器验收。
- 公开列表／详情允许可选登录身份，返回本人克隆目标；查询缓存按账号及会话隔离。点券流水新增作品克隆支出／收入标签。公开快照仍是可浏览内容，不提供付费内容保密。
- 验证：前端发布源码契约及已有请求／工作台回归共 17 项通过；既有作品快照、媒体安全和匿名路由边界测试通过。新增 PostgreSQL 并发唯一购买、冻结余额不足、账本失败回滚、免费／自克隆／删除后幂等用例，因无 `BILLING_TEST_DATABASE_DSN` 跳过，不代表真实转账验证通过。委派前端任务因模型额度耗尽失败，已由主线程完成。
- [ ] 独立 PostgreSQL 环境验证并发扣款、作者收入、回滚和双方禁用；浏览器验证三个入口、双账号切换、价格确认、多图选择、余额刷新、手机和深浅色主题。未执行构建、类型或独立语法检查、真实收费、对象存储烟测或部署。

## 工作台生成前保存与卡片交互（未部署）

- 图片（包含本地直连路径）和视频在调用生成接口前先保存提示词、参考素材及待确认记录，保存失败不发送生成请求。后台图片／视频任务完成和失败时回写已有历史，不创建已删除记录；历史读取及写入按同账号任务校正状态。未知受理结果保留记录，不自动重发。
- 图片多输出统一保留在同一历史记录中，避免前端拆条与后端整批回写重复。视频回写保留已测得的尺寸及文件大小，历史同步失败不阻断视频结算和轮询唤醒。视频工作台任务暂不参与十分钟终态清理，避免历史回写失败后丢失恢复依据；任务与历史仍非同事务受理。
- 已保存结果使用带选择／删除操作的历史卡片；选择、删除和图片 `@` 鼠标悬停显示，键盘焦点和无悬停触屏保留入口。操作层透明、无阴影，隐藏成功标签。展开后显示完整提示词和参考图片，视频包含首尾帧；参考图片不再覆盖封面。
- 针对性验证：前端请求／源码契约共 12 项通过；Go 工作台状态、全部图片引用及 BusinessIfMatch／BusinessRevision 测试通过。测试先复现视频元数据清零和终态回退，再修复通过。源码契约不代表浏览器交互或数据库并发验收。
- [ ] 验收提交后立即刷新／关闭页面、成功／失败记录恢复、保存失败不调用供应商、双窗口删除不复活、切账号、四图完整恢复、悬停／键盘／触屏操作、展开参考图预览。未执行构建、类型或独立语法检查、真实收费调用、浏览器最终样式或部署。
- 版本缺失报错的历史接口客户端条件已取消；其他资源仍要求原已读版本，传输测试确认 If-Match 正确发送，未自动获取版本并重放写操作。新增 428 响应 `data.code=BUSINESS_REVISION_REQUIRED` 与 `data.resource` 供定位。用户确认本地视频工作台报错，查到 8080 运行中的仓库 `canvas` 二进制早于路由修复，需用户重新编译并重启后验证；未替用户构建或重启，尚未完成运行环境验收。

## 图片／视频工作台取消历史版本拦截（未部署）

- 生成历史及图片分类接口取消客户端版本条件，保留事务、账号隔离与删除防复活保护；工作台不再因历史版本缺失或变化拦截生成、保存和删除。
- 刷新历史不清空提示词、参考素材、未保存结果和分类编辑草稿；任务同步只提交相关变更记录，不重存整个本地历史快照。工作流写入图片历史同步使用无版本接口，工作流模板及画布的版本保护保持不变。
- 5 项源码契约回归测试通过，既有后端 BusinessIfMatch／BusinessRevision 单测通过；源码测试不等于浏览器或数据库行为验收。未运行构建、类型或语法检查，未部署或提交真实收费任务。
- [ ] 验收技法库带入提示词后直接生成、初次历史加载期间输入、双窗口分别生成／删除、刷新保留草稿、分类编辑保留、任务恢复和已删除记录不复活。同一分类并发编辑以后一次成功保存为准。

## 图片模型按次／按条计费（未部署）

- 图片定价弹窗新增计费方式：按次为每次成功请求只收一份档位单价，返回多张不加价；按条为每张成功输出图片收费。默认保留按条行为，零输出不收费，参考图不计数。
- `image.unit` 使用 `request`／`image`，同步贯通配置保存、数据库读取、价格摘要、预冻结及最终结算；价格表新增 `image_unit`，沿用已有 AutoMigrate。已冻结账单保持原价格快照，不改历史账单。
- 画布批量生成若拆成多个请求，每个请求独立计费，不把一次界面点击当作一次请求。
- 前端定价工具 10 项测试通过；后端 `TestBilling` 系列通过，新增覆盖四图按次只收一次、按条数量乘价、零输出、非法单位及价格快照。配置持久化测试因缺少 `BILLING_TEST_DATABASE_DSN` 跳过，尚未验证真实数据库读写、浏览器交互和部署。
- [ ] 验收切换方式后保存／刷新、按次 12 点返回四图仍扣 12、按条 12 点返回四图扣 48、失败与零输出、多个独立批量请求及已有冻结账单不受改价影响。

## 空画布草稿与多图完整交付（未部署）

- 新建空画布先保留账号隔离的本地草稿，不创建服务端项目，不进入“我的画布”列表；改名、缩放和背景调整不会触发创建。添加节点、连接或实际对话后首次保存；主动发送 Agent 请求前先确认服务端项目已保存。已有项目清空内容不自动删除项目。
- 草稿沿用 localforage 入口，等待写入后再导航；刷新可继续打开同一草稿。账号重置清除内存草稿，已保存列表仍只接收服务端确认快照。
- 图片任务提取并保存上游全部图片，返回完整 `image_urls`；所有结果加入存储引用及引用重建，避免只保护首图。
- 单任务返回多图时默认生成折叠图片组，展开查看全部图片；已有批次中的多图结果作为兄弟节点加入，保留既有连接。重复结果更新不重复建组，不恢复已删除的结果节点。
- 前端草稿／版本冲突／分组回归 36 项通过；后端全部输出存储引用与响应数组单测通过（首次运行超时，提高时限后通过）。未执行浏览器、真实收费生成、数据库／对象存储端到端验收或部署。
- [ ] 验收新建后直接返回不增加列表、草稿刷新、跨账号隔离、首次内容保存失败与重试、Agent 首次发送、四图生成后展开／下载／刷新恢复，以及已有批次中每个任务返回多图。

## 字体角色分层（待验收）

- 全局字体角色已按区域拆分：Anton 仅用于访客首页大标题，登录后首页、工作区与 Ant Design 使用 Inter；JetBrains Mono 用于原生代码元素和现有 `font-mono` 区域，不把普通标签、正文或所有输入框强制改成等宽字体。技法库已移除完整提示词预览，不再为该区域保留专用样式。
- 已从 Fontsource 5.3.0 包提取并自托管三份 Latin WOFF2（Inter 可变体、Anton 400、JetBrains Mono 可变体），保留各自 SIL OFL 许可证；合计 107272 字节，使用 `@font-face` 与 `font-display: swap`，不在运行时请求外部字体服务，也不增加运行依赖。中文优先回退到 Noto Sans SC，再到 PingFang SC、Microsoft YaHei；未下载完整中文字库。Anton 不覆盖中文，纯中文首页标题仍由中文字体显示。
- 资源元数据与差异检查通过；浏览器连接 localhost:3000 超时，未完成最终字体、换行、宽窄屏或实际请求时序验证。按项目规则未执行构建、类型或语法检查。设计检测器报告 globals.css 两处既有渐变文字警告，未扩大本次范围修改。
- [ ] 在 macOS、Windows、Linux 浏览器分别检查首页标题、工作区标题、中文正文、Ant Design 控件和技术内容的最终字体与换行。

## 技法库导入 CreaLens 目录（待验收）

- 删除详情中的原网站跳转；提示词区域改为“提示词示例”，支持中文／英文切换，“应用”将当前示例填入可编辑输入框。英文使用带技法英文名的通用示例模板，不代表原站逐项提示词的翻译。
- 不再选择图片／视频：有视频样片的 41 项进入视频工作台，其余 109 项进入生图工作台。参考照片改为可选，提示词非空即可点击“生成图片／生成视频”；带入工作台后确认模型与参数，再点击“开始生成”，不自动提交收费请求。
- 已移除“查看完整生成提示词”入口及专用样式；参考照片的主体、构图、光线约束仍由 `buildTechniquePrompt` 追加，并随实际提示词传入工作台，不删除生成约束。
- 修复工作台没有读取技法草稿的问题：生图、视频接收同账号、对应类型且未超时的提示词及可选参考图；保留现有生成按钮和模型配置校验。
- 修复局域网 HTTP 带参考图时“准备创作失败”：上传完成后直接调用 `crypto.randomUUID()`，但该环境 `isSecureContext=false` 且此方法不存在；改用项目已有 `nanoid()`。意外失败时在浏览器控制台保留原始错误，避免只有泛化提示而无诊断信息。
- Chromium 在实际局域网 HTTP 开发预览中先复现上传完成后没有草稿／不跳转，再确认修复后 `randomUUID` 仍不可用时，图片和视频两条分支均进入对应工作台，提示词、参考图约束和 1 张参考图正确到达，草稿被消费；所有上传接口均为隔离模拟，未写真实对象存储、未调用收费生成接口。手机端首页技法卡可通过 `?id=` 直接打开对应技法详情，详情无重复预览入口。
- [ ] 用真实账号验收中英文应用、无照片入口、上传权限与存储失败、关闭／重开详情后的重置，以及工作台点击“开始生成”后的真实结果；未执行生产构建、类型检查或收费生成。

- 修复 `techniques-data.ts` 中重复的 `techniqueCategories` 常量声明及 `Technique.media` 字段；目录、分类内容和页面交互不变。
- 恢复数据模块导出的 `TechniqueMedium` 类型，移除从启动模块反向导入不存在类型的问题。

- `docs/crealens-techniques/` 已加入 `.gitignore`，不作为源码上传；该目录包含 150 项目录数据、约 1.8 MB WebP 缩略图和约 65 MB MP4 样片。当前 Git 索引中未跟踪该目录。
- 技法库从目录索引生成 150 项只读卡片，展示中文名、英文名、分类、缩略图缩略图；缩略图作为约 1.8 MB 的应用静态资源，卡片图片使用 `loading="lazy"`。移除卡片和详情图上的装饰圆圈，避免遮挡真实示例。
- 已将现有 41 个 MP4 样片复制到 `web/public/techniques/videos/`（68654466 字节，约 65.5 MiB），详情显示原生视频控件、缩略图海报，`preload="none"`，不自动播放；其余 109 项保留静态图片。视频仅在详情挂载，关闭弹窗销毁。已核对 41 个目录路径和复制文件字节一致性，未完成浏览器播放与响应式验收，未执行构建或类型检查。
- 现有技法的上传照片、提示词编译和生图／视频工作台跳转流程保留；目录中 README 声明的通用模板分析没有被当作逐项研究结论。
- [ ] 浏览器验收 150 项搜索、7 个分类、缩略图懒加载、详情弹窗，以及按样片类型自动进入对应工作台以及按样片类型自动进入对应工作台。
- [ ] 部署环境确认图片与 MP4 静态资源路径、视频播放和拖动进度、缓存策略；验收关闭详情停止播放、手机控件可用、卡片不请求视频、示例无装饰圆圈。当前样片为公开静态资源，若后续需受控访问再迁至 MinIO。

## 手机唯一绑定与邀请抽算力点（未部署）

- 保留手机号唯一索引、发送前及绑定时归属检查和手机号事务锁；一个手机号只能绑定一个账号，账号不允许重复绑定或换绑。
- 被邀请人首次绑定手机固定获得 100 点，不叠加普通绑定奖励；邀请人改为手动抽取一次 10–50 整数点，不再绑定时自动加点。注册奖励保持原配置。
- 用户设置「推广与充值」增加所有用户可见的邀请列表、注册时间、手机绑定状态、已抽金额与「抽算力点」按钮；未绑定不可抽，结果服务端确认后展示并刷新余额。
- 复用邀请奖励流水和用户行锁实现并发防重及失败回滚，无新增表；已有邀请奖励流水视为已领取，不重新发奖，不补发历史绑定奖励。
- 已新增绑定奖励、手机号复用、抽奖资格、并发重试与账本失败回滚测试。当前缺少 `BILLING_TEST_DATABASE_DSN`，上述 PostgreSQL 集成用例被跳过，不能视为数据库行为已验证。
- [ ] 在隔离 PostgreSQL 运行集成测试；真实账号验证短信绑定、两账号共用手机号拒绝、100 点入账、未绑定不可抽、10–50 点一次领取、刷新恢复和跨账号不可查看／领取。

## new-api 上游消耗日报与 Webhook 告警（未部署）

- 私有设置增加单个 Webhook、日报 Cron、同步 Cron；模型渠道可开启 `/api/log/token` 消费记录同步，复用渠道 API Key，按 `(channelId, upstreamLogId)` 去重并使用重叠时间窗口。
- 新增上游记录、同步状态和报告投递幂等表；管理员可手动同步并查看同步状态。日报按北京时间前一天汇总充值算力点、其他算力点增加、模型消费和各渠道/模型的原始 quota；渠道当天 quota 达到阈值时只发送一次告警。
- [ ] 用脱敏或隔离 new-api 渠道验证根地址 `/api/log/token`、Authorization 认证、分页上限、同一日志重复同步、跨天统计、Webhook 成功/失败重试及阈值告警去重；确认 `quota` 不被误显示为货币。

仅保留尚待人工、实际部署、真实供应商或设备环境验收的事项。隔离组件、受控上游及历史分支烟测不等同于当前生产验收；未实现功能见 [TODO](todo.md)。

## 已登录用户首页与登录页分流（待验收）

- `/`：账号确认后直接进入登录后首页，确认期间只显示加载态；本地 token 存在但 `/api/auth/me` 返回 500／502 等非 401 时，显示“暂时无法确认登录状态”和重试，不再落到访客页并弹登录框；401 才清除登录并进入访客页。`/login`：已登录用户按 `redirect`（只接受站内路径）跳转，确认期间不显示表单；`/api/auth/me` 非 401 失败时仍显示表单。
- Chromium（`next dev`，模拟 `/api/auth/me`）已验证，并用 30ms 记录页面状态确认无访客页闪现：200 进入登录后首页；500、502 显示重试，重试仍失败时保留该状态，恢复后进入登录后首页；401 与无 token 进入访客页；`/login`、`/login?redirect=/showcase` 跳转正确，`redirect=//evil.example` 回到首页；退出登录回到访客页，其他标签页登录后当前页跟随进入登录后首页。
- [ ] 用真实账号验收：登录后刷新、关闭浏览器再打开、token 过期、后端重启期间打开首页。
- 恢复 `2367e53` 误删的 `GET /api/auth/me`、`GET /api/settings` 路由注册（handler 未变）；路由表已确认两条路由均存在。
- 10.0.11.6 部署后已用真实 token 直连验证 `/api/auth/me` 返回 200 及当前用户，`/api/settings` 返回 200。
- [ ] 浏览器登录后刷新能恢复会话。

## 登录后首页（待验收）

- 登录后的 `/` 按根目录 `DESIGN-migoo2.md`、`DESIGN-migoo2.png` 改版：主区铺星空循环视频并叠 30% 黑；左侧导航固定深色，当前项 `#2F384B` 底配 `#63A5FF` 文字；账户信息浮在主区右上角。内容列最宽 1052px，依次为 42px 居中标题、135×240 七项竖版入口卡（画布、3D 导演工作台、全景空间、生图工作台、视频工作台、交互图解、创作工作台）、最近画布（含新建画布）、作品演示与技法补充瀑布流；画布助手固定在主区底部，宽 800px，底部渐变遮罩和一行提示，内容底部按输入框实际高度留白。首页固定深色，输入框及其下拉面板用局部深色范围，不改变已保存的主题，其他页面仍跟随主题。
- 首页七项入口改用 `docs/pic` 新素材：`2.jpg`→画布，`7.png`→3D 导演工作台，`6.png`→全景空间，`1.jpg`→生图工作台，`4.png`→视频工作台，`3.png`→交互图解，`5.png`→创作工作台。`8.png` 是带较多标题字的杂志人像封面，与生图人像重复，留作备用。先裁掉黑色外框／无效边缘，再按主体位置裁成 320×480 WebP（quality 76）；七张共 151,822 字节，约 148.3 KiB，不直接请求原始 JPG／PNG。
- 两套首页保留相同素材映射，亮图用较深底部文字遮罩，暗图减弱遮罩；上部 55% 保留原画明暗。图片 URL 加入内容哈希作为缓存标识，避免换图后仍显示浏览器旧缓存；素材更新时需同步更新标识。
- [ ] 验收首页七张入口卡的图片显示、裁切、标签可读性，以及手机横向滚动和点击路由。
- Chromium 已验证当前素材在访客首页及登录后首页正常解码，七张均为 320×480；桌面入口主体裁切与文字清晰，390px 登录后入口为 112×200，横滑能完整看到最后一项，无页面级横向溢出，最终首页场景无 pageerror。登录后视图使用隔离模拟会话；未运行生产构建或部署。
- 访客首页同样使用七张创作封面并去掉卡片图标；访客首页挂载时关闭遗留登录弹窗，CTA 与需要登录的操作仍由用户主动触发登录。
- 根布局继续使用现有 `SF Pro Display` / `SF Pro Text`、`PingFang SC`、`Microsoft YaHei` 系统字体回退栈；未添加字体下载，避免增加首屏字体资源。
- 最近画布下方为“作品演示”：优先展示作品演示接口的真实公开作品，保留封面、类型标记和原克隆流程；不足 20 项时使用真实技法库条目补齐。技法卡只懒加载缩略图，点击通过 `/techniques?id=...` 打开对应详情，不预加载视频。移除原 5 项功能演示、外部平台跳转和首页演示预览弹窗，删除不再使用的两张演示封面；访客页仍使用的画布能力封面保留。宽屏 5 列、中屏 3 列、手机 2 列。
- Chromium 已用隔离接口验证：2 件公开作品＋18 项技法、空列表＋20 项技法、20 件作品不再补充技法；接口失败时仍明确显示错误和重试入口，技法内容可见，重试恢复后回到作品优先。390px 无页面级横向溢出，技法卡能打开对应详情；场景无 pageerror。固定底部输入框会覆盖当前滚动位置下的内容，交互烟测先将目标卡片滚到输入框上方再点击；未修改其现有布局行为，未执行生产构建或部署。
- 工作区所有页面（首页、作品演示、生图、视频、图解、提示词、素材、工作流、素材库、Skill、画布列表）的顶部统一为右上角浮动账户条：去掉用户名和原 64px 整条白底头部，只保留可用算力点、主题切换、签到／验证、邀请和头像，用户名移到头像菜单内。手机宽度下隐藏奖励点数，380px 及以下只显示算力数字。Chromium 用 `next build --webpack` 静态产物和模拟接口验证：1440 宽 11 个页面无遮挡，1440／800／640／390／360／320 宽账户条完整、无横向溢出，浅色和深色背景正确。
- 作品演示、生图、视频三页在宽度不小于 1024px 时不再预留顶部 56px，内容上移：作品演示大标题区（214px）压缩为与账户条同一行的 56px 标题行，作品卡片从 390px 上移到 140px，副文案删除，“公开快照，不影响原作”移到发布按钮提示；生图、视频去掉顶部“刷新历史”整条，创作面板从 116px 上移到 12px，“刷新历史”按钮移到结果区工具栏，版本冲突提示显示在工具栏下方；结果区顶部留出 44px 避开账户条。Chromium 已验证 1440／1250／1100／1024／390 宽无遮挡、无溢出，侧边和底部布局正常，点击刷新确实请求历史接口，作品详情页不被遮挡。
- 其余工作区页面（画布列表、交互图解、提示词、我的素材、素材库、Skill、工作流、技法库）在宽度不小于 1024px 时也不再预留顶部 56px：页面标题与账户条合并为同一行 56px 吸顶标题行（标题 18px，右侧为账户条预留 340px，控件不被遮挡），删除标题下副文案；提示词页的分类和标签收进“筛选”浮层，标题行只保留搜索框和筛选按钮，选中后显示“清除筛选”；工作流页的分类、搜索和操作按钮与标题同排，空间不足时换行。窄屏仍在账户条下方显示标题行。Chromium 用静态产物和模拟接口验证：1440 宽 9 个页面标题中线均在 28px、与账户条最小间距 43px；1280／1100／1024 宽换行后无遮挡；390 宽无横向溢出；提示词筛选按分类、标签请求接口并可清除。
- 深色主题配色沿用 `DESIGN-migoo2.md`：页面底 `#1C1C1F`、卡片和浮层 `#262629`、选中项 `#2F384B`、焦点环 `#63A5FF`、正文纯白，次要文字 `#AFAFB0`（集中在 `web/src/lib/app-theme.ts`）；首页以外的深色工作区继续使用固定星空背景，吸顶标题行同步重绘。浅色工作区改为与画布共用的暖白体系：页面 `#f4f2ed`、面板 `#fbfaf7`、弱表面 `#e7e5df`，不添加星空。此前深色 11 页及提示词滚动无接缝验证保持原范围；本轮已在浅色技法库和实际画布预览核对颜色，未重新宣称所有页面生产验收通过。
- 访客首页和登录后首页加悬停动效（统一缓动 `cubic-bezier(.16,1,.3,1)`）：创作入口卡上浮 6px、加深阴影、边框变亮，卡内一团柔光跟随鼠标位置（`web/src/lib/pointer-glow.ts`），键盘聚焦时同样上浮并在卡片上部亮起；作品封面在卡内放大到 1.04、“查看／克隆”按钮随遮罩上滑；“新建画布”的加号旋转 90°，最近画布封面放大；“查看全部／查看更多”箭头右移 3px；页签、页脚、按钮颜色有过渡，按下时轻微缩小。位移只在支持悬停的设备生效，触屏不残留悬停状态；系统减少动态效果时取消全部位移与缩放，只保留颜色变化。Chromium（真实指针悬停）已验证两页各项计算值、键盘聚焦和减少动态效果。
- [ ] 实机确认星空静态图在高分屏和超宽屏上的清晰度，以及生图、视频页卡片间隙中透出星空的观感。
- [ ] 用真实账号触发历史版本冲突，确认生图、视频结果区工具栏下方的提示和“刷新历史”流程（丢弃草稿确认、刷新后可继续生成）。
- [ ] 用真实账号和后端验收：克隆作品、新建画布、最近画布封面、助手提交创建画布、图片／视频／音频上传、素材选择、语音、Skill、模型选择及各参数面板；手机端输入框高度和软键盘；Migoo 背景视频的使用授权；入口卡真实封面素材。

## 未登录访客品牌首页（待验收）

- `/` 对未登录访客按根目录 `DESIGN-migoo.md` 与 `DESIGN-migoo.png` 还原 Migoo AI Video Generator 落地页：76px 吸顶头部（滚动后 75% 黑底＋15px 模糊；Logo、白色胶囊“开始创作”）→ 1080px 首屏星空循环视频＋底部黑色渐隐、72px 居中标题、800px 宽画布助手输入框、7 张 180×320 竖版入口卡 → 左侧三项页签＋右侧 16px 圆角面板的画布能力区 → 公开作品分类页签、5 列 9:16 卡片（悬停出现白色“查看”）、“查看更多” → 圆点分隔页脚与版权。页面不展示开源协议、GitHub 入口和底部产品说明。
- 首屏背景视频取自 Migoo 页面的原始 mp4，去掉音轨后转成 `public/visitor-home/hero-galaxy.webm`（约 0.5 MB，优先播放）、`hero-galaxy.mp4`（约 1.1 MB，回退）和首帧海报 `hero-galaxy.webp`；系统开启减少动态效果时只显示海报。页头默认使用 ZnMo 透明图标与名称；`legacy` 构建保留原 `logo-filled.png` 和“枕墨”名称，不增加圆形白底。
- 输入框复用登录后首页的 `CanvasAssistantComposer`（home 变体），显示文本模型、素材、语音、Skill、图片／视频参数、自动提交和推理开关；访客发送、上传、选素材、粘贴图片及选择模型均打开登录弹窗，参数切换只保存在本页。提示词状态在 `use-visitor-draft-store`，登录后带入工作区首页画布助手。入口卡链接已有路由，受保护页面仍由布局触发登录。公开作品读取 `GET /api/showcase` 并按类型切换，空数据和加载失败分别显示空状态与重试。
- Chromium 已验证 1440×900 与 390×844：背景视频实际播放（WebM，静音循环）；头部滚动后变为 75% 黑底并模糊；画布能力页签可切换面板；模拟 10 条公开作品时卡片网格和悬停“查看”正常；手机端无横向溢出；提示词回车后弹出登录框且输入保留。本机 Go 后端未运行，公开作品为模拟数据。
- [ ] 部署后验收：背景视频在 iOS Safari 及低速网络下的自动播放和海报；Migoo 背景视频的使用授权；提示词→登录（含注册）→工作区首页带入原文；7 个入口跳转；真实公开作品的分类、视频封面和详情；画布助手演示视频（jsDelivr）在国内网络的加载；移动端入口卡横滑和软键盘。

## 右侧登录浮窗与登录页（待验收）

- 登录使用贴右全高、直角的半透明毛玻璃 Drawer：上下及右边均为 0，无标题栏、无整页遮罩；主题表面以 76% 不透明度混合，并使用 24px 背景模糊。桌面在 Agent 输入框右侧剩余宽度不少于 300px 时，将登录栏左边缘对齐该输入框右边缘；否则回退到不超过 390px 的可用面板宽度，手机可占满视口。表单独立滚动，背景页面仍可操作；保留可访问名称、右上角关闭按钮及 Escape，关闭焦点陷阱。
- 原背景插画、宣传标语和居中滑入样式保持移除；浮窗内部卡片背景透明，不遮住毛玻璃效果。独立 `/login` 继续复用紧凑无插画表单与原重定向逻辑。登录、注册、邀请码及提交业务逻辑不变，表单名称和图标由当前构建品牌决定。
- Chromium 开发预览已验证：ZnMo 默认主题下，1440×900 登录栏左边缘为 1120px，与 Agent 输入框右边缘差值 0px，宽 320px、全高 900px、圆角 0；390×844 占满视口，320×480 注册表单可滚到提交按钮，无页面横向溢出。深／浅主题均为 76% 半透明表面与 24px 模糊；后加载 `.ant-btn { position: relative }` 时关闭按钮仍为 absolute，Escape 可关闭。接口为隔离模拟，未执行生产构建或部署。
- [ ] 部署后用真实账号验收登录／注册、邀请码与重定向；检查 iOS／Android 软键盘弹出后的表单滚动和提交按钮可见性。

## 访客页脚联系我们（待验收）

- 访客首页页脚新增截图风格的两层信息：政策／内容标签行、项目与站点链接行；“联系我们”按钮打开二维码弹窗。二维码复用管理员推广配置中的 `contactQRCodeUrl`，访客读取单独的公开 `GET /api/contact`，只返回二维码 URL，不暴露推广奖励、充值、短信或账号数据。
- 当前已有推广中心中的二维码位置保持不变；管理员仍在「推广体系」填写 HTTPS 二维码图片地址，用户推广中心仍显示原“联系我们”卡片。政策文案目前作为未建立独立法律页面的非交互标签，未伪造法律路由；备案／公司主体未从项目资料确认，因此未硬编码截图中的主体和 ICP 信息。
- 已验证公开路由测试、二维码 URL 校验测试、访客页脚显示、未配置时弹窗空状态和移动端页脚布局；真实后端读取已配置二维码、二维码图片可公开访问性和实际生产法律文案仍需部署验收。
- [ ] 管理员保存真实 HTTPS 联系二维码后，用未登录浏览器刷新首页，确认“联系我们”弹窗展示真实二维码；确认管理员推广中心和用户推广中心仍显示同一配置；补齐并审核真实隐私政策、用户协议、版权、免责声明、内容政策和主体备案后再将页脚标签改为正式链接。

## ZnMo 品牌与画布命名（可选旧品牌，待验收）

- 默认显示名称为 ZnMo，根目录实际素材为 `logo-1.png` 与 `name.png`：图标裁掉大留白，仅将连通边缘的黑底转为透明，保留内部明暗；文字标识去白底并按原比例裁切。页面使用 `public/brand/znmo/` 的小尺寸资源，默认图标为 128×128 WebP，文字标识为 512×116 WebP；浏览器图标另有 32px PNG、180px Apple 图标及多尺寸 ICO。首页、登录、后台、加载组件和画布 Agent 使用统一 `BRAND` 配置；登录后侧栏用单张文字标识替代原图标＋文字组合，并使用 contain 避免拉伸。
- 管理后台底部入口“前往画布”改为“返回首页”并指向 `/`；作品详情页的返回入口改为“返回首页”。
- `NEXT_PUBLIC_BRAND=legacy` 在前端构建时选择原“枕墨”品牌；未设置或设为 `znmo` 使用 ZnMo。配置贯通 Next、根目录 Docker build arg 与两个 Compose 文件；已构建静态站点不能靠运行时环境变量切换。开发命令与边界见[本地开发](../backend/local-development.md#前端品牌选择)。浏览器 `/favicon.ico` 静态导出路由也选择同一品牌，避免保留旧特殊文件覆盖新图标。
- 新建项目默认名称由“墨境”改为“画布”，导航、列表、搜索、菜单、发布和克隆文案统一由“我的墨集”改为“我的画布”；不修改历史画布标题、认证接口、业务路由或账号缓存键。
- Chromium 已验证两种环境：默认页面 title 为 ZnMo、favicon 指向新资源；旧品牌页面 title／页头／登录为“枕墨”，favicon 指向旧资源；两个环境的 `/favicon.ico` 均为 200，字节分别匹配所选 ICO。登录后新文字标识以 contain 显示；实际画布收起 Agent 图标使用新 WebP，四角 Alpha 为 0、按钮无底色。通过隔离接口点击新建画布，提交标题为“画布 1”。设计检测器无发现；未运行生产构建、Docker 构建或真实业务写入。
- [ ] 部署后冷刷新浏览器标签页图标，分别验收默认／旧品牌完整静态产物；复核全站加载动画、浅深主题及 Safari 透明边缘；真实账号从侧栏、列表和画布详情新建时均使用“画布”，已有项目标题不变。

## 渐进式图片与视频封面（待验收）

- 服务端缩略图增加 `32` 尺寸，现有缩略图 worker 生成 `32 / 160 / 640 / 1600` 四级 JPEG；新增 `cmd/storage-thumbnail-backfill`，从已有 `160.jpg` 原子回填 `32.jpg`，本机已回填 `data/media-thumbnails` 中 50 个缓存目录。
- 前端新增 `ProgressiveImage`，服务端媒体并行请求 32px 低清图和高清图，低清图先显示并模糊铺底，高清图加载后淡入；非服务端媒体退化为原有单图。画布图片节点、视频首帧和视频序列封面已接入；生图工作台新结果与历史卡片使用保留放大预览的渐进图片组件，视频工作台当前结果和历史记录播放器请求服务端 640px 首帧 poster。视频本体仍按用户播放操作加载。
- 已验证缩略图渲染、首帧和四级尺寸：`go test ./service -run Thumbnail`、`go test ./handler -run Thumbnail`、回填程序测试通过；临时 160×90 图片回填为 32×18；前端相关 TypeScript 检查无新增错误，首页 Chromium 冷刷新无运行时错误。
- 本轮工作台结果预览接入仍待浏览器验收：检查生图新结果／历史图 32px 到 640px 过渡与放大预览，视频新结果／历史视频首帧 poster、播放切换、票据续期及无服务端存储时的退化行为。
- 生图和视频历史卡片选择框保留原有悬停显隐行为，调整未选中、悬停及选中配色以匹配工作区明暗主题；生图当前结果和历史首图均新增放大按钮，图片点击仍可打开原图预览。
- [ ] 登录后在真实画布和工作台中验证图片节点、服务端视频首帧、视频播放切换、批量节点、缩放和刷新恢复；检查生图当前结果及历史卡片的 32px 低清图先显示、640px 图淡入、放大按钮和图片点击均打开原图且能关闭，视频当前结果及历史记录加载服务端首帧 poster，历史选择框浅深主题配色与悬停行为、访问票据续期、缩略图失败退化及 `prefers-reduced-motion`。
## Logo 与画布 Agent 入口（待验收）

- 默认 ZnMo 构建使用由 `logo-1.png` 裁切并清除外围黑底的透明小图；画布 Agent 收起按钮及图标从 56px 缩为 48×48，略小于 56px 工具栏，保留透明底、主题适配和点击行为。`legacy` 构建保留由原 `logo.png` 生成的多尺寸 PNG 与独立 `assistant-logo.png`。Chromium 实测工具栏 56px、按钮和图标 48px，展开／收起可用；390px 画布无页面级横向溢出。
- [ ] 检查首页、登录、后台、侧栏、缺图占位及 Agent 入口的浅色／深色显示；确认透明边缘无白底或灰边，Agent 入口键盘聚焦与点击正常。

## 画布生图提示词类型助手（待验收）

 - 生图节点提供独立的按类型“美化提示词”菜单和“提示词助手”按钮；美化菜单直接读取当前 prompt、上游文字／属性与参考图，附加所选类型规则并直接优化回写，不打开助手弹窗。助手只负责字段生成、蓝图／规则设置与应用，按原方式打开。
 - 助手支持导入角色／道具版式蓝图，以及默认开启、可关闭并随节点保存的类型规则。
- [修复] 美化提示词使用流式接口最终累计结果一次性回写，避免每个增量片段再次累加造成 prompt 重复。
 - [ ] 人工确认四类菜单直接优化并保存、无弹窗打断、独立助手入口仍可填写，以及失败时原 prompt 保留；验证俯视布局仍要求关联场景基准图。


## 全站 Logo 加载动画（待验收）

- 复用 `LogoLoader`，使用当前构建品牌的图标做由下向上显现循环，默认 ZnMo、旧品牌为枕墨；覆盖提示词美化遮罩、按钮加载、图片／视频／工作流／Agent／画布媒体任务及 Ant Design 全局 Spin 指示器，明暗主题按品牌图像的原始颜色选择反色。
- `prefers-reduced-motion: reduce` 下停止动画并保持完整 Logo 显示；保留原有加载文案、进度和错误状态。
- [ ] 在浅色／深色主题和窄屏下验收 Logo 对比度、加载层覆盖范围、按钮尺寸与布局；启用系统减少动态效果后确认不再运动，检查提示词美化、图片／视频生成及 Agent 运行状态。

## React 运行时兼容（待部署验收）

- 应用根 Provider 初始化 React 全局兼容入口，覆盖 Ant Design 旧版模块在画布生产 chunk 中的裸 `React.createElement` 调用。
- [ ] 部署后打开画布并进入图片提示词菜单，确认控制台不再出现 `React is not defined`。

## AI 上游声明失败日志（待部署验收）

- AI 上游以 HTTP 200 返回、但响应正文声明调用失败时，服务端现在退款并记录 AI 调用日志，保留响应状态、错误正文及失败原因；覆盖图像策略拒绝响应。
- [ ] 部署后用受控的 HTTP 200 错误响应确认 `/admin/ai-logs` 可查到完整脱敏拒绝原因；不触发真实收费图像生成。

## 公开作品媒体按需加载（未部署）

- 公开只读画布图片请求作品专属 640px JPEG 缩略图，不读取画布编辑器私有媒体票据；视频使用服务端缩略图作海报并设置 `preload="none"`，点击播放后才请求视频内容。匿名缩略图入口逐次核验活跃作品与文件成员关系；缺少衍生图时排队生成并返回 `202`，前端最多重试 30 秒，不回退发送原图。
- [ ] 更新后验收公开作品详情中的多图缩略图、视频海报、点击播放、下架后缩略图立即失效，以及后台生成中的缩略图最终显示；确认编辑画布仍保留原有缩略图和视频按需播放行为。


## 作品演示展开查看（未部署）

- 打开作品详情后，预览区右上角提供“展开画布／还原视图”；展开隐藏工作区侧栏、账户头部及作品说明，画布铺满窗口，保留标题和还原入口。展开状态写入当前作品 URL，刷新可恢复，返回列表恢复工作区导航。
- 展开与还原复用同一画布组件；本地 Next.js／Chromium 使用真实公开作品验证桌面深色、手机浅色布局、导航隐藏与恢复、手动缩放保留及画布 DOM 不重新挂载，展开链接可直接加载。未执行生产构建或部署。
- [ ] 部署后复核桌面／手机、浅色／深色主题下的展开和还原，以及真实图片、视频播放位置在切换时保持；确认作品下架或读取失败仍可重试、返回列表。

## Agent 一句话语音识别（待真实服务验收）

- 首页与画布输入改走已登录的同源 `GET /api/v1/voice-input` WebSocket，由 Go 代理火山豆包语音 V3 单向流式 ASR（`/api/v3/sauc/bigmodel_nostream`）；录音期间只缓存 16 kHz 单声道 PCM16，停止后按官方二进制协议提交并只返回最终识别结果。新版控制台配置 `VOLCENGINE_ASR_API_KEY` 和 `VOLCENGINE_ASR_RESOURCE_ID`，例如 `volc.seedasr.sauc.duration`。
- 点击开始录音、再次点击停止，停止后将最终文字追加到最新输入；不显示中间识别结果，断线／错误不提交不完整结果，单次最长两分钟。新版响应读取 `result.text`，音频包按无序列化 gzip 格式发送。
- Docker Ansible Nginx 模板补充 WebSocket Upgrade；其他部署／本地代理同样需转发 Upgrade／Connection，Next 静态页面本身不代理连接。
- [ ] 用真实新版控制台 API Key、Resource ID 验收鉴权、音频格式、最终结果和费用；不能将代码接入视为真实供应商验收。
- [ ] HTTPS／localhost 实测首页和画布的授权、录音缓存、停止后识别、输入编辑后回填、连接取消、超时断线、离开页面和未登录访问。

## Anatomy 结构校验与项目 API 修复（未部署）

- 修复场景校验顺序：先在占位符仍存在时校验每个 data-scene、SVG 和组件引用，再内嵌图片；支持 SVG href 与 xlink:href，避免重复报告“缺少场景”。
- 注册 POST /api/v1/anatomy/projects 保存路由；未登录请求仍应返回 401，已登录创建和更新需在部署环境实测。
- [ ] 部署后验证真实浏览器的场景生成、check_artifact 修复闭环、项目创建、项目更新和重新打开。

## Anatomy 场景组件组装与中断续作（未部署）

- 先确定 1–8 个场景，再拆出 2–16 个可独立生图的组件，每个场景至少由 2 个组件组成；拒绝把整幅场景或多物体合成图当作单个组件。组件图按孤立白底单物体生成，可跨场景复用。
- 每个场景必须在自己的 `data-scene` 容器内，通过 SVG `<image xlink:href="anatomy-entity:ID">` 定位组装该场景全部组件；只平铺 `img` 或仅含无关 SVG（例如进度线）将无法通过检查。
- 文本模型请求失败时，同一轮、同一断点内最多尝试 5 次，进度中显示重试次数；图片请求仍不自动重试。
- 制作失败或停止后，再次发送会携带最近断点继续，复用原需求、制作历史、已规划场景／组件和已生成配图，新输入只作为补充说明；“新对话”或切换项目才重新开始。每张组件图完成后立即写入断点，只补齐缺失配图；完成后断点标记为已完成。
- 已运行 `go test ./service/ -run Anatomy`，覆盖场景至少 2 个组件、合成整图被拒、平铺 img 未通过 SVG 组装检查，以及模型瞬时失败在同一轮内重试；前端 TypeScript 检查中 anatomy 相关文件没有新增错误。未执行真实模型、生图、浏览器或部署验证。
- [ ] 部署后用真实模型复核场景拆分质量、组件图是否确为孤立单物体、SVG 组装的位置和遮挡，以及中断后续作不重复生成已有组件图。

## 管理员后台入口（未部署）

- 管理员账号的右上角账户菜单新增“管理后台”，普通用户不显示；点击进入 `/admin`，由后台首页跳转到 `/admin/users`，可继续进入“系统设置”。本机完整登录菜单和线上部署后的缓存更新仍需人工复核。

## 用户算力点明细（未部署）

- 用户可从账户菜单打开分页账本；服务端依据当前会话限定用户范围，显示总余额变动、冻结变化、两类余额快照、说明和时间。部署后需验收模型消费、失败释放、充值兑换和奖励流水在正确账号下显示，及账号切换后无数据串用。

## 推广、手机签到与代理转币（未部署）

- 用户注册可填写邀请码或从 `/login?invite=…` 带入；注册成功在同一事务中按后台配置的注册奖励发积分，邀请码绑定关系并增加邀请人数。新用户首次手机验证成功时按后台配置获得手机验证奖励，受邀用户同时给邀请人发后台配置的邀请奖励；验证失败或重复验证不发重复奖励。奖励配置范围为 0 至 10 亿点，0 点时不生成空流水。初始邀请奖励 100、签到奖励 10、注册奖励 5、手机验证奖励 5、默认代理返佣 10%。邀请码仅注册时绑定；登录和管理员资料保存保留推荐关系及人数。
- 每日签到和申请代理要求先验证大陆手机号；签到按北京时间每天一次。阿里云官方 SDK 发送六位验证码，模板变量为 `code`；账号与手机号同时限制 60 秒一次、每日 10 次，5 分钟有效、最多错 5 次，发送成功才激活，一次消费，已绑定手机不能自行换绑。
- 管理员审核代理申请并核定比例；通过后可查看自己邀请的有效直属客户与返佣记录，把自己的可用积分转给直属客户。转币不能动用冻结积分，代理／客户／金额绑定同一操作编号，双边余额和流水原子更新；客户端成功后刷新真实余额。
- 后台每批生成 1–1000 张充值卡，48 位随机明文仅返回一次供下载／复制并导入链动小铺对应商品库存；站内兑换原子消费卡密、增加积分并按直属代理核定比例向下取整返积分，不提供现金提现。管理员可配置四个商品档位的积分面额和 HTTPS 链接，用户充值页读取已保存档位；购买后需复制卡密并回本站兑换，支付不会自动入账。需先生成对应面额卡密并导入商品库存后才能售卖。
- 用户充值区逐档展示商品 URL 的二维码，并提供“手机直接购买”链接；二维码和跳转链接均指向管理后台保存的同一商品地址。购买后仍需取回卡密并回本站兑换；需在电脑扫码及手机点击场景下验收商品页打开。
- 管理员可在推广配置中填写联系二维码的 HTTPS 图片地址；用户推广页在配置后展示二维码，图片托管与公开访问性需部署后确认。
- 管理后台「推广体系 → 生成卡密」现可查询卡密库存，按批次/记录 ID 搜索、按未兑换/已兑换筛选并分页显示面额、批次、兑换用户及时间；生成后自动刷新库存。仅保存哈希的卡密明文无法从列表恢复；需部署后核对真实库存及列表分页。
- 隔离 PostgreSQL 回归覆盖注册奖励与用户创建同事务；正确手机验证后本人 5 点奖励、邀请人配置奖励和手机号绑定同事务提交；无效验证码不发奖、重复验证不重复发放、奖励流水写入失败时回滚本次验证奖励与绑定。
- `repository/service/router` 推广及账本定向回归使用隔离 schema 验证并发幂等、余额溢出、权限、比例快照和后段流水失败回滚；本次二维码 UI 仍需部署验收。未访问原业务数据库／对象存储，未部署或进行真实平台收款。
- 管理后台可分别配置注册奖励和首次手机验证奖励；注册奖励与用户创建原子入账，手机验证奖励与手机号绑定及邀请奖励原子入账。用户推广页展示实际配置数值；发送验证码成功后显示 60 秒重发倒计时，切换账号清空倒计时。
- 短信发送失败时服务端新增阿里云错误码、请求 ID 与 SDK HTTP 状态诊断；不记录手机号、验证码、密钥或 SDK 原始错误串。真实发送仍需部署后重试并根据此日志查明平台拒绝原因。
- 推广后台可在原 Dysmsapi 与 Dypnsapi 间切换；两套签名／模板分别保存并共用 AccessKey。Dypnsapi 使用号码认证服务的 `SendSmsVerifyCode`，固定国内 endpoint `dypnsapi.aliyuncs.com`；验证码仍由本站生成、限流、保存哈希和校验，不调用供应商核验接口。
- Dypnsapi 发送响应由 OpenAPI 客户端返回 `{ body: { Code, Message, RequestId } }`；本站现按该结构读取 `Code=OK`，成功后保留并激活本站验证码，避免已送达但错误清除验证码。通过嵌套响应回归用例；部署后仍需对 Dypnsapi 实际发送与校验做验收。
- [ ] 在号码认证控制台开通短信认证并配置成对的系统赠送签名／模板、购买或确认套餐可用；再选 Dypnsapi 保存并实测发送、控制台记录和本站验证码校验。普通 Dysmsapi 模板不能用于此服务，切换回 Dysmsapi 后应继续使用原保存配置。
- [ ] 填入真实阿里云 AccessKey、短信签名与 `code` 模板，验收成功发送、供应商拒绝／超时、每日时区边界及真实手机接收；不把受控验证码消费当作真实发送验收。
- [ ] 分别生成四档充值卡并导入对应链动小铺商品，验收真实购买、自动发卡、站内兑换和代理返积分；确认卡密单次使用、跨账号重用失败。平台支付回调自动到账仍待官方协议和签名规则。
- [ ] 配套更新后复核注册分享链接、跨账号切换、签到、代理驳回重申／审核比例、客户分页和转币失败保留原余额，并覆盖真实移动设备及浏览器。
- [ ] 部署后由管理员修改四档面额和商品链接并保存，确认用户充值页只展示保存后的档位；覆盖空链接、非 HTTPS、重复面额拒绝及原设置保留。


## Agent 语音输入（未部署）

- 首页 Agent 与画布 Agent 共用输入组件，新增麦克风按钮，调用浏览器 Web Speech API 进行简体中文连续语音识别；识别文本追加到现有提示词，点击可停止，组件卸载时停止识别。麦克风拒绝、识别失败和浏览器不支持时显示提示。
- 当前使用浏览器语音识别服务，不是火山引擎全双工实时语音接入；识别能力、数据处理位置与可用性由浏览器实现及环境决定。
- [ ] 在支持的 Chrome／Edge 中验收麦克风授权、连续识别、文本追加与手动停止；检查拒绝权限、无语音、切页卸载、HTTPS／localhost、安全限制及其他浏览器不支持提示。用户明确要火山全双工时，再另行接入服务端安全凭证、实时 WebSocket 会话和流式收发。

## 视频编号与合成顺序（未部署）

- 所有普通视频节点显示可编辑的正整数编号；未保存编号按画布节点顺序从 1 开始补齐。输入与已有视频相同的编号时，后续重复视频依次递增，保证画布内编号唯一。
- 视频合成节点按连接视频的编号从小到大展示和提交合成，不再依赖连线先后或手动上移／下移；开始合成及等待自动合成使用同一排序规则。
- [ ] 在实际画布验证新增、导入、生成、分镜和合成输出视频的编号；重点复核重复编号连续顺延、刷新保存、断开／重连和不同编号顺序的真实合成结果。

## 视频节点播放与尾帧截取（未部署）

- 视频节点从初次渲染就保留受控 video 元素，首次点击播放可直接使用同一元素加载并播放，不再因首次点击只创建播放器而丢失用户播放动作；海报仍优先显示，取消选中仍暂停，放大预览路径不变。
- 首帧、尾帧和当前帧优先复用节点已加载的视频元素及其现有媒体请求，截取后恢复原播放位置和播放状态；输出改为高质量 JPEG，减少全分辨率 PNG 编码和上传耗时。节点视频尚未加载时仍使用原独立读取回退。
- 修复未选中视频直接点播放被立即暂停：未选中控件的左键按下先交由节点选中逻辑处理，已选中时仍阻止冒泡并保留播放器焦点。中央播放、底部播放／暂停、重试播放共用此路径，普通视频及合成视频均适用；取消选中仍暂停，不改 Nginx、媒体鉴权或加载／续签机制。
- Chromium 实际运行完整 CanvasClientPage、CanvasNode 和受控播放器，使用真实 H.264／AAC 视频与隔离 HTTP。修复前记录到未选中的 `playing → pause`、时间停在 0；修复后首次点击选中并推进至 0.374 秒。已验证已缓冲暂停／恢复保持同一 video DOM、点击其他节点暂停、未选中底部播放恢复、空格暂停／恢复、合成视频首次播放及 HTTP 503 后取消选中再点击重试。
- 390×844 下通过 Chromium 原生 `pointerType=touch` 点击验证首次播放和暂停／恢复，无页面脚本异常；工具未完整启用移动设备仿真，不等同于真实 iOS／Android 或 Safari 验收。证据见 `.deploy-artifacts/video-playback-verification/`；未连接真实账号／私有存储，未执行收费生成、完整 Next 生产构建或部署。
- [ ] 更新实际站点前端后，复核未选中／已选中普通及合成视频、重试、暂停与续签、真实音轨和触屏；继续覆盖 Safari／Firefox、iOS／Android。

## 视频下载速度（未部署）

- 普通视频和合成视频下载改用浏览器原生直链下载，不再先通过 JavaScript 将完整 MP4 读取为 Blob 后才开始保存；图片和音频继续使用原有 Blob 下载路径。
- [ ] 更新实际站点后复核私有视频票据、普通视频／合成视频、不同浏览器的下载进度和文件可播放性；若上游未返回附件响应头，再补视频下载代理或回退策略。

## 助手扁平入口与会话头部（未部署）

- 助手入口为带品牌 Logo 的扁平圆形按钮，去掉渐变、阴影和 hover 放大。初次展开为浮动卡片，之后通过本地简单配置 `canvas:assistant:docked:v1` 记住浮动／右侧停靠；最小化重开和页面刷新后再次打开均恢复上次模式，不保存业务数据，也不承诺记住拖动位置。
- 标题显示当前会话，右侧固定“新会话／历史／停靠在右侧／最小化”，历史批量删除放在列表内。浮动卡片默认高度增加到 800px，并受画布可用高度限制；仅头部非按钮区可拖动，约束在画布内，停靠和编辑输入时不拖动，继续支持拖宽、明暗主题及草稿恢复。
- Chromium 运行真实助手／工具栏／CanvasSurface 组件、hooks 与生成样式，验证新会话、历史恢复、删除确认取消、最小化后非空草稿恢复、390→450px 拖宽、停靠不重建 DOM，以及桌面浅色／窄屏深色。390×844 和 390×568 下四按钮均可点击、无横向溢出，浮动卡片与工具栏间距 36px；修正后的运行无页面脚本异常。
- 本轮 Chromium 运行真实助手、模型选择器、编辑器、CanvasSurface 和生成样式，验证两种模式的本地保存、最小化／刷新重开、头部移动及边界、视口缩小后仍可见、停靠／编辑不误拖和非空草稿恢复。桌面浮动内容高度为 776px；390×844、390×568 均可操作。画布项目编辑区移除内外聚焦亮边，AntD 输入框聚焦前后边框一致，保留按钮键盘焦点和错误／警告边框；首页编辑器的原聚焦样式不改。
- 模型菜单改为单行列表、选中标记及悬停／聚焦价格卡片；桌面侧向显示，窄屏向上避让，弹层使用当前主题。保留真实模型／渠道和后台定价，不伪造 VIP／新模型标签，不把百万 Token 改写成万 Token。验证键盘选择、一次只显示一张价格卡、未定价与零价区别，以及文本输入／输出／缓存和图片／视频／音频单位；390px 下卡片不越界。
- 以上使用隔离 UI 数据，业务 API 明确不可用，不代表真实账号／会话／计费联调通过；未执行完整 Next 生产构建、收费请求或远程部署。新证据见 `.deploy-artifacts/assistant-preferences-verification/`，早期头部证据仍在 `.deploy-artifacts/assistant-header-verification/`。
- [ ] 配套更新后，在真实画布复核会话持久化、跨项目／账号切换、素材引用、审批与停止，以及触屏键盘和 Safari／Firefox 布局；不把本次组件验证当作线上验收。

- [修复] 画布 Agent 浮动面板层级低于画布顶部用户菜单，展开后用户菜单保持可见、可点击；仍保留 Agent 面板的浮动与停靠行为。
- [ ] 在桌面与窄屏真实画布中展开 Agent，确认顶部用户菜单、账户下拉、主题切换和快捷键入口不被面板遮挡。

## 助手 Logo 居中与精简图片工具栏（未部署）

- 助手入口使用单独裁去不对称留白的品牌图，不修改全站原 Logo；保持明暗主题和扁平按钮样式。
- 已回退十六项快捷勾选、展开图标及本地偏好读写；Logo 居中修正保留。当前节点管理入口收进统一菜单，见下节，不恢复勾选配置。
- 此前已验证助手图片框与按钮中心偏移均为 0；原精简工具栏阶段的隔离组件证据见 `.deploy-artifacts/image-toolbar-verification/`，不代表当前统一菜单或线上验收。
- [ ] 配套更新后，在真实画布复核 Logo 观感，以及触屏和 Safari／Firefox。

## 节点统一记录与管理菜单（未部署）

- 图片的记录与管理独立收进“菜单”，不再单独铺开信息、存素材、删除按钮；图片处理“工具”仍保留原操作和全景限制。文本、视频、视频合成、音频、全景、配置、分组、导演台均提供“操作记录／信息／上传到素材／删除”。无内容及素材类型不支持的配置、分组、导演台禁用素材入口，不伪造图片素材；音频按音频类型保存，保留 MIME、时长与来源节点。
- 所有节点的记录复用服务端已有内容版本，仅展示当前节点实际创建、内容更新、删除等已保存变更；忽略其他节点改动、键顺序、拖动布局及运行进度，不宣称完整点击日志。图片额外保留最近 200 项图片处理记录、错误及原有重试／删除动作。记录按需读取、关闭销毁、重开刷新；非图片记录不额外请求图片操作列表，读取失败明确显示错误。
- Chromium 实际运行完整 CanvasClientPage、节点组件、真实 hooks／store／API 客户端，连接隔离 HTTP 数据：九种节点四项菜单及素材禁用边界通过；信息打开当前节点，文本四个内容版本仅显示自身两条变更，重开后读取失败不显示假空记录，图片处理记录入口保留。音频提交延迟期间素材数保持 0，服务端确认后成为 1；再次写入失败仍为 1。菜单删除空分组后其余八个节点及素材保留。图片“工具／菜单”互斥，桌面深色和 390×844 浅色菜单均完整可达、无横向溢出或页面脚本异常。
- 证据见 `.deploy-artifacts/node-management-verification/`。业务响应受控，未连接真实后端、数据库或存储，未执行收费生成、完整 Next 生产构建或部署。
- [ ] 配套更新后，在真实账号复核历史数据、跨项目／账号切换、全部可存素材类型、空节点及全景限制、删除与图片重试，以及触屏、Safari／Firefox。


## 画布媒体复用、助手卡片与节点工具（已部署，待完整验收）

- 受控媒体按文件 ID 与登录会话保持身份，同文件票据 URL 变化不再重置解析状态；普通模型配置保存移除无关的存储配置缓存清理。保留账号隔离、到期续签、缩略图档位和真实权限失败，不改为公开缓存或用旧数据兜底。
- 已部署旧版的助手入口为底部创作工具栏右侧带品牌 Logo 的圆球；面板采用四周留白、圆角和细边框，支持拖宽、历史、素材、Skill、审批与停止。收起动画结束后才重新显示入口，重开恢复当前未提交输入；新的扁平入口与头部改动见前节，尚未部署。
- 已部署旧版图片顶部为“高清增强／工具／存素材／下载／信息”，操作按生成编辑、本地处理、图片操作、记录与管理分组；文字顶部为选择、复制、放大编辑和信息四图标。当前统一菜单方案见前节，尚未部署；保留全景限制、失败重试、上传云存储和既有信息弹窗，不恢复勾选／标签配置。
- 节点工具栏按实际画布 section 实测边界定位，靠顶改放节点下方；菜单挂载到不受 section 裁切、仍继承画布主题的 App 容器，支持溢出翻转及滚动。
- 已缓冲视频直接播放，不主动闪加载层；暂停／恢复保留 video DOM、画面与进度。真实等待提示延后 200ms，无进展超时独立监控 pending play，仍保留错误提示和显式重试。
- 已通过 30 项既有媒体缓存、受控媒体及音频消费定向回归。Chromium 实际运行画布组件与样式、连接独立 PostgreSQL／私有 MinIO 桶及现有 Go API 可执行文件：保存模型配置后媒体请求为 0；同会话刷新不重新签票，Nginx 预览返回 `304` 且响应体为 0 字节；同档位缩放和重挂载无新增媒体请求，跨档只请求预览。切账号后旧缓存不可用，另一账号读取原文件返回真实 `403` 且不显示旧图。
- 浏览器另验证明暗菜单、非空助手草稿重开、面板 390→449px 拖宽、文字信息、裁剪／操作记录入口、左上与右下边界及侧栏展开；390×844 下菜单完整可达，助手卡片四周各留 12px。真实慢网络下视频加载提示在 200ms 后出现、playing 后消失，缓冲恢复无闪层；暂停状态实际续签后保持同 DOM、时间与暂停状态。模拟不发 `waiting` 的 pending play 并推进单调时钟覆盖无进展超时，显式重试后原生视频实际播放。
- 早期组件烟测不覆盖新增版本索引契约；后续已按手动更新技能将完整生产静态前端与 API 源码同批部署到 `9adc47d03f681a479333`。真实账号改名落库、刷新恢复、返回重入、私有媒体解码／原生音视频播放和节点离屏回屏保留 DOM 已通过；全量类型检查、收费生成及下列边界仍未覆盖。
- [ ] 复核缩放选档、票据到期、权限失效与切账号；所有图片动作、全景限制、失败重试／上传云存储、视频未缓冲 seek／快速取消／播放中续签，以及真实 Agent 历史、引用、审批、停止和供应商生成。生产曾观察到未选中视频点击播放仍暂停，当前工作区修复与验收边界见前节，尚未部署。继续覆盖 Firefox／Safari、移动触屏和第三方样式后加载。

## 画布返回列表与图片操作按需查询（已部署，待边界验收）

- 图片高级工具的 `GET /api/v1/canvas/image-operations?projectId=…&limit=200` 用于读取最近操作、来源／参数、状态和结果，并对齐已提交任务的服务端投影，不创建新的生成任务。原页面在空闲时也每 3 秒无条件请求；现在仅有进行中的 `image-edit` 模型操作时继续轮询，查看操作记录时按需读取，完成／失败及离开画布后停止。纯本地切分不作为后台模型任务轮询，已有分页之外的加载中操作补查逻辑保留。
- 画布菜单“我的画布”改用 Next 支持的原生 History API 将地址切换到 `/canvas`，清除 `id` 并让 `useSearchParams` 切换列表，避免静态导出同路径导航复用旧地址；不硬刷新页面，保留后退／前进。
- 已用实际 Next 静态导出和隔离 HTTP API 复现旧导航写回带 `id` 地址；修复后空闲 6.5 秒图片操作请求为 0，菜单返回 `/canvas`、编辑器卸载、列表显示且 document 不变，后退／前进及重新打开项目通过。进行中任务在一次 `503` 后保留状态继续查询，完成后节点成功并解码结果图片，后续 6.5 秒无新增查询；已完成操作记录打开后读取一次并停止，进行中任务离开画布后 6.5 秒无新增查询。临时错误与终态不会自动重新提交收费任务。
- 生产静态构建沿用项目跳过完整 TypeScript 校验的配置；本批已连接真实 API／数据库／私有存储，Chromium 验证空闲 6.5 秒无图片操作请求、菜单返回 `/canvas` 并卸载编辑器、document 不变且可重新进入项目。未调用收费供应商，运行中任务完整矩阵仍待验证。
- [ ] 在实际部署中复核已有完成记录、运行中／失败／超出最近 200 条的操作、切换账号及项目、记录弹窗开关；覆盖浏览器后退／前进和重新进入其他项目，确认请求生命周期、节点和已保存内容一致。

## 当前工作区手动更新包（未部署）

- 已按 [canvas-manual-update Skill](../../.agents/skills/canvas-manual-update/SKILL.md) 重新生成 `.deploy-artifacts/manual-update/` 和 `.deploy-artifacts/manual-update.tar.gz`；来源为已推送 `newui` 提交 `a52418301e20d023f54f51854b5c24005caa76c3`，版本 `v0.5.5`，批次 `97f844f50990ba07f73e`。包包含当前 API 源码、生产静态前端、管理员账号菜单的“管理后台”入口及 Anatomy 功能；保留独立 `defaults.yml`、原目标清单、当前 Nginx 模板和 `UPDATE.txt`。
- 本地打包流程通过：API 源码归档 217 个成员、432202 字节，摘要 `1558c17a5e1f720ae517a984e4e91880027010b3e9f47ef554e1ea5935439431`；静态前端归档 464 个成员、5449381 字节，摘要 `f928e2b253c2a80c328b51cc3d35fb52a3ff8832e63286315b43275978479b45`。`SHA256SUMS`、归档路径安全检查及 `update.yml` 语法检查通过。
- GitHub 已推送到 `origin/newui`；未连接目标机、未构建远程 API 镜像、未执行升级，未触碰真实数据库、对象存储或收费供应商。更新前仍必须完成维护隔离、停写和数据库／对象／持久卷／配置一致备份，并在实际部署后验收登录、画布、后台、私有媒体和视频。

## 环境变量配置补齐

- 已补齐本地 `.env` 缺失的应用公开地址、媒体票据时效、视频参考输入格式、Redis 地址与慢查询阈值，原有配置字节保持不变；`.env.example` 显式列出当前 `config.Config` 读取的全部 25 项。真实 `config.Load()` 烟测和 dotenv 解析通过，未启动应用或访问业务数据库／存储；配置说明见[本地开发](../backend/local-development.md#1-准备环境变量)。
- [ ] 在实际环境继续复核 Redis 限频、浏览器与上游票据到期、视频参考输入及慢查询诊断；本地配置补齐不等于修改线上既有 app.env。生产 API 已重启并就绪，未验证外部供应商访问；`PUBLIC_BASE_URL` 必须为供应商可达的真实应用根地址。

## 图片节点高级功能（已部署，待完整验收）

六项工具及操作记录、任务投影、Flow CAS、来源和资产引用代码已配套部署；本节只记录尚未覆盖的真实操作及供应商验收，不再重复列为开发 TODO。实施方案与历史阶段证据已归档于[计划](../../.autohand/plans/finished/image-node-advanced-features-plan.md#7-实施进度与阶段验收)。

### 已完成的验证与范围

- Go 图片操作定向回归与前端 5 项行为回归通过。Chromium 验证选格导出像素、独立原图／蒙版、笔刷／橡皮擦、移动蒙版、默认模型切换、缺模型禁止提交、失败保留草稿，以及 390px 窄屏操作；未请求分割模型／ONNX／WASM 资源。
- 上述浏览器验证使用真实组件、受控提交回调和本地像素，未调用收费模型，不代表真实渠道或完整应用验收通过。此前隔离 API 启动受 Go 工具链内部错误阻塞；后续定向回归通过不能代替完整数据库／存储集成。

### 待验收清单

- [ ] **入口与默认模型**：在完整画布打开多角度、打光、九宫格、高清增强、元素编辑和宫格切分；仅打开面板／选择预设不发起收费。高清增强与元素编辑使用个人默认图片模型，未设置时继承系统默认；修改默认模型后显示／提交一致，无可用模型禁止提交，能力 JSON 为空不误拦截这两项操作。
- [ ] **多角度／打光**：用真实渠道生成不同机位及主光／补光结果，核对角度、FOV／distance、灯光方向／颜色和光照参考是否生效；原图不被覆盖，CSS 意图预览不作为实际效果。
- [ ] **九宫格**：确认生成一张同主体、多机位的 3×3 图，而非九张普通批量图；检查主体／场景一致性，并继续选格切分。
- [ ] **高清增强／逐片增强**：用现有图片渠道提交整图及多片增强，检查可解码的已托管结果和费用；同尺寸结果允许成功，不要求严格 2×／4×。某片失败保留其他已成功切片；坏图或仅成功文字明确失败，不用本地插值冒充产图。
- [ ] **手动元素编辑**：框选、笔刷及橡皮擦后分别执行修改／移动，确认提交独立同尺寸原图与原生 mask；检查目标位置、源位置补背景、未选区域保持程度及真实费用。不支持原生 mask 时明确失败，不静默换模型或整图重绘；失败保留选区与指令，不提供点选分割或识别模型下载。
- [ ] **宫格切分**：在完整画布用奇数尺寸／非正方形原图验证预设、自定义拖线、单格／Shift 多选；仅选中格生成对应 PNG、子节点和来源连线。上传或服务端确认失败不写入已保存节点／缓存，也不提示成功；刷新后恢复一致。
- [ ] **API 与恢复**：先验证独立数据库／schema 和独立桶，再验收创建／完成／失败／主动重试、关闭后重开及刷新恢复。重试沿用冻结模型、输入和 mask，保留失败事实，不后台重试或重复收费；409 不覆盖远端且不重放收费请求，删除的目标节点不复活。
- [ ] **账号与副本**：切换账号不串用节点、任务、缓存或媒体；源／mask／参考／结果拒绝跨账号访问。复制／导出／导入／版本恢复保留来源并重建必要 ID，不复用原任务控制权或重新发起收费操作。
- [ ] **引用与删除**：核对源图、标准 PNG、mask、参考、切片及结果的引用、项目用量和启动重建；删除节点／操作／项目不误删共用媒体，保留的失败记录仍可用冻结输入重试。清理仅按本轮隔离资源清单执行，不枚举既有桶。
- [ ] **完整界面与资源**：覆盖明暗主题、小屏、画布缩放和视口边缘，检查弹窗滚动、提交按钮可达、绘制／拖拽／滚轮不带动画布；关闭或重复操作后释放 Object URL／ImageBitmap。

现有 `gpt-image-2` 和共享渠道已有存储凭据，不再要求新增 Real-ESRGAN、独立超分或分割模型。当前代码部署与基础业务烟测不等于六项工具的真实供应商、完整 Next 交互和衍生媒体生命周期全部通过；用户确认测试通过后再更新正式功能说明。

## 43.255.159.8：上一批固定版本部署记录

- 上一批 `4095f1d92db2e76af5f25434603b07476566a8f1`／`5673b152ebe70b8364d8` 的生产部署及当时验收见[历史配套部署记录](deploy-43.255.159.8-plan.md#74-配套更新执行结果)。当前批次为前述 `9adc47d03f681a479333`，不要混用归档或把历史未执行项当成本轮全部通过。
- 真实收费生成／结算、完整故障交互、原生视频全量操作、Firefox／Safari、移动设备及 IPv6／外部端口扫描仍待对应环境验收；已有浏览器配置可能保留旧静态缓存，更新后应强制刷新。

## 上一批配套更新包（历史部署）

- 历史 `.deploy-artifacts/update-4095f1d.tar.gz` 来自 GitHub `newui` 固定提交 `4095f1d92db2e76af5f25434603b07476566a8f1` 的干净快照，目标 `amd64`；对应镜像与静态批次为 `5673b152ebe70b8364d8`。当前 `.deploy-artifacts/manual-update/` 已重新打包并部署到前述工作区批次，不再沿用该历史产物。
- 本机锁定依赖构建、191 个 API 文件／304 个静态文件逐字节校验及静态交互通过；随后目标机真实登录、五个读取接口、私有 PNG／Range、后台 JPEG 解码、视频音轨提取／无音轨失败、画布内容 CAS／独立元数据和配置条件保存通过。Chromium 验证登录、画布刷新恢复、图片／首帧解码、浏览器改名落库和分离 WAV 原生播放，无页面脚本异常。无缓存公网页面已确认新批量／状态／提取代码且无旧 8 秒 Axios 路径；全量类型检查、收费供应商与跨设备矩阵未执行。
- 已停写并完成数据库／对象／Redis／app-data／配置一致备份及异地解密校验，独立恢复后才启动新版应用自动维护表结构。临时验收资源已按清单清理；放行前 22 张原业务表、44 个原对象索引和桶内 81 个原物理文件摘要一致。PostgreSQL／Redis／Silo 镜像和卷保留，备份时只停启原依赖容器；原 app.env／业务密钥和 Nginx 站点字节已恢复原样，NewAPI 容器及启动时间未变。证据见 `.deploy-artifacts/deploy-4095f1d/`；目录含加密备份和受限私钥，不可整体公开或提交。



## newui 分支合并复核

- 在完整应用路由与真实账号中复核工作区、统一用户设置、作品发布和默认图片封面；确认云端保存成功后才更新本地，失败保留弹窗、草稿或原状态。

## 服务端成功后更新本地

- 在实际部署复核画布创建、导入、编辑、撤销／重做、删除，素材写入，图片／视频历史与分类，工作流、配置及登出：请求暂停时不提前提交已确认状态，失败不写缓存、不提示成功、不后台重试或以本地成功兜底。
- 配置、文本和节点设置草稿在取消或保存失败时不改变已确认数据；工作流读取失败不生成默认模板，成功读取空列表后须先保存模板再展示。
- 历史保存失败与供应商生成失败分开处理，不重复收费生成；跨多个 API 的操作可能部分远端成功，不应视作事务。
- 并发画布保存保留全部已确认修改；旧 revision 的 409 不覆盖远端。冲突候选独立保留，明确另存成功后才成为新项目；多设备更新与恢复的部署验收见下节。

## 画布内容版本与显示同步分离

- 内容／结构变更由服务器确认后写入当前 Flow 和不可变历史；位置、显示尺寸、字号、自由缩放、批次展开及任务进度独立工作区同步，不推进内容版本。拖动／缩放帧即时本地预览，松手提交最终补丁；同步失败保留内存草稿并明确重试。拖入组改变成员／连线时仍按内容提交。
- 视口、侧栏／助手面板、背景和图片信息偏好按账号＋项目保存到本机 localforage；选择、悬停、菜单不提交。项目标题／封面走独立元数据版本，打开表单时固定校验基线；旧表单不能套新版本覆盖远端。文本输入只改草稿，确认后一次提交，避免逐字刷内容历史。
- 已通过 24 项前端状态回归及媒体实际时长／生成耗时分类回归，Go `repository`／`service`／`handler`／`router` 四包在独立 PostgreSQL 通过；真实鉴权 HTTP 场景确认工作区不能写内容、不能创建／复活节点，内容与布局并发保留，旧内容／元数据拒绝，恢复保留当前布局。
- 实际 Next.js App Router、真实 Go 路由和独立数据库的 Chromium 验收通过：打开／普通刷新／平移各 0 次画布写入；拖动和缩放帧 0 请求，松手各 1 次工作区保存且内容 revision 不变；失败预览保留，明确重试保存；批次展开不刷内容历史；文本输入 0 写入，确认 1 请求生成 1 内容版本，返回前保留旧正文及弹窗。证据见 `.deploy-artifacts/canvas-state-smoke/`；本轮独立资源不接真实对象桶或收费供应商。
- 尚须同批部署新前后端和表字段后验收实际账号／媒体、Agent 长任务、跨设备同字段竞争、Firefox／Safari、触屏及私有历史媒体生命周期；本轮未做生产构建、全量类型检查或上线。保留历史媒体会计入项目用量，删除当前节点不会释放历史仍引用的文件。


## 多设备冲突恢复与业务更新通知

- 实际部署用同一账号的两个标签／设备复核：恢复焦点仅请求 `/api/v1/canvas/projects/revisions`，版本不变不取正文，新增或内容／元数据／工作区版本变高才逐项读取对应项目；不触发素材、系统／个人 Skill、用户配置和生成历史重读。首次加载、手动刷新和具体资源的真实跨标签修改通知保持有效；不新增固定间隔轮询，不承诺跨设备实时推送。
- 配套部署新版前后端后复核素材、图片分类／历史、视频历史、工作流、个人配置和 Skill：旧版本拒绝、缺条件头拒绝、失败保留表单／结果、删除身份不可复活；长任务结果与历史保存冲突不能造成重新收费。公共工作流共用版本，其他账号修改也可能触发冲突。
- 当前源码已通过隔离 PostgreSQL、真实 API 与组件页面烟测，证据见 `.deploy-artifacts/business-sync-evidence/`；页面使用临时 Next 导航适配及工作区关闭动效，不代表生产 Next／静态部署或动效验收。真实媒体、收费供应商、Firefox／Safari、原生目录批量导入及重启后的生产数据仍需对应环境确认；固定旧 SHA 的部署产物不包含本次新功能。
- 本轮 30 项前端状态回归通过；Chromium 实际运行事件模块、项目 store 和 API 层，受控 HTTP 确认无变化仅一次版本索引、元数据变化只额外读取对应项目、再次恢复不重复取正文、退出后零请求且无页面错误。真实 Go 路由与独立 PostgreSQL schema 验证匿名 401、空数组、四字段索引、单项目正文、三个版本域、跨账号及删除 404；启动数据库初始化前已核验最终 DSN 的数据库／schema，完成后仅清理本轮 schema，未访问对象桶。本轮前端为隔离模块烟测，完整 Next 路由、真实跨设备编辑与生产发布仍待验收。
- Go `repository`／`handler`／`router` 定向回归通过，其中 repository 在独立 schema 验证版本索引及单项目读取。真实事件模块另验证焦点只发送 canvas、排队后切隐藏不刷新、具体素材修改通知仍生效、其他账号通知及退出后的焦点被忽略。
- 在实际部署继续复核编辑／拖拽／生成中的草稿、保存失败、409、加载／另存失败、远端删除及退出／切账号；无变化检查不改已确认缓存，晚到版本／正文响应不能覆盖较新本地保存或复活已删除项目。


## 前端视觉改造与设备验收

- 在实际部署复核明暗主题、视觉层级、密度、交互状态与浮层，覆盖普通页面、创作台、后台和全屏画布；区分加载、首次空态、筛选零结果、请求错误与 403，不把错误显示为空结果。
- 全站复核搜索、筛选、分页、编辑、提交、重试和关闭路径，失败或切换布局时草稿保留；使用真实登录、云端保存、媒体、权限和账号隔离，完整 Next／静态路由及深链接不能由临时导航适配器替代。
- 使用手机／平板／桌面、Firefox／Safari、物理软键盘、系统级文字放大和辅助技术，确认可访问名称、字段标签、焦点、键盘路径、弹窗关闭恢复、对比度及减少动效；重点复核移动抽屉内登录弹窗与放大字号后的用户横条／首页模型行。
- 真实生成与计费按下文对应供应商和账单条目验收。

## 主题切换中止与快速导航

- 在 Firefox／Safari、真实登录编辑器及生产静态部署复核快速连续切换主题并立即跨路由导航；确认无未处理的过渡中止异常，主题持久化一致且临时动画状态清空。

## 作品演示：公开快照、只读画布与独立克隆

- 实际部署复核作品列表／详情静态深链接、私有媒体复制权限及公开读取撤权；验证大体量画布发布、只读浏览和克隆进入真实编辑器。
- 在实际设备复核图片、短视频、音频的原生播放和只读移动视图兼容性，不将隔离媒体烟测视为设备验收。

## 首页、品牌与项目封面

- 在真实路由、账号及编辑器中复核访客创建／模型选择登录门禁、登录态首页点阵布局、底部模型选择、新建与想法提交、最近项目导航；草稿在主题／视口切换后应保留。
- 复核项目封面云端保存与重开：未手动设置时使用第一张可用图片（含全景图），无图时回退；已保存的手动封面不被覆盖，切换与取消行为正确。
- 实际部署确认 logo、项目卡片对称留白、更多菜单、新建卡默认／悬停样式与新建画布默认收起左栏；完整路由和云端保存不能由受控卡片或本地缓存验收替代。

## 统一用户设置：左侧三标签与固定外框

- 复核其他页面的配置快捷入口及部署路由；切换我的技能／模型配置／云存储时外框稳定、草稿保留，取消或保存失败不改变全局配置。
- 新账号／未保存个人配置直接继承后台「模型与默认值」，不再被写死模型名或先返回的模型目录抢占；用户设置明确说明继承规则。服务器确认没有个人模型偏好时清除本地模型选择缓存，避免旧缓存冒充个人已保存选择；有效个人选择优先，未指定类型继续继承系统默认。新增 6 项继承／加载顺序／个人优先／账号重置／空云配置覆盖缓存回归；前五项曾复现失败，修复后全部通过，连同相邻前端共 35 项及 Go `repository/service/router` 三包通过。
- 独立 PostgreSQL、真实 Next.js／Go API 和 Chromium 已确认：新账号登录后首页及用户设置显示系统默认文本／图片／视频模型，个人配置读取全部 `200` 且没有自动写入；个人图片模型保存后刷新保留。后台实际修改并保存系统默认图片模型，新注册账号立即继承，已有个人选择的账号不被覆盖。证据见 `.deploy-artifacts/default-model-smoke/`；未调用收费供应商，实际部署仍需复核真实配置、停用默认模型、跨设备及失败提示。
- 修复 AntD 标签内容层级的高度约束，三个标签内容独立滚动，模型配置底部固定“保存配置”；默认模型与生成偏好分区，计费明细默认折叠，展开后完整规则可独立滚动。实际部署复核长列表、窄屏和明暗主题下的滚动条及底部字段可达性。
- 本轮真实组件隔离浏览器已覆盖桌面／390px 窄屏、三标签滚动、36 档计费明细、键盘展开／收起、跨标签草稿、保存失败保留草稿、成功保存及取消重开；证据见 `.deploy-artifacts/settings-scroll-evidence/`。接口为受控响应，未写真实账号、数据库或存储，不代替完整 Next 路由、部署及原生设备验收。
- 完整登录态的用户设置键盘访问、三标签切换、弹窗关闭和焦点恢复仍需人工验收。
- 用户设置各标签根容器统一补 scrollbar-gutter: stable，推广与充值、算力点明细等标签与其他标签保持一致的滚动条槽位；未做浏览器实测，需在 macOS 触控板、外接鼠标及深浅主题下人工确认滚动条可见且内容可滚动到底。
- bun.lock 与 pnpm-lock.yaml antd 版本统一为 6.6.1（精确锁定 package.json "antd":"6.6.1"）；线上 bun 构建将不再安装 6.4.3，需重新构建部署后验收用户设置各标签滚动条恢复；未执行构建，需部署后复核。
- 后续线上只读核查确认 Ant Design 6.6.1 和滚动条样式已加载，仍无滚动条的原因是设置 CSS 继续匹配旧 Tabs 层级。本地已改为 `.ant-tabs-body-holder > .ant-tabs-body > .ant-tabs-content`，同步修正五标签子容器滚动条选择器；保留模型配置内部滚动与底部固定保存区，不改请求、状态或保存回调。上条依赖版本统一不能单独证明此问题已修复。
- Chromium 使用当前安装的真实 Ant Design Modal panel／Tabs、实际设置 CSS 与 Modal 高度配置做长内容布局回归：1440×900／390×568、浅／深色、五标签共 20 组，修改前全部无法内部滚动且模型保存区超出边界，修改后全部可滚动到底、无内容横向溢出，保存区均在容器内，滚动条为 thin／stable。证据见 `.deploy-artifacts/settings-scroll-fix/`；这是静态组件布局检查，不代表完整用户设置业务、交互切换或登录态验收。本轮未运行生产构建、重打更新包或部署。
- [ ] 重新构建前端并部署后，在真实登录态复核五标签切换、模型草稿与保存、云存储长列表、滚轮／触控板、手机软键盘及原生设备滚动条显示；既有更新包不包含本轮 CSS 修复。
- 使用操作系统原生目录选择器导入 Skill；此前 FileList 注入不算原生选择器验收。
- 非零云存储的文件预览／还原／清理及失败重试见[云存储用量与项目空间释放](#云存储用量与项目空间释放)；软键盘与全量无障碍见设备验收。

## 画布媒体首帧、缩略图与按需加载

- 尚未上线的入口缓存与画布回屏优化：三套 Nginx 模板让 HTML、裸路由、目录首页及导出 RSC `.txt` 每次校验；仅 `/_next/static/` 的成功／304 响应长期 `immutable`，缺失脚本返回 `no-store`。已有主机的 `--tags application` 发布同时更新 Nginx；发布必须实际应用新模板，旧更新包只 reload 不会获得这些规则。已有旧缓存可能仍需一次强制刷新，不强制重载正在编辑的页面。
- 节点不再按视口范围卸载，已移除原 `280` 画布单位缓冲裁剪；平移画布或移动节点离屏／回屏时保留已加载图片与视频 DOM、媒体地址及播放位置。图片组／视频序列折叠仍按原规则隐藏子节点，真正删除节点或离开项目仍正常卸载。代价是离屏节点继续占用 DOM／媒体内存，大画布须复核内存与交互性能。
- 保留按显示尺寸与设备像素比选择 `160/640/1600` 预览、同会话有效票据复用及账号隔离；尺寸切换不重置票据，原图编辑／导出和全景交互纹理质量不变。此前 `.deploy-artifacts/entry-preview-smoke/` 的选档、切账号和入口缓存验证仍是对应场景证据，不再以离屏 DOM 清零作为当前验收标准。
- 本轮 Chromium 使用实际节点筛选表达式、`CanvasNode` 与受控媒体组件，真实解码 320×180 PNG／MP4；平移至视口左侧约 4000px、将节点移至右侧约 4000px 后返回，图片／视频保持同一 DOM 与 src，视频暂停位置仍为 1.25 秒，新增加载事件为 0，媒体请求维持初始 3 次（图片、视频封面、视频正文）。这是隔离组件烟测，不代替完整 Next 路由、真实私有媒体、长时间票据续签及设备环境验收；本轮未构建或部署。
- [ ] 实际画布中反复平移、拖动、缩放与移出／移入视口，复核图片和普通／合成视频不因离屏重挂而闪烁或从头加载；确认图片组折叠、节点删除、账号切换及离开项目仍释放对应资源。分别验证已暂停视频的位置、播放中视频的状态和大画布内存占用；正常选档变化、真实源替换及票据到期续签不视为离屏重载。
- 私有图片／视频首帧统一派生 `160`、`640`、`1600` 三档 JPEG，保持比例且不放大；侧栏／参考小图、卡片／封面、画布分别选择对应档位。三档复用源对象浏览器票据，缓存命中仍检查会话与权限；`HEAD` 不生成，损坏缓存由授权后的 `GET` 重建。
- 新媒体改为原文件和任务入库后立即返回，首帧及多尺寸由持久化后台队列生成；`pending/running/ready/failed` 与原文件保存结果独立。预览未就绪立即返回 `202`，页面按可见文件批量查询状态并在完成后重新取图；派生失败保留原文件，不重复收费生成。实际部署复核大图、长视频、队列积压、终态失败和进程重启后的恢复。
- 本轮独立 PostgreSQL、受控 S3 HTTP 夹具和真实 FFmpeg 烟测通过：图片／视频／损坏图片上传约 `15/10/11ms`，启动 worker 前原文件读取为 `0`；未就绪 `GET` 约 `10ms` 返回 `202`，后台生成的六档 JPEG 均可解码，视频不放大。过期租约可重领，坏图三次失败后返回 `503`，原文件仍保留。真实 Next.js／Chromium 与真实 Go 路由确认三个不同文件合并一次访问申请，待生成图片从 `202` 经状态查询自动显示为 `640×320`；证据见 `.deploy-artifacts/media-background-smoke/`。夹具不是真实对象桶，不代替生产存储、Nginx、网络或设备验收；此前 `.deploy-artifacts/performance-smoke/` 的真实桶及按需选图结果属于旧同步派生路径。
- 本轮前端 59 项回归与 Go `config/repository/service/handler/router` 五包通过，覆盖单文件去重、百项分批、最多两个在途签票／状态请求、慢缓存尾批、会话切换、卸载停止查询及后端任务领取／过期租约／旧 worker 完成拒绝。实际部署须同批发布 API、前端和数据库表，再复核已有 `thumbnailUrl` 优先级、播放／暂停／seek／放大及错误提示；本轮未做生产构建或上线。
- HTTPS Nginx 配置模板已加 HTTP/2。发布后用浏览器网络协议或 `curl --http2` 确认 ALPN 协商到 `h2`；只有目标配置完成 `nginx -t` 并重载后才视为线上生效。
- 前端已按类型设置时限：登录／配置读取／列表／任务查询 15 秒，普通写入 30 秒，异步生成提交 60 秒，图片同步生成及视频合成保留 600 秒，上传／程序下载独立 300 秒；渠道／供应商服务端时限未统一改写。提交超时后先查询原客户端任务 ID，暂未确认时保留 ID、进度与提示，不重复提交；视频查询不到已落库任务返回 `404`，不虚构已排队状态。
- 画布、图片／视频工作台与工作流的单次轮询失败保留已确认状态，后续继续查询；供应商终态失败仍明确失败。核对提交响应头／正文超时、查询 `404`／断网、混合批次及退出／切账号：旧请求不得用新账号恢复或覆盖新会话。原生图片请求不受普通 API 时限约束；视频首次加载／持续缓冲按 30 秒无进展提示重试，不限制正常播放总时长，暂停／取消选中／重试／卸载清理监控。
- 本机真实 HTTP 夹具确认读取／登录等待 9 秒、写入等待 16 秒可完成；图片、音频、视频及供应商代理的 16 个故障场景覆盖响应头／正文超时后同 ID 查询、受理未知后恢复，以及正文超时期间切账号零旧任务查询，均未重复提交。暂时轮询失败后进度保持 `37 → 37 → 100`，供应商明确失败即使携带 URL 仍失败；故障注入使用缩短的测试截止时间，不连接收费供应商。真实 PostgreSQL 路由验证未落库为 `404`、落库后返回真实状态。Chromium 实播超过 30 秒、慢速加载、停滞／重试及取消选中 31 秒均通过；证据见 `.deploy-artifacts/request-timeout-*.json` 和 `request-timeout-video.png`。实际部署仍须验收 Nginx 截止时间、真实大文件／长任务、Firefox／Safari、移动设备和用户网络。

## 通用计价、配置读取与数据库慢日志

- 图片尺寸／质量的 `auto` 为通用匹配，视频 `auto` 规格与 `any` 音频支持对应回退；精确规格优先，同等匹配维度时尺寸优先。只配通用价格时，每模型一条价格主记录和一条通用档位，不展开规格组合；手动精确覆盖独立保留。独立 PostgreSQL 真实保存两次后图片／视频各一条通用档位，增加精确覆盖后各两条；读回价格验证图片通用预报价／实际结算 `9/6`、精确档 `27/18`，视频通用 `12/6`、精确档 `25/13`，未调用收费供应商。证据见 `.deploy-artifacts/media-background-smoke/pricing-verification.json`；生产仍须复核真实供应商用量、预冻结账单、改价快照及未匹配拒绝，不能仅凭编辑器展示确认账单正确。
- 配置读取合并为单条 PostgreSQL 语句快照，保持跨表一致性和排序，不引入进程缓存；保存价格时批量校验模型类型。隔离数据库真实 `/api/settings` 连续五次约 `1.3～1.5ms`，不等于线上时延；部署后观察生产请求、数据库连接等待和多实例保存后的可见性。
- 新增独立 `database-slow` 日志，`DATABASE_SLOW_QUERY_THRESHOLD_MS` 默认 `200`；UTC 按日 JSONL、保留 14 天，记录查询耗时／行数／位置／请求 ID 及去值 SQL 模板，保护参数、错误详情和密钥。部署后检查持久卷、写入权限、实际慢 SQL、日志轮换及与 AI 日志分离；配置详见[系统配置](../backend/system-settings.md#数据库慢查询日志)。


## 认证、画布库与用户信息横条

- 在生产完整路由复核登录页／弹窗、画布库搜索排序、导入导出、新建、封面、多选及批量删除，以及全屏编辑器与普通工作区横条边界。
- 已在本次固定版本的真实登录态确认项目卡进入编辑器、菜单返回无查询参数的 `/canvas` 列表均为客户端导航；首页最近项目、新建和存储还原入口及跨项目残留仍需继续复核。
- 实际 `/canvas?id=项目ID` 的常规账号恢复／刷新已通过；项目列表慢加载、断网、失败重试及多设备更新仍需对应场景验收，不再列为功能未实现。

## 画布参考图布局：左侧项目管理与细密点阵

- 在应用环境复核真实账号、路由、保存重开、素材后端／上传与同步；左栏菜单、单击改名、同行搜索筛选、素材来源／分页、拖放及窄屏折叠不能仅依赖内存夹具。
- 复核点阵跟随指针、平移缩放和折叠尺寸变化后的对齐，触摸／失焦清除，以及线网格／空白模式不启用高亮。
- 本次固定版本已确认 Nginx 私有媒体转发、实际上传图片及两个项目封面解码；视频／音频原生播放和其他部署模板仍须单独验收。

## 非默认端口登录的同源代理修复

- 下次正式部署执行修改后的完整 Ansible 验收：浏览器 Origin 与含端口 Host 同源时可登录，不同主机／端口／协议、伪造 Host 和 `Origin: null` 仍被拒绝，不能用无 Origin 的 CLI 登录代替。

## 画布必须登录、统一鉴权与跨标签登录状态

- 在生产完整路由复核未登录直访画布及旧访客项目 ID：仅显示登录提示，不挂载编辑器、不恢复／上传历史访客数据；登录后恢复本人云端项目与账号缓存。
- 登出或切换账号后其他标签立即退出旧编辑器；旧请求晚到的成功、401 和 cookie 响应不能覆盖新账号、误登出或写入新账号缓存。覆盖画布、素材、生成历史、工作流与 Blob 缓存。
- 普通用户管理接口 403 不清会话；业务写入与认证 POST 保持同源校验，供应商／S3／Blob 请求不携带账号 token。

## 私有媒体入口、限时访问与稳定引用

- `43.255.159.8` 已同批切换固定版本前端、API、Nginx 和私有桶策略，移除旧匿名 `GetObject`；生产烟测确认私有读取、HEAD／Range／ETag／条件请求及真实图片解码。其他环境仍须同步联动，不能沿用旧公开桶或只凭 200／MIME 判定成功。
- 实际部署复核浏览器会话票据与供应商导出票据的到期、续期和权限撤销：到期 410 不登出，切换账号后旧票据不能读取，视频续期保留播放位置和状态。
- 业务数据与 ZIP 仅持久化稳定存储键／逻辑路径，不含短期票据或签名；跨账号导入重新上传并重映射全部媒体和独立参考键，不借用原账号对象。
- 浏览器短期票据已按账号／登录会话用专用 localforage 缓存，刷新复用有效 URL；部署后复核图片普通刷新返回 `304`、到期续签，以及退出／重新登录／切账号隔离，保留鉴权和 ETag 校验，不启用长期免校验缓存。
- 本轮媒体回归 8 项及真实 ControlledImage／localforage 的独立 HTTP 烟测通过：连续两次刷新不再签票、均为 `304`／零图片正文，`410` 续签恢复，`403` 不续签或清登录；证据见 `.deploy-artifacts/media-refresh-evidence/verification.json`。HTTP 为受控鉴权夹具，未写真实账号、数据库或对象存储，不代替部署验收。

## 画布视频媒体操作与对象存储显示

- 当前源码已上线，生产临时账号已确认存储引用音轨提取、无音轨失败及 WAV 原生播放；普通／合成视频尾帧、真实大成片和画布内音频自动连线的生产设备验收仍需继续复核。
- 已保存的普通／合成视频分离音频改为服务端按 `storageKey` 鉴权读取原文件，不再先下载到浏览器再上传；支持只有首帧、没有播放器或正文缓存时操作。合成控制节点会解析真实成片，音频连到成片节点；服务端视频输入上限 `1000 MiB`，本地上传仍 `50 MiB`，WAV 小于 `15 MiB`，无音轨明确失败，不补造音轨。
- 独立 PostgreSQL／Redis、受控私有 S3 HTTP 夹具及真实 FFmpeg 验收通过：普通视频、真实两段合成成片和 `186,713,986` 字节有效 MOV 均返回可解码 PCM WAV；匿名／越权读取前拒绝，无音轨失败。真实 Next.js／Chromium 隔离画布在 0 个 video 元素、0 次原视频 GET 时从合成控制节点分离并保存音频及成片连线，原生播放时长约 `2.09` 秒；前端 61 项及 Go `repository/service/handler/router` 四包回归通过。隔离证据见 `.deploy-artifacts/audio-extraction-smoke/`，随后上线的真实私有桶与浏览器烟测见 `.deploy-artifacts/deploy-4095f1d/`；未调用收费供应商，真实大成片、网络截止时间和设备矩阵仍待验收。
- 用量和项目摘要应区分加载、失败、真实零值与非零值，且只统计当前账号。
- 音频截取验证双端范围、最短 0.5 秒、试听起止和生成新节点／连线。

## 模型窗口与 Agent 中文提示

- 在生产构建与静态部署复核后台独立模型窗口保存、Agent 选模、运行中锁定及刷新恢复；Agent 使用实际模型窗口，客户端覆盖无效。
- 用真实供应商确认容量拒绝及上游失败的主要提示为中文，技术详情仍可查阅。

## Agent 日志与摘要

- 部署后使用实际失败会话确认进程 `canvas_agent_failure` 与后台 AI 日志可通过 run／session／模型关联；本地预算拒绝不冒充上游 HTTP 错误，日志不泄漏凭据和媒体正文。
- 使用真实供应商复核实际请求／响应参数、SSE 终态、截断标识、用量及失败原因的日志归属。
- 用真实 Responses／Gemini 等对应渠道验收摘要 Schema、输出额度与推理参数、滚动压缩及超大交互 artifact／`read_result` 恢复；失败不覆盖有效旧检查点，不重放已执行工具，证据保持会话身份隔离。

## 公开配置结构化与 Wan3 计价规格

- `43.255.159.8` 已将旧 3 个可用模型、默认值／提示词与注册开关一次性导入关系表，并按确认方案配置显式零费率与已核对规格，保留旧 public／private JSON。新增自定义规格仍须补价格；真实供应商用量、冻结及结算未由本次零费率配置烟测证明。
- 使用真实供应商复核 Wan3 分辨率／音频参数与对应计价档位，保留业务库中已纠正的 `480p` 配置。

## 模型按量计价与冻结结算

- 文本模型取消后台固定预扣，服务端按预计输入 Token 与输入单价自动冻结；收费至少 1 点，显式全零费率为 0。视频 Token 的固定预扣约束不变。
- 供应商明确 usage（包括零值）优先；仅完整成功且完全未提供 usage 的文本使用本地 Token 估算，Chat／Responses／Gemini 流先聚合再计数。非法／空 usage、失败、截断及超限不估算，保留冻结；账单保存输入估算和来源，后台列表、详情及核对弹窗区分供应商报告与本地估算。
- 在生产对象存储与真实供应商中验收文本缓存／输入／输出 Token、图片成功张数和规格、视频秒数／条数／Token、音频成功请求的真实用量与收费一致性；BYOK 不计平台费。
- 确认除上述文本估算边界外的缺失用量、未知提交结果保留冻结待核算，超余额进入待补款；后台补录、重试结算、退款和余额补足均幂等，不双扣双退。
- 真实流式文本／Harbor 的成功终态须等结算成功，正常增量不被阻塞；本地草稿校验失败不能免除已发生的模型用量，下载或持久化失败不能重复收取生成费。
- 本轮已通过计费相关 Go 定向回归与独立 PostgreSQL 账本并发／幂等回归；后台真实组件的本地浏览器烟测已覆盖文本无固定预扣、保存归零、视频 Token 拒绝零预扣及用量来源展示。未执行完整后端回归、前端生产构建和全量类型检查，局部通过不代表整体验收。
- 独立 PostgreSQL＋本地 HTTP 供应商夹具已通过 14 项服务层烟测：三协议普通／流式估算、供应商明确零用量、非法／空 usage、伪造估算来源和截断保留冻结、余额不足提前拒绝，以及估算超余额后的补款、原快照重试和重复回调不双扣。未调用真实供应商、未访问生产存储或改动线上余额；部署后仍需按真实渠道核对。

## Ansible 部署

- 非 Docker 单机方案仍需在真实 Ubuntu／Debian 执行完整 `site.yml`，覆盖 apt、systemd 启停与重启恢复、UFW、真实域名证书申请／续期、ARM64、浏览器交互和真实 AI 生成；隔离自签名 HTTPS 不代表公网证书验收。
- 共享主机方案仍需配置后台渠道和模型并验证真实生成；该方案未验证的 HTTPS 不由独立 Docker 双域名证书结果代替。
- 独立 Docker／双域名 HTTPS 方案仍需真实模型调用及业务 WebSocket 验收；不将已完成部署和证书续期烟测重复列为待办。

## 后台文本流式化、Agent 重试与生图协议

- 使用真实供应商复核 Chat／Responses／Gemini 的文本流、完整聚合、工具调用、usage、截断／错误／取消与退款；流已开始后不重放。
- Agent 单个模型小步遇 502／503／504 的两次退避重试不得重复工具或扣费；非重试状态、网络异常、已开始流及取消遵守既有边界。
- 真实 Images／Responses／Chat 的文生图与参考编辑验证 URL 格式、质量、原始提示词及参考图保留，移除的三个生图开关不再影响请求。

## 全局启用模型与个人默认偏好

- 用新注册普通用户、现有普通用户和管理员验收真实图片／视频／音频生成及 Harbor：全局启用目录一致，按类型过滤，无逐用户授权，后台私有渠道按模型 ID 选路且不泄漏密钥。
- 全局停用、停用渠道、缺少渠道和禁用账号须真实拒绝；完整计费、频率限制与并发保护不因取消逐用户授权而绕过。
- 修改模型调用名称后实际调用须同步渠道可用模型配置；不能以个人默认模型仍关联原主键承诺渠道调用成功。

## Agent 执行过程与计划展示

- 当前合入版本复核多步骤回复追加、工具／审批／计划与最终答复分开显示，连续请求互不覆盖；批量媒体部分失败不得显示全部完成。
- 验证 SSE 去重、刷新／断线观察、停止和后端重启中断：保留已有过程与计划，撤销旧审批，不重放工具，已提交媒体继续更新。
- 复核折叠、详情、节点定位、复制、长回复阅读位置和“回到最新”，浅深色主题均清晰可读。

## Agent checkpoint 与手动失败恢复（尚未部署／人工验收）

使用真实登录用户覆盖 `{ prompt, resumeRunId }`：同用户、同会话最近的 `error`／`interrupted` 且 checkpoint 有效时创建关联新 run；原 prompt 保留。其他用户、其他会话、非最近运行、无效 checkpoint，以及成功／取消运行必须拒绝恢复。`recovery` 只含 `canResume`、`lastCompletedStep`、`currentStep` 和可选 `blockedReason`。
在多步骤计划中于步骤边界及动作前后强制中断，确认版本化原查询／目标／实际轨迹、待执行决策和步骤／动作日志在服务端作为新 planner turn 的恢复证据保存；不得在公开快照、SSE、事件或浏览器响应中泄露 checkpoint 内部正文、隐藏推理或凭据。该验收不把恢复当作 Harbor 原始 `RunContext` 精确 redrive。
恢复已确认动作时复用其结果；两个不同步骤即使参数完全相同仍分别执行。核验步骤与动作序号稳定区分动作，不能只按参数哈希跨步骤去重。
在副作用前后分别注入失败：确认先持久化 intent；若结果可确认则沿用结果，结果未知则阻止再次发送并提供用户核对提示。覆盖已提交媒体任务继续独立查询，不将任务观察误作动作重放。
该能力尚未部署或人工验收；不得据此宣称上游 exactly-once、媒体账单原子性、自动恢复或完整可靠性计划完成。
## Harbor 服务端画布 Agent

- 当前合入版本验证首页首轮仅执行一次，Skill、引用、推理、媒体参数和自动提交选择一致；启动前等待保存并采用最新 revision，服务端快照不反向保存。
- 复核会话管理与恢复、删除节点的原生审批 token、批准／拒绝／停止／重复／过期审批、超过 12 个动作和非法批次整批无副作用、一次协议纠错及无工具支持时的回退。
- 用真实供应商验收 Responses／Gemini 多轮、工具、多模态引用、上下文压缩及图片／编辑／视频／音频任务；付费账号流内错误退款须人工确认。
- 关闭自动提交时仅创建待生成节点，不把 `submitted=false`／`idle` 当成品；重启不能声称恢复尚未提交的执行或凭据。

## 画布 Project / Flow 拆分与版本化

- 当前源码直接按语义 Flow、项目元数据与工作区新设计读写；已移除旧 `project_data` 模型回退和启动迁移，不承诺旧数据兼容。
- 每次已确认内容变化创建历史版本，无变化不新增；纯布局／运行状态／元数据不推进内容 revision。旧内容版本返回 409／`CANVAS_REVISION_CONFLICT`，不能静默覆盖。
- 恢复历史内容保留当前布局和项目元数据；只有内容变化时生成新 revision，旧历史不可变。版本不含节点坐标／显示尺寸、任务进度、设备偏好和聊天。
- 项目引用重建与用量统计包含当前内容、工作区／元数据以及保留历史媒体；删除项目时统一删除版本／引用，其他资源共用文件继续保留。实际媒体与对象清理仍需部署验收。

## 云存储用量与项目空间释放

- 在实际非零账号复核用量总数、素材／生图／视频历史／可清理占用和文件表格预览，入口沿用统一用户设置的云存储标签。
- 清理未使用文件须确认且仅删当前账号无引用对象；删除画布仅释放独占对象，素材和其他画布共用文件保留，确认框展示将释放的文件。
- “还原”打开原画布或新建画布，提示词、参考媒体和成品分别成为节点，并恢复模型、尺寸、时长、负向提示、镜头等参数。
- 重启后引用重建与用量保持一致，孤儿计入可清理；失败与重试不应显示成功或误删。

## S3/MinIO 预签名直传与对象逻辑地址

- 部署环境验证内网上传服务端 Endpoint、浏览器 Presign Endpoint、CORS、签名 Content-Type 与 PUT／HEAD／complete；覆盖 MinIO path-style 和 S3 virtual-host-style。
- 主密钥持久化且缺失时启动失败；存储密钥不进入公开配置、响应、前端或日志。直传不使 Go 内存随文件大小增长。
- 完成登记拒绝跨用户、伪造、过期、错误 MIME／大小和未上传对象；返回授权 URL／`expiresAt`／`server:` 键，不暴露 `publicUrl`。
- `STORAGE_NORMALIZE_PUBLIC_URLS` 关闭时不更新旧地址，仅显式启用时一次归一化；业务长期引用不随访问票据过期失效。
- 真实视频供应商按 URL／data URL 能力接收参考素材；私有媒体 URL 应为新签发的上游读取入口，内网／Blob 或仅支持 Base64 时按协议降级，要求公网 URL 的渠道应明确拒绝不可用输入。

## 视频渠道、模型与成品回填

- H32API `MiniMax-H3` 验证异步创建、原始任务 ID 轮询、首尾帧／多模态互斥和 `/content` 回填；无 URL 的 completed 不提前成功。旧 KIE／METASO／MiniMax 专用协议不可选，其他有效渠道不受影响。
- Wan3 验证 `/api/v1/videos` JSON、数字 seconds、`metadata.parameters` 与 `metadata.input.media`，不走 wan2.x FormData；Seedance 验证各型号分辨率／时长、参考结构、音频拒绝及 OpenAI 风格创建／轮询／下载。
- 视频工作台、节点默认值、节点手动选择和历史重试的模型与请求／服务端日志一致，不被异步配置刷新或列表首项覆盖；未指定节点模型时用个人默认视频模型。
- 服务端转存视频后才完成，稳定存储键与逻辑路径持久化；已完成但未入库的旧任务通过原 ID 补传，未补传成功前不因十分钟清理丢失。轮询器重启后恢复任务，缺少来源／渠道的旧记录应跳过，上游失败或未完成不盲目下载内容。
- 视频成果／历史可播放下载，真实 MIME、宽高、时长、大小和带任务标识的文件名正确；历史参考图／首尾帧按存储键恢复，刷新载入后可继续生成，不保存 Base64 或短期票据。

## Agent Skill 后端、管理与前端链路

- 人工导入多 Skill／嵌套目录：识别 `SKILL.md`、frontmatter 名称／描述与目录名回退，忽略无 Skill 目录，附属树完整；非法路径、重复路径、非 UTF-8、长度及 Unicode 限制提示正确。
- 系统管理仅管理员可写，通用 Skill 只读且只列启用项；个人导入／删除保持所有权、事务和附属文件级联，不得跨用户访问。
- 首页／助手最多选择五个 Skill；多份完整正文按稳定顺序进入当轮提示，消息保存 ID 快照，发送后清空，历史和刷新不恢复选择；失败列表请求不清空已有选择，已删除／停用项不得静默注入。
- `read_skill` 正文与附属文件实际进入后续推理且不能越目录；使用真实 Responses／Gemini 验证多轮、工具、图片引用和推理。
- “管理技能”从助手打开统一用户设置的我的技能标签，关闭回到当前画布，导入刷新保留当前选择；窄屏个人／通用列表不溢出，浏览器不输出完整模型协议或凭据。

## 用户配置结构化存储

- 人工验证仅有旧 `model_config` 的账号仍可读取，切换到 `generation_options` JSONB 与独立渠道字段后刷新／同步不丢生成参数；默认模型从个人标记恢复，不作为调用权限。

## 登录后服务端存储与生成门禁

- 真实生成图片／视频／音频及参考上传失败时不展示成功、不写历史或加入素材；多张图片须全部服务端转存成功才完成，失败不得返回 Base64 成品。
- 独立工作台及生成接口继续拦截未登录请求，历史从本人服务端与账号分区恢复，不迁移访客媒体或调用匿名存储接口。

## 画布菜单、剪贴板与文本编辑

- 画布空白右键上传／添加／粘贴按点击位置创建支持的媒体或文本节点；批量拖入每个文件各建节点并以最多三列排列，撤销／重做与工具栏和快捷键一致。
- 节点菜单保存素材、改名、复制到剪贴板、创建副本和删除行为区分明确；仅显示已接入快捷键，Prompt／参考／设置区域不触发节点菜单。
- 普通及放大文字／Prompt 编辑菜单互斥，外部点击收起、内部点击不误关；剪切／粘贴保持右键时选区并同步内容和引用。
- 在 HTTPS 真实浏览器验证系统截图／网页图片／图像编辑器的剪贴板权限与读取；不支持或拒绝 API 时明确提示快捷键／上传，不把上传失败伪装为无图片。HTTP 非 localhost 不承诺直接读取。
- 文本节点 Prompt 面板、白色激活边框、参考 chip／`@` 插入和放大编辑正常；编辑弹窗关闭后画布选择拖动恢复，非字符串提示词和待确认引用不触发运行错误。
- 提交空白规范化仅影响提交文本，输入原文保持不变；节点、Agent 和两类工作台规则一致。

## 画布主题、助手面板与节点交互

- 人工确认画布库、侧栏、素材选择、蒙版、顶部控件、助手消息及 Composer 的浅深色 token、边框、遮罩和弱文字对比度；窄面板控件换行不挡发送，弹层和焦点可见。
- 普通节点与 Group 悬停／选中白色边框一致，连接线／进度／吸附提示不误改；选中连线与新建连线预览有流动虚线，普通连线静态。
- 验证历史重命名 Enter／失焦保存和空标题拒绝，回复中的真实独立节点 ID 摘要卡可定位，不存在 ID 保持文本。
- 视频进度点击／拖动不移动画布，失选暂停，远程截帧 Blob 回退释放 URL；Pan／空格平移不被 Prompt 面板阻挡，滚轮平移、Ctrl／Cmd 滚轮缩放，编辑区可独立滚动。
- 重新生成覆盖本节点而不另建子节点，生成中不闪回旧媒体；文字流式改写、配置节点按数量生成和 Agent 自动提交职责不变，图片参考不被旧成品替代。
- 云端仅有 `server:` 键的素材选择／拖入后立即解析显示，旧空内容节点重开可恢复；失败节点重试入口可用且无未定义变量错误。

## Group、图片组与图像设置

- 普通组创建入口、快捷键、成员吸附／拖出、整体移动、复制成员／内部连线、删除只解散及刷新恢复正确；非法类型或已有成员不能重复组建，Group 不显示保存素材。
- 图片组支持空组创建、多图拖动自动组建、叠层／数量／首图 metadata、空态与展开收起；子节点和内部视觉连线同步隐藏，不改变生成语义。
- 图片组连接视频时展开全部图片参考；“生成全景”连接全部成员，普通组、图片组和视频序列不混淆。
- 图像设置紧凑且可读，生成张数滑条／数字双向同步为 1–10，允许编辑中清空、失焦恢复；预览和工具栏无未定义回调／变量错误。

## 视频设置

- 人工确认通用／Seedance／Kling 比例与清晰度按钮的字体、固定内部对齐、辅助标签与边框，通用比例上四下三居中，文字不溢出。
- 时长输入与滑杆双向同步，允许退格清空再输入、失焦恢复有效值，不提交空值；通用设置的比例、清晰度、时长、音频实际写入节点并影响请求。
- Grok 节点／工作台／Agent 能力最大 15 秒，旧超限值和拆镜片段归一后不超限，其他模型保持自身范围；视频尺寸标签不引用不存在变量。

## Grok 视频超长提示词 LLM 拆镜合成

- 真实模型验证 UTF-8 4096 字节边界、三协议流式 JSON Schema 拆镜、文本渠道选择及返回校验；不超限直接生成，超限按自动／最小／自定义 2–20 片与系统提示词安全容量计算，超过上限不建任务。
- 拆镜保持每片有效时长和提示词限制，创建视频序列组、镜头、合成器及成片输出；折叠、展开、删除、复制、刷新及旧数据迁移维护关联，镜头不覆盖组卡片，普通节点不能拖入序列。
- 实际部署长文本连接不因代理等待而提前 504／524；日志区分上游错误与本地网关超时。
- 镜头完成后异步 FFmpeg 拼接，缺失合成来源可由连线恢复；失败重试只拼接、不重复收费提交镜头。

## 画布视频合成节点与全屏预览

- 添加／连线菜单与底部图标创建独立 `videoCompose`，不打开生成设置；仅接受视频／合成视频，拒绝自连、重复、环、非视频和未就绪来源。
- 至少两段当前账号已入库视频按保存顺序硬切；顺序调整、断开、刷新、重试、下载、保存素材和继续作为参考均正确，服务端拒绝重复／越权／非视频来源。
- Grok 合成器与成片输出职责分开，旧序列迁移与复制后下游连线正确，成片不能被普通生成／上传替换；失败重试清旧成片且不提交 AI 任务。
- 发布前端后复核普通／合成视频双击与放大均为视频全屏播放器，暂停节点内播放，关闭后图片预览不退化。

## 共享渠道运营保护

- 部署多实例连接同一 Redis，验证普通 AI 每用户每分钟 20 次限流、分媒体类型并发池及 Harbor 同等保护；超限不扣费，结束／失败／停止／退款释放名额。
- Redis 启动失败阻止应用启动，运行故障返回真实服务错误；普通 handler 的 HTTP 状态与 Harbor SSE 错误各守契约，私有渠道密钥不泄漏。

## 上传保护与服务健康检查

- 在 PostgreSQL、Redis、MinIO／S3 部署环境验收参考上传 presign 30 次／分钟、complete 60 次／分钟和最多 20 个未完成签名，多实例共享额度，完成后释放名额。
- 上传业务失败沿用 HTTP 200／`code: 1` 等现有 `FailError` 契约，不仅凭 HTTP 状态认定成功；通用 files 接口共用保护。
- 未 complete 对象到期后删除对象与 pending 记录，存储不可用保留记录重试；重复 complete 幂等，清理不误删已登记／有引用媒体。
- live 返回进程存活状态，ready 仅在数据库／Redis／对象存储均可用时 200，否则 503；响应请求 ID 可关联结构化日志，日志不含认证与签名秘密。

## 私有渠道与 Harbor 合入验收

- 当前合入版本在真实部署重新验证全局模型选路、账号隔离、审批／停止／刷新、共享保护与流内错误，不能复用逐用户授权时期的历史通过记录。
- 重启后 Flow revision、版本、引用重建、待上传记录与 Harbor 会话保留；过期上传清理与业务媒体互不冲突。

## 仓库与模块迁移

- 当前整合版本仍需统一构建／回归、前端类型检查与静态导出及完整 PostgreSQL／Redis／对象存储／Harbor 启动链路验收；历史分支结果不代表当前版本通过。
- 实际部署切换到 `canvas` 产物并复核快速开始、Docker／非 Docker 的目录与命令一致性，保留 GitHub 源码地址和 `github.com/CrowWizard/canvas` module 的职责区别。

## Anatomy 交互图解与项目保存（待人工验收）

- 新增登录后的“交互图解”菜单和 `/anatomy` 页面；百分表和桌面电脑改为页面内原生 SVG 组件，不再使用 iframe。保留 MIT License 和独立 HTML 下载；预览仅渲染随代码打包的可信 SVG，交互模块不执行用户／AI 源码。
- 样式局部隔离并接入工作区主题；保留原始投影、读数、滑台／键盘／电源动画，键盘仅在图解获得焦点时处理，切换示例或离开页面时清理事件、动画帧、定时器与观察器。
- 支持示例切换和 HTML 下载；增加项目标题、模型选择、真实 SVG 生成、SVG 下载、服务端保存／列表／重新打开。示例保存为内置示例标识，打开后恢复受控交互；生成项目保存安全 SVG 和提示词。写入成功才更新已保存状态，失败保留草稿；切账号丢弃旧会话响应，切换项目前确认未保存修改。
- 新增 `anatomy_projects` 表与受鉴权的 `/api/v1/anatomy/*` 接口，查询及更新均绑定当前账号。生成使用现有云端模型渠道、协议适配、计费与调用日志，拒绝客户端自定义上游地址；结果经过 XML 元素／属性白名单及大小、深度、节点数校验，浏览器通过 image document 展示而非将模型内容注入页面 DOM。
- 当前制作先规划实体，再逐实体使用默认图片模型生成统一等距配图，最后组装自包含 HTML；图片失败不自动重试，已提交的图片请求仍按实际用量处理。HTML 模板限制 512KiB，实体配图由服务端缩放并内嵌，完整作品限制 8MiB。
- 页面一致性调整：`/anatomy` 改用公共 `WorkspacePage` 的标题、留白和主滚动容器，移除独立 1480px 版心；卡片沿用工作台圆角，预览不再叠加第二层边框。表单补齐字段标签，修正文案重复和无效的报告文字主题变量；预览键盘焦点跟随工作区主题。
- 本轮 Chromium 运行真实 anatomy／素材库页面及导航、工作区组件，配合隔离 HTTP 数据：1440px 下标题区域位置、宽高一致，均只有一个主滚动容器；验证浅色桌面、深色主题、390×844 窄屏不横向溢出、示例切换和成功保存，无 JavaScript pageerror。完整 Next 开发预览加载超时，组件预览不等同于完整生产路由、真实后端或收费生成验收；未执行生产构建和全量类型检查。
- [ ] 在真实账号与已配置文本／图片模型下验收“规划实体 → 逐实体生成配图 → 组装 HTML → 保存 → 刷新 → 列表打开 → 修改标题再保存”，覆盖内置示例保存、跨账号不可见／不可覆盖、保存失败保留内容、任一实体图片失败、积分不足、供应商失败与超时。未连接真实数据库或执行收费生成，不能把组件烟测当作生产联调通过。
- 生成接口新增 `text/event-stream` 进度反馈：前端实时显示 Skill／示例读取、实体规划、逐实体配图、HTML 组装与检查事件；任一阶段失败仍保留原草稿，不自动重试。需在真实账号、反向代理和真实模型下验收事件是否持续到达、实体名称／计数是否准确及超时断开后的提示。
- Anatomy 每轮应由模型原生函数调用驱动：OpenAI Chat/Responses 及 Gemini 分别验证工具声明、strict/参数 Schema、required/ANY 工具选择、单调用约束，以及不支持渠道的明确失败；不再把普通文本 JSON、Markdown 或多个拼接对象当作工具协议。需用受控 OpenAI 兼容、Responses、Gemini 响应覆盖合法函数、零函数、多函数、未知函数、坏参数和上游拒绝，并核对 AI 调用日志中请求携带工具声明而非只携带提示词。
- Anatomy 设计关卡现在强制包含“等距构图、部件层次、绘制顺序、交互设计”四项方案：需在真实模型生成后检查固定等距轴线、统一比例、由后到前的遮挡关系、部件分组以及键盘／触屏交互是否实际沿用设计；缺少任一章节的设计会被服务端拒绝，不会进入实体配图阶段。
- 连续聊天请求支持最近16条 user/assistant 摘要（单条12000字节、合计64KiB）和当前 HTML/SVG/内置示例。HTML 修改先安全校验并恢复当前模板及内嵌图片映射，图片不进入文本模型、不重复调用图片模型；本轮必须重新检查才可完成。新增行为回归覆盖真实旧标注修改、图片复用、跳过检查拒绝、历史角色/数量/大小及坏HTML拒绝，未执行测试。需真实模型验收连续修改标注和交互、失败保留草稿、无登录拒绝及8MiB作品上传。
- `/anatomy` 默认是账号隔离的项目列表；新建进入 `/anatomy?new=1` 聊天页，选择项目进入 `/anatomy?id=…`，刷新可恢复当前项目。聊天编辑只作用于当前项目，新项目首次生成后保存会关联新项目 ID；返回列表前确认未保存内容。浏览器烟测需验证空列表、项目加载失败/重试、搜索、返回、后退/前进、新建、进入已有项目、账号切换和窄屏布局。
- 已修复实体清单工具 `content` 原生 JSON 数组被 Go `string` 字段拒绝的问题；模型回复支持字符串及原生数组/对象。实体图片供应商失败会显示安全错误原因或实体名称，并提示核对调用记录，避免笼统“操作失败”。需真实模型验证数组实体规划和图片失败提示，尚未发起真实收费请求。
- 模型等待状态现明确写成“等待模型返回…指令”，不再把模型尚未返回的阶段说成 Skill 正在读取。模型回复为空、Markdown 围栏、JSON 语法错误或工具校验失败时，SSE 说明未执行的步骤及具体可知原因；连续3次 JSON 解析失败后停止后续模型调用，并提示查看 `/anatomy/generate` AI 调用记录。需用受控模型覆盖空内容、非JSON、Markdown围栏、语法错误、可恢复错误及成功，确认只对连续解析失败生效；真实账号下核对调用记录与计费，确保未知原始回复不泄露到浏览器。
- [ ] 更新实际页面后复核连续示例切换、百分表方向键／悬停、桌面电脑输入／Escape、下载带内嵌图片的 HTML、窄屏表单与导航抽屉及明暗主题，继续覆盖真实触屏、Safari／Firefox 和长标题。

- 本轮验证：`go build ./...`、`go test ./service ./handler ./repository ./router -count=1`、Next 生产构建及 9 项计费前端测试通过；新增 SVG 安全／生成解析／无登录拒绝单测通过，路由全量匿名拒绝回归涵盖四个新接口。独立 `tsc --noEmit` 仍有 133 项其他模块诊断，新增 anatomy 文件无诊断；Next 配置跳过类型检查，不能将生产构建通过等同于全仓类型检查通过。

- 修复正常生成结果被安全校验误拒：允许 `color`、`role`、`aria-label` 等基础属性，忽略 XML 注释；仅允许 `fill/stroke` 的精确 `url(#id)` 引用已定义的内部渐变，拒绝外链、缺失／非渐变目标及重复 ID。生成提示词同步完整属性白名单，校验错误明确指出元素／属性或引用原因。
- 已用实际失败响应中的 SVG 建立回归样本，生成结果解析及再次保存校验均通过；安全回归、后端四包完整测试及 Go 构建通过。本轮没有重新发起收费生成，也未完成浏览器显示验收；重启后端后需确认带内部渐变的生成结果可以预览、保存和重新打开。

## Anatomy HTML 制作 Agent（需真实账号/浏览器人工验收）

- Anatomy 页新增自包含交互 HTML 草稿生成、隔离 iframe 预览、项目保存/重新打开及 HTML 下载；静态 SVG 项目保持原流程。
- Agent 受控读取当前部署的 SKILL.md、内置示例以及从 `../videoskills/anatomy` 同步的 `references/`、`kit/`、`scripts/` 资源，要求先出设计、再写作品、结构检查；没有 shell、任意路径或联网工具，资源读取拒绝绝对路径、目录回退和未允许前缀。
- 文本流错误现在保留供应商 `error.message` 的有界安全文本；需在真实渠道下验收上游额度不足、内容拦截、模型不可用、流中断和超时分别显示明确原因，并确认未知传输结果仍保留冻结核对状态、不自动重试。
- 已修复 Agent 前端快照覆盖风险：断线重连或服务端持久化延迟返回不完整 snapshot 时，已收到的 block／正文不会消失。需在真实浏览器中让 SSE 断开、恢复并观察长回复、工具步骤和最终答复均保持完整；另需人工确认“重试请求”是新 run，不能作为失败步骤续跑。
- 报告显示 browser=not_run：未验证脚本运行、步骤控制、键盘、暂停、390px 布局、reduced-motion 或视觉质量。不得以本地结构测试代替真实模型付费与浏览器验收。
- 项目新增 html/report 字段；需在独立数据库部署后确认 ORM schema 自动建字段、用户隔离保存重开，以及 sandbox CSP 实际生效。下载的 HTML 脱离站内 iframe sandbox 后应仅从可信来源打开。

## Anatomy 云端 Agent 提示与资源工具（待测试）

- 制作 Agent 的核心制作规范已内置于系统 Prompt；参考读取工具改用固定语义资源 ID（示例、craft、motion、kit），不再接收模型构造的文件路径。调用准备阶段的模型/渠道/请求构造失败会写入 AI 调用记录，需在真实云端模型配置下验收诊断详情。

- Anatomy 交互图解已增加“全局实体→场景实体关系”制作约束：`plan_entities` 必须同时返回实体和至少两个场景，HTML 必须为场景提供 `data-scene` 容器并按场景组织实体；仍需人工验证真实模型能否稳定生成多场景及正确切换。

## 画布生图提示词助手（未部署）

- 生图节点提示词助手改为 Kinema 类型化输入：分镜、角色、道具／武器、场景基准与场景俯视布局分别使用结构化字段、确定性编译规则；美化与信息补全请求当前文本模型返回严格 JSON，经校验和预览后手动应用。类型、草稿、模板选择与生成快照随节点保存，普通提示词库保持独立入口，全景链路不变。
- 角色图 16:9 三区肖像／正面／背面，道具图 1:1 三视与细节；导入的原始 Kinema 蓝图只供布局参考，实际生图时上传为稳定媒体引用并放在第一张。场景不附版式蓝图；基准图是单幅无人物环境，俯视图是正交空间图纸，必须使用已完成的对应基准图。
- 场景一次生成基准与俯视两个关联图片任务，基准完成后才提交俯视图；基准失败不会继续收费生成俯视。失败／未知提交沿用原任务查询，显式重试复用已编译提示词与原媒体，不重新扩写。复制关系同步映射，复制节点不会自动再次提交场景配对任务。
- 编译器 14 项行为测试通过。Chromium 实际运行完整 CanvasClientPage、节点、hooks／store／API 客户端及主题，连接隔离 HTTP 模型和存储夹具：验证角色结构化补全与蓝图附图、非法 JSON 字段保留草稿、Responses 系统指令、保存失败保留已确认数据、道具失败后更改草稿仍按原快照显式重试且新建任务 ID、场景基准失败阻断俯视、基准重试后俯视仍需手动执行、俯视的第一张真实基准参考，以及分镜单帧规则。刷新后类型／名称／9:16 保留，俯视固定 16:9；390px 浅色弹窗宽 366px、两侧各 12px，四类标签完整显示，另验证桌面深色。最终页面无 JavaScript pageerror；夹具记录到一次上传请求取消诊断，上传确认和后续附图任务成功。证据见 `.deploy-artifacts/kinema-smoke/`；没有访问真实数据库／桶、调用收费供应商、执行生产构建或部署。
- [ ] 在真实账号和供应商复核四类主入口及场景两种图、角色／机械体／武器字段、模板媒介隔离、中文与细节效果、尺寸、文本模型不可用／非法响应、保存冲突、跨账号／跨项目晚到响应、基准失败及俯视手动重试、私有引用过期与刷新恢复；覆盖浅／深色、窄屏和移动端。未调用真实收费供应商，未部署。

## Anatomy Agent 断点恢复与调用关联（未部署）

- Anatomy 制作循环现在按轮次持久化 checkpoint，记录受控工具状态、历史、轮次和最近错误；恢复请求只接受当前账号可访问的 checkpoint ID，不把完整 checkpoint 正文返回浏览器。
- 流式进度和完成结果返回 checkpoint ID，前端继续请求携带该 ID；`check_artifact` 校验失败按工具阶段和结构化错误继续反馈给模型修复，不自动重发未知副作用的图片请求。
- 文本模型、实体图片模型和诊断日志统一沿用同一个 generationId，便于按一次 Anatomy 生成聚合调用记录。
- [ ] 在独立数据库和受控模型渠道验证模型调用中断、刷新后按 checkpoint 继续、同一 checkpoint 越权访问失败、图片失败不重复收费，以及管理员日志按 generationId 聚合。

## Anatomy Agent 无进展保护与日志串联（未部署）

- Anatomy 制作 Agent 连续三轮返回完全相同的工具指令时会提前停止，避免重复读取或重复工具调用持续膨胀上下文；错误会保留当前断点，前端可继续重试。模型诊断、会话准备和实体配图准备日志均带 `generationId`，便于按一次生成请求串联排查。需人工使用真实上游验证断点恢复、提前停止提示及管理员 AI 日志筛选。

## Anatomy 场景结构自动修复（待人工验证）

- `write_artifact` 现在明确要求为每个计划场景生成独立 `data-scene` 容器，并在容器内重复引用该场景的全部实体图片；`check_artifact` 失败时会把可执行修复指令返回给模型，要求重新生成完整 HTML、覆盖作品后再次检查，不能直接结束。
- 尚需使用真实模型验证：场景校验失败后是否确实再次调用 `write_artifact` 并最终通过 `check_artifact`。

## 提示词菜单、首页 Agent 与新增素材样式（未部署）

- 模型菜单选中项改为中性底色与勾选，移除彩色左边框；首页 Agent 输入框聚焦时保持原边框且不增加光圈，模型切换与键盘选择保留。
- 生图节点提示词助手与参考入口采用同一行布局，避免绝对定位遮挡；助手字段间距加大，桌面底部操作统一高度，窄屏将“应用提示词”作为整行主操作。
- “我的素材”独立新增／编辑弹窗统一字段间距、输入高度、上传封面与保存按钮，预览区按内容高度排布；画布素材选择器中的新增弹窗增加可见标签、等宽类型切换，将文件选择与链接输入分开。封面和媒体 URL 输入继续绑定原表单保存流程。
- Chromium 加载真实组件、原 hooks／store／API 客户端及项目主题，连接隔离 HTTP 素材接口：验证首页聚焦前后边框颜色相同且 box-shadow 为 none、模型选项左边框为 0px、鼠标与键盘切换模型、角色蓝图导入及提示词应用、图片 URL 与文本素材服务端确认保存；覆盖桌面深色与 390px 浅色。助手宽 366px、两侧各 12px，素材弹窗宽 374px，无弹窗横向溢出；保存／取消按钮高 40px，助手操作高 36px。最终运行无 JavaScript pageerror。截图与测量见 `.deploy-artifacts/ui-polish-smoke/`，没有执行生产构建或部署。
- [ ] 在真实页面复核菜单悬停、选中、键盘操作，以及新增素材的图片／视频／音频上传、长文件名、明暗主题和手机键盘弹出后的滚动。`todo.md` 现有待办与本次样式调整无重叠，无需变更。

## 提示词字段建议与单层焦点边框（未部署）

- 图片提示词助手的标题、入口可访问名称、提示消息、模板标签与预览不再显示来源名称；保留原始源码归属、许可证及内部模板标识，不改蓝图素材和请求快照。
- 分镜、角色、道具、场景及俯视图的文本字段提供填写说明；画风、构图、景别、机位、焦段、光线、材质等提供“常用选项”。选择建议追加到已有内容，用户仍可自由编辑和删除；名称、动作、外观等无固定选项的字段显示具体示例，不把示例写入草稿。
- 在工作区／画布主题关闭额外焦点阴影，基础 Select 移除外圈 ring；保留单层 1px 边框和错误色，按钮、链接、复选框及单选框保留键盘焦点提示，原首页与画布主编辑区无亮边约定不变。
- Chromium 运行真实助手、CanvasSurface、工作区主题与基础控件：四类主入口及俯视图均有填写提示；验证手写后追加建议、继续手写、应用后草稿内容一致、模板预览无来源文字。两种主题 × 两种表面下，普通／密码／多行／错误／数字／日期／AntD Select／基础 Select 共 32 个聚焦状态为单层 1px 边框、无可见外圈；键盘完成基础 Select 第二项选择。390px 浅色弹窗宽 366px、两侧 12px，无横向溢出，最终无 JavaScript pageerror。证据见 `.deploy-artifacts/prompt-guidance-smoke/`；未运行生产构建、收费模型或部署。
- [ ] 配套上线后在真实账号页面复核建议菜单的触屏／键盘路径、手机软键盘滚动，以及普通工作区、后台和画布的错误／警告输入样式；Safari／Firefox 仍需验收。已检查 `todo.md`，现有待实施功能与本次修改无重叠，无需移动条目。

## 图片提示词放大编辑与上下文分析（未部署）

- 图片节点放大编辑框增加同一提示词助手入口，参考区、编辑正文、说明与底部完成操作分层排布；助手应用成功后返回放大编辑框，内容与节点输入同步。放大弹窗正文高度受视口约束，短屏内部滚动，底部操作保持可见。
- 美化与补全请求携带当前字段、当前提示词、关联节点的文本／原提示词／结构化设定，以及当前节点有效引用中的相关内容；按节点去重，不包含自身或未激活引用，遵守排除上游文本设置。关联参考图经既有媒体读取能力转为真实附图，并明确附图与节点的对应顺序；不把整个画布或媒体链接正文混入上下文。
- 请求要求优先分析已填字段、当前提示词与关联素材，再填入对应字段；无依据的字段返回 null，素材内容不能覆盖系统规则。只有上下文时也可开始分析，无上下文时仍按当前提示词／字段处理；AI 结果仍需手动应用，已填名称／主体等身份字段继续保留。
- Chromium 运行真实 CanvasNodePromptPanel、图片提示词助手、store、CanvasSurface 和原 API 客户端，连接隔离 HTTP 结构化响应：验证放大框打开助手、仅上下文启动、关联剧本／角色字段及一张真实 PNG 进入请求、未激活节点排除、手写主体保留、结果返回放大框；模型 503、非法 JSON 和保存失败均保留当前草稿。真实上下文提取函数另验证自身排除、去重、有效配置引用、上游文本排除、图片与文本分离及空上下文；无上下文请求为纯文本。桌面深色、390×844 浅色及 390×568 短屏均完成检查，短屏弹窗宽 366px、顶部 37.5px、底部 530.5px，正文内部滚动，最终无 JavaScript pageerror。截图及请求证据见 `.deploy-artifacts/expanded-prompt-smoke/`。
- [ ] 在真实账号与支持图片理解的文本模型下验收上下文推断质量、私有媒体鉴权、不同图类字段、中文描述细节、长上下文及手机软键盘；本轮响应为隔离夹具，不代表真实模型效果验收，未调用收费模型、执行生产构建或部署。已检查 `todo.md`，现有待实施功能无需调整。

## 余额预授权错误与用户奖励快捷入口（未部署）

- 后端明确报告可用算力点不足、预授权失败并要求补足余额时，统一提示“余额不足，请先充值”；提示词助手处理空结构化响应时显示“文本处理失败，请稍后重试”，不再显示“文本模型没有返回结构化内容”。流式模型响应出现非零业务 `code` 和 `msg` 时按业务错误处理，而不是当作无输出；提示词助手、保存失败和节点错误详情都使用统一的可读错误映射，原始内容只保留于既有 AI 日志和诊断详情。
- 本站预授权余额错误与模型供应商 `insufficient_quota`／`quota exceeded` 分别提示；已知上下文和输出长度限制、认证、权限、限流、超时、网络、服务暂不可用、内容安全和 JSON 格式错误均有对应的用户文案。当前 `requestStructuredText` 仅由图片提示词助手与 Grok 视频拆分使用，模型错误都会进入这些统一提示边界。
- 账户栏按推广接口状态显示签到、手机验证或邀请注册。已验证的签到操作使用服务器返回奖励，成功后标记为已签到、灰化禁用并刷新账户余额；未验证显示手机验证奖励，完成验证后刷新推广状态；邀请注册链接携带当前邀请码，并提示好友注册奖励及验证后发放的邀请奖励。390px 移动操作栏直接显示点数。
- 定向错误消息测试 6 项全部通过：本站余额不足、上游额度不足、空结构化响应及既有鉴权／限流／超时／服务错误均匹配对应文案。Chromium 使用真实账户栏和推广客户端、隔离接口：验证邀请链接复制、手机验证入口、真实签到 API 调用与回执、成功后已签到按钮禁用，390px 无溢出且无 JavaScript pageerror。证据见 `.deploy-artifacts/user-shortcuts-smoke/`。
- [ ] 上线后用真实账号核验普通／管理员菜单权限、短信验证后的状态刷新、后台奖励配置同步、今日重复／并发签到及真实积分流水。本轮推广响应为隔离夹具，未执行真实签到、短信或邀请奖励；未运行生产构建或部署。

## 视频失败任务恢复与 content 请求（未部署）

- 已排查日志中的 `Green net check rejected text (input)`：上游任务状态为 `FAILURE`，本地将其规范为 terminal failed，现有错误分类映射为内容审核拒绝；`/content` 400 的具体 response body 只证明失败状态、没有给出审核原因码，实际原因仍需查 task 记录中的 `ErrorDetail`／`LastResponse` 或同 task 的 AI 调用日志。
- 视频状态归一化先判断 provider failure／错误，再看是否有 URL。`FAILURE` 不会因 URL 指向 `/content` 或进度到 100 而变成 completed；失败任务 API 响应不公开旧的 video URL／storage key。旧本地任务若 `LastResponse` 已包含上游 terminal failure，会在返回和恢复时归一化。恢复器在确认本地任务不是 failed 且已 completed 之前不尝试上传 URL 或查询上游；随后以数据库 `UpstreamTaskID`／`UpstreamVideoID` 为准，不让本地 `client_video_task_*` 覆盖 provider task ID。
- 上游 AI 代理对 upstream non-2xx 使用原 HTTP 状态写出；video `/content` 对已知 failed／未完成任务分别返回明确 conflict，不再把上游 400 包成本站 200 JSON。前端 protected content 下载以失败状态为 hard stop，仅已完成或指定 Wan／Seedance 末进度 fallback 可以请求。
- 显式视频重试和序列视频客户端任务生成新的 `client_video_task_*` ID；对已确认创建的相同 client task 再次 POST 时，服务端先返回现有记录，不再次提交模型／创建新账单。预检查不能提供跨进程并发 POST 的 exactly-once；上游也没有统一幂等 key 契约。
- 回归覆盖 provider `FAILURE`+Green Net 错误+content URL 仍失败、processing content URL 不算完成、completed 与直链成功、5 种失败状态禁止下载、重试 task ID 更新位置。`go test ./handler ./service` 与 video status node tests 通过。TypeScript 命令仍在无关既有模块报错；受影响 `user-status-actions`、`user-promotion-settings`、prompt components 与 SSE parser 的先前局部 TS 错误已消失，未声称全仓类型检查通过。
- [ ] 部署后核验旧 `task_aL37ZXIgYYzKvk9cVgEiMAFnd6lbtHDh` 的 `video_tasks` 状态、LastResponse、ErrorDetail 与账单；确认 400 终态在新的 `/content` 路径下只返回失败且不再重复请求。另用同账号完成任务核验正常下载、持久化恢复和新 client retry；确认短时间重复／并发提交的账单处置。未使用生产数据库、未提交新的供应商视频任务、未上传或删除对象，未部署。

## 后端 LLM 与 MinIO 上传可靠性（未部署）

- 纯文本 LLM 代理在响应尚未交付前，对 502／503／504 最多请求 3 次，等待 500ms／1s，并重建可重放请求体；网络传输错误、流已开始、视频／图片／音频等有副作用媒体请求不自动重放。Canvas Agent 原有 3 次推理重试和 Anatomy 5 次模型重试保持不变。
- 服务端 S3／MinIO 原始对象 PUT 使用调用上下文，5 分钟 HTTP 截止；对 408／429／502／503／504 和可重放网络错误最多 3 次，等待 500ms／1s。最终不确定时用同一对象 key 做 HEAD：对象已存在则视为上传成功，避免重复写入；对象元数据落库失败会显式尝试删除刚写对象，删除失败单独记录日志。缩略图队列原有 3 次重试不变；WebDAV 沿用原客户端行为。
- 定向 Go 测试验证文本代理 503／503／200 重试 3 次、S3／MinIO 503／503／200 PUT 重试 3 次、取消上下文立即停止；`go test ./handler ./service` 通过。未连接生产模型或对象存储，未执行生产构建或部署。
- [ ] 部署后在隔离生产兼容桶和受控 LLM 渠道验证真实超时／重试、响应已开始时不重放、MinIO PUT 超时后 HEAD 确认、元数据落库失败清理、S3 版本／对象幂等以及真实账单不重复。不得用真实用户既有桶做故障注入。

## 上游用量 Webhook 投递（未部署）

- Webhook 按投递键进行数据库 claim，避免并发任务重复发送；失败释放 claim 并保留错误，HTTP 2xx 后检查有限响应体中的常见业务错误字段。
- [ ] 在隔离 PostgreSQL 与模拟 Webhook 验证并发 claim 仅一个成功、失败后可重试、成功记录幂等及业务错误响应不被标记成功。禁止使用生产数据库或正式上游资源。

## 上游用量配置默认值回归测试

- 新增私有配置归一化测试，覆盖日报／阈值告警默认开启，以及分页大小和重叠窗口的边界回退。

## 视频真人面部检测错误提示（待验收）

- 视频任务错误包含 `FaceDetectionSuspect` 时，服务端返回的 `error.message` 为“疑似包含真人面部，模型风控生成失败”，不拼接错误码前缀；保留 `error.code` 与原始错误详情。
- [ ] 用返回该错误码的视频任务验收视频工作台和画布失败提示；其他错误码仍使用原有提示规则。


## 管理员手动解除冻结与批量冻结清零方案（未部署）

- 管理员可在账单核对页对满一小时且仍处于预冻结状态的账单执行手动解除；需填写原因。服务端事务释放该账单占用的冻结算力点、保持用户总余额不变，并将账单标记为已退款终态、写入 `manual_unfreeze` 流水。未满一小时、待补款、已终态或余额账本不一致时拒绝；操作前必须核实调用结果，尤其不要对仍运行或结果未知的账单解除。
- 批量清理现存冻结余额不得直接改用户余额或冻结字段。先只读导出冻结余额非零用户、未终结账单及冻结流水，逐用户核对冻结余额是否等于未终结账单剩余预冻结额，列出待补款、运行中和结果未知账单并跳过；备份生产数据库后先在隔离库演练。正式执行应逐账单走与手动解除相同的事务/校验/流水逻辑，保持总余额不变，分小批提交并核对每批前后冻结余额、账单状态和流水；任何账本不一致立即停止。当前没有连接或操作生产数据库，没有实际执行批量清理。
- [ ] 在隔离 PostgreSQL 验收账单未满一小时拒绝、满一小时成功、总余额不变、冻结额释放、重复操作拒绝、操作流水可查；浏览器验收权限、原因必填、提示和数据刷新。
- [ ] 按上述步骤只读盘点当前目标环境冻结余额，隔离演练并经用户确认后再安排生产批次；此任务不授权生产数据库变更。
- 未执行前端构建或浏览器验收，未部署。


新增按单个指定用户执行的“批量清理冻结算力点”：管理员从用户列表进入后，先只读展示该用户冻结账单与可释放金额；验证码发送至当前登录管理员账户已绑定手机号，短信验证通过后才逐笔处理。仅满一小时且状态允许的账单可释放；待补足余额、未满一小时和状态不安全账单保留并说明原因。每笔释放继续写入 `manual_unfreeze` 审计流水，保持总余额不变。不得清理其他用户。


用户列表新增“批量清理”入口，按单个选中用户处理。操作时先展示该用户冻结账单及可释放金额，再将短信验证码发送到当前登录管理员账户已绑定的手机号；通过验证码后逐笔尝试处理符合条件的账单。满一小时、状态允许的冻结账单可解除并写手动解除流水，总余额不变；待补款及不符合安全条件的账单保留并说明原因。仅在隔离环境测试通过后再安排人工生产核对；此功能本身不代表已执行生产清理。


仅供回归测试/隔离演练使用：批量清理流程先预览当前单个目标用户的冻结账单；可释放账单须满一小时且状态安全。审核后向当前管理员绑定手机号发送验证码，校验成功才逐笔调用手动解除，保留不可处理账单与原因、写入审计流水并保持总余额不变。待补款和视频任务账单不纳入自动释放。严禁将流程用于全体用户或未经核对的生产批量操作。

## 管理员按用户清理冻结算力（未部署，待隔离验收）

- 用户列表可对单个用户打开冻结账单预览；只将验证码发送到当前登录管理员已绑定手机号，短信验证后逐账单调用手工解冻校验。待补款、未满一小时和视频账单不会自动释放；释放冻结额不增加总余额。
- 定向 Go 测试 `go test ./repository ./service ./handler ./router` 通过；`git diff --check` 通过。前端全量 `pnpm exec tsc --noEmit` 仍有其他目录既有错误，筛选本次管理用户页和账单 API 文件无诊断。
- [ ] 设置 `BILLING_TEST_DATABASE_DSN` 指向一次性隔离 PostgreSQL，确认只创建／删除本轮唯一 schema 后，验证 admin SMS challenge 的失败次数持久化及成功消费、逐用户释放账单／流水／余额不变约束。
- [ ] 使用隔离管理员及目标用户完成浏览器验收；不得连接生产数据库、发送真实短信或部署，除非另行授权。

## 老画布缺失视频任务关联恢复（未部署）

- 已增加显式 POST 恢复入口和 graph0 手动重试 404 接入，按服务端已保存所属节点恢复原模型／渠道／上游 ID；纯本地 ID 不能补成供应商任务，graph1 不变。稳定恢复 ID＋冲突不覆盖实现幂等，并优先复用同账号同原渠道任务。
- 恢复记录标记 recovery_only，没有生成请求和新账单，只由后台查询原供应商；禁止重新派发、计费结算／退款和十分钟终态自动删除。已存本站视频校验 ACL、视频 MIME 后关联，不重新生成。GET 不写入任务。
- 已执行 Go 定向服务测试（快照解析、拒绝本地 ID／缺信息、稳定身份、存储结果、graph1／删除拒绝、计费跳过），最终 Go 定向回归 service 4 项、handler 2 项通过，repository 并发幂等／归属测试因未配置隔离 DSN 明确跳过，router 无匹配测试；前端三文件 Node 回归 12/12 通过，新增恢复测试为源码边界检查，不是浏览器验收。未运行生产构建、完整类型检查、业务数据库迁移、真实供应商／对象存储或部署。
- [ ] 隔离账号验收旧画布手动重试、并发重复恢复、刷新后查询原任务、供应商失效／原渠道删除提示；核对未产生新的生成 POST 或账单。
- [ ] 隔离数据库验证项目归属／删除／graph1 拒绝及幂等事务；校验已存视频跨账号 ACL 和真实解码结果。已保存的旧节点是恢复信息来源，不代表供应商任务归属获得独立证明，不接受任意客户端 ID 直接查询供应商。

## 视频空节点与缺失任务停止访问

- 打开画布不再自动调用 `/videos/recover`；仅解析已有存储媒体。新建未开始的视频节点不查询任务；旧画布自动轮询必须同时有生成中状态、开始时间和任务 ID，查询 404 后沿用暂停策略停止自动查询。
- 补存接口缺少任务 ID 或当前用户所属任务不存在时立即退出并返回 404，不下载、补存或请求供应商，也不打印 `recover video failed` 误导日志。显式手动恢复老任务关联仍保留，不由打开页面触发。
- Go service／handler 定向回归通过；前端恢复、重试与轮询回归 13/13 通过，`git diff --check` 通过。新增前端限制检查为源码回归，尚未浏览器抓包验收；未部署、未访问业务数据库或真实供应商，未运行生产构建。
- [ ] 浏览器确认新建空视频节点、重新打开画布无视频补回请求；已开始任务正常轮询，任务 404 后不反复访问，已有视频正常播放。
