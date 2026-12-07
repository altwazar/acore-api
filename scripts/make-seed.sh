#!/usr/bin/env bash
# Exports the fixture rows listed in testdata/seed/manifest.tsv from the research database
# into testdata/seed/*.sql (fixtures of the character endpoints, see testdata/seed/README.md).
#
#   RESEARCH_DB_HOST=... [RESEARCH_DB_PORT=3306] RESEARCH_DB_USER=... RESEARCH_DB_PASSWORD=... \
#     ./scripts/make-seed.sh
#
# mysqldump is not used on purpose:
#   - acore_auth.account stores password hashes (salt/verifier/session_key/totp_secret) and
#     personal data (email/reg_mail/last_ip/last_attempt_ip); mysqldump cannot skip columns,
#     here the column list is explicit and the hashes/mail/IPs are replaced by constants;
#   - free-text player notes (guild info/motd, guild_member pnote/offnote) are not part of
#     the API and are skipped;
#   - engine state of characters (taximask/exploredZones/equipmentCache) is not exposed by
#     the API and would only bloat the fixture;
#   - one INSERT per row keeps the generated files reviewable in git.
#
# Output is deterministic: the same rows produce byte-identical files, so git diff after
# `make seed-gen` shows real changes only.
#
# Values are read as TSV and quoted by this script, so every exported value must be printable
# ASCII without a quote or a backslash, and numeric columns must look numeric: anything else
# stops the script instead of producing a broken INSERT. The research user needs SELECT only.
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
SEED_DIR=$ROOT/testdata/seed
MANIFEST=$SEED_DIR/manifest.tsv

: "${RESEARCH_DB_HOST:?RESEARCH_DB_HOST - адрес боевого MySQL (см. план этапа)}"
: "${RESEARCH_DB_PORT:=3306}"
: "${RESEARCH_DB_USER:?RESEARCH_DB_USER - пользователь исследования, только SELECT}"
: "${RESEARCH_DB_PASSWORD:?RESEARCH_DB_PASSWORD - его пароль, из окружения, не из репозитория}"

log() { echo "make-seed: $*" >&2; }
die() { log "$*"; exit 1; }

mysql_query() {
  # MYSQL_PWD instead of -p: the password is not visible in the container's command line.
  # --batch -N: TSV without a header, tabs/newlines/backslashes escaped, NULL as NULL token.
  podman run --rm -e MYSQL_PWD="$RESEARCH_DB_PASSWORD" "$IMAGE" \
    mysql -h "$RESEARCH_DB_HOST" -P "$RESEARCH_DB_PORT" -u "$RESEARCH_DB_USER" \
    --batch -N --default-character-set=utf8mb4 "$@"
}

# ------------------------------------------------------------------ the selection

[ -f "$MANIFEST" ] || die "нет манифеста $MANIFEST"

CHAR_IDS=()
EXTRA_ACCOUNT_IDS=()
while IFS=$'\t' read -r kind id _; do
  case "$kind" in
    ''|'#'*) continue ;;
    character) CHAR_IDS+=("$id") ;;
    account) EXTRA_ACCOUNT_IDS+=("$id") ;;
    *) die "манифест: неизвестный kind '$kind' (строка '$kind $id')" ;;
  esac
done < <(grep -v '^[[:space:]]*#' "$MANIFEST")
[ ${#CHAR_IDS[@]} -gt 0 ] || die "в манифесте нет ни одной строки character"

ids_of() { local IFS=,; echo "${*}"; }
# join_by_comma "a" "b" -> "a, b" (used for the SQL column and select lists)
join_by_comma() {
  local out=$1
  shift
  local x
  for x in "$@"; do out="$out, $x"; done
  printf '%s\n' "$out"
}
CHAR_IN=$(ids_of "${CHAR_IDS[@]}")
EXTRA_IN=0
[ ${#EXTRA_ACCOUNT_IDS[@]} -gt 0 ] && EXTRA_IN=$(ids_of "${EXTRA_ACCOUNT_IDS[@]}")

# Closure of the selection: the accounts that own the selected characters, the guilds
# the selected characters belong to (a guild is exported whole, with all its ranks) and
# the arena teams the selected characters are members of or captains of. The captain of
# a team is always in the selection (the manifest closes under it), so an exported team
# never has a captainGuid that points outside the fixtures. The other members of a team
# are not selected: team rosters are partial like guild rosters.
mapfile -t ACCOUNTS < <(mysql_query -N -e "
SELECT DISTINCT account FROM acore_characters.characters WHERE guid IN ($CHAR_IN)
UNION
SELECT id FROM acore_auth.account WHERE id IN ($EXTRA_IN)
ORDER BY 1;")
mapfile -t GUILDS < <(mysql_query -N -e "
SELECT DISTINCT guildid FROM acore_characters.guild_member
WHERE guid IN ($CHAR_IN) ORDER BY 1;")
mapfile -t TEAMS < <(mysql_query -N -e "
SELECT arenaTeamId FROM acore_characters.arena_team WHERE captainGuid IN ($CHAR_IN)
UNION
SELECT arenaTeamId FROM acore_characters.arena_team_member WHERE guid IN ($CHAR_IN)
ORDER BY 1;")
[ ${#ACCOUNTS[@]} -gt 0 ] || die "боевая база не вернула аккаунтов для выбранных персонажей"
ACCOUNT_IN=$(ids_of "${ACCOUNTS[@]}")
GUILD_IN=0
[ ${#GUILDS[@]} -gt 0 ] && GUILD_IN=$(ids_of "${GUILDS[@]}")
TEAM_IN=0
[ ${#TEAMS[@]} -gt 0 ] && TEAM_IN=$(ids_of "${TEAMS[@]}")

log "персонажей ${#CHAR_IDS[@]}, аккаунтов ${#ACCOUNTS[@]}, гильдий ${#GUILDS[@]}, команд ${#TEAMS[@]}"

# ------------------------------------------------------------------ export

# A column of an exported table is "name:kind[:expr]":
#   n number, required   N number, nullable   q text, required   Q text, nullable
#   c a constant: expr is written into the INSERT as is and is not selected
# For n/N/q/Q the selected expression is `name`, or expr when it is given.
AWK_INSERT=$(
cat <<'AWK'
BEGIN {
  FS = "\t"
  n = split(spec, e, ";")
  if (e[n] == "") n--
  for (i = 1; i <= n; i++) {
    split(e[i], p, ":")
    for (j = 1; j <= 3; j++) gsub(/^[ \t]+|[ \t]+$/, "", p[j])
    kind[i] = p[2]; expr[i] = p[3]
  }
  print "-- Fixture of the character endpoints of acore-api."
  print "-- Generated by scripts/make-seed.sh from the research database, do not edit by hand:"
  print "-- the rows are listed in testdata/seed/manifest.tsv, see testdata/seed/README.md."
  print "-- Password hashes, e-mail addresses and client IPs of acore_auth.account are"
  print "-- replaced by constants, player notes and engine blobs are not exported."
  print "-- The session time zone is pinned: timestamps are exported as UTC text and must be"
  print "-- read back as UTC, otherwise the import shifts creation_date and joindate."
  print "SET SESSION time_zone = '+00:00';"
  print "SET NAMES utf8mb4;"
  print ""
}
{
  values = ""
  f = 0
  for (i = 1; i <= n; i++) {
    if (kind[i] == "c") {
      v = expr[i]
    } else {
      f++
      v = $f
      # TSV cannot carry a quote, a backslash (batch escapes tabs/newlines as \t, \n),
      # control bytes or non-ASCII: such a value is not quotable here.
      if (index(v, "'") || index(v, "\\") || v ~ /[^ -~]/) {
        printf "нельзя корректно экранировать значение: %s\n", $0 > "/dev/stderr"
        exit 3
      }
      if ((kind[i] == "n" || kind[i] == "N") && v != "NULL" && v !~ /^-?[0-9]+(\.[0-9]+)?$/) {
        printf "колонка %s: ожидалось число, получено: %s\n", e[i], $0 > "/dev/stderr"
        exit 3
      }
      if (v == "NULL") {
        if (kind[i] != "N" && kind[i] != "Q") {
          printf "колонка %s не может быть NULL: %s\n", e[i], $0 > "/dev/stderr"
          exit 3
        }
      } else if (kind[i] == "n" || kind[i] == "N") {
        # numbers are written unquoted
      } else {
        v = "'" v "'"
      }
    }
    values = values (i > 1 ? ", " : "") v
  }
  # Table names are qualified: one seed file may touch several schemas and the loader
  # connects without a default one (same convention as db/schema and sqlc.yaml).
  print "INSERT INTO `" schema "`.`" table "` (" cols ") VALUES (" values ");"
}
AWK
)

export_table() {
  local file=$1 schema=$2 table=$3 spec=$4 where=$5 order=$6
  local cols=() selects=() entry col kind expr
  IFS=';' read -ra entries <<< "$spec"
  for entry in "${entries[@]}"; do
    # "name:kind[:expr]", separators may be padded with spaces for readability
    entry=$(printf '%s' "$entry" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
    [ -n "$entry" ] || continue
    col=${entry%%:*}
    kind=${entry#*:}
    kind=${kind%%:*}
    expr=""
    if [ "${entry#*:*:}" != "$entry" ]; then expr=${entry#*:*:}; fi
    cols+=("\`$col\`")
    if [ "$kind" = "c" ]; then
      [ -n "$expr" ] || die "$table: колонка $col типа c без константы"
    elif [ -n "$expr" ]; then
      selects+=("$expr")
    else
      selects+=("\`$col\`")
    fi
  done

  local col_list sel_list tmp want got
  col_list=$(join_by_comma "${cols[@]}")
  sel_list=$(join_by_comma "${selects[@]}")

  tmp=$(mktemp)
  # Explicit ORDER BY: the row order in the generated files must not depend on the storage
  # engine, so git diffs after a regeneration show real changes only.
  mysql_query -e "SET SESSION time_zone = '+00:00'; SELECT $sel_list FROM $schema.\`$table\` WHERE $where ORDER BY $order;" > "$tmp"
  want=$(mysql_query -N -e "SELECT COUNT(*) FROM $schema.\`$table\` WHERE $where;")
  # Written next to the target and moved only after the checks pass, so a failed run cannot
  # leave a truncated fixture behind.
  awk -v spec="$spec" -v schema="$schema" -v table="$table" -v cols="$col_list" "$AWK_INSERT" "$tmp" > "$file.partial"
  rm -f "$tmp"
  got=$(grep -c '^INSERT INTO' "$file.partial" || true)
  [ "$got" = "$want" ] || { rm -f "$file.partial"; die "$table: выгружено $got строк, в боевой $want"; }
  [ "$got" -gt 0 ] || { rm -f "$file.partial"; die "$table: в выборке нет ни одной строки"; }
  mv "$file.partial" "$file"
  log "  $(basename -- "$file"): $got строк"
}

cd "$SEED_DIR"

# 01: the bot rule reads account.username, so usernames and login metadata are kept.
ZERO64=0x$(printf '0%.0s' {1..64})
export_table 01-account.sql acore_auth account \
  "id:n; username:q; salt:c:$ZERO64; verifier:c:$ZERO64; session_key:c:NULL; email:c: ''; reg_mail:c: ''; joindate:q; last_ip:c: '127.0.0.1'; last_attempt_ip:c: '127.0.0.1'; failed_logins:n; locked:n; lock_country:c: '00'; last_login:Q; online:n; expansion:n; Flags:n; mutetime:n; locale:q; os:q; totaltime:n" \
  "id IN ($ACCOUNT_IN)" \
  "id"

# 02: the character fields the list endpoint and the card need (appearance and the pvp
# counters are card-only). taximask and innTriggerId are NOT NULL without a default, so
# they get constants; exploredZones/equipmentCache/knownTitles/deleteInfos_* are left
# NULL on purpose (they are not exposed by the API yet).
export_table 02-characters.sql acore_characters characters \
  "guid:n; account:n; name:q; race:n; class:n; gender:n; level:n; xp:n; money:n; map:n; position_x:n; position_y:n; position_z:n; orientation:n; zone:n; online:n; totaltime:n; leveltime:n; logout_time:n; arenaPoints:n; totalHonorPoints:n; todayHonorPoints:n; totalKills:n; todayKills:n; skin:n; face:n; hairStyle:n; hairColor:n; facialStyle:n; talentGroupsCount:n; activeTalentGroup:n; creation_date:q; taximask:c: ''; innTriggerId:c: 0" \
  "guid IN ($CHAR_IN)" \
  "guid"

# 03/04/05: a guild is exported completely (all ranks, all selected members), so that a
# ?guildId= filter returns a full roster. Guild info/motd are player notes.
export_table 03-guild.sql acore_characters guild \
  "guildid:n; name:q; leaderguid:n; EmblemStyle:n; EmblemColor:n; BorderStyle:n; BorderColor:n; BackgroundColor:n; createdate:n; BankMoney:n" \
  "guildid IN ($GUILD_IN)" \
  "guildid"

export_table 04-guild-rank.sql acore_characters guild_rank \
  "guildid:n; rid:n; rname:q; rights:n; BankMoneyPerDay:n" \
  "guildid IN ($GUILD_IN)" \
  "guildid, rid"

export_table 05-guild-member.sql acore_characters guild_member \
  "guildid:n; guid:n; rank:n" \
  "guid IN ($CHAR_IN)" \
  "guildid, guid"

# 06: talents are not part of the list itself; they make the specialization probe
# (discovery/endpoint/api/v1/characters/spec-probe.sql) runnable against the test database.
export_table 06-character-talent.sql acore_characters character_talent \
  "guid:n; spell:n; specMask:n" \
  "guid IN ($CHAR_IN)" \
  "guid, spell"

# 07/08/09: the per-character blocks of the card. character_achievement.date and
# character_skills.max are exported for completeness; the card reads value/count only.
export_table 07-character-achievement.sql acore_characters character_achievement \
  "guid:n; achievement:n; date:n" \
  "guid IN ($CHAR_IN)" \
  "guid, achievement"

export_table 08-character-skills.sql acore_characters character_skills \
  "guid:n; skill:n; value:n; max:n" \
  "guid IN ($CHAR_IN)" \
  "guid, skill"

export_table 09-character-arena-stats.sql acore_characters character_arena_stats \
  "guid:n; slot:n; matchMakerRating:n; maxMMR:n" \
  "guid IN ($CHAR_IN)" \
  "guid, slot"

# 10/11: the teams the selected characters belong to or captain. Memberships are exported
# only for selected characters, so a team roster in the fixtures is partial (07-card.sql
# and the manifest header explain why); personalRating is kept because it is what proves
# the slot <-> team type mapping (08-dictionaries.sql, 1).
if [ "$TEAM_IN" != 0 ]; then
  export_table 10-arena-team.sql acore_characters arena_team \
    "arenaTeamId:n; name:q; captainGuid:n; type:n; rating:n" \
    "arenaTeamId IN ($TEAM_IN)" \
    "arenaTeamId"

  export_table 11-arena-team-member.sql acore_characters arena_team_member \
    "arenaTeamId:n; guid:n; personalRating:n" \
    "guid IN ($CHAR_IN) AND arenaTeamId IN ($TEAM_IN)" \
    "arenaTeamId, guid"
fi

# 12: the bot type of the selected characters' accounts (the card's botType field).
export_table 12-playerbots-bot-type.sql acore_playerbots playerbots_account_type \
  "account_id:n; account_type:n" \
  "account_id IN ($ACCOUNT_IN)" \
  "account_id"

# 13/14: the aowow rows the seeded achievements and talents resolve against, so the card
# queries can join the reference locally. Only numbers are exported: the card reads the
# achievement points and the talent tab, and its labels are Go dictionaries
# (08-dictionaries.sql). faction and map are NOT NULL without a default. The selection is
# by what the characters reference, not by whole tables: the reference holds tens of
# thousands of rows.
export_table 13-aowow-achievement.sql aowow aowow_achievement \
  "id:n; faction:n; map:n; category:n; points:n" \
  "id IN (SELECT DISTINCT achievement FROM acore_characters.character_achievement WHERE guid IN ($CHAR_IN))" \
  "id"

export_table 14-aowow-talent.sql aowow aowow_talents \
  "id:n; class:n; petTypeMask:n; tab:n; row:n; col:n; spell:n; rank:n" \
  "spell IN (SELECT DISTINCT spell FROM acore_characters.character_talent WHERE guid IN ($CHAR_IN))" \
  "id, \`rank\`"

log "готово: $SEED_DIR"
