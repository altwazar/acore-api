#!/usr/bin/env bash
# Loads testdata/seed/*.sql into the test database of the acore-api-testdb container.
#
# Seeds appear together with the tables they fill: the DDL comes from db/schema in the
# sqlc stage, so for now the directory may be empty and the script only checks that the
# database is up.
set -euo pipefail

CONTAINER=${DB_CONTAINER_NAME:-acore-api-testdb}
ROOT_PASSWORD=${DB_ROOT_PASSWORD:-acore}
SEED_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)/testdata/seed

log() { echo "seed: $*" >&2; }

if [ -z "$(podman ps -q --filter name="^${CONTAINER}$")" ]; then
  log "сначала поднимите базу: make testdb"
  exit 1
fi

shopt -s nullglob
files=("${SEED_DIR}"/*.sql)
if [ ${#files[@]} -eq 0 ]; then
  log "нет файлов в ${SEED_DIR} — сидов пока нет"
  exit 0
fi

for file in "${files[@]}"; do
  log "загружаю $(basename -- "$file")"
  podman exec -i "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD" < "$file"
done
log "готово"
