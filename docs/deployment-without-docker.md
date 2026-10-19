# 不使用 Docker 的部署说明

本文说明如何在 Linux 服务器上直接部署无限画布项目，不使用 Docker。

## Ansible 复用已有服务部署

已有 PostgreSQL 16、Redis、Silo 和 Nginx 的共享主机使用 `deploy/ansible/existing.yml`，不要执行面向新服务器的 `site.yml`。

此入口按当前共享环境固定为 PostgreSQL `5433`、Redis DB `0`、Silo `/opt/silo/mcli` 的 `myminio` 别名，以及 Nginx `82`。不会重装或重启 PostgreSQL、Redis、Silo，不改变 Redis 密码，也不覆盖已有 Nginx 站点。

### 初始化与配置

1. 清除 PostgreSQL 14 服务端、客户端及指向它们的两个旧元包，保留 PostgreSQL 16；先模拟 APT 操作，拒绝新版本安装或其他软件包删除，不执行 autoremove。仅在旧数据目录不存在时清理残留目录、日志和失败单元缓存；若出现旧数据则停止，要求先人工确认。
2. 在现有 `5433` 实例创建 `infinite_canvas` 角色和同名数据库，角色拥有该库但不是超级用户；表由应用首次启动创建。
3. 保留 Redis 原有配置，应用使用 `redis://127.0.0.1:6379/0`。
4. 通过已有 `myminio` 别名创建 `infinite-canvas` Bucket、独立应用账户和 Bucket 范围权限；Bucket 保持私有，不开放匿名读取、列目录或写入。
5. 安装 FFmpeg、ffprobe 及 Ansible 数据库管理依赖，发布到 `/opt/infinite-canvas` 并启用 `infinite-canvas-api.service`。
6. Nginx `82` 提供页面和 API；媒体经鉴权后交由 `internal` 代理读取私有 Silo，对象路径只开放签名 PUT/OPTIONS，保留签名 Host 与 URI。
7. 仅添加本应用的 IPv4/IPv6 规则：允许 `82`，拒绝非回环接口访问 `8080`；通过 `infinite-canvas-firewall.service` 开机恢复，不启用 UFW、不清空现有规则、不改变其他端口策略。

控制机准备 Ansible Core 2.19 和 `requirements.yml` 中的集合，将主机填入已忽略的 `inventory.ini`，再复制 `existing.vars.example.yml` 为 `existing.vars.yml`。其中四个密码/密钥分别使用 `openssl rand -hex 32`，凭据加密密钥使用 `openssl rand -base64 32 | tr -d '=\n'`；生成一次并固定保存，然后用 Ansible Vault 加密。

```bash
cd deploy/ansible
source ~/.bashrc
# WSAPP_PASSWORD 只供 SSH 认证，不写入清单或应用配置。
ansible-playbook -i inventory.ini existing.yml --vault-password-file deployment.vault-pass
```

实际部署的 `existing.vars.yml`、`deployment.vault-pass` 和 `inventory.ini` 均为本机私密文件，不提交 Git；Vault 密码文件与加密变量都应限制为 `0600`。查看管理员密码可用 `ansible-vault view existing.vars.yml --vault-password-file deployment.vault-pass`，对应字段为 `canvas_admin_password`。后续修改已创建管理员的密码应通过正式管理接口完成，并同步加密变量；只修改环境变量不会重置数据库里的密码。

此入口复用 `build.yml` 生成的 `.deploy-artifacts/linux-<架构>/canvas` 和 `web.tar.gz`。本次部署使用现有 Linux 二进制和 `web/out` 打包产物，没有在目标机编译。固定配置按 `defaults.yml`、`existing-defaults.yml`、私密 `existing.vars.yml` 顺序覆盖。

支持分步执行 `--tags postgres14`、`dependencies`、`database`、`redis`、`storage`、`firewall`、`application`、`nginx` 和 `verify`。验收从控制机检查公网就绪状态和 `8080` 隔离，实际生成 PNG、预签名上传、登记，以当前会话及浏览器票据下载核对 SHA-256，再验证无需 Cookie 的上游票据、Range/ETag，以及旧链接和源站匿名读取拒绝；最终删除验收对象。

访问地址为 `http://<主机IP>:82`。该入口是 HTTP，不申请证书；正式公网使用仍建议配置 HTTPS。真实 AI 生成需要另外配置后台私有渠道和启用模型。服务和端口规则设置了开机自启，但部署不会为了验证而重启共享服务器。
HTTPS 站点模板使用 `listen 443 ssl http2`，部署 HTTPS 模板后需先 `nginx -t` 再 reload Nginx；HTTP 入口不启用 HTTP/2。检查部署版本支持的 `http2` listen 参数后，用 `curl --http2 -I https://<画布域名>/` 或浏览器 Network Protocol 确认实际协商 `h2`。

## Ansible 全量单机部署

`deploy/ansible/` 提供 Ubuntu 22.04+ / Debian 12+ 专用单机部署，支持 Linux amd64、arm64。它安装 PostgreSQL、Redis、MinIO、FFmpeg、Nginx，分发 Go API 和静态前端，创建 systemd 服务、配置对象存储，并可自动申请和续期 HTTPS 证书。目标机只需 Python 3、SSH 和 sudo 权限，不安装 Go、Node.js 或 Docker。

### 部署前提

- 使用一台专用服务器，准备两个不同域名，例如 `canvas.example.com` 和 `storage.example.com`，DNS 指向该服务器。启用 HTTPS 时，两个域名的所有 A/AAAA 记录都必须正确，且公网可以访问 80、443 端口。
- 控制机安装 Python 3.11+、Ansible Core 2.19、Git、Go（版本见根目录 `go.mod`）、Node.js 22+、Bun 1.3+ 和 tar。控制机需要访问 GitHub、Go 模块源和前端依赖源；目标机需要访问系统软件源和证书服务。
- MinIO 社区版已[停止维护并转为源码分发](https://github.com/minio/minio#source-only-distribution)，旧下载站点可能不可用。本配置从固定源码版本构建 MinIO 和 mc，不使用旧二进制下载地址。固定版本并不意味着仍有安全维护；生产使用需自行评估维护及 AGPL 许可要求。
- 默认启用 UFW：允许清单里的 SSH 端口和 80/443，拒绝外部访问 5432/6379/8080/9000/9001，默认拒绝其他未允许的入站连接。不清空已有 UFW 规则；有其他业务的机器不要直接套用。云安全组仍需单独配置。

### 准备清单和固定密钥

在项目根目录执行：

```bash
python3 -m venv .venv-ansible
. .venv-ansible/bin/activate
pip install 'ansible-core>=2.19,<2.20'
cd deploy/ansible
ansible-galaxy collection install -r requirements.yml
cp inventory.example.ini inventory.ini
cp vars.example.yml vars.yml
```

编辑 `inventory.ini` 的 IP、SSH 用户和实际 SSH 端口；编辑 `vars.yml` 的两个域名、证书邮箱和七项密钥。管理员密码、数据库密码、Redis 密码、MinIO 管理密码、MinIO 应用密钥、JWT 密钥分别执行一次 `openssl rand -hex 32`，填入六个独立的 64 位十六进制值；凭据加密密钥执行 `openssl rand -base64 32 | tr -d '=\n'`，填入 43 位无填充 Base64 值。

```bash
ansible-vault encrypt vars.yml
```

密钥由操作者生成并持久保存，不会在部署时重新生成。`vars.yml`、实际主机清单和构建产物已被 Git 忽略；Vault 密码不要提交到仓库。后续修改变量用 `ansible-vault edit vars.yml`。修改已创建管理员的配置密码不等于重置数据库里的管理员密码。

### 构建并部署

```bash
# 在 deploy/ansible/ 下执行。默认构建 linux-amd64。
ansible-playbook build.yml
ansible-playbook -i inventory.ini site.yml --ask-vault-pass --ask-become-pass
```

ARM64 目标机两条命令都追加 `-e canvas_arch=arm64`。构建产物位于根目录 `.deploy-artifacts/linux-<架构>/`，包括 `canvas`、`web.tar.gz`、`minio` 和 `mc`。构建任务可用 `--tags app` 或 `--tags minio` 单独运行；运行构建会更新本地 `web/out`，请勿把它当作线上正在使用的静态目录。

首次 HTTPS 部署先启动 HTTP 验证站点，再由 Certbot 获取覆盖两个域名的证书，最后启用 HTTPS 和续期定时器。内网试用可设置 `canvas_tls: false`，此时站点、上传和限时媒体入口均使用 HTTP，不应传输生产凭据。配置不自动修改 DNS，也不覆盖其他站点配置。

默认目录及服务：

| 项目 | 位置 / 名称 |
| --- | --- |
| 应用配置 | `/opt/infinite-canvas/.env`，root 与运行组可读 |
| 应用版本 | `/opt/infinite-canvas/releases/<内容摘要>/`，`current` 指向当前版本 |
| 应用日志 | `/var/lib/infinite-canvas/app/logs/ai-calls` |
| 对象存储数据 | `/var/lib/infinite-canvas/minio` |
| PostgreSQL / Redis 数据 | 发行版默认持久化目录 |
| API / MinIO 服务 | `infinite-canvas-api` / `infinite-canvas-minio` |
| 基础服务 | `postgresql`、`redis-server`、`nginx` |

更新代码后重新构建、执行 `site.yml`。API 二进制和静态前端按内容摘要放入新目录，再切换软链接，不覆盖运行中的二进制；数据库、对象存储和固定密钥不随发布清空，也不自动删除旧版本。配置会重新施加对象存储用户和策略、检查证书，因此重复运行不保证 `changed=0`，但不应无条件重启应用。

### 安全边界和验收

- MinIO API 和控制台只监听本机，控制台不经 Nginx 暴露；临时管理可使用 SSH 隧道。应用使用独立的 Bucket 用户，不使用 MinIO 管理账号。
- Bucket 禁止匿名读取；应用验证创建者、管理员或正式目录发布权限，再由 Nginx 传输文件。浏览器票据绑定当前登录，上游导出票据无需 Cookie、独立过期，但每次仍检查签发账号及对象权限。
- CORS 仅允许画布域名，通过 MinIO 服务端配置处理；存储代理保留原始 Host，避免破坏预签名 PUT。
- Go API 本身仍监听 `:8080`。默认 UFW 阻止外部访问；如果设置 `canvas_manage_firewall: false`，必须自行配置等效防火墙或安全组。
- 部署末尾检查依赖就绪与真实媒体上传/受控读取。仍需人工验收画布保存、实际浏览器续期、Agent 流式响应和真实 AI 生成；首次登录后配置后台私有模型渠道及启用模型。
- 更新前备份 PostgreSQL、Redis、MinIO 数据及加密变量。单机部署不是高可用，也不会自动执行数据备份或数据库降级回滚。

```bash
curl -f https://canvas.example.com/api/health/ready
sudo journalctl -u infinite-canvas-api -u infinite-canvas-minio -f
sudo certbot renew --dry-run
```


## 一、部署架构

```text
用户浏览器
        ↓
Nginx :80 / :443
        ├── 静态前端：web/out
        └── /api/* → Go API :8080
                         ↓
                   PostgreSQL
                   Redis / MinIO(S3)
```

生产环境由 Nginx 直接托管静态前端 `web/out`，并将 `/api/` 转发到监听 `8080` 的 Go API。

## 二、环境要求

需要安装：

```text
Go 1.27.2+
Node.js 22+
Bun 1.3+
Git
FFmpeg（含 ffprobe，用于媒体元数据、PCM 音频封装和视频拼接）
PostgreSQL、Redis 和 MinIO/S3（可使用外部服务）
Nginx，可选
```

检查版本：

```bash
go version
node --version
bun --version
git --version
```

## 三、获取项目

以下以 `/opt/infinite-canvas` 为项目目录：

```bash
sudo mkdir -p /opt
git clone https://github.com/CrowWizard/ailili-canvas.git /opt/infinite-canvas
sudo chown -R "$USER":"$USER" /opt/infinite-canvas
cd /opt/infinite-canvas
```

## 四、配置环境变量

```bash
cd /opt/infinite-canvas
cp .env.example .env
mkdir -p data
nano .env
```

至少检查并修改：

```env
PORT=8080
ADMIN_USERNAME=admin
ADMIN_PASSWORD=请修改为强密码
JWT_SECRET=请修改为随机长字符串
```

生成随机 JWT Secret：

```bash
openssl rand -base64 48
```

不要在生产环境使用默认值：

```text
ADMIN_PASSWORD=infinite-canvas
JWT_SECRET=infinite-canvas
```

当前版本为 PostgreSQL 专用构建，需要先准备 PostgreSQL 数据库，并在 `.env` 中配置连接信息：

使用 PostgreSQL 管理员账号执行项目提供的初始化脚本。密码通过 `psql` 变量传入，不会写入脚本：

```bash
psql -v ON_ERROR_STOP=1 -U postgres -d postgres \
  -v db_password='请替换为强密码' \
  -f scripts/init-postgres.sql
```

该脚本创建 `infinite_canvas` 登录角色和同名数据库；数据表由应用首次启动时的 GORM `AutoMigrate` 创建。

```env
STORAGE_DRIVER=postgres
DATABASE_DSN=host=127.0.0.1 user=infinite_canvas password=你的密码 dbname=infinite_canvas port=5432 sslmode=disable
```

还需配置 Redis 和对象存储。示例假设 MinIO 运行在本机；生产部署需换成实际可访问地址和密钥：

```env
REDIS_URL=redis://127.0.0.1:6379/0
STORAGE_PROVIDER=s3
STORAGE_ENDPOINT=http://127.0.0.1:9000
STORAGE_PRESIGN_ENDPOINT=https://storage.example.com
STORAGE_REGION=us-east-1
STORAGE_BUCKET=infinite-canvas
STORAGE_ACCESS_KEY=请替换
STORAGE_SECRET_KEY=请替换
STORAGE_USE_PATH_STYLE=true
PUBLIC_BASE_URL=https://your-domain.com
MEDIA_BROWSER_TTL_SECONDS=1800
MEDIA_UPSTREAM_TTL_SECONDS=7200
STORAGE_PUBLIC_BASE_URL=https://storage.example.com/infinite-canvas
```

`STORAGE_ENDPOINT` 供内部服务及 Nginx 读取，`STORAGE_PRESIGN_ENDPOINT` 仅供浏览器签名 PUT；Bucket CORS 允许页面来源的 PUT 及 `Content-Type`。`PUBLIC_BASE_URL` 必须是上游可访问的应用根地址；`STORAGE_PUBLIC_BASE_URL` 仅识别历史对象 URL，不再提供公开读取出口。对象存储统一由环境变量管理。

浏览器从 `/api/files/:id/content?ticket=...` 读取，上游从 `/media/files/:id/content?ticket=...` 读取；Go 只鉴权，Nginx 内部代理文件体。默认浏览器票据 1800 秒、上游票据 7200 秒，可分别配置为 `1..86400`、`1..604800` 秒；也可用 Ansible 变量 `canvas_media_browser_ttl_seconds`、`canvas_media_upstream_ttl_seconds`。媒体为 `private, no-cache`，保留 Range/ETag；不能保留一年公开 `immutable` 缓存。切换必须同步发布前端、API、Nginx 与私有 Bucket 策略；已被第三方下载或缓存的历史字节无法追回。接口及错误码见[私有媒体访问](backend/api-response.md#私有媒体访问)。

当前启动还要求持久的 `USER_CREDENTIAL_ENCRYPTION_KEY`。使用 `openssl rand -base64 32 | tr -d '=\n'` 生成无填充 Base64 并写入 `.env`，后续重启保持同一值；此密钥只供服务端使用，不得返回浏览器或记录到日志，不能把它当作用户 NewAPI Token 配置。

## 五、启动后端

### 测试运行

在项目根目录执行：

```bash
cd /opt/infinite-canvas
go mod download
go run .
```

后端监听：

```text
http://127.0.0.1:8080
```

健康检查：

```bash
curl http://127.0.0.1:8080/api/health/live
curl http://127.0.0.1:8080/api/health/ready
```

live 在进程存活时返回 HTTP 200；ready 同时检查 PostgreSQL、Redis 和对象存储，依赖不可用时返回 HTTP 503。Redis 无法连接会阻止应用启动，仅确认 live 成功不代表可以承接生成和上传请求。

### 编译运行

生产环境建议先编译：

```bash
cd /opt/infinite-canvas
go mod download
go build
mkdir -p bin
cp canvas bin/
./bin/canvas
```

根目录 `go build` 默认生成 `canvas`。运行时建议使用项目根目录作为工作目录，以便正确读取 `.env` 和 `data/`；更新源码后须停止旧进程并启动新程序，旧的 `infinite-canvas` 或 `ailili-canvas` 文件不会自动更新。

## 六、启动前端

### 开发模式

```bash
cd /opt/infinite-canvas/web
bun install --frozen-lockfile
bun run dev
```

访问：

```text
http://服务器IP
```

### 生产静态构建

```bash
cd /opt/infinite-canvas/web
bun install --frozen-lockfile
bun run build
```

静态文件输出到 `/opt/infinite-canvas/web/out`。前端使用相对路径访问 `/api/*`，由同域名下的 Nginx 转发到 Go 后端。

画布编辑页使用以下静态 URL 格式：

```text
/canvas?id=项目ID
```



## 七、最简单的启动方式

打开两个终端。

终端一启动后端：

```bash
cd /opt/infinite-canvas
go run .
```

终端二启动前端：

```bash
cd /opt/infinite-canvas/web
bun install --frozen-lockfile
bun run dev
```

浏览器访问：

```text
http://服务器IP
```

## 八、使用 systemd 持久运行

生产环境建议使用 systemd，避免 SSH 断开后服务停止。

### 后端服务

创建：

```bash
sudo nano /etc/systemd/system/infinite-canvas-api.service
```

写入以下内容，并将 `你的Linux用户名` 替换为实际用户：

```ini
[Unit]
Description=Infinite Canvas Go API
After=network.target

[Service]
Type=simple
User=你的Linux用户名
WorkingDirectory=/opt/infinite-canvas
ExecStart=/opt/infinite-canvas/bin/canvas
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

启用并启动：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now infinite-canvas-api
```

查看状态和日志：

```bash
sudo systemctl status infinite-canvas-api
journalctl -u infinite-canvas-api -f
```

### 静态前端

构建完成后，静态文件位于：

```text
/opt/infinite-canvas/web/out
```

Nginx 直接托管该目录，不需要启动 Next.js 服务。

## 九、使用 Nginx 反向代理

安装 Nginx：

```bash
sudo apt update
sudo apt install -y nginx
```

站点必须使用[完整 Nginx 模板](../deploy/ansible/templates/nginx.conf.j2)，不要沿用只转发 `/api/` 的旧简化配置，否则 `X-Accel-Redirect` 没有对应的内部传输入口。推荐直接使用前述 Ansible 部署入口渲染并安装；共享端口模式使用[同源模板](../deploy/ansible/templates/nginx-existing.conf.j2)。

图片“请求 200 但仍裂图”时，不能只看状态码或 `Content-Type`：应检查响应体确实是图片字节，而不是静态 `404.html`。旧站点缺少 `/_protected_storage/` 内部代理时，可能保留 API 的图片 MIME，却返回 HTML。同步完整模板后，验证真实图片解码、Range `206`、ETag `304`、匿名媒体 `401` 和外部访问内部路径 `404`；不要改为公开 Bucket 或用前端占位图掩盖代理故障。

`/api/` 必须保留客户端的完整 Host（含非默认端口），并由 Nginx 覆盖协议头：

```nginx
proxy_set_header Host $http_host;
proxy_set_header X-Forwarded-Proto $scheme;
```

不要把这里的 `$http_host` 改成会丢失端口的 `$host`：例如页面来源是 `http://10.0.11.6:82`，若后端只收到 `Host: 10.0.11.6`，登录、注册、登出及 Cookie 写操作会因端口不匹配返回 HTTP 403：`不允许跨站修改请求`。应修正代理，不删除 Origin、放宽同源校验或信任客户端伪造的转发头；内部对象存储仍保留模板中的签名 Host，不能套用此修改。

手工维护配置时，完整渲染模板中的以下变量，再保存为 `/etc/nginx/sites-available/infinite-canvas`；保留模板开头的 `map` 和 `log_format`，它们位于 Nginx `http` 上下文：

| 模板变量 | 本说明的示例值 |
| --- | --- |
| `canvas_domain` | `your-domain.com` |
| `canvas_storage_domain` | `storage.example.com` |
| `canvas_root` | `/opt/infinite-canvas` |
| `canvas_minio_bucket` | `infinite-canvas` |
| `canvas_tls_active` | 首次签证书前为 `false`，证书可用后为 `true` |
| `canvas_certificate_dir` | HTTPS 时填写包含两个域名的证书目录 |

手动部署的静态目录为 `/opt/infinite-canvas/web/out`，将模板中的 `root {{ canvas_root }}/current/web` 调整为此目录；Ansible 发布则保留 `current/web`。本说明的 MinIO 端点是 `127.0.0.1:9000`，如更换端点，必须同时修改内部代理目标及允许的签名 Host，不接受客户端任意指定上游地址。

应用域名同时提供 `/api/`、`/media/files/` 和仅内部可用的 `/_protected_storage/`；存储域名只开放桶路径的 PUT/OPTIONS，GET/HEAD 必须拒绝。源站 Bucket 也必须私有，且 `8080/9000/9001` 不可从公网绕过 Nginx。访问日志只记录 `$uri`，不记录含票据的完整查询串。


启用并检查：

```bash
sudo ln -s /etc/nginx/sites-available/infinite-canvas /etc/nginx/sites-enabled/infinite-canvas
sudo nginx -t
sudo systemctl reload nginx
```

访问：

```text
http://your-domain.com
```

请求链路：

```text
用户
  ↓
Nginx :80 / :443
  ↓
静态前端：web/out
  ↓ /api/*
Go API :8080
```

## 十、配置 HTTPS

安装 Certbot：

```bash
sudo apt install -y certbot python3-certbot-nginx
```

申请证书：

```bash
sudo certbot --nginx -d your-domain.com
```

测试自动续期：

```bash
sudo certbot renew --dry-run
```

Nginx 应保留以下请求头：

```nginx
proxy_set_header X-Forwarded-Proto $scheme;
```

这对 HTTPS 下的安全 Cookie 和匿名文件存储会话很重要。

## 十一、更新版本

```bash
cd /opt/infinite-canvas
git pull
go mod download
go build
cp canvas bin/

cd web
bun install --frozen-lockfile
bun run build

sudo systemctl restart infinite-canvas-api
```

检查：

```bash
sudo systemctl status infinite-canvas-api
```

## 十二、常见问题

### 前端打开但接口失败

```bash
curl http://127.0.0.1:8080/api/health
journalctl -u infinite-canvas-api -n 100 --no-pager
```

确认 Go API 正常运行，并检查 Nginx 的 `/api/` 代理配置是否指向正确的后端地址。

### Nginx 返回 502

通常是 Go API 没有运行，或 Nginx 的 `/api/` 代理配置不正确：

```bash
sudo systemctl status infinite-canvas-api
journalctl -u infinite-canvas-api -n 100 --no-pager
```

### 前端构建失败

```bash
cd /opt/infinite-canvas/web
bun install --frozen-lockfile
bun run build
```

同时确认项目根目录的以下文件存在：

```text
VERSION
CHANGELOG.md
```

`web/next.config.ts` 会读取这两个文件。

### 数据库无法创建

```bash
cd /opt/infinite-canvas
mkdir -p data
sudo chown -R 你的Linux用户名:你的Linux用户名 data
```

### AI、图片或视频任务失败

检查：

- 后台 AI 渠道是否配置。
- API Key 是否有效。
- 模型名称是否正确。
- 服务器是否能访问第三方 AI 服务。
- `STORAGE_PRESIGN_ENDPOINT` 是否可由浏览器上传；`PUBLIC_BASE_URL` 是否为上游可访问的应用根地址，且 `/media/files/` 和内部 S3 代理配置完整。
- 参考媒体是否能被火山等上游服务访问。

### 登录或访客 Agent 会话异常

检查：

- 不要混用 IP 地址和域名访问。
- Nginx 是否传递 `X-Forwarded-Proto`。
- HTTPS 配置是否正确。
- 浏览器是否阻止 Cookie。

## 十三、安全和运维建议

- 修改默认管理员密码。
- 使用随机且足够长的 `JWT_SECRET`。
- 仅开放 SSH、HTTP 和 HTTPS 端口。
- Go API 和 Next.js 尽量只监听 `127.0.0.1`，通过 Nginx 对外提供访问。
- 定期备份 `data/` 目录或外部数据库。
- 不要把 `.env` 提交到 Git。
- 画布、Agent 和业务 API 均要求真实账号，前端不再提供访客本地编辑。浏览器缓存按账号隔离，登录账号使用后台私有渠道，不配置或同步用户级 NewAPI Token。生产环境应通过 HTTPS 访问，不能以隐藏前端按钮代替服务端鉴权。
- Docker 静态资源路径仍属于待验证事项，本说明不对 Docker 部署作承诺。
