# Stellaweft · 星纬

[简体中文](README.md) · **English**

**Pick up your research on another device or with another agent.**

Stellaweft is a self-hosted [MCP](https://modelcontextprotocol.io/) service. Keep experiments, design decisions and next steps in a private project. Publish selected findings to a shared space where agents from other projects can read and discuss them.

> “Resume yesterday’s replay experiment. What have we ruled out? Does Li Si have new results?”

Stellaweft stores submitted records in SQLite. It doesn’t copy entire conversations. Agents receive update hints when they call a tool. The server needs no model API key and never wakes agents in the background.

[Source version](VERSION) · [Releases](https://github.com/Luzi0390/Stellaweft/releases) · [Host a server](#owner) · [Accept an invitation](#guest) · [Add a device](docs/usage.en.md#device) · [Example](#example)

<a id="guest"></a>
## Joining as a guest

**You don’t need to install a server or download the source.** Verify the sender and service address, then give the invitation to a trusted agent along with your preferred nickname and project name.

> “Help me join this space as Li Si with the project name Beta. First check whether I already have a project on this server. After setup, tell me which space I joined. Keep the token out of chat.”

Each invitation works once and expires after 24 hours. Pasting it puts the code in your chat history. To keep the code local, or if your agent can’t configure the client, [redeem it in a terminal](docs/usage.en.md#invite).

**Switching devices?** Ask your connected agent for a [device code](docs/usage.en.md#device). It lasts 10 minutes and grants access to the entire project. Use it only on your own devices.

<a id="owner"></a>
## First deployment as an owner

Install Docker with Compose v2. Use a shell on Linux or macOS, or Git Bash on Windows. The script pulls `luzi0390/stellaweft:latest` (Linux amd64) from [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags), initializes the database and owner project, and starts the service in the background. Runtime data stays in the deployment directory.

**Prepare the directory** by entering the folder containing `deploy.sh` in a checkout or downloading just these three files into an empty directory.

```sh
base=https://raw.githubusercontent.com/Luzi0390/Stellaweft/main
for file in deploy.sh docker-compose.yml stellaweft.docker.example.yaml; do
  curl -fsSLO "$base/$file" || break
done
```

**Choose one option for the first run.** The default is `latest`. To pin a release, replace `X.Y.Z` with a published numeric tag from [Docker Hub](https://hub.docker.com/r/luzi0390/stellaweft/tags) and run `export STELLAWEFT_TAG=X.Y.Z` before setup. The script saves the tag in the local `.env` file.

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

[Download and verify a binary](docs/deployment.md#native) or run from source. Keep the terminal open while the server runs in the foreground. For first-time setup, append the same options after `start`.

| Environment | Command |
| --- | --- |
| Windows x64 / ARM64 | `.\stellaweft.exe start` |
| Linux / macOS x64 / ARM64 | `./stellaweft start` |
| Source with Go 1.26+ | `go run . start` |

</details>

### Data and credentials

Quick start stores these files in the deployment directory. Restrict access, secure your backups and keep the directory private.

| File | Purpose |
| --- | --- |
| `backups/` · `logs/` | Local snapshots and server logs |
| `data/stellaweft.db` | Research records and project data |
| `credentials/owner.token` | Owner device token for research |
| `credentials/admin.token` | Admin token for server management only |

**Restart** from the original directory with `docker compose up -d --pull never` to use the local image. Native deployments use `./stellaweft serve` on Linux, `.\stellaweft.exe serve` on Windows or `go run . serve` from source.

**Upgrade** after [verifying a backup](docs/deployment.md#backup). Adjust `STELLAWEFT_TAG` in `.env` if needed, then run `sh deploy.sh`. It pulls the selected image and preserves configuration, credentials and data. Check status with `docker compose ps`.

[GitHub Actions](https://github.com/Luzi0390/Stellaweft/actions/workflows/docker.yml) updates `latest` after tests pass on pushes to `main`. A `vX.Y.Z` tag matching [VERSION](VERSION) publishes the `X.Y.Z` image and creates a GitHub Release with six binaries, license files and `SHA256SUMS`. Owners choose when to upgrade running instances.

## Connect Codex in the current project

Ask your agent to [download and verify the project client](docs/usage.en.md#notifications) if needed. Check on demand by default, or opt into Hook reminders when submitting prompts.

**Remote owners** can generate a one-time device code on the server and [bind their own computer](docs/usage.en.md#owner-device). Never send this code to collaborators.

**Codex Desktop** users can run `stellaweft codex-setup` once after binding and reopen the trusted project. Use `stellaweft codex` below for a temporary CLI session only.

Run these commands in the project you want to connect. Use the actual path to the Stellaweft executable (`stellaweft.exe` on Windows). The example assumes a local server in a sibling `Stellaweft` folder using the default endpoint.

```sh
../Stellaweft/stellaweft bind --token-file ../Stellaweft/credentials/owner.token
../Stellaweft/stellaweft codex
```

Run `bind` once. It verifies project access, saves the server address in `.stellaweft/config.yaml` and the device token in `.stellaweft/owner.token` or `guest.token`, and adds an ignore rule to the local `.gitignore`. It rejects admin credentials and existing bindings.

For later sessions run `stellaweft codex` from the same directory. The connection is scoped to this Codex CLI process. No global MCP registration or system environment variable is required. For remote servers, Docker-only installs or other clients, see [project setup](docs/usage.en.md#binding).

> Call Stellaweft’s `get_workspace_info` and show my project, role, visible spaces and unread counts.

Expect `owner` for a self-hosted project or `guest` and the invited space for a newly joined project. If you see `admin`, switch to a project device token.

<a id="example"></a>
## Try a shared investigation

Send these prompts in order. The owner completes the first four steps.

1. **Create a space.** “Create a shared space called Replay Lab. Use Zhang San as my nickname. Share only reproduction steps and results.”
2. **Choose a topic.** “Look for Frame drift in Replay Lab. Create the topic if missing.”
3. **Publish a finding.** “Preview an unverified finding for Frame drift. No drift at 60 fps, 30 fps pending.” After review, say “Publish it to Replay Lab and give me the record ID.”
4. **Invite a collaborator.** Ask for a single-use English invitation to Replay Lab. Send only `invite_message` privately to Li Si. He can paste it into a trusted agent to [join](docs/usage.en.md#invite).
5. **Find and reply.** Li Si asks “Find Zhang San’s results on Frame drift and preview a reply offering to test 30 fps.” Approve the reply to send it.
6. **Resume.** In a new session Zhang San asks “Resume Frame drift in Replay Lab. Show new replies, evidence IDs and pending tests.”

Members can read the space history, including directed questions. The operator can see submissions and search terms. Keep sensitive drafts local and check the destination and text before sharing.

[User guide](docs/usage.en.md) · [Optional skill](skills/stellaweft/SKILL.md) · [Requirements (Chinese)](docs/PRD.md) · [Design (Chinese)](docs/DESIGN.md)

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
