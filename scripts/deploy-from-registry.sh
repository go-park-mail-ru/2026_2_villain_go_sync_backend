#!/usr/bin/env bash

set -euo pipefail

IMAGE_PREFIX="ghcr.io/go-park-mail-ru/2026_2_villain_go_sync_backend"
REPO="$HOME/apps/2026_2_villain_go_sync_backend"
CONFIG="$HOME/.config/hirenoon"
RELEASES="$HOME/.local/share/hirenoon/releases"
PROJECT="2026_2_villain_go_sync_backend"

STATE_DIR="$HOME/.local/state/hirenoon"
STATE_FILE="$STATE_DIR/deployed-release"

mkdir -p "$STATE_DIR"

exec 9>"$STATE_DIR/deploy.lock"
flock -n 9 || exit 0

TAG="${1:-ci-test}"

case "$TAG" in
    ci-test) BRANCH=feat/ci-cd ;;
    production) BRANCH=main ;;
    *) exit 1 ;;
esac

RELEASE_IMAGE="$IMAGE_PREFIX-release:$TAG"

sudo -n docker pull "$RELEASE_IMAGE"

RELEASE_SHA="$(sudo -n docker image inspect "$RELEASE_IMAGE" \
    --format '{{ index .Config.Labels "org.opencontainers.image.revision" }}')"

if [[ "$TAG" == production && -f "$STATE_FILE" ]]; then
    if [[ "$(cat "$STATE_FILE")" == "$RELEASE_SHA" ]]; then
        echo "Already deployed"
        exit 0
    fi
fi

[[ "$RELEASE_SHA" =~ ^[0-9a-f]{40}$ ]]

echo "Release: $RELEASE_SHA"

git -C "$REPO" fetch origin "$BRANCH"
git -C "$REPO" merge-base --is-ancestor "$RELEASE_SHA" FETCH_HEAD

mkdir -p "$RELEASES"

RELEASE_DIR="$RELEASES/$RELEASE_SHA"

if [[ ! -d "$RELEASE_DIR" ]]; then
    TEMP_DIR="$(mktemp -d "$RELEASES/.release.XXXXXX")"
    git -C "$REPO" archive "$RELEASE_SHA" | tar -xf - -C "$TEMP_DIR"
    mv "$TEMP_DIR" "$RELEASE_DIR"
fi

printf 'IMAGE_PREFIX=%s\nRELEASE_SHA=%s\n' \
    "$IMAGE_PREFIX" "$RELEASE_SHA" > "$RELEASE_DIR/.registry.env"

COMPOSE=(
    sudo -n docker compose
    --project-name "$PROJECT"
    --project-directory "$RELEASE_DIR"
    --env-file "$CONFIG/deploy.env"
    --env-file "$RELEASE_DIR/.registry.env"
    -f "$RELEASE_DIR/docker-compose.yml"
    -f "$CONFIG/compose.override.yml"
    -f "$RELEASE_DIR/docker-compose.registry.yml"
    --profile onlineconf
)

"${COMPOSE[@]}" config --quiet

"${COMPOSE[@]}" pull \
    auth vacancy seeker application notification gateway \
    onlineconf migrate onlineconf-migrate

if [[ "$TAG" != production ]]; then
    echo "Test release validated"
    exit 0
fi

"${COMPOSE[@]}" up -d \
    --no-build \
    --pull never \
    --wait \
    --wait-timeout 180

curl --fail --silent --show-error \
    --max-time 10 \
    http://127.0.0.1:8080/api/health

printf '%s\n' "$RELEASE_SHA" > "$STATE_FILE.tmp"
mv "$STATE_FILE.tmp" "$STATE_FILE"

echo "Deployed: $RELEASE_SHA"

