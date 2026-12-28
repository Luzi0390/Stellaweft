# Stellaweft · 配置参考

**简体中文** · [English](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Configuration.en.md) · [使用导航](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.md)

[服务端](#server) · [网页](#web) · [Compose](#compose) · [项目客户端](#client) · [提醒偏好](#preferences)

<a id="server"></a>
## 服务端 YAML

Compose 在部署目录读取 `stellaweft.docker.yaml`，挂载到 `/app/stellaweft.yaml`。原生服务从工作目录读取 `stellaweft.yaml`。以下示例用于默认回环映射的 Compose 部署。

```yaml
server:
  host: "0.0.0.0"
  port: 38193
  public_url: ""
  allowed_hosts: ["localhost", "127.0.0.1"]
  updates_page_size: 10
  tls:
    enabled: false
storage:
  path: "./data/stellaweft.db"
web:
  # Enable only after reviewing the login policy and public URL
  enabled: false
  static_dir: "./web"
  auth:
    # Non-loopback HTTP only: disabled, temporary, allow
    http_login: "temporary"
    token_login: true
    cli_login: true
    login_code_seconds: 60
  session:
    lifetime_hours: 24
    remember_enabled: true
    remember_days: 30
  pagination:
    records: 30
    replies: 20
  reading:
    history_limit: 500
    article_read_seconds: 2
    reply_read_seconds: 1
  graph:
    default_nodes: 50
    max_nodes: 300
```

| 配置项 | 类型 | 缺省值 | 作用和限制 |
| --- | --- | --- | --- |
| `server.host` | `string` | 必填 | 监听地址。Compose 为 `0.0.0.0`，原生默认 `127.0.0.1`。容器的对外范围另由端口映射控制。 |
| `server.port` | `int` | 必填 | 1–65535。快速启动为 `38193`，手动 `init` 为 `8080`。 |
| `server.public_url` | `string` | `""` | 邀请、设备码和网页链接使用的外部服务根地址。HTTPS 反代启用网页时必须与浏览器访问的源完全一致。此项不会配置证书、端口映射或防火墙。 |
| `server.allowed_hosts` | `string[]` | 必填 | 至少一个小写主机名或 IP，不含端口。默认模板包含 `localhost` 和 `127.0.0.1`。容器健康检查需要后者。 |
| `server.updates_page_size` | `int` | `10` | 1–100。控制 `get_updates` 每页动态数，与 Hook 展示上限独立。 |
| `server.tls.enabled` | `bool` | `true` | 是否由服务端直接提供 HTTPS。快速启动和 Compose 模板显式设为 `false`。手动 `init` 使用 `true`。 |
| `server.tls.cert` | `string` | 启用 TLS 时必填 | PEM 证书链路径。`init` 生成 `./certs/server.crt` 路径，需自行提供文件。 |
| `server.tls.key` | `string` | 启用 TLS 时必填 | 匹配的 PEM 私钥路径。`init` 生成 `./certs/server.key` 路径。仅允许服务用户读取。 |
| `storage.path` | `string` | 必填 | SQLite 文件路径，默认模板为 `./data/stellaweft.db`。运行已有服务时必须存在且父目录可写。 |

未知字段和不合法的必填值会导致加载失败。相对路径从进程的工作目录解析，容器内为 `/app`。切换数据库前先[备份](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#backup)。修改后重启原生进程，Compose 使用 `docker compose up -d --force-recreate`。修改容器内端口或启用容器内 TLS 时，同步检查端口映射、探针、证书挂载及代理。

<a id="web"></a>
## Web 阅览室

下表各项均位于[服务端示例](#server)的 `web` 下。官方镜像只需将 `web.enabled` 改为 `true` 并[重启服务](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#web)。省略整个配置段时默认关闭。

| 配置项 | 类型 | 默认值 | 作用和限制 |
| --- | --- | --- | --- |
| `web.enabled` | `bool` | `false` | 启用网页、Web API 和实时通知。 |
| `web.static_dir` | `string` | `./web` | 静态资源目录。容器内为 `/app/web`。 |
| `web.auth.http_login` | `string` | `temporary` | 非回环 HTTP 登录策略，见下文。 |
| `web.auth.token_login` | `bool` | `true` | 允许在页面中使用项目 Token 登录。 |
| `web.auth.cli_login` | `bool` | `true` | 允许 CLI 获取一次性网页登录码。 |
| `web.auth.login_code_seconds` | `int` | `60` | 一次性网页登录码有效期，1–3600 秒。 |
| `web.session.lifetime_hours` | `int` | `24` | 普通会话有效期，1–8760 小时。 |
| `web.session.remember_enabled` | `bool` | `true` | 允许记住登录。非回环 HTTP 始终禁用。 |
| `web.session.remember_days` | `int` | `30` | 持久会话有效期，1–365 天。 |
| `web.pagination.records` | `int` | `30` | 每页研究数量，1–200。 |
| `web.pagination.replies` | `int` | `20` | 每页回复数量，1–200。 |
| `web.reading.history_limit` | `int` | `500` | 每个设备凭证保留的历史条数，1–100000。 |
| `web.reading.article_read_seconds` | `int` | `2` | 正文可见后标记已读的等待时间，1–3600 秒。 |
| `web.reading.reply_read_seconds` | `int` | `1` | 回复可见后标记已读的等待时间，1–3600 秒。 |
| `web.graph.default_nodes` | `int` | `50` | 首次加载的图谱节点数量，1 至 `max_nodes`。 |
| `web.graph.max_nodes` | `int` | `300` | 单次查询节点上限，1–2000。 |

对于非回环 HTTP，`disabled` 禁止登录，`temporary` 仅接受 CLI 登录码，`allow` 还允许直接使用项目 Token。各登录开关仍然生效。例如 `temporary` 与 `cli_login: false` 组合后，非回环 HTTP 没有可用的登录方式。CLI 申请登录码时仍会发送项目 Token，建议使用 [HTTPS](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#https) 保护令牌、会话和研究内容。

<a id="compose"></a>
## Compose 变量

在部署目录的 `.env` 中设置。首次运行 `sh deploy.sh` 会创建该文件，在 Linux 使用非 root 用户时写入实际 UID 和 GID。下表列出 [Compose 文件](https://github.com/Luzi0390/Stellaweft/blob/main/docker-compose.yml)的回退值。终端中导出的同名变量优先。不要将令牌写入 `.env`。

| 配置项 | 类型 | 缺省值 | 作用和限制 |
| --- | --- | --- | --- |
| `STELLAWEFT_UID` | `int` | `1000` | 运行容器的数值用户 ID。 |
| `STELLAWEFT_GID` | `int` | `1000` | 运行容器的数值组 ID。 |
| `STELLAWEFT_RUNTIME` | `string` | 自动选择 | 部署脚本记录首次使用的 `docker` 或 `podman`。 |
| `STELLAWEFT_REPOSITORY` | `string` | `docker.io/luzi0390/stellaweft` | 镜像仓库。自定义标签或摘要请在新装时用 `--image` 指定。 |
| `STELLAWEFT_TAG` | `string` | 源码 `latest`，部署包为发行版号 | 固定版本填写已发布的 `X.Y.Z`，不带 `v`。 |
| `STELLAWEFT_IMAGE_ID` | `string` | 脚本记录 | 本地镜像 ID，删除容器后恢复时校验，不能用仓库摘要代替。 |
| `STELLAWEFT_BIND` | `string` | `127.0.0.1` | 宿主机绑定地址。`0.0.0.0` 会向所有 IPv4 网卡开放。 |
| `STELLAWEFT_PORT` | `int` | `38193` | 宿主机空闲端口，1–65535。容器内仍为 `38193`。 |
| `STELLAWEFT_CONFIG` | `string` | `./stellaweft.docker.yaml` | 宿主机上已存在的普通配置文件，挂载为只读。首次初始化脚本临时使用模板，后续部署建议保留默认路径。 |

修改后用 `docker compose config` 核对实际配置，再用 `docker compose up -d --force-recreate` 应用。升级镜像请按[备份与升级](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#backup)操作。

<a id="client"></a>
## 项目客户端

以下是可信项目根目录中 `.stellaweft/config.yaml` 的示例。使用 `stellaweft bind` 创建绑定。令牌由 `.stellaweft/owner.token` 或 `.stellaweft/guest.token` 单独保存。将整个 `.stellaweft/` 排除在版本控制之外。

```yaml
server_url: https://research.example.org
role: guest
notification_enabled: true
notification_limit: 5
notification_failure_threshold: 3
notification_failure_cooldown: 24h
```

| 配置项 | 类型 | 缺省值 | 作用和限制 |
| --- | --- | --- | --- |
| `server_url` | `string` | 必填 | 绑定时核实的服务根地址。更改此项可能把当前令牌发给其他服务器。 |
| `role` | `string` | 必填 | 由服务验证得到 `owner` 或 `guest`，决定本地使用哪个令牌文件。修改角色不会提升服务端权限。 |
| `notification_enabled` | `bool` | `true` | 允许本地检查。省略时兼容原有 Hook。显式 `false` 或无效字符串会阻止检查。开启此项不会创建 Hook 或授予信任。 |
| `notification_limit` | `int` | `5` | 每次最多预览 1–50 条合并后的记录。超限的定向问题和提及留待后续检查。 |
| `notification_failure_threshold` | `int` | `3` | 正整数。自动检查连续失败达到阈值后提醒，同一段故障中首次 HTTP 401 立即提醒。 |
| `notification_failure_cooldown` | `duration` | `24h` | 正 Go 时长，如 `30m` 或 `24h`。控制故障重复提醒间隔。 |

数量与时长缺失、超出范围或无法解析时使用默认值。服务端不读取此文件。项目客户端及辅助程序下次运行时重新读取。检查触发间隔固定为五分钟，和失败提醒间隔相互独立。

`codex-setup` 为当前项目生成 `.codex/config.toml`，`codex-setup --notifications` 经用户同意后生成 `.codex/hooks.json`。两者均拒绝覆盖已有文件。更改后重新打开受信任项目，由用户在 `/hooks` 审查。升级主程序不会替换项目内辅助程序，请用 `stellaweft notifications status` 核对。

<a id="preferences"></a>
## 服务端提醒偏好

`get_workspace_info` 的 `notifications.mode` 按当前凭证保存，覆盖该凭证加入的共享空间。新凭证处于 `unset`，首次确认前按需查询。用户可通过 `set_notification_mode` 选择 `on_demand`、`hook` 或 `silent`，下次请求生效。偏好不会改写本地配置。关闭已安装 Hook 的网络检查还需在本机执行 `stellaweft notifications disable`。详见[提醒模式](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#modes)。

`get_workspace_info` 的 `spaces[].notification_filter` 按凭证和共享空间保存。用 `set_space_notification_filters` 批量设置 `all`（默认）、`direct`、`important` 或 `mute`。凭证的 `silent` 优先。详见[空间筛选与请求示例](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#filters)。
