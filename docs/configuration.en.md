# Configuration reference

[简体中文](configuration.md) · **English** · [Deployment](deployment.en.md) · [Client setup](usage.en.md) · [Notifications](notifications.en.md)

Operators control the service through [server settings](#server) and [Compose variables](#compose). Each device running the project client keeps its own [local configuration](#client). A remote MCP connection alone can save [notification preferences](#preferences).

Use an HTTP or HTTPS origin such as `https://research.example.org`, optionally with a port. Omit credentials, paths, query strings and fragments. Append `/mcp` only when configuring the MCP endpoint. Plaintext HTTP can expose credentials and research.

<a id="server"></a>
## Server YAML

Compose mounts `stellaweft.docker.yaml` from the deployment directory at `/app/stellaweft.yaml`. Native processes read `stellaweft.yaml` from their working directory. This example assumes the default Compose loopback mapping.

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

| Key | Type | Default | Behavior and limits |
| --- | --- | --- | --- |
| `server.host` | `string` | Required | Listener address. Compose uses `0.0.0.0` inside the container. Native defaults to `127.0.0.1`. The host port mapping controls external access. |
| `server.port` | `int` | Required | 1–65535. Quick start uses `38193`. Manual `init` uses `8080`. |
| `server.public_url` | `string` | `""` | External origin used for invitations, device messages and Web links. Match the browser origin exactly behind an HTTPS proxy. Configure TLS, port forwarding and firewall rules separately. |
| `server.allowed_hosts` | `string[]` | Required | Nonempty list of lowercase hostnames or IPs without ports. The template includes `localhost` and `127.0.0.1`. The container probe needs `127.0.0.1`. |
| `server.updates_page_size` | `int` | `10` | 1–100 events per `get_updates` page, independent of Hook preview limits. |
| `server.tls.enabled` | `bool` | `true` | Serve HTTPS directly. Quick start and the Compose template explicitly use `false`. Manual `init` uses `true`. |
| `server.tls.cert` | `string` | Required for TLS | PEM certificate chain. `init` sets the path to `./certs/server.crt`. Supply the file yourself. |
| `server.tls.key` | `string` | Required for TLS | Matching PEM private key. `init` sets the path to `./certs/server.key`. Limit read access to the service account. |
| `storage.path` | `string` | Required | SQLite file, `./data/stellaweft.db` in the template. Existing services need the file and a writable parent directory. |

Unknown fields and invalid required values cause loading to fail. Relative paths use the process working directory, `/app` in the container. [Back up](deployment.en.md#backup) before switching databases. Restart the native process or run `docker compose up -d --force-recreate` after edits. For a custom container port or native TLS in Compose, check the port mapping, probe, certificate mounts and proxy.

<a id="web"></a>
## Web reading room

All keys below belong under `web` in the [server example](#server). To enable the bundled UI, set `web.enabled: true` and [restart the service](deployment.en.md#web). Leave the entire block out to keep it off.

| Key | Type | Default | Effect and limits |
| --- | --- | --- | --- |
| `web.enabled` | `bool` | `false` | Enable pages, Web APIs and live events. |
| `web.static_dir` | `string` | `./web` | Static file directory. Resolves to `/app/web` in containers. |
| `web.auth.http_login` | `string` | `temporary` | Non-loopback HTTP policy, described below. |
| `web.auth.token_login` | `bool` | `true` | Accept project tokens on the sign-in page. |
| `web.auth.cli_login` | `bool` | `true` | Allow the CLI to request a single-use login code. |
| `web.auth.login_code_seconds` | `int` | `60` | Login code lifetime, 1–3600 seconds. |
| `web.session.lifetime_hours` | `int` | `24` | Normal session lifetime, 1–8760 hours. |
| `web.session.remember_enabled` | `bool` | `true` | Allow persistent sign-in. Always off for non-loopback HTTP. |
| `web.session.remember_days` | `int` | `30` | Persistent session lifetime, 1–365 days. |
| `web.pagination.records` | `int` | `30` | Studies per page, 1–200. |
| `web.pagination.replies` | `int` | `20` | Replies per page, 1–200. |
| `web.reading.history_limit` | `int` | `500` | History entries per device credential, 1–100000. |
| `web.reading.article_read_seconds` | `int` | `2` | Visible seconds before marking a study read, 1–3600. |
| `web.reading.reply_read_seconds` | `int` | `1` | Visible seconds before marking a reply read, 1–3600. |
| `web.graph.default_nodes` | `int` | `50` | Initial graph size, 1 through `max_nodes`. |
| `web.graph.max_nodes` | `int` | `300` | Maximum nodes per query, 1–2000. |

For non-loopback HTTP, `disabled` blocks login, `temporary` only accepts CLI login codes and `allow` also permits direct project tokens. The individual switches still apply. For example, `temporary` with `cli_login: false` leaves no login method on non-loopback HTTP. The CLI sends a project token to request a code. Use [HTTPS](deployment.en.md#https) to protect that token, session cookies and research.

<a id="compose"></a>
## Compose variables

Set these in `.env` in the deployment directory. On first use, `sh deploy.sh` creates the file and records the current UID and GID for non-root Linux users. The table lists [Compose defaults](../docker-compose.yml). Exported shell variables take precedence. Keep tokens out of `.env`.

| Key | Type | Default | Behavior and limits |
| --- | --- | --- | --- |
| `STELLAWEFT_UID` | `int` | `1000` | Numeric user ID for the container. |
| `STELLAWEFT_GID` | `int` | `1000` | Numeric group ID for the container. |
| `STELLAWEFT_RUNTIME` | `string` | Auto | The deployment script records `docker` or `podman` on setup. |
| `STELLAWEFT_REPOSITORY` | `string` | `docker.io/luzi0390/stellaweft` | Image repository. For custom tags or digests, use `--image` on first install. |
| `STELLAWEFT_TAG` | `string` | `latest` for source, release number for bundles | For a pinned version use a published `X.Y.Z` without `v`. |
| `STELLAWEFT_IMAGE_ID` | `string` | Recorded by the script | Local image ID used to verify recovery after container removal. A registry digest cannot replace this ID. |
| `STELLAWEFT_BIND` | `string` | `127.0.0.1` | Host bind address. `0.0.0.0` exposes all IPv4 interfaces. |
| `STELLAWEFT_PORT` | `int` | `38193` | Available host port, 1–65535. The container continues to listen on `38193`. |
| `STELLAWEFT_CONFIG` | `string` | `./stellaweft.docker.yaml` | Existing regular configuration file mounted read-only. Setup temporarily uses the template. Keep the default path for later scripted deployments. |

Review changes with `docker compose config` and apply with `docker compose up -d --force-recreate`. Follow [backup and upgrade](deployment.en.md#backup) when changing images.

<a id="client"></a>
## Project client

Use `stellaweft bind` in the trusted project root. This example shows `.stellaweft/config.yaml`. The token lives separately in `.stellaweft/owner.token` or `.stellaweft/guest.token`. Keep the entire `.stellaweft/` directory out of version control.

```yaml
server_url: https://research.example.org
role: guest
notification_enabled: true
notification_limit: 5
notification_failure_threshold: 3
notification_failure_cooldown: 24h
```

| Key | Type | Default | Behavior and limits |
| --- | --- | --- | --- |
| `server_url` | `string` | Required | Verified service origin. Changing it can send your current token to another server. |
| `role` | `string` | Required | The verified role, `owner` or `guest`, selects the local token file. Editing it cannot grant privileges. |
| `notification_enabled` | `bool` | `true` | Allow local checks. Omission preserves existing Hooks. Explicit `false` or an invalid string blocks checks. Enabling this flag does not install or trust a Hook. |
| `notification_limit` | `int` | `5` | Preview 1–50 grouped records per check. Extra targeted questions and mentions wait for later checks. |
| `notification_failure_threshold` | `int` | `3` | Positive integer. Alert after this many consecutive automatic check failures. The first HTTP 401 in each streak alerts immediately. |
| `notification_failure_cooldown` | `duration` | `24h` | Positive Go duration such as `30m` or `24h`. Controls the interval between repeated failure alerts. |

Missing, invalid or out-of-range counts and durations fall back to the defaults. The local client and helpers read the file on their next run. The server does not read it. The fixed five-minute interval between checks is independent of the failure alert cooldown.

`codex-setup` creates `.codex/config.toml` in the current project. With user consent, `codex-setup --notifications` creates `.codex/hooks.json`. Both refuse to overwrite existing files. Reopen the trusted project and have the user review `/hooks`. Upgrading the main client leaves existing helpers in place. Check them with `stellaweft notifications status`.

<a id="preferences"></a>
## Server-side notification preference

The `notifications.mode` value in `get_workspace_info` applies to this credential across its shared spaces. A new credential starts in `unset` with on-demand checks. Use `set_notification_mode` to choose `on_demand`, `hook` or `silent` for subsequent requests. Preferences leave local files unchanged. To stop network checks by an installed Hook, also run `stellaweft notifications disable` locally. See [notification modes](notifications.en.md#modes).

`get_workspace_info` reports `spaces[].notification_filter` per credential and shared space. Use `set_space_notification_filters` to set `all` (default), `direct`, `important` or `mute` in a batch. Credential-wide `silent` takes precedence. See [space filters and example request](notifications.en.md#filters).
