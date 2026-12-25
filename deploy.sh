#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077

existing=false
if [ -f stellaweft.docker.yaml ] && [ -f data/stellaweft.db ]; then
    if [ "$#" -ne 0 ]; then
        echo "Existing instance. Run sh deploy.sh without setup flags or edit stellaweft.docker.yaml and .env." >&2
        exit 1
    fi
    existing=true
elif [ -e stellaweft.docker.yaml ] && { [ "$#" -ne 0 ] || ! cmp -s stellaweft.docker.yaml stellaweft.docker.example.yaml; }; then
    echo "Preserving existing stellaweft.docker.yaml. Use a clean directory for new settings." >&2
    exit 1
elif [ -e stellaweft.yaml ] || [ -e data/stellaweft.db ] || [ -e .env ]; then
    echo "Existing data or local settings detected. Check docs/deployment.md before setup." >&2
    exit 1
fi

uid=1000
gid=1000
if [ "$(uname -s)" = Linux ] && [ "$(id -u)" != 0 ]; then
    uid=$(id -u)
    gid=$(id -g)
fi
for dir in data credentials backups logs; do
    if [ -L "$dir" ]; then echo "Refusing symlink: $dir" >&2; exit 1; fi
    if [ ! -d "$dir" ]; then
        mkdir "$dir"
        if [ "$(id -u)" = 0 ]; then chown "$uid:$gid" "$dir"; fi
    fi
done
if [ "$existing" = true ]; then
    docker compose pull stellaweft
    exec docker compose up -d --pull never
fi
export STELLAWEFT_UID="$uid" STELLAWEFT_GID="$gid"
unset STELLAWEFT_CONFIG
STELLAWEFT_CONFIG=./stellaweft.docker.example.yaml docker compose pull stellaweft
STELLAWEFT_BIND=$(MSYS_NO_PATHCONV=1 STELLAWEFT_CONFIG=./stellaweft.docker.example.yaml docker compose run --pull never --rm -T --no-deps -v ./credentials:/app/credentials stellaweft setup-compose "$@")
case "$STELLAWEFT_BIND" in
    127.0.0.1) ;;
    0.0.0.0) echo "WARNING: HTTP on all interfaces exposes credentials and content." >&2 ;;
    *) echo "Unexpected bind address from setup" >&2; exit 1 ;;
esac
export STELLAWEFT_BIND
set -C
printf 'STELLAWEFT_UID=%s\nSTELLAWEFT_GID=%s\nSTELLAWEFT_BIND=%s\nSTELLAWEFT_TAG=%s\n' "$uid" "$gid" "$STELLAWEFT_BIND" "${STELLAWEFT_TAG:-latest}" > .env
if [ ! -e stellaweft.docker.yaml ]; then
    mv data/stellaweft.docker.yaml stellaweft.docker.yaml
fi
docker compose up -d --pull never
