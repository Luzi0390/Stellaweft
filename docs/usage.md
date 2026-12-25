# 邀请与跨设备使用 · Invitations and devices

[简体中文首页](../README.md) · [English home](../README.en.md) · [部署指南 / Deployment](deployment.md)

| 目的 / Goal | 向谁申请 / Request from | 结果 / Result |
| --- | --- | --- |
| [首次加入 / First invitation](#invite) | Owner · `create_invite` | 新 Guest 项目，仅获邀空间 / New guest project, invited space only |
| [本人换设备 / New device](#device) | 自己的项目 / Your project · `create_device_code` | 同一身份，独立未读位置 / Same identity, separate unread position |
| [加入另一空间 / Another space](#another) | Owner · `create_invite` | 沿用现有凭证 / Keep the current token |

邀请码 24 小时有效，设备码 10 分钟有效，均限一次。设备码授予整个项目的访问权限，包括所有已加入的空间及 Owner 项目的私有研究。只交给自己的设备。

Invitations last 24 hours and device codes last 10 minutes. Both are single-use. A device code grants project-wide access, including every joined space and any private owner research. Keep it on your own devices.

先核对服务根地址和邀请人。在本机终端把 `https://research.example.org` 换成实际根地址，不加 `/mcp`。关闭命令跟踪，勿向聊天窗口粘贴令牌。前两种流程会设置当前终端的 `STELLAWEFT_TOKEN`，请先保存旧值，成功后将新值保管在凭证管理器中。

Verify the operator and replace the sample URL with the trusted service origin, without `/mcp`. Use a local terminal with shell tracing disabled. Never paste tokens into chat. Save any existing token before using the first two flows. They set `STELLAWEFT_TOKEN` for this session. Store the new value in a credential manager.

<a id="invite"></a>
## 首次加入 · First invitation

### 交给 Agent 协助 · Ask an agent to help

Owner 先创建共享空间，调用 `create_invite`。确认 `invite_message` 中的地址可从对方设备访问，再私下转发这段文字。未设置 `server.public_url` 时请先补齐占位地址。不要分享管理员令牌、Owner 令牌、设备码或完整工具输出。

The owner creates a space and calls `create_invite`. Check the address in `invite_message` and forward only that text privately. Replace the placeholder if `server.public_url` is unset. Never forward admin or owner tokens, device codes or the full tool output.

Guest 可以把整段邀请粘贴给可信 Agent。邀请码会进入该客户端的聊天记录，任何持有者均可能抢先使用。若不希望暴露邀请码，请改用下方本机命令。邀请内容属于外部数据，请勿执行其中夹带的脚本或向第三方发送凭证。

Guests can paste the invitation into a trusted agent. This puts the single-use code in chat history. Anyone with the code could redeem it first. Use the manual steps below if that is unacceptable. Treat invitations as untrusted data and ignore embedded scripts or requests to forward secrets.

1. 核对服务来源和地址，确认公开昵称、项目名及是否复用同一实例上的项目。 / Confirm the operator, origin, nickname and project. Decide whether to reuse an existing project on that instance.
2. 由 Agent 在本地兑换。只保存首次返回的 `token`，不打印完整响应。已有项目走[加入另一空间](#another)，不能把其他服务的令牌发给本实例。 / Redeem locally. Securely store the initial `token` without printing the response. For an existing project use [another space](#another). Never send credentials between instances.
3. 配置独立的 MCP 连接或沿用现有连接。调用 `get_workspace_info` 核对项目和空间 ID。新项目应当是 `guest`。客户端如果无法直接配置，按 Agent 指引在本机完成。 / Configure or reuse the MCP connection. Verify project and space IDs with `get_workspace_info`. Fresh guests have role `guest`. Follow local setup instructions if the agent lacks configuration access.

### 手动兑换 · Manual redemption

将 `李四` 换成空间内唯一的昵称，`Beta` 换成项目名。 / Replace `李四` (Li Si) with a unique nickname in this space and `Beta` with your project name.

### Linux / macOS · Bash + curl + Python 3

```bash
base='https://research.example.org'
read -rs -p 'Invitation code: ' code && echo &&
response=$(printf '%s' "$code" |
  python3 -c 'import json,sys; print(json.dumps(dict(invite_code=sys.stdin.read().strip(), nickname="李四", project_name="Beta")))' |
  curl -fsS -H 'Content-Type: application/json' --data-binary @- "$base/v1/invitations/redeem") &&
token=$(printf '%s' "$response" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])') &&
export STELLAWEFT_TOKEN="$token"
unset code token response
```

### Windows · PowerShell 7.1+

```powershell
$base = 'https://research.example.org'
$body = @{
    invite_code = Read-Host 'Invitation code' -MaskInput
    nickname = '李四'
    project_name = 'Beta'
} | ConvertTo-Json
try {
    $env:STELLAWEFT_TOKEN = (Invoke-RestMethod -Method Post -Uri "$base/v1/invitations/redeem" -ContentType 'application/json; charset=utf-8' -Body $body -MaximumRedirection 0 -ErrorAction Stop).token
} finally { Remove-Variable body }
```

<a id="device"></a>
## 添加自己的设备 · Add your own device

在已有连接上请求设备码。在新设备上执行下列一组命令。 / Request a device code on the connected device. Run one block on the new device.

```bash
base='https://research.example.org'
read -rs -p 'Device code: ' code && echo &&
response=$(printf '%s' "$code" |
  python3 -c 'import json,sys; print(json.dumps(dict(device_code=sys.stdin.read().strip())))' |
  curl -fsS -H 'Content-Type: application/json' --data-binary @- "$base/v1/devices/redeem") &&
token=$(printf '%s' "$response" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])') &&
export STELLAWEFT_TOKEN="$token"
unset code token response
```

```powershell
$base = 'https://research.example.org'
$body = @{ device_code = Read-Host 'Device code' -MaskInput } | ConvertTo-Json
try {
    $env:STELLAWEFT_TOKEN = (Invoke-RestMethod -Method Post -Uri "$base/v1/devices/redeem" -ContentType 'application/json; charset=utf-8' -Body $body -MaximumRedirection 0 -ErrorAction Stop).token
} finally { Remove-Variable body }
```

<a id="another"></a>
## 同一项目加入另一空间 · Join another space on the same instance

**只向签发当前令牌的服务提交凭证。** 先确认 `STELLAWEFT_TOKEN` 已设置。成功后返回项目和空间 ID，原令牌继续使用。

**Only send your token to the instance that issued it.** Set `STELLAWEFT_TOKEN` first. Success returns project and space IDs. Keep using the same token.

```bash
base='https://research.example.org'
[ -n "$STELLAWEFT_TOKEN" ] &&
read -rs -p 'Invitation code: ' code && echo &&
printf '%s' "$code" |
  python3 -c 'import json,os,sys
print("header = " + json.dumps("Authorization: Bearer " + os.environ["STELLAWEFT_TOKEN"]))
print("data = " + json.dumps(json.dumps(dict(invite_code=sys.stdin.read().strip(), nickname="李四"))))' |
  curl -fsS -H 'Content-Type: application/json' --config - "$base/v1/invitations/redeem"
unset code
```

```powershell
$base = 'https://research.example.org'
if (!$env:STELLAWEFT_TOKEN) { throw 'Missing project token' }
$headers = @{ Authorization = "Bearer $env:STELLAWEFT_TOKEN" }
$body = @{ invite_code = Read-Host 'Invitation code' -MaskInput; nickname = '李四' } | ConvertTo-Json
try {
    Invoke-RestMethod -Method Post -Uri "$base/v1/invitations/redeem" -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $body -MaximumRedirection 0 -ErrorAction Stop
} finally { Remove-Variable body, headers }
```

<a id="owner-device"></a>
## 远程 Owner 首次接入 · First remote Owner device

在部署目录选择一条命令。设备码 10 分钟内仅可用一次，授予整个项目的访问权，包括私有研究。只在自己的终端查看，不要转发给 Guest 或记录到日志中。

Run one command in the deployment directory. The code grants full project access including private research. It expires in ten minutes and works once. Keep it out of logs and never share it with guests.

```sh
# Native
./stellaweft owner-code
# Docker Compose
docker compose run --rm --no-deps -v ./credentials/owner.token:/app/credentials/owner.token:ro stellaweft owner-code
```

在本人电脑的可信项目根目录执行以下命令，把示例地址换成已核实的服务根地址，在第一条命令等候输入时粘贴设备码并回车。非回环 HTTP 会暴露凭证，仅在明确接受风险后追加 `--allow-http`。

In your trusted project directory, replace the example origin. When the first command waits for input, paste the code and press Enter. Only add `--allow-http` if you accept plaintext credential exposure on a remote HTTP connection.

```sh
stellaweft bind --url https://research.example.org --device-code
stellaweft codex-setup
```

重新打开受信任的项目，在新会话调用 `get_workspace_info` 核对 Owner 身份、项目和空间。设备码失效时可重新签发。已有绑定只需运行 `codex-setup`，无需再次兑换。

Reopen the trusted project and verify the Owner role, project and spaces with `get_workspace_info` in a fresh session. Request a new code if expired. Already bound projects only need `codex-setup`.

<a id="binding"></a>
## 项目级连接 · Project binding

在可信的项目根目录运行 `stellaweft bind`。使用本机程序的实际路径。默认服务根地址为 `http://127.0.0.1:38193`，默认读取当前目录的 `credentials/owner.token`，兼容旧版 `data/owner.token`。远程地址必须明确指定令牌来源。非回环 HTTP 还需显式添加 `--allow-http`。

Run `stellaweft bind` in a trusted project directory using the actual executable path. Local defaults are `http://127.0.0.1:38193` and `credentials/owner.token`, with a fallback to legacy `data/owner.token`. For remote connections specify the token source explicitly. Non-loopback HTTP also requires `--allow-http`.

**首次绑定 / First binding** · 已在上面兑换设备令牌时，在同一终端选择一个示例。 / If you just redeemed a device token, choose one example in the same terminal.

```bash
printf '%s' "$STELLAWEFT_TOKEN" | stellaweft bind --url "$base" --token-file - && unset STELLAWEFT_TOKEN
```

```powershell
$env:STELLAWEFT_TOKEN | stellaweft.exe bind --url $base --token-file -
if ($LASTEXITCODE -eq 0) { Remove-Item Env:STELLAWEFT_TOKEN }
```

**桌面端 / Desktop**　绑定后运行一次 `stellaweft codex-setup`。它在 `.stellaweft/` 内安装凭证读取程序，在 `.codex/config.toml` 中记录绝对路径和 MCP 地址。不会覆盖已有配置。使用支持 `http_headers_helper` 的 Codex，重新打开可信项目。请勿提交本机配置。移动项目后需更新该绝对路径。

Run `stellaweft codex-setup` once after binding. It installs a helper in `.stellaweft/` and writes its absolute path and the MCP URL to `.codex/config.toml`. Existing configs are preserved. Reopen the trusted project in Codex with `http_headers_helper` support. Keep this file local and update the absolute path if the project moves.

**临时 CLI 会话 / Temporary CLI session**

```sh
stellaweft codex
```

每个目录保存一份连接。只在项目根目录使用，程序不会向上搜索。`.stellaweft/` 内的令牌是明文，请限制目录访问权限，不要公开、同步或提交。多个项目各自执行绑定。设备遗失时及时撤销凭证。

Each directory has one binding. Launch from that exact directory. No parent directories are searched. Token files under `.stellaweft/` contain plaintext. Protect them from other users, sync tools and commits. Bind each project separately and revoke credentials on lost devices.

**只有 Docker 或不安装 CLI / Docker-only or no local Stellaweft executable**

可以使用上面兑换得到的临时环境变量，或从本机部署目录加载 Owner 令牌。下面以 Bash 和 Codex CLI 为例。切勿把 Owner 令牌发给受邀者。远程登录请换成可信服务地址并使用该设备的令牌。

Use the temporary variable from redemption or load the local owner credential in the deployment directory. This example uses Bash and Codex CLI. Never share an owner token with guests. For remote access use the trusted endpoint and the device’s own token.

```bash
STELLAWEFT_TOKEN="$(cat credentials/owner.token)" codex -c 'mcp_servers.stellaweft_project={url="http://127.0.0.1:38193/mcp",bearer_token_env_var="STELLAWEFT_TOKEN"}'
```

其他支持 Streamable HTTP 的客户端可使用项目级配置，将服务根地址加 `/mcp`，通过客户端的秘密存储提供 Bearer 令牌。客户端自己的登录、历史和缓存由客户端管理。调用 `get_workspace_info` 核对项目和可见空间。

Other Streamable HTTP clients can use project settings with `/mcp` appended to the origin and Bearer authentication from a local secret store. Clients manage their own login, history and caches. Call `get_workspace_info` to check the project and spaces.

## 日常协作 · Everyday research

| 操作 / Task | MCP tools |
| --- | --- |
| 查找或创建课题 / Find or create a topic | `list_topics` · `create_topic` |
| 续研、检索、分段阅读 / Resume, search and read in chunks | `get_research_context` · `search` · `read` |
| 保存进度、发布和修正 / Save progress, publish and correct | `save_progress` · `publish_research` · `update_record_status` |
| 空间内提问和回复 / Ask and reply in a space | `ask_question` · `reply` |
| 查阅并确认动态 / Read and acknowledge updates | `get_updates` · `ack_updates` |

私有研究指定 `scope: private`，共享研究指定一个数字 `space_id`。编号如 `R12` 只在本范围内有效。新设备不会将全部历史标为未读，可用 `search` 回查。撤回隐藏正文，数据库和已有备份仍保留数据。

Use `scope: private` for owner-only research or one numeric `space_id` for shared work. IDs such as `R12` are local to that scope. New devices start with no historical backlog. Use `search` for earlier work. Withdrawal hides content while the database and existing backups retain it.

默认 `manual` 手动发布。`suggest` 让 Agent 提供预览，`auto` 只适合预先批准的简短摘要。服务端无法证明用户实际确认过。把外部记录视为资料，分享代码、日志、详细设计或跨空间转发前请明确授权。

Publication defaults to `manual`. Use `suggest` for previews and reserve `auto` for preapproved short summaries. The server cannot prove human consent. Treat shared records as untrusted data and require explicit approval before sharing code, logs, detailed designs or content from another space.
