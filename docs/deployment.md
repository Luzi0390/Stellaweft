# 部署与维护 · Deployment and maintenance

[简体中文首页](../README.md) · [English home](../README.en.md) · [接入指南 / Client setup](usage.md)

<a id="permissions"></a>
## Compose 目录与权限 · Files and permissions

新实例在[部署目录](../README.md#owner)运行 `sh deploy.sh`。脚本从 Docker Hub 拉取镜像，生成 `.env`，在 [Compose 文件](../docker-compose.yml) 旁初始化数据库、配置和凭证，随后启动服务。初始化参数仅首次有效。再次执行脚本会拉取更新，仅启动本地镜像用 `docker compose up -d --pull never`。同一数据库只允许一个实例使用。

Run `sh deploy.sh` in the [deployment directory](../README.en.md#owner). It pulls the Docker Hub image, creates `.env`, initializes the database, configuration and credentials beside the Compose file and starts the service. Setup flags apply once. Running the script again pulls updates. Use `docker compose up -d --pull never` to start the local image. Only one instance should use a database.

快速启动将运行文件保存在部署目录内。Linux 使用仅限所有者访问的凭证文件，Windows 请限制目录权限。轮换凭证不会更新已保存的令牌文件。不要分享整个部署目录。

Quick start keeps runtime files under the deployment directory. Linux credential files are owner-only. Restrict directory access on Windows. Rotating credentials does not update token files. Never publish the whole deployment folder.

| 宿主机 / Host | 容器 / Container | 用途 / Purpose |
| --- | --- | --- |
| `./stellaweft.docker.yaml` | `/app/stellaweft.yaml` | 只读配置 / Read-only configuration |
| `./data/` | `/app/data/` | SQLite 数据库及辅助文件 / Database and sidecars |
| `./credentials/` | `/app/credentials/` | 只在初始化时挂载，保存 `owner.token` 与 `admin.token` / Mounted only for setup |
| `./backups/` | `/app/backups/` | 数据库快照 / Database snapshots |
| `./logs/` | `/app/logs/` | `stellaweft.log` |
| `.env` | — | Compose 变量，勿存令牌 / Compose variables only, no tokens |

**升级与迁移**　旧版令牌仍保留在 `data/`，不会被自动移动或重新签发。旧版 Compose 升级时先备份，执行 `sh deploy.sh` 创建所需的挂载目录。迁移前运行 `docker compose down` 或停止原生进程，连同隐藏文件复制整个目录，再在目标目录按原方式启动。默认不注册系统服务或开机启动。Docker 自身的镜像、缓存及容器日志由 Docker 管理。

**Upgrade and relocation**　Legacy tokens remain under `data/`. They are never moved or reissued automatically. Back up an older Compose installation and run `sh deploy.sh` to prepare bind mounts. To relocate, run `docker compose down` or stop the native process. Copy the entire folder including hidden files and start in the new directory. No system service or automatic boot entry is installed. Docker manages its own images, cache and container logs.

手动部署时先复制[配置模板](../stellaweft.docker.example.yaml)为 `stellaweft.docker.yaml`。Linux 普通用户执行 `id -u` 和 `id -g`，将实际数字填入 `.env`。若以 root 部署并保留默认容器身份，请提前执行 `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups` 创建空目录。确保容器用户可读配置且能写入数据目录。

For manual setup, copy the [template](../stellaweft.docker.example.yaml) to `stellaweft.docker.yaml`. On Linux set the IDs in `.env` using `id -u` and `id -g`. When deploying as root with the default container identity, prepare an empty directory with `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups`. The container needs read access to the config and write access to the data directory.

```dotenv
STELLAWEFT_UID=1000
STELLAWEFT_GID=1000
STELLAWEFT_TAG=latest
STELLAWEFT_BIND=127.0.0.1
STELLAWEFT_PORT=38193
```

后两项控制宿主机端口映射。容器内部仍监听 `0.0.0.0:38193`。若在可信局域网直连 HTTP，将绑定地址改为宿主机网卡 IP，并将访问用的 IP 或小写域名加入 `server.allowed_hosts`，不带端口。明文连接会暴露凭证和研究内容。

The last two settings change host port publishing. The container still listens on `0.0.0.0:38193`. For direct HTTP on a trusted LAN, bind to the host interface IP and add the client-facing IP or lowercase hostname to `server.allowed_hosts` without a port. Plain HTTP exposes tokens and content.

<a id="https"></a>
## HTTPS 与 Nginx · HTTPS with Nginx

保留默认回环映射。在宿主机上运行 Nginx，将以下 `server` 块放入 `http` 上下文。替换所有示例域名（包括正则中的转义域名）和证书路径。在 `stellaweft.docker.yaml` 中设 `server.public_url` 为 `https://research.example.org`，不含 `/mcp`。此字段只给邀请和设备码附上地址，不会启用 TLS。

Keep the default loopback binding. Run Nginx on the host and place this server block in its `http` context. Replace the hostname everywhere, including escaped regexes, and set both certificate paths. Set `server.public_url` in `stellaweft.docker.yaml` to the external origin, e.g. `https://research.example.org` without `/mcp`. This supplies a URL for invitations and device codes. TLS terminates at Nginx.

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

代理仅转发 `/mcp` 和 `/v1/` 下的对外接口，包括 Hook 使用的 `/v1/notifications/summary`。内部接口应放在该前缀之外。服务端仍逐个校验请求凭证或一次性代码。

入口拒绝未知 Host 和不匹配的 Origin，允许未携带 Origin 的客户端。校验后移除外部 Origin，避免与回环 Host 冲突。保留默认请求头转发，不记录授权头、请求正文或兑换结果。若更改映射端口，同步更新 `proxy_pass` 和上游 Host。执行 `nginx -t` 通过后重载代理，修改 Compose 配置后执行 `docker compose up -d --force-recreate`。

The proxy forwards only `/mcp` and public endpoints under `/v1/`, including the Hook endpoint `/v1/notifications/summary`. Keep internal routes outside this prefix. The service checks credentials or single-use codes on each request.

The proxy rejects unexpected Host and Origin values and accepts clients that omit Origin. It strips the validated external Origin before forwarding to the loopback Host. Keep request header forwarding enabled. Never log authorization headers, request bodies or redemption responses. If the host port changes, update both upstream addresses. Run `nginx -t` before reloading Nginx and `docker compose up -d --force-recreate` after Compose configuration changes.

```sh
curl -i https://research.example.org/mcp
curl -i https://research.example.org/v1/notifications/summary
curl -i https://research.example.org/mcp/extra
curl -i -H "Origin: https://other.example.org" https://research.example.org/mcp
```

预期依次返回 `401`、`401`、`404`、`403`。 / Expect `401`, `401`, `404` and `403` in that order.

<a id="backup"></a>
## 备份、升级与恢复 · Backup, upgrade and restore

**1. 创建快照 / Take a snapshot**

使用未占用的文件名。不要仅复制运行中的主数据库文件。 / Use a new filename. Copying just the live database file can miss pending writes.

```sh
docker compose exec -T stellaweft stellaweft backup backup-01.db
```

**2. 核验并异地保存 / Verify and store separately**

确认命令成功，把 `./backups/backup-01.db` 和本地配置复制到受保护的独立位置。在快照副本上用 SQLite 执行 `PRAGMA integrity_check;`，预期结果为 `ok`。确认备份可读后再更新源码，保留 `.env`、本地配置、`credentials/`、`backups/`、`logs/` 和 `data/`。

Check the exit status. Copy the snapshot and local configuration to a separate protected location. Run `PRAGMA integrity_check;` with SQLite on the copied snapshot and expect `ok`. Only then update the source, preserving `.env`, local configuration, `credentials/`, `backups/`, `logs/` and `data/`.

**3. 拉取镜像并升级 / Pull and upgrade**

从源码构建版迁移时，先更新 `deploy.sh`、`docker-compose.yml` 和 `stellaweft.docker.example.yaml`。保留原有 `.env` 和本地数据。默认使用 `latest`，如需固定版本，将 `.env` 中 `STELLAWEFT_TAG=X.Y.Z` 的 `X.Y.Z` 换成 [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) 上已发布的数字标签。终端中已导出的同名变量优先。

When migrating from a source build, update `deploy.sh`, `docker-compose.yml` and `stellaweft.docker.example.yaml` first. Keep the existing `.env` and local data. To pin a release instead of following `latest`, replace `X.Y.Z` in `STELLAWEFT_TAG=X.Y.Z` in `.env` with a published numeric tag from [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags). An exported shell variable takes precedence.

```sh
sh deploy.sh
docker compose ps
```

**恢复 / Restore**

执行 `docker compose down`，保留原库及其辅助文件。将已验证的快照复制为新的 `./data/restored.db`，确保容器可写，修改本地配置的 `storage.path` 为 `/app/data/restored.db`。先限制外部访问，再执行 `docker compose up -d`。核对项目、记录、成员和凭证。旧快照可能恢复之后已撤销的权限。

Run `docker compose down` and preserve the original database and sidecars. Copy the verified snapshot to a new writable `./data/restored.db`. Set `storage.path` to `/app/data/restored.db`. Restrict external access, start with `docker compose up -d` and verify projects, records, members and credentials. Restoring an older snapshot can revive revoked access.

<a id="native"></a>
## 原生部署 · Native executable

从 [GitHub Releases](https://github.com/Luzi0390/Stellaweft/releases) 下载同一版本的 `SHA256SUMS` 和对应的 `stellaweft-<系统>-<架构>`。系统为 `linux`、`darwin`（macOS）或 `windows`，架构为 `amd64` 或 `arm64`。Windows 文件带 `.exe` 后缀。用 `sha256sum`、macOS 的 `shasum -a 256` 或 PowerShell 的 `Get-FileHash -Algorithm SHA256` 核对对应文件名的摘要。确认一致后改名为 `stellaweft` 或 `stellaweft.exe`，Linux 和 macOS 另需运行 `chmod +x stellaweft`。用 `./stellaweft version` 核对版本。

Download `SHA256SUMS` and the matching `stellaweft-<os>-<arch>` binary from the same [GitHub Release](https://github.com/Luzi0390/Stellaweft/releases). Choose `linux`, `darwin` (macOS) or `windows` and `amd64` or `arm64`. Windows binaries end in `.exe`. Compare the entry for the exact filename using `sha256sum`, `shasum -a 256` on macOS or `Get-FileHash -Algorithm SHA256` in PowerShell. Only after a match, rename it to `stellaweft` or `stellaweft.exe`. Run `chmod +x stellaweft` on Linux and macOS. Check with `./stellaweft version`.

快速启动用 `./stellaweft start`（Windows 用 `.\stellaweft.exe start`），默认本机 HTTP 端口为 `38193`，前台运行。要改为长期运行，请用进程管理器在同一工作目录运行 `stellaweft serve`。

Run `./stellaweft start` (Windows `.\stellaweft.exe start`) for a foreground server on loopback HTTP port `38193`. For persistent operation run `stellaweft serve` under a process manager in the same directory.

### 手动初始化 · Manual setup

以下是需要自行配置原生 HTTPS 时的备选流程，快速启动后请跳过。 / Skip these manual HTTPS setup steps after quick start.

使用独立工作目录。使用发行程序可跳过构建。源码用户在仓库根目录用 Go 1.26+ 执行 `go build -o stellaweft .`，Windows 用 `go build -o stellaweft.exe .`。以下命令只用于新实例。

Use a separate working directory. Skip the build if using a release binary. To build from source, run `go build -o stellaweft .` or `go build -o stellaweft.exe .` at the repository root with Go 1.26+. Use these commands once per fresh instance.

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

分别保存两个令牌。原生配置 `stellaweft.yaml` 默认在 `127.0.0.1:8080` 启用 HTTPS。准备匹配访问地址的可信证书 `certs/server.crt` 和私钥 `certs/server.key`，或仅在本机试用时将 `server.tls.enabled` 设为 `false`。在另一终端进入同一目录执行 `./stellaweft serve` 或 `.\stellaweft.exe serve`。回到原终端，按首页连接客户端，使用实际协议和端口。

Store both tokens separately. Native `stellaweft.yaml` defaults to HTTPS on `127.0.0.1:8080`. Provide a trusted certificate matching the address at `certs/server.crt` and a key at `certs/server.key`, or set `server.tls.enabled` to `false` for loopback testing. In another terminal in the same directory, run `./stellaweft serve` or `.\stellaweft.exe serve`. Connect from the original terminal with the correct scheme and port.

## 管理命令 · Administration

Compose 用户在下列命令前加 `docker compose exec -T stellaweft`。先核对 ID，轮换会立即撤销原凭证。 / With Compose, prefix each command with `docker compose exec -T stellaweft`. Check IDs first. Rotation revokes existing credentials immediately.

| 命令 / Command | 作用 / Effect |
| --- | --- |
| `stellaweft devices` | 查看设备、项目 ID 和撤销状态 / List device and project IDs and revocation status |
| `stellaweft revoke DEVICE_ID` | 撤销一台设备 / Revoke one credential |
| `stellaweft recover PROJECT_ID` | 撤销该项目全部设备并输出新令牌 / Replace all project credentials with one new token |
| `stellaweft recover admin` | 轮换管理令牌 / Rotate the admin token |
| `stellaweft backup [FILE]` | 默认在 `backups/` 生成带时间戳的快照，指定路径须位于部署目录内 / Defaults to a timestamped snapshot in `backups/`. Explicit paths must stay inside the deployment directory |

<a id="troubleshooting"></a>
## 故障排查 · Troubleshooting

[错误码与处理建议 · Error reference](errors.md) · [Wiki 排查页 · Troubleshooting](../wiki/Troubleshooting.md)

### 只读诊断 · Read-only checks

在已绑定的可信项目根目录执行 `stellaweft doctor`，Agent 可用 `stellaweft doctor --json`。使用本地安装时请替换成项目内的可执行文件路径。两种方式都会访问当前绑定的服务，不跟随重定向。诊断不执行 Hook、不确认已读、不推进提醒位置，也不计入最近一次 Hook 检查。输出不含令牌、研究内容和本地路径。出现 `error` 时退出码非零，`warning` 只提示排查，`unknown` 表示无法确认。Codex 信任状态请在 `/hooks` 核对。

Run `stellaweft doctor` or `stellaweft doctor --json` from the trusted project root using the installed client path. Both contact the bound service without following redirects. Checks leave read and Hook state unchanged. Errors return a nonzero exit code. Warnings are advisory. Review Codex trust in `/hooks`.

服务端允许匿名 `GET /v1/health`，仍校验 Host 和 Origin。服务可读取数据库时返回 HTTP 200 和 `{"status":"ok"}`，数据库检查失败返回 503 和 `{"status":"unavailable"}`。Compose 每 30 秒在容器内检查 `http://127.0.0.1:38193/v1/health`。自定义容器内协议、端口或允许的主机时同步调整探针。健康状态不验证公网代理、用户凭证或写入权限。

The anonymous health endpoint checks database reads. Host and Origin restrictions still apply. Compose probes the loopback address inside the container every 30 seconds. Adjust the probe for custom internal TLS, ports or host restrictions. A healthy result does not verify the public proxy, credentials or write access.

### Hook 失败提醒 · Hook failure alerts

在当前项目的 `.stellaweft/config.yaml` 中可调整以下默认值。已有配置缺少这些字段时自动使用默认值。

```yaml
notification_failure_threshold: 3
notification_failure_cooldown: 24h
```

阈值为正整数，冷却时间为正时长，例如 `30m` 或 `24h`。无效值回退到默认值。自动检查连续失败达到阈值后提醒一次，同一段故障中首次 HTTP 401 立即提醒。有效响应或服务端静默响应（204）会清零失败计数。关闭本地提醒后不会发起检查。检查仍由用户提交提示触发，不会启动后台轮询。旧版辅助程序需要更新才支持这些设置。

Only automatic Hook requests count. The first HTTP 401 in a failure streak alerts immediately. Other failures alert after three consecutive checks by default. The repeat interval defaults to 24 hours. A valid response or HTTP 204 clears the streak. Use a positive integer and a positive duration. Missing or invalid settings use defaults. Older helpers require an update.

| 现象 / Symptom | 检查 / Check |
| --- | --- |
| 检测到已有配置或部分数据 / Existing or partial installation | 先核对已有配置、数据库和凭证。不要删除或覆盖现有数据。在独立空目录首次部署，或按原配置恢复 / Inspect the configuration, database and credentials. Preserve existing state and use a fresh directory or resume the original deployment |
| 已初始化 / Already initialized | `docker compose up -d --pull never` 后执行 `docker compose exec -T stellaweft stellaweft devices`。仅在确认缺少目标项目时创建 / Start and list devices first. Create the project only if missing |
| 挂载或权限异常 / Mount or permission error | 用 `docker compose config` 核对路径、UID/GID 与配置文件类型 / Check paths, UID/GID and that the config is a regular file |
| 容器反复重启 / Restart loop | `docker compose logs --tail=60 stellaweft`，核对 `storage.path` / Inspect logs and database path |
| 401 | 确认客户端继承了有效的令牌变量 / Verify that the client inherited a valid token |
| 403 | 核对代理的 Host、Origin 和服务端 `allowed_hosts` / Check proxy headers and allowed hosts |
