# Stellaweft · Troubleshooting

[简体中文](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.md) · **English** · [Home](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.en.md)

If connected, verify your identity and spaces with `get_workspace_info`. Run `stellaweft doctor --json` in the project root for read-only diagnostics.

In the `0.5.0` source build, `compatibility` lists the `current`, `minimum` and `recommended` client versions. Its `status` is `unknown` without reliable version information. For `below_minimum`, check [individual feature support](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#compatibility). A `compatible` client meets the minimum. `upgrade_required` flags a client below the minimum and `upgrade_recommended` indicates whether an upgrade is advisable.

**MCP returns 401**　Verify the [project binding](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#binding) and ask the owner to [check device revocation](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#administration). Keep the token private.

## Redemption or publishing timed out

Check the outcome before retrying, even with `retryable: true`.

- **First binding or device setup interrupted** — Keep pending files and independently verify the original server root URL. For `binding_pending`, follow the [recovery guide](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#recovery) to verify the credential with `bind --resume --url ORIGIN`. For a 401 or uncertain outcome, ask the owner to check activation and revocation before resending or removing files.
- **Lost response during manual or legacy redemption** — Ask the owner to check whether the code was consumed and revoke any lost credential before deciding whether to request a new code.
- **Joining with an existing project** — Use the original credential to [compare space lists before and after joining](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#another). Confirm with the inviter before retrying.
- **Publishing timed out** — Use [`search`](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#collaboration) in the target space to check for the submission and avoid duplicates.

## MCP works but Hook alerts are missing

Check [mode and space filters](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.en.md), `stellaweft notifications status`, trust in Codex `/hooks`, the five-minute check interval and [proxy routing](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#https).

For repeated check failures, review the [warning intervals](https://github.com/Luzi0390/Stellaweft/blob/main/docs/configuration.en.md#client) and [server health](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#troubleshooting).

Copying the main program manually instead of running `update` leaves existing copies of `stellaweft-notify` and `stellaweft-headers` untouched. Get approval and verify release files before updating helpers. Preserve the binding and existing Hooks, then have the user review trust again. See [client diagnostics](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#troubleshooting).

Share only [error codes](https://github.com/Luzi0390/Stellaweft/blob/main/docs/errors.en.md) and redacted details when asking for help. [Report security issues privately](https://github.com/Luzi0390/Stellaweft/blob/main/SECURITY.en.md).
