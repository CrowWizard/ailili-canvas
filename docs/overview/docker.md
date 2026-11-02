---
title: Docker 部署
description: 使用 Docker Compose 部署无限画布
---

# Docker 部署

如果你希望在自己的机器或服务器上运行项目，可以直接使用 Docker Compose。

## 使用发布镜像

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

## 本地构建镜像

如果需要基于当前源码构建镜像：

```bash
cp .env.example .env
docker compose -f docker-compose.local.yml up -d --build
```

前端默认构建 ZnMo 品牌。需要原“枕墨”名称和图标时，在根目录 `.env` 中设置 `NEXT_PUBLIC_BRAND=legacy` 后重新构建；两个 Compose 文件会将其作为构建参数传入。直接构建可用 `docker build --build-arg NEXT_PUBLIC_BRAND=legacy -t infinite-canvas:local .`。发布镜像的品牌已经固化，仅修改容器运行环境不会切换品牌。


## 数据目录

`docker-compose.yml` 使用 Redis 和 MinIO，并把相关数据保存在本地 `./data` 下。应用当前只支持 PostgreSQL，需要在 `.env` 中配置可从应用容器访问的 `DATABASE_DSN`；不要使用 SQLite 文件路径。

设置管理员密码、JWT Secret 和对象存储凭据。MinIO/S3 的 `STORAGE_ENDPOINT` 供后端访问，`STORAGE_PRESIGN_ENDPOINT` 必须能被浏览器访问，`STORAGE_PUBLIC_BASE_URL` 必须可被浏览器及上游 AI 访问；不要把容器内部主机名作为浏览器上传或公开地址。

按 `.env.example` 设置持久的 `USER_CREDENTIAL_ENCRYPTION_KEY`（`openssl rand -base64 32`），不要在每次容器重建时更换。此值仅供服务端使用，不是用户级 NewAPI 配置。

Seedance 参考素材通过对象存储预签名地址直传。请将 `STORAGE_PUBLIC_BASE_URL` 配置为火山方舟可访问的对象存储公网地址；使用内置 MinIO 时，`minio-init` 会自动为桶配置浏览器直传所需的 CORS（含 `PUT` 和 `Content-Type`）。

运行后分别检查 `/api/health/live` 和 `/api/health/ready`；ready 只有 PostgreSQL、Redis 和对象存储均可用时才返回成功。Docker 静态资源路径及本次合入后的完整启动链路尚待验证，不代表生产部署已经全部通过。
