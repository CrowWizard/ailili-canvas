# 网页 Agent 迁移至 Harbor 服务端计划

状态：已按计划实施，人工验收项记录于 `docs/progress/pending-test.md`。固定 Harbor `v1.32.1`，使用公开 SDK 嵌入现有 Go 服务；Go 工具链提升为 `1.27.2`。

规划分支：`plan/harbor-server-agent`。

实际接入：Harbor 管理模型循环、上下文、原生审批和停止；业务层管理画布/媒体工具、账号授权计费、会话与 SSE 投影。后端重启将活动执行标为 interrupted，不自动恢复丢失的本轮 BYOK 凭据。下述现状与调研章节保留为实施前的决策依据。

## 1. 目标

将当前浏览器中的 Agent 模型调用、推理循环、工具调度、Skill 注入和会话执行迁移到 Go 服务端，由 Harbor 承担 Agent 运行机制。

网页继续使用当前画布和助手面板，负责输入、引用选择、消息与执行进度展示、确认交互以及画布结果呈现。服务端实际执行画布和媒体业务操作，避免把模型循环搬到后端后仍依赖浏览器回调才能完成工作。

迁移需要覆盖当前 Agent 全部工具和主要交互，保留系统/个人 Skill、首页首轮请求、节点引用、图片理解、媒体自动提交开关、生成参数、停止操作和删除确认。

## 2. 已确认的现状

### 2.1 网页端

- `web/src/app/(user)/canvas/agent/canvas-agent-runtime.ts`：最多 12 步的模型循环、工具结果反馈、一次协议纠错、会话 checkpoint 和创作阶段更新。
- `web/src/services/api/canvas-agent.ts`：文本模型请求、Chat Completions / Responses / Gemini 适配、流式读取、Tool Calling 与 JSON 回退。
- `web/src/app/(user)/canvas/agent/canvas-agent-tools.ts`：工具白名单、参数 schema、整批参数校验、JSON 修复及操作文案。
- `web/src/app/(user)/canvas/agent/canvas-agent-skills.ts` 和 `agent/skills/`：CORE、默认 Workflow 及创作规则。
- `web/src/app/(user)/canvas/components/canvas-assistant-panel.tsx`：发送消息、选择 Skill、调用 runtime、删除确认和执行结果展示。
- `web/src/app/(user)/canvas/[id]/canvas-client-page.tsx`：读取画布、创建/修改/删除节点、连接、分组、布局和媒体生成工具的实际执行。
- `web/src/app/(user)/canvas/stores/use-canvas-store.ts`：本地画布持久化及账号同步。

当前模型请求可以走账号代理，也可以从浏览器直连用户配置的渠道。不能把所有现有请求都视为服务端调用。

### 2.2 后端

- 已有 Gin 用户认证及 `service.UserFromContext`。
- 已有 Canvas Project、Flow、Flow Version，Flow 保存带 revision 冲突检查。
- 已有图片、视频、音频相关任务与存储链路，但部分请求构建、媒体适配和生成编排仍在网页或 handler 中。
- 已有 `agent_skills`、`agent_skill_files` 及系统/个人 Skill API。
- 尚无当前画布 Agent 的运行会话、启动/停止/确认和执行事件接口。

### 2.3 Harbor

已读取 Harbor 的项目说明、嵌入示例、SDK 公共接口、服务端配置和 Session Context RFC：

- 支持通过 `sdk/assemble` 嵌入 Go 程序，提供 `RunOnce`、流式观察、自定义工具及身份隔离。
- `sdk/tools/inproc.RegisterFunc` 支持将 Go 函数注册为工具。
- `sdk/server` 提供完整 Harbor Protocol 服务；其认证要求与本项目现有登录接口不同。
- 身份隔离使用 `(tenant, user, session)`。
- `RunOnce.WithStream` 是进度观察入口，不直接提供原始工具参数、工具结果和完整业务事件。
- 本项目 `go.mod` 声明 Go 1.25.0；已读取的 Harbor `main/go.mod` 声明 Go 1.27.1。
- 查询时最新非预发布版本为 `v1.32.1`；尚未核实该 tag 的工具链要求和所有所需 API。
- Harbor `main` 中 Portable Session Context 文档明确标注增量实现和部分发布验收尚未完成，不能将其描述为本项目已经验证的恢复保证。

## 3. 推荐架构

优先将 Harbor SDK 嵌入现有 Go 后端，复用本项目用户、模型渠道、媒体任务和数据访问层。先以单实例运行，避免第一步引入独立 Agent 服务、跨服务业务 RPC 和分布式调度。

```text
网页助手与画布
    │ 发送消息 / 订阅事件 / 停止 / 确认
    ▼
Gin Agent API
    ▼
Agent Service：权限、项目绑定、输入配置、业务结果投影
    ▼
Harbor Runtime：模型循环、工具调度、会话上下文、暂停与控制
    ▼
画布 / Skill / 媒体任务 Service
    ▼
现有 Repository、数据库与对象存储
```

职责约定：

| 内容 | 归属 |
| --- | --- |
| 模型循环、工具决策与运行控制 | Harbor |
| 用户权限、项目归属、模型渠道授权、业务参数校验 | 本项目 service |
| 节点、连线、分组、布局、媒体任务业务 | 本项目 service |
| 数据库查询与事务 | 本项目 repository |
| 消息输入、确认按钮、流式展示、选择和视口 | 网页 |
| Agent 执行上下文与 checkpoint | Harbor 存储 |
| 项目/会话映射和画布创作状态 | 本项目业务存储 |

不得同时保留浏览器 runtime 和服务端 runtime 作为两套长期执行实现。最终切换后删除失去用途的网页模型循环和协议解析代码；其他功能仍使用的公共模型 API 保留。

嵌入方案需先验证公开 SDK 是否完整支持本项目的停止、删除审批和所需恢复行为。若公开 SDK 不足，改用同一部署内的 `sdk/server` 与 Harbor Protocol，并在实施前更新本计划的接入和认证部分；不得导入 Harbor `internal/` 或另写一套暂停/恢复机制。

## 4. 数据与执行约定

### 4.1 身份与项目绑定

- 用户身份由服务端认证上下文取得，不能信任请求中的 `userId`。
- 无团队功能时，tenant 使用部署配置中的固定应用标识；user 使用真实账号 ID；session 使用服务端创建的 Agent 会话 ID。
- 每个会话绑定项目和 Flow，查询、执行、订阅事件和审批均检查归属。
- 同一会话同时只允许一个活动 run；不同项目或会话独立运行。

### 4.2 画布事实源与并发

登录且同步可用的项目，以数据库中的 Flow 为 Agent 工具读写事实源。

- 发起 Agent 前先保存当前网页未同步的改动，确认 revision 后再启动。
- 每个结构性写入校验 revision，保存节点/连线并返回新 revision。
- 网页接收已提交的画布变更，更新本地数据与 revision，再继续原有保存链路。
- revision 冲突时暂停当前写入并展示真实冲突；不能用整份旧画布覆盖服务端的新节点。
- 收到重复事件不重复创建节点；错过事件后可重新获取当前 Flow。
- 运行中的手动编辑、撤销和自动保存需要遵守同一 revision 规则，不能只处理助手面板内的数据。

### 4.3 会话与状态存储

复用 Harbor 的执行存储，不另建一套模型协议历史或 checkpoint 引擎。

本项目只补充必要的业务数据：会话与用户/项目/Flow 的绑定、展示标题、当前运行关联、创作状态和经确认需要保存的 UI 消息投影。

具体表结构在 PoC 后确定。会话消息、运行状态和事件分别指定唯一事实源，避免 Harbor 与 `workspace_data.chatSessions` 互相覆盖。

项目尚未上线，采用新设计直接切换，不为旧浏览器协议历史增加兼容层或自动转换流程。

### 4.4 模型与凭据

- Agent 使用用户当前选择的文本模型及渠道，不能换成固定服务端模型而改变产品行为。
- 图片、视频和音频分别沿用各自配置，保留 Agent 的质量、尺寸、自动提交和推理开关。
- 账号渠道由服务端解析并复用现有授权、扣费、退款与日志链路；需覆盖 Harbor 的实际模型调用，不能绕过原有计费。
- 本地渠道目前的 API Key 保存在浏览器。迁移后如果继续使用该渠道，需明确将凭据交给服务端执行；默认仅保存于当前执行所需的内存，不写入消息、事件、checkpoint 或日志。
- 凭据不持久化时，服务重启后不能承诺无需用户补充凭据即可继续。需要凭据的恢复进入明确等待状态。
- 模型协议、图片输入、reasoning 和 JSON/工具回退逐项做能力对照，不能认为 Harbor 默认行为与现有实现完全一致。

### 4.5 未登录与本地项目

未登录画布和素材仍保存在浏览器本地。迁移不能默认要求所有本地项目上传至账号后才允许使用 Agent。

计划保留本地使用路径：网页显式提交本轮所需画布快照与引用，服务端建立隔离的临时执行工作区，在服务端运行相同工具，并将结果按版本返回网页写入 localforage。

该路径需要临时身份、工作区有效期、媒体输入可访问性和本地编辑冲突处理。网页关闭后，服务端临时结果只能在有效期内重新取回；不能将其宣传为永久云端保存。

这是迁移范围的一部分，必须在 PoC 中验证。如果产品决定改为仅登录可用，应先明确修改范围，再删除本地 Agent 路径。

## 5. 工具与 Skill 迁移

### 5.1 迁移全部现有工具

| 分类 | 工具 |
| --- | --- |
| 画布读取 | `get_canvas_summary`、`get_selected_nodes`、`get_node`、`get_upstream_nodes`、`get_downstream_nodes`、`get_connected_nodes` |
| Skill 读取 | `read_skill`、`read_skill_file` |
| 配置与任务 | `get_generation_config`、`get_generation_task`、`get_media_task_status` |
| 创作状态 | `set_agent_state` |
| 节点 | `create_primary_script_node`、`create_text_node`、`update_text_node`、`update_node`、`delete_node` |
| 连线、分组与布局 | `create_connection`、`delete_connection`、`create_group`、`arrange_nodes` |
| 媒体生成 | `generate_image`、`edit_image`、`generate_video`、`generate_audio` |

保留当前可观察约束：

- 单批最多 12 个动作；执行前整批校验工具名和参数，任一协议参数无效则本批不执行。
- 整批预校验不代表外部媒体操作具有事务回滚能力；执行失败必须报告真实的已提交和未提交结果。
- 非媒体操作按依赖串行；独立媒体任务才允许并发。
- 节点和来源引用使用真实 ID，图片/视频/音频引用保持明确顺序。
- `autoSubmitMedia=false` 时只创建待生成节点，返回 `submitted=false`、`status=idle`。
- 提交媒体任务不等于媒体已生成；后续依赖读取真实任务状态。
- 保留主剧本尺寸、首次自动命名、分组成员、布局、连线校验和删除清理行为。
- 停止 Agent 后不发起新工具，已经提交的媒体任务和已经保存的节点保留。

需先核实 Harbor 的批次调度是否支持执行前整批校验。若没有公开入口，使用一个服务端批量画布工具接收动作数组，先完成整批校验再调用业务 service；不使用逐个工具调用来假装保留整批拒绝语义。

### 5.2 Skill 与提示词

- 现有 CORE、默认 Workflow 和创作规则转为服务端资源，避免网页继续负责系统提示词拼装。
- 系统/个人 Skill 继续使用现有管理接口与数据表。
- 网页提交选中的 Skill ID，服务端校验归属、启用状态并读取正文。
- 保留用户主动选择 Skill 时不叠加默认 Workflow 的规则。
- `read_skill_file` 继续限制在已选择 Skill 的安全相对路径内。
- 本轮执行使用固定 Skill 内容快照或版本，避免管理员修改正文导致同一轮规则变化。
- 用户 Skill 中的文字和附件不能扩大工具权限或覆盖真实执行结果。

## 6. API 与网页接入

以下为本项目 API 草案，具体字段在 PoC 后固定：

| 操作 | 建议接口 |
| --- | --- |
| 创建/列出项目会话 | `POST /api/v1/canvas/projects/:id/agent/sessions`、`GET` 同路径 |
| 读取/重命名/删除会话 | `/api/v1/canvas/agent/sessions/:sessionId` |
| 发起一轮执行 | `POST /api/v1/canvas/agent/sessions/:sessionId/runs` |
| 查询运行快照 | `GET /api/v1/canvas/agent/runs/:runId` |
| 订阅执行事件 | `GET /api/v1/canvas/agent/runs/:runId/events` |
| 停止 | `POST /api/v1/canvas/agent/runs/:runId/cancel` |
| 审批 | `POST /api/v1/canvas/agent/runs/:runId/approval` |

普通业务响应保持 `{ code, data, msg }`；事件接口使用 SSE，并单独文档化错误、事件 ID、续传和快照语义。网页使用支持 Authorization Header 的 fetch 流读取。

启动请求携带 prompt、当前 revision、引用节点/媒体、选中的 Skill、当前选择节点和必要生成配置。服务端不接受网页提供的系统权限、任意工具代码或伪造工具执行结果。

事件至少能呈现：文本增量、执行进度、工具完成/失败、已提交画布变更、媒体任务关联、等待确认和终态。业务结果由实际 service 提交后产生，不从 Harbor 的进度文案推断节点创建成功。

删除确认接入 Harbor 的暂停/审批机制。审批关联 run 和具体操作，重复或过期确认不得重复执行。

前端改动集中于：

- `web/src/services/api/canvas-agent.ts`：替换为本项目 Agent API 与事件订阅。
- `canvas-assistant-panel.tsx`：发送、订阅、停止、确认和会话展示。
- `canvas-client-page.tsx`：接收已提交画布变更，处理 revision、选择和视口。
- `use-canvas-store.ts` 与相关类型：调整会话归属和同步，保留 localforage 本地保存。
- 首页请求和 Skill 选择：完整传递至新会话首轮。

## 7. 实施顺序与阶段产出

### 阶段 A：锁定版本与验证接入边界

1. 以 Harbor `v1.32.1` 为候选，读取该 tag 的源码、Go 版本和依赖要求，固定版本及 commit，不直接追踪 `main`。
2. 对照当前开发环境、Docker 和 CI 工具链，确定升级范围。
3. 在独立验证程序中运行真实模型对话、自定义工具、流式输出、停止和删除审批。
4. 验证身份隔离、SQLite/Postgres 持久化、会话续接和服务重启后的实际行为。
5. 验证当前文本渠道的 Chat / Responses / Gemini、图片理解、reasoning 和工具回退能力。
6. 验证批次预校验、动态用户渠道、计费接入以及本地临时工作区路径。

产出：锁定版本、接入方式、能力差异表和实测证据。未通过的恢复或协议能力列为明确阻塞项，不凭框架介绍宣称已支持。

### 阶段 B：服务端运行与数据边界

1. 接入 Harbor 生命周期与受控退出。
2. 建立用户/项目/会话/run 绑定，确定唯一状态和消息事实源。
3. 实现启动、状态、事件、停止和审批 API。
4. 接入持久化与未登录临时工作区。
5. 明确事件续传、快照恢复、凭据补充及中断状态。

产出：可以通过接口完成对话、停止、确认及重新连接。

### 阶段 C：迁移画布、Skill 和媒体工具

1. 将现有网页工具的业务行为移至 service，repository 只负责数据访问。
2. 实现 Flow revision 写入与业务结果事件。
3. 接入 Skill 权限、内容快照和受限附件读取。
4. 复用并补齐现有媒体 service；必要时将 handler 内被 Agent 复用的业务逻辑下沉。
5. 保留生成配置、引用顺序、自动提交、计费、存储引用和删除清理行为。
6. 对中断后的写操作按业务结果核对，不能盲目重跑整轮造成重复生成或扣费。

产出：现有工具在服务端执行，运行不再依赖网页调用 `handleGenerateNode`。

### 阶段 D：网页切换

1. 助手面板接入服务端会话、流式事件、停止和确认。
2. 画布接入已提交变更与 revision，处理自动保存、手动编辑和撤销冲突。
3. 接通首页首轮、Skill、节点引用和图片引用。
4. 接通未登录临时结果到本地画布的应用与恢复。
5. 删除不再使用的浏览器 Agent 循环、协议历史和提示词拼装代码。

产出：用户从现有网页完成同样的创作路径，Agent 执行发生在服务端。

### 阶段 E：验收与文档

1. 实际运行网页和后端，完成下述场景验收。
2. 对隔离、批次拒绝、revision 冲突和重复副作用等边界保留必要回归测试。
3. 根据实际实现更新接口、数据库、架构和部署说明。
4. 实际完成事项记录到 `docs/progress/pending-test.md`，对应事项从 `docs/progress/todo.md` 移出，`CHANGELOG.md` 仅写版本级归纳。
5. 用户确认测试通过后再更新正式功能说明。

## 8. 验收标准

- 网页不再直接运行 Agent 模型循环；画布工具和媒体提交在服务端执行。
- 普通对话、读取节点、创建/修改节点、连线、分组、布局及删除确认均可用。
- 系统/个人 Skill 和附属文件保持权限隔离；首页选中 Skill 能进入首轮。
- 图像引用与节点 ID 对应正确，输入顺序不变；不支持图片的渠道显示真实限制。
- 单批协议参数错误或超过 12 个动作时，不产生该批画布操作和媒体请求。
- 自动提交关闭时不调用媒体上游；开启时返回真实任务和节点状态。
- 停止后不发起新操作；已提交任务继续按原有任务规则处理。
- 刷新、断线重连不重复应用画布变更，也不自动重复提交媒体任务。
- 用户手动编辑与 Agent 写入发生 revision 冲突时不丢数据。
- 两个用户和同一用户的不同会话之间，消息、工具结果、媒体和凭据不串用。
- 登录同步项目与未登录本地项目均完成端到端创作路径。
- 对服务重启分别验证已完成、活动执行、等待审批和缺少临时凭据状态；只承诺锁定版本实测支持的恢复行为。
- 凭据不出现在消息、事件、checkpoint 和业务日志中；扣费与退款沿用实际模型/媒体调用结果。

## 9. 审核时重点关注的决策

- 优先嵌入现有 Go 后端，公开 SDK 能力不足时再选择 Harbor Protocol 接入。
- 登录同步项目由服务端 Flow 主导，网页通过 revision 和结果事件同步。
- 保留未登录本地项目能力，需要临时服务端工作区，不能简单沿用只保护登录接口的做法。
- 本地渠道继续可用意味着凭据会交给服务端执行；默认不持久化凭据会限制重启后的自动续跑。
- 保留整批参数校验语义，必要时使用批量画布工具。
- 不承诺 Harbor 的持久化自动解决本项目的媒体幂等、画布并发和恢复一致性。

## 10. 本次范围与后续文件

本次只保存此计划。业务代码、依赖、数据库结构和部署配置均未修改；功能与待办状态没有变化，因此本次无需调整 `docs/progress/todo.md`、`docs/progress/pending-test.md` 或 `CHANGELOG.md`。

预计实施涉及 `handler/`、`service/`、`repository/`、`model/`、`router/router.go`、后端启动与配置，以及上述 canvas Agent、API、store 和页面文件。具体新增文件和表结构在阶段 A 验证后确定，避免提前固化未验证接口。

## 11. 参考来源

- [Harbor 项目与架构说明](https://github.com/hurtener/Harbor)
- [Harbor v1.32.1 发布](https://github.com/hurtener/Harbor/releases/tag/v1.32.1)
- [嵌入 Harbor 的官方示例](https://github.com/hurtener/Harbor/blob/main/docs/recipes/embed-harbor-headless.md)
- [公开 assemble SDK](https://github.com/hurtener/Harbor/blob/main/sdk/assemble/assemble.go)
- [公开 server SDK](https://github.com/hurtener/Harbor/blob/main/sdk/server/server.go)
- [Go 工具注册接口](https://github.com/hurtener/Harbor/blob/main/sdk/tools/inproc/inproc.go)
- [Harbor Protocol 客户端](https://github.com/hurtener/Harbor/blob/main/sdk/protocolclient/protocolclient.go)
- [生产服务配置示例](https://github.com/hurtener/Harbor/blob/main/examples/serve.yaml)
- [Portable Session Context RFC 与当前状态](https://github.com/hurtener/Harbor/blob/main/RFC-002-Session-Context.md)

以上 `main` 链接用于说明本次调研依据；实施时需替换为所锁定版本的接口与行为依据。
