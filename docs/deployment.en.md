# Deployment and maintenance

[简体中文](deployment.md) · **English** · [Home](../README.en.md) · [Configuration](configuration.en.md) · [Native executable](#native)

<a id="quickstart"></a>
## Docker / Podman Compose setup

These instructions cover the current source tree. For published versions use the matching guide and files listed in [Releases](https://github.com/Luzi0390/Stellaweft/releases). Install Docker Compose or Podman with `podman compose` or `podman-compose`. Setup prefers Docker and saves the choice in `.env`. Adapt Docker and Compose commands below to your engine. In Windows PowerShell replace `sh deploy.sh` with `.\deploy.ps1` and use the same flags.

**Online bundle**　Extract [stellaweft-deploy.zip](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip) and enter the versioned folder. Bundles pin the release tag. Checkouts default to `latest`. To run checked-out code, use [native setup](#native). Server `0.2.0` lacks `/v1/health` and needs its matching Compose file. [Check capabilities](usage.en.md#compatibility) when connecting.

**Full offline bundle**　Choose `stellaweft-offline-linux-amd64.zip` for `linux/amd64` or `stellaweft-offline-linux-arm64.zip` for `linux/arm64`. Before extracting, use `sha256sum` or PowerShell `Get-FileHash -Algorithm SHA256` to compare the ZIP checksum with its entry in the same release’s `SHA256SUMS`. If it matches, extract the archive, enter the versioned folder and run `sh deploy.sh`. The script verifies and imports `image/stellaweft.tar` automatically. Stop if verification fails.

**Prepare the directory** by entering the folder containing `deploy.sh` in a checkout or downloading just these three files into an empty directory.

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml deploy/stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**Choose one option for the first run.** Append flags to the commands below as needed.

- `--runtime docker` or `--runtime podman` selects the engine.
- `--version X.Y.Z` selects a [published numeric tag](https://hub.docker.com/r/luzi0390/stellaweft/tags). The default pull tries Docker Hub first. On failure it tries only the same tag at `ghcr.io/luzi0390/stellaweft`.
- `--image registry.example.com:5000/path:tag` or `--image registry.example.com:5000/path@sha256:<digest>` selects a custom image without fallback. Substitute your repository and tag or 64 hexadecimal digest characters. Omit `--version` for custom images.
- `--offline` uses local images only and never contacts a registry.

### Local access only

```sh
sh deploy.sh
```

The default project is `Stellaweft`. The MCP endpoint `http://127.0.0.1:38193/mcp` is reachable only from the host.

### Share through an existing HTTPS reverse proxy

[Configure a reverse proxy](#https) on the host. Replace the sample URL with the origin your collaborators can reach, without `/mcp`. Use `--project` to choose the owner project name.

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

`--public-url` includes the service address in invitations. You manage DNS, certificates, firewall rules and port forwarding separately.

<details>
<summary>Expose HTTP directly (credentials travel in plaintext)</summary>

This publishes the service on all IPv4 interfaces. Third parties could intercept invitations, tokens and research data. If you accept this risk, replace the example IP and port with the address your collaborators use.

```sh
sh deploy.sh --public-url http://192.0.2.10:38193 --allow-http
```

</details>

**Existing installations**　Rerunning `sh deploy.sh` never pulls or upgrades. It starts the original container only if stopped. After removal, recovery requires a local image matching the ID saved in `.env`. If you cannot verify the match, preserve the deployment and recover the original image or follow [backup and upgrade](#backup). Only one instance should use a database.

`--check` checks prerequisites and `--status` reports instance state. Both are read-only and accept `--json`. Check a default loopback deployment with these commands.

```sh
sh deploy.sh --check
sh deploy.sh --status --json
curl -i http://127.0.0.1:38193/v1/health
```

After the health check passes, follow the prompt to [bind your local agent](usage.en.md#binding) and confirm the `owner` role with `get_workspace_info`. Setup never prints tokens or issues device codes automatically. For a remote agent, request a [device code](usage.en.md#owner-device). The default database is `./data/stellaweft.db`. Use `credentials/owner.token` for project access and reserve `credentials/admin.token` for administration.

<a id="permissions"></a>
## Files and permissions

Quick start keeps runtime files under the deployment directory. Linux credential files are owner-only. Restrict directory access on Windows. Rotating credentials does not update token files. Never publish the whole deployment folder.

| Host | Container | Purpose |
| --- | --- | --- |
| `./stellaweft.docker.yaml` | `/app/stellaweft.yaml` | Read-only configuration |
| `./data/` | `/app/data/` | Database and sidecars |
| `./credentials/` | `/app/credentials/` | Mounted only for setup |
| `./backups/` | `/app/backups/` | Database snapshots |
| `./logs/` | `/app/logs/` | `stellaweft.log` |
| `.env` | — | Compose variables only, no tokens |

**Relocation**　Legacy tokens stay under `data/` without automatic relocation or reissue. [Back up](#backup), save the original image and ID, then run `docker compose down` or stop the native process. Copy the entire folder including hidden files. Restore the image and verify its ID before starting on the new host. No system service or automatic boot entry is installed.

For manual setup, copy the [template](../deploy/stellaweft.docker.example.yaml) to `stellaweft.docker.yaml`. On Linux set the IDs in `.env` using `id -u` and `id -g`. When deploying as root with the default container identity, prepare an empty directory with `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups`. The container needs read access to the config and write access to the data directory.

```dotenv
STELLAWEFT_UID=1000
STELLAWEFT_GID=1000
STELLAWEFT_REPOSITORY=docker.io/luzi0390/stellaweft
STELLAWEFT_TAG=latest
STELLAWEFT_BIND=127.0.0.1
STELLAWEFT_PORT=38193
```

The last two settings change host port publishing. The container still listens on `0.0.0.0:38193`. For direct HTTP on a trusted LAN, bind to the host interface IP and add the client-facing IP or lowercase hostname to `server.allowed_hosts` without a port. Plain HTTP exposes tokens and content.

<a id="web"></a>
## Optional Web reading room

Web is off by default. Official images, including the two offline bundles, ship the static files at `/app/web`. To replace them, add `./web:/app/web:ro` under the service’s `volumes`, with the trusted built files in `./web`. The files handle sign-in, so never point the mount at an untrusted directory.

For a native binary, verify `stellaweft-web.zip` against `SHA256SUMS` from the same release. Copy the `web` folder from `stellaweft-web-vX.Y.Z` into the server working directory. For a source checkout, run `cd web`, `npm ci`, `npm run build` with Node.js 24 and set `web.static_dir` to `./web/dist` when starting the server from the repository root. The server and Web files must have the same major and minor versions.

Merge this top-level block into `stellaweft.docker.yaml` for Compose or `stellaweft.yaml` for native deployments. Edit any existing `web` block in place.

```yaml
web:
  enabled: true
```

Restart the native server or run `docker compose up -d --force-recreate stellaweft`. Open `http://127.0.0.1:38193/` on the default local installation. For collaborators configure [HTTPS](#https) first. Use the service root, without a path prefix. See [login policies](configuration.en.md#web) and [opening the reader](usage.en.md#web).

Check the `web` field in `/v1/health` or `sh deploy.sh --status --json`. Expect `ready` after enabling Web or `disabled` when off. For `assets_unavailable`, check `index.html`, `version.json`, the referenced files under `assets/` and read permissions. For `version_mismatch`, replace the Web bundle. For `invalid_config`, check the login policy and numeric ranges. These Web errors leave MCP available. Malformed YAML or unknown keys can still prevent startup.

<a id="https"></a>
## HTTPS with Nginx

Keep the default loopback binding. Run Nginx on the host and place this server block in its `http` context. Replace the hostname everywhere, including escaped regexes, and set both certificate paths. Set `server.public_url` in `stellaweft.docker.yaml` to the external origin, e.g. `https://research.example.org` without `/mcp`. For Web access also add `research.example.org` to `server.allowed_hosts`, keeping loopback addresses. Match `public_url` to the browser origin. Keep the upstream port accessible only to the trusted proxy. TLS terminates at Nginx.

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

The proxy forwards `/mcp` and endpoints under `/v1/`, including `/v1/notifications/summary` for Hooks and the anonymous `/v1/health` probe.

The proxy rejects unexpected Host and Origin values and accepts clients that omit Origin. Keep the Web location first. It preserves Host and Origin, sets `X-Forwarded-Proto` and turns off buffering for live notifications. Other routes strip the validated Origin before forwarding to the loopback Host. Never log authorization headers, cookies, search terms, request bodies or redemption responses. If the host port changes, update the upstream addresses and loopback Host. Run `nginx -t` before reloading Nginx and `docker compose up -d --force-recreate` after Compose configuration changes.

```sh
curl -i https://research.example.org/mcp
curl -i https://research.example.org/v1/notifications/summary
curl -i https://research.example.org/mcp/extra
curl -i -H "Origin: https://other.example.org" https://research.example.org/mcp
```

Expect `401`, `401`, `404` and `403` in that order.

<a id="backup"></a>
## Backup, upgrade and restore

`--upgrade` is not implemented yet. Before upgrading manually, record the current container’s image ID and keep the original image and a copy of `.env` for rollback.

Use a new filename. Copying just the live database file can miss pending writes.

```sh
docker compose exec -T stellaweft stellaweft backup backup-01.db
```

Check the exit status. Copy the snapshot and local configuration to a separate protected location. Run `PRAGMA integrity_check;` with SQLite on the copied snapshot and expect `ok`. Only then update the source, preserving `.env`, local configuration, `credentials/`, `backups/`, `logs/` and `data/`.

Update deployment scripts, Compose and the example configuration for the target version. Merge local changes manually to preserve custom Compose settings. Clear conflicting shell overrides and set `STELLAWEFT_REPOSITORY` and a published `STELLAWEFT_TAG` in `.env`. The example uses Docker Compose. Offline, import the target image first and skip the pull.

Verify the actual image and mounts. Once healthy, record the local image ID from `inspect` below in `.env` as `STELLAWEFT_IMAGE_ID`. Startup migrates schema versions 1 through 4 to version 5. Roll back with the original snapshot, image and configuration together. Server upgrades leave project clients unchanged. Check them with `stellaweft notifications status`.

```sh
docker compose config
docker compose pull stellaweft
docker compose up -d --pull never --force-recreate stellaweft
docker inspect --format '{{.Image}}' "$(docker compose ps -q stellaweft)"
docker compose ps
curl -i http://127.0.0.1:38193/v1/health
```

### Restore

Run `docker compose down` and preserve the original database and sidecars. Copy the verified snapshot to a new writable `./data/restored.db`. Set `storage.path` to `/app/data/restored.db`. Restrict external access, start with `docker compose up -d` and verify projects, records, members and credentials. Restoring an older snapshot can revive revoked access.

<a id="native"></a>
## Native executable

**From source**　If a matching release is unavailable, run `go run ./cmd/stellaweft start` at the root of a clean checkout with Go 1.26+. On first use, append the [deployment flags](#quickstart) after `start` if needed. Avoid starting a second instance in a directory already used by Compose.

**From a release**　Download `SHA256SUMS` and the matching `stellaweft-server-<os>-<arch>` archive from the same [GitHub Release](https://github.com/Luzi0390/Stellaweft/releases). Choose `linux`, `darwin` (macOS) or `windows` and `amd64` or `arm64`. Windows archives use `.zip` and Linux and macOS archives use `.tar.gz`. Compare the checksum for the exact archive filename using `sha256sum`, `shasum -a 256` on macOS or `Get-FileHash -Algorithm SHA256` in PowerShell. After verifying the checksum, extract the archive and enter its versioned directory. Run `./stellaweft version` (`.\stellaweft.exe version` on Windows).

Run `./stellaweft start` (Windows `.\stellaweft.exe start`) for a foreground server on loopback HTTP port `38193`. For persistent operation run `stellaweft serve` under a process manager in the same directory.

### Manual setup

Skip these manual HTTPS setup steps after quick start.

Use a separate working directory. Skip the build if using a release binary. To build from source, run `go build -o stellaweft ./cmd/stellaweft` or `go build -o stellaweft.exe ./cmd/stellaweft` at the repository root with Go 1.26+. Use these commands once per fresh instance.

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

Store both tokens separately. Native `stellaweft.yaml` defaults to HTTPS on `127.0.0.1:8080`. Provide a trusted certificate matching the address at `certs/server.crt` and a key at `certs/server.key`, or set `server.tls.enabled` to `false` for loopback testing. In another terminal in the same directory, run `./stellaweft serve` or `.\stellaweft.exe serve`. [Connect](usage.en.md#binding) from the original terminal with the correct scheme and port.

<a id="administration"></a>
## Administration

With Compose, prefix each command with `docker compose exec -T stellaweft`. Check IDs first. Rotation revokes existing credentials immediately.

| Command | Effect |
| --- | --- |
| `stellaweft devices` | List device and project IDs and revocation status |
| `stellaweft revoke DEVICE_ID` | Revoke one credential |
| `stellaweft recover PROJECT_ID` | Replace all project credentials with one new token |
| `stellaweft recover admin` | Rotate the admin token |
| `stellaweft backup [FILE]` | Defaults to a timestamped snapshot in `backups/`. Explicit paths must stay inside the deployment directory |

<a id="troubleshooting"></a>
## Troubleshooting

[Error reference](errors.en.md) · [Notification troubleshooting](notifications.en.md#troubleshooting) · [Local configuration](configuration.en.md#client)

Run `stellaweft doctor` or `stellaweft doctor --json` from the trusted project root using the installed client path. Both contact the bound service without following redirects. Checks leave read and Hook state unchanged. Errors return a nonzero exit code. Warnings are advisory. Review Codex trust in `/hooks`.

Anonymous `GET /v1/health` returns HTTP 200 and a status of `ok` when the database is readable, or HTTP 503 and `{"status":"unavailable"}` on failure. By default this release returns `{"status":"ok","web":"disabled"}`. Check the [Web status](#web) separately. Older versions may omit `web`. Host and Origin restrictions still apply. Compose probes the loopback address inside the container every 30 seconds. Adjust the probe for custom internal TLS, ports or host restrictions. A healthy result does not verify the public proxy, credentials or write access.

| Symptom | Check |
| --- | --- |
| Existing or partial installation | Inspect the configuration, database and credentials. Preserve existing state and use a fresh directory or resume the original deployment |
| Already initialized | Run `sh deploy.sh` and `docker compose exec -T stellaweft stellaweft devices`. Create the project only if missing |
| Mount or permission error | Check paths, UID/GID and that the config is a regular file |
| Restart loop | Run `docker compose logs --tail=60 stellaweft` and check `storage.path` |
| 401 | Verify that the client inherited a valid token |
| 403 | Check proxy headers and allowed hosts |
