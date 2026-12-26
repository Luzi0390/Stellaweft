# Stellaweft 故障排查

**简体中文** · [English](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.en.md) · [使用导航](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.md) · [错误码、重试条件和处理建议](https://github.com/Luzi0390/Stellaweft/blob/main/docs/errors.md)

MCP 可用时先调用 `get_workspace_info`，核对项目、凭证身份和服务能力。已安装客户端时可在项目目录运行 `stellaweft doctor --json`。

| 现象 | 优先检查 |
| --- | --- |
| 邀请或设备绑定失败 | 确认[邀请码](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#invite)与[设备码](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#device)的用途。过期请重新申请 |
| MCP 返回 401 | 核对[当前项目绑定](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#binding)，请 Owner [检查设备是否撤销](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#administration) |
| MCP 可用，Hook 没有提醒 | 核对[提醒模式、本地开关和信任状态](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#troubleshooting)，再检查 [Nginx 转发](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#https) |
| 连续提示检查失败 | 检查[本机设置与提醒间隔](https://github.com/Luzi0390/Stellaweft/blob/main/docs/configuration.md#client)和[服务健康状态](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#troubleshooting) |
| 发布超时 | 用 [`search`](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#collaboration) 核对结果，防止重复提交 |

求助时只提供错误码和脱敏描述。涉及安全问题请[私下报告](https://github.com/Luzi0390/Stellaweft/blob/main/SECURITY.md)。
