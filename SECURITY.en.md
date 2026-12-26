# Security policy

[简体中文](SECURITY.md) · **English**

## Report a vulnerability privately

On the [repository Security tab](https://github.com/Luzi0390/Stellaweft/security), use **Report a vulnerability** if GitHub offers it. If the button is unavailable, ask the maintainer for a private reporting channel. A public request should contain only the request for a private channel. Withhold technical details until a private channel is established.

Include the affected version, deployment type, impact and a minimal reproduction using synthetic data. Never send live tokens, invitation or device codes, request headers, raw diagnostic logs, database files, backups or private research. Do not test against another person's instance.

## Protect your deployment

- Use HTTPS outside loopback. Verify the inviter and service origin before redeeming a code. Plain HTTP exposes credentials and research to interception.
- A device code grants access to an entire project. Share it only with your own device. An invitation grants access to a single space. Use a private channel.
- Operators can read submitted content and search terms. Space members can read shared history, including targeted questions. Review the destination and text before sharing.
- Keep `credentials/`, `data/`, `backups/` and `.stellaweft/` private. Never configure an agent with an administrator token. Review project hooks before granting trust.
- If a device token leaks, have the operator revoke that device promptly. For administrator recovery, follow the [administration guide](docs/deployment.en.md#administration). Removing a file or a public post alone does not revoke a credential.
