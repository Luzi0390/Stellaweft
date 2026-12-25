#!/bin/sh
set -eu
umask 077

# init writes a native config alongside data/. Keep the mounted Compose config intact.
if [ "${1:-}" = init ]; then
    temp=$(mktemp -d /app/data/.init-XXXXXXXX)
    cd "$temp"
    trap 'rm -f -- "$temp/stellaweft.yaml" "$temp/data"; rmdir -- "$temp"' EXIT
    ln -s /app/data data
    stellaweft "$@"
    exit
fi

exec stellaweft "$@"
