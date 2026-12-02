#!/bin/sh
# One entrypoint for .woodpecker/release.yml steps.
# Usage: sh ci/woodpecker-run.sh <plan|prepare|check|server|portal|admin|mail|xwin|client-linux|client-windows|client-android|publish|server-url>
set -eu
if (set -o pipefail) 2>/dev/null; then
  set -o pipefail
fi

job=${1:?usage: woodpecker-run.sh <job>}

# Portal origin compiled into the desktop client. A manual SERVER_URL still wins.
# `server-url` prints the value and exits so the default can be tested without Docker.
resolve_server_url() {
  if [ -n "${SERVER_URL:-}" ]; then
    printf '%s\n' "$SERVER_URL"
  else
    printf '%s\n' "https://app.cloudyconnect.ru"
  fi
}

if [ "$job" = "server-url" ]; then
  resolve_server_url
  exit 0
fi

is_true() {
  case "${1:-}" in
    true|TRUE|1|yes|YES) return 0 ;;
    *) return 1 ;;
  esac
}

if ! sh ci/woodpecker-select.sh "$job"; then
  if [ "$job" = "plan" ] && ! is_true "${CHECK_RUNNER:-}"; then
    echo "Nothing selected. Unset every BUILD_* to build server, landing, portal, admin, mail and the linux, windows and android clients, or set BUILD_ALL=true / BUILD_SERVER=true / BUILD_MAIL=true / BUILD_CLIENT_LINUX=true / BUILD_CLIENT_ANDROID=true / …" >&2
    exit 1
  fi
  echo "skip ${job}"
  exit 0
fi

case "$job" in
  plan)
    jobs=""
    for name in server landing portal admin mail xwin client-linux client-windows client-android publish; do
      if sh ci/woodpecker-select.sh "$name"; then
        jobs="${jobs} ${name}"
      fi
    done
    echo "Woodpecker will run:${jobs}"
    echo "Client builds can take hours. Project timeout in Woodpecker should be at least 8h."
    exit 0
    ;;
  prepare)
    sh ci/woodpecker-prepare.sh
    exit 0
    ;;
  check)
    docker version
    docker info
    echo "Woodpecker agent can see the host Docker daemon."
    exit 0
    ;;
esac

if [ ! -f .woodpecker.env ]; then
  echo "missing .woodpecker.env — the prepare step did not run" >&2
  exit 1
fi
# shellcheck disable=SC1091
. ./.woodpecker.env

repo=${ARTIFACTORY_DOCKER_REPO:-cloudyconnect}
if [ -z "${ARTIFACTORY_DOCKER_REGISTRY:-}" ] || [ -z "${ARTIFACTORY_USER:-}" ] || [ -z "${ARTIFACTORY_PASSWORD:-}" ]; then
  echo "Set Woodpecker secrets artifactory_docker_registry, artifactory_user, artifactory_password" >&2
  exit 1
fi
IMAGE_PREFIX="${ARTIFACTORY_DOCKER_REGISTRY}/${repo}"
export IMAGE_PREFIX
echo "$ARTIFACTORY_PASSWORD" | docker login "$ARTIFACTORY_DOCKER_REGISTRY" -u "$ARTIFACTORY_USER" --password-stdin

# docker:27-cli is Alpine and has neither python3 nor curl. Those are needed
# only to upload the installer; the image push above them already finished.
# dl-cdn.alpinelinux.org occasionally fails the index fetch (apk exit 2), so
# retry instead of discarding a finished client build.
ensure_python() {
  if command -v python3 >/dev/null 2>&1 && command -v curl >/dev/null 2>&1; then
    return 0
  fi
  if ! command -v apk >/dev/null 2>&1; then
    echo "python3 and curl are required to upload client files" >&2
    exit 1
  fi
  attempt=1
  while [ "$attempt" -le 5 ]; do
    if apk add --no-cache python3 curl; then
      return 0
    fi
    echo "apk add python3 curl failed (attempt ${attempt}/5): could not fetch the Alpine package index from dl-cdn.alpinelinux.org" >&2
    attempt=$((attempt + 1))
    if [ "$attempt" -le 5 ]; then
      sleep 5
    fi
  done
  echo "Could not install python3 and curl from Alpine. The client image may already be in the Docker registry; the installer was not uploaded." >&2
  exit 1
}

build_image() {
  name=$1
  dockerfile=$2
  context=$3
  skip_app=${4:-}
  if [ "$skip_app" = "skip-app" ]; then
    CC_SKIP_APP_VERSION=true
    export CC_SKIP_APP_VERSION
  fi
  image="${IMAGE_PREFIX}/${name}"
  build_args=""
  if [ "${CC_SKIP_APP_VERSION:-}" != "true" ] && [ "${APP_VERSION_EXPLICIT:-0}" = "1" ]; then
    build_args="--build-arg APP_VERSION=${RELEASE_VERSION}"
  fi
  if [ "$name" = "landing" ]; then
    RELEASE_VERSION="${RELEASE_VERSION:-}" sh ci/build-landing.sh "$image" "$IMAGE_TAG" "$dockerfile" "$context"
  else
  # shellcheck disable=SC2086
  docker build -t "${image}:${IMAGE_TAG}" -t "${image}:latest" ${build_args} -f "$dockerfile" "$context"
  fi
  ./ci/docker-push-tags.sh "$image"
}

publish_tree() {
  ensure_python
  if [ "${ARTIFACTORY_SKIP_GENERIC:-}" = "true" ]; then
    python3 ci/make-latest-json.py --version "$RELEASE_VERSION" --notes "$RELEASE_NOTES" --out dist/portal-downloads "$@"
  else
    ./ci/publish-client.sh
  fi
}

case "$job" in
  server)
    build_image server server/Dockerfile server
    ;;
  landing)
    build_image landing landing/Dockerfile landing
    ;;
  portal)
    build_image portal portal/Dockerfile portal
    ;;
  admin)
    build_image admin admin/Dockerfile admin
    ;;
  mail)
    build_image mail mail/Dockerfile mail
    ;;
  xwin)
    build_image xwin client/Dockerfile.cross-compile client skip-app
    ;;
  client-linux)
    ensure_python
    extra=""
    if [ "${APP_VERSION_EXPLICIT:-0}" = "1" ]; then
      extra="--build-arg APP_VERSION=${RELEASE_VERSION}"
    fi
    server_url="$(resolve_server_url)"
    echo "Baking sync server ${server_url}"
    extra="${extra} --build-arg VITE_SERVER_URL=${server_url}"
    # shellcheck disable=SC2086
    docker build ${extra} -f client/Dockerfile.linux-release -t "${IMAGE_PREFIX}/client-linux:${IMAGE_TAG}" client
    cid="$(docker create "${IMAGE_PREFIX}/client-linux:${IMAGE_TAG}")"
    mkdir -p dist/client-linux
    docker cp "${cid}:/out/." dist/client-linux/
    docker rm "${cid}"
    ls -la dist/client-linux
    docker tag "${IMAGE_PREFIX}/client-linux:${IMAGE_TAG}" "${IMAGE_PREFIX}/client-linux:latest"
    ./ci/docker-push-tags.sh "${IMAGE_PREFIX}/client-linux"
    publish_tree dist/client-linux
    ;;
  client-windows)
    ensure_python
    if docker pull "${IMAGE_PREFIX}/xwin:latest"; then
      echo "Using cached xwin toolchain ${IMAGE_PREFIX}/xwin:latest"
    else
      echo "xwin image missing — building Dockerfile.cross-compile (slow, first run)"
      docker build -f client/Dockerfile.cross-compile -t "${IMAGE_PREFIX}/xwin:latest" client
      docker push "${IMAGE_PREFIX}/xwin:latest"
    fi
    extra="--build-arg BASE=${IMAGE_PREFIX}/xwin:latest"
    if [ "${APP_VERSION_EXPLICIT:-0}" = "1" ]; then
      extra="${extra} --build-arg APP_VERSION=${RELEASE_VERSION}"
    fi
    server_url="$(resolve_server_url)"
    echo "Baking sync server ${server_url}"
    extra="${extra} --build-arg VITE_SERVER_URL=${server_url}"
    # shellcheck disable=SC2086
    docker build -f client/Dockerfile.windows-release ${extra} -t "${IMAGE_PREFIX}/client-windows:${IMAGE_TAG}" client
    cid="$(docker create "${IMAGE_PREFIX}/client-windows:${IMAGE_TAG}")"
    mkdir -p dist/client-windows
    docker cp "${cid}:/out/." dist/client-windows/
    docker rm "${cid}"
    ls -lah dist/client-windows
    (cd dist/client-windows && find . -maxdepth 1 -type f ! -name SHA256SUMS.txt -exec sha256sum {} + > SHA256SUMS.txt)
    docker tag "${IMAGE_PREFIX}/client-windows:${IMAGE_TAG}" "${IMAGE_PREFIX}/client-windows:latest"
    ./ci/docker-push-tags.sh "${IMAGE_PREFIX}/client-windows"
    publish_tree dist/client-windows
    ;;
  client-android)
    ensure_python
    extra=""
    if [ "${APP_VERSION_EXPLICIT:-0}" = "1" ]; then
      extra="--build-arg APP_VERSION=${RELEASE_VERSION}"
    fi
    server_url="$(resolve_server_url)"
    echo "Baking sync server ${server_url}"
    extra="${extra} --build-arg VITE_SERVER_URL=${server_url}"
    # Optional sideload-key overrides. Empty leaves the keystore committed in the client repo.
    for var in ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD; do
      eval "val=\${$var:-}"
      if [ -n "$val" ]; then
        extra="${extra} --build-arg ${var}=${val}"
      fi
    done
    # shellcheck disable=SC2086
    docker build ${extra} -f client/Dockerfile.android-release -t "${IMAGE_PREFIX}/client-android:${IMAGE_TAG}" client
    cid="$(docker create "${IMAGE_PREFIX}/client-android:${IMAGE_TAG}")"
    mkdir -p dist/client-android
    docker cp "${cid}:/out/." dist/client-android/
    docker rm "${cid}"
    ls -lah dist/client-android
    docker tag "${IMAGE_PREFIX}/client-android:${IMAGE_TAG}" "${IMAGE_PREFIX}/client-android:latest"
    ./ci/docker-push-tags.sh "${IMAGE_PREFIX}/client-android"
    publish_tree dist/client-android
    ;;
  publish)
    ensure_python
    ./ci/publish-client.sh
    ;;
  *)
    echo "unknown job ${job}" >&2
    exit 1
    ;;
esac
