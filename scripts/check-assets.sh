#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../dist"
tag=$1
export LC_ALL=C
test "$(wc -l < SHA256SUMS)" = 20
cmp SHA256SUMS <(sha256sum stellaweft-* install-client.* LICENSE THIRD_PARTY_NOTICES)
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
unzip -q stellaweft-web.zip -d "$tmp"
(
    cd "$tmp/stellaweft-web-$tag"
    for file in LICENSE THIRD_PARTY_NOTICES VERSION README.md README.en.md web/index.html web/assets/THIRD_PARTY_NOTICES.txt; do
        test -s "$file"
    done
    test "$(tr -d '\r' < VERSION)" = "${tag#v}"
    python3 - "${tag#v}" <<'PY'
import json, pathlib, re, sys

web = pathlib.Path("web")
if json.loads((web / "version.json").read_text(encoding="utf-8"))["version"] != sys.argv[1]:
    sys.exit("Web version differs from release")
assets = re.findall(r'(?:src|href)="\.?/(assets/[^"]+)"', (web / "index.html").read_text(encoding="utf-8"))
if not any(f.endswith(".js") for f in assets) or not all((web / f).is_file() for f in assets):
    sys.exit("Missing Web entry assets")
PY
)
for name in stellaweft-deploy stellaweft-offline-linux-amd64 stellaweft-offline-linux-arm64; do
    unzip -q "$name.zip" -d "$tmp"
    (
        cd "$tmp/$name-$tag"
        for file in deploy.sh deploy.ps1 stellaweft.docker.example.yaml LICENSE THIRD_PARTY_NOTICES README.md README.en.md; do test -s "$file"; done
        test "$(tr -d '\r' < VERSION)" = "${tag#v}"
        test "$(docker compose config --images)" = "docker.io/luzi0390/stellaweft:${tag#v}"
        if [[ "$name" == stellaweft-deploy ]]; then
            test ! -e image
            exit 0
        fi
        arch=${name##*-}
        cmp image/platform <(printf 'linux/%s\n' "$arch")
        cmp SHA256SUMS <(sha256sum image/stellaweft.tar image/platform)
        python3 - "${tag#v}" "$arch" <<'PY'
import json, sys, tarfile

version, arch = sys.argv[1:]
with tarfile.open("image/stellaweft.tar") as archive:
    image, = json.load(archive.extractfile("manifest.json"))
    tags = [tag.removeprefix("docker.io/") for tag in image["RepoTags"]]
    if tags != ["luzi0390/stellaweft:" + version]:
        sys.exit(f"Unexpected image tags: {tags}")
    config = json.load(archive.extractfile(image["Config"]))
    if (config["os"], config["architecture"]) != ("linux", arch):
        sys.exit(f"Expected linux/{arch} in saved image")
PY
    )
done
