#!/usr/bin/env bash
# Loads a CI MySQL the way "make testdb && make seed" loads the local one, but through a
# plain mysql client instead of podman (GitHub Actions gives the job a MySQL 8.4 service
# container, not a container runtime of its own).
#
#   CI_DB_ROOT_PASSWORD=... [CI_DB_HOST=127.0.0.1] [CI_DB_PORT=3306] ./scripts/ci-load-db.sh
#
# The order is the local one: testdata/init/01-schemas.sql (the five schemas and the
# SELECT-only "acore" user), then db/schema/*.sql (the frozen production structure), then
# testdata/seed/*.sql (fixtures of the endpoints). db/schema is only read here: it is never
# edited or regenerated (AGENTS.md).
#
# Variables: CI_DB_HOST, CI_DB_PORT, CI_DB_ROOT_USER (root), CI_DB_ROOT_PASSWORD (the
# password comes from the environment only, like every other password), MYSQL_BIN (default
# "mysql"). When the machine has no client, the client of the mysql image is used instead.
#
# The database is expected to be empty: the fixtures carry explicit ids, so a second load
# into the same database reports a duplicate key. A CI service container is fresh per job.
set -euo pipefail

HOST=${CI_DB_HOST:-127.0.0.1}
PORT=${CI_DB_PORT:-3306}
ROOT_USER=${CI_DB_ROOT_USER:-root}
IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
: "${CI_DB_ROOT_PASSWORD:?CI_DB_ROOT_PASSWORD - the root password of the test database, from the environment only}"

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
INIT_DIR=$ROOT/testdata/init
SCHEMA_DIR=$ROOT/db/schema
SEED_DIR=$ROOT/testdata/seed
# The canonical schemas of internal/platform/db.Schemas.
SCHEMAS=(acore_auth acore_characters acore_playerbots acore_world aowow)

log() { echo "ci-db: $*" >&2; }

# MYSQL_PWD keeps the password out of ps output. The client charset is fixed because the
# fixtures are not ASCII; without it a Cyrillic name arrives as question marks.
export MYSQL_PWD=$CI_DB_ROOT_PASSWORD

# The client command. On a runner without a mysql binary the same client is taken from the
# image, and --network host is what reaches the published port from inside the container.
CLIENT=()
if command -v "${MYSQL_BIN:-mysql}" >/dev/null 2>&1; then
  CLIENT=("${MYSQL_BIN:-mysql}")
elif command -v docker >/dev/null 2>&1; then
  log "no mysql client on the host, taking it from the $IMAGE image"
  CLIENT=(docker run --rm -i --network host -e MYSQL_PWD "$IMAGE" mysql)
else
  log "a mysql client (\$MYSQL_BIN) is needed, or docker to take it from the image"
  exit 1
fi

# client <user> <password> [extra mysql args...]
client() {
  local user=$1 password=$2
  shift 2
  MYSQL_PWD=$password "${CLIENT[@]}" -h "$HOST" -P "$PORT" -u "$user" \
    --default-character-set=utf8mb4 "$@"
}

as_root() { client "$ROOT_USER" "$CI_DB_ROOT_PASSWORD" "$@"; }

# Waits for a real query, not just a socket: right after the container starts the entrypoint
# still runs its own initialization against a temporary server without networking.
wait_ready() {
  local limit=${1:-180}
  local left=$limit
  while [ $left -gt 0 ]; do
    if as_root -N -e 'SELECT 1' >/dev/null 2>&1; then
      log "mysql is ready on $HOST:$PORT"
      return 0
    fi
    sleep 2
    left=$((left - 2))
  done
  log "mysql did not become ready in ${limit}s on $HOST:$PORT"
  return 1
}

# apply <file> pipes one SQL file through the client.
apply() {
  log "loading $(basename -- "$1")"
  if ! as_root < "$1"; then
    log "failed to apply $(basename -- "$1")"
    return 1
  fi
}

# expected_tables counts the CREATE TABLE lines of the snapshot, so the check below compares
# the loaded database with the committed files instead of with a hard-coded number.
expected_tables() {
  cat "$SCHEMA_DIR"/*.sql | grep -c '^CREATE TABLE'
}

table_count() {
  local in_list
  in_list=$(printf "'%s'," "${SCHEMAS[@]}")
  in_list=${in_list%,}
  as_root -N -e "SELECT COUNT(*) FROM information_schema.tables
                 WHERE table_schema IN ($in_list)"
}

wait_ready

log "schemas and user: testdata/init"
apply "$INIT_DIR/01-schemas.sql"

# FOREIGN_KEY_CHECKS=0: the snapshot keeps the creation order of the production mysqldump.
# TIME_ZONE='+00:00': the snapshot renders timestamp defaults in UTC (that is how the dump
# was taken), and loading them in another zone would store different instants. The same two
# settings scripts/testdb.sh uses.
log "structure: db/schema (${#SCHEMAS[@]} files, $(expected_tables) tables)"
shopt -s nullglob
schema_files=("$SCHEMA_DIR"/*.sql)
if [ ${#schema_files[@]} -eq 0 ]; then
  log "$SCHEMA_DIR holds no files - only the empty schemas will remain"
  exit 1
fi
for file in "${schema_files[@]}"; do
  log "loading $(basename -- "$file")"
  if ! { echo 'SET SESSION time_zone = "+00:00"; SET FOREIGN_KEY_CHECKS = 0;'; cat "$file"; echo 'SET FOREIGN_KEY_CHECKS = 1;'; } \
      | as_root; then
    log "failed to apply $(basename -- "$file")"
    exit 1
  fi
done

log "seeds: testdata/seed"
for file in "$SEED_DIR"/*.sql; do
  # The seed files pin their own session (SET NAMES utf8mb4, time_zone '+00:00'), so they go
  # through the client as they are.
  apply "$file"
done

# The gate: the loaded structure has to be the whole snapshot, and the SELECT-only API user
# has to see the fixtures. Anything less means the load failed somewhere in the middle, and
# integration tests would then fail for the wrong reason.
loaded=$(table_count)
if [ "$loaded" -ne "$(expected_tables)" ]; then
  log "$loaded tables were loaded, db/schema has $(expected_tables) - the load stopped halfway"
  exit 1
fi
log "tables: $loaded (matches db/schema)"

for schema in "${SCHEMAS[@]}"; do
  as_root -N -e "SELECT 1 FROM information_schema.tables WHERE table_schema='$schema' LIMIT 1" >/dev/null \
    || { log "schema $schema is empty"; exit 1; }
done

characters=$(client acore acore -N -e 'SELECT COUNT(*) FROM acore_characters.characters' 2>/dev/null || echo 'no access')
if [ "$characters" = "no access" ]; then
  log "the acore user cannot read acore_characters - the API tests will fail on permissions"
  exit 1
fi
log "acore (SELECT only) reads the database: characters $characters"

log "done"
