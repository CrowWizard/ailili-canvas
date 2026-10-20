# Docker 依赖 + Go API 容器 + 主机 Nginx

与 `deploy/ansible/` 完全独立。本目录部署 Docker PostgreSQL、Redis、Silo、Go API；前端构建为静态文件，由主机 Nginx 提供，不运行 Node/Next.js 服务。

## 默认目标与资源

- 清单：`43.255.159.8:22`，用户 `root`，Ubuntu/Debian，默认 `linux/amd64`。
- 默认未启用 TLS 时使用 `http://43.255.159.8`；当前目标已通过本地配置启用 `https://canves.dyaicc.com`，`https://api.dyaicc.com` 单独代理现有 NewAPI。
- 远程目录：`/opt/infinite-canvas-docker`。
- Compose 项目/网络/命名卷均使用 `infinite-canvas-docker` 命名空间，不操作其他项目。
- PostgreSQL：`postgres:16-alpine`；Redis：`redis:7.4-alpine`，仅容器网络可连接，不映射主机端口。
- Silo：`docker.io/pgsty/silo:RELEASE.2026-08-06T00-00-00Z`，S3/控制台分别绑定 `127.0.0.1:19000/19001`。
- Go API：在目标机从本次源码构建 `infinite-canvas-api:发布摘要`，仅绑定 `127.0.0.1:18080`。
- Nginx：管理 `/etc/nginx/conf.d/infinite-canvas-docker.conf` 和启用 NewAPI 域名时的 `infinite-canvas-newapi.conf`，保留其他配置；缺少标准 Nginx 包时安装，配置通过 `nginx -t` 后才重载。

Silo 使用标准 S3 接口和官方保留的 `MINIO_*` 配置，包含 mcli。参考 [官方容器与版本说明](https://silo.pgsty.com/blog/release/silo-20260806/)；不是旧 MinIO 镜像替代下载地址。

## 前提与运行

控制机需要 Python 3.11+、Ansible Core 2.19+、Bun、OpenSSL、GNU tar。目标机需要可用 Docker Engine 与 Compose v2、SSH 和 Python 3。Ansible 不卸载或重启已有 Docker 项目，不配置整机防火墙；目标机须允许所选网站端口，域名 HTTPS 须开放 80/443 并把域名 A/AAAA 正确指向目标机。

```bash
cd deploy/ansible-docker
source ~/.bashrc
export CANVES_PASSWORD

# 凭据只从控制机环境读取，不要把值写入清单或命令行。
ansible-playbook build.yml
ansible-playbook site.yml
```

`build.yml` 使用 Bun 锁文件构建前端，输出 `.artifacts/api-source.tar.gz`、`web.tar.gz`、`manifest.json`。源码归档只包含指定 Go 源文件、内嵌提示词、模块文件、版本记录和本目录的 Dockerfile，不打包 `.env`、业务数据、Git 或部署密钥。镜像构建使用独立源码上下文，不使用根目录旧 Dockerfile。

`site.yml` 首次生成本目录 `.secrets.yml`（0600、Git 忽略），后续沿用；初始化独立资源、构建 API 镜像、安装静态文件、启动容器、配置 Nginx 并执行真实验收。SSH 密码不会写入该文件。管理员用户名默认 `admin`，管理员密码为其中的 `canvas_admin_password`；仅在可信终端读取，不要粘贴到日志或 Git。

请安全备份 `.secrets.yml`，不要在已有数据库、Silo 数据或加密配置保留期间删除/重新生成它；重新初始化管理员环境变量不能代替修改现有账号密码。

## 域名 HTTPS 与自动续期

`vars.https.example.yml` 提供本机双域名示例：画布使用 `canves.dyaicc.com`，现有 NewAPI 使用 `api.dyaicc.com`（上游 `127.0.0.1:3000`）。这是 Nginx 代理，不重启或改写现有 NewAPI 容器。

```bash
cp vars.https.example.yml vars.local.yml
source ~/.bashrc
export CANVES_PASSWORD
ansible-playbook https.yml
```

`https.yml` 用于已有 Docker 部署，不重新构建镜像；首次新部署在写好 `vars.local.yml` 后直接执行 `build.yml` 和 `site.yml`，完整部署也会保留 HTTPS。域名证书由系统 Certbot 通过 webroot HTTP-01 分别申请，两条独立 lineage 位于 `/etc/letsencrypt/live/域名/`，不停止 Nginx，不反复重发未到期证书。HTTP 非 challenge 路径跳转至 HTTPS。
HTTPS 画布站点启用 Nginx HTTP/2（TLS/ALPN `h2`），无 TLS 的 HTTP 端口不启用。模板更新需在控制机保留 `.secrets.yml` 后重新执行 `ansible-playbook https.yml`；任务会先写入专用站点、全局 `nginx -t`，验证通过才重载 Nginx。该入口还会应用本项目 API／Silo 的 HTTPS 环境配置，不改写现有 NewAPI 业务容器；若仅启用 HTTP/2，可直接修改目标机画布站点的两条 TLS listen 并执行 `nginx -t && systemctl reload nginx`。发布后用 `curl --http2 -I https://canves.dyaicc.com/` 或浏览器 Network Protocol 确认 `h2`。

`canvas_acme_email` 可填写联系邮箱，默认不注册联系邮箱。签发后启用 `certbot.timer`，成功续期通过 `/etc/letsencrypt/renewal-hooks/deploy/infinite-canvas-docker-nginx` 执行 `nginx -t` 和 reload，仅处理这两条 lineage。80 端口和 ACME webroot 必须长期可访问。

画布的 `PUBLIC_BASE_URL` 和 Silo 预签名上传地址同步为 HTTPS 域名；浏览器通过同源私有媒体入口读取，上游使用站点上的限时导出链接。真实验收会经 HTTPS 执行签名 PUT 和受控下载校验。可在目标机检查续期：

```bash
certbot renew --cert-name api.dyaicc.com --dry-run
certbot renew --cert-name canves.dyaicc.com --dry-run
systemctl status certbot.timer
```

## 配置与数据

可修改 `inventory.ini` 更换服务器；非提交的 `vars.local.yml` 可覆盖 `defaults.yml`，例如：

```yaml
canvas_nginx_port: 8088
canvas_public_url: http://43.255.159.8:8088
canvas_server_name: 43.255.159.8
```

更换 IP、端口或域名后必须同步 `canvas_public_url`。浏览器与外部 AI 供应商必须能访问该地址。域名 TLS 使用上述 Certbot 流程；如由其他 HTTPS 入口终止 TLS，应设置正确的公网 URL 并明确由哪个入口管理证书，避免两个控制器同时改写站点。

容器内 API 经 `http://postgres:5432`、`redis:6379`、`http://silo:9000` 访问依赖。应用使用独立桶受限账号，Silo root 凭据不交给应用；Bucket 不允许匿名读取、列桶或写入。`/infinite-canvas/` 仅保留签名 PUT/OPTIONS，旧公开路径的 GET/HEAD 返回 403，不能绕过应用权限。

媒体先经 Go 校验票据、当前对象权限及浏览器会话，再以 `X-Accel-Redirect` 交给 Nginx 的 `internal` 代理传输；Go 不转发文件体。浏览器走 `/api/files/:id/content?ticket=...`，上游走无需 Cookie 的 `/media/files/:id/content?ticket=...`。媒体缓存改为 `private, no-cache`，保留原生 Range、ETag 和条件请求；浏览器有 `CORP: same-origin`，上游没有该限制，不再使用一年公开 `immutable` 缓存。

`canvas_media_browser_ttl_seconds` 默认 `1800`，`canvas_media_upstream_ttl_seconds` 默认 `7200`，分别写入 `MEDIA_BROWSER_TTL_SECONDS` 与 `MEDIA_UPSTREAM_TTL_SECONDS`；范围为 `1..86400`、`1..604800` 秒。返回的 `expiresAt` 用于前端续期，票据过期不会登出。持久化与 ZIP 只保存稳定引用，不保存临时票据；未新增 Service Worker。

切换时必须一并发布前端、API、Nginx 模板和私有 Bucket 策略，不能只替换前端。`STORAGE_PUBLIC_BASE_URL` 仅识别历史 URL，不再作为读取出口；内部 API、Silo 端口仍只允许回环。已公开或已下载到第三方缓存的历史字节无法追回，应同时清理可控 CDN 缓存；此改造不提高首次大文件下载带宽。

四个命名卷保存数据库、缓存、Silo 对象及 `/app/data`（包括 AI 日志）。静态版本位于 `releases/发布摘要/web`，`current` 链接切换当前站点。重复部署校验归档 SHA256、复用同版本镜像、恢复缺失静态文件，不清空数据。

页面入口（裸路由、HTML、目录首页及 Next 导出 RSC `.txt`）使用 `Cache-Control: no-cache`，普通导航需校验当前版本；`/_next/static/` 成功及 304 响应可长期 `immutable`，缺失脚本为 `no-store`。更新前端时必须应用当前 Nginx 模板并校验、重载配置；只切换 `current` 或沿用仅 reload 的旧更新包不会改变旧缓存规则。曾按旧策略缓存的浏览器可能仍需一次强制刷新；不会自动重载正在编辑的页面。

```bash
# 在目标机查看本项目状态/日志
cd /opt/infinite-canvas-docker
docker compose --project-name infinite-canvas-docker ps
docker compose --project-name infinite-canvas-docker logs --tail 100 app
```

不要对共享主机执行全局 `docker system prune`；不要使用 `down --volumes` 删除本项目数据。升级前备份 PostgreSQL 和 Silo 数据，保留匹配版本的 `.secrets.yml` 与归档。

## 自动验收范围

部署会检查容器健康、公网 API、静态页面、回环端口不可外连、API 非 root 用户、FFmpeg/ffprobe；实际生成 PNG，登录、经 Nginx 预签名 PUT、登记、携当前会话和浏览器票据下载比对 SHA256，再验证无需 Cookie 的上游票据。还检查 HEAD、206/304/416、私有缓存、旧对象 GET/HEAD、源站匿名读取、列桶/写入及内部路径拒绝。验收对象与临时 PNG 会清理。

不配置或测试真实 AI 供应商，也不自动导入其他部署的数据。完成后需在后台配置共享渠道和全局模型。
