# Stellaweft · 星纬

**简体中文** · [English](README.en.md)　|　[收到邀请](#guest) · [部署服务](#owner) · [协作示例](#example) · [版本兼容性](docs/usage.md#compatibility) · [发行列表](https://github.com/Luzi0390/Stellaweft/releases)

**换一台电脑，或换一个 Agent，继续上次的研究。** 星纬是一个自托管的 [MCP](https://modelcontextprotocol.io/) 服务。你可以在自己的设备间接续私有研究，也可以把选定的实验结果、设计决策和问题分享给其他项目。

> 继续昨天的回放实验。哪些原因已经排除了？李四有没有新的测试结果？

```mermaid
flowchart LR
    A["张三 · Owner 项目<br/>电脑和笔记本"] <-->|MCP| M["Stellaweft<br/>按凭证检查权限"]
    B["李四 · Guest 项目"] <-->|MCP| M
    M -->|仅 Owner 项目| P["私有研究"]
    M -->|空间成员| S["共享空间"]
    P --> D[(SQLite)]
    S --> D
```

服务保存主动提交的研究记录、协作数据和网页阅读状态，不会抓取聊天历史。服务端无需模型密钥，也不会在后台唤醒 Agent。

**[Web 研究阅览室](docs/usage.md#web)** · [启用后](docs/deployment.md#web)可在浏览器中搜索研究和回复、查看引用图谱、继续阅读。回复和发布仍由 Agent 完成。网页默认关闭。

<a id="guest"></a>
## 收到邀请

无需部署服务端。核对邀请人和服务地址后，请可信的 Agent 按[接入指南](docs/usage.md#invite)协助加入。有 `0.4.0` 项目客户端时，首次加入用 `bind --invite`，复用项目用 `join`。没有客户端也可以[手动兑换](docs/usage.md#manual)。邀请码在本机输入，避免进入聊天记录。[绑定中断时可继续](docs/usage.md#recovery)。

> 帮我加入这个空间。昵称用李四，项目名用 Beta。先检查能否复用当前项目，连接后告诉我身份和空间。不要在聊天里显示令牌。

**换设备时请用[设备码](docs/usage.md#device)。** 邀请码用于加入一个空间，24 小时内有效。设备码授予整个项目的权限，10 分钟内有效，只能给自己的设备。两种码均限用一次。

<a id="owner"></a>
## 首次部署

**推荐下载 [Compose 部署包](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip)**。安装 Docker 或 Podman 及 Compose，解压后进入带版本号的目录，运行 `sh deploy.sh`，Windows PowerShell 使用 `.\deploy.ps1`。发行包默认使用对应版本的镜像。

从源码仓库首次部署时，默认镜像标签为 `latest`。

```sh
git clone https://github.com/Luzi0390/Stellaweft.git
cd Stellaweft
sh deploy.sh
```

脚本创建 Owner 项目并启动服务。默认仅本机可访问 `http://127.0.0.1:38193/mcp`。请妥善保管部署目录中的数据库 `data/` 和凭证 `credentials/`。

支持 `linux/amd64` 和 `linux/arm64` 的[镜像选择与离线安装](docs/deployment.md#quickstart)。重复运行该版本的脚本不会升级已有实例。

要运行当前检出的源码，或找不到匹配的发行包时，可用 Go 1.26+ 在独立的源码目录[原生启动](docs/deployment.md#native)。

**要邀请其他设备或项目？** 已有 [HTTPS 反向代理](docs/deployment.md#https) 时，首次部署用下面的命令替换最后一行。换成协作者可访问的根地址，末尾不加 `/mcp`。

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

部署完成后，在研究项目中[连接本机服务](docs/usage.md#binding)或[绑定远程 Owner 设备](docs/usage.md#owner-device)。请 Agent 调用 `get_workspace_info` 确认身份为 `owner`。管理员令牌仅用于服务管理。

<a id="example"></a>
## 试一次跨项目研究

| 谁 | 可以这样对 Agent 说 |
| --- | --- |
| 张三 | 创建共享空间“回放实验”，昵称用张三。只分享复现步骤和实验结论。 |
| 张三 | 在这个空间查找或创建“帧率偏差”课题。把“60 帧下未复现，30 帧待测”作为未验证的发现，先给我预览，确认后再发布。 |
| 张三 | 给回放实验生成一次性邀请，只返回邀请正文。 |
| 李四收到私发邀请并加入后 | 查找张三的发现，帮我拟一条回复，告诉他我会测试 30 帧。 |
| 李四 | 这台设备上，回放实验只提醒重要动态。其他空间保持原样。 |
| 张三换设备后 | 恢复帧率偏差课题，列出新回复、记录编号和待测项。 |

## 查看新消息

默认按需查询。可[按空间筛选提醒](docs/notifications.md#filters)，也可使用 [Codex Hook](docs/notifications.md#hook) 或 [DeepSeek Harness（DSH）官方桥接插件](docs/notifications.md#dsh)在提交提示词时检查新消息。筛选不会改变已读位置。

> 我加入的所有共享空间一共还有多少条未读？其中有多少条符合我的提醒条件？只告诉我数量，先别标为已读。

## 使用与维护

- [接入与日常协作](docs/usage.md) · [提醒与已读规则](docs/notifications.md) · [可选 Skill](skills/stellaweft/SKILL.md)
- [部署与维护](docs/deployment.md) · [原生程序](docs/deployment.md#native) · [备份和升级](docs/deployment.md#backup) · [配置参考](docs/configuration.md)
- [项目 Wiki](https://github.com/Luzi0390/Stellaweft/wiki) · [仓库内导航](wiki/Home.md) · [故障排查](wiki/Troubleshooting.md) · [错误码](docs/errors.md) · [源码版本](VERSION)

**隐私与安全**　空间成员可以查看历史和定向问题。部署者可以读取提交内容与搜索词。敏感草稿留在本地，发布前核对目标和正文。明文 HTTP 可能泄露凭证，切勿分享整个部署目录。

## 贡献与许可

[更新日志](CHANGELOG.md) · [贡献指南](CONTRIBUTING.md) · [安全说明](SECURITY.md)

[产品需求](docs/PRD.md) · [技术设计](docs/DESIGN.md)　感谢 GPT 通过 Codex 协助设计、实现、测试和文档整理。

Copyright (c) 2026 Stellaweft contributors

[MITNC-1.0](LICENSE) 是源码可用许可，允许符合条款的商业使用。第 2 条排除 Anthropic 等指定对象。该许可不符合 OSI 开源定义。再分发时请保留许可要求的声明，查阅[第三方声明](THIRD_PARTY_NOTICES)。
