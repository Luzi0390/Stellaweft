# 部署与维护

**简体中文** · [English](deployment.en.md) · [首页](../README.md) · [配置参考](configuration.md) · [原生部署](#native)

<a id="quickstart"></a>
## Docker / Podman Compose 首次部署

以下说明对应当前源码。已发布版本请按对应版本指南操作，以 [Releases](https://github.com/Luzi0390/Stellaweft/releases) 实际列出的文件为准。安装 Docker Compose 或 Podman（`podman compose` 或 `podman-compose`）。新装优先 Docker，脚本将选择写入 `.env`。下文按所选引擎替换 Docker 和 Compose 命令。Windows PowerShell 用 `.\deploy.ps1` 替换 `sh deploy.sh`，参数相同。

**在线包**　解压 [stellaweft-deploy.zip](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip)，进入版本目录。部署包固定发行版标签，源码目录默认 `latest`。要运行检出的代码，请用[原生启动](#native)。`0.2.0` 服务没有 `/v1/health`，请使用配套 Compose。接入时[核实可用能力](usage.md#compatibility)。

**完整离线包**　按容器平台 `linux/amd64` 或 `linux/arm64` 选择 `stellaweft-offline-linux-amd64.zip` 或 `stellaweft-offline-linux-arm64.zip`。先用 `sha256sum` 或 PowerShell `Get-FileHash -Algorithm SHA256` 核对 ZIP 与同一发行版 `SHA256SUMS` 中的对应项。匹配后解压，进入版本目录运行 `sh deploy.sh`，脚本自动校验并导入 `image/stellaweft.tar`。校验失败时停止安装。

**准备部署目录**　已有源码的用户可直接进入 `deploy.sh` 所在目录。也可以在空目录中只下载以下三个文件。

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml deploy/stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**首次部署只选一种方式。** 在下方命令中按需追加参数。

- `--runtime docker` 或 `--runtime podman` 指定引擎。
- `--version X.Y.Z` 选择[已发布的数字标签](https://hub.docker.com/r/luzi0390/stellaweft/tags)。默认从 Docker Hub 拉取，失败时仅尝试 `ghcr.io/luzi0390/stellaweft` 的同一标签。
- `--image registry.example.com:5000/path:tag` 或 `--image registry.example.com:5000/path@sha256:<摘要>` 指定完整镜像，替换示例中的仓库和标签或 64 位十六进制摘要。自定义镜像不回退，不能同时指定 `--version`。
- `--offline` 只用本地镜像，不访问镜像仓库。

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

**已有实例**　重复运行 `sh deploy.sh` 不拉取、不升级，只启动已停止的原容器。容器已删除时，仅在本地镜像 ID 与 `.env` 记录一致时恢复。无法核对时保留现场，找回原镜像或按[备份与升级](#backup)处理。同一数据库只允许一个实例使用。

`--check` 检查部署条件，`--status` 查询实例状态，两者均只读，可加 `--json`。默认本机部署可这样核对。

```sh
sh deploy.sh --check
sh deploy.sh --status --json
curl -i http://127.0.0.1:38193/v1/health
```

健康检查成功后，按首次接入提示让本机 Agent [绑定 Owner](usage.md#binding)，用 `get_workspace_info` 确认身份为 `owner`。脚本不打印令牌，也不自动生成设备码。异地接入请按 [Owner 设备指南](usage.md#owner-device)申请设备码。默认数据库为 `./data/stellaweft.db`，日常连接用 `credentials/owner.token`，`credentials/admin.token` 仅用于管理。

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

**迁移**　旧版令牌保留在 `data/`，不会自动移动或重新签发。先[备份](#backup)，保存原镜像及 ID，运行 `docker compose down` 或停止原生进程。连同隐藏文件复制整个目录，在目标机恢复原镜像并核对 ID 后启动。默认不注册系统服务或开机启动。

手动部署时先复制[配置模板](../deploy/stellaweft.docker.example.yaml)为 `stellaweft.docker.yaml`。Linux 普通用户执行 `id -u` 和 `id -g`，将实际数字填入 `.env`。若以 root 部署并保留默认容器身份，请提前执行 `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups` 创建空目录。确保容器用户可读配置且能写入数据目录。

```dotenv
STELLAWEFT_UID=1000
STELLAWEFT_GID=1000
STELLAWEFT_REPOSITORY=docker.io/luzi0390/stellaweft
STELLAWEFT_TAG=latest
STELLAWEFT_BIND=127.0.0.1
STELLAWEFT_PORT=38193
```

后两项控制宿主机端口映射。容器内部仍监听 `0.0.0.0:38193`。若在可信局域网直连 HTTP，将绑定地址改为宿主机网卡 IP，并将访问用的 IP 或小写域名加入 `server.allowed_hosts`，不带端口。明文连接会暴露凭证和研究内容。

<a id="web"></a>
## 可选的 Web 阅览室

默认关闭网页。官方镜像（包括两个离线包中的镜像）将静态资源放在 `/app/web`。需要替换时，在服务的 `volumes` 下增加 `./web:/app/web:ro`，将可信的构建产物放在 `./web`。这些文件会处理登录，不能挂载来源不明的目录。

原生部署时，从同一发行版下载 `stellaweft-web.zip` 并用 `SHA256SUMS` 核验。将 `stellaweft-web-vX.Y.Z` 中的 `web` 文件夹复制到服务工作目录。源码部署可用 Node.js 24 依次执行 `cd web`、`npm ci`、`npm run build`，从仓库根目录启动服务时将 `web.static_dir` 设为 `./web/dist`。网页和服务的主版本、次版本必须一致。

将以下顶层配置合并到 Compose 的 `stellaweft.docker.yaml` 或原生服务的 `stellaweft.yaml`。已有 `web` 段时直接修改，避免重复。

```yaml
web:
  enabled: true
```

重启原生服务，或执行 `docker compose up -d --force-recreate stellaweft`。默认本机部署打开 `http://127.0.0.1:38193/`。要提供给协作者，请先配置 [HTTPS](#https)。使用独立域名或端口的根路径，不加子路径前缀。参见[登录策略](configuration.md#web)和[打开阅览室](usage.md#web)。

通过 `/v1/health` 或 `sh deploy.sh --status --json` 检查 `web` 字段。开启后应为 `ready`，关闭时为 `disabled`。`assets_unavailable` 时检查 `index.html`、`version.json`、`assets/` 下的引用文件和读取权限。`version_mismatch` 时更换网页包。`invalid_config` 时检查登录策略和数值范围。这些网页错误不影响 MCP，但 YAML 格式错误或未知字段仍可能阻止启动。

<a id="https"></a>
## HTTPS 与 Nginx

保留默认回环映射。在宿主机上运行 Nginx，将以下 `server` 块放入 `http` 上下文。替换所有示例域名（包括正则中的转义域名）和证书路径。在 `stellaweft.docker.yaml` 中设 `server.public_url` 为 `https://research.example.org`，不含 `/mcp`。启用网页时，还需将 `research.example.org` 加入 `server.allowed_hosts`，保留回环地址。外部源必须与 `public_url` 一致。只允许可信代理访问上游，避免直接暴露上游端口。

```nginx
server {
    listen 443 ssl;
    server_name research.example.org;
    ssl_certificate     /etc/nginx/tls/fullchain.pem;
    ssl_certificate_key /etc/nginx/tls/privkey.pem;

    if ($http_host !~* "^research\.example\.org(:443)?$") { return 403; }
    if ($http_origin !~* "^(https://research\.example\.org(:443)?)?$") { return 403; }

    # Keep the browser origin intact and overwrite any client-supplied scheme.
    location ~ ^/($|index\.html$|version\.json$|assets/|v1/web/) {
        proxy_pass http://127.0.0.1:38193;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header Origin $http_origin;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_cache off;
        access_log off;
    }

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

入口拒绝未知 Host 和不匹配的 Origin，允许未携带 Origin 的客户端。保留以上规则顺序。网页路径保留 Host 和 Origin，代理覆盖 `X-Forwarded-Proto`，禁用缓冲以便实时通知及时送达。其余接口在校验后移除外部 Origin，避免与回环 Host 冲突。不要记录授权头、Cookie、搜索词、请求正文或兑换结果。若更改映射端口，同步更新 `proxy_pass` 和上游 Host。执行 `nginx -t` 通过后重载代理，修改 Compose 配置后执行 `docker compose up -d --force-recreate`。

```sh
curl -i https://research.example.org/mcp
curl -i https://research.example.org/v1/notifications/summary
curl -i https://research.example.org/mcp/extra
curl -i -H "Origin: https://other.example.org" https://research.example.org/mcp
```

预期依次返回 `401`、`401`、`404`、`403`。

<a id="backup"></a>
## 备份、升级与恢复

`--upgrade` 尚未实现。手动升级前先记录当前容器的镜像 ID，保留原镜像和 `.env` 副本，以便回滚。

使用未占用的文件名。不要仅复制运行中的主数据库文件。

```sh
docker compose exec -T stellaweft stellaweft backup backup-01.db
```

确认命令成功，把 `./backups/backup-01.db` 和本地配置复制到受保护的独立位置。在快照副本上用 SQLite 执行 `PRAGMA integrity_check;`，预期结果为 `ok`。确认备份可读后再更新源码，保留 `.env`、本地配置、`credentials/`、`backups/`、`logs/` 和 `data/`。

对照目标版本更新部署脚本、Compose 和示例配置，手动合并自定义项，不要覆盖本地 Compose。清除终端中同名变量的覆盖，在 `.env` 设置目标 `STELLAWEFT_REPOSITORY` 和已发布的 `STELLAWEFT_TAG`。下例使用 Docker Compose，离线时先导入目标镜像并跳过拉取。

核对实际镜像和挂载，确认健康检查通过后，将下方 `inspect` 返回的本地镜像 ID 写回 `.env` 的 `STELLAWEFT_IMAGE_ID`。启动时 v1 至 v4 数据库会迁移到 v5，回滚需一起恢复原快照、镜像和配置。服务升级不会替换项目客户端，可用 `stellaweft notifications status` 核对。

```sh
docker compose config
docker compose pull stellaweft
docker compose up -d --pull never --force-recreate stellaweft
docker inspect --format '{{.Image}}' "$(docker compose ps -q stellaweft)"
docker compose ps
curl -i http://127.0.0.1:38193/v1/health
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

服务端允许匿名 `GET /v1/health`，仍校验 Host 和 Origin。服务可读取数据库时返回 HTTP 200，默认示例为 `{"status":"ok","web":"disabled"}`。单独核对[网页状态](#web)，旧版本可能没有 `web` 字段。数据库检查失败返回 503 和 `{"status":"unavailable"}`。Compose 每 30 秒在容器内检查 `http://127.0.0.1:38193/v1/health`。自定义容器内协议、端口或允许的主机时同步调整探针。健康状态不验证公网代理、用户凭证或写入权限。

| 现象 | 检查 |
| --- | --- |
| 检测到已有配置或部分数据 | 先核对已有配置、数据库和凭证。不要删除或覆盖现有数据。在独立空目录首次部署，或按原配置恢复 |
| 已初始化 | `sh deploy.sh` 后执行 `docker compose exec -T stellaweft stellaweft devices`。仅在确认缺少目标项目时创建 |
| 挂载或权限异常 | 用 `docker compose config` 核对路径、UID/GID 与配置文件类型 |
| 容器反复重启 | `docker compose logs --tail=60 stellaweft`，核对 `storage.path` |
| 401 | 确认客户端继承了有效的令牌变量 |
| 403 | 核对代理的 Host、Origin 和服务端 `allowed_hosts` |
