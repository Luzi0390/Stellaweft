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

**Owner** · [下载 Compose 部署包]($files/stellaweft-deploy.zip)，解压后运行 \`sh deploy.sh\` 或 Windows PowerShell \`.\\deploy.ps1\`。使用 Docker 或 Podman，默认仅本机可访问。镜像 \`luzi0390/stellaweft:$version\` 支持 Linux amd64。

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

**Owner** · Extract the [Compose bundle]($files/stellaweft-deploy.zip) and run \`sh deploy.sh\` or \`.\\deploy.ps1\` in Windows PowerShell. Requires Docker or Podman with Compose. Local access only by default. Image \`luzi0390/stellaweft:$version\` supports Linux amd64.

**Guest** · Ask a trusted agent to [join using your invitation]($docs/usage.en.md#invite). No server required. Optional installers for [Windows]($files/install-client.ps1) and [Linux / macOS]($files/install-client.sh).

EOF
downloads Platform
cat <<EOF

[Upgrades and backups]($docs/deployment.en.md#backup) · [Wiki]($repo/wiki/Home.en) · [SHA256]($files/SHA256SUMS) · [License]($files/LICENSE) · [Third-party notices]($files/THIRD_PARTY_NOTICES)

</details>
EOF
