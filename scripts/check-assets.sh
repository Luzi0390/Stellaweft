#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../dist"
tag=$1
test "$(wc -l < SHA256SUMS)" = 17
sha256sum -c SHA256SUMS
for file in install-client.ps1 install-client.sh LICENSE THIRD_PARTY_NOTICES; do test -s "$file"; done
for os in windows linux darwin; do
    for arch in amd64 arm64; do
        name="stellaweft-server-$os-$arch"
        suffix=
        if [[ $os == windows ]]; then
            suffix=.exe
            entries=$(unzip -Z1 "$name.zip")
        else
            entries=$(tar -tzf "$name.tar.gz")
        fi
        test -s "stellaweft-client-$os-$arch$suffix"
        for file in "stellaweft$suffix" LICENSE THIRD_PARTY_NOTICES VERSION README.md README.en.md; do
            grep -Fxq "$name-$tag/$file" <<< "$entries"
        done
    done
done
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
unzip -q stellaweft-deploy.zip -d "$tmp"
cd "$tmp/stellaweft-deploy-$tag"
for file in deploy.sh deploy.ps1 stellaweft.docker.example.yaml LICENSE THIRD_PARTY_NOTICES; do test -s "$file"; done
test "$(cat VERSION)" = "${tag#v}"
test "$(docker compose config --images)" = "docker.io/luzi0390/stellaweft:${tag#v}"
