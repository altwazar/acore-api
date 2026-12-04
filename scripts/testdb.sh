#!/usr/bin/env bash
# Test database for acore-api: MySQL 8.4 in podman.
#
#   ./scripts/testdb.sh start    create or restart the container and wait for readiness
#   ./scripts/testdb.sh stop     stop the container (the volume with the data is kept)
#   ./scripts/testdb.sh reset    remove the container and its volume
#   ./scripts/testdb.sh status   is it running?
#   ./scripts/testdb.sh exec     open a mysql shell inside the container
#
# Only SELECT is granted to the test user, so any write in a test fails loudly. The data
# lives in a named volume: restarting the container keeps the schemas, removing it
# re-runs testdata/init.
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
CONTAINER=${DB_CONTAINER_NAME:-acore-api-testdb}
NAME=${DB_NAME:-acore}
PASSWORD=${DB_PASSWORD:-acore}
ROOT_PASSWORD=${DB_ROOT_PASSWORD:-acore}
PORT=${DB_PORT:-3307}
# A separate volume per port: a reset cannot destroy the data of another container.
VOLUME=${DB_VOLUME:-${CONTAINER}-data-${PORT}}
# Absolute path: podman needs it, and it does not depend on where make is called from.
INIT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)/testdata/init

log() { echo "testdb: $*" >&2; }

running() { [ -n "$(podman ps -q --filter name="^${CONTAINER}$")" ]; }

exists() { [ -n "$(podman ps -aq --filter name="^${CONTAINER}$")" ]; }

# mysqladmin ping without credentials is refused by MySQL 8.4, so the probe logs in as
# root. During the first start the entrypoint runs a temporary server without networking,
# so a TCP ping only succeeds once testdata/init has finished.
ready() {
  podman exec "$CONTAINER" mysqladmin ping -h 127.0.0.1 -u root -p"$ROOT_PASSWORD" --silent >/dev/null 2>&1
}

# Waits until MySQL answers a real query, not just ping: the first start creates the data
# directory and runs testdata/init, which takes tens of seconds.
wait_ready() {
  # bash 5.3 parses `local a=${1:-x} b=$a` as an array bound, so the default and the
  # derived value are set separately.
  local limit=${1:-120}
  local left=$limit
  while [ $left -gt 0 ]; do
    if running && ready; then
      log "mysql готов на 127.0.0.1:${PORT}"
      return 0
    fi
    sleep 2
    left=$((left - 2))
  done
  log "mysql не готов за ${limit}s, последние строки журнала:"
  podman logs --tail=20 "$CONTAINER" >&2 || true
  return 1
}

start() {
  if running && ready; then
    log "уже работает: ${CONTAINER} (127.0.0.1:${PORT})"
    return 0
  fi

  # An old container with the same name may hold the port and an outdated set of
  # parameters, so it is replaced. The volume is not touched.
  if exists; then
    log "переиспользую контейнер ${CONTAINER}"
    podman rm -f "$CONTAINER" >/dev/null
  fi

  log "поднимаю ${IMAGE} на 127.0.0.1:${PORT}"
  podman run -d --name "$CONTAINER" \
    --publish "127.0.0.1:${PORT}:3306" \
    --env MYSQL_ROOT_PASSWORD="$ROOT_PASSWORD" \
    --env MYSQL_DATABASE="$NAME" \
    --env MYSQL_USER="$NAME" \
    --env MYSQL_PASSWORD="$PASSWORD" \
    --volume "${VOLUME}:/var/lib/mysql" \
    --volume "${INIT_DIR}:/docker-entrypoint-initdb.d:ro,Z" \
    "$IMAGE" \
    --character-set-server=utf8mb4 \
    --collation-server=utf8mb4_general_ci >/dev/null

  wait_ready
}

stop() {
  if exists; then
    podman stop "$CONTAINER" >/dev/null
    log "остановлен ${CONTAINER}, данные в томе ${VOLUME}"
  else
    log "контейнера ${CONTAINER} нет"
  fi
}

reset() {
  if exists; then
    podman rm -f "$CONTAINER" >/dev/null
    log "контейнер ${CONTAINER} удалён"
  fi
  if podman volume exists "$VOLUME"; then
    podman volume rm "$VOLUME" >/dev/null
    log "том ${VOLUME} удалён"
  fi
}

status() {
  if running; then
    log "работает: ${CONTAINER} 127.0.0.1:${PORT}"
    podman ps --filter name="^${CONTAINER}$" --format '{{.Status}}  {{.Ports}}'
  elif exists; then
    log "остановлен: ${CONTAINER}"
  else
    log "не создан: ${CONTAINER}"
    return 1
  fi
}

shell() {
  running || { log "сначала make testdb"; exit 1; }
  podman exec -it "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD"
}

case ${1:-start} in
  start)  start ;;
  stop)   stop ;;
  reset)  reset ;;
  status) status ;;
  exec)   shell ;;
  *)      echo "использование: $0 {start|stop|reset|status|exec}" >&2; exit 2 ;;
esac
