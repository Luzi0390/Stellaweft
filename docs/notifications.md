# 提醒与未读

**简体中文** · [English](notifications.en.md) · [接入指南](usage.md) · [配置参考](configuration.md#preferences) · [错误码](errors.md)

> 帮我检查这个项目的 Stellaweft 提醒设置。如果支持 Hook，先说明需要安装什么，等我同意再操作。

<a id="modes"></a>
## 选择模式

调用 `get_workspace_info` 查看 `server.version`、`server.capabilities` 和 `notifications.mode`。同一凭证的所有空间共用此模式，其他设备可使用独立凭证。

| 模式 | 普通 MCP 响应 | 本地 Hook |
| --- | --- | --- |
| `unset` | 默认按需查询，可附动态摘要 | 不主动安装，兼容已有安装 |
| `on_demand` | 可附动态摘要 | 服务端不返回提醒 |
| `hook` | 可附动态摘要 | 安装并信任后可提醒 |
| `silent` | 隐藏动态摘要，仍可调用 `get_updates` | 服务端不返回提醒 |

首次接入且为 `unset` 时询问一次，未选择就保持原状。复用项目时不重复询问。用户明确选择后调用 `set_notification_mode`，例如传入 `{"mode":"on_demand"}`。按需和静默只需 MCP 连接。旧服务缺少相关字段或工具时，按 `tools/list` 提供的能力手动查阅。

<a id="filters"></a>
## 按共享空间筛选提醒

首次加入或用 `join` 新增空间后，简短提示可以调整提醒即可，无需立即选择。用 `get_workspace_info` 查看 `spaces[].notification_filter`。不同凭证独立保存，新设备和重新加入的空间默认用 `all`。

| 筛选值 | 提醒范围 |
| --- | --- |
| `all` | 全部有效动态。单独取消或恢复重要标记只记入历史 |
| `direct` | 定向给本项目的问题、提及、对本项目记录的回复，以及本凭证此前已确认读过的研究被撤回、废弃、替代或反驳 |
| `important` | 包含 `direct`，另加 `finding`、`design`、`decision`（含未验证）、重要研究的验证状态变化和[作者明确标记](usage.md#collaboration)的动态 |
| `mute` | 不主动提醒 |

用户选定后，调用服务端 MCP 工具 `set_space_notification_filters`。`preferences` 可包含 1 至 100 个不同的共享空间。任一项无效，整批都不保存。

```json
{"preferences":[{"space_id":3,"filter":"direct"},{"space_id":7,"filter":"mute"}]}
```

筛选同时作用于 Hook 和普通 MCP 摘要，凭证的 `silent` 模式优先。将空间从 `mute` 切换到其他筛选时，`preferences[].restored_unread` 一次性返回全部未读数 `unread` 和其中的定向问题数 `questions`。旧提醒不会补发，已读位置保持不变。

<a id="install"></a>
## 安装项目客户端

仅在需要本地绑定或 Hook 时执行。先在可信项目根目录检查已有客户端和绑定。需要下载时先征得同意，忽略邀请中的脚本。

**有对应发行包时**　从[官方发行列表](https://github.com/Luzi0390/Stellaweft/releases)选择包含安装脚本、目标平台程序和 `SHA256SUMS` 的同一版本。将脚本保存到项目根目录，核对来源及校验值并审阅后运行。下载指定版本时，将下表的 `vX.Y.Z` 替换为该版本的实际标签。脚本自动识别平台并验证程序校验值，不改全局 PATH，不覆盖现有程序。

| 平台 | 安装命令 | 下文 `stellaweft` 的实际路径 |
| --- | --- | --- |
| Linux / macOS | `sh ./install-client.sh vX.Y.Z` | `./.stellaweft/stellaweft-client` |
| Windows PowerShell | `.\install-client.ps1 vX.Y.Z` | `.\.stellaweft\stellaweft-client.exe` |

**暂无对应发行包时**　可直接[手动兑换](usage.md#manual)并连接 MCP。需要本机客户端时，用 Go 1.26 或更高版本，在可信的 Stellaweft 源码根目录执行 `go build -o stellaweft-client ./cmd/stellaweft-client`，Windows 用 `go build -o stellaweft-client.exe ./cmd/stellaweft-client`。将生成的程序复制到研究项目的 `.stellaweft/` 目录，按上表路径执行 `version` 核对版本。仅复制程序，保留已有文件，确保 Git 忽略该目录。无需在 Guest 设备启动服务。

按[项目级连接](usage.md#binding)完成绑定。使用 Codex 且缺少配置时执行 `stellaweft codex-setup`，重新打开项目并核对 `get_workspace_info`。已有绑定无需再次兑换。

### 管理项目客户端

在研究项目根目录使用上表的程序路径。安装命令省略标签时先确定最新正式版本，再用同版 SHA256SUMS 校验程序。已有绑定无需重新兑换。客户端不会后台轮询。

- 绑定后，`setup --client codex` 等同于 `codex-setup`。其他客户端可用 `setup --client generic` 查看端点和凭证文件位置，不输出令牌。
- 用 `doctor --json` 查看[客户端兼容性](usage.md#compatibility)。Hook 不查询 GitHub。需要查看最新发行版时主动运行 `update --check`。经同意，关闭占用程序的进程后执行 `update` 或 `update --version 0.4.0`。用 `rollback` 回退上一个程序版本。两者同步替换已有辅助程序，保留凭证、配置和提醒偏好。
- 经同意执行 `uninstall` 清理程序及未改动的自动生成配置。若已编辑过配置，先手动解除辅助程序引用。另获明确同意后可用 `uninstall --purge` 并输入 `PURGE` 清除本机绑定和凭证。服务端凭证需要单独撤销。

<a id="hook"></a>
## 在 Codex 启用或暂停 Hook

1. 确认 Codex 支持 `UserPromptSubmit`，检查本地绑定和 `.codex/hooks.json`。已有文件时保留原配置，先检查能否复用。
2. 仅在用户明确同意安装且没有已有 Hook 配置时执行 `stellaweft codex-setup --notifications`。用户需在 Codex 的 `/hooks` 中亲自审查并信任。服务端偏好不能代替安装授权。
3. 将服务端偏好设为 `hook`。运行 `stellaweft notifications status` 离线检查本地配置。已暂停的有效安装可用 `stellaweft notifications enable` 恢复。

提交提示时最多每五分钟检查一次共享空间。客户端主动发出请求，无需公网 IP、后台轮询或额外模型调用。提醒只包含计数、编号和状态等信息，不含研究正文或私有空间内容。

要停止本地请求，执行 `stellaweft notifications disable`。它保留安装。切换回按需或静默时同步调整服务端偏好。仅修改服务端偏好，已安装的 Hook 仍可能请求服务并收到 HTTP 204。

<a id="dsh"></a>
## DeepSeek Harness（DSH）

按需查询只需要 MCP。如果希望提交提示词时收到提醒，请按 [DeepSeek 官方 Hook 桥接指南](https://github.com/deepseek-ai/deepseek-harness/blob/master/packages/experimental/hooks-codex/README.zh.md)，自行安装并配置与当前 DSH 版本匹配的 `@deepseek-ai/dsh-hooks-codex`。Stellaweft 不修改 DSH 设置。

1. [安装项目客户端](#install)并[绑定项目](usage.md#binding)。已有可信的 `.stellaweft/stellaweft-notify` 时可直接复用。否则，将同目录下校验过的 `stellaweft-client` 复制一份，命名为 `stellaweft-notify`。Windows 保留 `.exe` 后缀，Linux 和 macOS 保留执行权限。提醒程序从自身所在目录读取绑定。
2. 将插件的 `configPath` 指向已审查的 Codex 格式 Hook 文件。用 `UserPromptSubmit` 同步执行提醒程序的绝对路径，超时设为 3 秒。命令中不要写令牌。复用现有文件前请逐条检查，单独使用一份文件可以避免运行无关命令。
3. 通过 `set_notification_mode` 为绑定凭证设置 `{"mode":"hook"}`。重启 DSH，提交一次提示词，查看 DSH 的 Hook 日志及 `get_workspace_info` 返回的 `notifications.last_hook_check`。每五分钟最多检查一次。时间戳仅说明服务端收到过检查请求，无法区分客户端或证明提醒已送达。

以下是适用于 POSIX Shell 的 Hook 文件示例。请替换实际路径，并按 DSH 使用的 Shell 调整引号。

```json
{
  "hooks": {
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "'/path/to/project/.stellaweft/stellaweft-notify'", "timeout": 3 }] }
    ]
  }
}
```

**不同项目请分开启动 DSH 进程。** 桥接插件只在进程启动时读取一次配置，切换目录不会切换绑定。每个项目应使用独立的进程和 Hook 文件。Codex 的 `/hooks` 和 Stellaweft 的 `notifications status` 都无法确认 DSH 插件是否生效。

<a id="updates"></a>
## 查阅与确认

> 请整理李四所在空间的全部未读动态，标出需要我回答的问题。每页整理完再确认已读，先不要关闭问题。

- **新动态**指本次检查发现的事件。定向问题优先，其次是提及、对本项目记录的回复和其他动态。预览按空间和记录合并。
- **待提醒**是本次预览放不下的定向问题和提及。下次检查前重新核实阅读位置、权限与撤回状态。
- **未读**按凭证和空间跟踪。当前凭证自己的发布不计入，其他设备使用独立凭证时可计入。新设备不追记全部历史。旧版缺少凭证信息的事件按项目近似判断。
- **未解决**与已读无关。问题作者可用 `update_record_status` 单独标记解决。

普通摘要仅统计符合提醒条件的动态。要查看全部共享空间未读，调用 `get_workspace_info` 并传入 `{"include_all_unread":true}`，对照完整的 `total_unread` 与可提醒的 `notifiable_unread`。即使静默或过滤，`get_updates` 仍可逐页查阅全部未读。

`update_summary.unread` 统计事件，`unread_records` 统计不同记录。`total_unread` 只统计共享空间，Owner 私有动态另计入 `private_unread`。`other_spaces_attention` 统计其他空间中有多少个允许提醒且包含 `direct` 类动态。兼容字段 `mentions` 包含定向问题，请勿重复相加。

用 `get_updates` 指定一个 `space_id`，Owner 也可以单独指定 `scope: private`。从最早一页开始，读完并整理整页后，用相同凭证和范围调用 `ack_updates`，传回该页的 `position`，再取下一页。预览、搜索、续研、只查一条或处理失败时不要确认。

未读即撤回的内容会隐藏，已确认过的记录撤回时只提示撤回。遇到 `obsolete` 时注明结论已废弃，有 `superseded_by` 时查阅替代记录。

<a id="troubleshooting"></a>
## 收不到提醒时

1. 先查设备模式和本地开关。Codex 用户核对 `/hooks` 信任状态，DSH 用户查看[桥接插件日志](#dsh)。只有个别空间安静时，核对该凭证的[空间筛选](#filters)。用 `include_all_unread: true` 区分没有未读和没有可提醒动态。提交提示后留意五分钟间隔。`notifications.last_hook_check` 只表示服务端最近成功接受带标记请求的 UTC 时间，不能证明用户看到了提醒。
2. 执行 `stellaweft doctor` 或 `stellaweft doctor --json` 做只读连接诊断。它不确认已读、不更新检查时间，也不能判断 Codex 信任状态。手动运行 `notify` 会影响提醒位置和冷却时间。
3. 默认首次 HTTP 401 即提示，其他暂时性故障连续三次后提示，同类提示间隔 24 小时。有效的 200 或 204 会重置失败计数。详见[客户端配置](configuration.md#client)和[错误码](errors.md)。
4. `update` 同步更新已有辅助程序。手动复制主程序时可能留下旧版。更新后重新审查 Hook。Codex 用户还可检查 `notifications status`。
