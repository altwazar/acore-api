#!/usr/bin/env bash
# Derives the sqlc schema subset from the frozen snapshot db/schema (see AGENTS.md).
#
# db/schema is never edited and never handed to the generator directly: sqlc names an
# inline ENUM type "<table>_<column>" without the schema qualifier (internal/sql/catalog
# defineColumn), and every azerothcore schema has its own updates/updates_include tables
# with the state column - parsing two schema files into one analyzer collides on
# updates_state and updates_include_state. The bookkeeping tables are an internal detail
# of the azerothcore updater; the API reads none of them, so the derived copies simply
# omit them. Everything else is byte-for-byte what the snapshot has.
#
# Usage: ./scripts/gen-sqlc-schema.sh        (run before make sqlc; make sqlc runs it)
set -euo pipefail

cd "$(dirname "$0")/.."

SRC=db/schema
OUT=db/sqlc

# The aowow reference is 202 tables and the API reads a few of them, so the copy for
# the generator keeps only the ones the queries name. Two reasons, both measured:
#
#   * the generator folds a leading underscore out of a column name, and some aowow
#     tables keep both spellings of a column - aowow.aowow_item_stats has mlehitrtng
#     and _mlehitrtng, which become one Go field - so parsing the whole reference
#     produces models.go that does not compile;
#   * two hundred tables no query touches only make the generator slower.
#
# The list grows by one name when a feature starts reading another reference table.
AOWOW_TABLES="aowow_achievement aowow_talents"

echo "строю подмножество схем для sqlc: $SRC -> $OUT"
mkdir -p "$OUT"

for f in "$SRC"/*.sql; do
  name=$(basename "$f")
  if [ "$name" = "aowow.sql" ]; then
    # Keep the listed tables byte for byte; the rest of the reference is dropped, the
    # same statement-block scanner as above (a block ends on a line ") ;").
    # gawk and mawk both refuse "(" inside a bracket class, so the table name is read
    # by splitting the CREATE line on backticks instead of matching a regexp:
    # parts are ["CREATE TABLE ", "aowow", ".", "<table>", ...]. The prefix test is 13
    # characters: "CREATE TABLE ".
    awk -v want="$AOWOW_TABLES" '
      BEGIN { n = split(want, names, " "); for (i = 1; i <= n; i++) keep_table[names[i]] = 1 }
      {
        # The file header (the comment block and CREATE DATABASE) stays: sqlc learns the
        # schema name from it, which is why the copy is not just a list of tables.
        if (!seen && substr($0, 1, 13) != "CREATE TABLE " && substr($0, 1, 5) != "DROP ") { print; next }
        if (substr($0, 1, 13) == "CREATE TABLE ") {
          seen = 1
          split($0, parts, "`")
          if (parts[2] == "aowow") keep = (parts[4] in keep_table)
        }
        if (keep) print
        if (keep && /^\).*;$/) keep = 0
      }
    ' "$f" > "$OUT/$name"
  else
    awk '
      # DROP/CREATE of the updater bookkeeping tables: skip the whole statement block.
      /^DROP TABLE IF EXISTS `[^`]+`\.`(updates|updates_include)`;$/ { skip_drop=1; next }
      /^CREATE TABLE `[^`]+`\.`(updates|updates_include)`/ { skip_create=1 }
      skip_create {
        if (/^\).*;$/) { skip_create=0 }
        next
      }
      { print }
    ' "$f" > "$OUT/$name"
  fi
  echo "  $OUT/$name ($(grep -c '^CREATE TABLE' "$OUT/$name") таблиц)"
done

cat > "$OUT/README.md" <<'HDR'
# Подмножество схем для sqlc

Сгенерировано `scripts/gen-sqlc-schema.sh` из замороженного слепка `db/schema/` - руками
не править, не коммитить отдельно от него. Копии побайтово совпадают со слепком, кроме
сервисных таблиц `updates` и `updates_include`: sqlc называет inline ENUM-типы как
`<таблица>_<колонка>` без имени схемы, а свои `updates.state` есть в каждой схеме
azerothcore, поэтому два файла слепка в одном анализаторе столкуются на `updates_state`.
Эти таблицы - внутренность апдейтера azerothcore, API их не читает.

Копия `aowow.sql` держит только справочные таблицы, которые читают запросы
(список `AOWOW_TABLES` в скрипте): генератор стирает ведущее подчёркивание имени
колонки, а в части таблиц aowow есть и `mlehitrtng`, и `_mlehitrtng` - целиком
справочник даёт models.go, который не компилируется. DDL включённых таблиц -
побайтово слепок.
HDR

echo "готово"
