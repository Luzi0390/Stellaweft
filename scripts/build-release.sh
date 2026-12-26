#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
docs_ref=${1-main}
if [ "$docs_ref" != main ]; then
    case "$docs_ref" in *[!v0-9.]*) echo "Invalid release tag" >&2; exit 1 ;; esac
    [ "$docs_ref" = "v$(tr -d '\r' < VERSION)" ] || { echo "Tag does not match VERSION" >&2; exit 1; }
fi
out=dist
mkdir "$out"
for os in linux darwin windows; do
    for arch in amd64 arm64; do
        name="stellaweft-$os-$arch"
        if [ "$os" = windows ]; then name="$name.exe"; fi
        echo "Building $name"
        CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.docsRef=$docs_ref" -o "$out/$name" .
    done
done
cp LICENSE THIRD_PARTY_NOTICES scripts/install-client.sh scripts/install-client.ps1 "$out/"
cd "$out"
sha256sum stellaweft-* install-client.* LICENSE THIRD_PARTY_NOTICES > SHA256SUMS
sha256sum -c SHA256SUMS
