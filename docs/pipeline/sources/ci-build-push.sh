#!/usr/bin/env bash
# Build all Dispatch images and push to a registry (JFrog / GHCR / Docker Hub).
# Used by GitLab CI (.gitlab-ci.yml), Woodpecker (.woodpecker.yml), and locally.
#
# Required env:
#   REGISTRY          e.g. my.jfrog.io/dispatch   (no trailing slash)
#   PUBLIC_API_URL    baked into web (VITE_API_URL)
#
# Optional:
#   TAG               default: git short SHA
#   PUBLIC_CDN_URL    default: ${PUBLIC_API_URL}/cdn
#   PUBLIC_CLIENT_DOWNLOAD_URL  default: ${PUBLIC_API_URL}/client
#   PUSH_LATEST       default: 1 (also tag :latest)
#   REGISTRY_USER / REGISTRY_TOKEN  if set, docker login before push
#   REGISTRY_HOST     login host (default: first path segment of REGISTRY)
#   DOCKER_PRUNE      default: 1 — remove local images/cache after push (DinD disk)
#   PIP_INDEX_URL     Artifactory PyPI simple index (mediasoup build)
#                     default: https://$REGISTRY_HOST/artifactory/api/pypi/pypi-remote/simple
#   PIP_TRUSTED_HOST  default: $REGISTRY_HOST (homelab self-signed CA)
#   JFROG_HOST_IP     IPv4 for $PIP_TRUSTED_HOST inside DinD builds (DNS often broken
#                     in BuildKit RUN). Auto-detected from the job container when unset.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

REGISTRY="${REGISTRY:?set REGISTRY e.g. my.jfrog.io/dispatch}"
REGISTRY="${REGISTRY%/}"
PUBLIC_API_URL="${PUBLIC_API_URL:?set PUBLIC_API_URL e.g. https://app.example.com}"
PUBLIC_CDN_URL="${PUBLIC_CDN_URL:-${PUBLIC_API_URL%/}/cdn}"
PUBLIC_CLIENT_DOWNLOAD_URL="${PUBLIC_CLIENT_DOWNLOAD_URL:-${PUBLIC_API_URL%/}/client}"
PUSH_LATEST="${PUSH_LATEST:-1}"
DOCKER_PRUNE="${DOCKER_PRUNE:-1}"

IMAGES=(api web media admin bot-portal scaler agent)

if [[ -z "${TAG:-}" ]]; then
  if [[ -n "${CI_COMMIT_TAG:-}" ]]; then
    TAG="${CI_COMMIT_TAG#v}"
  elif [[ -n "${CI_COMMIT_SHORT_SHA:-}" ]]; then
    TAG="${CI_COMMIT_SHORT_SHA}"
  else
    TAG="$(git rev-parse --short HEAD)"
  fi
fi
TAG="${TAG#v}"

REGISTRY_HOST="${REGISTRY_HOST:-${REGISTRY%%/*}}"
# Browse UI is /artifactory/pypi-remote/ — pip needs the simple API endpoint.
PIP_INDEX_URL="${PIP_INDEX_URL:-https://${REGISTRY_HOST}/artifactory/api/pypi/pypi-remote/simple}"
PIP_TRUSTED_HOST="${PIP_TRUSTED_HOST:-${REGISTRY_HOST}}"

resolve_host_ipv4() {
  local host="$1"
  local ip=""
  if command -v getent >/dev/null 2>&1; then
    ip="$(getent ahostsv4 "$host" 2>/dev/null | awk '{print $1; exit}')"
    if [[ -z "$ip" ]]; then
      ip="$(getent ahosts "$host" 2>/dev/null | awk '{print $1; exit}')"
    fi
  fi
  if [[ -z "$ip" ]] && command -v nslookup >/dev/null 2>&1; then
    ip="$(nslookup "$host" 2>/dev/null | awk '/^Address: / {print $2}' | tail -n1)"
  fi
  if [[ -z "$ip" ]] && command -v dig >/dev/null 2>&1; then
    ip="$(dig +short A "$host" 2>/dev/null | awk 'NF && $1 !~ /\.$/ {print; exit}')"
  fi
  # Filter out IPv6 / garbage
  if [[ "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    printf '%s' "$ip"
  fi
}

# BuildKit RUN containers often cannot resolve private DNS (hub.homelab.net → NXDOMAIN
# inside DinD). Inject /etc/hosts via --add-host using the job container's resolver.
JFROG_HOST_IP="${JFROG_HOST_IP:-$(resolve_host_ipv4 "$PIP_TRUSTED_HOST")}"
BUILD_EXTRA_HOSTS=()
if [[ -n "${JFROG_HOST_IP}" ]]; then
  BUILD_EXTRA_HOSTS+=(--add-host "${PIP_TRUSTED_HOST}:${JFROG_HOST_IP}")
  echo "  DinD DNS map: ${PIP_TRUSTED_HOST} → ${JFROG_HOST_IP}"
else
  echo "warn: could not resolve ${PIP_TRUSTED_HOST}; set CI variable JFROG_HOST_IP=<ipv4>" >&2
  echo "      otherwise pip inside docker build may fail with 'Name or service not known'" >&2
fi

if [[ -n "${REGISTRY_TOKEN:-}" ]]; then
  USERNAME="${REGISTRY_USER:?set REGISTRY_USER with REGISTRY_TOKEN}"
  echo "${REGISTRY_TOKEN}" | docker login "${REGISTRY_HOST}" -u "${USERNAME}" --password-stdin
fi

PIP_NETRC_FILE=""
cleanup_secrets() {
  if [[ -n "${PIP_NETRC_FILE}" ]]; then
    rm -f "${PIP_NETRC_FILE}"
  fi
}
trap cleanup_secrets EXIT

export DOCKER_BUILDKIT=1

echo "Building → ${REGISTRY}/…:${TAG}"
echo "  VITE_API_URL=${PUBLIC_API_URL}"
echo "  VITE_CDN_URL=${PUBLIC_CDN_URL}"
echo "  PIP_INDEX_URL=${PIP_INDEX_URL}"
echo "  PIP_TRUSTED_HOST=${PIP_TRUSTED_HOST}"

# Best-effort layer cache from previously pushed images (speeds mediasoup rebuilds).
pull_cache() {
  local name="$1"
  docker pull "${REGISTRY}/${name}:latest" 2>/dev/null || true
  docker pull "${REGISTRY}/${name}:${TAG}" 2>/dev/null || true
}

build_image() {
  local name="$1"
  shift
  local -a args=("$@")
  local -a cache_from=()
  if docker image inspect "${REGISTRY}/${name}:latest" >/dev/null 2>&1; then
    cache_from+=(--cache-from "${REGISTRY}/${name}:latest")
  fi
  if docker image inspect "${REGISTRY}/${name}:${TAG}" >/dev/null 2>&1; then
    cache_from+=(--cache-from "${REGISTRY}/${name}:${TAG}")
  fi
  local -a tags=(-t "${REGISTRY}/${name}:${TAG}")
  if [[ "${PUSH_LATEST}" == "1" ]]; then
    tags+=(-t "${REGISTRY}/${name}:latest")
  fi
  docker build "${BUILD_EXTRA_HOSTS[@]}" "${cache_from[@]}" "${tags[@]}" "${args[@]}"
}

for name in "${IMAGES[@]}"; do
  pull_cache "${name}"
done

build_image api -f apps/api/Dockerfile .
build_image web -f apps/web/Dockerfile \
  --build-arg "VITE_API_URL=${PUBLIC_API_URL}" \
  --build-arg "VITE_CDN_URL=${PUBLIC_CDN_URL}" \
  --build-arg "VITE_CLIENT_DOWNLOAD_URL=${PUBLIC_CLIENT_DOWNLOAD_URL}" \
  .
media_args=(
  -f apps/media/Dockerfile
  --build-arg "PIP_INDEX_URL=${PIP_INDEX_URL}"
  --build-arg "PIP_TRUSTED_HOST=${PIP_TRUSTED_HOST}"
)
if [[ -n "${REGISTRY_USER:-}" && -n "${REGISTRY_TOKEN:-}" ]]; then
  PIP_NETRC_FILE="$(mktemp)"
  chmod 600 "${PIP_NETRC_FILE}"
  printf 'machine %s\nlogin %s\npassword %s\n' \
    "${PIP_TRUSTED_HOST}" "${REGISTRY_USER}" "${REGISTRY_TOKEN}" \
    > "${PIP_NETRC_FILE}"
  media_args+=(--secret "id=pip_netrc,src=${PIP_NETRC_FILE}")
fi
build_image media "${media_args[@]}" .
build_image admin -f apps/admin/Dockerfile .
build_image bot-portal -f apps/bot-portal/Dockerfile .
build_image scaler -f apps/scaler/Dockerfile .
build_image agent -f apps/agent/Dockerfile .

echo "Pushing…"
for name in "${IMAGES[@]}"; do
  docker push "${REGISTRY}/${name}:${TAG}"
  if [[ "${PUSH_LATEST}" == "1" ]]; then
    docker push "${REGISTRY}/${name}:latest"
  fi
done

echo "Done. TAG=${TAG}"
echo "  DISPATCH_API_IMAGE=${REGISTRY}/api:${TAG}"
echo "  DISPATCH_WEB_IMAGE=${REGISTRY}/web:${TAG}"
echo "  DISPATCH_MEDIA_IMAGE=${REGISTRY}/media:${TAG}"
echo "  DISPATCH_ADMIN_IMAGE=${REGISTRY}/admin:${TAG}"
echo "  DISPATCH_BOT_PORTAL_IMAGE=${REGISTRY}/bot-portal:${TAG}"
echo "  DISPATCH_SCALER_IMAGE=${REGISTRY}/scaler:${TAG}"
echo "  DISPATCH_AGENT_IMAGE=${REGISTRY}/agent:${TAG}"

if [[ -n "${CI_JOB_ID:-}" ]]; then
  {
    echo "DISPATCH_IMAGE_TAG=${TAG}"
    echo "DISPATCH_REGISTRY=${REGISTRY}"
  } > build.env
fi

if [[ "${DOCKER_PRUNE}" == "1" ]]; then
  echo "Pruning local Docker images/containers/build cache…"
  # Drop the images we just built/pushed (registry already has them).
  for name in "${IMAGES[@]}"; do
    docker rmi -f "${REGISTRY}/${name}:${TAG}" 2>/dev/null || true
    if [[ "${PUSH_LATEST}" == "1" ]]; then
      docker rmi -f "${REGISTRY}/${name}:latest" 2>/dev/null || true
    fi
  done
  docker container prune -f 2>/dev/null || true
  docker image prune -af 2>/dev/null || true
  docker builder prune -af 2>/dev/null || true
  docker system df 2>/dev/null || true
fi
