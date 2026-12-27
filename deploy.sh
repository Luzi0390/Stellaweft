#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077

# Avoid MSYS rewriting Linux paths passed to the container engine.
export MSYS_NO_PATHCONV=1
fail() { echo "$*" >&2; exit 1; }

runtime=
take_runtime=false
for arg in "$@"; do
    shift
    if [ "$take_runtime" = true ]; then
        case "$arg" in
            docker|podman) runtime=$arg ;;
            *) echo "Expected --runtime docker|podman" >&2; exit 1 ;;
        esac
        take_runtime=false
    elif [ "$arg" = --runtime ]; then
        take_runtime=true
    else
        set -- "$@" "$arg"
    fi
done
if [ "$take_runtime" = true ]; then echo "Expected --runtime docker|podman" >&2; exit 1; fi

example=stellaweft.docker.example.yaml
if [ -f "deploy/$example" ]; then example="deploy/$example"; fi
existing=false
if [ -f stellaweft.docker.yaml ] && [ -f data/stellaweft.db ]; then
    if [ "$#" -ne 0 ]; then
        echo "Existing instance. Run sh deploy.sh without setup flags or edit stellaweft.docker.yaml and .env." >&2
        exit 1
    fi
    existing=true
elif [ -e stellaweft.docker.yaml ] && { [ "$#" -ne 0 ] || ! cmp -s stellaweft.docker.yaml "$example"; }; then
    echo "Preserving existing stellaweft.docker.yaml. Use a clean directory for new settings." >&2
    exit 1
elif [ -e stellaweft.yaml ] || [ -e data/stellaweft.db ] || [ -e .env ]; then
    echo "Existing data or local settings detected. Check docs/deployment.md before setup." >&2
    exit 1
fi

if [ "$existing" = true ] && [ -f .env ]; then
    saved=$(sed -n 's/^STELLAWEFT_RUNTIME=//p' .env | tr -d '\r')
    if [ -n "$saved" ]; then
        case "$saved" in docker|podman) ;; *) echo "Invalid STELLAWEFT_RUNTIME in .env" >&2; exit 1 ;; esac
        if [ -n "$runtime" ] && [ "$runtime" != "$saved" ]; then
            echo "Existing instance uses $saved. Stop it before migrating." >&2
            exit 1
        fi
        runtime=$saved
    fi
fi

# Podman Compose providers differ on service filters and --all.
container_id() {
    ids=$(compose ps -a -q stellaweft 2>/dev/null || compose ps -a -q 2>/dev/null || compose ps -q) || return 1
    case "$ids" in *[!0-9a-f]*) return 1 ;; esac
    printf '%s' "$ids"
}

standalone=false
docker_ready=false
podman_ready=false
if [ "$runtime" != podman ] && docker compose version >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    docker_ready=true
fi
if [ "$runtime" != docker ] && { [ "$docker_ready" = false ] || [ "$existing" = true ]; } && podman info >/dev/null 2>&1; then
    if podman compose version >/dev/null 2>&1; then
        podman_ready=true
    elif podman-compose version >/dev/null 2>&1; then
        podman_ready=true
        standalone=true
    fi
fi
compose() {
    if [ "$runtime" = podman ] && [ "$standalone" = true ]; then
        podman-compose "$@"
    else
        "$runtime" compose "$@"
    fi
}
if [ "$docker_ready" = true ] && [ "$podman_ready" = true ]; then
    docker_id=$(runtime=docker container_id) || fail "Cannot identify the Docker instance"
    podman_id=$(runtime=podman container_id) || fail "Cannot identify the Podman instance"
    if [ -n "$docker_id" ] && [ -z "$podman_id" ]; then runtime=docker
    elif [ -n "$podman_id" ] && [ -z "$docker_id" ]; then runtime=podman
    else echo "Cannot identify existing instance. Specify --runtime docker|podman." >&2; exit 1
    fi
elif [ "$docker_ready" = true ]; then runtime=docker
elif [ "$podman_ready" = true ]; then runtime=podman
else echo "No working ${runtime:-Docker or Podman} Compose runtime." >&2; exit 1
fi
echo "Using $runtime Compose"

# Do not let Compose resolve a mutable tag or recreate a stopped service.
if [ "$existing" = true ]; then
    cid=$(container_id) || fail "Cannot identify a single Stellaweft container"
    [ -n "$cid" ] || fail "Container missing. Verify the original image before recreating."
    state=$("$runtime" inspect --format '{{.State.Status}}' "$cid")
    case "$state" in
        running) echo "Already running" ;;
        exited|stopped|created|configured) compose start stellaweft ;;
        *) fail "Cannot start container in state $state" ;;
    esac
    exit
fi

uid=1000
gid=1000
if [ "$(uname -s)" = Linux ] && [ "$(id -u)" != 0 ]; then
    uid=$(id -u)
    gid=$(id -g)
    if [ "$runtime" = podman ]; then export PODMAN_USERNS=keep-id; fi
fi
for dir in data credentials backups logs; do
    if [ -L "$dir" ]; then echo "Refusing symlink: $dir" >&2; exit 1; fi
    if [ ! -d "$dir" ]; then
        mkdir "$dir"
        if [ "$(id -u)" = 0 ]; then chown "$uid:$gid" "$dir"; fi
    fi
done
pull_flag=
if [ "$runtime" = docker ]; then pull_flag=--pull=never; fi
tag=$(sed -n 's/.*${STELLAWEFT_TAG:-\([^}]*\)}.*/\1/p' docker-compose.yml)
export STELLAWEFT_TAG="${STELLAWEFT_TAG:-$tag}"
case "$STELLAWEFT_TAG" in ''|*[!a-zA-Z0-9_.-]*) echo "Invalid image tag" >&2; exit 1 ;; esac
export STELLAWEFT_UID="$uid" STELLAWEFT_GID="$gid"
unset STELLAWEFT_CONFIG
STELLAWEFT_CONFIG="./$example" compose pull stellaweft
STELLAWEFT_BIND=$(MSYS_NO_PATHCONV=1 STELLAWEFT_CONFIG="./$example" compose run ${pull_flag:+"$pull_flag"} --rm -T --no-deps -v ./credentials:/app/credentials stellaweft setup-compose "$@")
case "$STELLAWEFT_BIND" in
    127.0.0.1) ;;
    0.0.0.0) echo "WARNING: HTTP on all interfaces exposes credentials and content." >&2 ;;
    *) echo "Unexpected bind address from setup" >&2; exit 1 ;;
esac
export STELLAWEFT_BIND
set -C
printf 'STELLAWEFT_UID=%s\nSTELLAWEFT_GID=%s\nSTELLAWEFT_BIND=%s\nSTELLAWEFT_TAG=%s\nSTELLAWEFT_RUNTIME=%s\n' "$uid" "$gid" "$STELLAWEFT_BIND" "$STELLAWEFT_TAG" "$runtime" > .env
if [ ! -e stellaweft.docker.yaml ]; then
    mv data/stellaweft.docker.yaml stellaweft.docker.yaml
fi
compose up -d ${pull_flag:+"$pull_flag"}
