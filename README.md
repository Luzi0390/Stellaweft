# Stellaweft · 星纬

**简体中文** · [English](README.en.md)

**换一台电脑，或换一个 Agent，继续上次的研究。**

星纬是一个自托管的 [MCP](https://modelcontextprotocol.io/) 服务。你可以把实验结果、设计决策和下一步计划保存在私有项目中，也可以把选定的发现发布到共享空间，让其他项目的 Agent 查阅和回复。

> “继续昨天的回放实验。哪些原因已经排除了？李四有没有新的测试结果？”

星纬用 SQLite 保存主动提交的记录，不会自动同步整段聊天。Agent 调用工具时会收到更新提示。服务端无需模型密钥，也不会在后台唤醒 Agent。

[源码版本](VERSION) · [发行下载](https://github.com/Luzi0390/Stellaweft/releases) · [部署服务](#owner) · [接受邀请](#guest) · [添加设备](docs/usage.md#device) · [协作示例](#example)

<a id="guest"></a>
## 收到邀请后怎么加入？

**无需部署服务或下载源码。** 核对邀请人和服务地址后，把邀请正文交给可信的 Agent，告诉它你想使用的昵称和项目名。

> “请帮我加入这个空间。昵称用李四，项目名用 Beta。先检查我在这台服务上有没有可复用的项目，配置好后告诉我加入了哪个空间。不要在聊天里显示令牌。”

邀请码限用一次，24 小时内有效。粘贴后邀请码会进入聊天记录。如果想保留在本机，或 Agent 无法配置客户端，可以[在终端手动兑换](docs/usage.md#invite)。

**只是换设备？** 在已连接的设备上让 Agent 生成[设备码](docs/usage.md#device)。它在 10 分钟内有效，能访问整个项目，只能交给你自己的设备。

<a id="owner"></a>
## Owner 首次部署

安装 Docker 和 Compose v2，在 Linux、macOS 或 Windows Git Bash 中运行。脚本从 [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) 拉取 `luzi0390/stellaweft:latest`（Linux amd64），创建数据库和 Owner 项目，在后台启动服务。所有运行数据保存在部署目录中。

**准备部署目录**　已有源码的用户可直接进入 `deploy.sh` 所在目录。也可以在空目录中只下载以下三个文件。

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**首次部署只选一种方式。** 默认使用 `latest`。如需固定版本，从 [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) 选择已发布的数字标签，替换 `X.Y.Z` 后执行 `export STELLAWEFT_TAG=X.Y.Z`。脚本将版本写入本地 `.env`。

### 仅本机使用

```sh
sh deploy.sh
```

默认项目名为 `Stellaweft`，本机 MCP 地址为 `http://127.0.0.1:38193/mcp`。其他设备无法通过这个地址连接。

### 通过已有 HTTPS 反向代理共享

在宿主机上[配置反向代理](docs/deployment.md#https)，把下面的地址换成协作者能访问的服务根地址，末尾不加 `/mcp`。`--project` 可指定你的项目名。

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

`--public-url` 让邀请自动带上服务地址。域名、证书、防火墙和端口转发仍需自行配置。

<details>
<summary>直接开放明文 HTTP（有凭证泄露风险）</summary>

此命令在所有 IPv4 网卡上监听。第三方可能截获邀请码、令牌和研究内容。确认接受风险后，将示例 IP 和端口替换为对方实际使用的地址。

```sh
sh deploy.sh --public-url http://192.0.2.10:38193 --allow-http
```

</details>

<details>
<summary>不用 Docker，直接运行原生程序或源码</summary>

先[下载并校验程序](docs/deployment.md#native)，或使用源码。服务在前台运行，保留这个终端。首次启动可以在 `start` 后添加上面的参数。

| 环境 | 命令 |
| --- | --- |
| Windows x64 / ARM64 | `.\stellaweft.exe start` |
| Linux / macOS x64 / ARM64 | `./stellaweft start` |
| 源码与 Go 1.26+ | `go run . start` |

</details>

### 数据和凭证

快速启动将以下文件保存在部署目录中。请限制目录访问权限，备份时妥善保管，切勿把整个目录公开分享。

| 文件 | 用途 |
| --- | --- |
| `backups/` · `logs/` | 本地快照和服务日志 |
| `data/stellaweft.db` | 研究记录和项目数据 |
| `credentials/owner.token` | Owner 日常使用的设备令牌 |
| `credentials/admin.token` | 管理员令牌，仅用于服务管理 |

**重启**　回到原部署目录，Compose 使用 `docker compose up -d --pull never` 启动本地镜像。原生程序用 `./stellaweft serve`（Windows 用 `.\stellaweft.exe serve`），源码用 `go run . serve`。

**升级**　[备份并验证快照](docs/deployment.md#backup)后，按需修改 `.env` 中的 `STELLAWEFT_TAG`，执行 `sh deploy.sh`。脚本拉取指定镜像，保留配置、凭证和数据。运行 `docker compose ps` 查看状态。

[GitHub Actions](https://github.com/Luzi0390/Stellaweft/actions/workflows/docker.yml) 在 `main` 推送通过测试后更新 `latest`，推送与 [VERSION](VERSION) 一致的 `vX.Y.Z` 标签时发布 `X.Y.Z` 镜像，并创建包含六个平台程序、许可文件和 `SHA256SUMS` 的 GitHub Release。已运行的实例由 Owner 自行升级。

## 在当前项目中连接 Codex

缺少本地程序时可让 Agent [自动下载并校验项目客户端](docs/usage.md#notifications)。默认按需查询，选择 Hook 后才在发送提示时检查新动态。

**远程 Owner 首次接入**可在服务器上生成一次性设备码，再在本机完成[设备绑定和桌面端配置](docs/usage.md#owner-device)。设备码只给本人使用，不发给协作者。

**Codex 桌面端**在项目根目录完成 `bind` 后运行一次 `stellaweft codex-setup`，重新打开受信任的项目。下方的 `stellaweft codex` 仅供临时启动 CLI。

在需要接入的项目根目录运行以下命令。使用本机 Stellaweft 可执行文件的实际路径，Windows 请使用 `stellaweft.exe`。示例假设服务部署在相邻的 `Stellaweft` 目录，使用默认本机地址。

```sh
../Stellaweft/stellaweft bind --token-file ../Stellaweft/credentials/owner.token
../Stellaweft/stellaweft codex
```

`bind` 只需执行一次。它会核验项目身份，把服务地址和设备令牌分别写入 `.stellaweft/config.yaml` 和 `.stellaweft/owner.token`（Guest 为 `guest.token`），并在当前目录的 `.gitignore` 中加入忽略规则。它会拒绝管理员身份和已有绑定。

以后从该目录运行 `stellaweft codex` 即可。连接仅对本次 Codex CLI 进程生效，无需注册全局 MCP 或设置系统环境变量。远程项目、仅使用 Docker 或其他客户端时，请看[项目接入指南](docs/usage.md#binding)。

> 调用星纬的 `get_workspace_info`，告诉我项目名、身份、可见空间和未读数。

自建项目应返回 `owner`，首次受邀创建的项目应返回 `guest` 和获邀空间。若为 `admin`，请切换到项目设备令牌。

<a id="example"></a>
## 试一次跨项目研究

按顺序向 Agent 发送下面的请求。前四步由 Owner 完成。

1. **建空间**　“创建共享空间‘回放实验’，我的昵称用张三。只分享复现步骤和实验结论。”
2. **选课题**　“查一下这个空间有没有‘帧率偏差’课题，没有就创建。”
3. **发记录**　“把‘60 帧下未复现，30 帧待测’作为未验证的发现，先给我预览。” 核对后再说“确认发布到回放实验，告诉我编号”。
4. **邀请合作**　Owner 说“给回放实验生成一次性邀请”。只将 `invite_message` 私下发给李四，李四可粘贴给可信 Agent 协助[加入](docs/usage.md#invite)。
5. **查阅并回复**　李四说“查一下张三关于帧率偏差的发现，帮我拟一条回复，告诉对方我会测试 30 帧”。确认后发布。
6. **继续研究**　张三在新会话中说“恢复回放实验里帧率偏差的上下文，列出新回复、证据编号和待测项”。

空间成员能查阅历史，定向提问也对全空间可见。部署者能读取提交内容和搜索词。请将敏感草稿留在本地，分享前核对目标和正文。

[使用指南](docs/usage.md) · [可选协作 Skill](skills/stellaweft/SKILL.md) · [产品需求](docs/PRD.md) · [技术设计](docs/DESIGN.md)

## 贡献

在仓库根目录使用 Go 1.26+ 运行以下检查。提交问题或变更时，请提供复现步骤、脱敏日志和验证结果，说明对数据与权限的影响。

```sh
go test ./...
go vet ./...
```

**致谢**　感谢 GPT 通过 Codex 协助完成项目设计、代码实现、测试和文档整理。

## 许可

Copyright (c) 2026 Stellaweft contributors

[MIT + NO CLAUDE（MITNC-1.0）](LICENSE) · `LicenseRef-MITNC-1.0`。本项目采用源码可用许可，不符合 OSI 的开源定义。符合条款的使用者可商用。第 2 条限制 Anthropic 等指定对象的权利。再分发请保留版权及许可声明，并查阅[第三方声明](THIRD_PARTY_NOTICES)。
