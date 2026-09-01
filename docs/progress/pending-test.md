---
title: 待测试
description: 当前版本已实现但仍需人工验证的变更项
---

# 待测试

## Agent Skill 后端基础链路

- `GET /api/agent-skills` 只返回启用的系统 Skill；系统 Skill 文件读取拒绝非法路径、非文本扩展名和停用 Skill。
- 登录用户通过 `/api/v1/agent-skills` 只能查看、保存和删除自己的用户 Skill，不能跨用户或操作系统 Skill。
- 管理员可通过 `/api/admin/agent-skills` 管理系统 Skill；保存 Skill 与附属文件应保持事务性，删除后不遗留附属文件。
- 验证中文正文按 Unicode 字符数限制，附属文件路径不接受绝对路径、路径穿越、反斜杠或 `SKILL.md`。

## Agent Skill 前端链路

- 首页和画布助手工具栏都可打开 Skill 弹层，使用“个人 / 通用”双 Tab 和可滚动 List 展示用户与系统 Skill，显示描述和选择状态，停用 Skill 不可选择。
- 已选 Skill 会显示在输入框下方，可直接移除；入口显示已选数量（最多 5 个），让用户明确知晓它们将作用于当前 Agent 对话。
- Skill 选择仅持久化 Skill ID；发送 Agent 请求时，已启用且被选中的 Skill 正文会追加到系统提示，刷新页面后选择状态仍保留。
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
