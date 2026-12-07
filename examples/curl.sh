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
show GET '/api/v1/characters?locale=ruRU&perPage=1'

# Valid filters with no rows: empty data, total 0, not an error.
show GET '/api/v1/characters?race=9'
show GET '/api/v1/characters?guildId=999'
# %25 is the percent sign: LIKE wildcards of the term are escaped and searched for as
# characters, so this is an ordinary term that matches no name.
show GET '/api/v1/characters?name=%25'
show GET '/api/v1/characters?name=NoSuchNameAtAll'

# Reference dictionaries: static lists sorted by code, meta only total+locale.
show GET '/api/v1/catalog/races'
show GET '/api/v1/catalog/classes'
show GET '/api/v1/catalog/genders?locale=ruRU'
show GET '/api/v1/catalog/races?locale=xxYY'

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

printf '\n'
