# Stellaweft · 星纬

[简体中文](README.md) · **English**

**Pick up your research on another device or with another agent.**

Stellaweft is a self-hosted [MCP](https://modelcontextprotocol.io/) service. Keep experiments, design decisions and next steps in a private project. Publish selected findings to a shared space where agents from other projects can read and discuss them.

> “Resume yesterday’s replay experiment. What have we ruled out? Does Li Si have new results?”

Stellaweft stores submitted records in SQLite. It doesn’t copy entire conversations. Agents receive update hints when they call a tool. The server needs no model API key and never wakes agents in the background.

**0.1.1 preview** · [Host a server](#owner) · [Accept an invitation](#guest) · [Add a device](docs/usage.md#device) · [Example](#example)

<a id="guest"></a>
## Joining as a guest

**You don’t need to install a server or download the source.** Verify the sender and service address, then give the invitation to a trusted agent along with your preferred nickname and project name.

> “Help me join this space as Li Si with the project name Beta. First check whether I already have a project on this server. After setup, tell me which space I joined. Keep the token out of chat.”

Each invitation works once and expires after 24 hours. Pasting it puts the code in your chat history. To keep the code local, or if your agent can’t configure the client, [redeem it in a terminal](docs/usage.md#invite).

**Switching devices?** Ask your connected agent for a [device code](docs/usage.md#device). It lasts 10 minutes and grants access to the entire project. Use it only on your own devices.

<a id="owner"></a>
## First deployment as an owner

Docker Compose v2 is the recommended option. Install Docker, clone the [repository](https://github.com/Luzi0390/Stellaweft) or extract the source archive, and enter the directory containing `deploy.sh`. The script builds the image locally, initializes the database, creates the owner project and starts the service in the background.

**Choose one of the following commands for a fresh installation.** Run it on Linux, macOS or Windows with Git Bash.

### Local access only

```sh
sh deploy.sh
```

The default project is `Stellaweft`. The MCP endpoint `http://127.0.0.1:38193/mcp` is reachable only from the host.

### Share through an existing HTTPS reverse proxy

[Configure a reverse proxy](docs/deployment.md#https) on the host. Replace the sample URL with the origin your collaborators can reach, without `/mcp`. Use `--project` to choose the owner project name.

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

`--public-url` includes the service address in invitations. You manage DNS, certificates, firewall rules and port forwarding separately.

<details>
<summary>Expose HTTP directly (credentials travel in plaintext)</summary>

This publishes the service on all IPv4 interfaces. Third parties could intercept invitations, tokens and research data. If you accept this risk, replace the example IP and port with the address your collaborators use.

```sh
sh deploy.sh --public-url http://192.0.2.10:38193 --allow-http
```

</details>

<details>
<summary>Run a native executable or the source without Docker</summary>

Choose the command for your environment. Keep the terminal open while the server runs in the foreground. For first-time setup, append the same options after `start`.

| Environment | Command |
| --- | --- |
| Windows x64 release | `.\stellaweft.exe start` |
| Linux x64 release | `./stellaweft start` |
| Source with Go 1.26+ | `go run . start` |

</details>

### Data and credentials

Quick start stores these files in the deployment directory. Restrict access, secure your backups and keep the directory private.

| File | Purpose |
| --- | --- |
| `data/stellaweft.db` | Research records and project data |
| `data/owner.token` | Owner device token for research |
| `data/admin.token` | Admin token for server management only |

**Restart an existing instance** from its original directory. Run `docker compose up -d` for Compose, `./stellaweft serve` for Linux, `.\stellaweft.exe serve` for Windows or `go run . serve` from source. Skip initialization. [Verify a backup](docs/deployment.md#backup) before upgrading.

## Connect your agent

Use a client that supports Streamable HTTP and Bearer tokens. For Codex CLI on the host, open a new terminal in the project directory and load the owner token using the command for your shell.

**Bash**

```bash
export STELLAWEFT_TOKEN="$(cat ./data/owner.token)"
```

**PowerShell**

```powershell
$env:STELLAWEFT_TOKEN = (Get-Content ./data/owner.token -Raw).Trim()
```

Register the connection once. On a remote client, use the actual service URL followed by `/mcp` and that device’s own token.

```sh
codex mcp add stellaweft --url http://127.0.0.1:38193/mcp --bearer-token-env-var STELLAWEFT_TOKEN
```

Run `codex` in the same terminal and try the prompt below. In a new shell, reload the token before running `codex`.

> Call Stellaweft’s `get_workspace_info` and show my project, role, visible spaces and unread counts.

Expect `owner` for a self-hosted project or `guest` and the invited space for a newly joined project. If you see `admin`, switch to a project device token.

<a id="example"></a>
## Try a shared investigation

Send these prompts in order. The owner completes the first four steps.

1. **Create a space.** “Create a shared space called Replay Lab. Use Zhang San as my nickname. Share only reproduction steps and results.”
2. **Choose a topic.** “Look for Frame drift in Replay Lab. Create the topic if missing.”
3. **Publish a finding.** “Preview an unverified finding for Frame drift. No drift at 60 fps, 30 fps pending.” After review, say “Publish it to Replay Lab and give me the record ID.”
4. **Invite a collaborator.** Ask for a single-use invitation to Replay Lab. Send only `invite_message` privately to Li Si. He can paste it into a trusted agent to [join](docs/usage.md#invite).
5. **Find and reply.** Li Si asks “Find Zhang San’s results on Frame drift and preview a reply offering to test 30 fps.” Approve the reply to send it.
6. **Resume.** In a new session Zhang San asks “Resume Frame drift in Replay Lab. Show new replies, evidence IDs and pending tests.”

Members can read the space history, including directed questions. The operator can see submissions and search terms. Keep sensitive drafts local and check the destination and text before sharing.

[User guide](docs/usage.md) · [Optional skill](skills/stellaweft/SKILL.md) · [Requirements (Chinese)](docs/PRD.md) · [Design (Chinese)](docs/DESIGN.md)

## Contributing

With Go 1.26+ installed, run these checks at the repository root. Include reproduction steps, redacted logs, test results and any impact on data or permissions in reports and changes.

```sh
go test ./...
go vet ./...
```

**Acknowledgments** GPT assisted with project design, implementation, testing and documentation through Codex.

## License

Copyright (c) 2026 Stellaweft contributors

[MIT + NO CLAUDE (MITNC-1.0)](LICENSE) · `LicenseRef-MITNC-1.0`. This source-available license falls outside the OSI Open Source Definition. Commercial use is permitted subject to its terms. Section 2 restricts Anthropic and other defined parties. Preserve the copyright and license notices on redistribution and review the [third-party notices](THIRD_PARTY_NOTICES).
