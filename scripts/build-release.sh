#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=$(tr -d '\r' < VERSION)
tag="v$version"
[ "${1-$tag}" = "$tag" ] || { echo "Tag does not match VERSION" >&2; exit 1; }
images=${2:-images}
for arch in amd64 arm64; do
    [ -s "$images/linux-$arch.tar" ] || { echo "Missing $images/linux-$arch.tar" >&2; exit 1; }
done
# CI passes the tested image's assets. Local builds regenerate them from source.
web=${3:-web/dist}
if [ -z "${3:-}" ]; then
    (cd web && npm ci --no-audit --no-fund && npm run build)
fi
out=dist
mkdir "$out"
stage=$(mktemp -d "$out/.pack.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
docs="https://github.com/Luzi0390/Stellaweft/blob/$tag/docs"

# Include instructions for extracted files, with links to versioned documentation.
bundle() {
    dir="$stage/$1-$tag"
    mkdir "$dir"
    cp LICENSE THIRD_PARTY_NOTICES VERSION "$dir/"
    printf '# Stellaweft %s\n\n%s\n\n[部署与升级](%s/deployment.md) · [接入指南](%s/usage.md)\n' "$tag" "$2" "$docs" "$docs" > "$dir/README.md"
    printf '# Stellaweft %s\n\n%s\n\n[Deployment](%s/deployment.en.md) · [Connect](%s/usage.en.md)\n' "$tag" "$3" "$docs" "$docs" > "$dir/README.en.md"
}

bundle stellaweft-deploy '在当前目录运行 `sh deploy.sh` 或 Windows PowerShell `.\deploy.ps1`。需要 Docker 或 Podman 和 Compose。' 'Run `sh deploy.sh` or `.\deploy.ps1` in Windows PowerShell with Docker or Podman and Compose.'
cp deploy.sh deploy.ps1 deploy/stellaweft.docker.example.yaml "$dir/"
sed "s/STELLAWEFT_TAG:-latest/STELLAWEFT_TAG:-$version/g" docker-compose.yml > "$dir/docker-compose.yml"
grep -Fq "STELLAWEFT_TAG:-$version}" "$dir/docker-compose.yml"
(cd "$stage" && zip -qr ../stellaweft-deploy.zip "stellaweft-deploy-$tag")

online=$dir
for arch in amd64 arm64; do
    name="stellaweft-offline-linux-$arch"
    dir="$stage/$name-$tag"
    cp -R "$online" "$dir"
    mkdir "$dir/image"
    cp "$images/linux-$arch.tar" "$dir/image/stellaweft.tar"
    printf 'linux/%s\n' "$arch" > "$dir/image/platform"
    (cd "$dir" && sha256sum image/stellaweft.tar image/platform > SHA256SUMS)
    (cd "$stage" && zip -qr "../$name.zip" "$name-$tag")
done

bundle stellaweft-web '将本包中的 web 目录放在服务端工作目录，在配置文件中设置 web.enabled 为 true 并重启服务。' 'Copy the web directory into the server working directory, set web.enabled to true in the configuration and restart the service.'
mkdir "$dir/web"
cp "$web/index.html" "$web/version.json" "$dir/web/"
cp -R "$web/assets" "$dir/web/"
(cd "$stage" && zip -qr ../stellaweft-web.zip "stellaweft-web-$tag")

export CGO_ENABLED=0
for os in linux darwin windows; do
    for arch in amd64 arm64; do
        export GOOS="$os" GOARCH="$arch"
        suffix=""
        if [ "$os" = windows ]; then suffix=".exe"; fi
        name="stellaweft-server-$os-$arch"
        echo "Building $os/$arch"
        go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" \
            -o "$out/stellaweft-client-$os-$arch$suffix" ./cmd/stellaweft-client
        bundle "$name" '在当前目录运行 `./stellaweft start`，Windows 使用 `.\stellaweft.exe start`。' 'Run `./stellaweft start` or `.\stellaweft.exe start` on Windows.'
        go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X stellaweft/internal/server.docsRef=$tag" \
            -o "$dir/stellaweft$suffix" ./cmd/stellaweft
        if [ "$os" = windows ]; then
            (cd "$stage" && zip -qr "../$name.zip" "$name-$tag")
        else
            tar -czf "$out/$name.tar.gz" -C "$stage" "$name-$tag"
        fi
    done
done
cp LICENSE THIRD_PARTY_NOTICES scripts/install-client.sh scripts/install-client.ps1 "$out/"
(cd "$out" && export LC_ALL=C && sha256sum stellaweft-* install-client.* LICENSE THIRD_PARTY_NOTICES > SHA256SUMS && sha256sum -c SHA256SUMS)
