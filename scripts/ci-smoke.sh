#!/usr/bin/env bash
# Smoke check of the API contract against a running server:
#
#   ./scripts/ci-smoke.sh [base url]        # default http://127.0.0.1:8080
#
# This is the CI gate for the response format. examples/curl.sh stays the human tool that
# prints every answer; this one only asserts and fails on a mismatch. It covers the two
# probes, the 401 challenge of the auth middleware, the login of the fixture account of
# testdata/seed/15-account-auth.sql, the {"data","meta"} envelope, the character card by id
# and by name, equipment and talents, the public catalog routes and problem+json.
#
# The expected numbers are the fixtures of testdata/seed (58 characters), the same ones the
# integration tests count, see testdata/seed/README.md. Needs curl and jq.
#
# The server is expected to run with authorization on (API_AUTH_ENABLED=true): without it the
# 401 checks and the login have no meaning, and examples/curl.sh is the better tool for that run.
set -uo pipefail

BASE=${1:-http://127.0.0.1:8080}
BASE=${BASE%/}
WORK=$(mktemp -d)
BODY=$WORK/body.json
HEADERS=$WORK/headers.txt
STATUS=0
FAILURES=0
trap 'rm -rf "$WORK"' EXIT

log() { echo "smoke: $*" >&2; }

command -v curl >/dev/null 2>&1 || { log "curl is required"; exit 1; }
command -v jq >/dev/null 2>&1 || { log "jq is required"; exit 1; }

# request <method> <path> [token] [extra curl args...] - keeps the body, the headers and the
# status code for the checks below.
request() {
  local method=$1 path=$2 token=''
  if [[ $# -ge 3 ]]; then token=$3; shift 3; else shift 2; fi
  local args=(-sS -o "$BODY" -D "$HEADERS" -w '%{http_code}' -X "$method" "$BASE$path")
  [[ -n $token ]] && args+=(-H "Authorization: Bearer $token")
  STATUS=$(curl "${args[@]}" "$@" 2>/dev/null) || STATUS=000
}

get() { request GET "$1" "${2:-}"; }
post_json() { request POST "$1" '' -H 'Content-Type: application/json' -d "$2"; }

pass() { log "  ok  $1"; }

fail() {
  log " FAIL $1"
  log "      request: $2"
  log "      answer:  HTTP $STATUS $(head -c 300 "$BODY")"
  FAILURES=$((FAILURES + 1))
}

expect_status() {
  if [[ $STATUS == "$2" ]]; then pass "$1 -> HTTP $STATUS"; else fail "$1" "$3"; fi
}

# expect_json runs a jq predicate against the last answer: a missing field, a renamed one or
# a wrong type all fail it, which is exactly what a contract check is for.
expect_json() {
  if jq -e "$2" "$BODY" >/dev/null 2>&1; then pass "$1 -> $2"; else fail "$1 ($2)" "$3"; fi
}

expect_header() {
  if grep -qi "$2" "$HEADERS"; then pass "$1"; else fail "$1" "the header $2 is missing from: $(head -5 "$HEADERS")"; fi
}

# Waits for the service to answer: the API opens the port only after the database and its
# five schemas are checked, so a ready /readyz means the whole wire is up.
wait_ready() {
  local left=60
  while [ $left -gt 0 ]; do
    get /readyz
    [[ $STATUS == 200 ]] && { log "api is ready: $BASE"; return 0; }
    sleep 2
    left=$((left - 2))
  done
  log "api did not become ready in 60s on $BASE, the last answer: $(head -c 300 "$BODY")"
  exit 1
}

wait_ready

log ' probes '
get /healthz
expect_status 'GET /healthz' 200 'GET /healthz'
expect_json 'healthz says ok' '.status == "ok"' 'GET /healthz'
get /readyz
expect_status 'GET /readyz' 200 'GET /readyz'
expect_json 'readyz sees the database' '.db.ok == true' 'GET /readyz'

log ' authorization '
get '/api/v1/characters?perPage=1'
expect_status 'a protected route without a token' 401 'GET /api/v1/characters?perPage=1'
expect_header '401 as application/problem+json' 'content-type: *application/problem+json'
expect_header '401 with a challenge header' 'www-authenticate: *Bearer'
expect_json '401 as RFC 9457' 'has("title") and .status == 401 and has("detail")' 'GET /api/v1/characters?perPage=1'

post_json /api/v1/auth/token '{"username":"TESTUSER","password":"wrongpass"}'
expect_status 'a wrong password is refused' 401 'POST /api/v1/auth/token (wrongpass)'

post_json /api/v1/auth/token '{"username":"TESTUSER","password":"passuser"}'
expect_status 'sign-in with the fixture account' 200 'POST /api/v1/auth/token'
expect_json 'a token is handed out' '.data.token | length > 0' 'POST /api/v1/auth/token'
expect_json 'sign-in names the account' '.data.account.username == "TESTUSER"' 'POST /api/v1/auth/token'
TOKEN=$(jq -r '.data.token // ""' "$BODY")

get /api/v1/auth/me "$TOKEN"
expect_status 'GET /api/v1/auth/me with a token' 200 'GET /api/v1/auth/me'
expect_json 'me names the same account' '.data.username == "TESTUSER"' 'GET /api/v1/auth/me'

log ' characters '
get '/api/v1/characters?perPage=1' "$TOKEN"
expect_status 'the character list' 200 'GET /api/v1/characters?perPage=1'
expect_json 'the {"data","meta"} envelope' 'has("data") and has("meta")' 'GET /api/v1/characters?perPage=1'
expect_json 'total from the seeds (58 characters)' '.meta.total == 58' 'GET /api/v1/characters?perPage=1'
expect_json 'perPage is honoured' '.data | length == 1' 'GET /api/v1/characters?perPage=1'
expect_json 'a list row has its code and name' '.data[0] | .id > 0 and (.name | length > 0)' 'GET /api/v1/characters?perPage=1'

get '/api/v1/characters?perPage=1&sort=level&order=desc&locale=ruRU' "$TOKEN"
expect_json 'the locale goes into meta' '.meta.locale == "ruRU"' 'GET /api/v1/characters?locale=ruRU'
expect_json 'sorting works' '.data[0].level == 80' 'GET /api/v1/characters?sort=level&order=desc'

get /api/v1/characters/2 "$TOKEN"
expect_status 'the card by id' 200 'GET /api/v1/characters/2'
expect_json 'the card reads' '.data | .id == 2 and (.name | length > 0)' 'GET /api/v1/characters/2'

get /api/v1/characters/by-name/Tatasia "$TOKEN"
expect_status 'the card by name' 200 'GET /api/v1/characters/by-name/Tatasia'
expect_json 'by name is the same character' '.data.id == 2 and .data.name == "Tatasia"' 'GET /api/v1/characters/by-name/Tatasia'

get /api/v1/characters/2/equipment "$TOKEN"
expect_status 'the character equipment' 200 'GET /api/v1/characters/2/equipment'
expect_json 'the equipment names the character' '.data.characterId == 2' 'GET /api/v1/characters/2/equipment'

get /api/v1/characters/2507/talents "$TOKEN"
expect_status 'the character talents' 200 'GET /api/v1/characters/2507/talents'
expect_json '2507 has two builds (fixture)' '.data.characterId == 2507 and .data.hasSecondBuild == true' 'GET /api/v1/characters/2507/talents'

log ' directories (public) '
for route in /api/v1/catalog/races /api/v1/catalog/classes /api/v1/catalog/genders \
             /api/v1/catalog/equipment-slots /api/v1/catalog/inventory-types /api/v1/catalog/guilds; do
  get "$route"
  expect_status "GET $route without a token" 200 "GET $route"
  expect_json "$route is not empty" '.data | length > 0' "GET $route"
done

get '/api/v1/catalog/talent-trees?class=1'
expect_status 'the talent trees of a class' 200 'GET /api/v1/catalog/talent-trees?class=1'
expect_json 'the trees are there' '.data | length > 0' 'GET /api/v1/catalog/talent-trees?class=1'
expect_json 'a tree with its nodes and spellData' '.data[0] | (.talents | length > 0) and has("spellData")' 'GET /api/v1/catalog/talent-trees?class=1'

log ' error shape '
get /api/v1/no-such-route "$TOKEN"
expect_status 'an unknown path with a token' 404 'GET /api/v1/no-such-route'
expect_header '404 as application/problem+json' 'content-type: *application/problem+json'
expect_json '404 as RFC 9457' '.status == 404 and has("title")' 'GET /api/v1/no-such-route'

if [ "$FAILURES" -gt 0 ]; then
  log "smoke failed: $FAILURES checks"
  exit 1
fi

log 'the contract holds'
