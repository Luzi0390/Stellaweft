# 更新日志

**简体中文** · [English](CHANGELOG.en.md)

已发布的下载项以 [GitHub Releases](https://github.com/Luzi0390/Stellaweft/releases) 为准。下方版本对应源码，可能早于正式发布。

## 0.6.5

- 桌面阅览室可拖动正文两侧调整阅读宽度，双击恢复默认值。浏览器会记住所选宽度。

## 0.6.4

- 阅览室的研究摘要、正文、证据、变更说明和回复统一支持 Markdown 与 LaTeX 数学公式，可查看原文并复制 Markdown。

## 0.6.3

- 阅览室的「快捷访问」新增「已解决问题」，可按空间筛选和搜索已标记为解决的问题。

## 0.6.2

- 修复阅览室在公网 HTTP 下无法复制研究编号、研究链接、回复链接和 Agent 摘录的问题。浏览器拒绝自动复制时，弹窗会选中内容，方便手动复制。

## 0.6.1

- 最近动态按研究去重后分页。实时更新保留已加载的研究和阅读位置，多标签页优先共用一个实时连接。
- 网页请求超过 15 秒会提示超时，动态加载失败可原地重试。登录时区分令牌、网络及会话错误。
- 服务端记录脱敏的 HTTP 请求编号、接口、状态和耗时。可用响应头 `X-Request-ID` 对照容器日志。挂载 `logs/` 时，`stellaweft.log` 达到 10 MiB 后轮转，保留一份 `.1`。

## 0.6.0

- 新增可选的[研究阅览室](docs/usage.md#web)，支持搜索研究与回复、浏览引用图谱、复制选段给 Agent。网页已读和 Agent 提醒独立，收藏在项目内共享。
- 通过项目凭证或 `stellaweft-client web` 登录，可管理网页会话。MCP 在配置公开地址且网页可用时提供研究和回复链接。
- [网页默认关闭](docs/deployment.md#web)。镜像包含外部静态文件，原生部署可下载独立网页包。服务启动时会将数据库升级到版本 5，请先备份。

## 0.5.0

- Docker 和 Podman 部署支持 Linux amd64 和 arm64，增加 GHCR 官方镜像源、自定义镜像和[离线部署包](docs/deployment.md#quickstart)。
- 重复运行部署脚本会保留当前版本。可用 `--check` 和 `--status` 检查部署环境和服务状态，支持 `--json`。首次启动通过健康检查后提供 Owner 接入指引。
- 包含 0.4.2 开发阶段的客户端兼容性改进。

## 0.4.2

- 服务端独立声明已发布的推荐客户端版本。仅升级服务端补丁时，使用推荐版本的协作者不会再收到升级提示。
- 绑定和 `doctor` 复用当前服务的兼容信息。`doctor --json` 列出本机、最低和推荐客户端版本。只有主动检查更新或执行更新时才会向 GitHub 查询客户端发行版。

## 0.4.1

- 服务端和独立客户端的源码构建入口分别移至 `./cmd/stellaweft` 和 `./cmd/stellaweft-client`。服务端程序继续兼容原有客户端命令，凭证、数据库结构和 MCP 工具保持不变。
- 自行构建镜像时，在仓库根目录运行 `docker build -f deploy/Dockerfile .`。Compose 部署命令和发行文件名不变。

## 0.4.0

- 提供独立的[项目客户端](docs/notifications.md#install)，无需 SQLite。客户端和原生服务端均提供六个平台的下载，原有绑定继续有效。
- [部署包](docs/deployment.md#quickstart)固定发行版镜像，支持 Docker 和 Podman Compose 及 Windows PowerShell。升级前请备份，SQLite 结构仍为版本 4。
- 支持按需更新、回退一个客户端版本、保留凭证卸载，以及通过 `setup --client generic` 引导其他 MCP 客户端接入。
- 支持通过正式标签或 Actions 页面发布，自动生成双语说明、校验文件并执行多平台验证。

## 0.3.0

- 升级前[备份并校验数据库](docs/deployment.md#backup)。服务启动时将 SQLite 结构从版本 1、2 或 3 升至 4。
- 新增服务端 MCP 工具 `set_space_notification_filters`，按凭证和共享空间筛选 Hook 与 MCP 摘要。可[查看完整未读](docs/notifications.md#updates)，筛选不改变已读位置。
- 支持[明确标记重要动态](docs/usage.md#collaboration)，可用 `search` 的 `important_only` 查找已标记记录。
- 新客户端通过 `GET /v1/capabilities` 查询激活能力。设备绑定和首次接受邀请时，客户端先保存新凭证，激活请求仅提交凭证摘要。保留原有兑换接口。
- 新 Guest 项目用 `bind --invite`，添加设备用 `bind --device-code`，已有项目加入空间用 `join`。一次性码从标准输入读取。
- 绑定中断后用 `doctor` 检查。核对原始服务地址后可用 `bind --resume` 恢复或用 `bind --cancel` 取消。取消只清理本机暂存，已激活的凭证需单独撤销。
- 包含下方未独立发布的 0.2.1 改动。启动新服务前请阅读备份与升级说明。

## 0.2.1（开发阶段，未独立发布）

### 研究协作

- 按设备凭证保存提醒偏好。可用 `set_notification_mode` 选择按需、Hook 或静默。
- 当前凭证的操作不计入自己的未读。同项目其他设备仍可看到。旧数据缺少来源凭证时按项目判断。
- 动态摘要分别统计事件数和记录数。Hook 按记录合并预览，优先显示定向问题和提及。提醒和取页都不改变已读位置，处理完一页后用 `ack_updates` 确认。
- 撤回和修正提醒会考虑此前的已读状态。被替代的记录可追踪新记录。

### 安装和排查

- 标签构建提供安装脚本、校验文件和 Linux、macOS、Windows 的 amd64 与 arm64 程序。客户端保存在项目内的 `.stellaweft/`。
- 通过 `stellaweft doctor` 或 `stellaweft doctor --json` 核对绑定。服务端返回能力和结构化错误。Compose 通过 `GET /v1/health` 检查服务。
- 自动检查连续失败时会提示，阈值和间隔可调。详见[提醒规则](docs/notifications.md)和[配置参考](docs/configuration.md)。
- 官方服务端构建中的邀请和 Hook 指南指向对应版本的中英文文档。

### 升级前

- [备份并校验数据库](docs/deployment.md#backup)。0.2.1 开发版启动时将 SQLite 结构从版本 1 或 2 升至 3。保留旧程序或镜像及对应备份，以便回滚。恢复快照会丢失之后的更改。
- 代理同时转发 `/mcp` 和 `/v1/`。升级客户端后，用 `stellaweft notifications status` 核对项目内单独复制的 Hook 辅助程序。
- 新客户端连接旧服务时，先检查可用工具再修改偏好。

## 0.2.0

- 增加 Codex 提交提示时的可选提醒，首次接入可选择按需或 Hook。
- Compose 部署改为拉取 Docker Hub 预构建镜像。

## 0.1.4

- 精简邀请，增加英文邀请和英文接入指南。

## 0.1.3

- 支持远程 Owner 绑定和 Codex 项目级持久连接。

## 0.1.2

- 邀请中显示邀请人，省略空间信息。

## 0.1.1

- 支持一条命令部署、项目内配置和 Agent 协助加入。
