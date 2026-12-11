#!/usr/bin/env bash
# Checks that the test database structure fully matches the production reference:
#
#   1. mysqldump --no-data from both sides with the same client (mysqldump 8.4.x of the
#      mysql:8.4 image), the headers are removed and the DDL is compared line by line -
#      the diff must be empty;
#   2. fingerprints through information_schema on both servers: table counts, per-schema
#      MD5 over all columns (type/nullable/default/charset/collation) and over all index
#      parts, engine and collation distribution, and the absence of views/routines.
#
#   RESEARCH_DB_HOST=... [RESEARCH_DB_PORT=3306] RESEARCH_DB_USER=... RESEARCH_DB_PASSWORD=... \
#     ./scripts/verify-schema.sh            # test container: acore-api-testdb (make testdb)
#
# The test side can be overridden with TEST_DB_CONTAINER/DB_ROOT_PASSWORD.
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
CONTAINER=${TEST_DB_CONTAINER:-${DB_CONTAINER_NAME:-acore-api-testdb}}
ROOT_PASSWORD=${DB_ROOT_PASSWORD:-acore}

: "${RESEARCH_DB_HOST:?RESEARCH_DB_HOST - the address of the production MySQL (see the stage plan)}"
: "${RESEARCH_DB_PORT:=3306}"
: "${RESEARCH_DB_USER:?RESEARCH_DB_USER - the research user, SELECT only}"
: "${RESEARCH_DB_PASSWORD:?RESEARCH_DB_PASSWORD - its password, from the environment, not from the repository}"

SCHEMAS=(acore_auth acore_characters acore_playerbots acore_world aowow)
WORK=$(TMPDIR=/tmp/opencode mktemp -d)

log() { echo "verify-schema: $*" >&2; }

# The same SQL runs against both servers: information_schema only, no data is read.
# Fingerprint of the schema set as a whole: MD5 over the ordered "table:column:definition"
# lines. group_concat_max_len keeps the whole ~28k columns in one value.
#
# column_default is deliberately not fingerprinted: information_schema renders timestamp
# defaults in the server's system time zone (production +07, the container UTC) and
# ignores the session's time_zone, so the value is server noise, not structure. Defaults
# are compared exactly by the DDL diff above: mysqldump always renders DDL with its own
# session in UTC, so both sides print the same instant (testdb.sh loads db/schema with
# +00:00 for the same reason).
meta_sql() {
  cat <<'SQL'
SET SESSION group_concat_max_len = 67108864;
SELECT 'tables', table_schema, table_type, engine, table_collation, COUNT(*)
FROM information_schema.tables
WHERE table_schema IN (SCHEMAS)
GROUP BY table_schema, table_type, engine, table_collation
ORDER BY table_schema, table_type, engine, table_collation;
SELECT 'columns_fp', table_schema, COUNT(*), MD5(GROUP_CONCAT(
  CONCAT_WS(':', table_name, ordinal_position, column_name, data_type, column_type,
            IFNULL(character_set_name, '~'), IFNULL(collation_name, '~'), is_nullable,
            extra, generation_expression)
  ORDER BY table_schema, table_name, ordinal_position SEPARATOR ','))
FROM information_schema.columns
WHERE table_schema IN (SCHEMAS)
GROUP BY table_schema ORDER BY table_schema;
SELECT 'indexes_fp', table_schema, COUNT(*), MD5(GROUP_CONCAT(
  CONCAT_WS(':', table_name, index_name, non_unique, index_type, seq_in_index,
            IFNULL(column_name, '~'), IFNULL(sub_part, '~'), nullable, is_visible)
  ORDER BY table_schema, table_name, index_name, seq_in_index SEPARATOR ','))
FROM information_schema.statistics
WHERE table_schema IN (SCHEMAS)
GROUP BY table_schema ORDER BY table_schema;
SELECT 'other_objects', table_schema, table_type, COUNT(*)
FROM information_schema.tables
WHERE table_schema IN (SCHEMAS) AND table_type <> 'BASE TABLE'
GROUP BY table_schema, table_type ORDER BY table_schema;
SQL
}

in_list=$(printf "'%s'," "${SCHEMAS[@]}")
in_list=${in_list%,}
meta_query=$(meta_sql)
meta_query=${meta_query//SCHEMAS/$in_list}

production_sql() {
  podman run --rm -e MYSQL_PWD="$RESEARCH_DB_PASSWORD" "$IMAGE" \
    mysql -h "$RESEARCH_DB_HOST" -P "$RESEARCH_DB_PORT" -u "$RESEARCH_DB_USER" "$@"
}

test_sql() {
  podman exec "$CONTAINER" mysql -u root -p"$ROOT_PASSWORD" "$@"
}

production_dump() {
  podman run --rm -e MYSQL_PWD="$RESEARCH_DB_PASSWORD" "$IMAGE" \
    mysqldump -h "$RESEARCH_DB_HOST" -P "$RESEARCH_DB_PORT" -u "$RESEARCH_DB_USER" \
    --no-data --skip-lock-tables --no-tablespaces "$1"
}

test_dump() {
  podman exec "$CONTAINER" mysqldump -u root -p"$ROOT_PASSWORD" \
    --no-data --skip-lock-tables --no-tablespaces "$1"
}

# The mysqldump headers differ between hosts by design (host, timestamp), the DDL that
# follows must be identical. AUTO_INCREMENT= stays in the comparison on purpose.
#
# One deliberate normalization: a production column created with a bare "COLLATE x"
# (an ALTER TABLE in the schema's history) prints without "CHARACTER SET", but replaying
# the same DDL through CREATE TABLE records an explicit charset, and SHOW CREATE then
# prints "CHARACTER SET x COLLATE x_y". information_schema sees no difference: a collation
# belongs to one charset, so "CHARACTER SET x COLLATE x_y" and "COLLATE x_y" are the same
# column. The fingerprint check below compares exactly that, and here we collapse the
# redundant "CHARACTER SET x" (a collation name always starts with its charset name).
normalize() {
  sed -e '/^--/d' -e '/^\/\*!/d' \
      -e 's/ CHARACTER SET \([a-z0-9_]\+\) COLLATE \1_/\ COLLATE \1_/'
}

failures=0

log "comparing the structure of $CONTAINER with the production $RESEARCH_DB_HOST:$RESEARCH_DB_PORT"

for schema in "${SCHEMAS[@]}"; do
  production_dump "$schema" | normalize > "$WORK/$schema.production.sql"
  test_dump "$schema" | normalize > "$WORK/$schema.test.sql"
  if diff -u "$WORK/$schema.production.sql" "$WORK/$schema.test.sql" > "$WORK/$schema.diff"; then
    log "$schema: the DDL matches ($(grep -c '^CREATE TABLE' "$WORK/$schema.test.sql") tables)"
  else
    log "$schema: the DDL DIFFERS, first lines of the diff:"
    head -40 "$WORK/$schema.diff" >&2
    failures=$((failures + 1))
  fi
done

production_sql -N -e "$meta_query" | sort > "$WORK/meta.production"
test_sql -N -e "$meta_query" | sort > "$WORK/meta.test"
if diff -u "$WORK/meta.production" "$WORK/meta.test" > "$WORK/meta.diff"; then
  log "the information_schema fingerprints match"
else
  log "the information_schema DIFFERS:"
  head -40 "$WORK/meta.diff" >&2
  failures=$((failures + 1))
fi

if [ "$failures" -gt 0 ]; then
  log "the comparison failed ($failures blocks), material: $WORK"
  exit 1
fi

log "the test database structure matches the production one exactly; comparison material: $WORK"
