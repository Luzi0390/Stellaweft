# 部署与维护

**简体中文** · [English](deployment.en.md) · [首页](../README.md) · [配置参考](configuration.md) · [原生部署](#native)

<a id="quickstart"></a>
## Docker / Podman Compose 首次部署

安装 Docker 或 Podman 及 Compose。解压 [stellaweft-deploy.zip](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip)，进入带版本号的目录，运行 `sh deploy.sh`，Windows PowerShell 用 `.\deploy.ps1`。发行包固定对应的 Linux amd64 镜像。新装时两者可用则优先 Docker，也可指定 `--runtime podman` 或 `--runtime docker`。脚本将选择写入 `.env`，后续沿用。使用 Podman 时，下文容器命令换成 `podman compose`。请保护部署目录。

**版本选择**　`sh deploy.sh` 会拉取已发布的镜像，本地源码的版本可能更新。需要运行当前检出的代码时，可用[原生启动](#native)。`0.2.0` 服务没有 `/v1/health`，请配套使用对应版本的 Compose 文件。升级已有实例前先[备份](#backup)，接入时[核实可用能力](usage.md#compatibility)。

**准备部署目录**　已有源码的用户可直接进入 `deploy.sh` 所在目录。也可以在空目录中只下载以下三个文件。

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml deploy/stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**首次部署只选一种方式。** 源码部署默认使用 `latest`。如需固定版本，从 [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) 选择已发布的数字标签，替换 `X.Y.Z` 后执行 `export STELLAWEFT_TAG=X.Y.Z`。脚本将版本写入本地 `.env`。

### 仅本机使用

```sh
sh deploy.sh
```

默认项目名为 `Stellaweft`，本机 MCP 地址为 `http://127.0.0.1:38193/mcp`。其他设备无法通过这个地址连接。

### 通过已有 HTTPS 反向代理共享

在宿主机上[配置反向代理](#https)，把下面的地址换成协作者能访问的服务根地址，末尾不加 `/mcp`。`--project` 可指定你的项目名。

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

`--public-url` 让邀请自动带上服务地址。域名、证书、防火墙和端口转发仍需自行配置。

<details>
<summary>直接开放明文 HTTP（有凭证泄露风险）</summary>

此命令在所有 IPv4 网卡上监听。第三方可能截获邀请码、令牌和研究内容。确认接受风险后，将示例 IP 和端口替换为对方实际使用的地址。

```sh
sh deploy.sh --public-url http://192.0.2.10:38193 --allow-http
```

</details>

初始化参数仅首次有效。重新运行脚本会拉取更新，直接使用本地镜像启动可执行 `docker compose up -d --pull never`。同一数据库只允许一个实例使用。用以下命令检查默认本机部署。

```sh
docker compose ps
curl -i http://127.0.0.1:38193/v1/health
```

默认数据库为 `./data/stellaweft.db`。日常连接使用 `credentials/owner.token`，`credentials/admin.token` 仅用于管理。跨设备接入请按 [Owner 设备指南](usage.md#owner-device) 操作。

<a id="permissions"></a>
## Compose 目录与权限

快速启动将运行文件保存在部署目录内。Linux 使用仅限所有者访问的凭证文件，Windows 请限制目录权限。轮换凭证不会更新已保存的令牌文件。不要分享整个部署目录。

| 宿主机 | 容器 | 用途 |
| --- | --- | --- |
| `./stellaweft.docker.yaml` | `/app/stellaweft.yaml` | 只读配置 |
| `./data/` | `/app/data/` | SQLite 数据库及辅助文件 |
| `./credentials/` | `/app/credentials/` | 只在初始化时挂载，保存 `owner.token` 与 `admin.token` |
| `./backups/` | `/app/backups/` | 数据库快照 |
| `./logs/` | `/app/logs/` | `stellaweft.log` |
| `.env` | — | Compose 变量，勿存令牌 |

**升级与迁移**　旧版令牌仍保留在 `data/`，不会被自动移动或重新签发。旧版 Compose 升级时先备份，执行 `sh deploy.sh` 创建所需的挂载目录。迁移前运行 `docker compose down` 或停止原生进程，连同隐藏文件复制整个目录，再在目标目录按原方式启动。默认不注册系统服务或开机启动。Docker 自身的镜像、缓存及容器日志由 Docker 管理。

手动部署时先复制[配置模板](../deploy/stellaweft.docker.example.yaml)为 `stellaweft.docker.yaml`。Linux 普通用户执行 `id -u` 和 `id -g`，将实际数字填入 `.env`。若以 root 部署并保留默认容器身份，请提前执行 `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups` 创建空目录。确保容器用户可读配置且能写入数据目录。

```dotenv
STELLAWEFT_UID=1000
STELLAWEFT_GID=1000
STELLAWEFT_TAG=latest
STELLAWEFT_BIND=127.0.0.1
STELLAWEFT_PORT=38193
```

后两项控制宿主机端口映射。容器内部仍监听 `0.0.0.0:38193`。若在可信局域网直连 HTTP，将绑定地址改为宿主机网卡 IP，并将访问用的 IP 或小写域名加入 `server.allowed_hosts`，不带端口。明文连接会暴露凭证和研究内容。

<a id="https"></a>
## HTTPS 与 Nginx

保留默认回环映射。在宿主机上运行 Nginx，将以下 `server` 块放入 `http` 上下文。替换所有示例域名（包括正则中的转义域名）和证书路径。在 `stellaweft.docker.yaml` 中设 `server.public_url` 为 `https://research.example.org`，不含 `/mcp`。此字段只给邀请和设备码附上地址，不会启用 TLS。

```nginx
server {
    listen 443 ssl;
    server_name research.example.org;
    ssl_certificate     /etc/nginx/tls/fullchain.pem;
    ssl_certificate_key /etc/nginx/tls/privkey.pem;

    if ($http_host !~* "^research\.example\.org(:443)?$") { return 403; }
    if ($http_origin !~* "^(https://research\.example\.org(:443)?)?$") { return 403; }

    location ~ ^/(mcp$|v1/) {
        proxy_pass http://127.0.0.1:38193;
        proxy_http_version 1.1;
        proxy_set_header Host 127.0.0.1:38193;
        proxy_set_header Origin "";
        proxy_set_header Authorization $http_authorization;
        proxy_set_header Connection "";
        proxy_buffering off;
    }

    location / { return 404; }
}
```

代理转发 `/mcp` 和 `/v1/` 下的接口，包括 Hook 使用的 `/v1/notifications/summary` 和匿名健康检查 `/v1/health`。

入口拒绝未知 Host 和不匹配的 Origin，允许未携带 Origin 的客户端。校验后移除外部 Origin，避免与回环 Host 冲突。保留默认请求头转发，不记录授权头、请求正文或兑换结果。若更改映射端口，同步更新 `proxy_pass` 和上游 Host。执行 `nginx -t` 通过后重载代理，修改 Compose 配置后执行 `docker compose up -d --force-recreate`。

```sh
curl -i https://research.example.org/mcp
curl -i https://research.example.org/v1/notifications/summary
curl -i https://research.example.org/mcp/extra
curl -i -H "Origin: https://other.example.org" https://research.example.org/mcp
```

预期依次返回 `401`、`401`、`404`、`403`。

<a id="backup"></a>
## 备份、升级与恢复

固定版升级时，先按下文备份，再在原部署目录更新脚本、Compose 文件及示例配置，将 `.env` 的 `STELLAWEFT_TAG` 改为目标数字版本。保留原配置、凭证与数据目录。

使用未占用的文件名。不要仅复制运行中的主数据库文件。

```sh
docker compose exec -T stellaweft stellaweft backup backup-01.db
```

确认命令成功，把 `./backups/backup-01.db` 和本地配置复制到受保护的独立位置。在快照副本上用 SQLite 执行 `PRAGMA integrity_check;`，预期结果为 `ok`。确认备份可读后再更新源码，保留 `.env`、本地配置、`credentials/`、`backups/`、`logs/` 和 `data/`。

从源码构建版迁移时，先更新 `deploy.sh`、`docker-compose.yml` 和 `deploy/stellaweft.docker.example.yaml`。使用部署包或上面的三文件下载方式时，模板仍与 `deploy.sh` 同级。保留原有 `.env` 和本地数据。默认使用 `latest`，如需固定版本，将 `.env` 中 `STELLAWEFT_TAG=X.Y.Z` 的 `X.Y.Z` 换成 [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) 上已发布的数字标签。终端中已导出的同名变量优先。

升级前先备份并校验数据库。服务启动时会将 v1、v2 或 v3 数据库自动升级到 v4。回滚时请使用升级前的快照和与其匹配的镜像及配置。升级服务不会替换客户端项目中的辅助程序，可执行 `stellaweft notifications status` 核对。

```sh
sh deploy.sh
docker compose ps
```

### 恢复

执行 `docker compose down`，保留原库及其辅助文件。将已验证的快照复制为新的 `./data/restored.db`，确保容器可写，修改本地配置的 `storage.path` 为 `/app/data/restored.db`。先限制外部访问，再执行 `docker compose up -d`。核对项目、记录、成员和凭证。旧快照可能恢复之后已撤销的权限。

<a id="native"></a>
## 原生部署

**从源码启动**　没有匹配的发行包时，可在干净的源码目录用 Go 1.26+ 执行 `go run ./cmd/stellaweft start`。首次启动可在 `start` 后添加[首次部署](#quickstart)中的参数。已在该目录用 Compose 部署时，请勿并行启动第二个实例。

**使用发行包**　从 [GitHub Releases](https://github.com/Luzi0390/Stellaweft/releases) 下载同一版本的 `SHA256SUMS` 和对应的 `stellaweft-server-<系统>-<架构>` 压缩包。系统为 `linux`、`darwin`（macOS）或 `windows`，架构为 `amd64` 或 `arm64`。Windows 使用 `.zip`，Linux 和 macOS 使用 `.tar.gz`。用 `sha256sum`、macOS 的 `shasum -a 256` 或 PowerShell 的 `Get-FileHash -Algorithm SHA256` 核对压缩包摘要。确认一致后解压，进入带版本号的目录，运行 `./stellaweft version` 核对版本，Windows 用 `.\stellaweft.exe version`。

快速启动用 `./stellaweft start`（Windows 用 `.\stellaweft.exe start`），默认本机 HTTP 端口为 `38193`，前台运行。要改为长期运行，请用进程管理器在同一工作目录运行 `stellaweft serve`。

### 手动初始化

以下是需要自行配置原生 HTTPS 时的备选流程，快速启动后请跳过。

使用独立工作目录。使用发行程序可跳过构建。源码用户在仓库根目录用 Go 1.26+ 执行 `go build -o stellaweft ./cmd/stellaweft`，Windows 用 `go build -o stellaweft.exe ./cmd/stellaweft`。以下命令只用于新实例。

```bash
umask 077
admin=$(./stellaweft init) &&
token=$(./stellaweft project Alpha) &&
export STELLAWEFT_TOKEN="$token"
```

```powershell
& {
    $newAdmin = .\stellaweft.exe init
    if ($LASTEXITCODE) { throw 'Initialization failed' }
    $global:admin = $newAdmin
    $token = .\stellaweft.exe project Alpha
    if ($LASTEXITCODE) { throw 'Project creation failed' }
    $env:STELLAWEFT_TOKEN = $token
}
```

分别保存两个令牌。原生配置 `stellaweft.yaml` 默认在 `127.0.0.1:8080` 启用 HTTPS。准备匹配访问地址的可信证书 `certs/server.crt` 和私钥 `certs/server.key`，或仅在本机试用时将 `server.tls.enabled` 设为 `false`。在另一终端进入同一目录执行 `./stellaweft serve` 或 `.\stellaweft.exe serve`。回到原终端，按[接入指南](usage.md#binding)连接客户端，使用实际协议和端口。

<a id="administration"></a>
## 管理命令

Compose 用户在下列命令前加 `docker compose exec -T stellaweft`。先核对 ID，轮换会立即撤销原凭证。

| 命令 | 作用 |
| --- | --- |
| `stellaweft devices` | 查看设备、项目 ID 和撤销状态 |
| `stellaweft revoke DEVICE_ID` | 撤销一台设备 |
| `stellaweft recover PROJECT_ID` | 撤销该项目全部设备并输出新令牌 |
| `stellaweft recover admin` | 轮换管理令牌 |
| `stellaweft backup [FILE]` | 默认在 `backups/` 生成带时间戳的快照，指定路径须位于部署目录内 |

<a id="troubleshooting"></a>
## 故障排查

[错误码与处理建议](errors.md) · [提醒排查](notifications.md#troubleshooting) · [本地配置](configuration.md#client)

在已绑定的可信项目根目录执行 `stellaweft doctor`，Agent 可用 `stellaweft doctor --json`。使用本地安装时请替换成项目内的可执行文件路径。两种方式都会访问当前绑定的服务，不跟随重定向。诊断不执行 Hook、不确认已读、不推进提醒位置，也不计入最近一次 Hook 检查。输出不含令牌、研究内容和本地路径。出现 `error` 时退出码非零，`warning` 只提示排查，`unknown` 表示无法确认。Codex 信任状态请在 `/hooks` 核对。

服务端允许匿名 `GET /v1/health`，仍校验 Host 和 Origin。服务可读取数据库时返回 HTTP 200 和 `{"status":"ok"}`，数据库检查失败返回 503 和 `{"status":"unavailable"}`。Compose 每 30 秒在容器内检查 `http://127.0.0.1:38193/v1/health`。自定义容器内协议、端口或允许的主机时同步调整探针。健康状态不验证公网代理、用户凭证或写入权限。

| 现象 | 检查 |
| --- | --- |
| 检测到已有配置或部分数据 | 先核对已有配置、数据库和凭证。不要删除或覆盖现有数据。在独立空目录首次部署，或按原配置恢复 |
| 已初始化 | `docker compose up -d --pull never` 后执行 `docker compose exec -T stellaweft stellaweft devices`。仅在确认缺少目标项目时创建 |
| 挂载或权限异常 | 用 `docker compose config` 核对路径、UID/GID 与配置文件类型 |
| 容器反复重启 | `docker compose logs --tail=60 stellaweft`，核对 `storage.path` |
| 401 | 确认客户端继承了有效的令牌变量 |
| 403 | 核对代理的 Host、Origin 和服务端 `allowed_hosts` |
