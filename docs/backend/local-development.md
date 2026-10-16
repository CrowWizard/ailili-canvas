---
title: 本地开发
description: 前后端分开启动时的本地开发方式
---

# 本地开发

如果你需要改代码，建议前后端分开启动

## 1. 准备环境变量

```bash
cp .env.example .env
```

默认配置下：

- 后端端口是 `8080`
- 前端端口是 `3000`
- 当前构建使用 PostgreSQL，通过 `STORAGE_DRIVER=postgres` 和 `DATABASE_DSN` 配置
- Redis 通过 `REDIS_URL` 配置，启动时必须可连接
- MinIO/S3 通过 `STORAGE_*` 环境变量配置；浏览器直传地址与公开媒体地址必须可访问
- 配置持久的 `USER_CREDENTIAL_ENCRYPTION_KEY`，可用 `openssl rand -base64 32` 生成；不能在每次重启时更换

## 2. 启动后端

在仓库根目录执行：

```bash
go run .
```

如需编译后运行，在根目录执行 `go build`，再执行 `./canvas`。默认产物名为 `canvas`，不要继续启动旧的 `infinite-canvas` 或 `ailili-canvas` 文件；更新源码后须重启运行中的后端。

后端会读取根目录 `.env`，并监听：

```text
http://127.0.0.1:8080
```

## 3. 启动前端

在 `web` 目录执行：

```bash
bun run dev
```

前端默认访问：

```text
http://localhost:3000
```

开发代理默认转发到 `http://127.0.0.1:8080`。如果你的后端端口不同，启动前设置 `API_BASE_URL`

## 常见场景

- 改画布、页面和交互：主要看 `web/`
- 改接口、业务逻辑和数据库：主要看仓库根目录下的 Go 代码
- 改文档站内容：主要看 `docs/`
