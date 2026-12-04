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

echo "строю подмножество схем для sqlc: $SRC -> $OUT"
mkdir -p "$OUT"

for f in "$SRC"/*.sql; do
  name=$(basename "$f")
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
  echo "  $OUT/$name"
done

cat > "$OUT/README.md" <<'HDR'
# Подмножество схем для sqlc

Сгенерировано `scripts/gen-sqlc-schema.sh` из замороженного слепка `db/schema/` - руками
не править, не коммитить отдельно от него. Копии побайтово совпадают со слепком, кроме
сервисных таблиц `updates` и `updates_include`: sqlc называет inline ENUM-типы как
`<таблица>_<колонка>` без имени схемы, а свои `updates.state` есть в каждой схеме
azerothcore, поэтому два файла слепка в одном анализаторе столкуются на `updates_state`.
Эти таблицы - внутренность апдейтера azerothcore, API их не читает.
HDR

echo "готово"
