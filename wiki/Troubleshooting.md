# Stellaweft · 故障排查

**简体中文** · [English](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.en.md) · [使用导航](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.md)

连接正常时先用 `get_workspace_info` 核对身份和空间。在项目根目录运行 `stellaweft doctor --json` 做只读诊断。

`0.4.2` 源码版的 `compatibility` 对象列出本机版本 `current`、最低版本 `minimum` 和推荐版本 `recommended`。信息不足时 `status` 为 `unknown`。`below_minimum` 表示低于最低版本，请按[具体功能](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#compatibility)核对支持情况。`compatible` 表示已达到最低版本。`upgrade_required` 标记低于最低版本的风险，`upgrade_recommended` 提示是否建议升级。

**MCP 返回 401**　核对[项目绑定](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#binding)，请 Owner [检查设备是否已撤销](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#administration)。不要把令牌发给对方。

## 兑换或发布超时

即使返回 `retryable: true`，也要先查证操作结果。

- **首次绑定或添加设备中断**　保留待处理文件，独立核实原服务根地址。若有 `binding_pending`，按[恢复指南](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#recovery)用 `bind --resume --url ORIGIN` 核验凭证。遇到 401 或结果不明时请 Owner 核实激活与撤销状态，先别重发或删除文件。
- **手动兑换或旧接口丢失响应**　请 Owner 核实一次性码是否已消费，撤销遗失的凭证，再决定是否申请新码。
- **已有项目加入空间超时**　用原凭证[比对加入前后的空间列表](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#another)，重试前向邀请人核实。
- **发布超时**　在目标空间用 [`search`](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#collaboration) 查找已提交的内容，避免重复发布。

## MCP 可用，Hook 没有提醒

检查[模式和空间筛选](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.md)，再看 `stellaweft notifications status`、Codex 的 `/hooks` 信任状态、五分钟检查间隔和[代理转发](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#https)。

连续检查失败时，查看[失败提醒间隔](https://github.com/Luzi0390/Stellaweft/blob/main/docs/configuration.md#client)和[服务健康状态](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#troubleshooting)。

手动复制主程序后（`update` 会同步辅助程序），已复制的 `stellaweft-notify` 和 `stellaweft-headers` 仍可能是旧版。更新前须征得同意、校验发行文件，保留绑定和已有 Hook，更新后由用户重新审查信任。见[客户端排查步骤](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#troubleshooting)。

求助时只提供[错误码](https://github.com/Luzi0390/Stellaweft/blob/main/docs/errors.md)和脱敏描述。涉及安全问题请[私下报告](https://github.com/Luzi0390/Stellaweft/blob/main/SECURITY.md)。
