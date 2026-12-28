#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(tr -d '\r' < VERSION)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "$1" == "v$version" ]] || exit 1
repo=https://github.com/Luzi0390/Stellaweft
files="$repo/releases/download/$1"
docs="$repo/blob/$1/docs"

changes() {
    local body
    body=$(tr -d '\r' < "$1" | awk -v heading="## $version" '
        /^## / { active = ($0 == heading); next }
        active {print}
    ' | sed "s|(docs/|($docs/|g")
    if ! grep -Eq '^- [^[:space:]]' <<< "$body"; then
        echo "Missing $version release notes in $1" >&2
        exit 1
    fi
    echo "$body"
}

downloads() {
    local os arch suffix ext label
    echo "| $1 | Client x64 | Client ARM64 | Server x64 | Server ARM64 |"
    echo '|---|---|---|---|---|'
    for os in windows linux darwin; do
        suffix=; ext=tar.gz
        case "$os" in
            windows) label=Windows; suffix=.exe; ext=zip ;;
            linux) label=Linux ;;
            darwin) label=macOS ;;
        esac
        printf '| %s |' "$label"
        for arch in amd64 arm64; do printf ' [CLI](%s/stellaweft-client-%s-%s%s) |' "$files" "$os" "$arch" "$suffix"; done
        for arch in amd64 arm64; do printf ' [%s](%s/stellaweft-server-%s-%s.%s) |' "$ext" "$files" "$os" "$arch" "$ext"; done
        echo
    done
}

echo '## 更新内容'
changes CHANGELOG.md
cat <<EOF

**Owner** · 下载[在线 Compose 部署包]($files/stellaweft-deploy.zip)，或按容器运行环境选择离线包 [Linux amd64]($files/stellaweft-offline-linux-amd64.zip) · [Linux arm64]($files/stellaweft-offline-linux-arm64.zip)。解压后运行 \`sh deploy.sh\` 或 Windows PowerShell \`.\\deploy.ps1\`。需要 Docker 或 Podman 和 Compose，默认仅本机可访问。

两个镜像仓库均支持 Linux amd64 和 arm64。可使用 \`docker.io/luzi0390/stellaweft:$version\` 或 \`ghcr.io/luzi0390/stellaweft:$version\`。

**Web 阅览室** · 官方镜像已包含静态资源，默认关闭。原生服务端可下载[独立网页包]($files/stellaweft-web.zip)，按[配置参考]($docs/configuration.md#web)启用。

**Guest** · 将邀请交给可信的 Agent，按[接入指南]($docs/usage.md#invite)加入。无需部署服务端。可选客户端安装脚本 [Windows]($files/install-client.ps1) · [Linux / macOS]($files/install-client.sh)。

EOF
downloads 平台
cat <<EOF

[升级与备份]($docs/deployment.md#backup) · [Wiki]($repo/wiki) · [校验文件]($files/SHA256SUMS) · [许可证]($files/LICENSE) · [第三方声明]($files/THIRD_PARTY_NOTICES)

<details>
<summary>English</summary>

EOF
changes CHANGELOG.en.md
cat <<EOF

**Owner** · Download the [online Compose bundle]($files/stellaweft-deploy.zip) or the offline bundle for your container runtime ([Linux amd64]($files/stellaweft-offline-linux-amd64.zip) · [Linux arm64]($files/stellaweft-offline-linux-arm64.zip)). Extract it and run \`sh deploy.sh\` or \`.\\deploy.ps1\` in Windows PowerShell. Requires Docker or Podman with Compose. Local access only by default.

Both \`docker.io/luzi0390/stellaweft:$version\` and \`ghcr.io/luzi0390/stellaweft:$version\` support Linux amd64 and arm64.

**Reading room** · Official images include the Web files, disabled by default. For a native server, download the [Web bundle]($files/stellaweft-web.zip) and follow the [configuration guide]($docs/configuration.en.md#web).

**Guest** · Ask a trusted agent to [join using your invitation]($docs/usage.en.md#invite). No server required. Optional installers for [Windows]($files/install-client.ps1) and [Linux / macOS]($files/install-client.sh).

EOF
downloads Platform
cat <<EOF

[Upgrades and backups]($docs/deployment.en.md#backup) · [Wiki]($repo/wiki/Home.en) · [SHA256]($files/SHA256SUMS) · [License]($files/LICENSE) · [Third-party notices]($files/THIRD_PARTY_NOTICES)

</details>
EOF
