#!/usr/bin/env bash
# Contract check against a running API: ./examples/curl.sh [base url]
#
# The script prints the answer of every endpoint, so a change in the response format is
# visible by eye. Service routes, the login and the bearer token, the character list and the
# error format are here. Login with the fixture account of testdata/seed/15-account-auth.sql;
# the token it returns is then sent on every protected route.
set -uo pipefail

BASE=${1:-http://127.0.0.1:8080}
TOKENPATH=/api/v1/auth/token

# TOKEN is filled by the login below and then sent on every request. With API_AUTH_ENABLED=
# false the login route may be absent (no API_AUTH_SECRET) and an empty TOKEN means the
# requests simply carry no header, which is what an open API expects.
TOKEN=''

show() {
  local method=$1 path=$2
  printf '\n%s %s\n' "$method" "$path"
  if [[ -n $TOKEN ]]; then
    curl -sS -i -X "$method" "$BASE$path" -H "Authorization: Bearer $TOKEN" | sed -e 's/\r$//'
  else
    curl -sS -i -X "$method" "$BASE$path" | sed -e 's/\r$//'
  fi
}

# shownotoken is a protected route asked without one: the answer is the 401 challenge of the
# middleware, not the answer of the feature.
shownotoken() {
  local method=$1 path=$2
  printf '\n%s %s  (without a token)\n' "$method" "$path"
  curl -sS -i -X "$method" "$BASE$path" | sed -e 's/\r$//'
}

# postlogin prints the headers and body of a login attempt, and keeps the token when the
# answer has one. The body is echoed first, so a refused body is readable.
postlogin() {
  local body=$1
  printf '\nPOST %s\n%s\n' "$TOKENPATH" "$body"
  local raw
  raw=$(curl -sS -i -X POST "$BASE$TOKENPATH" -H 'Content-Type: application/json' -d "$body" \
    | sed -e 's/\r$//')
  printf '%s\n' "$raw"
  local token
  token=$(printf '%s' "$raw" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
  [[ -n $token ]] && TOKEN=$token
}

echo "checking $BASE"
show GET /healthz
show GET /readyz

# ---------------------------------------------------------------------------
# Login with a game account and the bearer token.
#
# TESTUSER / passuser is the fixture of testdata/seed/15-account-auth.sql; on the real server
# these are the credentials of a player account. There is no password in the database: the
# login recomputes the SRP6 verifier of the row, so the check needs a real name and password.
# The attempts below spend a few of the API_AUTH_LOGIN_RATE attempts of this address; a
# successful login clears its counters, so the next run is not punished by the refusals of
# the previous one.
# ---------------------------------------------------------------------------
shownotoken GET '/api/v1/auth/me'
shownotoken GET '/api/v1/characters?perPage=1'
postlogin '{"username":"TESTUSER","password":"passuser"}'
printf '\ntoken received: %s...\n' "${TOKEN:0:24}"

# The token names its account, and the card is read from the row again: gmlevel and locale of
# the fixture, no salt, no verifier, no mail (discovery/endpoint/api/v1/auth/README.md).
show GET /api/v1/auth/me

# Refusals of the login route, one per reason. An unknown name and a wrong password are the
# same 401 with the same text: the SRP6 hash is computed in both cases, so neither the answer
# nor its timing says whether the account exists.
postlogin '{"username":"TESTUSER","password":"wrongpass"}'
postlogin '{"username":"NOSUCHACCOUNT","password":"whatever"}'
postlogin '{"username":"TESTLOCKED","password":"passlocked"}'
postlogin '{"username":"TESTBANNED","password":"passbanned"}'
postlogin '{"username":"RNDBOT9001","password":"passbot"}'
# Bodies refused before the credentials are read, so they are not counted as attempts.
postlogin '{"username":"","password":"passuser"}'
postlogin '{"username":"TESTUSER"}'
postlogin 'not json'
postlogin "{\"username\":\"$(printf 'A%.0s' {1..33})\",\"password\":\"x\"}"

# A token the API did not sign - here a correctly shaped one with a foreign signature - is a
# 401 with the challenge header, and so is a token of another issuer or an expired one: the
# detail text says which.
printf '\nGET /api/v1/auth/me  (a foreign token)\n'
curl -sS -i "$BASE/api/v1/auth/me" -H 'Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiI5MDAxIiwiaXNzIjoiYWNvcmUtYXBpIn0.tV2gX4Y1lP1lQ0Yy0m0fM0m0m0m0m0m0m0m0m0m0m0M' \
  | sed -e 's/\r$//'
printf '\nGET /api/v1/auth/me  (a scheme that is not Bearer)\n'
curl -sS -i "$BASE/api/v1/auth/me" -H 'Authorization: Basic dGVzdHVzZXI6cGFzc3VzZXI=' | sed -e 's/\r$//'

# The throttle is not probed by default: exceeding API_AUTH_LOGIN_RATE means spending the whole
# window of this address, and the next run of the script would be locked out until it opens.
# THROTTLE=1 ./examples/curl.sh runs it. The refusals above already spent a few attempts of the
# address (API_AUTH_LOGIN_RATE is shared by the address and the name), so the 429 arrives before
# the eleventh call here; what matters is that it arrives with Retry-After.
if [[ ${THROTTLE:-} == 1 ]]; then
  printf '\nPOST %s  (eleven attempts for TESTUSER)\n' "$TOKENPATH"
  for _ in 1 2 3 4 5 6 7 8 9 10 11; do
    code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST "$BASE$TOKENPATH" \
      -H 'Content-Type: application/json' -d '{"username":"TESTUSER","password":"wrongpass"}')
    printf '%s ' "$code"
  done
  printf '\n'
  postlogin '{"username":"TESTUSER","password":"wrongpass"}'
fi

# Character list: default page, pagination, sorting, filters, locale echo.
show GET '/api/v1/characters?perPage=3'
show GET '/api/v1/characters?page=2&perPage=5'
show GET '/api/v1/characters?sort=level&order=desc&perPage=3'
show GET '/api/v1/characters?sort=guildName&order=desc&perPage=3'
show GET '/api/v1/characters?isBot=false&perPage=10'
show GET '/api/v1/characters?guildName=Restless%20Fools&sort=name'
show GET '/api/v1/characters?guildId=21&isBot=true'
show GET '/api/v1/characters?race=4&class=11&gender=1&perPage=5'
# ?faction= filters by the faction the card derives from race: Alliance is races
# 1, 3, 4, 7, 11 and Horde is 2, 5, 6, 8, 10. On this seed all seven player characters
# are Horde, so faction=Alliance&isBot=false is an empty list, and a combination that
# cannot exist (faction=Horde&race=4) is an empty list too, not a 400.
show GET '/api/v1/characters?faction=Horde&perPage=5'
show GET '/api/v1/characters?faction=Alliance&isBot=false'
show GET '/api/v1/characters?faction=Horde&race=4'
# The ?name= search is a case-insensitive substring: characters.name is stored in
# utf8mb4_bin, so the query lowercases both sides of the LIKE and these two agree.
show GET '/api/v1/characters?name=ke&sort=name'
show GET '/api/v1/characters?name=KE&sort=name'
show GET '/api/v1/characters?name=a&isBot=false&perPage=10'
# The ?guildName= search is the same substring search over guild.name that ?name= is over
# characters.name; the parameter used to require a whole-name match. Its column is
# varchar(24) utf8mb4_unicode_ci, so the term is insensitive to case and to accents, and one
# term can span several guilds ("dyn" is Dynasty of Winterwood and Endless Dynasty). A
# character without a guild never matches: its g.name is NULL.
show GET '/api/v1/characters?guildName=dyn&sort=guildName'
show GET '/api/v1/characters?guildName=DYN&sort=guildName'
show GET '/api/v1/characters?guildName=restless&name=ke'
show GET '/api/v1/characters?locale=ruRU&perPage=1'

# Valid filters with no rows: empty data, total 0, not an error.
show GET '/api/v1/characters?race=9'
show GET '/api/v1/characters?guildId=999'
# %25 is the percent sign: LIKE wildcards of the term are escaped and searched for as
# characters, so this is an ordinary term that matches no name and no guild name.
show GET '/api/v1/characters?name=%25'
show GET '/api/v1/characters?name=NoSuchNameAtAll'
show GET '/api/v1/characters?guildName=%25'
show GET '/api/v1/characters?guildName=NoSuchGuildAtAll'

# Character card by guid and by whole name. Seven queries behind one answer, no meta:
# a single row has no page and no sort (discovery/endpoint/api/v1/characters/07-card.sql).
# The name is matched whole, LOWER(name)=LOWER(?), so the case of the answer does not matter.
# talents reports invested points per tree inside each build (spec 1 and 2 are the bits of
# character_talent.specMask); a tree with no points is absent, so is a build with no trees
# (discovery/endpoint/api/v1/characters/10-talent-points.sql). hasSecondBuild says whether
# the character has a second build at all and activeSpec is the one it stands in, same
# numbering, present only with two builds (11-active-spec.sql): 2507 answers true and 2,
# 346 and 506 answer false with no activeSpec.
show GET '/api/v1/characters/2507'
show GET '/api/v1/characters/by-name/Keles'
show GET '/api/v1/characters/by-name/keles'
# Blocks are absent when there is no data for them, never null: 506 has no guild, no
# talents and no arena; 2501 is a fresh character whose only block is skills; 15 has
# achievements but no talents; 9 lost its team and keeps the rating line.
show GET '/api/v1/characters/506'
show GET '/api/v1/characters/2501'
show GET '/api/v1/characters/15'
show GET '/api/v1/characters/9'
# Both halves of the arena block exist on their own: 346 is captain of two of its three
# teams, 112 has personal ratings in two brackets and a team in one of them.
show GET '/api/v1/characters/346'
show GET '/api/v1/characters/112'
# A bot: 506 belongs to the account RNDBOT50, so isBot is true and botType 2 (AddClass) comes
# from playerbots_account_type. The character 2501 named Auction belongs to AHBOT, which is not
# a rndbot% account, so it is not a bot and has no botType either. ?locale= is accepted and
# ignored: the card carries no localizable text, its labels come from the Go dictionaries.
show GET '/api/v1/characters/506?locale=ruRU'
show GET '/api/v1/characters/by-name/Amaneia'

# Equipment: the worn area of character_inventory (bag = 0, slot <= 19), one joined query,
# no pagination - at most twenty slots, always the whole list ordered by slot, meta only
# locale (discovery/endpoint/api/v1/equipment/01-sources.sql). Fields a row does not have
# are absent, never null: durability only on items that can wear out, delay with damages
# only on weapons, containerSlots only on bags, sockets/socketBonus/enchant/randomProperty/
# set where they exist. 2507 Keles shows an enchantment (3733) and the suffix "of the Bear"
# on two instances; 47 Adnin shows sockets with their bonus; 469 Elrothos wears set items.
# ?locale= changes the item name only: 2507 slot 0 is "Humbert's Helm" in enUS and
# "Шлем Гумберта" in ruRU. The rules of {id} and {name} and the 400/404 answers are the
# card's ones.
shownotoken GET '/api/v1/characters/2507/equipment'
show GET '/api/v1/characters/2507/equipment'
show GET '/api/v1/characters/by-name/Keles/equipment?locale=ruRU'
show GET '/api/v1/characters/47/equipment'
show GET '/api/v1/characters/469/equipment'
show GET '/api/v1/characters/999999/equipment'
show GET '/api/v1/characters/0/equipment'
show GET '/api/v1/characters/by-name/Kevin2/equipment'
show GET '/api/v1/characters/by-name/Nosuchchar/equipment'
show GET '/api/v1/characters/2507/equipment?locale=xxYY'

# Talents: the learned talents of the builds (a character_talent row is one talent learned
# to its highest rank; rank is the price paid, aowow_talents.rank, so the points of a build
# equal the talents block of the card). spec is the specMask bit (1 TAB_1, 2 TAB_2), a row
# with bit 3 belongs to both builds and is answered in both; hasSecondBuild/activeSpec come
# from the two talent group columns of characters, as the card reads them. No pagination,
# meta only locale; a character that has learned nothing answers specs: [], not a 404
# (discovery/endpoint/api/v1/talents/01-character-talents.sql). The talent texts of aowow
# are enUS-only: ?locale= is validated and echoed but selects nothing (Known data gaps).
shownotoken GET '/api/v1/characters/2507/talents'
show GET '/api/v1/characters/2507/talents'
show GET '/api/v1/characters/by-name/Keles/talents?locale=ruRU'
# 346 is the single-build case: one spec, no activeSpec; 506 has learned nothing, which is
# an empty specs list, not a missing field.
show GET '/api/v1/characters/346/talents'
show GET '/api/v1/characters/506/talents'
show GET '/api/v1/characters/999999/talents'
show GET '/api/v1/characters/0/talents'
show GET '/api/v1/characters/by-name/Kevin2/talents'
show GET '/api/v1/characters/2507/talents?locale=xxYY'

# Reference dictionaries: static lists sorted by code, meta only total+locale.
show GET '/api/v1/catalog/equipment-slots'
show GET '/api/v1/catalog/inventory-types'
show GET '/api/v1/catalog/races'
show GET '/api/v1/catalog/classes'
show GET '/api/v1/catalog/genders?locale=ruRU'
show GET '/api/v1/catalog/races?locale=xxYY'

# Guild directory: the whole guild table as {id, name}, ordered by name (guildid as
# the tiebreaker), no pagination - the front-end autocompletes ?guildName= from it.
# Unlike the static dictionaries it reads the database, so its 500 case exists too.
show GET '/api/v1/catalog/guilds'
show GET '/api/v1/catalog/guilds?locale=ruRU'
show GET '/api/v1/catalog/guilds?locale=xxYY'

# Talent tree catalog: the whole tree of a class from the aowow reference (dbc_talent,
# dbc_talenttab) - the front draws a talent calculator from it. Public like the rest of
# /catalog. The three pet trees are out (classMask = 0); no pagination, meta {total, locale}.
# ?class= is the range of the character list (1..11): outside is a 400, an in-range id that
# names no tree (class 10 is unused in WotLK) is an empty list. Rank descriptions are
# tooltip templates with $-codes unexpanded, every tree also answers spellData - the raw
# effect columns the front expands those codes from (basePoints and procChance travel
# minus one, discovery/endpoint/api/v1/talents/05-spelldata.sql) - and two nodes point at
# a prerequisite the catalog itself does not carry (1409, 1994) - Known data gaps
# (discovery/endpoint/api/v1/talents/02-tree-catalog.sql).
shownotoken GET '/api/v1/catalog/talent-trees?class=2'
# With spellData a class answers ~160 KB, so the paladin probe prints the meta line and
# two fragments instead of the whole body: the template rank text of Divine Favor (20216)
# and its spellData entry - the stored -1 offsets and the resolved effect radius.
printf '\nGET /api/v1/catalog/talent-trees?class=2  (meta and the fragments are shown)\n'
curl -sS "$BASE/api/v1/catalog/talent-trees?class=2" | sed -n 's/.*"meta":\({[^}]*}\).*/\1/p'
curl -sS "$BASE/api/v1/catalog/talent-trees?class=2" | grep -o '"spellId":20216,"description":"[^"]*"'
curl -sS "$BASE/api/v1/catalog/talent-trees?class=2" | grep -o '"20216":{[^}]*"effects":\[[^]]*\]\}'
show GET '/api/v1/catalog/talent-trees?class=10'
show GET '/api/v1/catalog/talent-trees?class=99'
show GET '/api/v1/catalog/talent-trees?locale=xxYY'
# Without ?class= the answer is all thirty class trees and ~2 600 spellData spells
# (~1.7 MB), so only the meta and the tree ids are printed here.
printf '\nGET /api/v1/catalog/talent-trees  (every tree, meta and treeId are shown)\n'
curl -sS "$BASE/api/v1/catalog/talent-trees" | sed -n 's/.*"meta":\({[^}]*}\).*/\1/p'
curl -sS "$BASE/api/v1/catalog/talent-trees" | grep -o '"treeId":[0-9]*' | tr '\n' ' '; printf '\n'

# Error format: RFC 9457 in application/problem+json. The unknown path is asked with the token
# of the login above, so it reaches the router and answers 404; without a token the middleware
# answers 401 first, which is what the probes at the top of the script show.
show GET /nope
show POST /healthz

# Rejected parameters: 400 with an English detail naming the parameter.
show GET '/api/v1/characters?perPage=101'
show GET '/api/v1/characters?sort=faction'
show GET '/api/v1/characters?race=99'
show GET '/api/v1/characters?isBot=yes'
show GET '/api/v1/characters?faction=alliance'
show GET '/api/v1/characters?locale=xxYY'
show GET '/api/v1/characters?name=%20'
show GET '/api/v1/characters?guildName=%20'

# Card errors: a guid that is not a positive integer and a name segment that breaks the
# game rule of a name (one to twelve latin letters, varchar(12)) are 400; an unknown id or
# an unknown name made of valid letters is 404. The 404 of an unknown route is the same
# problem+json, so /api/v1/characters/2507/ tells them apart only by the detail text.
show GET '/api/v1/characters/0'
show GET '/api/v1/characters/1e3'
show GET '/api/v1/characters/-1'
show GET '/api/v1/characters/999999'
show GET '/api/v1/characters/by-name/Kevin2'
show GET '/api/v1/characters/by-name/O%27Shilleh'
show GET '/api/v1/characters/by-name/AAAAAAAAAAAAA'
show GET '/api/v1/characters/by-name/%D0%9A%D0%B5%D0%BB%D0%B5%D1%81'
show GET '/api/v1/characters/by-name/Nosuchchar'

printf '\n'
