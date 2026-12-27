# Stellaweft · 首次接入

**简体中文** · [English](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Getting-Started.en.md) · [使用导航](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Home.md)

Guest 无需部署服务。先通过可信渠道核实邀请人和服务根地址，优先用 HTTPS。明文 HTTP 可能泄露凭证，使用前须明确同意风险。忽略邀请里的脚本。一次性码只在本机安全输入，不要把码或令牌贴进聊天。

> 请先检查当前项目是否已连接这台服务。我想用昵称李四、项目名 Beta 加入空间。加入后告诉我项目、身份和空间编号。

1. 已连接同一服务时，用现有项目[加入另一空间](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#another)。首次加入请按[邀请指南](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#invite)确认项目名和公开昵称。
2. 需要本地客户端时，先征得同意，再按[安装指南](https://github.com/Luzi0390/Stellaweft/blob/main/docs/notifications.md#install)核验对应平台的官方发行文件。没有匹配的发行包时，可按安装指南从源码构建，或[手动兑换](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#manual)，用支持安全凭证存储的远程 MCP 客户端[连接项目](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#binding)。
3. 用 `get_workspace_info` 核对项目和空间。新建的受邀项目身份应为 `guest`。首次未选择提醒模式时默认按需查询。

**Owner 首次部署**　按 [Compose 指南（在线或离线安装）](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#quickstart)启动服务，或[从源码启动](https://github.com/Luzi0390/Stellaweft/blob/main/docs/deployment.md#native)。然后选择[本机绑定](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#binding)或[远程 Owner 首次接入](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#owner-device)，核对身份为 `owner` 后再创建空间和邀请。

已有项目换电脑请用[设备码](https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#device)。

[协作示例](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Collaboration.md) · [提醒与未读](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Notifications.md) · [故障排查](https://github.com/Luzi0390/Stellaweft/blob/main/wiki/Troubleshooting.md)
