# 参与 Stellaweft

**简体中文** · [English](CONTRIBUTING.en.md)

先阅读[快速开始](README.md)和[技术设计](docs/DESIGN.md)。敏感问题请按[安全说明](SECURITY.md)私下报告。

## 本地检查

使用 Go 1.26 或更新版本，在仓库根目录运行。

```sh
go test -count=1 ./...
go vet ./...
go build -o stellaweft ./cmd/stellaweft
go build -o stellaweft-client ./cmd/stellaweft-client
```

Windows 上两个输出文件名都加 `.exe` 后缀。用 `gofmt` 格式化修改过的 Go 文件。手动验证使用独立临时目录和虚构数据。请勿提交绑定、数据库、快照、日志或凭证。

仅检查文档时运行 `go test -count=1 -run '^TestDocumentation' ./tests/documentation`。离线检查覆盖仓库内行内链接、显式锚点、语言切换、YAML 示例、错误码表和更新日志首个版本。供链接跳转的章节使用稳定的 `<a id="…"></a>` 锚点。

## 修改工具和客户端

- 修改 MCP 工具时检查 [server.go](internal/server/server.go) 的参数定义、[workspace.go](internal/server/workspace.go) 的授权逻辑和相关存储事务。由凭证决定项目身份。验证正常请求、拒绝请求和跨空间访问。
- 接入新客户端时使用 Streamable HTTP 和项目凭证。尊重用户的提醒选择。未经同意不得安装 Hook 或替用户授予信任。验证旧服务缺少某项能力时的行为。
- 在 [errors.go](internal/shared/errors.go) 为错误定义稳定的错误码和本地建议标识，同步更新[中文](docs/errors.md)和[英文](docs/errors.en.md)参考。
- 同步维护受影响的中英文使用指南，保留邀请入口的锚点。更改配置或存储时在[更新日志](CHANGELOG.md)中说明迁移和回滚方法。

## 发布

改动网页时，用 Node.js 24 依次执行 `cd web`、`npm ci`、`npm run build`，完成后返回仓库根目录。构建读取 `VERSION`，补丁版本需兼容同一主、次版本的网页。自动发布从已验证的镜像中取出静态文件制作独立网页包。

先在中英文更新日志顶部添加目标版本标题和至少一条变更记录。在仓库根目录执行以下命令，Windows 使用 Git Bash。将 `X.Y.Z` 换成目标版本。

```sh
sh scripts/bump-version.sh X.Y.Z
sh scripts/bump-version.sh --check
```

第一条命令更新 `VERSION` 并生成 [version.go](internal/shared/version.go)。若已手动编辑 `VERSION`，省略参数即可同步 Go 常量。`--check` 只读校验双语日志、兼容策略和两个程序的版本。脚本不会提交或发布。

在 [workspace.go](internal/server/workspace.go) 单独维护客户端策略，保持最低版本 ≤ 推荐版本 ≤ 项目版本。待正式版公开且包含校验文件和全部六个平台的客户端后，再按需提高推荐版本。服务端补丁无需同步提高推荐版本。

推送对应 `vX.Y.Z` 标签，或在 `main` 的 **Publish Docker image and releases → Run workflow** 输入 `X.Y.Z`。推送主分支只更新 `latest` 镜像。版本镜像失败时保留草稿，重试失败任务即可。发布后网络故障可重试验证，程序问题发新补丁。

每次发布时核对 Docker Hub 和 GHCR 的同名标签均含 `linux/amd64` 和 `linux/arm64`。首次发布需核对 `ghcr.io/luzi0390/stellaweft` 的公开访问设置，确认可匿名拉取。用发行版 `SHA256SUMS` 校验在线部署包、两个离线包及 `stellaweft-web.zip`。

## 维护 Wiki

[Wiki 导航](wiki/Home.md)和双语页面以仓库的 `wiki/` 为准。操作步骤和参数写在 `docs/`，Wiki 提供场景示例和入口。新增页面时同步更新两个首页、[共享侧栏](wiki/_Sidebar.md)和 [docs_test.go](tests/documentation/docs_test.go) 中的页面清单。

首次启用时，维护者在 [GitHub Wiki](https://github.com/Luzi0390/Stellaweft/wiki) 创建并保存 `Home`。此后，首次建页和 `main` 上的 Wiki 变更会触发 [Publish GitHub Wiki](https://github.com/Luzi0390/Stellaweft/actions/workflows/wiki.yml)。需要重新同步时，在该工作流选择 `Run workflow` 和 `main`。

工作流先检查文档，再把 `wiki/*.md` 发布到独立 Wiki，自动转换页面和侧栏中的站内链接。详细指南仍指向主仓库。请在主仓库编辑受管页面，直接在 Wiki 修改的同名页面会被下次同步覆盖。删除源文件时只清理带有同步标记的对应页面。

## 提交修改

每次提交聚焦一个目的，标题简短说明改动。拉取请求写明问题、预期行为和实际完成的验证，说明对存储、权限和隐私的影响。示例请先脱敏。

## 许可

项目采用源码可用许可 [MITNC-1.0](LICENSE)（`LicenseRef-MITNC-1.0`）。第 2 条排除 Anthropic 等指定对象。贡献或再分发前请阅读授权、限制和声明保留要求，补齐必要的[第三方声明](THIRD_PARTY_NOTICES)。
