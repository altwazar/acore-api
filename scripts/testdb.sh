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
# re-runs testdata/init, and the first start of a fresh volume loads the production
# structure from db/schema.
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
CONTAINER=${DB_CONTAINER_NAME:-acore-api-testdb}
NAME=${DB_NAME:-acore}
PASSWORD=${DB_PASSWORD:-acore}
ROOT_PASSWORD=${DB_ROOT_PASSWORD:-acore}
PORT=${DB_PORT:-3307}
# A named volume per port: a reset cannot destroy the data of another container.
VOLUME=${DB_VOLUME:-${CONTAINER}-data-${PORT}}
# Absolute paths: podman needs them, and they do not depend on where make is called from.
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
INIT_DIR=$ROOT/testdata/init
SCHEMA_DIR=$ROOT/db/schema
# The canonical schemas of internal/platform/db.Schemas.
SCHEMAS=(acore_auth acore_characters acore_playerbots acore_world aowow)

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
      log "mysql is ready on 127.0.0.1:${PORT}"
      return 0
    fi
    sleep 2
    left=$((left - 2))
  done
  log "mysql did not become ready in ${limit}s, the last log lines:"
  podman logs --tail=20 "$CONTAINER" >&2 || true
  return 1
}

# table_count lists the tables of the five schemas: if all five have tables, the volume
# already carries the production structure; if none does, it is fresh. Anything between
# is a half-failed load - apply again, DROP TABLE IF EXISTS makes it idempotent.
table_count() {
  podman exec "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD" -N -e \
    "SELECT COUNT(*) FROM information_schema.tables
     WHERE table_schema IN ('acore_auth','acore_characters','acore_playerbots','acore_world','aowow')" \
    2>/dev/null
}

schemas_with_tables() {
  podman exec "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD" -N -e \
    "SELECT COUNT(DISTINCT table_schema) FROM information_schema.tables
     WHERE table_schema IN ('acore_auth','acore_characters','acore_playerbots','acore_world','aowow')" \
    2>/dev/null
}

# apply_schema loads db/schema/*.sql into a fresh volume. An existing set of tables is
# left alone, so a restart does not wipe the seeded data; after a failed load recreate
# the volume with make testdb-reset. db/schema is the reference snapshot of the
# production structure (AGENTS.md) - it is never adjusted here to fit tests.
apply_schema() {
  local filled
  filled=$(schemas_with_tables) || true
  if [ "${filled:-0}" -ge "${#SCHEMAS[@]}" ]; then
    log "the structure is already in the volume ($(table_count) tables), skipping db/schema"
    return 0
  fi
  if [ "${filled:-0}" -gt 0 ]; then
    log "the volume holds only $filled of the ${#SCHEMAS[@]} schemas - loading db/schema"
  fi

  shopt -s nullglob
  local files=("$SCHEMA_DIR"/*.sql)
  if [ ${#files[@]} -eq 0 ]; then
    log "$SCHEMA_DIR holds no files - only the empty schemas of testdata/init will remain"
    return 0
  fi

  log "applying the test database structure from db/schema (${#files[@]} files)"
  for file in "${files[@]}"; do
    # FOREIGN_KEY_CHECKS=0: the dump keeps the creation order of the production mysqldump,
    # and db/schema itself is pure DDL without SET wrappers (convenient for sqlc).
    # TIME_ZONE='+00:00': mysqldump writes timestamp defaults in UTC (its own session was
    # in UTC); loading them in the container's local time would shift the stored defaults.
    if ! { echo 'SET SESSION time_zone = "+00:00"; SET FOREIGN_KEY_CHECKS = 0;'; cat "$file"; echo 'SET FOREIGN_KEY_CHECKS = 1;'; } \
        | podman exec -i "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD"; then
      log "failed to apply $(basename -- "$file"); recreate the volume: make testdb-reset"
      return 1
    fi
  done
  log "structure loaded, tables: $(table_count)"
}

start() {
  if running && ready; then
    log "already running: ${CONTAINER} (127.0.0.1:${PORT})"
    return 0
  fi

  # An old container with the same name may hold the port and an outdated set of
  # parameters, so it is replaced. The volume is not touched.
  if exists; then
    log "reusing the container ${CONTAINER}"
    podman rm -f "$CONTAINER" >/dev/null
  fi

  log "starting ${IMAGE} on 127.0.0.1:${PORT}"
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
  apply_schema
}

stop() {
  if exists; then
    podman stop "$CONTAINER" >/dev/null
    log "${CONTAINER} stopped, the data stays in the volume ${VOLUME}"
  else
    log "there is no container ${CONTAINER}"
  fi
}

reset() {
  if exists; then
    podman rm -f "$CONTAINER" >/dev/null
    log "the container ${CONTAINER} is removed"
  fi
  if podman volume exists "$VOLUME"; then
    podman volume rm "$VOLUME" >/dev/null
    log "the volume ${VOLUME} is removed"
  fi
}

status() {
  if running; then
    log "running: ${CONTAINER} 127.0.0.1:${PORT}"
    podman ps --filter name="^${CONTAINER}$" --format '{{.Status}}  {{.Ports}}'
  elif exists; then
    log "stopped: ${CONTAINER}"
  else
    log "not created: ${CONTAINER}"
    return 1
  fi
}

shell() {
  running || { log "run make testdb first"; exit 1; }
  podman exec -it "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD"
}

case ${1:-start} in
  start)  start ;;
  stop)   stop ;;
  reset)  reset ;;
  status) status ;;
  exec)   shell ;;
  *)      echo "usage: $0 {start|stop|reset|status|exec}" >&2; exit 2 ;;
esac
