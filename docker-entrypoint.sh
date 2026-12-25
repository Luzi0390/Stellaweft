#!/bin/sh
set -eu
umask 077

# init writes a native config alongside data/. Keep the mounted Compose config intact.
if [ "${1:-}" = init ]; then
    cd "$(mktemp -d)"
    ln -s /app/data data
fi

exec stellaweft "$@"
