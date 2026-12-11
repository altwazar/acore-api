#!/usr/bin/env bash
# Dumps the structure (without data) of the five production schemas into discovery/schema.
#
#   RESEARCH_DB_HOST=... [RESEARCH_DB_PORT=3306] RESEARCH_DB_USER=... RESEARCH_DB_PASSWORD=... \
#     ./scripts/dump-schema.sh
#
# The research user (SELECT only) and the production address live in the environment, the
# password never gets into the repository. The dumps are working material for
# scripts/prep-schema.sh and are not committed (.gitignore: discovery/schema/). The
# committed source of truth for the structure is db/schema.
#
# The client is mysqldump from the mysql:8.4 image: the same 8.4.x as the production
# server, so the DDL comes out exactly as the server sees it. The flags follow from the
# rights of the research user: --no-data (no data), --skip-lock-tables (no LOCK TABLES
# privilege), --no-tablespaces (no PROCESS privilege).
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUT_DIR=$ROOT/discovery/schema

: "${RESEARCH_DB_HOST:?RESEARCH_DB_HOST - the address of the production MySQL (see the stage plan)}"
: "${RESEARCH_DB_PORT:=3306}"
: "${RESEARCH_DB_USER:?RESEARCH_DB_USER - the research user, SELECT only}"
: "${RESEARCH_DB_PASSWORD:?RESEARCH_DB_PASSWORD - its password, from the environment, not from the repository}"

# The canonical schemas of internal/platform/db.Schemas.
SCHEMAS=(acore_auth acore_characters acore_playerbots acore_world aowow)

log() { echo "dump-schema: $*" >&2; }

mysql_query() {
  # MYSQL_PWD instead of -p: the password is not visible in the container's command line.
  podman run --rm -e MYSQL_PWD="$RESEARCH_DB_PASSWORD" "$IMAGE" \
    mysql -h "$RESEARCH_DB_HOST" -P "$RESEARCH_DB_PORT" -u "$RESEARCH_DB_USER" "$@"
}

mkdir -p "$OUT_DIR"

# The defaults for charset/collation of the schemas themselves: mysqldump without
# --databases does not write CREATE DATABASE, but db/schema needs them exactly as in
# production. defaults.tsv is the input for prep-schema.sh.
in_list=$(printf "'%s'," "${SCHEMAS[@]}")
in_list=${in_list%,}
mysql_query -N -e "
SELECT schema_name, default_character_set_name, default_collation_name
FROM information_schema.schemata
WHERE schema_name IN ($in_list)
ORDER BY schema_name;" > "$OUT_DIR/defaults.tsv"
if [ "$(wc -l < "$OUT_DIR/defaults.tsv")" -ne "${#SCHEMAS[@]}" ]; then
  log "the production database did not give the defaults of all five schemas"
  exit 1
fi

for schema in "${SCHEMAS[@]}"; do
  log "dumping the structure of $schema"
  podman run --rm -e MYSQL_PWD="$RESEARCH_DB_PASSWORD" "$IMAGE" \
    mysqldump -h "$RESEARCH_DB_HOST" -P "$RESEARCH_DB_PORT" -u "$RESEARCH_DB_USER" \
    --no-data --skip-lock-tables --no-tablespaces "$schema" > "$OUT_DIR/$schema.sql"
  tables=$(grep -c '^DROP TABLE IF EXISTS' "$OUT_DIR/$schema.sql" || true)
  log "$schema: $tables tables"
  [ "$tables" -gt 0 ] || { log "the dump of $schema holds not a single table, something is wrong"; exit 1; }
done

# The structure is tables only: no views, procedures or functions. The check protects
# against a silent change in production, prep-schema.sh does not expect anything else.
others=$(mysql_query -N -e "
SELECT (SELECT COUNT(*) FROM information_schema.tables
        WHERE table_schema IN ($in_list) AND table_type <> 'BASE TABLE')
     + (SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema IN ($in_list))
     + (SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema IN ($in_list));")
if [ "$others" != "0" ]; then
  log "the production database has views or routines ($others) - they have to join the dump"
  exit 1
fi

log "done: $OUT_DIR"
