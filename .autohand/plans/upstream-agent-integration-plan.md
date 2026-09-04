# 上游 Agent 能力独立实现计划

## 1. 目标

基于 `upstream-analysis.md` 中描述的功能目标，结合当前项目已有的 Canvas Agent 实现，独立补齐可复用的 Agent Skill、长会话、媒体提交控制、文本流式和画布查询能力。

本计划只作为审核和实施依据，当前阶段不修改业务代码。

## 2. 实施边界

### 2.1 本次计划纳入

- Agent Skill 数据模型、附属文件模型和权限隔离。
- 系统 Skill、用户 Skill 的查询和用户 Skill 管理。
- Skill 内容注入 Agent 上下文。
- Skill 附属文件的受限读取。
- Agent 画布节点摘要查询。
- Agent 会话 checkpoint 和基础上下文压缩。
- Chat / Responses 请求模式的协议适配，具体以当前项目接口能力为准。
- `autoGenerateMedia` 媒体自动提交开关。
- 图片参考节点和来源连线顺序修复。
- 文本节点流式显示。
- 画布分组树和消息复制。

### 2.2 第一阶段暂不纳入

- 上游 7 个默认 Skill 的原始内容。
- 上游 `SKILL.md`、参考文件、模板和 Prompt 原文。
- 直接复制上游前端组件、Go 文件、runtime 或工具实现。
- 后台 Skill 编辑器的全部高级目录操作，例如拖拽移动、复杂排序和目录批量操作。
- Responses API 的全部 reasoning 原始内容透传能力，除非当前项目已有兼容基础。
- 与本次功能无关的重构、视觉改版和存储系统调整。

### 2.3 许可证与独立实现约束

上游仓库使用 AGPL-3.0。当前项目同样受 AGPL 约束，但本次实现必须保持代码独立：

- 只参考公开的功能目标、协议语义、字段含义和安全约束。
- 不复制上游源代码，不逐行翻译，不通过改名复刻实现。
- 不复制上游 Prompt、Skill 正文、参考文件和模板。
- 新实现使用当前项目已有的命名、模块边界、状态结构和 UI 约定。
- 如后续确实需要采用上游具体代码或文本，必须另行进行许可证、版权声明和衍生作品合规审查。

## 3. 当前项目代码映射

实施前必须再次读取并确认以下真实文件，不以分析文档或上游文件替代当前代码。

| 目标能力 | 当前代码位置 | 计划动作 |
|---|---|---|
| Agent runtime | `web/src/app/(user)/canvas/agent/canvas-agent-runtime.ts` | 增量增加 Skill、checkpoint、媒体开关，不替换现有 runtime |
| Agent 上下文 | `web/src/app/(user)/canvas/agent/canvas-agent-context.ts` | 增加 Skill、媒体提交状态和查询结果所需字段 |
| Agent 工具 | `web/src/app/(user)/canvas/agent/canvas-agent-tools.ts` | 增加节点摘要查询和受限 Skill 文件读取 |
| Agent Skill prompt | `web/src/app/(user)/canvas/agent/canvas-agent-skills.ts` | 重新设计当前项目的 Skill 拼接和优先级规则 |
| Agent 请求 | `web/src/services/api/canvas-agent.ts` | 保留当前请求封装，增加必要的协议适配和错误处理 |
| Agent 类型/会话 | `web/src/app/(user)/canvas/types.ts` 及画布状态文件 | 增加会话、消息和 Skill 选择字段 |
| 全局配置 | `web/src/stores/use-config-store.ts` | 增加 `apiMode`、`autoGenerateMedia`，定义默认值和旧数据默认行为 |
| 文本请求 | `web/src/services/api/image.ts` | 在当前实现基础上增加标准 Fetch/SSE 流读取 |
| 文本节点 | `web/src/app/(user)/canvas/components/canvas-node.tsx` | loading 且已有正文时继续显示正文 |
| 文本节点生成 | `canvas-node-prompt-panel.tsx`、画布页构建配置逻辑 | 统一通过文本能力解析选择模型 |
| 节点列表 | `canvas-side-panel.tsx` | 在当前节点列表基础上增加分组树和搜索保留父组 |
| 助手面板 | `canvas-assistant-panel.tsx`、`canvas-assistant-composer.tsx` | 增加 Skill 选择、Skill chip、复制和 Agent 设置入口 |
| Skill 前端 API | `web/src/services/api/` | 新增独立 Skill API 模块，遵循现有请求封装 |
| Skill 前端状态 | `web/src/stores/` | 新增 Skill store，区分系统、登录用户和未登录本地数据 |
| 后端 Skill 模型 | `model/` | 新增 Skill 和 Skill 文件模型 |
| 数据库初始化 | `repository/db.go` | 加入 AutoMigrate，不改无关模型 |
| Skill repository | `repository/` | 新增查询、事务保存、权限条件和删除逻辑 |
| Skill service | `service/` | 新增鉴权、字段校验、路径规范化和保存业务规则 |
| Skill handler | `handler/` | 只解析 HTTP、调用 service、返回统一响应 |
| Skill 路由 | `router/router.go` | 增加系统、用户和管理员接口 |
| 启动初始化 | `main.go` 或现有 service 初始化入口 | 仅在确定有独立默认 Skill 内容后加入初始化，不导入上游原文 |

## 4. 数据设计

### 4.1 `agent_skills`

字段：

```text
id
owner_user_id
source
name
description
cover_url
cover_storage_key
content
enabled
sort
created_at
updated_at
```

规则：

- `source` 只允许 `system` 和 `user`。
- 系统 Skill 不绑定用户；用户 Skill 必须绑定当前用户。
- `name` 和 `content` 非空。
- `content` 最多 20000 个 Unicode 字符，以 Go rune 数统计。
- 用户查询、更新、删除必须同时限制 `source=user` 和当前 `owner_user_id`。
- 系统 Skill 的普通用户查询只返回 `enabled=true`。

### 4.2 `agent_skill_files`

字段：

```text
skill_id
path
kind
content
sort
created_at
updated_at
```

规则：

- `(skill_id, path)` 为联合主键或唯一约束。
- `kind` 只允许 `folder` 和 `file`。
- 文件扩展名只允许 `.md`、`.markdown`、`.txt`。
- 根 `SKILL.md` 只存在于 Skill 根内容，不作为重复附属文件。
- 路径统一使用 `/`，拒绝空路径、`.`、`..`、路径穿越、绝对路径、盘符、空字节。
- 删除 Skill 时同步删除附属文件。
- Skill 及其文件保存应在事务中完成。

## 5. 后端接口契约

### 5.1 系统 Skill

```text
GET /api/agent-skills
GET /api/agent-skills/:id/file?path=...
```

只返回启用的系统 Skill。文件读取必须再次校验 Skill 为系统来源且处于启用状态。

### 5.2 用户 Skill

```text
GET    /api/v1/agent-skills
POST   /api/v1/agent-skills
DELETE /api/v1/agent-skills/:id
```

未登录请求返回项目统一的登录错误；用户不能读取或修改其他用户的 Skill，也不能操作系统 Skill。

保存请求的基础结构：

```json
{
  "id": "",
  "name": "我的 Skill",
  "description": "Skill 描述",
  "content": "Skill 正文",
  "coverUrl": "",
  "coverStorageKey": "",
  "enabled": true,
  "sort": 0,
  "files": []
}
```

实际字段以当前项目的响应和请求命名约定为准，实施前确认，不直接照搬上游结构。

### 5.3 管理员 Skill

```text
GET    /api/admin/agent-skills
GET    /api/admin/agent-skills/:id/files
POST   /api/admin/agent-skills
DELETE /api/admin/agent-skills/:id
```

管理员接口必须沿用现有管理员鉴权中间件和统一响应结构。

## 6. 前端状态与会话

### 6.1 Skill store

新增 store 负责：

- 系统 Skill 加载。
- 登录用户 Skill 从后端加载。
- 未登录用户 Skill 通过 `localforage` 保存。
- 登录身份切换时隔离缓存。
- 加载中的请求复用同一个 Promise。
- 系统 Skill 被管理员更新后支持失效刷新。
- 当前选择最多 5 个 Skill。
- 发送消息前根据最新数据校验 Skill 仍存在且启用。

### 6.2 会话字段

会话新增：

```text
activeSkills
contextCheckpoint
```

消息新增：

```text
skills
skillsSelected
```

配置新增：

```text
apiMode: "chat" | "responses"
autoGenerateMedia: boolean
```

必须明确旧持久化数据缺失字段时的默认值，并确保切换用户时不泄漏 Skill 或会话数据。

## 7. Agent runtime

基于当前项目现有 runtime 增量实现：

```text
读取真实画布上下文
  -> 校验当前 Skill
  -> 拼接当前项目定义的 Skill 内容
  -> 调用 Chat 或 Responses
  -> 解析文本和工具调用
  -> 执行画布工具
  -> 更新状态和 checkpoint
  -> 继续下一轮或返回
```

新增工具：

### `query_canvas_nodes`

支持按节点 ID、关键词、类型、分页查询，返回最小摘要：

```text
id
type
title
status
groupId
```

找到节点后再使用现有节点查询能力获取完整内容。

### `read_skill_file`

只能读取当前激活、启用的系统 Skill 附属文件。必须校验：

- Skill 是否在当前激活列表。
- Skill 是否为系统 Skill。
- Skill 是否启用。
- 路径是否合法。
- 文件是否存在且为普通文件。

越权或非法读取必须返回明确的机器可判断错误码，不暴露服务器路径。

## 8. Chat / Responses 协议

保留当前项目已有协议处理方式，补充统一的内部消息模型：

- Chat 使用 `messages`、工具调用和工具结果。
- Responses 使用 `instructions`、`input` 和对应的函数调用/输出项。
- 工具调用 ID 在多轮之间保持稳定映射。
- 协议转换不得改变工具调用语义。
- 不支持 Responses 或工具调用的渠道必须返回可识别错误，是否回退由当前项目配置决定。
- 不复制上游协议转换实现，先根据当前服务层字段重新定义转换函数。

## 9. 长上下文与 checkpoint

- 按完整用户轮次保留消息，不在工具调用和工具结果之间截断。
- 超过当前项目定义的上下文阈值后，压缩较早的完整轮次。
- checkpoint 只保存目标、偏好、已确认方案、否决方向、未解决问题、节点 ID 和 Skill 状态线索。
- 不保存图片 Base64、虚构工具结果、已不存在节点或未验证媒体状态。
- 每次工具执行成功或失败后更新 checkpoint。
- 中断后保留已经创建的节点、工具结果和 Agent 状态。

具体 token 阈值和估算算法须先结合当前请求实现确定，不能直接复制上游数值或算法。

## 10. 媒体提交控制

新增 `autoGenerateMedia`，默认 `false`，并同时进入全局配置、画布 Agent 配置和 Agent generation context。

| 媒体能力 | 关闭时 | 开启时 |
|---|---|---|
| 图片生成 | 创建 idle 节点和来源连线 | 创建并提交图片任务 |
| 图片编辑 | 保存参数和参考图，不提交 | 创建并提交编辑任务 |
| 全景图 | 创建未提交节点 | 创建并提交任务 |
| 视频 | 创建 idle 节点 | 创建并提交任务 |
| 音频 | 创建 idle 节点 | 创建并提交任务 |

关闭时统一返回：

```text
submitted: false
status: idle
```

并明确告知用户需要手动提交。Agent 不得把 idle 节点描述成已经完成的媒体，也不得重复催促提交。

## 11. 图片参考顺序

所有图片生成入口统一保证：

```text
已有 generationContext.referenceImages
  -> 当前节点或 sourceNode 对应图片
```

并保持以下三者一致：

```text
sourceNodeIds 顺序
  -> 参考图片数组顺序
  -> Prompt 中的图片编号
```

覆盖普通图片、图片编辑、全景图和已有图片节点继续编辑。

## 12. 实施阶段与依赖

### 阶段 A：当前代码盘点

- 读取当前 Agent 类型、会话持久化、媒体工具、请求封装、管理员鉴权和数据库初始化代码。
- 确认已有能力和需要新增的字段。
- 产出最终文件级变更清单。

### 阶段 B：Skill 后端基础链路

依赖：阶段 A。

- 模型。
- repository。
- service 校验和权限。
- handler/router。
- AutoMigrate。
- 后端测试。

### 阶段 C：Skill 前端链路

依赖：阶段 B。

- API 模块。
- Skill store。
- 本地 Skill 持久化。
- 选择器和 chip。
- 基础导入、编辑、删除。

### 阶段 D：Agent 集成

依赖：阶段 C。

- Skill prompt 注入。
- Skill 文件读取。
- 画布节点查询。
- checkpoint 和上下文压缩。
- Chat / Responses 适配。

### 阶段 E：媒体与文本体验

依赖：阶段 A；Agent 集成部分可并行。

- 媒体自动提交开关。
- 图片参考顺序修复。
- 文本 SSE 流式显示。
- 分组树。
- 消息复制。

### 阶段 F：文档和验收

依赖：阶段 B 至 E。

- 更新 `docs/progress/pending-test.md`。
- 检查业务 diff，不纳入 `.autohand/memory/*`、settings 和任务文件。
- 按项目约定执行必要的定向验证。

## 13. 验收标准

### 后端

- 用户只能操作自己的用户 Skill。
- 用户不能读取、修改或删除系统 Skill。
- 停用系统 Skill 不会出现在普通用户列表。
- 非法路径和扩展名被拒绝。
- 中文字符按 Unicode 字符数限制。
- Skill 与附属文件保存具有事务性。
- 删除 Skill 不遗留附属文件。
- 响应符合项目 `{ code, data, msg }` 约定。

### 前端

- 未登录用户 Skill 刷新后仍存在。
- 不同登录用户之间 Skill 缓存隔离。
- 同一 Skill 不会重复选择。
- 被删除或停用的 Skill 无法继续发送。
- Agent 可以查询真实画布节点摘要。
- 非法 Skill 文件读取不会泄露服务器信息。
- `autoGenerateMedia=false` 时不提交媒体任务。
- idle 媒体节点不会被误显示为成品。
- 图片参考顺序与来源连线顺序一致。
- 文本节点可以实时显示 SSE 内容。
- 非 SSE JSON 文本响应仍可用。
- 消息可以复制完整原始文本。
- 分组搜索命中子节点时保留父组。

### 独立实现和许可证

- 业务代码中不出现上游源文件的直接复制版本。
- 不引入上游 Prompt、Skill 正文或模板原文。
- 代码组织和接口适配遵循当前项目，而不是上游目录的机械镜像。
- 文档不把上游实现误标为当前项目原创；必要时仅记录功能参考来源。

## 14. 风险与决策点

- 当前仓库与分析文档中的上游基线不同，必须以当前代码为准。
- 默认 Skill 内容尚未确定；第一阶段建议只实现 Skill 系统，不内置上游 Skill。
- `autoGenerateMedia=false` 会改变 Agent 默认行为，需要重点人工验证。
- Responses API 可能受不同渠道实现差异影响，必要时先限定支持范围。
- Skill 根内容直接进入上下文，会增加 token 消耗，需要限制单次选择数量和内容长度。
- 当前项目没有视频拼接、音频混音和自动音频分析能力，Agent 不得声称完成这些操作。
- 后续若需要默认 Skill，必须重新编写内容并单独审核，不从上游复制。

## 15. 需要审核确认的问题

1. 本次是否确认实现全部阶段，还是先只实现 Skill 后端和前端基础链路？
2. 第一阶段是否不内置任何默认 Skill，改由管理员创建？
3. 是否要求本次实现 Chat / Responses 两种模式，还是先只完成当前已有协议？
4. 是否要求本次实现管理员 Skill 编辑器，还是先提供基础 API？
5. `autoGenerateMedia` 是否确认默认关闭，并作为正式行为发布？
6. 文本流式、分组树、消息复制是否与 Skill 系统一起实现，还是拆成独立阶段？

## 16. 完成定义

只有以下条件全部满足，才认为本计划完成：

- 明确并完成审核后的实施范围。
- 所有新增代码均基于当前项目独立实现。
- 后端接口、前端状态和 Agent 工具契约一致。
- 关键权限、安全和媒体状态行为有验证依据。
- 业务 diff 已检查，未覆盖用户已有 `.autohand` 改动。
- 待测试文档已根据实际变更更新。
