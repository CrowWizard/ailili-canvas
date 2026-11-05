# 无限画布项目架构说明

## 一、项目定位

`infinite-canvas` 是一个“无限画布 + AI 图片/视频/音频生成 + 素材库 + 提示词库 + 创作工作流”的全栈应用。

核心特征：

- 前端负责画布交互、节点编排、本地数据持久化和访客 BYOK 配置。
- Go 后端负责认证、业务 API、数据库、后台 AI 渠道、任务持久化和对象存储。
- 画布项目以完整 JSON 保存，不拆分节点表。
- 图片、视频、音频生成任务使用独立任务表，支持刷新页面和关闭浏览器后恢复。
- 未登录用户主要使用浏览器本地存储。
- 登录用户可将画布、素材、配置和生成记录同步到服务器。
- Docker 运行时由 Next.js 对外提供页面，并代理 `/api/*` 到内部 Go 服务。

## 二、整体系统结构

```text
+------------------------------------------------------------+
|                         浏览器客户端                       |
|                                                            |
|  Next.js App Router                                       |
|  React + TypeScript                                       |
|  Ant Design + Tailwind + lucide-react                    |
|                                                            |
|  +---------------+  +---------------+  +----------------+ |
|  | 无限画布       |  | 图片/视频工作台 |  | 提示词/素材库    | |
|  | Canvas         |  | Image/Video   |  | Prompts/Assets | |
|  +-------+-------+  +-------+-------+  +-------+--------+ |
|          |                  |                  |          |
|  +-------v----------------------------------------------+ |
|  | Zustand Store                                         | |
|  | 用户、主题、系统配置、素材、画布内部 Store             | |
|  +-----------------------+------------------------------+ |
|                          |                                 |
|  +-----------------------v------------------------------+ |
|  | services/api                                          | |
|  | API 请求、认证 Token、任务轮询、数据同步                 | |
|  +---------------+---------------------+----------------+ |
|                  |                     |                  |
|    访客 BYOK 配置 |                     | 同源 /api 请求   |
|                  |                     |                  |
|  +---------------v-----+      +--------v---------------+ |
|  | localforage          |      | Next.js API Proxy       | |
|  | 浏览器保存本轮配置    |      | /api/[...path]          | |
|  +----------------------+      +------------+------------+ |
+---------------------------------------------|--------------+
                                              |
                                    Docker 内部网络
                                              |
+---------------------------------------------v--------------+
|                         Go 后端                            |
|                                                            |
|  Gin Router                                                |
|      |                                                     |
|  Middleware                                                |
|      |                                                     |
|  Handler                                                   |
|      |                                                     |
|  Service                                                   |
|      +-- AI 渠道适配                                       |
|      +-- 认证和用户                                        |
|      +-- 画布和任务                                        |
|      +-- 文件和对象存储                                    |
|      +-- 提示词和工作流                                    |
|      +-- 定时任务                                          |
|      |                                                     |
|  Repository                                                |
|      |                                                     |
|  GORM                                                      |
|      |                                                     |
|  PostgreSQL                                                |
|                                                            |
|  外部依赖：OpenAI 兼容服务、Gemini、H32API、APIMart、MiMo、 |
|           PostgreSQL、Redis、S3/MinIO                       |
+------------------------------------------------------------+
```

## 三、目录结构

```text
infinite-canvas/
├── main.go                  Go 服务启动入口
├── config/                  环境变量和运行配置
├── router/                  Gin 路由注册
├── middleware/              登录、管理员、请求追踪和鉴权
├── handler/                 HTTP 参数解析和响应封装
├── service/                 核心业务逻辑和第三方适配
├── repository/              GORM 数据访问层
├── model/                   数据模型、枚举、查询结构
├── web/                     Next.js 前端
│   ├── src/app/             页面和 App Router 路由
│   ├── src/components/      通用业务组件
│   ├── src/services/api/    API 请求模块
│   ├── src/stores/          Zustand 全局状态
│   ├── src/hooks/           公共 Hook
│   ├── src/lib/             AI、媒体、画布辅助逻辑
│   └── public/              logo、图标、3D 模型和静态资源
├── docs/                    功能、数据库、部署和操作文档
├── Dockerfile               前后端多阶段构建
├── docker-entrypoint.sh     容器内同时启动 Go 和 Next.js
├── docker-compose.yml        生产镜像运行方式
└── docker-compose.local.yml  本地源码构建方式
```

## 四、启动流程

`main.go` 的启动顺序如下：

```text
config.Load()
    ↓
service.InitRedis()
    ↓
service.EnsureDefaultAdmin()
    ↓
service.StartPromptSyncScheduler()
    ↓
service.StartCanvasProjectCleanupScheduler()
    ↓
service.StartStorageUploadCleanupScheduler()
    ↓
handler.StartVideoTaskPoller()
    ↓
router.New().Run()
```

启动时会：

1. 加载 `.env` 和环境变量。
2. 生成或读取 JWT Secret。
3. 连接 Redis，用于跨实例共享的用户 AI 请求频率限制；连接失败时终止启动。
4. 根据环境变量创建默认管理员。
5. 启动提示词远程同步任务。
6. 启动画布项目软删除清理任务。
7. 启动过期浏览器直传对象清理任务。
8. 启动视频任务后台轮询器。
9. 监听 `PORT`，后端默认端口为 `8080`。

健康检查接口：`/api/health/live` 仅确认进程存活；`/api/health/ready` 同时检查 PostgreSQL、Redis 和服务端 MinIO/S3 对象存储，依赖异常时返回 `503`。所有响应都带有 `X-Request-ID`；后端完成请求后输出包含 request ID、方法、路径、状态码和耗时的结构化日志，避免记录认证凭据、对象存储密钥和预签名 URL。

过期直传对象清理任务会在启动时立即执行一次，之后每天 `04:00` 扫描 `pending_storage_uploads`：仅在成功删除 MinIO/S3 对象后删除对应记录；对象存储暂时异常时保留记录，等待下一次清理重试。

### Docker 启动

```text
docker-entrypoint.sh
├── PORT=8080 /app/server
└── PORT=3000 node /app/web/server.js
```

容器只对外暴露 `3000`：

```text
浏览器 → Next.js :3000
             ├── 页面请求由 Next.js 处理
             └── /api/* 代理到 Go :8080
```

## 五、后端分层与模块关系

```text
HTTP 请求
   ↓
router/
   ↓
middleware/
   ↓
handler/
   ├── 解析 JSON、表单、multipart、URL 参数
   ├── 从 Context 获取用户
   ├── 调用 service
   └── 返回 OK / Fail
        ↓
service/
   ├── 参数校验和默认值处理
   ├── 权限判断
   ├── 业务流程编排
   ├── AI 和存储服务调用
   ├── 任务状态转换
   └── 调用 repository
        ↓
repository/
   ├── 创建、查询、更新、删除
   ├── GORM 条件和分页
   └── 数据库事务/查询封装
        ↓
model/
   ├── 数据表结构
   ├── 枚举
   ├── Query 分页结构
   └── 简单模型方法
```

职责边界：

- `handler` 只处理 HTTP 入参、调用 service 和返回响应。
- `service` 处理业务逻辑、校验、鉴权、默认值、时间和第三方服务调用。
- `repository` 只负责数据库访问和 GORM 查询。
- `model` 定义数据结构、枚举和简单模型方法。

## 六、鉴权体系

### 普通用户鉴权

请求通过以下 Header 传递 JWT：

```text
Authorization: Bearer <JWT>
```

流程：

```text
Authorization Header
  ↓
middleware.authUser
  ↓
service.CurrentAuthUser
  ↓
service.WithUser 写入 Request Context
  ↓
handler/service 获取当前用户
```

### 三类中间件

```text
OptionalAuth
└── 有 Token 时注入用户，无 Token 时继续访问

UserAuth
└── 要求已登录且不是 guest

AdminAuth
└── 要求 user.Role == admin
```

### 匿名存储

匿名文件使用 HttpOnly Cookie：

```text
infinite_canvas_anonymous_storage
```

Cookie 内部也是 JWT，subject 采用 `anonymous-<uuid>` 格式。匿名用户不能调用普通用户业务接口，只能访问匿名文件存储相关能力。

## 七、主要后端业务模块

### 1. 认证和用户

相关模块：

```text
handler/auth.go
service/auth.go
repository/user.go
model/user.go
middleware/admin.go
```

支持：

- 本地账号注册和用户名密码登录；不提供 Linux.do 或用户级 NewAPI 登录、Token 管理与同步。
- JWT 会话和当前用户查询。
- 默认管理员初始化。

- 用户角色、状态和禁用控制。
- 邀请关系、算力点余额和算力点日志。

### 2. 系统配置和模型渠道

相关模块：

```text
handler/settings.go
service/settings.go
repository/setting.go
model/setting.go
```

系统设置分为 `public` 和 `private` 两类：

- `public`：模型列表、默认模型、模型算力消耗、注册开关等前端可见配置，不包含渠道 API Key。
- `private`：后台渠道 API Key、Base URL、提示词同步和日志等配置。对象存储通过环境变量统一配置，不接受管理页面或个人设置修改。

支持的 AI 渠道协议包括：

```text
OpenAI、Gemini、H32API、APIMart、MiMo、Volcengine Speech
```

所有已登录账号（包括新注册用户和管理员）均可直接查询及使用全局已启用模型，无需逐用户授权或预先创建 `user_ai_models` 记录。后端校验模型全局启用状态后，按模型 ID 从后台私有渠道选择匹配渠道；同一模型存在多个可用渠道时，按渠道权重选择。`user_ai_models` 仅保存文本、图片、视频、音频四类个人默认模型偏好，不参与权限或渠道选路；保存默认模型时只允许选择全局启用且类型匹配的模型。用户级 NewAPI 登录凭据和 Token 不参与选路，计费、限流及账号登录和禁用规则保持不变。

### 3. AI 图片、视频和音频

主要模块：

```text
handler/ai.go
handler/ai_direct_request.go
handler/apimart_image.go
handler/apimart_video.go
handler/mimo_audio.go
service/gemini.go
service/mimo_tts.go
```

支持：

- 文生图、图生图和参考图编辑。
- 文本问答、带图问答和流式响应。
- 语音合成。
- 视频生成和异步任务查询。
- URL、Base64 和多图片结果解析。
- 多模型、多渠道和算力点计费。

AI 调用按身份区分：

```text
登录账号：浏览器 → Go API → 全局模型启用校验 → 后台私有渠道 → 第三方 AI 平台
访客 Agent：浏览器 localforage BYOK → Go /api/canvas/agent → Harbor → 第三方 AI 平台
```

访客 Agent 凭据只保留在本轮及已提交媒体执行所需的服务端内存中，不写入会话、事件或 Harbor 执行存储。共享后台渠道通过 `AcquireSharedAIRequest` 使用 Redis 做跨实例用户频率限制，文本、图片、视频、音频各有每实例并发池；登录账号的普通 API 和 Harbor 调用均应纳入同一保护。

### 4. 画布

相关模块：

```text
handler/canvas_project.go
handler/canvas_task.go
service/canvas_project.go
service/canvas_image_task.go
service/canvas_audio_task.go
repository/canvas_project.go
repository/canvas_image_task.go
repository/canvas_audio_task.go
web/src/app/(user)/canvas/
```

画布项目保存为完整 JSON：

```text
CanvasProject
├── id
├── title
├── createdAt
├── updatedAt
├── nodes[]
├── connections[]
├── chatSessions[]
├── activeChatId
├── backgroundMode
└── viewport
```

画布 Agent 由 `service/canvas_agent*.go` 嵌入 Harbor `v1.32.1`。网页通过 `/api/canvas/agent` 提交请求、订阅 SSE、停止和审批；工具与媒体提交在服务端完成。画布以账号 Project/Flow 和 revision 为事实源，业务写入先成功再回填浏览器缓存。会话消息以 `canvas_assistant_sessions` 为事实源，不从画布 JSON 恢复模型协议。

画布保存先串行完成再启动 Agent；服务端快照直接应用，不反向提交整份画布。版本冲突保留已确认数据和独立候选草稿，用户可确认加载最新或经服务端另存为新项目，不自动覆盖或冒充本地成功。同账号标签页只广播资源元数据，接收端鉴权重读，正在编辑的视图保留输入。重启后活动执行标为 interrupted，已提交媒体仍可查询，不自动重放工具。

支持：

- 拖动、缩放、小地图和多种背景。
- 节点框选、多选、复制、粘贴和删除。
- 节点连线以及上下游高亮。
- 撤销/重做节点、连线、视口、背景和助手会话。
- 图片、视频、音频、文本、图片组和导演台节点。
- 项目导入、导出、重命名、删除和批量删除。

### 5. 任务系统

异步任务单独存储在：

```text
canvas_image_tasks
canvas_audio_tasks
video_tasks
```

画布 JSON 负责保存画布状态，任务表负责保存运行态任务和错误信息。这样可以让任务跨越页面刷新、浏览器关闭和多设备访问继续运行或恢复。

### 6. 存储和媒体

相关模块：

```text
handler/storage.go
handler/media_reference.go
service/storage.go
repository/storage.go
model/storage.go
web/src/services/file-storage.ts
web/src/services/image-storage.ts
```

支持：

- 浏览器 IndexedDB。
- S3 兼容对象存储（包括 MinIO）和 Cloudflare R2；当前服务端 Provider 要求配置可被浏览器及上游 AI 访问的公开基地址。
- 服务端环境变量统一管理 Provider，不提供个人 S3/WebDAV 配置入口。
- 服务器数据库中的媒体索引。

画布节点不直接保存大体积文件，而是保存：

```text
storageKey
mimeType
bytes
naturalWidth
naturalHeight
```

`storageKey` 指向浏览器 Blob 或服务器对象存储。S3/MinIO Provider 必须配置公开基地址；浏览器通过申请签名、直接 PUT、提交 token 完成登记上传，文件体不经过 Go 服务。`storage_objects` 保存索引，`pending_storage_uploads` 保存尚未完成登记的签名记录，`storage_object_refs` 保存项目、素材、历史和任务引用，完成上传与业务引用相互独立。

### 7. 提示词

相关模块：

```text
handler/prompts.go
service/prompts.go
service/prompt_fetch.go
service/prompt_sync_scheduler.go
repository/prompt.go
model/prompt.go
```

功能：

- 提示词查询、搜索、分类和标签筛选。
- 管理员增删改。
- 从 GitHub 仓库同步提示词。
- 保存 Markdown 预览。
- 在图片生成、画布助手和工作流中复用。

### 8. 创作工作流

相关模块：

```text
handler/workflow.go
service/workflow.go
service/workflow_agent.go
repository/workflow.go
model/workflow.go
web/src/app/(user)/workflows/
web/src/components/workflows/
```

支持公开工作流、用户工作流、变量、步骤、参考图输入和 AI 自动草拟。

AI 草拟流程：

```text
用户描述创作目标
  ↓
选择参考图
  ↓
调用 workflow_agent
  ↓
解析 AI JSON
  ↓
规范化变量和步骤
  ↓
生成工作流草稿
  ↓
用户确认后保存
```

## 八、数据库

### 数据库技术

后端使用 GORM 统一访问数据库，并在启动时执行 `AutoMigrate`。

当前构建仅使用 PostgreSQL，Harbor 使用同一 DSN 的自身驱动表；不再依赖 SQLite 或 MySQL 驱动。

### 主要数据表

```text
users
├── 用户账号、角色、密码哈希、算力点
├── 邀请关系
├── GitHub / 微信标识
└── 用户状态和登录时间

credit_logs              算力点变更记录
user_configs             用户模型偏好与同步配置
settings                 public/private 系统配置
prompts                  提示词、分类、标签和预览
assets                   后台服务器素材库
storage_objects          服务端 S3/MinIO 文件索引
storage_object_refs      对象与项目、素材、历史和任务引用
pending_storage_uploads  已签发且尚未完成登记的临时上传
ai_models                管理员维护的全局模型
user_ai_models           用户个人四类默认模型偏好（非权限）
canvas_projects          项目元数据、工作区和聊天状态
flows                    当前 Flow JSON 与 revision
flow_versions            重要 Flow 的不可变历史快照
canvas_assistant_sessions Agent 会话与展示消息事实源
canvas_agent_runs         Harbor 运行的业务投影、过程块和计划
canvas_agent_events       有序追加的 SSE 展示事件
canvas_agent_guests       临时令牌哈希及有效期
canvas_agent_workspaces   隔离的临时画布与 revision
canvas_image_tasks       画布图片异步任务
canvas_audio_tasks       画布音频异步任务
video_tasks              视频生成运行态任务
video_generation_logs    视频生成历史
image_generation_logs    图片生成历史
ai_call_logs             后端 AI 调用日志
creative_workflows       创作工作流模板
```

> 实际表名和字段以 `model/` 下模型定义及 `docs/backend/backend-database.md` 为准。

### 数据隔离

用户数据通过 JWT 中的用户身份和数据库中的 `user_id` 隔离：

```text
JWT
  ↓
user_id
  ↓
service
  ↓
repository WHERE user_id = ?
```

画布项目逻辑上使用 `(user_id, id)` 定位。

### 软删除和清理

部分历史记录和画布项目采用软删除或延迟清理，避免旧浏览器缓存重新同步时恢复已删除数据。画布项目由后台清理任务删除过期记录。

## 九、前端模块

### 页面路由

```text
web/src/app/
├── (user)/
│   ├── page.tsx             首页
│   ├── login/               登录
│   ├── canvas/              无限画布和导演台
│   ├── image/               图片生成工作台
│   ├── video/               视频生成工作台
│   ├── prompts/             前台提示词库
│   ├── assets/              我的素材
│   ├── asset-library/       服务器素材库
│   └── workflows/           创作工作流
│
├── (admin)/admin/
│   ├── users/               用户管理
│   ├── settings/            系统设置
│   ├── prompts/             提示词管理
│   ├── assets/              素材管理
│   ├── ai-logs/             AI 日志
│   └── credit-logs/         算力点日志
│
└── api/[...path]/            Next.js API 代理
```

### Zustand 状态

```text
use-user-store
└── 登录用户、Token、登录和注册状态

use-theme-store
└── 浅色/深色主题

use-config-store
└── 系统设置、模型、渠道和用户配置

use-asset-store
└── 我的素材、本地素材同步和清理

canvas stores
└── 节点、连线、视口、选择、撤销重做、助手和任务
```

### 浏览器本地存储

使用 `localforage` 管理 IndexedDB：

```text
infinite-canvas / app_state
├── infinite-canvas:canvas_store
└── infinite-canvas:asset_store

infinite-canvas / image_files
└── 图片 Blob

infinite-canvas / media_files
└── 视频和音频 Blob

infinite-canvas / image_generation_logs
└── 本地图片历史

infinite-canvas / video_generation_logs
└── 本地视频历史
```

删除画布、素材或助手会话时，清理逻辑会收集所有仍被引用的 `storageKey`，只删除未被任何对象引用的 Blob，避免误删共享媒体。

## 十、典型业务流程

### 1. 打开应用

```text
浏览器访问 :3000
  ↓
Next.js 返回页面
  ↓
client-root-init 初始化客户端状态
  ↓
请求 /api/settings
  ↓
Next.js 代理到 Go /api/settings
  ↓
读取 public settings
  ↓
初始化模型、登录开关和主题
  ↓
请求 /api/auth/me
  ↓
恢复登录用户或访客状态
```

### 2. 登录和数据同步

```text
用户登录
  ↓
获得 JWT
  ↓
保存 Token
  ↓
进入当前账号的本地数据分区，隔离访客和其他账号数据
  ↓
读取服务器画布、素材和用户配置
  ↓
初始化以云端数据为准，禁止旧本地快照自动覆盖云端
  ↓
业务写入先等待服务端确认再更新本地；画布按 Flow revision 串行保存，失败保留原记录并报错，不自动重试或覆盖远端
```

### 3. 画布生成图片

```text
选择生成节点
  ↓
读取节点配置和上游节点
  ↓
整理 prompt、参考图和模型参数
  ↓
调用 /api/v1/images/generations
  ↓
后端校验用户身份
  ↓
选择模型渠道并处理算力点
  ↓
调用第三方 AI
  ↓
解析 URL / Base64 / 多图结果
  ↓
账号结果由服务端持久化对象存储；访客 Agent 媒体保存在独立本地工作区
  ↓
创建图片节点/图片组节点
  ↓
保存画布项目
```

### 4. 视频生成

```text
发起视频请求
  ↓
准备 prompt 和参考媒体
  ↓
上传必要的参考文件
  ↓
创建第三方视频任务
  ↓
写入 video_tasks
  ↓
后端轮询未完成任务
  ↓
更新 queued / processing / completed / failed
  ↓
前端获取状态
  ↓
保存视频媒体和生成历史
  ↓
创建画布视频节点
```

### 5. 提示词同步

```text
管理员开启同步
  ↓
保存 private.promptSync
  ↓
Cron 定时执行
  ↓
抓取 GitHub 仓库
  ↓
解析提示词
  ↓
写入 prompts
  ↓
前台通过 /api/prompts 查询
```

## 十一、接口清单

### 公共接口

```text
GET  /api/health
GET  /api/health/live
GET  /api/health/ready
GET  /api/settings
GET  /api/storage/config
GET  /api/prompts
GET  /api/assets
GET  /api/files/:id
GET  /api/files/:id/content

GET  /api/proxy-image

POST /api/auth/register
POST /api/auth/login
GET  /api/auth/me

POST /api/admin/login
```

### 用户 AI 接口

```text
POST /api/v1/images/generations
POST /api/v1/images/edits
POST /api/ai/responses
POST /api/ai/chat/completions
POST /api/ai/images/generations
POST /api/ai/images/edits
POST /api/ai/videos/generations
GET  /api/ai/videos/:id
GET  /api/ai/videos/:id/content
POST /api/ai/audio/speech

兼容保留：
POST /api/v1/responses
POST /api/v1/chat/completions
POST /api/v1/audio/speech
GET  /api/v1/tts/voices

POST /api/v1/videos
GET  /api/v1/videos/:id
GET  /api/v1/videos/:id/content
GET  /api/v1/video-tasks
DELETE /api/v1/video-tasks/:id
```

### 用户画布接口

```text
GET  /api/v1/canvas/projects
POST /api/v1/canvas/projects
POST /api/v1/canvas/projects/:id/workspace
POST /api/v1/canvas/projects/:id/metadata
GET  /api/v1/canvas/projects/:id/flow/versions
GET  /api/v1/canvas/projects/:id/flow/versions/:revision
POST /api/v1/canvas/projects/:id/flow/restore
POST /api/v1/canvas/projects/delete
POST /api/v1/canvas/tasks/delete

POST /api/v1/canvas/image-tasks
GET  /api/v1/canvas/image-tasks
GET  /api/v1/canvas/image-tasks/:id
POST /api/v1/canvas/image-tasks/status
DELETE /api/v1/canvas/image-tasks/:id

POST /api/v1/canvas/audio-tasks
GET  /api/v1/canvas/audio-tasks/:id
```

内容、布局／运行状态与项目元数据分别提交：语义内容使用 Flow CAS 并记录历史，工作区按字段异步合并且不推进内容版本，元数据使用独立 CAS。复用 `flows`、`flow_versions` 和 `canvas_projects`，不为每种节点操作建表；设备阅读偏好只保存在账号／项目隔离的本机 localforage。详见[画布写入协议](backend/api-response.md#画布内容工作区与元数据)。

Harbor Agent 使用 `/api/canvas/agent` 下的访客令牌、会话、运行、SSE 事件、停止和审批接口；服务端会话与临时工作区按身份隔离，不复用用户级 NewAPI 会话。


### 用户数据、存储和工作流接口

```text
GET  /api/v1/user-config
POST /api/v1/user-config/model

POST /api/v1/files
POST /api/v1/files/presign
POST /api/v1/files/complete
POST /api/v1/files/direct
DELETE /api/v1/files/:id
DELETE /api/v1/files/:id/record
POST /api/v1/media/references/presign
POST /api/v1/media/references/complete
GET  /api/v1/storage/usage
GET  /api/v1/storage/categories
GET  /api/v1/storage/projects
GET  /api/v1/storage/files
GET  /api/v1/storage/delete-preview
POST /api/v1/storage/cleanup

GET  /api/v1/user-data/image-history
POST /api/v1/user-data/image-history
GET  /api/v1/user-data/assets
POST /api/v1/user-data/assets

GET    /api/v1/workflows
POST   /api/v1/workflows
POST   /api/v1/workflows/agent-draft
DELETE /api/v1/workflows/:id
```

### 生成历史接口

```text
GET    /api/v1/generation-logs/images
POST   /api/v1/generation-logs/images
POST   /api/v1/generation-logs/images/delete
DELETE /api/v1/generation-logs/images/:id

GET    /api/v1/generation-logs/videos
POST   /api/v1/generation-logs/videos
POST   /api/v1/generation-logs/videos/delete
DELETE /api/v1/generation-logs/videos/:id

POST /api/v1/ai-logs
```

### 管理员接口

```text
GET/POST    /api/admin/users
POST        /api/admin/users/:id/credits
DELETE      /api/admin/users/:id
GET/POST    /api/admin/models
DELETE      /api/admin/models/:id
GET         /api/admin/credit-logs
GET/DELETE  /api/admin/ai-logs

GET/POST    /api/admin/settings
POST        /api/admin/settings/channel-models
POST        /api/admin/settings/channel-test

GET         /api/admin/prompt-categories
POST        /api/admin/prompt-categories/sync
POST        /api/admin/prompt-categories/sync-all
GET/POST    /api/admin/prompts
POST        /api/admin/prompts/batch-delete
DELETE      /api/admin/prompts/:id

GET/POST    /api/admin/assets
DELETE      /api/admin/assets/:id
```

所有业务接口统一返回：

```json
{
  "code": 0,
  "data": {},
  "msg": "ok"
}
```

`code = 0` 表示成功，非 `0` 表示失败。业务失败通常仍返回 HTTP 200，前端应优先通过 `code` 判断业务结果。

## 十二、技术栈

### 后端

```text
Go 1.27.2
Gin 1.11
GORM 1.31
PostgreSQL
JWT v5
golang.org/x/crypto
Cron v3
gowebdav
godotenv
caarlos0/env
Harbor v1.32.1
FFmpeg / ffprobe
```

后端采用 REST API、JSON/multipart 请求、JWT Bearer Token、GORM AutoMigrate、后台 goroutine 轮询任务和 Cron 定时任务。

### 前端

```text
Next.js 16
React 19
TypeScript 5
Tailwind CSS 4
Ant Design 6
Zustand 5
TanStack React Query 5
Axios
localforage
lucide-react
Motion
React Markdown
CodeMirror
Photo Sphere Viewer
```

### 3D 导演台

前端还包含：

- GLB 3D 模型。
- 导演台场景、摄像机、角色和时间轴。
- 全景图环境背景。
- 关键帧和动画曲线。
- 视频导出与截图回传画布。

### 部署

```text
Docker 多阶段构建
├── Bun 构建 Next.js
├── Go 编译后端
└── Node 运行 Next.js standalone
```

## 十三、当前限制和注意事项

1. 画布项目采用单行 JSON，开发和同步简单，但不适合数据库级别的节点查询。
2. 生成任务单独建表，保证任务不随页面生命周期结束。
3. 生成历史采用完整 `payload_json`，便于恢复，但不适合对历史内部字段进行复杂查询。
4. `storageKey` 将画布节点与 Blob/对象存储解耦，避免大文件进入画布 JSON。
5. 画布和 Agent 需要真实账号，不提供访客本地画布或访客 BYOK 执行入口；账号使用后台私有渠道，浏览器本地数据仅为账号隔离缓存，不保存用户级 NewAPI Token。
6. Seedance 参考媒体需要上游可访问的公开 URL；登录用户直传媒体由 `STORAGE_PUBLIC_BASE_URL` 生成公开链接，当前 Seedance 契约不支持参考音频。
7. 服务器素材库目前主要保存 URL 或文本，尚不是完整的文件上传资产系统。
8. 画布和导演台更适合桌面端，移动端触控体验仍有限。
9. 数据库使用 GORM `AutoMigrate`，当前没有承诺历史数据库结构兼容。
10. Docker 静态资源路径仍属于待验证事项，不能认为所有生产部署场景都已完全验证。
