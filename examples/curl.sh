#!/usr/bin/env bash
# Contract check against a running API: ./examples/curl.sh [base url]
#
# The script prints the answer of every endpoint, so a change in the response format is
# visible by eye. Feature endpoints are added by later stages of the plan; the service
# routes and the error format are here already.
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

# Error format: RFC 9457 in application/problem+json.
show GET /nope
show POST /healthz

printf '\n'
