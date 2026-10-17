---
title: 快速开始
description: 用最少步骤把无限画布跑起来
---

# 快速开始

如果你只是想先把项目跑起来，优先使用 Docker。

## Docker 启动

```bash
git clone git@github.com:CrowWizard/ailili-canvas.git infinite-canvas
cd infinite-canvas
cp .env.example .env
docker compose up -d
```

启动后访问：

```text
http://localhost:3000
```

默认管理员账号：

```text
用户名：admin
密码：.env 中的 ADMIN_PASSWORD
```

## 本地构建镜像启动

如果你需要基于当前源码本地构建镜像：

```bash
cp .env.example .env
docker compose -f docker-compose.local.yml up -d --build
```

## 首次使用建议

- 修改默认管理员密码并配置 PostgreSQL、Redis 和 MinIO/S3；对象存储上传地址与公开 URL 必须可由浏览器和上游 AI 访问。
- 登录本地管理员账号，在管理后台配置私有模型渠道，并在 `/admin/models` 启用所需全局模型；所有已登录账号（包括新注册用户）即可直接查询和使用，无需逐用户授权、预先创建个人默认模型记录或配置用户级 API Key / NewAPI Token。个人设置可选择全局启用且类型匹配的四类默认模型。
- 如果需要提示词仓库内容，可进入 `/admin/prompts` 拉取或同步。

## 说明

- 画布和“我的素材”必须登录后使用；浏览器保留账号隔离缓存，账号同步可用时同步到云端，不自动恢复或合并历史访客数据。
- 登录账号使用后台私有渠道；不提供访客本地画布和访客 Agent BYOK 执行入口，服务端业务 API 独立鉴权。
- Docker 静态资源路径和本次合入后的依赖启动仍需验证，参见待测试文档。
