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
- 登录本地管理员账号，在管理后台配置私有模型渠道和全局模型，并为普通账号启用所需模型；普通账号无需配置用户级 API Key 或 NewAPI Token。
- 如果需要提示词仓库内容，可进入 `/admin/prompts` 拉取或同步。

## 说明

- 未登录时画布项目和“我的素材”保存在浏览器本地；登录且账号同步可用时同步到账号/云端，访客数据不会自动上传或合并到账号。
- 访客画布 Agent 可使用浏览器保存的 BYOK 配置，执行时提交服务端；登录账号使用后台私有渠道。
- Docker 静态资源路径和本次合入后的依赖启动仍需验证，参见待测试文档。
