# acore-api

![CI](https://github.com/altwazar/acore-api/actions/workflows/ci.yml/badge.svg)

REST API over the databases of a WotLK server built on [AzerothCore](https://github.com/azerothcore/azerothcore-wotlk).

Implemented:

- the service routes `GET /healthz` and `GET /readyz`;
- the character list `GET /api/v1/characters` — pagination, filters (`guildId`, `guildName`,
  `name`, `race`, `class`, `gender`, `faction`, `isBot`), sorting, the `locale` parameter;
- the character card `GET /api/v1/characters/{id}` and `GET /api/v1/characters/by-name/{name}` —
  creation date and last login, money and PvP counters, achievements, guild, arena, skills,
  talent points per tree and per build, playerbot flags;
- equipment `GET /api/v1/characters/{id}/equipment` and
  `GET /api/v1/characters/by-name/{name}/equipment` — the worn items (the slot area 0..19):
  name through `?locale=`, icon, durability, armor/block, weapon damage and speed, stats,
  sockets with their bonus, the applied enchantment, the random suffix, the set;
- login with a game account `POST /api/v1/auth/token` (the password is verified by
  recomputing its SRP6 verifier) and the account card of the token owner `GET /api/v1/auth/me`;
- character talents `GET /api/v1/characters/{id}/talents` and
  `GET /api/v1/characters/by-name/{name}/talents` — learned talents grouped by build
  (`specMask`), which build is active, the rank and the maximum of every talent, points per tree;
- the catalogs for the frontend `GET /api/v1/catalog/{races,classes,genders,equipment-slots,
  inventory-types}` (dictionaries), `GET /api/v1/catalog/guilds` (the guild catalog read from
  `acore_characters.guild`) and `GET /api/v1/catalog/talent-trees` — the complete talent trees
  from the `aowow` reference (`dbc_talent`/`dbc_talenttab`): nodes with their positions,
  prerequisites, rank texts and art file names; filtered by `?class=`.

Apart from the service routes, the catalogs and the login route itself, everything requires
`Authorization: Bearer <token>`; login issues the token and it lives for a short time
(`API_AUTH_TOKEN_TTL`).

The contract is `openapi.yaml` and `docs/api.md`; where each field comes from, the SQL proofs,
the query plans and the fixtures are in `discovery/endpoint/api/v1/{characters,auth,equipment,talents}/`
and `testdata/seed/`.

## Running

```sh
make testdb              # MySQL 8.4 test database in podman (127.0.0.1:3307)
cp .env.example .env     # listen address, database access, API_AUTH_SECRET
make run                 # go run ./cmd/api
```

Without `.env` the API listens on `127.0.0.1:8080`, but it does not start without `DB_HOST`,
`DB_USER` and `DB_PASSWORD` — database access is mandatory. The local test database from
`make testdb` matches the values in `.env.example` (`acore` / `acore`, port 3307).

Authorization is on by default, so `.env` also needs `API_AUTH_SECRET` — the key that tokens are
signed with; without it the API exits at startup with a hint (`openssl rand -base64 32`). For a
local run authorization can be switched off entirely: `API_AUTH_ENABLED=false`.

What the service answers:

```sh
curl http://127.0.0.1:8080/healthz   # {"status":"ok"} — the process is alive, the database is not checked
curl http://127.0.0.1:8080/readyz    # {"status":"ok","db":{"ok":true,"latencyMs":1}} — the database answers

# login: the fixtures of testdata/seed (TESTUSER / passuser, TESTGM / passgm)
curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
     -H 'Content-Type: application/json' \
     -d '{"username":"TESTUSER","password":"passuser"}'

curl -H "Authorization: Bearer $TOKEN" \
     'http://127.0.0.1:8080/api/v1/characters?perPage=5&sort=level&order=desc'
```

`/readyz` sends a `PING` to the database on every call and answers 503 in `application/problem+json`
when the database does not answer; the process keeps running. At startup the API additionally
checks that all five canonical schemas exist and exits with a clear error if one is missing or the
server is unreachable.

Errors of the protected routes — 401 in `problem+json` with `WWW-Authenticate: Bearer`
(`error="invalid_request"` without a token, `error="invalid_token"` with an unaccepted one); login
answers 401 on a wrong name/password pair, 403 on a locked or banned account, 429 with
`Retry-After` when the login rate limit is exceeded.

Checking the contract against a running API:

```sh
./examples/curl.sh http://127.0.0.1:8080
```

## Configuration

Settings are read from `.env` and environment variables, and flags take priority over them:
flag > environment variable > `.env` > default. Secrets (`DB_PASSWORD`,
`API_AUTH_SECRET`) live only in `.env`, which is in `.gitignore`; the sample is `.env.example`.
Neither the database password nor the signing key is a command line flag, and neither reaches the
logs or the error messages.

| Flag | Variable | Default | Purpose |
| --- | --- | --- | --- |
| `--host` | `API_HOST` | `127.0.0.1` | IP or hostname to listen on |
| `--port` | `API_PORT` | `8080` | TCP port |
| `--env-file` | — | `.env` | path to the `.env` file |
| `--version` | — | — | version of the built binary |
| `--db-host` | `DB_HOST` | — | address of the azerothcore MySQL server, required |
| `--db-port` | `DB_PORT` | `3306` | MySQL port |
| `--db-user` | `DB_USER` | — | database user, required |
| — | `DB_PASSWORD` | — | user password, required; environment or `.env` only |
| — | `API_LOG_FORMAT` | `text` | access log format: `text` or `json` |
| — | `API_DEV` | `false` | gin debug logs and the debug level |
| — | `API_DEFAULT_LOCALE` | `enUS` | default value of `?locale=` |
| — | `API_TRUSTED_PROXIES` | — | proxies whose `X-Forwarded-For` is trusted (IPs and CIDRs); without them the client address is the whole connection |
| — | `API_AUTH_ENABLED` | `true` | require a Bearer token on every route except the public ones |
| — | `API_AUTH_SECRET` | — | HS256 key signing tokens, ≥32 bytes; required when authorization is on |
| — | `API_AUTH_TOKEN_TTL` | `1h` | token lifetime (from `1m` to `24h`), it cannot be revoked earlier |
| — | `API_AUTH_ISSUER` | `acore-api` | issuer written into the token and demanded on verification |
| — | `API_AUTH_REALM_ID` | `-1` | RealmId of the `account_access` row, `-1` — any realm |
| — | `API_AUTH_LOGIN_RATE` | `10-M` | login rate limit per address and per name ("limit-period": `S`, `M`, `H`, `D`) |

`--help` prints the same description with examples straight from the binary.

Schema names are not configurable: `acore_auth`, `acore_characters`, `acore_playerbots`,
`acore_world`, `aowow` are baked into the code and the SQL (`internal/platform/db.Schemas`). The
connection string is built without a database name, one connection pool serves all five schemas,
and SQL always names tables with their schema.

## Test database

```sh
make testdb          # start the container (or reuse it) and wait until it is ready
make testdb-down     # stop it, the volume with the data is kept
make testdb-reset    # remove the container and the volume (structure + data)
make testdb-logs     # container logs
make seed            # load testdata/seed/*.sql (fixture rows, see testdata/seed/README.md)
make seed-gen        # regenerate those fixtures from the research database
./scripts/testdb.sh exec   # mysql shell inside the container
```

Container `acore-api-testdb`, image `mysql:8.4` (the same server version as the production
AzerothCore), address `127.0.0.1:3307`, volume `acore-api-testdb-data-3307`.
`testdata/init/01-schemas.sql` creates the five schemas (charset/collation as on production) and
the user `acore` with `SELECT` only — writes in tests fail on their own. A fresh volume gets the
structure from `db/schema/*.sql` once — 693 tables, a snapshot of the production database without
data; repeated `make testdb` leaves it untouched, and the fixtures survive a restart.

The fixtures `testdata/seed/*.sql` are a minimal export from the production database, enough for
the fields and the filters of the character list, the card, the equipment and the talents (40
accounts, 58 characters of which 51 are playerbots, 21 guilds, 105 ranks, 48 memberships, 985
talents, 7 of them synthetic — the second build of 2507, which is why his `characters` row is
exported with `talentGroupsCount = 2` and `activeTalentGroup = 1`; 919 worn items of all 58
characters and their closure — 487 item templates with all eight name locales, icons,
enchantments, suffixes and sets from `aowow`; the whole talent table `aowow_talents` and the
closure of the trees — 892 `dbc_talent` nodes, 33 `dbc_talenttab` trees, 675 `dbc_spellicon` icons
and 2310 rank spells of `dbc_spell`). `make seed-gen` regenerates them from
`testdata/seed/manifest.tsv` (the same research access, the password from the environment); the
coverage rules and the absence of secrets are described in `testdata/seed/README.md`, the checks
are `discovery/endpoint/api/v1/characters/04-verify-fixtures.sql`,
`discovery/endpoint/api/v1/equipment/05-verify-fixtures.sql` and
`discovery/endpoint/api/v1/talents/04-verify-fixtures.sql`. The login accounts
(`testdata/seed/15-account-auth.sql`) are written by hand: their SRP6 pairs were computed for the
fixtures, and `make seed-gen` does not touch them.

## Test database structure and the canonical snapshot

`db/schema/*.sql` is a normalized DDL snapshot of the production database (tables only, no data).
It is the reference: it is never adapted to the code, the tests or the generators (see AGENTS.md).

```sh
make dump-schema     # mysqldump --no-data of the production database -> discovery/schema/ (not in git)
make schema          # discovery/schema -> db/schema (qualified names, CREATE DATABASE)
make verify-schema   # test database against production: DDL diff + information_schema fingerprint
```

`dump-schema`/`verify-schema` need `RESEARCH_DB_HOST/PORT/USER/PASSWORD` — research access to the
production MySQL (SELECT only), the password from the environment only. The comparison diffs dumps
taken by the same client (mysqldump 8.4 from the `mysql:8.4` image) and fingerprints of
`information_schema` (columns, indexes, engines, collations); the last run — zero differences
across all five schemas.

## Commands

| Command | What it does |
| --- | --- |
| `make run` | starts the API (`go run ./cmd/api`) |
| `make build` | builds `bin/api`, the version is embedded through `-ldflags` |
| `make vet`, `make lint` | `go vet` + `gofmt -l` + `go mod tidy -diff` (direct imports must be in the direct block) |
| `make test` | tests, needs no external dependencies |
| `make test-integration` | tests against the test database (`make testdb`), variables `TEST_DB_*` |
| `make fmt` | `gofmt -w .` |
| `make testdb` | the test database in podman, see the "Test database" section |
| `make seed` | loads the fixtures `testdata/seed/*.sql` into the test database |
| `make seed-gen` | regenerates the fixtures from the production database through `testdata/seed/manifest.tsv` |
| `make dump-schema` | structure snapshot of the production database into `discovery/schema/` |
| `make schema` | normalizes the snapshot into `db/schema/` |
| `make verify-schema` | checks the structure of the test database against production |
| `make sqlc` | builds `db/sqlc` from the snapshot and regenerates `db/gen` |
| `make ci-db` | loads `testdata/init` + `db/schema` + `testdata/seed` into a MySQL reached over TCP (no podman), `CI_DB_HOST`/`CI_DB_PORT`/`CI_DB_ROOT_PASSWORD` |
| `make ci-integration` | integration tests with `-race` against that database (`CI_DB_USER`/`CI_DB_PASSWORD`) |
| `make ci-smoke` | contract assertions against a running API (`CI_API_URL`), the gate `.github/workflows/ci.yml` uses |

## Continuous integration

`.github/workflows/ci.yml` runs on every pull request and on every push to `main`, and it runs the
same commands the Makefile defines:

| job | what it checks |
| --- | --- |
| `lint` | `make lint` — `go vet`, `gofmt -l`, `go mod tidy -diff` |
| `test` | `go test -count=1 -race ./...` — the integration tests skip themselves without a database |
| `sqlc` | `make sqlc`, then `git diff --exit-code db/gen go.mod go.sum`: the generated code has to be committed as generated |
| `integration` | `make ci-db`, `make ci-integration`, then the built `bin/api` checked by `make ci-smoke` |

The `mysql:8.4` service container mirrors `scripts/testdb.sh`: the same charset and collation, and
the five schemas plus the SELECT-only `acore` user come from `testdata/init/01-schemas.sql`, so the
job runs against the same database as the local `make testdb && make seed`. Everything the workflow
sets is a fixture (`ci-root-fixture`, `acore`/`acore`) or a throwaway signing key - no repository
secret is involved, and the login the smoke check performs uses the fixture account
`testdata/seed/15-account-auth.sql`.

`.github/workflows/security.yml` runs `govulncheck` on push, on pull requests and once a week: a CVE
in a dependency reports itself without being a required check, so it cannot block a pull request.

Both workflows install Go from `env.GO_VERSION` (`1.27.5`) rather than from `go.mod`. The `go`
directive of `go.mod` (`1.27.4`) is the floor the code compiles with - it is the release where
GO-2026-6859, a crash of the HTTP/1 server in `net/http`, is fixed - while the pipeline builds,
tests and scans on the newest patch release of the 1.27 branch: the standard library of 1.27.4
still carries GO-2026-7052 (`net/http/httputil`) and GO-2026-7038 (`encoding/json`), both reachable
from this project and both fixed in go1.27.5. Raising the floor instead would break local builds -
the development toolchain is a distribution build whose `GOTOOLCHAIN` is compiled in as `local`, so
it refuses a newer floor. Run `govulncheck` under a released Go: a distribution build whose version
is not a plain release (`go1.27.4-X:...`) makes the scanner skip the standard library and report
fewer findings than there are - `GOTOOLCHAIN=go1.27.5` gives a comparable scan.

`make dump-schema`, `make schema`, `make verify-schema` and `make seed-gen` stay local: they need
`$RESEARCH_DB_HOST`, research access to the production database, which is not stored on GitHub.

## Project layout

```
cmd/api/main.go                  wire: flags -> configuration -> database -> httpx
cmd/api/app.go                   the urfave/cli command, pool connection, the allowlist of public
                                 routes, shutdown on a signal
internal/config/                 flags + .env + environment variables, validation, DSN
                                 (http.go, db.go, auth.go), canonical schema names
internal/catalog/                enum dictionaries: races and factions, classes, gender, locales,
                                 gmlevel, expansion, bot types, arena brackets, skill lines and
                                 talent trees, equipment slots and inventory types, item quality
                                 and subclasses, stats, damage schools, socket colors (part of
                                 them is built from the aowow reference)
internal/catalogapi/             HTTP layer of the dictionaries: /api/v1/catalog/{races,classes,
                                 genders,equipment-slots,inventory-types}
internal/platform/db/            MySQL pool, ping, the check that the five schemas exist
internal/platform/httpx/         the gin engine, the access log in slog, /healthz, /readyz,
                                 the {"data","meta"} envelope, pagination/sorting/locale,
                                 RFC 9457 errors, server shutdown
internal/characters/             GET /api/v1/characters and the card: handler -> service -> repository
internal/equipment/              GET /api/v1/characters/{id}/equipment and by-name: the same layers,
                                 one joined query, the dictionary of slots and item signatures
internal/talents/                GET /api/v1/characters/{id}/talents and by-name: learned talents
                                 grouped by build (the specMask areas), the same pair of queries
internal/talenttrees/            GET /api/v1/catalog/talent-trees (reads the aowow reference,
                                 this is not a dictionary; filter ?class=)
internal/auth/                   srp6.go token.go repository.go service.go dto.go handler.go
                                 middleware.go limiter.go: login, tokens, public routes
internal/guilds/                 GET /api/v1/catalog/guilds (reads guild, this is not a dictionary)
db/queries/characters/           SQL for sqlc: the list (17 queries: the counter and the pages per
                                 sort) and the card (7)
db/queries/equipment/            equipment: worn items by guid and by name (3)
db/queries/talents/              learned talents by guid and by name (3)
db/queries/talenttrees/          the talent tree from aowow with its rank texts (1)
db/queries/auth/                 the account row, the bans and the grants for login and /auth/me (4)
db/queries/guilds/               the guild list (1)
db/gen/                          sqlc generated code (characters, equipment, auth,
                                 guilds, talents, talenttrees)
db/schema/                       the canonical DDL snapshot of the production database (5 schemas, tables only)
db/sqlc/                         the subset of the snapshot for the sqlc parser (not in git)
testdata/init/                   the schemas and the acore user for a fresh test database volume
testdata/seed/                   the test database fixtures (58 characters, 21 guilds, 919 worn
                                 items, the complete talent reference) + manifest.tsv
scripts/testdb.sh                the podman container with MySQL 8.4 + loading db/schema
scripts/seed.sh                  loading the fixtures into the test database
scripts/make-seed.sh             exporting the fixtures from the production database (no secrets, no hashes)
scripts/gen-sqlc-schema.sh       the db/schema subset for the sqlc parser (db/sqlc, not in git)
scripts/{dump,prep,verify}-schema.sh  snapshot, normalization and structure comparison
scripts/ci-load-db.sh            loading schemas and fixtures into a MySQL over TCP (the CI path)
scripts/ci-smoke.sh              contract assertions against a running API (the CI gate)
.github/workflows/               ci.yml (lint, tests with -race, sqlc drift, integration + smoke)
                                 and security.yml (govulncheck)
discovery/endpoint/              SQL proofs for every endpoint (schema structure, where the
                                 fields come from, the plan and the cost of the query)
openapi.yaml  docs/api.md        the API contract and its human-readable description
examples/curl.sh                 checking the contract against a running API
sqlc.yaml                        sqlc configuration
```

The dictionaries (`internal/catalog`), the first feature (`internal/characters`), the character
card, the equipment (`internal/equipment`), authorization (`internal/auth`), the guild catalog
(`internal/guilds`) and the talents (`internal/talents` together with the `internal/talenttrees`
reference) are wired in; the API conventions (the response envelope, RFC 9457 for errors,
pagination, locales, the allowlist of public routes) are fixed in `AGENTS.md`. The next features
(quests, arena as its own endpoint, individual progression) get their own package under `internal/`
with the same layers.

## Tests

```sh
make test               # unit and smoke tests, no external dependencies
make testdb && make test-integration
make run                # in another shell, then:
make ci-smoke           # the contract assertions CI runs, against the running API
```

CI always runs the suite with `-race` (`go test -count=1 -race ./...` and `make ci-integration`);
locally `make test` stays the fast one.

Covered: resolving settings from `.env`/environment/flags (including `API_DEFAULT_LOCALE`,
`API_AUTH_*` and `API_TRUSTED_PROXIES`), building the DSN and the mandatory variables; the answers
of `/healthz` and `/readyz` (including 503 and the check timing out); the RFC 9457 error format on
404, 405 and after a panic; the `{"data","meta"}` envelope, pagination, the allowlists of sorting
and locales; the dictionaries of `internal/catalog` against the discovery measurements; the
parameters of the character list (id ranges, the three states of `isBot` and `faction`, the set of
races in the SQL and in the dictionary are compared by a test, ignoring unknown parameters),
case-insensitive search by name (`?name=`: trimming, an empty term as 400, `%` and `_` as ordinary
term characters), building the card with a stub repository and its blocks (arena, achievements,
skills, talents per build); the JSON contract of the handler (`guild` absent for guildless
characters, 400 before touching the database, 500 without details); authorization — SRP6 on vectors
and on the real verifiers of the fixtures, signing and verifying tokens (another key, another
issuer, algorithm substitution, lifetime), the login rate limit and `Retry-After`, the allowlist of
public routes (including a path with `..` that escapes the public prefix), the 401/403/429 answers
of the login route. The integration tests of `internal/platform/db`, `internal/characters`,
`internal/equipment`, `internal/auth` and `internal/guilds` check the connection to MySQL 8.4 with
five schemas, the character list on the fixtures of the test database (58 rows, the filters, search
by name including the escaping of wildcards, pagination, every sorting variant), the whole card, the
equipment on the fixtures (the set of item fields, name localization, sockets with their bonuses,
sets, suffixes and enchantments), the account and ban rows and the guild catalog — without
`TEST_DB_HOST` they are skipped.

## License

GPL-2.0-or-later, the full text is in `LICENSE`. Copyright (C) 2026 Denis Zhdanov.

The license follows from the material rather than from a preference:

- `db/schema/*.sql` is a normalized structure snapshot of the AzerothCore databases (`acore_auth`,
  `acore_characters`, `acore_playerbots`, `acore_world`), and they are distributed under GPL-2.0;
  `testdata/seed/*.sql` exports rows of those same schemas and of the `aowow` reference;
- `db/gen/` is the Go code that `make sqlc` generates from that snapshot;
- all the remaining code, `openapi.yaml` and the documentation were written to work with this
  material, so the project as a whole lives under one license rather than two.

The materials of Blizzard Entertainment are not covered by this license: item, spell and talent
names and descriptions, icons and the rest of the game data (`item_template_locale`, the `aowow`
and `dbc_*` tables) belong to Blizzard. The repository describes a tool over the database of a
private server that whoever deploys it is entitled to run. Neither Blizzard Entertainment nor the
AzerothCore team has any connection to this project.
