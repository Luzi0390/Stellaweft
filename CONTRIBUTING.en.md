# Contributing to Stellaweft

[简体中文](CONTRIBUTING.md) · **English**

Start with the [quick start](README.en.md) and [technical design](docs/DESIGN.md). The design document is in Chinese. Use the [security policy](SECURITY.en.md) for sensitive reports.

## Run the checks

Use Go 1.26 or later. Run these commands from the repository root.

```sh
go test -count=1 ./...
go vet ./...
go build -o stellaweft ./cmd/stellaweft
go build -o stellaweft-client ./cmd/stellaweft-client
```

On Windows, append `.exe` to both output names. Format changed Go files with `gofmt`. Use a clean temporary deployment directory and synthetic data for manual checks. Keep local bindings, databases, dumps, logs and credentials out of commits.

Run `go test -count=1 -run '^TestDocumentation' ./tests/documentation` for the offline documentation checks. They check inline repository links, explicit anchors, language switches, YAML examples, error tables and the latest changelog version. Use stable `<a id="…"></a>` targets for linked sections.

## Change a tool or client

- For an MCP tool, check its schema in [server.go](internal/server/server.go), the authorization path in [workspace.go](internal/server/workspace.go) and the relevant storage transaction. Keep the project identity tied to the credential. Test allowed and denied requests, including a different space.
- For a new client, use Streamable HTTP and project-scoped credentials. Respect the user's reminder choice. Never install hooks or grant trust without their participation. Check behavior when a feature is unavailable.
- When adding an error, choose a stable code and local suggestion in [errors.go](internal/shared/errors.go). Update both [English](docs/errors.en.md) and [Chinese](docs/errors.md) references.
- Update both versions of affected user guides. Preserve existing invitation anchors. Include migration and rollback details in the [changelog](CHANGELOG.en.md) if settings or stored data change.

## Release

For Web changes run `cd web`, `npm ci`, `npm run build` with Node.js 24 and return to the repository root. The build takes its version from `VERSION`. Keep patch releases compatible with earlier Web builds in the same minor series. Release automation extracts the tested image’s files for the standalone Web ZIP.

Add the new version heading and at least one bullet to both changelogs first. Run these commands from the repository root (Git Bash on Windows).

```sh
sh scripts/bump-version.sh X.Y.Z
sh scripts/bump-version.sh --check
```

The first command updates `VERSION` and generates [version.go](internal/shared/version.go). If you edited `VERSION` directly, omit the argument to regenerate the Go constant. The read-only check validates the changelogs, client policy and both executables. Neither command commits or publishes changes.

Keep the client minimum and recommendation in [workspace.go](internal/server/workspace.go) independent of server patches. Require `minimum ≤ recommended ≤ project version`. Recommend a client only after its stable release is public and includes the checksums and all six client binaries.

Push a matching `vX.Y.Z` tag or choose **Publish Docker image and releases → Run workflow** on `main` and enter `X.Y.Z`. Main pushes update only the `latest` image. If the version image fails, retry failed jobs to finish the draft. After publication retry checks for network errors and ship fixes as a new patch.

For each release, verify both `linux/amd64` and `linux/arm64` under the same tag on Docker Hub and GHCR. On first publication, check the visibility of `ghcr.io/luzi0390/stellaweft` and confirm an anonymous pull works. Check the online bundle and both offline ZIPs and `stellaweft-web.zip` against the release `SHA256SUMS`.

## Maintain the Wiki

Keep the [Wiki index](wiki/Home.en.md) and bilingual pages in `wiki/`. Use `docs/` for detailed procedures and parameters. Use the Wiki for examples and navigation. When adding a page, update both home pages, the [shared sidebar](wiki/_Sidebar.md) and the page list in [docs_test.go](tests/documentation/docs_test.go).

To initialize the [GitHub Wiki](https://github.com/Luzi0390/Stellaweft/wiki), a maintainer creates and saves `Home` once. Creating that page and pushing Wiki changes to `main` trigger [Publish GitHub Wiki](https://github.com/Luzi0390/Stellaweft/actions/workflows/wiki.yml). To resync manually, select `Run workflow` on `main`.

The workflow checks the guides, publishes `wiki/*.md` to the separate Wiki and converts page and sidebar links to native Wiki routes. Detailed guides still point to the main repository. Edit managed pages in the main repository. The next sync overwrites changes to matching pages made directly in the Wiki. Removing a source file retires only the corresponding page with the sync marker.

## Submit a change

Keep each commit focused and use a short imperative subject. Include the problem, expected behavior and the checks you actually ran in the pull request. Describe any changes to storage, permissions or privacy. Use redacted examples.

## License

Stellaweft uses the source-available [MITNC-1.0 license](LICENSE) (`LicenseRef-MITNC-1.0`). Section 2 excludes Anthropic and other specified parties. Review its grant, restrictions and notice requirements before contributing or redistributing. Include any necessary [third-party notices](THIRD_PARTY_NOTICES).
