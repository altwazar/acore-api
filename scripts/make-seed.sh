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
# Values are read as TSV and quoted by this script. Text may be any printable UTF-8 - the
# localized item names are Cyrillic, Chinese, Korean, talent descriptions span several
# lines, icon paths carry backslashes - a single quote and a backslash are doubled into
# the SQL literal (mysql --batch escapes both, and tabs, newlines, CRs and NULs into
# two-character sequences; the script decodes those back). A control byte other than a
# newline still stops the script instead of producing a broken INSERT. Numeric columns
# must look numeric. The research user needs SELECT only.
set -euo pipefail

IMAGE=${IMAGE:-docker.io/library/mysql:8.4}
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
SEED_DIR=$ROOT/testdata/seed
MANIFEST=$SEED_DIR/manifest.tsv

: "${RESEARCH_DB_HOST:?RESEARCH_DB_HOST - the address of the production MySQL (see the stage plan)}"
: "${RESEARCH_DB_PORT:=3306}"
: "${RESEARCH_DB_USER:?RESEARCH_DB_USER - the research user, SELECT only}"
: "${RESEARCH_DB_PASSWORD:?RESEARCH_DB_PASSWORD - its password, from the environment, not from the repository}"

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

[ -f "$MANIFEST" ] || die "there is no manifest $MANIFEST"

CHAR_IDS=()
EXTRA_ACCOUNT_IDS=()
while IFS=$'\t' read -r kind id _; do
  case "$kind" in
    ''|'#'*) continue ;;
    character) CHAR_IDS+=("$id") ;;
    account) EXTRA_ACCOUNT_IDS+=("$id") ;;
    *) die "manifest: unknown kind '$kind' (line '$kind $id')" ;;
  esac
done < <(grep -v '^[[:space:]]*#' "$MANIFEST")
[ ${#CHAR_IDS[@]} -gt 0 ] || die "the manifest holds not a single character row"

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
[ ${#ACCOUNTS[@]} -gt 0 ] || die "the production database returned no accounts for the chosen characters"
ACCOUNT_IN=$(ids_of "${ACCOUNTS[@]}")
GUILD_IN=0
[ ${#GUILDS[@]} -gt 0 ] && GUILD_IN=$(ids_of "${GUILDS[@]}")
TEAM_IN=0
[ ${#TEAMS[@]} -gt 0 ] && TEAM_IN=$(ids_of "${TEAMS[@]}")

log "characters ${#CHAR_IDS[@]}, accounts ${#ACCOUNTS[@]}, guilds ${#GUILDS[@]}, teams ${#TEAMS[@]}"

# ------------------------------------------------------------------ export

# A column of an exported table is "name:kind[:expr]":
#   n number, required   N number, nullable   q text, required   Q text, nullable
#   c a constant: expr is written into the INSERT as is and is not selected
# For n/N/q/Q the selected expression is `name`, or expr when it is given.
# The seventh argument of export_table, extra, is a list of VALUES tuples ("(a, b, c); ...")
# printed after the selected rows, for fixture rows the research database does not have.
# The eighth argument, header_extra, is SQL/comment text printed after the session header:
# the dbc_spell fixture exports a column subset and needs the loader session relaxed.
AWK_INSERT=$(
cat <<'AWK'
function unbatch(v,   out, i, len, c) {
  # mysql --batch escapes tab, newline, carriage return, NUL and backslash into
  # two-character sequences (\t, \n, \r, \0, \\). Decode them so the SQL literal can
  # carry the real text: 21 talent descriptions of aowow.dbc_spell are multi-line.
  # A decoded NUL becomes \001 and the control-byte check below refuses it, and a decoded
  # CR the same way. A real backslash in the data returns as a single backslash and the
  # text branch below doubles it for the SQL literal.
  out = ""
  len = length(v)
  for (i = 1; i <= len; i++) {
    c = substr(v, i, 1)
    if (c == "\\") {
      i++
      c = substr(v, i, 1)
      if (c == "n") out = out "\n"
      else if (c == "t") out = out "\t"
      else if (c == "r") out = out "\r"
      else if (c == "0") out = out "\001"
      else out = out c
    } else {
      out = out c
    }
  }
  return out
}
BEGIN {
  FS = "\t"
  n = split(spec, e, ";")
  if (e[n] == "") n--
  for (i = 1; i <= n; i++) {
    split(e[i], p, ":")
    for (j = 1; j <= 3; j++) gsub(/^[ \t]+|[ \t]+$/, "", p[j])
    kind[i] = p[2]; expr[i] = p[3]
  }
  print "-- Fixture of the endpoints of acore-api."
  print "-- Generated by scripts/make-seed.sh from the research database, do not edit by hand:"
  print "-- the rows are listed in testdata/seed/manifest.tsv, see testdata/seed/README.md."
  print "-- Password hashes, e-mail addresses and client IPs of acore_auth.account are"
  print "-- replaced by constants, player notes and engine blobs are not exported."
  print "-- A few columns are exported as an expression instead of the stored value: the"
  print "-- talent group columns of 2507, so that the row agrees with the synthesized"
  print "-- second talent build. scripts/make-seed.sh says why."
  print "-- The session time zone is pinned: timestamps are exported as UTC text and must be"
  print "-- read back as UTC, otherwise the import shifts creation_date and joindate."
  print "SET SESSION time_zone = '+00:00';"
  print "SET NAMES utf8mb4;"
  if (header_extra != "") {
    print ""
    print header_extra
  }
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
      v = unbatch($f)
      # The tooltip text of aowow carries Windows line endings; the fixture normalizes
      # CRLF to LF (universal newlines), a lone CR is refused by the check below.
      gsub(/\r\n/, "\n", v)
      # A tab, a carriage return, a NUL or any other control byte outside the decoded
      # newline cannot be carried by the literal and is refused (02-tree-catalog.sql 4
      # counts the only decoded newlines: 21 multi-line talent descriptions). A quote is
      # doubled into the literal; a real backslash - every dbc_spellicon.iconPath has
      # two - is doubled for the SQL literal, which the client reads back as one. UTF-8
      # text bytes are >= 0x80 and pass through untouched.
      if (v ~ /[\001-\011\013-\037\177]/) {
        printf "the value cannot be escaped properly: %s\n", $0 > "/dev/stderr"
        exit 3
      }
      if ((kind[i] == "n" || kind[i] == "N") && v != "NULL" && v !~ /^-?[0-9]+(\.[0-9]+)?$/) {
        printf "column %s: expected a number, got: %s\n", e[i], $0 > "/dev/stderr"
        exit 3
      }
      if (v == "NULL") {
        if (kind[i] != "N" && kind[i] != "Q") {
          printf "column %s cannot be NULL: %s\n", e[i], $0 > "/dev/stderr"
          exit 3
        }
      } else if (kind[i] == "n" || kind[i] == "N") {
        # numbers are written unquoted
      } else {
        gsub(/\\/, "\\\\", v)
        gsub(/'/, "''", v)
        v = "'" v "'"
      }
    }
    values = values (i > 1 ? ", " : "") v
  }
  # Table names are qualified: one seed file may touch several schemas and the loader
  # connects without a default one (same convention as db/schema and sqlc.yaml).
  print "INSERT INTO `" schema "`.`" table "` (" cols ") VALUES (" values ");"
}
END {
  if (extra != "") {
    print "-- Synthetic rows, not from the research database: the second talent build (specMask 2)"
    print "-- and a talent both builds know (specMask 3), shapes this roster never shows. See"
    print "-- scripts/make-seed.sh for why they are needed."
    n = split(extra, r, ";")
    for (i = 1; i <= n; i++) {
      gsub(/^[ \t\n]+|[ \t\n]+$/, "", r[i])
      if (r[i] == "") continue
      gsub(/[ \t\n]+/, " ", r[i])
      print "INSERT INTO `" schema "`.`" table "` (" cols ") VALUES " r[i] ";"
    }
  }
}
AWK
)

export_table() {
  local file=$1 schema=$2 table=$3 spec=$4 where=$5 order=$6 extra=${7-} header_extra=${8-}
  extra=${extra//$'\n'/}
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
      [ -n "$expr" ] || die "$table: column $col of kind c has no constant"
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
  awk -v spec="$spec" -v schema="$schema" -v table="$table" -v cols="$col_list" -v extra="$extra" \
      -v header_extra="$header_extra" "$AWK_INSERT" "$tmp" > "$file.partial"
  rm -f "$tmp"
  # The rows this script synthesizes (extra) are not in the research database, so they are
  # counted out of the file before comparing it with the source.
  extra_rows=$(printf '%s' "$extra" | tr ';' '\n' | grep -c '[^[:space:]]' || true)
  got=$(grep -c '^INSERT INTO' "$file.partial" || true)
  [ "$got" = "$((want + extra_rows))" ] || { rm -f "$file.partial"; die "$table: dumped $got rows (including $extra_rows synthetic ones), the production database has $want"; }
  [ "$got" -gt 0 ] || { rm -f "$file.partial"; die "$table: the selection holds not a single row"; }
  mv "$file.partial" "$file"
  log "  $(basename -- "$file"): $got rows"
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
#
# The two talent group columns are an expression for 2507 only. This seed synthesizes his
# second talent build in 06-character-talent.sql, and the engine cannot store one for a
# character whose talentGroupsCount is 1 - the two columns of the row would contradict the
# seven rows below it. They are also what the card reads as hasSecondBuild and activeSpec,
# so the case has to exist in the fixtures (discovery/endpoint/api/v1/characters/11-active-spec.sql, 6).
# Every other character keeps the exported value, and on this server that value is 1 and 0
# for every row of the roster.
export_table 02-characters.sql acore_characters characters \
  "guid:n; account:n; name:q; race:n; class:n; gender:n; level:n; xp:n; money:n; map:n; position_x:n; position_y:n; position_z:n; orientation:n; zone:n; online:n; totaltime:n; leveltime:n; logout_time:n; arenaPoints:n; totalHonorPoints:n; todayHonorPoints:n; totalKills:n; todayKills:n; skin:n; face:n; hairStyle:n; hairColor:n; facialStyle:n; talentGroupsCount:n:IF(guid = 2507, 2, talentGroupsCount); activeTalentGroup:n:IF(guid = 2507, 1, activeTalentGroup); creation_date:q; taximask:c: ''; innTriggerId:c: 0" \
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

# 06: talents are not part of the list itself; they make the specialization probes
# (discovery/endpoint/api/v1/characters/03-spec.sql and 11-active-spec.sql) runnable against
# the test database.
#
# The roster stores one talent group only - every exported row has specMask = 1 - while the
# card splits the rank sum over the TAB_1 = 1 and TAB_2 = 2 bits, so the dual spec shape has
# no real rows to copy and EXTRA_ROWS synthesizes it on 2507 Keles: four spells with specMask
# = 2 (the second build taking talents the first does not, including rank 1 of Blessing of
# Might where the first build has rank 5 - 20101 against 20105, one talent id and two spells,
# so two rows) and three spells with specMask = 3 (a talent both builds know: one row carries
# both bits, per the PRIMARY KEY (guid, spell) of character_talent). All seven spells are
# outside the real rows of 2507: the four of the Holy tree (20208, 20216, 31821, 20239) are
# talents the real build never touches, so the whole Holy tree of the fixture card is
# synthetic. The first build keeps its real 21 points and gains the 7 of the shared Holy
# talents (28 in all), the second has 13. There is no exclusion in the WHERE for them: if a
# future export ever answers a real row for one of these spells, the loader stops on the
# PRIMARY KEY of character_talent instead of writing the spell twice.
# The seven synthesized spells are referenced by no real roster row either; the aowow
# talent reference below (14) exports the whole catalogue, so they resolve there without a
# special selection. The measurements and the resulting numbers are in
# discovery/endpoint/api/v1/characters/10-talent-points.sql.
export_table 06-character-talent.sql acore_characters character_talent \
  "guid:n; spell:n; specMask:n" \
  "guid IN ($CHAR_IN)" \
  "guid, spell" \
  "(2507, 20208, 3); (2507, 20216, 3); (2507, 31821, 3);
   (2507, 20239, 2); (2507, 20101, 2); (2507, 20096, 2); (2507, 20143, 2)"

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
# queries can join the reference locally. Only the achievement ids the characters reference
# are exported: the achievement table holds tens of thousands of rows. faction and map are
# NOT NULL without a default. The talent catalogue is the exception - it is exported whole
# (2358 rows): maxRank groups aowow_talents by talent id and must see ranks the characters
# did not take, and the stage 10 talent endpoints need every node of every tree
# (discovery/endpoint/api/v1/talents/).
export_table 13-aowow-achievement.sql aowow aowow_achievement \
  "id:n; faction:n; map:n; category:n; points:n" \
  "id IN (SELECT DISTINCT achievement FROM acore_characters.character_achievement WHERE guid IN ($CHAR_IN))" \
  "id"

export_table 14-aowow-talent.sql aowow aowow_talents \
  "id:n; class:n; petTypeMask:n; tab:n; row:n; col:n; spell:n; rank:n" \
  "1" \
  "id, \`rank\`"

# ------------------------------------------------------------------ equipment fixtures

# 16-23: the equipment fixtures (stage 9, discovery/endpoint/api/v1/equipment/). The worn
# items of the selected characters - the endpoint's rule, bag = 0 and slot <= 19 - and the
# closure of exactly those rows: the item_instance rows they point to, the item_template
# entries those rows point to (a column subset: only what the endpoint reads), the localized
# names of every locale the endpoint accepts for those entries, and the aowow icons,
# enchantments, random suffixes and sets they use. The cells of worn bags and the bank are
# not exported - the endpoint does not read them.
#
# The export carries the NOT NULL columns of the aowow reference tables even though the
# endpoint reads names only: they have no defaults and a strict-mode loader rejects an
# INSERT without them. The research values are kept as is.
#
# The selection subqueries mirror the endpoint query so the fixtures and the query agree
# by construction: WORN_ITEMS is the character_inventory side, WORN_ENTRIES the templates
# it resolves to (INNER JOINs like the query: a worn item whose entry is missing from
# item_template drops out of both), ENCHANT_OR_SOCKET_IDS closes the two uses of the
# enchantment table - the first token of item_instance.enchantments is an id, and so is
# the item_template.socketBonus column.
WORN_ITEMS="SELECT ci.item
    FROM acore_characters.character_inventory AS ci
    WHERE ci.guid IN ($CHAR_IN) AND ci.bag = 0 AND ci.slot <= 19"
WORN_ENTRIES="SELECT DISTINCT ii.itemEntry
    FROM acore_characters.character_inventory AS ci
    JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
    WHERE ci.guid IN ($CHAR_IN) AND ci.bag = 0 AND ci.slot <= 19"
ENCHANT_OR_SOCKET_IDS="SELECT DISTINCT CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
    FROM acore_characters.item_instance AS ii
    WHERE ii.guid IN ($WORN_ITEMS)
  UNION
    SELECT DISTINCT t.socketBonus
    FROM acore_world.item_template AS t
    WHERE t.entry IN ($WORN_ENTRIES)"

export_table 16-character-inventory.sql acore_characters character_inventory \
  "guid:n; bag:n; slot:n; item:n" \
  "guid IN ($CHAR_IN) AND bag = 0 AND slot <= 19" \
  "guid, slot"

# enchantments is engine state of every instance, not only of enchanted ones; the endpoint
# reads the first token as the applied enchantment id, so the column travels.
export_table 17-item-instance.sql acore_characters item_instance \
  "guid:n; itemEntry:n; durability:n; enchantments:q; randomPropertyId:n" \
  "guid IN ($WORN_ITEMS)" \
  "guid"

export_table 18-item-template.sql acore_world item_template \
  "entry:n; name:q; class:n; subclass:n; displayid:n; Quality:n; InventoryType:n; ItemLevel:n; RequiredLevel:n; MaxDurability:n; armor:n; block:n; dmg_min1:n; dmg_max1:n; dmg_type1:n; dmg_min2:n; dmg_max2:n; dmg_type2:n; delay:n; ContainerSlots:n; stat_type1:n; stat_value1:n; stat_type2:n; stat_value2:n; stat_type3:n; stat_value3:n; stat_type4:n; stat_value4:n; stat_type5:n; stat_value5:n; stat_type6:n; stat_value6:n; stat_type7:n; stat_value7:n; stat_type8:n; stat_value8:n; stat_type9:n; stat_value9:n; stat_type10:n; stat_value10:n; socketColor_1:n; socketColor_2:n; socketColor_3:n; socketBonus:n; itemset:n" \
  "entry IN ($WORN_ENTRIES)" \
  "entry"

# All eight reference locales of item_template_locale, not only ruRU: every endpoint takes
# ?locale= and item names are the localized texts it selects. All 487 exported entries have
# a row in every one of the eight (measured on the research server, 2026-12-08).
export_table 19-item-template-locale.sql acore_world item_template_locale \
  "ID:n; locale:q; Name:Q" \
  "locale IN ('deDE','esES','esMX','frFR','koKR','ruRU','zhCN','zhTW') AND ID IN ($WORN_ENTRIES)" \
  "ID, locale"

export_table 20-dbc-itemdisplayinfo.sql aowow dbc_itemdisplayinfo \
  "id:n; inventoryIcon1:Q; spellVisualId:n; groupSoundId:n" \
  "id IN (SELECT DISTINCT displayid FROM acore_world.item_template WHERE entry IN ($WORN_ENTRIES))" \
  "id"

export_table 21-aowow-itemenchantment.sql aowow aowow_itemenchantment \
  "id:n; name_loc0:Q; name_loc2:Q; name_loc3:Q; name_loc4:Q; name_loc6:Q; name_loc8:Q; charges:n; procChance:n; ppmRate:n; type1:n; type2:n; type3:n; amount1:n; amount2:n; amount3:n; object1:n; object2:n; object3:n; conditionId:n; skillLine:n; skillLevel:n; requiredLevel:n" \
  "id IN ($ENCHANT_OR_SOCKET_IDS)" \
  "id"

export_table 22-aowow-itemrandomenchant.sql aowow aowow_itemrandomenchant \
  "id:n; name_loc0:Q; name_loc2:Q; name_loc3:Q; name_loc4:Q; name_loc6:Q; name_loc8:Q; nameINT:q; enchantId1:n; enchantId2:n; enchantId3:n; enchantId4:n; enchantId5:n; allocationPct1:n; allocationPct2:n; allocationPct3:n; allocationPct4:n; allocationPct5:n" \
  "id IN (SELECT DISTINCT randomPropertyId FROM acore_characters.item_instance WHERE guid IN ($WORN_ITEMS))" \
  "id"

export_table 23-aowow-itemset.sql aowow aowow_itemset \
  "id:n; name_loc0:Q; name_loc2:Q; name_loc3:Q; name_loc4:Q; name_loc6:Q; name_loc8:Q; refSetId:n" \
  "id IN (SELECT DISTINCT itemset FROM acore_world.item_template WHERE entry IN ($WORN_ENTRIES))" \
  "id"

# ------------------------------------------------------------------ talent tree fixtures

# 24-29: the talent tree reference (stage 10, discovery/endpoint/api/v1/talents/). The
# catalog endpoint GET /api/v1/catalog/talent-trees reads dbc_talent (the 892 nodes with
# row/column, the five rank spells and the prerequisite pair), dbc_talenttab (the 33
# trees) and the texts, icons and substitution data of the rank spells in dbc_spell,
# dbc_spellicon, dbc_spellduration and dbc_spellradius. The tree tables are exported whole
# - 892 and 33 rows; they are the catalogue itself, a selection of it would answer the
# catalog endpoint with a half-drawn tree. All six name_loc columns of dbc_talenttab
# travel - the query selects its loc column by locale (ELT + loc0 fallback) - although
# the loc2..8 cells are empty in all 33 rows on this server
# (discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql); textureFile is
# exported because it is real client data even though the API builds the static image
# name itself (03-tree-art.sql).
export_table 24-aowow-talent-tree.sql aowow dbc_talent \
  "id:n; tabId:n; row:n:\`row\`; column:n:\`column\`; rank1:n; rank2:n; rank3:n; rank4:n; rank5:n; reqTalent:n; reqRank:n; talentSpell:n; petCategory1:n; petCategory2:n" \
  "1" \
  "id"

export_table 25-aowow-talent-tab.sql aowow dbc_talenttab \
  "id:n; name_loc0:Q; name_loc2:Q; name_loc3:Q; name_loc4:Q; name_loc6:Q; name_loc8:Q; iconId:n; raceMask:n; classMask:n; creatureFamilyMask:n; tabNumber:n; textureFile:Q" \
  "1" \
  "id"

# 26 closes the icons: the union of every icon the exported spells and every tab name -
# all 33 tabs, the three pet tabs included, so the exported dbc_talenttab rows resolve
# completely even though the endpoint answers 30 trees (02-tree-catalog.sql 4).
export_table 26-aowow-spell-icon.sql aowow dbc_spellicon \
  "id:n; iconPath:Q" \
  "id IN (SELECT s.iconId FROM aowow.dbc_spell AS s WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
          UNION SELECT iconId FROM aowow.dbc_talenttab)" \
  "id"

# The spell set of 27/28/29: every rank spell of the catalogue plus the spells the rank
# descriptions reference by id ($67s1, $7001d, ${$7001m1*3*$<mult>}) - the spellData map
# the catalog endpoint answers must close over those tokens (05-spelldata.sql 5). The
# closure is one hop, its ids extracted from the rank texts with the same regex the Go
# service uses (the MySQL string literal keeps "\\$" as backslash-dollar for the regex).
mapfile -t REF_SPELL_IDS < <(mysql_query -N -e "
WITH RECURSIVE refs AS (
  SELECT s.description_loc0 AS descr, 1 AS pos,
         REGEXP_SUBSTR(s.description_loc0, '\\\\\$[0-9]+', 1, 1) AS tok
    FROM aowow.dbc_spell s
   WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
  UNION ALL
  SELECT descr, pos + 1, REGEXP_SUBSTR(descr, '\\\\\$[0-9]+', 1, pos + 1) FROM refs WHERE tok IS NOT NULL
)
SELECT DISTINCT CAST(SUBSTRING(tok, 2) AS UNSIGNED) AS rid
  FROM refs WHERE tok IS NOT NULL ORDER BY rid;")
[ ${#REF_SPELL_IDS[@]} -gt 0 ] || die "the production database returned no \$NNNN reference in the rank descriptions"
REF_IN=$(ids_of "${REF_SPELL_IDS[@]}")
SPELLSET="SELECT spell FROM aowow.aowow_talents UNION SELECT id FROM aowow.dbc_spell WHERE id IN ($REF_IN)"
log "closing the tokens: ${#REF_SPELL_IDS[@]} references"

# 27 carries the node texts and the substitution data: the 2310 rank spells of the whole
# talent catalogue plus the closure spells (2695 rows), with the columns the endpoints read
# (the six name_loc and six description_loc columns the locale selects, the icon link) and
# the columns the spellData map answers (the three effect slots, procChance/procCharges,
# durationId). rank_loc0 is left out - the
# answer builds "Rank N" from the rank number, 2169 of 2310 stored labels add nothing
# (02-tree-catalog.sql 4); the other ~140 dbc_spell columns are spell mechanics no
# endpoint reads. The header relaxes the loader session: those omitted NOT NULL columns
# have no defaults and a strict-mode import refuses an INSERT without them - measured as
# ERROR 1364 against the test database's sql_mode on a clean mysql 8.4. The descriptions
# are multi-line in 21 rows: the fixture INSERT carries real newlines inside the literal,
# which the mysql client reads as one statement (02-tree-catalog.sql 4).
export_table 27-aowow-spell-talent.sql aowow dbc_spell \
  "id:n; name_loc0:q; name_loc2:Q; name_loc3:Q; name_loc4:Q; name_loc6:Q; name_loc8:Q; description_loc0:q; description_loc2:Q; description_loc3:Q; description_loc4:Q; description_loc6:Q; description_loc8:Q; iconId:n; procChance:n; procCharges:n; durationId:n; effect1Id:n; effect1AuraId:n; effect1BasePoints:n; effect1DieSides:n; effect1Periode:n; effect1MiscValue:n; effect1MiscValueB:n; effect1TriggerSpell:n; effect1ChainTarget:n; effect1RadiusId:n; effect2Id:n; effect2AuraId:n; effect2BasePoints:n; effect2DieSides:n; effect2Periode:n; effect2MiscValue:n; effect2MiscValueB:n; effect2TriggerSpell:n; effect2ChainTarget:n; effect2RadiusId:n; effect3Id:n; effect3AuraId:n; effect3BasePoints:n; effect3DieSides:n; effect3Periode:n; effect3MiscValue:n; effect3MiscValueB:n; effect3TriggerSpell:n; effect3ChainTarget:n; effect3RadiusId:n" \
  "id IN ($SPELLSET)" \
  "id" \
  "" \
  "-- The column list below is a subset: dbc_spell stores about 140 further NOT NULL columns
-- without defaults, spell mechanics no endpoint reads. The session gives up
-- STRICT_TRANS_TABLES so the omitted columns load as their implicit zeros instead of
-- refusing the row.
SET SESSION sql_mode = 'NO_ENGINE_SUBSTITUTION';"

# 28/29: the two join mirrors of the spellData read (05 §3, §4). Only the ids the exported
# spells name travel - neither table has an id 0 row (instant spells and zero radius are
# stored as radiusId/durationId 0), so the LEFT JOINs of the query find a row for every
# non-zero id the fixtures carry (04-verify-fixtures.sql 9). radiusMin/radiusMax are yards.
export_table 28-aowow-spellduration.sql aowow dbc_spellduration \
  "id:n; baseTime:n" \
  "id IN (SELECT durationId FROM aowow.dbc_spell WHERE id IN ($SPELLSET) AND durationId <> 0)" \
  "id"

export_table 29-aowow-spellradius.sql aowow dbc_spellradius \
  "id:n; radiusMin:n; radiusMax:n" \
  "id IN (SELECT effect1RadiusId FROM aowow.dbc_spell WHERE id IN ($SPELLSET) AND effect1RadiusId <> 0
          UNION SELECT effect2RadiusId FROM aowow.dbc_spell WHERE id IN ($SPELLSET) AND effect2RadiusId <> 0
          UNION SELECT effect3RadiusId FROM aowow.dbc_spell WHERE id IN ($SPELLSET) AND effect3RadiusId <> 0)" \
  "id"

log "done: $SEED_DIR"
