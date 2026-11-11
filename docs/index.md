# 无限画布文档索引

## 项目介绍

- [快速开始](overview/quick-start.md)
- [功能介绍](overview/features.md)
- [Docker 部署](overview/docker.md)
- [第三方 GitHub 提示词仓库](overview/third-party-prompt-repositories.md)

## 操作手册

- [画布节点操作手册](canvas/canvas-node-manual.md)
- [画布快捷键](canvas/canvas-shortcuts.md)
- [视频模型配置：Wan 3、王牌 AI 与 Seedance metadata／tun](backend/video-model-settings.md)

## 开发文档

- [不使用 Docker 的部署与 Ansible 单机配置](deployment-without-docker.md)
- [Docker PostgreSQL/Redis/Silo/API 与 Nginx 静态部署](../deploy/ansible-docker/README.md)
- [API 与前端手动更新 Skill](../.agents/skills/canvas-manual-update/SKILL.md)
- [43.255.159.8 部署与回滚计划](progress/deploy-43.255.159.8-plan.md)
- [本地开发](backend/local-development.md)
- [接口响应约定](backend/api-response.md)
- [系统配置数据结构](backend/system-settings.md)
- [后端数据库说明](backend/backend-database.md)
- [画布数据结构](backend/canvas-data-structure.md)

## 商务合作

- [开源协议](business/license.md)
- [商务合作](business/business.md)

## 赞助支持

- [打赏支持](support/donate.md)

## 项目进度

- [待测试](progress/pending-test.md)
- [TODO](progress/todo.md)
- [视频拆解到画布：研究与实施计划](progress/video-to-canvas-plan.md)
- [VIP 与 Seedance 接入计划](progress/vip-seedance-plan.md)
- [音频节点修改计划：Seed-Audio 1.0](progress/audio-node-seed-audio-plan.md)
- [图片节点高级功能实施计划](../.autohand/plans/finished/image-node-advanced-features-plan.md)
- [画布 Agent 与媒体任务可靠性改进计划](../.autohand/plans/canvas-agent-media-reliability-plan.md)

## 说明

- 画布和“我的素材”需要登录；浏览器本地数据为账号隔离缓存，账号同步可用时同步保存到云端，不恢复或自动合并历史访客画布。
- 本地直连模式下，AI API Key 保存在浏览器本地，并由前端直接请求 OpenAI 兼容接口。
- 画布登录门禁、有效 token 跨标签恢复及业务 API 独立鉴权的待验收事项见 [待测试](progress/pending-test.md)；访客本地画布及访客 Agent BYOK 入口已移除。
