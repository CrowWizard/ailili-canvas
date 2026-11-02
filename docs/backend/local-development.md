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

已有 `.env` 不要重新复制覆盖：逐项对照 `.env.example` 补缺失项，保留现有密码、JWT／凭据加密密钥和连接串。示例覆盖 `config.Config` 当前读取的 25 项环境变量；`config.Load()` 先加载工作目录的 `.env`，再解析配置，进程中已设置的同名变量优先。修改后需重启后端；前端不会加载根目录 `.env`。

默认配置下：

- 后端端口是 `8080`
- 前端端口是 `3000`
- 当前构建使用 PostgreSQL，通过 `STORAGE_DRIVER=postgres` 和 `DATABASE_DSN` 配置
- Redis 通过 `REDIS_URL` 配置，启动时必须可连接
- MinIO/S3 通过 `STORAGE_*` 环境变量配置；`STORAGE_ENDPOINT` 为内部对象存储地址，`STORAGE_PRESIGN_ENDPOINT` 为浏览器可达的上传入口，`PUBLIC_BASE_URL` 为实际应用根地址而非对象存储地址
- 配置持久的 `USER_CREDENTIAL_ENCRYPTION_KEY`，可用 `openssl rand -base64 32` 生成；不能在每次重启时更换
- `MEDIA_BROWSER_TTL_SECONDS=1800`、`MEDIA_UPSTREAM_TTL_SECONDS=7200` 分别控制浏览器／上游媒体票据，允许范围为 `1..86400`／`1..604800` 秒；独立于 `JWT_EXPIRE_HOURS`
- `VIDEO_REFERENCE_INPUT_MODE=url` 使用限时上游票据，`data_url` 始终转换图片为 base64；`DATABASE_SLOW_QUERY_THRESHOLD_MS=200` 设置慢查询阈值，单位毫秒，日志写入 `AI_LOG_DIR` 同级的 `database-slow/`

`PUBLIC_BASE_URL` 必须替换为实际站点根地址，并由同源 Nginx 接续 `/media/files/` 和内部存储转发；外部 AI 服务必须能访问它。局域网地址只适合本机／内网访问，不能当作已验证的公网出口。`STORAGE_PUBLIC_BASE_URL` 仅用于识别历史对象 URL，不提供匿名读取。

模型渠道及其 NewAPI 地址／凭据在后台配置，应用不读取 `NEWAPI_BASE_URL`；不要把已取消的超分、分割模型或 Agent 上下文窗口配置加回环境文件。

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

当前前端为静态导出，`API_BASE_URL` 不再被读取，开发服务器也未配置 API rewrite。需要使用同时转发前端、`/api/`、`/media/files/` 与内部存储路径的同源 Nginx 入口访问完整应用；后端端口改变时调整代理配置，而不是添加无效环境变量。私有媒体代理要求见[部署说明](../deployment-without-docker.md#四配置环境变量)。

### 前端品牌选择

默认构建使用 **ZnMo**：图标来自根目录 `logo-1.png`，登录后的品牌文字来自 `name.png`，浏览器图标、加载图和画布 Agent 收起图标统一选择对应资源。裁切后的透明小图保存在 `web/public/brand/znmo/`，不直接加载原始大图；旧品牌资源继续保留。

在 `web` 目录构建旧“枕墨”品牌：

```bash
NEXT_PUBLIC_BRAND=legacy bun run build
```

新品牌可不设置参数，或显式使用 `NEXT_PUBLIC_BRAND=znmo bun run build`。开发预览同样可在 `bun run dev` 前设置该变量。选择在构建时固化，不能只在已构建的静态站点上修改运行环境变量。

根目录 Docker 构建使用 `--build-arg NEXT_PUBLIC_BRAND=legacy`；两个 Compose 文件读取根目录 `.env` 的 `NEXT_PUBLIC_BRAND` 并转成构建参数。品牌只切换显示名称和图像，不改变路由、认证接口、账号缓存键或历史画布内容；已构建镜像不会因运行环境变量变化自动切换品牌。

## 常见场景

- 改画布、页面和交互：主要看 `web/`
- 改接口、业务逻辑和数据库：主要看仓库根目录下的 Go 代码
- 改文档站内容：主要看 `docs/`
