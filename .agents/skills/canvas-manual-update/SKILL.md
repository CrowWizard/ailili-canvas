---
name: canvas-manual-update
description: 灵犀画布现有 Docker 部署的 API 与前端手动更新流程。用户询问更新命令、手动升级、更新 API／管理后台或使用 .deploy-artifacts/manual-update 时使用；包含更新包校验、维护与备份前置条件、SSH 环境变量、执行命令及更新后验收。不适用于首次部署或正式发版本。
---

# 画布 API 与前端手动更新

## 适用范围与授权

- 复用仓库根目录下 `.deploy-artifacts/manual-update/`，前后端必须来自同一批更新包。API 是源码包，前端是包含用户端和管理后台的生产静态文件；目标机通过 Docker 构建 API 镜像。
- 用户只要求命令、说明、打包或维护本 skill 时，只完成对应工作，不连接服务器、不执行更新。实际升级必须有用户明确的执行授权，并已落实维护、停写和备份条件；不能把“发一下命令”当成部署授权。
- 当前默认目标为 `43.255.159.8:22`、Linux amd64、`/opt/infinite-canvas-docker`；每次以包内 `inventory.ini` 和 `defaults.yml` 为准，不凭记忆覆盖目标。
- 不自动提升 `VERSION`、提交 Git 或打 tag；首次部署、重新打包和正式发版本按各自现有流程处理，不在本更新命令中混做。

## 1. 执行前核对

先读取包内 `UPDATE.txt`、`update.yml`、`defaults.yml`、`inventory.ini`、`manifest.json` 和 `verification.json`，确认当前包的实际行为、来源、架构和验收边界。至少应有 `api-source.tar.gz`、`web.tar.gz`、`SHA256SUMS` 与上述执行文件；包缺失、来源不明或校验失败时停止，不拼接不同批次的产物，也不绕过校验。

升级开始前必须完成：

1. 启用原有维护隔离、停止业务写入，等待生成、合成、上传等在途任务结束。
2. 一致备份 PostgreSQL、对象存储、应用持久卷、Compose／env／Nginx 配置；保留原 API 镜像和 `current` 指向。只备份数据库不算完整备份。
3. 保留原 `JWT_SECRET` 和 `USER_CREDENTIAL_ENCRYPTION_KEY`，不删除或重新生成；后者当前仍是启动必填项。确认原 `/app/data` 可写。
4. 控制机具备 Python 3.11+、Ansible Core 2.19+；目标机具备 Docker Engine、Compose v2、SSH、Python 3，并能获取 Dockerfile 所需基础镜像、Go 模块和 FFmpeg 系统包。

`canvas_upgrade_ready=true` 是操作者对上述条件的确认，不会自动执行维护或备份。脚本会在 API 启动时触发现有数据库结构维护和媒体引用重建，不能称为“数据库零变更”。缺少已完成维护和备份的证据时，不代替用户确认该参数。

## 2. 手动更新命令

在仓库根目录的交互式 **Bash** 中执行；不要把 SSH 密码写进命令参数、清单、日志或聊天：

```bash
cd .deploy-artifacts/manual-update || exit 1

sha256sum -c SHA256SUMS && (
  read -rsp '服务器 SSH 密码: ' CANVES_PASSWORD || exit 1
  echo
  export CANVES_PASSWORD

  python3 -c 'import os; assert os.environ.get("CANVES_PASSWORD"), "SSH 密码未传入子进程"' &&
  ../ansible-controller/bin/ansible-playbook \
    -i inventory.ini \
    update.yml \
    -e canvas_upgrade_ready=true
)
```

- `CANVES_PASSWORD` 的拼写沿用项目现有约定，不改成其他名字。子进程验证通过后才调用 Ansible；读取失败或空密码不会开始升级。密码只在子 Shell 中导出，新输入不会写入父 Shell 环境。
- 若密码来自登录 Shell 的启动配置，应先使用登录 Shell 并显式 `export`，再在实际执行的子进程中验证存在。未传入变量时，不能把失败解释为用户密码错误。
- 仓库内优先使用现有 `.deploy-artifacts/ansible-controller/bin/ansible-playbook`。若整个更新目录复制到其他控制机，或该环境不存在，使用已安装且版本满足要求的 `ansible-playbook` 替换命令中的对应路径；不要删除尚在使用的 Ansible 环境。

## 3. 实际更新与保留范围

更新脚本校验控制机和目标机的归档摘要，创建独立发布目录，在目标机构建 API 镜像，只更新已有 Compose 的 `app`，等待 `/api/health/ready` 成功后切换 `current` 静态前端并重载 Nginx。

- 不升级或重建 PostgreSQL、Redis、Silo，不替换 `app.env`、密钥或证书，不操作其他项目或 NewAPI。
- 不自动备份、不启用或解除维护、不回滚数据库，也不保证失败后自动恢复旧 API；脚本成功不等于业务验收通过。
- Nginx 仅 reload，不会自动应用随包的 `nginx.conf.j2`。旧缓存规则须人工核对：HTML／裸路由／目录首页／RSC `.txt` 为 `no-cache`，仅成功的 `/_next/static/` 长期 `immutable`，缺失 chunk 为 `no-store`。保留现有域名、TLS、维护和私有媒体 `/_protected_storage/` 内部转发规则，修改后必须先 `nginx -t` 再 reload；不要直接用默认模板覆盖现有站点，也不要为只改缓存盲目运行完整 `https.yml`。
- 不包含旧 NewAPI 凭据转本地密码。只有旧 NewAPI 登录记录、没有本地密码的账号，需在原账号上设置本地密码，不能重新注册替代原账号及其业务数据。

## 4. 更新后验收与失败处理

保持维护隔离，确认以下真实行为后再按原方式解除维护：

- 原账号登录、画布读取／保存、管理后台、默认模型与计费配置。
- 私有图片实际字节可解码；普通／合成视频实际播放、分离音频。不能只以 HTTP 200 或图片 MIME 判断成功。
- 已加载图片／视频移出再回到视口时不因节点卸载重载，焦点恢复使用轻量版本检查；新缓存规则和媒体转发实际生效。
- 检查 API 就绪、应用日志、在途／后台任务与数据库慢查询日志；验收后刷新浏览器，旧缓存可能仍需一次强制刷新。未经用户授权，不为验收触发收费模型调用。

任一步骤失败，保持维护，先定位失败阶段；不要反复提交生成任务、重建依赖、删除卷或盲目重跑升级。数据库变化需要配套恢复方案，不能只切回旧前端。禁止 `docker compose down --volumes`、全局 `docker system prune` 或清理既有对象桶。

交付时分开说明：已准备／校验的包、实际是否执行远程更新、已验证的行为、尚未完成的人工验收。没有执行部署时，不写“已上线”。
