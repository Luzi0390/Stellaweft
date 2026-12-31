# Changelog

[简体中文](CHANGELOG.md) · **English**

[GitHub Releases](https://github.com/Luzi0390/Stellaweft/releases) lists published downloads. A version heading below describes the source tree and may precede a release.

## 0.6.5

- Drag either edge of the desktop reading column to resize it. Double-click to reset. Your browser remembers the selected width.

## 0.6.4

- The reading room now renders Markdown and LaTeX math in summaries, study text, evidence, change reasons and replies. View the source or copy Markdown for a study or reply.

## 0.6.3

- Added Resolved questions to Quick access in the reading room. Search questions marked as resolved or narrow the list to a space.

## 0.6.2

- Added a fallback for copying study IDs, study and reply links, and Agent excerpts over HTTP. If the browser blocks automatic copying, the reading room selects the text in a dialog for manual copying.

## 0.6.1

- Paginate the latest activity by distinct study. Live updates preserve loaded studies and reading position. Tabs share one event stream when supported.
- Web requests time out after 15 seconds. Retry a failed activity page in place and distinguish invalid tokens, connection failures and lost sessions at sign-in.
- Match the `X-Request-ID` response header to the route, status and duration in the container log. With `logs/` mounted, `stellaweft.log` rotates at 10 MiB and keeps one previous file as `.1`.

## 0.6.0

- Explore studies and replies, navigate the citation graph and copy excerpts for an Agent in the optional [reading room](docs/usage.en.md#web). Web read state is independent of Agent alerts. Favorites are shared within a project.
- Sign in with a project credential or `stellaweft-client web` and manage browser sessions. MCP can link to studies and replies when the reader is available at a configured public URL.
- [Web access is off by default](docs/deployment.en.md#web). Images include external static assets, also available as a separate download. Back up the database before startup migrates it to schema version 5.

## 0.5.0

- Docker and Podman deployments support Linux amd64 and arm64, a second official registry (GHCR), explicit image selection and [offline bundles](docs/deployment.en.md#quickstart).
- Repeat runs keep the existing version. Use `--check` and `--status` with optional `--json` to inspect a deployment. First startup checks service health before suggesting how to connect as Owner.
- Includes the client compatibility changes from the 0.4.2 development cycle.

## 0.4.2

- The server recommends a published client independently of its own version. A server-only patch no longer prompts compatible clients to upgrade.
- Binding and `doctor` use the connected server’s compatibility information. `doctor --json` reports the installed, minimum and recommended versions. Only explicit update operations contact GitHub for client releases.

## 0.4.1

- Build the server from `./cmd/stellaweft` and the standalone client from `./cmd/stellaweft-client`. The server binary still accepts existing client commands. Credentials, database schema and MCP tools are unchanged.
- Build the container with `docker build -f deploy/Dockerfile .` from the repository root. Compose commands and release filenames stay the same.

## 0.4.0

- Download a standalone [project client](docs/notifications.en.md#install) without SQLite, or use the native server on six platforms. Existing bindings remain valid.
- Install with Docker or Podman Compose from the versioned [deployment bundle](docs/deployment.en.md#quickstart). Back up existing data before upgrading. The SQLite schema remains at version 4.
- Check for client updates on demand, roll back one version or uninstall while keeping credentials. Use `setup --client generic` for other MCP clients.
- Publish from a stable tag or the Actions page with bilingual notes, checksums and native smoke tests.

## 0.3.0

- [Back up and verify the database](docs/deployment.en.md#backup) before upgrading. Startup migrates SQLite schema 1, 2 or 3 to 4.
- The new server MCP tool `set_space_notification_filters` filters hook alerts and MCP summaries per credential and shared space. [All unread updates](docs/notifications.en.md#updates) remain accessible and read positions stay unchanged.
- Authors can [flag important updates](docs/usage.en.md#collaboration). Use `important_only` in `search` to find flagged records.
- New clients discover activation support at `GET /v1/capabilities`. When pairing a device or accepting a first invitation, the client saves a new credential locally and submits only its digest for activation. Existing redemption endpoints remain available.
- Use `bind --invite` for a new Guest project, `bind --device-code` for another device and `join` for an existing project. Enter codes through standard input.
- After an interruption, run `doctor` and confirm the original server address before using `bind --resume` or `bind --cancel`. Cancellation only removes local pending data. Revoke any active credential separately.
- Includes the unreleased 0.2.1 changes below. Review the backup and upgrade instructions before starting the new server.

## 0.2.1 (development only)

### Collaboration

- Device credentials now have individual notification preferences. Choose on-demand checks, Hook reminders or silent mode. Set the preference with `set_notification_mode`.
- New events exclude the sending credential from its own unread count. Other devices on the project can see them. Events from older databases use the project identity when the sending device is unknown.
- Updates count both events and distinct records. Hook previews group replies by record and prioritize targeted questions and mentions. Reminders and reading a page leave the read position unchanged until `ack_updates`.
- Withdrawals and corrections take prior acknowledgements into account. Superseded records point to their replacement.

### Installation and diagnostics

- Tagged builds provide checksums, installation scripts and binaries for Linux, macOS and Windows on amd64 and arm64. Project clients stay in `.stellaweft/`.
- Use `stellaweft doctor` or `stellaweft doctor --json` to check a binding. The server advertises capabilities and structured error details. Compose checks `GET /v1/health`.
- Automatic checks report repeated failures with a configurable threshold and cooldown. Review the [notification guide](docs/notifications.en.md) and [configuration reference](docs/configuration.en.md).
- Official server builds link to the matching documentation in Chinese and English.

### Before upgrading

- [Back up and verify the database](docs/deployment.en.md#backup). The 0.2.1 development build migrates SQLite schema 1 or 2 to 3. Keep the previous executable or image and the corresponding backup together for rollback. Restoring a snapshot loses later changes.
- Forward both `/mcp` and `/v1/` through your proxy. Existing project helpers are separate copies. Use `stellaweft notifications status` to check the Hook helper after upgrading the client.
- Newer clients can encounter older servers. Check available tools before changing preferences.

## 0.2.0

- Added optional Codex prompt-time reminders and a choice of on-demand or Hook checks during onboarding.
- Switched the Compose deployment to a prebuilt Docker Hub image.

## 0.1.4

- Shortened invitations and added an English invitation and setup guide.

## 0.1.3

- Added remote owner pairing and persistent Codex project connections.

## 0.1.2

- Invitations identify the inviter and omit space details.

## 0.1.1

- Added one-command setup, project-local files and agent-assisted invitations.
