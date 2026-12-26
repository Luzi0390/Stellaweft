# Stellaweft troubleshooting

[简体中文](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.md) · **English** · [Guide index](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.en.md) · [Error codes, retries and recovery](https://github.com/Luzi0390/Stellaweft/blob/main/docs/errors.en.md)

If MCP is available, use `get_workspace_info` to check your project, identity and server capabilities. If you have the client, run `stellaweft doctor --json` in the project directory.

| Symptom | Check first |
| --- | --- |
| Joining or pairing fails | Check whether you need an [invitation](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#invite) or a [device code](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#device). Request a new code if it expired |
| MCP returns 401 | Check [project binding](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#binding) and ask the owner to [check for revocation](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#administration) |
| MCP works but the Hook stays quiet | Check [mode, local settings and trust](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.en.md#troubleshooting), then [proxy routing](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#https) |
| Repeated warnings | Check [failure thresholds and cooldown](https://github.com/Luzi0390/Stellaweft/blob/main/docs/configuration.en.md#client) and [server health](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.en.md#troubleshooting) |
| Publishing timed out | Use [`search`](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.en.md#collaboration) to check the result before retrying |

Share only the code and a redacted description. [Report vulnerabilities privately](https://github.com/Luzi0390/Stellaweft/blob/main/SECURITY.en.md).
