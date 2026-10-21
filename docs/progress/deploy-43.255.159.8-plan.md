---
title: 43.255.159.8 部署计划
description: 将 newui 合并版本升级到现有 Docker 与 Nginx 环境，保留业务数据和 NewAPI
---

# 部署到 43.255.159.8 的计划

## 1. 结论与范围

采用仓库现有的 `deploy/ansible-docker/` 方案，按**已有服务升级**处理，不重新初始化服务器。控制机导出 Next.js 静态前端，目标机构建 Go API 镜像，主机 Nginx 提供 HTTPS、静态页面及受控媒体转发。

固定源码 `440ed88274a56562f4e31c1e46e3e9d7e6cb0dc8` 的前后端已完成备份、隔离恢复演练及联动部署，发布摘要为 `dbd28b967e90933896cf`；实际验收与证据见第 7.3 节。当前工作区随后新增的多设备／业务 CAS 不在本次产物中，不能据此声称已上线。

| 项目 | 本次基线 |
| --- | --- |
| 服务器 | `43.255.159.8`，清单用户 `root`，SSH 端口 `22` |
| 代码分支 | `newui` |
| 应用源码基线 | `440ed88274a56562f4e31c1e46e3e9d7e6cb0dc8`，包含双方合并历史 |
| 画布入口 | `https://canves.dyaicc.com`，保留现有拼写，不另换域名 |
| NewAPI 入口 | `https://api.dyaicc.com`，保留现有上游 `127.0.0.1:3000` 配置 |
| 安装目录／Compose 项目 | `/opt/infinite-canvas-docker`／`infinite-canvas-docker` |
| API／Silo／控制台主机端口 | `127.0.0.1:18080`／`:19000`／`:19001` |
| 数据库／Redis | 独立 Compose 网络，不新增公网映射 |
| 切换策略 | 维护窗口内更新前端、API、Nginx 和桶策略；不承诺零停机 |

不执行版本号提升、打 tag、迁移到非 Docker 方案、重建业务库、轮换现有密钥、修改 NewAPI 容器或真实收费生成。

## 2. 发布前只读盘点（历史基线）

已核对：

- 通过 `source ~/.bashrc` 加载既有 `CANVES_PASSWORD` 后完成 Ansible 只读登录；保留 SSH 主机密钥校验，未在输出中展示密码或密钥。最初仅密钥／未初始化环境的认证失败不再是当前阻塞。
- 目标机实际为 Ubuntu 22.04、x86_64，Docker 29.1.3、Compose 2.40.3；内存总量 64268 MiB，盘点时根盘可用约 853G。
- 发布前目录和 API 镜像为 `40b207b101bf5a791c97`；四个项目服务均 healthy。实际拉回该版本源码归档，SHA256 与线上 manifest 一致，组件差异基于它与新源码比较，不只比较最近一次 Git 提交。
- 最终应用 DSN 已通过 stdin 交给 psql，在只读事务中实查：库 `infinite_canvas`、schema `public`、用户 `infinite_canvas`、PostgreSQL 16.15。盘点时为 3 个账号、5 个项目、5 个 Flow、42 个存储对象、40 条引用；库大小约 16 MB。
- 四个数据卷为 `infinite-canvas-docker_postgres-data`、`_redis-data`、`_silo-data`、`_app-data`；API／Silo／控制台只绑定回环，数据库和 Redis 无主机端口映射。
- 本地原 `.secrets.yml` 权限为 `0600`；管理员环境密码、JWT、渠道加密、应用存储、数据库、Redis 及 Silo root 密钥与线上环境逐项比较均一致，仅保存匹配布尔值，不记录秘密内容。这不等于已用当前管理员账号完成登录验收。
- 两个域名 IPv4 均指向目标 IP，画布公网 readiness 为 `ready`。双域名证书当前有效，`certbot.timer` active；Nginx 现有配置检查通过。
- 发布前 Silo 桶有匿名 `s3:GetObject` 授权，Nginx 将 `/infinite-canvas/` 直接代理到 Silo，没有新版私有媒体／内部转发路径；本次已在维护窗口内联动收紧。
- NewAPI 为另一组容器，使用自己的 PostgreSQL 15 和 Redis 7，当前 healthy；不能把它们与画布的 PostgreSQL 16／Redis 7.4 混为同一实例。

仍需人工／专用环境验收：

- 真实收费供应商、完整浏览器／设备矩阵、IPv6 与外部端口扫描；不将维护内临时账号烟测当作全部功能验收。
- 当前真实管理员密码不等于部署初始化密码；本轮只创建并清理专属管理员验收身份，没有覆盖真实账号密码。

脱敏证据保存在 `.deploy-artifacts/newui-step4-440ed88/runtime-before.json`、`configuration-before.json` 及同目录的旧发布源码归档。只读探测不计为完成部署。

## 3. 执行前准入检查

### 3.1 控制机与代码

- [x] 已通过既有安全环境完成 SSH 认证并保留主机密钥校验。
- [x] 构建实际使用 Python 3.12.13、Ansible Core 2.19.14、Bun 1.4.0、OpenSSL 和 GNU tar；冻结依赖安装通过。
- [x] 从完整 SHA 导出到独立源码目录构建，不切换当前工作区、不覆盖用户未提交文档；产物逐文件与独立源码／静态导出比对一致。
- [x] `CANVES_PASSWORD` 从受控环境提供；未写入 inventory、命令行值、日志或 Git。
- [x] 原 `.secrets.yml` 权限与线上密钥匹配检查通过，已纳入一致备份；已有数据时若该文件缺失，禁止运行会重新生成密钥的 `site.yml`。
- [x] 专属临时管理员登录及普通账号权限验收通过，验收身份按精确 ID 清理；初始化密码登录失败未被用来重置真实账号。

### 3.2 目标机只读盘点

- [x] 已核实目标系统／架构、Docker、Compose 和 Nginx；控制机构建完成。目标机后续 API 镜像构建所需网络仍在执行时确认。
- [x] 已记录实际镜像／digest、当前发布目录和四个卷；未输出容器秘密环境值。
- [x] 已完成一致备份、控制机加密副本、新旧发布与恢复演练，未执行全局 prune；隔离资源仅按显式清单清理。
- [ ] 检查 80／443 对外可达，18080／19000／19001 不可公网直连，PostgreSQL／Redis 未新增对外端口；检查 AAAA 记录和 IPv6 实际可达性，避免只验证 IPv4。
- [x] 已读取并保留 NewAPI 路由／上游和双域名证书状态，本轮不改它的容器。
- [x] 已比较原密钥并核对现有应用 IAM；发现桶仍匿名可读，后续必须与私有媒体路径一起收紧，不能直接声称已符合新权限设计。
- [x] 已使用最终应用 DSN 只读实查数据库／schema／用户；未启动会迁移或重建引用的新版应用。

可在授权终端执行的只读盘点命令：

```bash
ssh root@43.255.159.8
uname -sm
free -m
df -h / /opt
docker compose version
cd /opt/infinite-canvas-docker
docker compose --project-name infinite-canvas-docker --file compose.yml ps
readlink -f current
nginx -t
systemctl status certbot.timer --no-pager
```

### 3.3 需要明确接受的风险

1. **首次启动新 API 会改数据库。** `repository/db.go` 会删除并重建存储引用表及执行 `AutoMigrate`；`main.go` 随后迁移旧画布、重建引用并启动后台任务。不能把首次启动当成只读健康探测，必须先完成一致备份。
2. **现有剧本不是原子发布。** `tasks/artifacts.yml` 会在新 API 就绪前切换 `current`；`site.yml` 也会重写本项目依赖配置并执行 Compose `up`。采用维护窗口隔离公众访问，不在在线写入期间直接运行两条命令后宣称无缝升级。
3. **保留依赖版本和数据。** PostgreSQL／Redis／Silo 按当前线上版本和原凭据核对；若与 defaults 不同，先显式固定当前值，依赖升级另行安排。同一 Compose 项目的依赖可能因配置变化重建，但不得影响其他项目。
4. **构建通过不等于上线通过。** `web/next.config.ts` 设置了 `ignoreBuildErrors: true`；生产静态路由、画布链接恢复及真实服务端保存仍须实际验收，不能用已有组件烟测替代。
5. **缓存旧页面的客户端仍可能运行。** 维护期间旧浏览器请求也要被阻断；恢复服务后提示重新加载。若发现前后端协议不兼容，停止放量，不能用静默兼容兜底掩盖。

### 3.4 组件升级矩阵

| 组件 | 线上实测 | 本次处理 | 保留与注意事项 |
| --- | --- | --- | --- |
| PostgreSQL | 16.15，`postgres:16-alpine` | 不升引擎；后续启动新 API 时做应用 schema 更新 | 保留原库、账号、密码、卷；禁止直接换 PostgreSQL 17／18 镜像读取旧数据目录 |
| Redis | 7.4.11，`redis:7.4-alpine` | 不升引擎，不清库；新版 API 继续使用原 DB 0 | 保留原密码与 AOF 卷；盘点时 keyspace 为空，不代表可随意执行 FLUSHDB |
| Silo／MinIO | `pgsty/silo:RELEASE.2026-08-06T00-00-00Z` | 不换引擎、不搬对象；后续移除桶匿名读取，改由应用授权 | 保留 `infinite-canvas` 桶、对象键、卷、root 和应用账号；不换成其他 MinIO 镜像 |
| Nginx | Ubuntu nginx/1.18.0 | 不为此次功能升级二进制；必须更新画布站点媒体代理与日志配置，再检查／reload | 不仅凭版本字符串判断安全补丁状态；保留 NewAPI、证书和 ACME |
| Go API | `infinite-canvas-api:40b207b101bf5a791c97` | 必须从固定新源码重建并部署 API | Dockerfile 的 Go 1.27.2／Debian runtime 基线未变化；保留 UID 10001、FFmpeg／ffprobe、app-data 和原密钥 |
| 前端 | 旧 `current/web` 静态版本 | 必须与新 API、Nginx 和桶策略同批切换 | 新归档已完成；不运行线上 Next.js／Node 服务，不单独覆盖旧静态站点 |
| Docker／Compose | 29.1.3／2.40.3 | 本次不升级 | 保留项目名、网络和卷身份；现有依赖 tag 不应在发布时隐式拉到另一镜像 |
| TLS／Certbot | 双域名证书有效，续期 timer active | 复用，不重新签发 | 不停整台 Nginx，不改 `api.dyaicc.com` 上游 |
| NewAPI 与其数据库／Redis | 另一组 healthy 容器，PostgreSQL 15／Redis 7 | 不升级、不重启、不迁移 | 保留现有 3000 上游；其公网监听属于既有部署，本轮不改 |

本地 `artifacts/dependency-image-lock.yml` 固定实查的 PostgreSQL／Redis／Silo 镜像 digest。本次保留原依赖定义与镜像，备份时同版本停启；发布只更新 app，未借机升级引擎。

### 3.5 数据、配置与私有媒体切换细节

**数据库只升业务结构，不升 PostgreSQL 引擎：**

- 新增 8 张业务表：`billing_charges`、`public_configs`、`public_model_options`、`model_prices`、`image_price_tiers`、`video_price_tiers`、`showcase_works`、`showcase_files`；已在隔离恢复和生产启动中执行，表数量由 28 增至 36。
- `users` 新增 `frozen_credits`；`credit_logs` 新增 `frozen_change`／`frozen_balance`；`ai_models` 新增 `context_window_tokens`；`video_tasks` 新增 `provider_status`／`billing_id`／`billing_usage_json` 及对应索引。其他主业务模型保留既有数据，不需要重建账号／画布。
- 引用表删除后重建并非这次才出现，旧版本也这样做；但每次启动新版本仍会发生，必须先备份并验证 42 个对象的引用恢复，不能以“AutoMigrate 通常只增表”忽略它。
- 保留对象索引中的旧 `public_url` 列和 `STORAGE_PUBLIC_BASE_URL` 用于识别历史地址；不做批量搬桶／改对象键，不启用未要求的 URL 归一化。

**旧公共配置不会被 AutoMigrate 自动导入：**

- 保留 `settings.private`／`settings.public` 原行；3 个可用模型及注册开关、默认值和提示词已一次性转换到新关系表，私有渠道 JSON 保持不变。
- 已先在独立恢复环境执行导入并重启验证，再于生产 app 停止时事务导入。按确认方案为本次 3 个模型显式配置零费率，覆盖核对过的图片规格／质量、Wan3 分辨率和文本 Token；新自定义规格不做免费兜底，仍须配置对应规则。
- 零费率不免除新版真实用量要求；本轮没有调用收费供应商，也不据配置导入声称生成或结算已通过。非零旧单值不能自动推导新费率。
- 不新增常驻旧格式兼容路径；数据库备份保留旧值，新结构按确认结果设置。回滚时同时考虑已产生的冻结余额／账单，不能只换旧 API 镜像而忽略新计费状态。

**Nginx、前端、API 与桶策略必须联动：**

1. 增加 `/media/files/` 上游票据代理及 `/_protected_storage/` internal 转发，保留 Range／ETag／私有缓存、Host 和原始端口；应用的 `X-Accel-Redirect` 不由 Go 传文件体。
2. `/api/files/…` 继续经 API 校验身份；作品媒体走具体作品授权，不放开通用私有文件接口。媒体访问日志使用不带查询串的 `$uri`，避免把票据写入日志。
3. `/infinite-canvas/` 仅保留签名 PUT／OPTIONS，GET／HEAD 拒绝；Silo 桶移除当前匿名 `GetObject` 授权。不能先在旧 API／前端仍在线时单独收紧，否则旧图片链接会失效。
4. 应用账号当前已有桶内 `GetObject`／`PutObject`／`DeleteObject` 及必要列举／分片权限，足以支持作品 `CopyObject` 的源读／目标写；无需给应用 root 权限，也不必新增桶。
5. 新环境显式增加 `MEDIA_BROWSER_TTL_SECONDS=1800`、`MEDIA_UPSTREAM_TTL_SECONDS=7200`；站点 URL、JWT 与存储签名密钥保留。不能用公开桶／裂图占位图绕过内部代理缺失。

## 4. 固定源码构建与产物

### 4.1 实际构建方式

使用 `git archive 440ed88274a56562f4e31c1e46e3e9d7e6cb0dc8` 导出独立源码，再运行原 `deploy/ansible-docker/build.yml`，将产物目录覆盖到 `.deploy-artifacts/newui-step4-440ed88/artifacts/`。没有切换当前工作区、覆盖用户改动、使用旧 `web/out` 或改写既有发布归档。

`bun install --frozen-lockfile` 和 Next.js 生产静态导出成功，Ansible 构建 13 项全部成功、0 失败。API 源码包与前端包逐文件比对独立源码／本轮 `out`，并校验 manifest SHA256；未混入 `.env`、`.secrets.yml`、依赖目录或业务数据。

### 4.2 可交付产物

位置：`.deploy-artifacts/newui-step4-440ed88/artifacts/`。

| 产物 | 大小／数量 | SHA256 |
| --- | --- | --- |
| `api-source.tar.gz` | 341001 字节，179 个文件 | `53700246451761421c94ca6095978c69dbdf10d45ffffa81d7971d4f3bced9dd` |
| `web.tar.gz` | 4345248 字节，304 个文件 | `f2893caabfc035d43832a906d05ef8bf47565af1e679d5a60d24e73bbd4f2a08` |
| `manifest.json` | 原部署格式，架构 `amd64` | 与两份归档摘要一致 |
| `build-provenance.json` | Git SHA、工具版本、发布摘要与烟测边界 | 不含凭据 |
| `dependency-image-lock.yml` | 原数据库／缓存／Silo digest 与目标身份 | 仅本地准备，未应用 |

发布摘要为 `dbd28b967e90933896cf`；目标机已构建并运行 `infinite-canvas-api:dbd28b967e90933896cf`，`current` 指向同摘要静态发布目录；旧 `40b207b101bf5a791c97` 产物保留供回滚评估。

追溯证据：产物目录内 `build-provenance.json` 保存发布来源与工具版本；父目录 `artifact-verification.json` 保存逐文件校验及旧线上源码归档校验。不能把不含 Git SHA 的原 manifest 单独当作全部追溯记录。

### 4.3 本地产物烟测与边界

- 已用真实生产静态导出启动本机只读预览：桌面／390px 首页可挂载、logo 解码为 1664px 宽、无首页横向溢出；`/showcase` 路由可显示明确的 API 未连接状态；访客 `/canvas?id=static-smoke-only` 保留查询参数并显示登录入口。
- 该预览未连接线上 API、不创建账号或写业务数据；未把它计为真实登录后的编辑器恢复、云端保存、作品发布或生产 Nginx 验收。记录中有跨页面导航取消的预取请求，没有 JavaScript pageerror。
- 此处记录第 4 步本地预览边界，不代替后续生产验收。后续已构建／运行新 Go 容器、在独立数据库与桶演练恢复并部署；未调用收费供应商、执行全量测试或类型检查。

第 5—7 步随后已执行，实际结果见第 7.3 节；不把固定 SHA 之后的工作区变更混入本次发布。

## 5. 维护窗口、一致备份与恢复演练

顺序必须为：**停止新增任务 → 等待在途生成／上传／Agent 任务结束 → 仅画布站点进入维护 → 停止本项目 app → 备份 → 确认可恢复 → 发布**。

- 维护入口同时覆盖画布域名静态页面、API、媒体上传／读取及旧浏览器请求；保留 ACME challenge 和 NewAPI，不使用停整台 Nginx 的方式维护。
- 准备两个受控 Nginx 配置：维护版和新发布正式版。`site.yml` 的 HTTPS 任务会重写正式站点，因此整个执行期间还须用已核验的站点专属流量闸门阻断公众访问；验收来源可通行。闸门应位于不会被剧本覆盖的入口；若现场没有该能力，先制定并验证具体隔离办法，不能边切换边让用户写入，也不能假称现有剧本自带维护开关。
- 停止 app 后备份 PostgreSQL 全库逻辑数据及所需角色／权限；备份本项目 Silo 桶对象与必要的 IAM／策略元数据、app-data、Redis 持久状态、Compose／环境文件、相关 Nginx 配置及证书／续期配置。Silo／Redis 的物理快照必须在停写或对应服务正常停止后取得，不能把在线复制数据目录当作一致备份。
- 只操作实查确认的本项目资源；备份加密并存放于不同故障域，保存清单、大小、SHA256 和恢复说明。命令输出及工单不含明文密钥。
- 在独立数据库／schema 和独立桶恢复一轮关键数据，使用最终 DSN 实查隔离身份后才允许启动会迁移／重建引用的应用。禁止只修改 `pgx.ConnConfig.RuntimeParams` 后假定 `ConnString()` 已序列化更新。
- 恢复演练核对账号、画布节点／连线、素材、媒体字节与模型配置；确认新版本启动后媒体引用没有误清理，并验证旧版本是否能使用新 schema，为回滚选择提供证据。
- 不进行退出自动清桶；演练／烟测清理只能按本轮显式资源清单执行，不能枚举并删除既有业务对象。

**停止条件：** 备份缺失、校验失败、恢复不通、DSN／桶身份不明确、维护隔离不可用、存在未结束的收费任务或原密钥不可恢复，均不得启动新 API。

## 6. 执行部署

本次采用 `.deploy-artifacts/newui-deploy-dbd28b967e90933896cf/` 下的专用执行剧本，复用冻结产物并保留现有依赖：先维护隔离与备份，再隔离恢复／配置导入验证，最后只更新 app 镜像、导入配置、更新媒体代理／桶策略并切换静态目录。未直接运行会重写全部依赖的 `site.yml`。

入口为 `backup.yml`、`restore.yml`、`test-import.yml`、`upgrade.yml`、`smoke.yml`、`cleanup-restore.yml` 和 `release.yml`。这些是本轮受控执行记录，不是可无条件重跑的通用升级入口；其本地凭据、备份密钥和临时账号文件不得提交到 Git。

执行要求：

- 保持 `canvas_root`、`canvas_project_name`、库名、桶名、网络及原卷身份不变；不运行 `down --volumes`、全局 `docker system prune` 或对象批量删除。
- `PUBLIC_BASE_URL` 和预签名入口继续使用 `https://canves.dyaicc.com`；内部 Silo 仍为 `http://silo:9000`，不得改成公开桶或把内部地址直接给浏览器。
- Nginx 同时保留 `/api/`、`/media/files/`、`/_protected_storage/` 内部代理、签名 PUT／OPTIONS 路由；仅更换首页静态文件不足以完成部署。
- 证书有效则复用，不为了上线重复签发；HTTP-01 和 `certbot.timer` 保持。NewAPI 仅允许保留／验证既有代理，不改其业务容器。
- 未通过 readiness 时不恢复公众访问；剧本失败不代表没有发生切换、迁移或依赖重建，须根据日志和实际状态决定继续或回滚。

## 7. 验收与放行

### 7.1 现有自动验收

按 `tasks/verify.yml` 与其引用的 `deploy/ansible/tasks/media-verify.yml` 核对：

- 四个服务健康，本机／公网 readiness 为 `ready`，API 用户为 UID `10001`，FFmpeg／ffprobe 可执行。
- `/`、`/canvas`、`/admin/models` 返回真实静态页面；回环 API／Silo 端口不外露。
- 携真实 Origin 登录、签名上传 PNG、登记并通过会话／票据读取，下载 SHA256 与上传一致；HEAD、Range、条件请求及越界拒绝符合预期。
- 私有 Bucket 的匿名读取／列举／写入和 Nginx 内部路径不能绕过权限；上游票据按设计无 Cookie 可读，不能把此授权通道误当成匿名公开桶。
- 自动验收会创建并删除一个专属媒体对象，应记录其 ID／键；只允许清理该对象及本轮临时文件。

### 7.2 本次新增的人工验收

| 场景 | 放行标准 |
| --- | --- |
| 静态路径与恢复 | 首页、登录页、`/showcase`、画布库、后台可直接打开／刷新；实际 `/canvas?id=项目ID` 不丢参数、不回到错误项目 |
| 真实媒体 | 图片下载字节匹配且浏览器可解码；视频可播放并支持 Range；不能仅凭 200 或 MIME 通过 |
| 默认封面 | 未设置时显示首张可用图片；手动图片／画布缩略图设置保留；设置取消不修改已保存内容 |
| 服务端优先保存 | 新建、改名、封面、节点编辑、素材、模型设置保存失败不提前显示成功；成功后刷新／重新登录仍存在 |
| 统一设置 | 三标签正常，草稿跨标签保留，取消不保存，失败保留草稿，成功才应用并关闭 |
| 作品演示 | 专属临时账号发布、匿名查看、克隆、改名保存及下架可用；源项目修改不影响公开快照／克隆；私有素材仍需授权 |
| 鉴权 | 访客不能进入画布／素材业务；未登录写 API 拒绝；普通账号不能访问管理员接口 |
| 界面 | 明暗及窄屏可用，无阻断操作的溢出／遮挡，关键场景无未处理 JavaScript 异常 |
| 共存服务 | `api.dyaicc.com`、其他 Docker 项目和既有 Nginx 站点与部署前一致 |

使用独立验收账号和本轮资源，不修改真实用户项目；不自动调用收费供应商。目标静态部署必须复核画布链接与刷新恢复，若复现回到列表且影响核心路径，视为阻断，不能仅凭源码已有恢复逻辑放行。

验收通过后：移除画布专属流量闸门、确认正常站点配置，`nginx -t` 成功后平滑 reload；从真实公网再次核对 readiness、登录、已有项目与媒体。记录发布 SHA、产物摘要、实际镜像、备份位置和验收结论，不把密码／媒体票据写入报告。

### 7.3 本轮执行结果

- 已解除维护，公网 readiness 为 `ready`；`/`、`/canvas`、`/showcase`、`/admin/models` 返回实际 HTML，Nginx 配置检查及 NewAPI 公网入口通过。放行后浏览器无绕行头访问画布仍正确显示登录门禁，不挂载访客编辑器。
- 一致备份包含数据库、对象／IAM、Redis、app-data 和部署配置；加密文件在服务器及独立控制机各保留一份，并通过解密和摘要校验。服务器位置为 `/opt/infinite-canvas-docker/backups/newui-dbd28b967e90933896cf/backup.p7m`，控制机位置为 `.deploy-artifacts/newui-deploy-dbd28b967e90933896cf/backup.p7m`；恢复私钥单独以受限权限保留，不提交到 Git。
- 独立网络、数据库、角色、桶及卷的恢复演练通过，先实查最终 DSN／存储身份再启动新 API；42 个对象共 `361606215` 字节已校验恢复后的 SHA256 和引用，未调用外部供应商。未验证旧二进制直接读取新 schema，回滚应优先评估一致备份恢复路径。
- 生产验收用专属普通／管理员临时账号，验证真实 Origin 登录、普通账号管理接口拒绝、上传／私有票据、HEAD／Range／条件请求、无 Cookie 上游票据、配置保存、项目 revision／封面及旧 revision 的 409，以及作品发布、公开媒体、独立克隆和下架。已有 42 个对象经授权逐个读取，20 个已有数据库 SHA256 的对象额外对照原摘要。
- Chromium 在实际生产静态路由完成登录、`/canvas?id=项目ID` 刷新恢复、浏览器改名并从 API 确认落库、私有图片与两个项目封面解码；列表进入编辑器和菜单返回列表均保持同一 `performance.timeOrigin`，不是整页跳转。
- 临时作品、项目、媒体和两个验收身份已清理；放行前核对原有 3 个账号、5 个项目、5 个 Flow、42 个对象、40 条引用及对象索引一致。依赖镜像／卷身份保留；NewAPI 容器 ID、镜像、启动时间和健康状态不变。恢复演练资源按 7 份显式清单清理，无生产桶枚举删除。
- 本轮证据位于 `.deploy-artifacts/newui-deploy-dbd28b967e90933896cf/`：`backup-verification.json`、`restore-verification.json`、`business-smoke.json`、`browser-verification.json`、`preservation-verification.json`、`restore-cleanup-verification.json` 及浏览器截图。该目录含受限备份／私钥，不应整体提交或公开。
- 未执行真实收费生成／结算、全设备与浏览器矩阵、完整故障交互、原生音视频播放和 IPv6／外部端口扫描；这些仍列入[待测试](pending-test.md)。固定 SHA 之后的多设备 CAS 必须另行同批发布前后端，不能混用本轮产物。


### 7.4 配套更新执行结果

- 当前生产已由 `f68e68e00a7470e1b15f` 配套更新到源码 `4095f1d92db2e76af5f25434603b07476566a8f1`／产物 `5673b152ebe70b8364d8`；API 镜像为 `infinite-canvas-api:5673b152ebe70b8364d8`，就绪后才切换静态 current，已解除维护。PostgreSQL 自动维护新增后台预览队列表；原 app.env／密钥不变，Nginx 站点已恢复升级前原文件。
- 更新前四类生成任务均为 0，完成 PostgreSQL／对象及 IAM／Redis／app-data／配置与证书的一致备份。服务器保留 `/opt/infinite-canvas-docker/backups/update-5673b152ebe70b8364d8/backup.p7m`，控制机保留 `.deploy-artifacts/deploy-4095f1d/backup.p7m`；完整 SHA256 和实际解密结果与服务器明文归档一致，私钥以受限权限另存。独立无网络／无端口／无生产挂载的 PostgreSQL 容器实际恢复通过，恢复库身份在写入前确认，3 个账号／7 个项目／6 个 Flow／44 个对象计数一致；只清理本轮恢复容器及匿名卷。
- 专属临时账号验证真实 Origin 登录、访客拒绝与普通用户管理边界，五个读取接口、首次空配置 ETag `0` 且无个人配置自动落库，三种媒体预签名上传、PNG 原字节／Range／匿名拒绝、三张 JPEG 后台就绪及 FFmpeg 解码、JSON 存储引用音轨提取和无音轨失败。五个接口在服务器本机 HTTPS 烟测约 `23～71ms`，不是用户网络时延承诺。
- Chromium 在隔离登录上下文中验证正式首页、真实登录、画布私有图片／视频首帧解码、同项目刷新恢复，以及浏览器改名并从 API 确认落库；改名只推进 metadata revision，内容 revision 不变。真实提取的 PCM WAV 原生播放推进至 `0.197s`，总时长 `1.088s`。无缓存公网页面包含新的批量签票／状态和存储引用提取逻辑，不再包含旧 8 秒 Axios 路径；先前浏览器配置中观察到旧静态缓存，因此已有会话应强制刷新。
- 本轮临时 1 个账号、1 个项目、3 个对象及其版本／引用／队列／配置残留已按显式清单清理，未调用桶枚举删除或通用孤立清理。解除维护前 22 张原业务表指纹、44 个原对象索引及桶内 81 个原物理文件摘要全部一致；恢复业务后的实时计数允许继续变化。依赖容器镜像／卷身份保留，NewAPI 容器 ID、镜像与启动时间不变；Nginx、画布及 NewAPI 公网核对通过。
- 证据保留在 `.deploy-artifacts/deploy-4095f1d/` 的 `offsite-backup-verification.json`、`restore-verification.json`、`smoke-verification.json`、`browser-verification.json`、`cleanup-verification.json`、`preservation-verification.json`、`final-verification.json`、`public-verification.json`。目录含备份／私钥，不可整体公开或提交；未执行收费生成、供应商账单或设备／浏览器全矩阵，不把此次上线等同于全部待测项通过。

### 7.5 当前工作区批次发布及维护收尾

- 当前发布为 `9adc47d03f681a479333`，来自 `7ef1d3d56bdc8be4cf695e68415c4a5b41df9db6` 基线及打包时的未提交工作区；版本仍为 `v0.5.5`，未提交或打 tag。API 镜像与静态 current 使用同一批次，不把基线提交当作完整源码快照。
- 一致加密备份保留在服务器 `/opt/infinite-canvas-docker/backups/update-9adc47d03f681a479333/backup.p7m` 与控制机 `.deploy-artifacts/deploy-9adc47d03f681a479333/backup.p7m`。控制机首次解密摘要不符未被忽略，关闭 OpenSSL CPU 优化后解密流与文件均匹配原归档；独立 PostgreSQL 恢复通过，原 3 个账号／8 个项目／5 个 Flow／45 个对象计数一致。
- 真实专属账号 API／Chromium 验证登录、权限隔离、轻量版本索引、画布改名落库、刷新恢复、同 document 返回列表／重入、空闲 6.5 秒无图片操作查询，以及私有图片／首帧解码、选中视频原生播放与分离 WAV 原生播放。图片和 video 离屏再回屏保持原 DOM；后台模型与系统默认配置页面可用，未修改系统配置或调用收费供应商。
- 用户反馈访问异常后，只读定位公网首页／画布／readiness 均为 `503`，原因为维护开关尚未撤除；四个容器健康、应用回环 readiness 为 `200`。补齐原 Nginx 站点静态缓存，不覆盖 TLS、路由及私有媒体代理；HTML／裸路由／RSC 为 `no-cache`，成功指纹资源为 `immutable`，缺失 chunk 为 `no-store`，均已实测。
- 临时普通／管理员账号、项目、三个媒体对象及版本／引用／队列残留已按清单清理；清理脚本按实际管理员版本记录与存储客户端缺对象回执修正，不枚举桶。放行前 22 张原业务表指纹及 83 个原物理媒体文件摘要一致，原 app.env／密钥、依赖镜像／卷和 NewAPI 容器及启动时间不变。
- 已删除维护开关；无绕行头的公网首页、画布、作品演示、后台及 readiness 均返回 `200`，NewAPI 为 `200`。Chromium 公网画布显示真实登录门禁，不挂载访客编辑器，无页面脚本异常。首次点击未选中视频的播放按钮仍暂停，先选中后可播放；该交互、收费结算、票据到期和跨设备矩阵仍待专门验收。
- 放行后应用健康、维护开关不存在，生成／图片操作／有效待上传任务均为 0；近 15 分钟应用日志无 panic／fatal 或慢日志写入失败，持久慢查询目录可读，窗口内无慢查询记录。该结果仅代表观测窗口，不等同于负载测试。
- 证据位于 `.deploy-artifacts/deploy-9adc47d03f681a479333/` 的备份／恢复、API／浏览器、缓存、清理、数据保护及公网验证 JSON 与截图；目录含备份和受限私钥，不整体提交或公开。未因本次故障重跑升级、重建依赖或回滚数据库。

## 8. 回滚

### 触发条件

核心页面不可用、启动／迁移失败、登录或保存被破坏、媒体解码／权限异常、数据明显缺失、NewAPI 受影响，或维护窗口无法继续完成，立即停止放行并进入回滚。不要用公开桶、前端占位图或忽略异常维持表面可用。

### 回滚顺序

1. 保持画布维护隔离，停止新版本 app／后台写入；保全错误日志、版本信息和新状态快照。
2. **仅在隔离演练证明 schema 兼容时**：恢复旧 Compose／环境与 Nginx 配置，固定旧镜像和旧 `current` 目录，启动旧 app；前端、API、配置一起回退，不能只回退静态链接。
3. **schema 不兼容或存在数据／引用损坏时**：维持停写，使用同一一致备份恢复数据库、必要的对象／Silo IAM 与配套 app-data／Redis 状态，再启动旧版本。数据恢复属破坏性操作，须明确批准与备份范围；不能未经确认覆盖线上卷。
4. 若已恢复公众写入，不直接覆盖到部署前备份；先保存并评估新增数据与任务，明确会丢失的修改，再决定恢复方式。RPO 取决于停写和备份点，不承诺零数据损失。
5. 重新执行旧版本的 readiness、登录、项目／媒体及 NewAPI 核对，通过后才解除维护。

保留新旧镜像、发布目录和完整备份直到用户验收。既有剧本没有一键回滚入口；上面是恢复规程，不是已经实现的自动回滚功能。

## 9. 完成判定与待执行项

- [x] SSH、原密钥备份与维护隔离已验证。
- [x] 批准 SHA 的新产物完成构建、校验与同源发布。
- [x] 一致备份及隔离恢复演练通过；未承诺旧二进制直接兼容新 schema。
- [x] 维护窗口内完成发布及第 7.3 节所列真实 API／浏览器烟测。
- [x] 解除维护后公网复核通过，NewAPI／原有依赖和业务数据保护核对通过。
- [x] 实际部署证据已记录，[TODO](todo.md) 移除已执行部署；未覆盖的人工验收继续保留在[待测试](pending-test.md)。

## 依据

- [Docker 部署入口与边界](../../deploy/ansible-docker/README.md)
- [构建与产物清单](../../deploy/ansible-docker/build.yml)
- [部署任务顺序](../../deploy/ansible-docker/site.yml)
- [静态版本切换](../../deploy/ansible-docker/tasks/artifacts.yml)
- [容器／卷定义](../../deploy/ansible-docker/templates/compose.yml.j2)
- [Nginx 与受控媒体转发](../../deploy/ansible-docker/templates/nginx.conf.j2)
- [数据库启动迁移](../../repository/db.go) 与 [应用启动后台任务](../../main.go)
