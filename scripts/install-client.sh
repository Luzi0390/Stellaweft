#!/bin/sh
set -eu
umask 077

fail() { echo "$*" >&2; exit 1; }

base=https://github.com/Luzi0390/Stellaweft/releases
case $# in
    0)
        release=$(curl -q -fsSL --proto '=https' --proto-redir '=https' --max-time 30 -o /dev/null -w '%{url_effective}' "$base/latest")
        tag=${release##*/}
        set -- "$tag" ;;
    1) ;;
    *) fail "Usage: install-client.sh [vX.Y.Z]" ;;
esac
case $1 in ''|*[!v0-9.]*) fail "Expected a tag like v1.2.3" ;; esac
printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "Expected a tag like v1.2.3"
url=$base/download/$1

case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "Unsupported OS. On Windows use install-client.ps1" ;;
esac
case $(uname -m) in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail "Unsupported architecture" ;;
esac

asset=stellaweft-client-$os-$arch
dir=.stellaweft
target=$dir/stellaweft-client
[ ! -L "$dir" ] || fail "Refusing symlink: $dir"
[ -d "$dir" ] || mkdir "$dir"
[ ! -e "$target" ] && [ ! -L "$target" ] || fail "Already exists: $target"

tmp=$(mktemp -d "$dir/.install.XXXXXXXX")
trap 'rm -f "$tmp/client" "$tmp/SHA256SUMS"; rmdir "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
curl -q -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --max-time 300 -o "$tmp/SHA256SUMS" "$url/SHA256SUMS"
curl -q -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --max-time 300 -o "$tmp/client" "$url/$asset"

expected=$(awk -v file="$asset" '
    { sub(/\r$/, "") }
    substr($0, 65) == "  " file || substr($0, 65) == " *" file {
        print tolower(substr($0, 1, 64))
    }' "$tmp/SHA256SUMS")
if command -v sha256sum >/dev/null 2>&1; then
    digest=$(sha256sum "$tmp/client")
else
    digest=$(shasum -a 256 "$tmp/client")
fi
[ "$expected" = "${digest%% *}" ] || fail "SHA256 verification failed for $asset"
chmod 700 "$tmp/client"
ln "$tmp/client" "$target"
echo "Installed $target"
