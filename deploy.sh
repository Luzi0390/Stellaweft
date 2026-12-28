#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077

# Avoid MSYS rewriting Linux paths passed to the container engine.
export MSYS_NO_PATHCONV=1
mode=deploy
json=false
for arg in "$@"; do
    if [ "$arg" = --json ]; then json=true; fi
done
fail() {
    echo "$*" >&2
    exit 1
}
# A failed diagnostic must still return one parseable result. Keep engine
# diagnostics on stderr and arbitrary local values out of the JSON.
failure_json() {
    if [ "$?" -ne 0 ]; then echo '{"status":"error"}'; fi
}
if [ "$json" = true ]; then trap failure_json EXIT; fi
report() {
    if [ "$json" = true ]; then
        printf '{"status":"%s","runtime":"%s","architecture":"%s","image":"%s","version":"%s","port":%s,"health":"%s","web":"%s"}\n' \
            "$1" "$runtime" "$platform" "$ref" "$actual" "$port" "$health" "$web"
    else
        printf 'Status: %s\nRuntime: %s\nArchitecture: %s\nImage: %s\nVersion: %s\nPort: %s\nHealth: %s\nWeb: %s\n' \
            "$1" "$runtime" "$platform" "$ref" "$actual" "$port" "$health" "$web"
    fi
    exit 0
}

runtime=
version=
image=
offline=false
public=
option=
seen=' '
for arg in "$@"; do
    shift
    if [ -z "$option" ]; then
        key=${arg%%=*}
        case "$seen" in *" $key "*) fail "Duplicate deployment option" ;; esac
        seen="$seen$key "
    else
        case "$arg" in --*) fail "Missing value for $option" ;; esac
    fi
    case "$option" in
        --runtime) runtime=$arg ;;
        --version) version=$arg ;;
        --image) image=$arg ;;
        --project|--public-url)
            if [ "$option" = --public-url ]; then public=$arg; fi
            set -- "$@" "$option" "$arg" ;;
        '')
            case "$arg" in
                --runtime|--version|--image|--project|--public-url) option=$arg; continue ;;
                --check|--status)
                    [ "$mode" = deploy ] || fail "Choose --check or --status"
                    mode=$arg ;;
                --json) ;;
                --offline) offline=true ;;
                --allow-http) set -- "$@" "$arg" ;;
                --project=*|--public-url=*)
                    if [ "${arg%%=*}" = --public-url ]; then public=${arg#*=}; fi
                    set -- "$@" "$arg" ;;
                --upgrade) fail "Automatic upgrades are not supported. See docs/deployment.md" ;;
                *) fail "Unknown deployment option. See docs/deployment.md" ;;
            esac ;;
    esac
    [ -n "$arg" ] || fail "Empty argument for $option"
    option=
done
[ -z "$option" ] || fail "Missing value for $option"
if [ "$json" = true ] && [ "$mode" = deploy ]; then fail "Use --json with --check or --status"; fi
if [ "$mode" = --status ] && [ -n "$image$version" ]; then fail "Status reports the deployed image"; fi
if [ "$mode" != deploy ] && [ "$#" -gt 0 ]; then fail "Setup arguments require deployment"; fi
case "$runtime" in ''|docker|podman) ;; *) fail "Expected --runtime docker|podman" ;; esac
[ -z "$image" ] || [ -z "$version" ] || fail "Choose --version or --image"

valid_version() {
    case "$1" in *[!0-9.]*) return 1 ;; esac
    printf '%s\n' "$1" | grep -Eq '^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$'
}
[ -z "$version" ] || valid_version "$version" || fail "Expected --version X.Y.Z"
setting() {
    if [ -f .env ]; then sed -n "s/^STELLAWEFT_$1=//p" .env | tr -d '\r'; fi
}
example=stellaweft.docker.example.yaml
if [ -f "deploy/$example" ]; then example="deploy/$example"; fi
existing=false
if [ -f stellaweft.docker.yaml ] && [ -f data/stellaweft.db ]; then
    if [ "$#" -ne 0 ] || [ -n "$image$version" ]; then
        fail "Existing instance. Run without setup or image flags."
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
    saved=$(setting RUNTIME)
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
    [ -z "$ids" ] || { [ "${#ids}" -ge 12 ] && [ "${#ids}" -le 64 ]; } || return 1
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
if [ "$mode" = deploy ]; then echo "Using $runtime Compose"; fi

case "$runtime" in
    docker) platform=$("$runtime" info --format '{{.OSType}}/{{.Architecture}}') ;;
    podman) platform=$("$runtime" info --format '{{.Host.OS}}/{{.Host.Arch}}') ;;
esac
case "$platform" in
    linux/x86_64|linux/amd64) platform=linux/amd64 ;;
    linux/aarch64|linux/arm64) platform=linux/arm64 ;;
    *) fail "Expected a Linux amd64 or arm64 container engine" ;;
esac

uid=1000
gid=1000
if [ "$(uname -s)" = Linux ] && [ "$(id -u)" != 0 ]; then
    uid=$(id -u)
    gid=$(id -g)
    if [ "$runtime" = podman ]; then export PODMAN_USERNS=keep-id; fi
fi

# Never source a deployment's .env in the host shell.
hub=docker.io/luzi0390/stellaweft
repository=${STELLAWEFT_REPOSITORY:-$hub}
tag=${STELLAWEFT_TAG:-}
port=${STELLAWEFT_PORT:-38193}
digest=
if [ "$existing" = true ]; then
    repository=$(setting REPOSITORY)
    repository=${repository:-$hub}
    tag=$(setting TAG)
    port=$(setting PORT)
    port=${port:-38193}
elif [ -n "$image" ]; then
    case "$image" in
        *@sha256:*) repository=${image%@*}; digest=${image##*@sha256:}; [ -n "$digest" ] || fail "Missing image digest"; tag=sha256-$digest ;;
        *:*) repository=${image%:*}; tag=${image##*:}; [ -n "$tag" ] || fail "Missing image tag" ;;
        *) fail "Specify --image with an explicit tag or SHA256 digest" ;;
    esac
elif [ -n "$version" ]; then
    tag=$version
fi
if [ -z "$tag" ]; then
    tag=$(sed -n 's/.*${STELLAWEFT_TAG:-\([^}]*\)}.*/\1/p' docker-compose.yml)
fi
case "$repository" in ''|*[!a-z0-9._:/-]*|[!a-z0-9]*) fail "Invalid image repository" ;; esac
printf '%s\n' "$repository" | grep -Eq '^([a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?/)?([a-z0-9][a-z0-9._-]*/)*[a-z0-9][a-z0-9._-]*$' || fail "Invalid image repository"
[ "${#tag}" -le 128 ] || fail "Invalid image tag"
case "$tag" in ''|*[!a-zA-Z0-9_.-]*|[-.]*) fail "Invalid image tag" ;; esac
case "$port" in ''|0*|*[!0-9]*) fail "Invalid host port" ;; esac
[ "$port" -le 65535 ] || fail "Invalid host port"
ref=$repository:$tag
if [ -n "$digest" ]; then
    case "$digest" in *[!0-9a-f]*) fail "Invalid SHA256 digest" ;; esac
    printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || fail "Invalid SHA256 digest"
    ref=$repository@sha256:$digest
fi

export STELLAWEFT_PORT="$port" STELLAWEFT_PULL_POLICY=never
unset STELLAWEFT_CONFIG
pull_flag=
if [ "$runtime" = docker ]; then pull_flag=--pull=never; fi
actual=unknown
health=unknown
web=unknown
if [ "$mode" = --status ] && [ "$existing" = false ]; then report missing; fi

# Only hash the two fixed paths. Do not follow filenames supplied by a checksum file.
verify_file() {
    expected=$(awk -v file="$1" '{sub(/^\*/, "", $2); sub(/\r$/, "", $2)} NF==2 && $2==file {print $1}' SHA256SUMS)
    if command -v sha256sum >/dev/null; then sum=$(sha256sum "$1")
    else sum=$(shasum -a 256 "$1"); fi
    [ "$expected" = "${sum%% *}" ] || fail "Invalid offline bundle checksum for $1"
}
bundle=false
if [ "$existing" = false ] && [ -d image ]; then
    [ -z "$image" ] && [ "$repository" = "$hub" ] || fail "Cannot override the bundled image"
    for file in VERSION SHA256SUMS image/platform image/stellaweft.tar; do
        [ -s "$file" ] && [ ! -L "$file" ] || fail "Incomplete offline bundle"
    done
    valid_version "$tag" && [ "$(tr -d '\r' < VERSION)" = "$tag" ] || fail "Offline version mismatch"
    verify_file image/platform
    [ "$(tr -d '\r' < image/platform)" = "$platform" ] || fail "Offline package does not match $platform"
    verify_file image/stellaweft.tar
    offline=true
    bundle=true
fi

# A second project with the same Compose name must not be reconfigured.
if [ "$existing" = false ]; then
    [ -f "$example" ] || fail "Missing Compose example"
    export STELLAWEFT_CONFIG="./$example"
    [ -w . ] || fail "Deployment directory is not writable"
    for dir in data credentials backups logs; do
        [ ! -L "$dir" ] || fail "Refusing a linked directory"
        if [ -e "$dir" ]; then [ -d "$dir" ] && [ -w "$dir" ] || fail "Invalid deployment directory"; fi
    done
    for file in credentials/owner.token credentials/admin.token data/owner.token data/admin.token data/stellaweft.docker.yaml; do
        [ ! -e "$file" ] || fail "Existing credentials or partial initialization. Preserve the directory and review before continuing."
    done
fi
export STELLAWEFT_REPOSITORY="$repository" STELLAWEFT_TAG="$tag"
compose config >/dev/null || fail "Invalid Compose configuration"
cid=$(container_id) || fail "Cannot identify a single Stellaweft container"
if [ "$existing" = false ] && [ -n "$cid" ]; then fail "Compose project already exists. Check the project name."; fi
if [ "$mode" != deploy ]; then
    if [ -n "$cid" ]; then
        state=$("$runtime" inspect --format '{{.State.Status}}' "$cid")
        ref=$("$runtime" inspect --format '{{.Config.Image}}' "$cid")
        case "$ref" in *[!a-zA-Z0-9._:/@-]*) ref=unknown ;; esac
        case "$state" in
            running)
                actual=$("$runtime" exec "$cid" stellaweft version 2>/dev/null || :)
                valid_version "$actual" || actual=unknown
                if response=$("$runtime" exec "$cid" wget -q -T 3 -O - http://127.0.0.1:38193/v1/health); then
                    health=healthy
                    # Older servers omit this field. Never echo arbitrary engine output.
                    value=$(printf '%s\n' "$response" | sed -n 's/.*"web"[[:space:]]*:[[:space:]]*"\([a-z_]*\)".*/\1/p')
                    case "$value" in
                        disabled|ready|assets_unavailable|version_mismatch|invalid_config) web=$value ;;
                    esac
                    report running
                fi
                health=unhealthy
                report unhealthy ;;
            stopped|exited|configured|created) report stopped ;;
            *) report unknown ;;
        esac
    fi
    if [ "$mode" = --status ]; then report missing; fi
    if [ "$bundle" = true ]; then actual=$tag; report ready; fi
    if ! metadata=$("$runtime" image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}}' "$ref" 2>/dev/null); then
        if [ "$offline" = true ] || [ "$existing" = true ]; then fail "Missing local image"; fi
        report unknown
    fi
    [ "${metadata%% *}" = "$platform" ] || fail "Image architecture mismatch"
    if [ "$existing" = true ]; then
        id=${metadata##* }
        [ "$(setting IMAGE_ID)" = "${id#sha256:}" ] || fail "Cannot verify the original image"
    fi
    report ready
fi

wait_for_health() {
    cid=$(container_id) || fail "Cannot identify the started container"
    [ -n "$cid" ] || fail "Started container not found"
    attempts=30
    until "$runtime" exec "$cid" wget -q -T 3 -O /dev/null http://127.0.0.1:38193/v1/health 2>/dev/null; do
        attempts=$((attempts - 1))
        [ "$attempts" -gt 0 ] || fail "Health check failed. Check container logs locally before retrying."
        sleep 1
    done
    actual=$("$runtime" exec "$cid" stellaweft version 2>/dev/null || :)
    valid_version "$actual" || actual=unknown
    echo "Stellaweft $actual healthy on port $port"
}

# Do not let Compose resolve a mutable tag or recreate a stopped service.
if [ "$existing" = true ]; then
    if [ -n "$cid" ]; then
        state=$("$runtime" inspect --format '{{.State.Status}}' "$cid")
        case "$state" in
            running) echo "Already running" ;;
            exited|stopped|created|configured) compose start stellaweft ;;
            *) fail "Cannot start container in state $state" ;;
        esac
        wait_for_health
        exit
    fi
fi

if [ "$existing" = true ]; then
    saved_id=$(setting IMAGE_ID)
    [ -n "$saved_id" ] || fail "Container missing. Verify the original image before recreating."
elif [ "$offline" = true ]; then
    if [ "$bundle" = true ]; then "$runtime" load -i image/stellaweft.tar; fi
elif ! "$runtime" pull "$ref"; then
    [ -z "$image" ] && [ "$repository" = "$hub" ] || fail "Cannot pull the selected image"
    repository=ghcr.io/luzi0390/stellaweft
    ref=$repository:$tag
    echo "Trying $ref" >&2
    "$runtime" pull "$ref"
fi
metadata=$("$runtime" image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}}' "$ref") || fail "Image unavailable locally"
[ "${metadata%% *}" = "$platform" ] || fail "Image does not match the container engine"
image_id=${metadata##* }
image_id=${image_id#sha256:}
printf '%s\n' "$image_id" | grep -Eq '^[0-9a-f]{64}$' || fail "Invalid local image ID"
if [ -n "$digest" ]; then
    repository=localhost/stellaweft
    "$runtime" tag "$ref" "$repository:$tag"
fi
export STELLAWEFT_REPOSITORY="$repository" STELLAWEFT_TAG="$tag"
if [ "$existing" = true ]; then
    [ "$image_id" = "$saved_id" ] || fail "Local image changed. Restore the original image before recreating."
    compose up -d ${pull_flag:+"$pull_flag"}
    wait_for_health
    exit
fi
actual=$("$runtime" run --rm --pull=never --network=none "$ref" version)
valid_version "$actual" || fail "Unexpected program version"
if valid_version "$tag" && [ "$actual" != "$tag" ]; then fail "Image version mismatch"; fi

for dir in data credentials backups logs; do
    if [ ! -d "$dir" ]; then
        mkdir "$dir"
        if [ "$(id -u)" = 0 ]; then chown "$uid:$gid" "$dir"; fi
    fi
done
export STELLAWEFT_UID="$uid" STELLAWEFT_GID="$gid"
STELLAWEFT_BIND=$(STELLAWEFT_CONFIG="./$example" compose run ${pull_flag:+"$pull_flag"} --rm -T --no-deps -v ./credentials:/app/credentials stellaweft setup-compose "$@")
case "$STELLAWEFT_BIND" in
    127.0.0.1) ;;
    0.0.0.0) echo "WARNING: HTTP on all interfaces exposes credentials and content." >&2 ;;
    *) echo "Unexpected bind address from setup" >&2; exit 1 ;;
esac
export STELLAWEFT_BIND
set -C
printf 'STELLAWEFT_UID=%s\nSTELLAWEFT_GID=%s\nSTELLAWEFT_BIND=%s\nSTELLAWEFT_PORT=%s\nSTELLAWEFT_REPOSITORY=%s\nSTELLAWEFT_TAG=%s\nSTELLAWEFT_IMAGE_ID=%s\nSTELLAWEFT_RUNTIME=%s\n' \
    "$uid" "$gid" "$STELLAWEFT_BIND" "$port" "$repository" "$tag" "$image_id" "$runtime" > .env
unset STELLAWEFT_CONFIG
if [ ! -e stellaweft.docker.yaml ]; then
    mv data/stellaweft.docker.yaml stellaweft.docker.yaml
fi
compose up -d ${pull_flag:+"$pull_flag"}
wait_for_health
echo "Local Owner Agent: bind http://127.0.0.1:$port/mcp using credentials/owner.token locally. Verify owner with get_workspace_info. Never paste tokens into chat."
echo "Remote Owner Agent: verify ${public:-the public URL} and request a private, one-time Owner device code on the server."
echo "https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#owner-device"
