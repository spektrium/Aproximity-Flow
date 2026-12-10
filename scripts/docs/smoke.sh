#!/bin/sh
set -eu
image=${1:?Pass the docs image}
container=$(docker run -d --read-only --network none --cap-drop ALL \
    --security-opt no-new-privileges --tmpfs /tmp:rw,noexec,nosuid,nodev,size=16m,mode=1777 "$image")
trap 'docker rm -f "$container" >/dev/null' EXIT
for attempt in 1 2 3 4 5 6 7 8 9 10; do
    if docker exec "$container" wget -Y off -q -O - http://127.0.0.1:8080/healthz | grep -qx ok; then
        break
    fi
    if [ "$attempt" = 10 ]; then
        docker logs "$container" >&2
        exit 1
    fi
    sleep 1
done
get() { docker exec "$container" wget -Y off -q -O - "http://127.0.0.1:8080$1"; }
get /versions/ | grep -q 'Версии документации'
landing=$(get /)
case "$landing" in
    *'/stable/'*) route=/stable ;;
    *'/preview/'*) route=/preview ;;
    *) echo "Unexpected docs landing" >&2; exit 1 ;;
esac
get "$route/" | grep -q 'Документация Aproximity Flow'
get "$route/portal/recipes/" | grep -q 'Рецепты пайплайнов'
get "$route/search/search_index.json" > /dev/null
test "$(docker exec "$container" id -u)" != 0
echo "Docs image smoke passed: $route"
