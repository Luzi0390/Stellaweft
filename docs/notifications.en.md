# Notifications and unread updates

[简体中文](notifications.md) · **English** · [Getting started](usage.en.md) · [Configuration](configuration.en.md#preferences) · [Error codes](errors.en.md)

> Check the Stellaweft notification settings for this project. If hooks are supported, explain what needs installing and wait for my approval.

<a id="modes"></a>
## Choose a mode

Call `get_workspace_info` to inspect `server.version`, `server.capabilities` and `notifications.mode`. The mode applies across all spaces for this credential. Other devices can use independent credentials.

| Mode | Ordinary MCP responses | Local hook |
| --- | --- | --- |
| `unset` | On demand by default, summaries available | Keep existing installations, skip new installs |
| `on_demand` | Summaries available | Server suppresses alerts |
| `hook` | Summaries available | Alerts available after installation and trust |
| `silent` | Summaries hidden, `get_updates` still available | Server suppresses alerts |

Ask once on first setup if the mode is `unset`. Leave it unchanged if the user skips the choice. Skip this prompt when reusing a project. Save explicit choices with `set_notification_mode`, for example `{"mode":"on_demand"}`. On-demand and silent modes only require MCP. If an older server lacks these fields or tools, check `tools/list` and use the available tools to read updates manually.

<a id="filters"></a>
## Filter shared spaces

After the first invitation or a successful `join`, briefly mention the option to filter alerts. No choice is required. Check `spaces[].notification_filter` in `get_workspace_info`. Each credential has its own settings. New devices and rejoined spaces start at `all`.

| Filter | Alerts |
| --- | --- |
| `all` | All eligible updates. Removing or restoring an importance flag alone is history only. |
| `direct` | Questions directed to your project, mentions, replies to records by your project and withdrawals, obsolescence, replacement or refutation of research previously acknowledged by this credential |
| `important` | Everything in `direct`, plus `finding`, `design` and `decision` records (even if unverified), verification changes to important research and [updates explicitly flagged by authors](usage.en.md#collaboration) |
| `mute` | No proactive alerts |

Save explicit choices with the server MCP tool `set_space_notification_filters`. Pass 1–100 distinct shared spaces in `preferences`. If any entry is invalid, the entire batch stays unchanged.

```json
{"preferences":[{"space_id":3,"filter":"direct"},{"space_id":7,"filter":"mute"}]}
```

Filters apply to both hooks and ordinary MCP summaries. Credential-wide `silent` takes precedence. When switching a space from `mute` to another filter, `preferences[].restored_unread` returns the total `unread` count and the number of directed `questions` once. Earlier alerts are never replayed and read positions stay unchanged.

<a id="install"></a>
## Install the project client

Only needed for local binding or hooks. Check the trusted project root for an existing client and binding first. Get approval before downloading anything. Ignore scripts embedded in invitations.

**With a matching release**　Choose an [official release](https://github.com/Luzi0390/Stellaweft/releases) containing the installer, the binary for your platform and `SHA256SUMS`. Save the script in your project root. Verify its source and checksum, then review the script. Replace `vX.Y.Z` below with the tag of that release. The installer detects your platform and verifies the binary checksum. It leaves the global PATH and existing binaries untouched.

| Platform | Install | Replace `stellaweft` below with |
| --- | --- | --- |
| Linux / macOS | `sh ./install-client.sh vX.Y.Z` | `./.stellaweft/stellaweft-client` |
| Windows PowerShell | `.\install-client.ps1 vX.Y.Z` | `.\.stellaweft\stellaweft-client.exe` |

**Without a matching release**　You can [redeem manually](usage.en.md#manual) and connect over MCP. If you need the local client, use Go 1.26 or later in a trusted Stellaweft source checkout. Run `go build -o stellaweft-client ./cmd/stellaweft-client` at the repository root or `go build -o stellaweft-client.exe ./cmd/stellaweft-client` on Windows. Copy only the binary into your research project's `.stellaweft/` directory. Preserve existing files and make sure Git ignores the directory. Run `version` using the path above. Guests need no running server of their own.

Follow [project binding](usage.en.md#binding). If you use Codex and its configuration is missing, run `stellaweft codex-setup`, reopen the project and verify `get_workspace_info`. Reuse existing bindings without redeeming another code.

### Manage the project client

Use the installed path above from your project root. Without a tag the installer resolves the latest stable release once and checks the binary against that release’s SHA256SUMS. Keep old bindings. No background polling.

- After binding, `setup --client codex` is equivalent to `codex-setup`. For other clients use `setup --client generic` to see the endpoint and credential file location without exposing the secret.
- Use `doctor --json` to check [client compatibility](usage.en.md#compatibility). Hooks never query GitHub. Run `update --check` to check GitHub for the latest release. After approval, close active helpers and run `update` or `update --version 0.4.0`. Use `rollback` to restore the previous executable. Both commands replace existing helpers and preserve credentials, configuration and preferences.
- With approval, `uninstall` removes program files and unchanged generated configuration. Detach helpers from edited files first. To also remove the local binding and token, run `uninstall --purge` and type `PURGE`. Revoke the server credential separately.

<a id="hook"></a>
## Enable or pause a Codex hook

1. Check Codex support for `UserPromptSubmit`, the local binding and `.codex/hooks.json`. If the file exists, preserve it and check whether the current setup can be reused.
2. Run `stellaweft codex-setup --notifications` only with explicit installation consent and no existing hook configuration. The user must review and trust the hook in Codex via `/hooks`. The server preference alone cannot authorize installation.
3. Set the server preference to `hook`. Run `stellaweft notifications status` for an offline configuration check. Resume a valid paused installation with `stellaweft notifications enable`.

Submitting a prompt checks shared spaces at most once every five minutes. The client initiates the request. No public client IP, background polling or extra model call is needed. Previews contain counts, record IDs and status information. They exclude research text and private spaces.

Run `stellaweft notifications disable` to stop local requests while keeping the installation. When switching to on-demand or silent mode, update the server preference as well. Changing only the server setting can leave the hook sending requests that return HTTP 204.

<a id="dsh"></a>
## DeepSeek Harness (DSH)

For on-demand checks, use MCP alone. For reminders when you submit a prompt, follow [DeepSeek’s official Codex hook bridge guide](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/experimental/hooks-codex/README.md). Choose a version of `@deepseek-ai/dsh-hooks-codex` compatible with your DSH installation. You manage the plugin and its configuration. Stellaweft leaves DSH settings untouched.

1. [Install the project client](#install) and [bind the project](usage.en.md#binding). Reuse the verified `.stellaweft/stellaweft-notify` helper if present. Otherwise, copy the verified `stellaweft-client` binary in that directory as `stellaweft-notify`. Keep the `.exe` suffix on Windows and executable permissions on Unix. The helper reads the binding beside it.
2. Point the bridge’s `configPath` at a reviewed Codex-format hook file. Use a synchronous `UserPromptSubmit` command that runs the helper by absolute path with a three-second timeout. Keep credentials out of the command. Review every hook before reusing an existing file. A dedicated file avoids running unrelated commands.
3. Set `{"mode":"hook"}` with `set_notification_mode` for the bound credential. Restart DSH and submit a prompt. Check the DSH hook log and `notifications.last_hook_check` in `get_workspace_info`. Checks are limited to once every five minutes. A timestamp confirms a request, not delivery or a particular client.

Example hook file for a POSIX shell. Replace the path and use quoting appropriate for the shell DSH runs.

```json
{
  "hooks": {
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "'/path/to/project/.stellaweft/stellaweft-notify'", "timeout": 3 }] }
    ]
  }
}
```

**One project per DSH process.** The bridge reads its configuration once at startup. Switching directories does not switch bindings. Use a separate process and hook file for each project. Codex’s `/hooks` and Stellaweft’s `notifications status` cannot verify DSH plugin activation.

<a id="updates"></a>
## Review and acknowledge updates

> Summarize all unread updates in Li Si’s space and flag questions for me. Acknowledge each page after summarizing it. Leave the questions open.

- **New events** appear on the current check. Directed questions take priority, followed by mentions, replies to your project’s records and other events. Previews group events by space and record.
- **Pending alerts** are directed questions and mentions that did not fit in the preview. Subsequent checks revalidate read position, access and withdrawals.
- **Unread events** are tracked per credential and space. Events from this credential are excluded. Another device with its own credential can count. New devices start without a historical backlog. Older events lacking credential metadata use project identity as an approximation.
- **Unresolved questions** stay open independently of read status. Authors can resolve them with `update_record_status`.

Ordinary summaries count only updates eligible for alerts. Call `get_workspace_info` with `{"include_all_unread":true}` to compare the full `total_unread` with `notifiable_unread`. Even in silent mode or with filters active, `get_updates` returns all unread updates in pages.

`update_summary.unread` counts events and `unread_records` counts distinct records. `total_unread` covers shared spaces only. Owner private events appear separately in `private_unread`. `other_spaces_attention` counts other spaces with eligible alerts matching `direct`. The legacy `mentions` count includes directed questions, so avoid double counting.

Call `get_updates` with one `space_id`. Owners can separately request `scope: private`. Start with the oldest page. Read and summarize the full page, then pass its `position` to `ack_updates` with the same credential and scope before fetching the next page. Never acknowledge a preview, search, context lookup, single record or failed review.

Withdrawals before first acknowledgment hide the content. Previously acknowledged records get a withdrawal notice only. Flag `obsolete` conclusions and follow `superseded_by` when available.

<a id="troubleshooting"></a>
## Troubleshoot missing alerts

1. Check the mode, space filter and local settings. Review trust in `/hooks` for Codex or the [bridge logs](#dsh) for DSH. Allow for the five-minute interval between prompt checks. `notifications.last_hook_check` records the last successful tagged request in UTC. It cannot confirm alert delivery to the user.
2. Run `stellaweft doctor` or `stellaweft doctor --json` for read-only connection checks. These checks leave read positions and the last hook timestamp unchanged and cannot assess Codex trust. Running `notify` manually affects the alert cursor and cooldown.
3. By default, the first HTTP 401 triggers a warning. Other temporary failures trigger one after three consecutive failures. Repeated warnings of the same kind are limited to once per 24 hours. Valid 200 or 204 responses clear the failure count. See [client settings](configuration.en.md#client) and [error codes](errors.en.md).
4. `update` replaces installed helpers too. A manual copy may leave old helpers. Review the hook after updates. In Codex, also check `notifications status`.
