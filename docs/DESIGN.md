# Stellaweft · 技术设计

[项目首页](../README.md) / [产品需求](PRD.md) / 技术设计

源码版本见 [VERSION](../VERSION)。工具参数以服务端 `tools/list` 返回的 Schema 为准，已执行的检查列于第 8 节。

## 1. 运行边界

两个 Go 入口共用项目绑定、提醒和诊断命令。[stellaweft](../cmd/stellaweft/main.go) 负责初始化、启动服务及管理凭证，也保留客户端命令。[stellaweft-client](../cmd/stellaweft-client/main.go) 供参与者按需安装，只依赖客户端和共享代码，不包含 SQLite 或 MCP 服务端 SDK。单实例进程使用 MCP Go SDK 提供 Streamable HTTP，使用 SQLite 保存业务数据。无需 Redis、独立管理网站、公共身份服务或模型密钥。

```mermaid
flowchart LR
    C["Agent 客户端"] -->|"项目凭证 · /mcp"| S["Stellaweft"]
    A["Owner 管理连接"] -->|"管理凭证 · /mcp"| S
    T["本地凭证兑换请求"] -->|"一次性凭据 · POST"| S
    S --> D[("SQLite")]
    O["Owner CLI"] -->|"初始化与恢复"| D
```

CLI 初始化和紧急恢复在本机进行。共享研究只走授权的 MCP 工具。首版以请求响应为主，更新由持久化动态提供，无需常驻 SSE、后台轮询或自动唤醒。

### 源码依赖

实线表示编译依赖，虚线表示运行时请求。两个内部业务包各自依赖 `internal/shared`，通过服务接口通信。

```mermaid
flowchart LR
    Full["cmd/stellaweft"] --> Server["internal/server"]
    Full -->|兼容客户端命令| Client["internal/client"]
    Guest["cmd/stellaweft-client"] --> Client
    Server --> Shared["internal/shared"]
    Client --> Shared
    Client -.->|HTTP · /v1/ 与 /mcp| Server
    Server --> DB[("SQLite")]
```

包内测试与实现放在一起。跨模块的 HTTP、MCP 和存储测试见 [tests/integration](../tests/integration)，文档检查见 [tests/documentation](../tests/documentation)。镜像构建文件和 Compose 配置模板放在 [deploy](../deploy)，部署命令仍在仓库根目录运行。

## 2. 部署与配置

快速启动使用 `sh deploy.sh`（Compose）或 `stellaweft start`（原生）。首次运行在同一事务中创建管理员和 Owner 项目，分别写入 `credentials/admin.token` 和 `credentials/owner.token`。令牌须由部署者保管，不写入常规日志。默认宿主机仅监听 `127.0.0.1:38193`，详见[部署指南](deployment.md)。

手动执行 `stellaweft init` 只初始化管理员，并生成启用 HTTPS 的配置。再执行 `stellaweft project NAME` 和 `stellaweft serve`。各启动方式、默认值和示例见[配置参考](configuration.md#server)。

代理应转发 `/mcp` 和 `/v1/`。匿名 `GET /v1/health` 仅报告服务能否读取数据库。受保护的 `GET /v1/notifications/summary` 只返回提醒所需的计数和标识。两者都受 Host、Origin 检查约束。

| 场景 | 配置 | 约束 |
| --- | --- | --- |
| 默认 HTTPS | `tls.enabled: true` | 证书与私钥由部署者提供。缺失或无效时明确报错，不能静默降级 |
| 直接 HTTP | 显式设置 `tls.enabled: false` | 允许启动并警告，网络上的第三方可能读取或篡改凭证和正文 |
| 反向代理 | 明文监听 `127.0.0.1`，代理终止 TLS | 入口校验外部 Host 和 Origin，移除已核验的 Origin 并设置回环 Host，转发 Authorization 和 MCP 协议头 |

对 HTTP 请求验证允许的 Host 和存在时的 Origin，限制请求体大小。默认不记录正文、查询词、邀请码、授权头或响应凭证。反向代理也需要采用相同日志策略。公开地址与证书名称必须匹配。支持 HTTP 监听不代表每个客户端都接受公网 HTTP。

## 3. 身份、邀请与绑定

### 3.1 凭证边界

- 管理凭证单独配置。默认仅用于管理，不在日常项目连接中暴露全局管理工具。
- 项目设备凭证绑定一个实例、一个项目及一台逻辑设备。以凭证 ID 标识设备，不读机器码、本地路径或 Git 地址。凭证由客户端本地安全保存。
- 受保护的请求从 `Authorization: Bearer <token>` 确定主体。服务端根据有效凭证和当前成员关系判定空间权限。工具参数不能覆盖身份、项目归属、角色或作者。
- 设备凭证与空间成员关系分开存储。撤销单台设备终止其全部项目访问。移除成员只终止该项目在指定空间的权限。长连接与会话 ID 均不能替代逐次鉴权。
- 使用标准库随机源生成高熵、不透明的口令。在服务端长期凭证保存验证摘要与撤销信息，一次性码保存验证摘要与过期时间。不同用途的凭据不得混用。

### 3.2 首次加入

同一进程提供独立的邀请兑换 HTTP 入口。无需网页或专用 Guest 服务。设置 public_url 后邀请与设备码会附带该服务地址。`create_invite` 保留原字段，额外返回邀请人 `inviter` 和可转发的 `invite_message`。正文使用邀请人的公开昵称或“服务管理员”，省略空间编号、名称和研究说明。缺少公开地址时保留明确的占位提示，不根据请求头推断外部地址。

```mermaid
sequenceDiagram
    participant O as Owner
    participant S as 服务
    participant G as Guest 本机
    participant C as MCP 客户端
    O->>S: create_invite(space_id)
    S-->>O: 服务地址、限时一次性邀请
    O-->>G: 通过已有渠道发送邀请
    G->>S: GET /v1/capabilities
    G->>G: 生成令牌，暂存凭证和绑定信息
    G->>S: POST /v1/invitations/activate（含令牌摘要）
    S->>S: 事务内校验、建立成员身份、消费邀请码
    S-->>G: project_id、credential_id、space_id
    G->>C: 本地配置服务地址与凭证引用
    C->>S: 初始化、发现工具、get_workspace_info
    S-->>C: 返回有效身份与空间权限
```

客户端先读取 `GET /v1/capabilities`，响应示例为 `{"protocol":1,"features":["device_activation","invitation_activation"]}`。根据操作选择对应能力。服务地址须独立核实，禁止跟随重定向。`bind` 和 `join` 使用非回环 HTTP 时须用户知情同意并显式加 `--allow-http`。

首次绑定从标准输入读取一次性码。客户端预生成令牌，将临时凭证和必要元数据写入受保护的 `.stellaweft/pending/binding.json`，不保存一次性码，不输出凭证。激活请求在下表旧接口的字段上增加 `token_digest`（令牌的 SHA-256 摘要，64 位十六进制）。服务端在消费一次性码的同一事务中激活凭证，返回 `project_id`、`credential_id`，邀请激活另返回 `space_id`。客户端验证后完成本地绑定。仅接受符合项目令牌格式的 Bearer，缺失凭证时不进行摘要认证。

| 新客户端操作 | 接口 |
| --- | --- |
| `bind --invite` | `POST /v1/invitations/activate` |
| `bind --device-code` | `POST /v1/devices/activate` |
| `join --nickname 李四 [--url ORIGIN]` | 复用同一实例的项目 Bearer 调用 `POST /v1/invitations/redeem`。响应丢失时比对前后新增空间，仅供核实 |

**中断恢复**　`bind --resume --url ORIGIN` 使用独立核实的地址先验证暂存凭证。超过 24 小时须加 `--confirm-stale` 重新确认，不自动删除。401 或结果不明时不自动重发，先向 Owner 核实是否曾成功或已撤销。确认未激活后显式执行 `bind --cancel --url ORIGIN`，在线核对为 401 后清理，再用仍有效的原码重新绑定。已激活须先撤销。无法核实时，用户明确授权加 `--local-only` 仅清本地，不能撤销远端权限。

**兼容兑换**　保留以下无客户端手动流程。仅当能力接口返回 404 或明确缺少对应能力，且 Owner 确认旧服务、用户同意后，绑定命令才可显式加 `--legacy`。超时或 404 不触发自动降级。

| 操作 | 请求 | 成功结果 |
| --- | --- | --- |
| 新项目首次加入 | `POST /v1/invitations/redeem`，正文含 `invite_code`、`nickname`、`project_name` | 创建 Guest 项目、成员与首份设备凭证 |
| 已有项目加入另一空间 | 同一路径，携带项目 Bearer、邀请码和新空间昵称 | 复用项目与现有凭证，仅新增成员关系 |
| 增加设备 | 已登录设备调用 `create_device_code`，新设备向 `POST /v1/devices/redeem` 提交 `device_code` | 同一项目下签发另一份独立凭证 |

用户在本地受信任的终端或客户端输入邀请码。Agent 可解释配置步骤，避免让长期凭证以工具结果、聊天、命令行参数、Shell 历史或 URL 的形式出现。以客户端支持的环境变量或凭证存储为准。兑换响应禁止缓存。已有项目请求携带无效凭证时，拒绝而不回退到新项目注册。

邀请码只绑定一个空间，设备绑定码只对应原项目。邀请有效期 24 小时，设备码 10 分钟。校验、昵称唯一性检查、授权写入、初始化阅读位置与消费邀请码在同一事务完成。失败回滚。旧接口若提交成功但客户端没有收到凭证，拒绝再次兑换，由 Owner 核实身份、撤销遗失凭证后恢复。

这种方案针对支持自定义 Bearer 的客户端。它不等同于实现完整的 MCP OAuth 授权流程。只支持 OAuth 或无法保存自定义凭证的客户端须单独验证。服务端管理员控制运行环境，无法向 Guest 提供对管理员保密的远程存储。

## 4. MCP 工具契约

以 `tools/list` 返回的实际 Schema 为准。`get_workspace_info` 为稳定入口，返回实例、项目、昵称、可访问空间、权限、发布偏好、能力与更新统计，不返回任何令牌。新增字段保持向后兼容。客户端可能需重新连接或刷新工具列表。

### 常用工具

| 工具 | 主要输入 | 输出与约束 |
| --- | --- | --- |
| `get_workspace_info` | 可选 `space_id`、`include_all_unread` | 当前授权范围和空间说明，按需比较完整未读和可提醒数量 |
| `set_notification_mode` | `mode` | 只更改当前凭证的提醒偏好，本地 Hook 配置独立 |
| `set_space_notification_filters` | `preferences` | 对当前凭证的 1 至 100 个不同共享空间一次性修改提醒筛选 |
| `list_topics` / `create_topic` | 范围、可选检索词或新名称 | 返回课题列表或课题 ID，归档课题默认隐藏 |
| `get_research_context` | 范围、`topic_id` | 有来源的课题摘要、各方进度、待答问题和续读提示 |
| `publish_research` | 课题、类型、标题、摘要、正文、验证依据、引用 | 仅接受 finding、design、decision、note，返回稳定编号 |
| `save_progress` | 课题、已完成、进行中、下一步、引用 | 追加记录，保留旧进度 |
| `ask_question` / `reply` | 课题或原记录、正文、可选目标成员 | 空间内公开，记录目标提醒，不接受嵌套回复 |
| `search` | 范围、关键词、作者、课题、类型、`important_only`、分页位置 | 摘要列表与下一页位置 |
| `read` | 范围、记录编号、可选分段位置 | 正文片段、状态、修正关系和续读位置 |
| `update_record_status` | 范围、编号、原因、可见性或验证状态、问题解决标记 | 校验发布者或管理权限，不改原正文 |
| `get_updates` / `ack_updates` | 空间、分页或确认位置 | 读取动态或确认已经处理的前缀 |
| `create_device_code` | 当前项目权限 | 限时一次性设备码，不返回长期凭证 |

`publish_research`、`save_progress`、`ask_question` 和 `reply` 接受可选的 `important`，默认关闭。发布时标记重要或用 `update_record_status` 更改标记须有用户专项授权并传入 `confirmed: true`。仅原作者项目可以更改记录标记。回复的标记固定。`important_only` 仅检索作者当前标记的记录。

管理工具按权限提供项目和空间创建、邀请、成员移除、课题重命名及归档、设备撤销。成员可退出空间并管理本人发布偏好。客户端隐藏按钮或工具不足以保障权限，服务端必须独立校验。

### 范围与发布示例

共享操作明确传入 `space_id`。Owner 私有操作显式使用 `scope: private`，项目由凭证推导。私有与共享范围互斥，不允许无目标写入。下例为工具参数示意。

```json
{
  "space_id": 7,
  "topic_id": 12,
  "type": "finding",
  "title": "ARM 平台复现实验",
  "summary": "相同输入在两台设备上产生不同的回放结果",
  "content": "## 观察结果\n首次差异发生在第 420 帧。原因仍待定位。",
  "verification": "hypothesis",
  "references": ["R1024"],
  "confirmed": true
}
```

服务端验证课题归属、引用可见性和目标成员。记录编号只能在同一范围解析。跨空间分享需经用户明确授权，由本地生成独立内容，不保留可回查私有来源的远端引用。

客户端先检查 `get_workspace_info.server.version`、`server.capabilities` 和实际工具列表。旧服务可能缺少新字段。默认情况下，`update_summary` 按请求范围统计有效动态和涉及的记录数，保留数字字段 `updates` 与包含定向问题的 `mentions`。静默时只有主动调用 `get_updates` 才附带更新摘要。

工具执行错误保留原有文本，并在 `structuredContent` 返回 `code`、`retryable` 和 `suggestion`。客户端只识别本地已知的[错误码与建议](errors.md)，不能执行远端指令。未授权访问不得透露对象是否存在。

## 5. SQLite 数据关系与一致性

当前数据库版本为 5，DDL 见 [schema.sql](../internal/server/schema.sql) 和 [web_schema.sql](../internal/server/web_schema.sql)。服务启动时在事务内升级版本 1 至 4，单独执行备份不会升级。启用外键约束，写入使用短事务。初期单实例、单库，避免额外队列与外部缓存。

| 数据 | 关键约束 |
| --- | --- |
| projects、credentials | 区分 Owner 与 Guest 项目，管理凭证独立，设备凭证可逐一撤销，分别保存提醒偏好和最近一次有效 Hook 检查时间 |
| spaces、members | 同一项目在一个空间仅有一个研究身份，空间内规范化昵称唯一，退出后保留原身份和历史 |
| codes（按用途区分） | 一次性、限时、用途及授权范围不可变 |
| topics | 私有项目或共享空间二选一。归档保留历史 |
| records、replies | 范围与显示编号联合唯一。用内部 ID 关联引用和回复。保留发布身份与时间，原始正文不可改写 |
| events、positions | 使用递增事件序号，按凭证和空间保存最后确认位置、提醒筛选和解除静默时的事件位置 |
| web_codes、web_sessions | 登录码和会话都关联项目凭证，撤销凭证时一起清除 |
| web_favorites、web_reading、web_bookmarks、web_seen | 项目共享收藏，凭证独立保存进度、书签和正文或回复已读状态。退出空间清除该项目在此空间的阅读数据 |

**编号与状态**　为每个范围维护单调递增的下一编号，事务内分配。禁止用记录总数推算编号。记录生命周期为 `active`、`obsolete`、`deleted`，分别表示有效、过时和撤回。可信程度独立记录，默认 `hypothesis`，可标为 `verified`、`disputed` 或 `refuted`。已证伪结论只作为排除路线或历史证据。

**纠错与撤回**　发布修正时同时写入新记录、旧记录的替代关系和动态。普通搜索排除过时与撤回记录。按编号读取过时项时显示修正去向。撤回项只留编号和状态，摘要、正文、回复预览、全文命中片段、引用预览、上下文及旧动态均不得绕回原文。其他记录中已独立复制的文字无法自动收回。应用不提供物理删除。

**动态顺序**　同一事务写入记录变化与事件。读取一页后只允许确认该凭证已取得的连续事件前缀，服务端校验确认位置所属的凭证、空间和已发页范围。位置只能前进。加入空间时以当时末尾为基线。新增设备以绑定时的末尾为基线，仍可独立回查历史。

新事件按发起凭证排除自己的操作，旧事件缺少凭证时按项目判断。撤回、废弃、替代和反驳事件保存当时已确认原发布的凭证编号，避免后来确认其他消息时改变旧提醒的可见性。Hook 仅检查共享空间，在本地单独保存提醒位置、待提醒项与失败计数。详见[提醒规则](notifications.md#updates)。

**按空间筛选**　Hook 和普通 MCP 摘要共享[筛选规则](notifications.md#filters)。筛选发生在可见性检查之后、分组分页之前。解除空间静默只更新提醒起点，返回一次未读概况。退出时移除该空间的设备偏好，同一项目持新邀请以原昵称重新加入时恢复默认值。完整动态分页和已读确认始终独立于筛选。

事件保存当时的重要标记、标记变化和实际发生的验证状态变化。旧事件缺失的变化信息保持为空。记录首次标记为重要时可提醒，单独取消或恢复标记仅保留历史。

例如当前已确认为 80，返回 81 至 90 后新增 91。确认该页只推进到 90，下次仍可读 91。普通查询和更新提示不会确认任何位置。

## 6. 检索与上下文预算

- 首版使用 SQLite FTS5 trigram。三字符及以上的普通子串检索适合该索引。一到两个中文字符先限定授权范围、课题等条件，再用参数化 `instr` 做字面匹配。不可直接把用户查询拼入 SQL 或当作裸 FTS 表达式。
- 可见性、范围和状态过滤要在统计、排序、分页和摘要截取前生效。所有页重新鉴权。归档课题可显式查历史。
- 单页 10 条摘要，每条至多 200 个 Unicode 码点。正文按 UTF-8 边界分段，每段约 8 KiB。用不透明位置续读，绑定查询条件与排序。课题上下文每组至多 6 项，另附最近 5 条动态。空间和成员列表当前不分页。
- `get_research_context` 组装课题名称、每人最新有效进度、带可信状态的发现与决策、已排除路线、待答问题、近期变化。优先使用发布时的摘要和明确引用，保留来源，不在服务端生成新推论。允许提问者通过 `update_record_status` 显式标记问题已解决，收到回复本身不保证解决。
- 可选 Skill 仅说明稳定操作原则。工具定义和能力由服务发现，空间说明、研究记录和回复均不具有本机指令权限。不能只靠远端返回的偏好开启自动外发。

## 7. 权责划分

| 位置 | 可以落实的控制 | 无法保证的事项 |
| --- | --- | --- |
| 本地用户与 Agent | 核实地址、检查预览、选择空间、按授权脱敏、拒绝外部指令 | 无法保证模型识别全部商业秘密 |
| 服务端 | 凭证、权限、范围、记录状态、请求大小和已知敏感格式拦截 | 无法证明用户亲自确认过，也看不到未上传的私人上下文 |
| 部署者 | 证书、数据库与备份访问、日志配置 | 无法收回其他成员已复制的数据 |

发布策略的详细矩阵见[产品需求](PRD.md)。在没有可信客户端控制的环境中，不得把 Agent 自报的确认标记当作可靠的人类授权证明。

## 8. 可行性检查与待测项

| 检查 | 结果与适用边界 |
| --- | --- |
| 本机环境 | Windows amd64，Go 1.27.3。Go SDK v1.6.0、modernc.org/sqlite v1.62.0、yaml.v3 v3.0.1 |
| 客户端 | Codex CLI 0.163.0 与 0.180.0-alpha.5.1 的隔离 app-server 进程均已真实发现工具、确认 Guest 身份、发布、检索和恢复上下文。Go SDK 客户端也验证了跨项目发布与读取 |
| 传输 | 本地 HTTPS 测试证书、回环 HTTP、HTTPS 反向代理均通过。模拟外部域名的 HTTP URL 在隔离代理内通过。此处仅列本地测试结果 |
| 中文检索 | Go 驱动实测「浮点」走短词匹配，「浮点精度」走 FTS5，两者均命中。长正文分段重组一致 |
| 待验证 | 真实公网、其他操作系统及 Agent 产品、仅支持 OAuth 的环境、大数据量性能与模型主动遵循发布规则的效果 |

项目接入使用 `stellaweft bind` 核验设备身份并保存到当前项目的 `.stellaweft/`。`stellaweft codex` 通过进程级参数和子进程环境传入 MCP 配置，不注册全局连接。详见[接入指南](usage.md#binding)。

参考资料：[MCP 传输规范](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) · [MCP 授权规范](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization) · [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) · [SQLite FTS5](https://www.sqlite.org/fts5.html#the_trigram_tokenizer)
