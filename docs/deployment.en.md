# Deployment and maintenance

[简体中文](deployment.md) · **English** · [Home](../README.en.md) · [Configuration](configuration.en.md) · [Native executable](#native)

<a id="quickstart"></a>
## Docker / Podman Compose setup

Install Docker or Podman with Compose. Extract [stellaweft-deploy.zip](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip) and enter the versioned folder. The bundle selects its own Linux amd64 image. Run `sh deploy.sh` or `.\deploy.ps1` in Windows PowerShell. A new installation prefers Docker when both engines are ready. Use `--runtime podman` or `--runtime docker` to select one. The script remembers the choice in `.env`. For Podman use `podman compose` in the examples below. Keep the project directory private.

**Choosing a version**　`sh deploy.sh` pulls a published image. Your checkout may be newer. To run the checked-out code, use the [native setup](#native). The `0.2.0` server lacks `/v1/health`, so use its matching Compose file. [Back up](#backup) before upgrading and [check capabilities](usage.en.md#compatibility) when connecting.

**Prepare the directory** by entering the folder containing `deploy.sh` in a checkout or downloading just these three files into an empty directory.

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml deploy/stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**Choose one option for the first run.** Source checkouts default to `latest`. To pin a release, replace `X.Y.Z` with a published numeric tag from [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) and run `export STELLAWEFT_TAG=X.Y.Z` before setup. The script saves the tag in the local `.env` file.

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

Setup flags apply only once. Running the script again pulls updates. Use `docker compose up -d --pull never` to start the local image. Only one instance should use a database. Check the default loopback deployment with these commands.

```sh
docker compose ps
curl -i http://127.0.0.1:38193/v1/health
```

The default database is `./data/stellaweft.db`. Use `credentials/owner.token` for project access. Reserve `credentials/admin.token` for administration. Follow [owner device setup](usage.en.md#owner-device) to connect remotely.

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

**Upgrade and relocation**　Legacy tokens remain under `data/`. They are never moved or reissued automatically. Back up an older Compose installation and run `sh deploy.sh` to prepare bind mounts. To relocate, run `docker compose down` or stop the native process. Copy the entire folder including hidden files and start in the new directory. No system service or automatic boot entry is installed. Docker manages its own images, cache and container logs.

For manual setup, copy the [template](../deploy/stellaweft.docker.example.yaml) to `stellaweft.docker.yaml`. On Linux set the IDs in `.env` using `id -u` and `id -g`. When deploying as root with the default container identity, prepare an empty directory with `install -d -o 1000 -g 1000 -m 700 ./data ./logs ./backups`. The container needs read access to the config and write access to the data directory.

```dotenv
STELLAWEFT_UID=1000
STELLAWEFT_GID=1000
STELLAWEFT_TAG=latest
STELLAWEFT_BIND=127.0.0.1
STELLAWEFT_PORT=38193
```

The last two settings change host port publishing. The container still listens on `0.0.0.0:38193`. For direct HTTP on a trusted LAN, bind to the host interface IP and add the client-facing IP or lowercase hostname to `server.allowed_hosts` without a port. Plain HTTP exposes tokens and content.

<a id="https"></a>
## HTTPS with Nginx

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

The proxy forwards `/mcp` and endpoints under `/v1/`, including `/v1/notifications/summary` for Hooks and the anonymous `/v1/health` probe.

The proxy rejects unexpected Host and Origin values and accepts clients that omit Origin. It strips the validated external Origin before forwarding to the loopback Host. Keep request header forwarding enabled. Never log authorization headers, request bodies or redemption responses. If the host port changes, update both upstream addresses. Run `nginx -t` before reloading Nginx and `docker compose up -d --force-recreate` after Compose configuration changes.

```sh
curl -i https://research.example.org/mcp
curl -i https://research.example.org/v1/notifications/summary
curl -i https://research.example.org/mcp/extra
curl -i -H "Origin: https://other.example.org" https://research.example.org/mcp
```

Expect `401`, `401`, `404` and `403` in that order.

<a id="backup"></a>
## Backup, upgrade and restore

To upgrade a pinned bundle, update the deployment scripts, Compose file and example in the existing folder **after backup**, then change `STELLAWEFT_TAG` in `.env` to the target number. Keep the existing configuration, credentials and data together.

Use a new filename. Copying just the live database file can miss pending writes.

```sh
docker compose exec -T stellaweft stellaweft backup backup-01.db
```

Check the exit status. Copy the snapshot and local configuration to a separate protected location. Run `PRAGMA integrity_check;` with SQLite on the copied snapshot and expect `ok`. Only then update the source, preserving `.env`, local configuration, `credentials/`, `backups/`, `logs/` and `data/`.

When migrating from a source build, update `deploy.sh`, `docker-compose.yml` and `deploy/stellaweft.docker.example.yaml` first. The deployment archive and the three-file download keep the template beside `deploy.sh`. Keep the existing `.env` and local data. To pin a release instead of following `latest`, replace `X.Y.Z` in `STELLAWEFT_TAG=X.Y.Z` in `.env` with a published numeric tag from [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags). An exported shell variable takes precedence.

Back up and verify the database before upgrading. Startup migrates v1, v2 or v3 databases to v4. To roll back, use the pre-upgrade snapshot with its matching image and configuration. Server upgrades leave project helpers unchanged. Check them with `stellaweft notifications status`.

```sh
sh deploy.sh
docker compose ps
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

Anonymous `GET /v1/health` returns HTTP 200 and `{"status":"ok"}` when the database is readable, or HTTP 503 and `{"status":"unavailable"}` on failure. Host and Origin restrictions still apply. Compose probes the loopback address inside the container every 30 seconds. Adjust the probe for custom internal TLS, ports or host restrictions. A healthy result does not verify the public proxy, credentials or write access.

| Symptom | Check |
| --- | --- |
| Existing or partial installation | Inspect the configuration, database and credentials. Preserve existing state and use a fresh directory or resume the original deployment |
| Already initialized | Run `docker compose up -d --pull never` and `docker compose exec -T stellaweft stellaweft devices`. Create the project only if missing |
| Mount or permission error | Check paths, UID/GID and that the config is a regular file |
| Restart loop | Run `docker compose logs --tail=60 stellaweft` and check `storage.path` |
| 401 | Verify that the client inherited a valid token |
| 403 | Check proxy headers and allowed hosts |
