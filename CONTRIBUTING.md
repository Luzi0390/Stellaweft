# 参与 Stellaweft

**简体中文** · [English](CONTRIBUTING.en.md)

先阅读[快速开始](README.md)和[技术设计](docs/DESIGN.md)。敏感问题请按[安全说明](SECURITY.md)私下报告。

## 本地检查

使用 Go 1.26 或更新版本，在仓库根目录运行。

```sh
go test -count=1 ./...
go vet ./...
go build -o stellaweft .
```

Windows 的输出文件名用 `stellaweft.exe`。用 `gofmt` 格式化修改过的 Go 文件。手动验证使用独立临时目录和虚构数据。请勿提交绑定、数据库、快照、日志或凭证。

仅检查文档时运行 `go test -count=1 -run '^TestDocumentation' .`。离线检查覆盖仓库内行内链接、显式锚点、语言切换、YAML 示例、错误码表和更新日志首个版本。供链接跳转的章节使用稳定的 `<a id="…"></a>` 锚点。

## 修改工具和客户端

- 修改 MCP 工具时检查 [server.go](server.go) 的参数定义、[workspace.go](workspace.go) 的授权逻辑和相关存储事务。由凭证决定项目身份。验证正常请求、拒绝请求和跨空间访问。
- 接入新客户端时使用 Streamable HTTP 和项目凭证。尊重用户的提醒选择。未经同意不得安装 Hook 或替用户授予信任。验证旧服务缺少某项能力时的行为。
- 在 [errors.go](errors.go) 为错误定义稳定的错误码和本地建议标识，同步更新[中文](docs/errors.md)和[英文](docs/errors.en.md)参考。
- 同步维护受影响的中英文使用指南，保留邀请入口的锚点。更改配置或存储时在[更新日志](CHANGELOG.md)中说明迁移和回滚方法。

## 维护 Wiki

[Wiki 导航](wiki/Home.md)和双语页面以仓库的 `wiki/` 为准。操作步骤和参数写在 `docs/`，Wiki 提供场景示例和入口。新增页面时同步更新两个首页、[共享侧栏](wiki/_Sidebar.md)和 `docs_test.go` 中的页面清单。

GitHub Wiki 独立于主仓库。发布时先确认 `main` 上的目标页面可访问。维护者首次在 GitHub Wiki 创建 Home 后，手动将同一提交的 `wiki/` 中的 Markdown 文件同步到 Wiki 根目录，保留 `_Sidebar.md` 和语言后缀。提交前核对 Wiki 是否有独立改动，发布后检查侧栏、语言切换和指南锚点。导航链接指向主仓库的 `main` 分支。

## 提交修改

每次提交聚焦一个目的，标题简短说明改动。拉取请求写明问题、预期行为和实际完成的验证，说明对存储、权限和隐私的影响。示例请先脱敏。

## 许可

项目采用源码可用许可 [MITNC-1.0](LICENSE)（`LicenseRef-MITNC-1.0`）。第 2 条排除 Anthropic 等指定对象。贡献或再分发前请阅读授权、限制和声明保留要求，补齐必要的[第三方声明](THIRD_PARTY_NOTICES)。
