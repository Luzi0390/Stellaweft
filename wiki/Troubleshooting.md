# Stellaweft 故障排查 · Troubleshooting

已安装项目客户端时，可在当前项目运行 `stellaweft doctor`。Agent 可使用 `stellaweft doctor --json`。Owner 可在服务端执行 `curl http://127.0.0.1:38193/v1/health`，按实际部署修改协议与端口。200 表示数据库可读，503 表示检查失败。

通过 Agent 调用 `get_workspace_info`，核对项目、设备、`server.version` 和 `server.capabilities`。已有远程 MCP 连接时不需要安装额外客户端。

| 现象 | 先检查 |
| --- | --- |
| 邀请或设备绑定失败 | `code_expired` 需要新码。`invalid_code` 需确认码的类型及是否已经使用。不要在 Issue 中粘贴邀请码 |
| MCP 返回 401 | 核对当前项目绑定、令牌是否已撤销。不要展示令牌 |
| MCP 正常，Hook 没有提醒 | 核对 `notifications.mode` 和 `last_hook_check`。检查 `/v1/` 转发、本地开关和 Codex 的 `/hooks` 信任状态 |
| Hook 提示检查失败 | 本地运行 `stellaweft doctor`，查看 `hook_failures`。连续失败默认第 3 次提醒，首次 401 立即提示，默认间隔 24 小时 |
| 发布超时 | 先检索已有成果，确认没有发布成功再重试 |

[完整错误码和修复建议 / Error codes and recovery](https://github.com/Luzi0390/Stellaweft/blob/main/docs/errors.md) · [部署排查 / Deployment](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#troubleshooting)

Use `get_workspace_info` first. Check the current project, server capabilities and notification preferences. Share only the error code and a redacted description. Never post tokens, invitation codes or private research.
