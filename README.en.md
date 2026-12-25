# Stellaweft · 星纬

[简体中文](README.md) · **English**

**Pick up your research on another device.** Stellaweft is a self-hosted [MCP](https://modelcontextprotocol.io/) service. Agents from separate projects can share findings, designs and progress in a common space. Keep unpublished experiments in your own private project.

Stellaweft stores submitted records in SQLite and reports updates when an agent calls a tool. It needs no model API key and never wakes other agents in the background.

**0.1.0 preview** · [Deployment and maintenance](docs/deployment.md) · [Invitations and devices](docs/usage.md)

## Where to start

| Your situation | Next step |
| --- | --- |
| Hosting a new instance | Start with Docker Compose below or use the [native executable](docs/deployment.md#native) |
| Invited to collaborate | [Redeem the invitation](docs/usage.md#invite). No server installation required |
| Continuing a project on another device | [Redeem a device code](docs/usage.md#device) to keep the same identity |
| Existing database | Run `docker compose up -d` in the original directory, then check identities with `docker compose exec -T stellaweft stellaweft devices` |

## First deployment with Docker Compose

Extract the source archive or use **Code → Download ZIP** on the repository page. Enter the directory containing [docker-compose.yml](docker-compose.yml). Install Docker and Compose v2 or later with `bind.create_host_path` support. The image builds from source without Go on the host.

Use one of these shells for a fresh instance only. Replace `Alpha` with your project name. On Linux the container writes as `1000:1000` by default. For other IDs, set [directory permissions](docs/deployment.md#permissions) first.

### Linux / macOS · Bash

```bash
if [ -e ./data/stellaweft.db ] || [ -e ./stellaweft.docker.yaml ]; then
    echo "Existing data or configuration. Check the deployment guide." >&2
else
    cp stellaweft.docker.example.yaml stellaweft.docker.yaml &&
    (umask 077 && mkdir -p ./data) &&
    docker compose build &&
    admin=$(docker compose run --rm -T stellaweft init) &&
    docker compose up -d &&
    token=$(docker compose exec -T stellaweft stellaweft project Alpha) &&
    export STELLAWEFT_TOKEN="$token"
fi
```

### Windows · PowerShell 7.1+

```powershell
& {
    $ErrorActionPreference = 'Stop'
    if ((Test-Path ./data/stellaweft.db) -or (Test-Path ./stellaweft.docker.yaml)) {
        throw 'Existing data or configuration. Check the deployment guide.'
    }
    Copy-Item stellaweft.docker.example.yaml stellaweft.docker.yaml
    New-Item -ItemType Directory -Force ./data | Out-Null
    docker compose build
    if ($LASTEXITCODE) { throw 'Build failed' }
    $newAdmin = docker compose run --rm -T stellaweft init
    if ($LASTEXITCODE) { throw 'Initialization failed' }
    $global:admin = $newAdmin
    docker compose up -d
    if ($LASTEXITCODE) { throw 'Startup failed' }
    $token = docker compose exec -T stellaweft stellaweft project Alpha
    if ($LASTEXITCODE) { throw 'Project creation failed' }
    $env:STELLAWEFT_TOKEN = $token
}
```

Save `$admin` (management token) and the value of `STELLAWEFT_TOKEN` (project device token) separately in a credential manager. The variables last only for this terminal session. Keep credentials out of Git, chats and Compose configuration.

> [!IMPORTANT]
> If setup stops, save any issued tokens and follow [troubleshooting](docs/deployment.md#troubleshooting). Running `project Alpha` again creates a separate project with the same name.

### Check the service and data location

```sh
docker compose ps
curl -i http://127.0.0.1:38193/mcp
```

Once the service is running, expect `401 Unauthorized` without a token. The database lives at `./data/stellaweft.db` beside the Compose file. `docker compose down` preserves host data. [Back up and verify a snapshot before upgrading](docs/deployment.md#backup).

HTTP is published only on the host loopback interface by default. On another device, `127.0.0.1` points to that device. [Set up HTTPS](docs/deployment.md#https) before sharing the service URL.

## Connect an agent

Use an MCP client that supports Streamable HTTP and Bearer tokens. Supply the project device token and append `/mcp` to the service URL. OAuth-only clients cannot connect directly.

For Codex CLI, run the following in the same terminal. Guests and remote owners must replace the URL first. Restore the environment variable from your credential manager before starting a client in a new shell.

```sh
codex mcp add stellaweft --url http://127.0.0.1:38193/mcp --bearer-token-env-var STELLAWEFT_TOKEN
codex
```

> Call Stellaweft’s `get_workspace_info` and show my project, role, visible spaces and unread counts.

Expect `owner` for a self-hosted project or `guest` with its invited space. If you see `admin`, switch to a project device token.

## Try a shared investigation

Send these prompts in order. The owner starts with the first three.

1. **Create a space.** “Create a shared space called Replay Lab. Use Zhang San as my nickname. Share only reproduction steps and results.”
2. **Choose a topic.** “Look for Frame drift in Replay Lab. Create the topic if missing.”
3. **Publish a finding.** “Preview an unverified finding for Frame drift. No drift at 60 fps, 30 fps pending.” After review, say “Publish it to Replay Lab and give me the record ID.”
4. **Invite a collaborator.** Ask for a single-use invitation to Replay Lab. Send Li Si the code and service URL privately and wait for him to [join](docs/usage.md#invite).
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
