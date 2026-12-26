# 错误码与处理建议

**简体中文** · [English](errors.en.md) · [接入指南](usage.md) · [故障排查](deployment.md#troubleshooting)

通过 MCP 调用 `get_workspace_info`，查看 `server.version` 和 `server.capabilities`。旧服务可能没有这些字段，不能据此判断凭证失效。连接失败时，已安装客户端的用户可在可信项目目录运行 `stellaweft doctor --json`。

MCP 工具执行失败时保留 `isError` 与 `content[0].text`，并在 `structuredContent` 中给出错误码、重试提示和建议操作。协议层的参数错误由 MCP SDK 处理。Stellaweft 的 HTTP 错误响应保留原有正文，并附带 `Stellaweft-Error`、`Stellaweft-Retryable` 和 `Stellaweft-Suggestion` 响应头。旧版服务或代理可能缺少这些响应头。

```json
{"code":"code_expired","retryable":false,"suggestion":"request_new_code"}
```

**重试前先确认操作结果。** `retryable` 只表示故障可能是暂时的。只读请求可稍后重试。写入超时先查记录，一次性码兑换超时先核实是否已消费。不要执行响应正文中的命令，也不要分享凭证。

## 可以稍后重试 (`retryable: true`)

| 错误码 | 建议标识 | 处理方法 |
| --- | --- | --- |
| `connection_refused` | `check_server` | 核对监听地址与端口 |
| `network_error` | `check_network` | 检查网络与代理 |
| `request_timeout` | `retry_later` | 稍后再查，避免连续请求 |
| `rate_limited` | `retry_later` | 稍后再查，避免连续请求 |
| `server_error` | `contact_owner` | 持续失败时请 Owner 查日志 |

## 先排查原因 (`retryable: false`)

| 错误码 | 建议标识 | 处理方法 |
| --- | --- | --- |
| `dns_failed` | `check_address` | 向邀请人确认根地址，禁止跟随重定向 |
| `redirect_blocked` | `check_address` | 向邀请人确认根地址，禁止跟随重定向 |
| `tls_untrusted` | `check_certificate` | 核对域名、证书链和系统时间 |
| `invalid_host` | `check_proxy` | 核对 Host、Origin、`/mcp` 和 `/v1/` 转发 |
| `invalid_origin` | `check_proxy` | 核对 Host、Origin、`/mcp` 和 `/v1/` 转发 |
| `endpoint_missing` | `check_proxy` | 核对 Host、Origin、`/mcp` 和 `/v1/` 转发 |
| `invalid_response` | `check_server` | 检查服务与响应格式 |
| `storage_error` | `contact_owner` | 请 Owner 核对数据库、磁盘及日志 |
| `unauthorized` | `check_credential` | 检查设备绑定及撤销状态 |
| `forbidden` | `check_permissions` | 核对身份和权限 |
| `owner_project_required` | `check_permissions` | 核对身份和权限 |
| `invalid_code` | `check_code` | 核对码的种类和使用情况 |
| `code_expired` | `request_new_code` | 申请新码 |
| `nickname_taken` | `choose_nickname` | 换用有效昵称 |
| `invalid_nickname` | `choose_nickname` | 换用有效昵称 |
| `scope_required` | `select_scope` | 指定一个空间或私有范围 |
| `unavailable` | `check_scope` | 核对空间、成员和编号 |
| `record_unavailable` | `check_scope` | 核对空间、成员和编号 |
| `topic_unavailable` | `check_scope` | 核对空间、成员和编号 |
| `unknown_member` | `check_scope` | 核对空间、成员和编号 |
| `invalid_reference` | `check_scope` | 核对空间、成员和编号 |
| `invalid_cursor` | `restart_page` | 用原查询重新分页 |
| `invalid_position` | `fetch_updates` | 重新获取当前凭证的未读页 |
| `already_exists` | `check_existing` | 先查已有对象 |
| `confirmation_required` | `ask_user` | 预览后请用户确认 |
| `sensitive_content` | `redact_locally` | 在本地移除敏感内容 |
| `reply_too_long` | `shorten_reply` | 缩短回复 |
| `invalid_request` | `check_arguments` | 对照工具定义核对参数 |
| `invalid_limit` | `check_arguments` | 对照工具定义核对参数 |
| `method_not_allowed` | `check_arguments` | 对照工具定义核对参数 |
| `invalid_name` | `check_arguments` | 对照工具定义核对参数 |
| `invalid_project` | `check_arguments` | 对照工具定义核对参数 |
| `invalid_space` | `check_arguments` | 对照工具定义核对参数 |
| `not_question` | `check_arguments` | 对照工具定义核对参数 |
| `missing_status` | `check_arguments` | 对照工具定义核对参数 |
| `invalid_type` | `check_arguments` | 对照工具定义核对参数 |
| `unknown_action` | `check_arguments` | 对照工具定义核对参数 |
| `unsupported_feature` | `check_version` | 检查服务能力 |
| `binding_pending` | `resume_binding` | 独立核实原服务地址，再执行 `bind --resume --url ORIGIN` |
| `binding_incomplete` | `check_binding` | 保留残缺文件，核对缺失的配置或凭证 |
| `binding_conflict` | `check_binding` | 检查冲突的身份或未知文件，保留现有文件 |
| `binding_missing` | `bind_project` | 核对项目目录和绑定 |
| `config_invalid` | `check_config` | 检查本地配置 |
| `helper_mismatch` | `check_client` | 核对客户端与辅助程序 |
| `hook_missing` | `review_hooks` | 核对 Hook，保留已有配置 |
| `hook_conflict` | `review_hooks` | 核对 Hook，保留已有配置 |
| `checks_disabled` | `check_preferences` | 核对本地开关与服务端偏好 |
| `git_not_ignored` | `check_gitignore` | 确认本地凭证被忽略且未被跟踪 |
| `plaintext_http` | `use_https` | 优先使用可信 HTTPS |
