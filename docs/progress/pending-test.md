---
title: 待测试
description: 当前版本已实现但仍需人工验证的变更项
---

# 待测试

## S3/MinIO 预签名媒体直传与视频参考

- 在 `.env` 配置完整的 `STORAGE_PROVIDER=s3`、`STORAGE_ENDPOINT`、`STORAGE_REGION`、`STORAGE_BUCKET`、`STORAGE_ACCESS_KEY`、`STORAGE_SECRET_KEY`、`STORAGE_USE_PATH_STYLE` 和 `STORAGE_PUBLIC_BASE_URL`；上传 Endpoint 必须可由浏览器访问，Public URL 必须是浏览器和外部 AI Provider 可访问的绝对 `http(s)` URL。
- 验证 `STORAGE_USE_PATH_STYLE=true` 时 MinIO 的预签名 PUT 可用；关闭该选项时 S3 virtual-host-style 的预签名 PUT、HEAD 确认可用。
- 登录用户上传图片、视频、音频及其他文件后，浏览器 Network 中的文件体应直接请求 MinIO/S3，而非携带文件体请求 `/api/v1/files`；完成接口返回的 URL 和 `storage_objects.public_url` 均应为公开直链。
- 验证 MinIO/S3 CORS 允许浏览器对上传 Endpoint 发起带 `Content-Type` 的 PUT，并允许服务端 HEAD 已上传对象。
- 未登录或 guest 用户不可申请上传；完成确认必须拒绝伪造或其他用户对象键、过期或未申请的对象键、错误 MIME、错误大小及不存在对象。
- Access Key 和 Secret Key 只能存在于服务端环境变量，不能出现在 `/api/settings`、`/api/storage/config`、预签名/完成响应或前端网络响应中。
- `VIDEO_REFERENCE_INPUT_MODE=url` 时，Grok、CogVideoX、Kling 和其他支持 URL 的视频请求应使用 `storageKey` 解析出的公开 URL，不默认发送 `data:image/...`。
- `VIDEO_REFERENCE_INPUT_MODE=data_url` 时，支持 data URL 的视频渠道应强制发送 data URL；Gemini Veo 等仅接受 Base64/inline data 的渠道也应始终发送 data URL。
- 验证公开 URL 不可用、仅有 `blob:` URL、内网 URL 及仅支持 Base64 的渠道均会正确降级为 data URL，Agnes Video 2.5 仍会明确要求公网 URL。

## H32API 视频渠道

- 管理后台渠道协议仅提供 `H32API`，不再显示或接受 `KIE`、`METASO`；H32API 默认地址为 `https://ailili.chat`，模型列表仅返回 `MiniMax-H3`。
- 使用 `MiniMax-H3` 创建视频时，确认上游请求为 `POST /v1/videos?async=true`，请求体包含 `model`、`prompt`、`content`、`resolution`、`duration` 和 `ratio`。
- 轮询 H32API 视频任务时，确认请求为 `GET /v1/videos/{taskId}`；首尾帧和多模态参考素材仍保持互斥，公开对象存储 URL 优先作为媒体输入。
- 原 KIE 渠道、KIE 上游文件直传、KIE Kling/Seedream 特例和相关模型不再可选或调用；APIMart 的视频与图片渠道保持可用。

## 画布登录保护

- 登录状态清除后，访问或停留在 `/canvas`、`/canvas/{id}` 必须立即跳转到 `/login?redirect=...`，画布编辑器不应继续渲染或接受修改。
- 退出登录不会删除浏览器本地画布；重新使用同一账号登录并开启用户数据同步后，确认本地项目与云端项目按现有同步规则恢复。

## Agent Skill 后端基础链路

- `GET /api/agent-skills` 只返回启用的系统 Skill；系统 Skill 文件读取拒绝非法路径、非文本扩展名和停用 Skill。
- 登录用户通过 `/api/v1/agent-skills` 只能查看、保存和删除自己的用户 Skill，不能跨用户或操作系统 Skill。
- 管理员可通过 `/api/admin/agent-skills` 管理系统 Skill；保存 Skill 与附属文件应保持事务性，删除后不遗留附属文件。
- 验证中文正文按 Unicode 字符数限制，附属文件路径不接受绝对路径、路径穿越、反斜杠或 `SKILL.md`。

## Agent Skill 前端链路

- 首页和画布助手工具栏都可打开 Skill 弹层，使用“个人 / 通用”双 Tab 和可滚动 List 展示用户与系统 Skill，显示描述和选择状态，停用 Skill 不可选择。
- 已选 Skill 会显示在输入框下方，可直接移除；入口显示已选数量（最多 5 个），让用户明确知晓它们将作用于当前 Agent 对话。
- Skill 选择只对当前发送有效；发送 Agent 请求时，已启用且被选中的 Skill 正文会作为“本轮用户主动启用的 Skill”追加到系统提示，随后选择状态立即清空，刷新、切换或重开历史会话都不应恢复。每次发送应将实际生效的 Skill ID 快照保存到用户消息，消息气泡应显示使用的 Skill；标签悬停时应有主题化反馈并展示描述。
- 选择多个 Skill 时，所有 Skill 的完整正文都应注入本轮 system prompt，注入顺序应稳定；禁用 Skill、已删除 Skill 或不再存在于当前列表的 Skill 不应被注入。
- 通过 `read_skill` 按需读取的 Skill 正文应实际进入后续 Agent 推理上下文，并能影响后续回答或工具操作；读取 Skill 附属文件时应保持相对路径解析，不能访问 Skill 目录之外的文件。
- Skill 正文较长或包含 Markdown、代码块及非 ASCII 字符时，应保持内容完整，不破坏 system prompt、协议消息和工具调用。
- Skill 列表请求失败或返回空列表时，不应清空此前已选 Skill；恢复可用后应继续按已加载且启用的 Skill 校验选择。
- 开发环境浏览器 Console 中应能看到 `[Canvas Agent] LLM 请求` 分组，包含最终 system prompt、protocol messages、工具定义、模型和消息角色摘要；工具或图片兼容性降级重试时应显示新的 attempt。
- 未登录或 Skill 接口不可用时，画布助手仍可正常使用内置 Skill；登录后可加载自己的用户 Skill。
- Skill 选择最多 5 个；长会话压缩时不会保留孤立的工具结果消息，工具执行后的 state 和协议上下文会通过 checkpoint 保存。
- 管理员将文本渠道设为 Responses 协议后，流式和非流式响应都会保存完整 `output` 项；其中 reasoning 加密项会原样用于后续轮次续接，可读摘要仅在供应商返回时展示。需分别使用支持 reasoning 的渠道验证流式摘要、工具调用和多轮续接。

## PostgreSQL 专用构建

- SQLite 和 MySQL 驱动已从后端构建依赖中移除。
- 验证 `go build -o infinite-canvas-server .` 可以完成编译。
- 配置 PostgreSQL `STORAGE_DRIVER` 和 `DATABASE_DSN` 后启动服务。
- 验证数据库自动建库、`AutoMigrate` 和 `/api/health`。

## Manage 模型与 NewAPI Token 管理

- `/admin/users` 的用户详情可查看同步 Token 元数据、全局模型和用户模型启用状态。
- `/admin/models` 支持全局模型新增、编辑、启停、排序和删除。
- 需要使用管理员账号验证 Token 元数据不包含明文 TokenKey，并验证用户模型权限开关对 `/api/models` 查询结果的影响。

## NewAPI 用户同步

- 登录用户可调用 `POST /api/auth/newapi/sync` 手动刷新 NewAPI Session 和 Token 元数据。
- Session 失效时，服务端使用加密密码自动重新登录并更新 Session；失败会记录重新认证状态。
- 同步接口只返回用户名、Token 数量、同步时间和错误状态，不返回密码、Cookie 或 TokenKey。

## 普通用户云端渠道

- 登录后的普通用户与管理员统一使用后台配置的云端渠道。
- 用户配置弹窗不再显示本地直连模式或渠道切换入口；URL 中的 `baseUrl`、`apiKey` 本地渠道参数会被忽略。
- 需要分别使用普通用户和管理员账号验证模型列表、文本/图片/视频/音频请求均走云端渠道。

- 画布助手可关闭“自动提交媒体生成”；关闭后 Agent 只创建并选中图片、视频或音频节点，不会立即发起生成任务，确认后可通过节点操作手动提交。

## Agent Skill 管理后台

- `/admin/agent-skills` 通过拖入或选择一个根目录导入系统 Skill：递归识别每个包含 `SKILL.md` 的目录，并批量创建、自动启用为独立系统 Skill。
- 导入从 `SKILL.md` frontmatter 读取 `name` 和 `description`；缺失名称时使用目录名，正文使用 frontmatter 之后的内容，其他 UTF-8 文本文件及目录按相对路径作为附属树保存。
- 管理页不再提供手工输入正文、名称、排序或附属文件 JSON 的编辑器；可刷新列表和删除已导入的系统 Skill。
- 服务端校验目录/文件安全相对路径、重复路径、文件 UTF-8 与长度限制，目录不能携带内容；删除 Skill 后附属文件应同步删除。
- 需要人工验证多 Skill 根目录、无 `SKILL.md` 目录忽略、frontmatter 回退、非法附属路径提示、含目录的附属树保存及删除级联行为。

## 用户 Skill 管理

- `/skills` 仅登录用户可访问，通过拖入或选择根目录批量导入自己的 Skill：每个包含 `SKILL.md` 的目录都会创建为独立个人 Skill。
- 导入规则与系统 Skill 一致：读取 frontmatter 的 `name`、`description`，缺失名称时使用目录名，正文和附属目录树按相对路径保存；嵌套 Skill 不会被父 Skill 吸收。
- 个人 Skill 页面使用“个人 / 通用”两个 Tab：个人 Tab 支持拖入目录导入、刷新和删除；通用 Tab 只读展示系统 Skill，列表过长时可滚动。
- 个人页面不再提供手工编辑名称、正文、排序或附属文件的表单，可刷新列表和删除自己的 Skill。
- 服务端继续从登录用户上下文绑定所有权，需人工验证多 Skill 导入、用户之间资源隔离、非法路径提示、附属文件保存和删除级联行为。

## 画布右键菜单与剪贴板素材

- 在画布空白处右键，确认菜单提供上传、添加节点、撤销、重做和粘贴；撤销/重做禁用状态应与工具栏及 `Ctrl/Cmd+Z`、`Shift+Ctrl/Cmd+Z` 一致。
- 从系统剪贴板粘贴图片、文本、视频或音频时，应直接在右键位置生成对应画布节点；其他文件类型不应生成节点。
- 右键“上传”选择图片、视频或音频后，应在右键位置生成对应素材节点；“添加节点”应在该位置打开节点选择面板。
- 选中的连线及新建连线预览应显示彩色流动虚线；其他普通连线保持静态，减少动态渲染开销。

## 首页布局与提示词展示

- 首页应复用统一页面背景、最大内容宽度和左右边距；Banner、输入区与提示词展示区在各屏幕宽度下保持对齐。
- 小屏幕下 Banner 高度应收紧，输入区与 Banner 的垂直间距应更紧凑；首张提示词卡片不应维持大图跨格布局。
- 首页应展示主标题与说明层级；“提示词库”为主操作，“提示词仓库”为次级外链操作。
- 提示词为空时应显示空状态；提示词卡片悬停、键盘 Tab 聚焦及 Enter/Space 激活时均应有明确反馈。

## 顶部导航与画布顶部空间

- Logo、桌面导航及用户操作区应沿同一垂直中心线对齐；登录、主题、配置和账户入口的可点击区域及 hover 反馈应保持一致。
- 中窄屏幕应隐藏桌面导航并保留导航抽屉入口，导航链接与用户操作区不应互相挤压。
- 当前导航项应以字重和细底线明确标识；所有导航、Logo 与用户操作入口 Tab 聚焦时应显示可见焦点环。
- `/canvas` 与 `/canvas/:id` 的主要内容起点应保留同样的 64px 顶部空间；详情页无需显示全局导航栏。

## 画布助手面板与 Composer

- 助手面板头部、消息区和 Composer 的横向内边距应保持一致；普通、运行中、失败和空会话状态在浅色与深色画布主题下均应清晰可辨。
- 用户与助手消息气泡应使用当前画布主题的激活色、面板色和描边色；历史会话的删除操作保持轻量图标按钮，并在悬停或键盘聚焦时可见。
- Composer 底部的上传、Skill、图片、视频和自动提交控件在窄面板中应自动换行，不应挤压、溢出或遮挡发送按钮。
- Skill、图片和视频设置入口应保持相同的 32px 高度、圆角、字重和轻量 hover 反馈；Skill 弹层宽度应随窄视口收缩，Tabs 间距和列表行高应易读。
- 深色主题下 Skill 描述和说明文字应保持足够对比度，不再依赖 `text-black/45` 或 `dark:text-white/45`。

## 全局主题与 Ant Design 组件

- 浅色和深色模式应分别提供一致的页面背景、面板背景、节点背景、边框、主交互色与弱文字色；共享页面背景和内容卡片切换主题时不应出现独立的石板色分支或色块跳变。
- Button、Tabs、Switch、Popover 与 Modal 应跟随全局 Ant Design 主题使用同一面板、边框、弱文字和主色体系；弹层与对话框在两种主题下都应具备足够对比度。
- 画布助手 Composer 中的悬停反馈和 Skill 说明文字应使用全局语义 token，在浅色和深色画布主题下均保持可读性。
- 画布 Agent 上下文应只保留最多 80 个节点、120 条去重连线；节点标题、文本、Prompt、错误信息和媒体引用均应按长度限制；整体序列化上下文不超过约 16,000 字符。
- Agent State 发送前应过滤不存在于当前画布的选中、批准和引用节点 ID；模型返回的节点 ID 应自动去重，删除节点后旧引用不应继续进入后续请求或 checkpoint。
- 长计划、brief、重复任务 ID 和异常节点数据应被裁剪或去重；多轮对话中应验证上下文仍以当前真实画布状态为准，而不是沿用失效的历史状态。

## 用户默认文本模型

- 用户模型权限关系新增默认文本模型标记；保存个人设置中的 `textModel` 时，会同步更新该用户对应的启用模型权限。
- 读取用户配置时，若权限关系存在默认文本模型，返回值应以该模型为准；模型选择变更后刷新页面仍应保持选择，不应被模型列表首项覆盖。
- 需要验证无权限模型、停用模型和管理员模型列表场景：默认值只能指向用户有权限且启用的文本模型。

## 用户配置结构化存储

- 保存用户模型配置后，`user_configs` 应将生成参数写入 `generation_options` JSONB，将 `active/image/video/text/audio_channel_id` 写入独立字段；旧 `model_config` 不再作为新写入来源。
- 读取用户配置时，接口返回的 `modelConfig` 应继续包含生成参数、渠道 ID 和权限关系中的默认文本模型，现有前端配置不应丢失。
- 需要验证历史仅有 `model_config` 的用户配置仍可读取，新旧配置结构切换后刷新页面和同步数据均正常。
- `textModel`、`imageModel`、`videoModel`、`audioModel` 保存后应分别更新 `user_ai_models` 对应类型的默认标记；同一类型最多保留一个默认模型，不同类型之间互不影响。
- 画布助手发送含 Skill 的消息后，当前 Skill 选择应立即清空；切换会话、刷新页面或下一次发送均不应自动恢复，历史消息仍保留该消息实际使用的 Skill 快照。
- 默认模型必须属于用户已启用且类型匹配的模型关系；读取配置时四类默认模型均应从关系表恢复。

## 画布子组件主题 token 统一

- 画布库、项目卡片、删除确认、侧栏、素材选择器、蒙版编辑对话框和画布顶部控件已统一读取 `canvasThemes`，不再使用 `stone-*` 或 `dark:*` 主题分支。
- 手动验证浅色/深色主题下的画布库、节点侧栏、素材选择器、项目卡片、蒙版编辑和顶部按钮，确认背景、边框、文字、悬浮态及遮罩对比度正常。

## 登录后服务端存储与生成门禁

- 图片、视频、音频参考文件及生成结果必须登录后上传服务端；服务端上传失败时不得展示成功结果、写入生成历史或加入素材。
- 画布图片任务只有在所有上游图片 URL/Base64 内容均已由服务端上传 MinIO/S3 后才标记为 `completed`，任务返回的 `url`/`image_urls` 必须是服务端存储 URL，不得包含 Base64；任一张上传失败时任务应为 `failed`。
- 未登录访问图片/视频生成时应被拦截，并清理旧的未登录本地生成历史；登录后历史只从服务端恢复。
- `/api/anonymous/files` 不再注册，前端不得调用匿名文件存储接口。
- 手动验证未登录生成、上传失败、登录后生成图片/视频/音频，以及服务端历史恢复和素材引用均符合上述规则。

## 用户切换本地数据隔离

- 使用两个不同账号依次登录同一浏览器，验证画布、素材、图片/视频生成历史、工作流、文件 Blob 缓存和 S3/WebDAV 配置均按 `user.id` 分区；B 不得显示或读取 A 的本地数据。
- 在 A 的画布、素材、图片/视频历史加载尚未完成时切换至 B，确认 A 的异步响应不会覆盖 B 的界面或写入 B 的 localforage 分区。
- A 登出后访问首页、图片、视频、素材、提示词、工作流、画布或 Skill 页面均应跳转登录；未登录状态不得读写业务 localforage 数据。
- A 切换到 B 后，确认 A 的画布项目不会被合并或同步到 B 的云端账号；B 仅加载自己的本地分区与云端数据。

## 视频工作台模型提交

- 在视频工作台选择 `MiniMax-H3` 后，等待账号配置异步加载完成再点击生成；浏览器控制台 `[Video Workbench] submitting video` 的 `selectedModel`、`requestModel`、`requestVideoModel` 均必须为 `MiniMax-H3`，后端 AI 调用日志的 `/videos` 模型也必须一致，不能回退为 `grok-imagine-video`。
- 选择历史记录预览或重试时，工作台显示模型与重新提交的模型必须使用该记录的模型。

## 画布视频模型选择

- 当前用户已启用的 `MiniMax-H3` 必须出现在“默认视频模型”和画布视频节点的模型下拉中；候选以 `/api/models` 返回的当前用户视频模型目录为准。
- 在全局默认仍为 `grok-imagine-video` 时，将画布视频节点模型改为 `MiniMax-H3` 并生成；新建视频节点的模型元数据、浏览器请求以及后端 AI 调用日志的 `/videos` 模型都必须为 `MiniMax-H3`。
- 未指定节点模型时，画布视频节点仍使用当前用户保存的默认视频模型。

## MiniMax-H3 账号代理协议

- 选择 `MiniMax-H3` 时，创建和轮询必须与 Grok 一样走 `/api/v1/videos` 账号代理及当前用户绑定的 NewAPI Token，不依赖 `h32api` 或 `grok2api` 渠道。
- `/videos` 的 MiniMax-H3 请求体必须是 JSON，包含 `model`、`prompt`、`content`、`resolution`、`duration`、`ratio`；其中 `content` 以 text 项开头，首尾帧与多模态参考必须按 `h3.yaml` 的 role 规则互斥。
- 管理后台渠道协议不再显示或接受 `Grok2API`；Grok 模型仍通过 NewAPI 使用其模型专用请求参数。

## MiniMax-H3 成品回填

- H3 状态接口返回 `completed` 但未携带视频 URL 时，任务必须继续保持处理中；后端使用创建响应的原始任务 ID 请求 `/videos/{id}/content`，取得 `video/mp4` 后上传对象存储并回填任务 URL。
- 画布 H3 视频节点应在对象存储 URL 回填后从加载中切换为成功并显示可播放视频；上游状态响应的后续 `task_id` 不能覆盖创建响应中的原始轮询 ID。
