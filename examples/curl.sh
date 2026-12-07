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

printf '\n'
