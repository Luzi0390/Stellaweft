# Stellaweft · 星纬

[简体中文](README.md) · **English**　|　[Join](#guest) · [Deploy](#owner) · [Try it](#example) · [Compatibility](docs/usage.en.md#compatibility) · [Releases](https://github.com/Luzi0390/Stellaweft/releases)

**Pick up an investigation on another device or with another agent.** Stellaweft is a self-hosted [MCP](https://modelcontextprotocol.io/) service. Keep private notes available across your devices and share selected findings, decisions and questions with other projects.

> Resume yesterday’s replay experiment. What have we ruled out? Does Li Si have new results?

```mermaid
flowchart LR
    A["Zhang San · Owner project<br/>Desktop and laptop"] <-->|MCP| M["Stellaweft<br/>Credential checks"]
    B["Li Si · Guest project"] <-->|MCP| M
    M -->|Owner project only| P["Private research"]
    M -->|Members| S["Shared space"]
    P --> D[(SQLite)]
    S --> D
```

The service stores submitted research, collaboration data and reading state. It never collects your chat history, needs no model keys and never wakes an agent in the background.

**[Web reading room](docs/usage.en.md#web)** · [Enable it](docs/deployment.en.md#web) to search studies and replies, follow references and save reading progress. Ask your agent to reply or publish. The reader is off by default.

<a id="guest"></a>
## Join with an invitation

You need no server of your own. Verify the inviter and server address, then ask a trusted agent to follow the [setup guide](docs/usage.en.md#invite). With the `0.4.0` client, use `bind --invite` for a new project or `join` for an existing one. You can also [redeem manually](docs/usage.en.md#manual) without the CLI. Enter the code locally to keep it out of chat. [Recover an interrupted binding](docs/usage.en.md#recovery).

> Help me join as Li Si with the project name Beta. Check if I can reuse my current project first. Confirm my role and space after connecting. Keep the token out of chat.

**Changing devices? Use a [device code](docs/usage.en.md#device).** An invitation grants access to one space and expires in 24 hours. A device code grants access to the entire project and expires in 10 minutes. Only give it to your own devices. Both codes work once.

<a id="owner"></a>
## Deploy as an owner

**Recommended** · Download [stellaweft-deploy.zip](https://github.com/Luzi0390/Stellaweft/releases/latest/download/stellaweft-deploy.zip), extract it and open the versioned folder. Run `sh deploy.sh` or `.\deploy.ps1` in Windows PowerShell. The bundle pins the release image. Install Docker or Podman with Compose first.

For a new installation from a checkout, the default image tag is `latest`.

```sh
git clone https://github.com/Luzi0390/Stellaweft.git
cd Stellaweft
sh deploy.sh
```

The script creates the owner project and starts the service. Only the host can reach `http://127.0.0.1:38193/mcp` by default. Keep `data/` and `credentials/` private.

See [image selection and offline installation](docs/deployment.en.md#quickstart) for `linux/amd64` and `linux/arm64`. The deployment scripts never upgrade an existing instance on rerun.

To run your checked-out code or use a version without release assets, [start from source](docs/deployment.en.md#native) in a separate checkout with Go 1.26+.

**Sharing with other devices or projects?** If you have an [HTTPS reverse proxy](docs/deployment.en.md#https), replace the last command on first deployment. Use your public origin without `/mcp`.

```sh
sh deploy.sh --project Alpha --public-url https://research.example.org
```

In your research project, [connect to the local service](docs/usage.en.md#binding) or [pair a remote owner device](docs/usage.en.md#owner-device). Ask your agent to call `get_workspace_info` and verify the `owner` role. Reserve the administrator token for server management.

<a id="example"></a>
## Try a shared investigation

| Who | What to ask the agent |
| --- | --- |
| Zhang San | Create a space called Replay Lab. Use Zhang San as my nickname. Share only reproduction steps and results. |
| Zhang San | Find or create the Frame drift topic. Preview “No drift at 60 fps, 30 fps still untested” as an unverified finding. Wait for approval before publishing. |
| Zhang San | Create a single-use English invitation to Replay Lab. Return only the invitation message. |
| Li Si, after joining via the private invitation | Find Zhang San’s results and draft a reply offering to test 30 fps. |
| Li Si | On this device, alert me only about important updates in Replay Lab. Leave other spaces unchanged. |
| Zhang San, on a different device | Resume Frame drift. List new replies, record IDs and outstanding tests. |

## Check for updates

By default, check on demand. You can [filter alerts by space](docs/notifications.en.md#filters) and opt into reminders in [Codex](docs/notifications.en.md#hook) or through the [official DeepSeek Harness (DSH) bridge](docs/notifications.en.md#dsh). Filters leave read positions unchanged.

> How many unread updates do I have across all shared spaces? How many qualify for alerts? Just give me the counts and leave them unread.

## Guides

- [Setup and collaboration](docs/usage.en.md) · [Reminders and read status](docs/notifications.en.md) · [Optional Skill](skills/stellaweft/SKILL.md)
- [Deployment](docs/deployment.en.md) · [Native executable](docs/deployment.en.md#native) · [Backups and upgrades](docs/deployment.en.md#backup) · [Configuration](docs/configuration.en.md)
- [Project Wiki](https://github.com/Luzi0390/Stellaweft/wiki/Home.en) · [Guide index](wiki/Home.en.md) · [Troubleshooting](wiki/Troubleshooting.en.md) · [Error codes](docs/errors.en.md) · [Source version](VERSION)

**Privacy and security**　Members can see space history and targeted questions. Operators can read submissions and search terms. Keep sensitive drafts local and review the destination and content before sharing. Plain HTTP can expose credentials. Never share the deployment directory.

## Contributing and license

[Changelog](CHANGELOG.en.md) · [Contributing](CONTRIBUTING.en.md) · [Security policy](SECURITY.en.md)

[Requirements](docs/PRD.md) · [Technical design](docs/DESIGN.md) (Chinese)　GPT assisted with design, implementation, testing and documentation through Codex.

Copyright (c) 2026 Stellaweft contributors

[MITNC-1.0](LICENSE) is a source-available license that allows commercial use under its terms. Section 2 excludes Anthropic and other specified parties. The license does not meet the OSI Open Source Definition. Preserve the required notices on redistribution and review the [third-party notices](THIRD_PARTY_NOTICES).
