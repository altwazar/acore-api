#!/usr/bin/env bash
# Contract check against a running API: ./examples/curl.sh [base url]
#
# The script prints the answer of every endpoint, so a change in the response format is
# visible by eye. Service routes, the character list and the error format are here.
set -uo pipefail

BASE=${1:-http://127.0.0.1:8080}

show() {
  local method=$1 path=$2
  printf '\n%s %s\n' "$method" "$path"
  curl -sS -i -X "$method" "$BASE$path" | sed -e 's/\r$//'
}

echo "проверяю $BASE"
show GET /healthz
show GET /readyz

# Character list: default page, pagination, sorting, filters, locale echo.
show GET '/api/v1/characters?perPage=3'
show GET '/api/v1/characters?page=2&perPage=5'
show GET '/api/v1/characters?sort=level&order=desc&perPage=3'
show GET '/api/v1/characters?sort=guildName&order=desc&perPage=3'
show GET '/api/v1/characters?isBot=false&perPage=10'
show GET '/api/v1/characters?guildName=Restless%20Fools&sort=name'
show GET '/api/v1/characters?guildId=21&isBot=true'
show GET '/api/v1/characters?race=4&class=11&gender=1&perPage=5'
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

# Reference dictionaries: static lists sorted by code, meta only total+locale.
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

# Error format: RFC 9457 in application/problem+json.
show GET /nope
show POST /healthz

# Rejected parameters: 400 with a Russian detail naming the parameter.
show GET '/api/v1/characters?perPage=101'
show GET '/api/v1/characters?sort=faction'
show GET '/api/v1/characters?race=99'
show GET '/api/v1/characters?isBot=yes'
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
