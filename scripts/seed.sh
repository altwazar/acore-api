#!/usr/bin/env bash
# Loads testdata/seed/*.sql into the test database of the acore-api-testdb container.
#
# The fixtures are minimal sets of rows taken from the research database by
# scripts/make-seed.sh (see testdata/seed/README.md), so they are loaded after the structure
# from db/schema. They are plain INSERT statements with explicit ids: loading them twice into
# the same database reports a duplicate key, use "make testdb-reset" for a clean base.
set -euo pipefail

CONTAINER=${DB_CONTAINER_NAME:-acore-api-testdb}
ROOT_PASSWORD=${DB_ROOT_PASSWORD:-acore}
SEED_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)/testdata/seed

log() { echo "seed: $*" >&2; }

if [ -z "$(podman ps -q --filter name="^${CONTAINER}$")" ]; then
  log "start the database first: make testdb"
  exit 1
fi

shopt -s nullglob
files=("${SEED_DIR}"/*.sql)
if [ ${#files[@]} -eq 0 ]; then
  log "no files in ${SEED_DIR} - there are no seeds yet"
  exit 0
fi

for file in "${files[@]}"; do
  log "loading $(basename -- "$file")"
  podman exec -i "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD" < "$file"
done
log "done"
