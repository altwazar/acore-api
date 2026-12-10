# acore-api API reference

A short description of the routes and their parameters. The formal contract is
`openapi.yaml`; checking it against a running service is `examples/curl.sh` (prints every answer)
or `scripts/ci-smoke.sh` (asserts and fails, the gate `.github/workflows/ci.yml` runs). The general
rules are fixed in `AGENTS.md`.

## General rules

- A successful response is `{"data": ..., "meta": {...}}`; single objects have no `meta`.
- Errors are RFC 9457, `application/problem+json`: `type`, `title`, `status`, `detail`
  (the explanation is in English, this is contract text), `instance` (the requested path).
  404 for an unknown path and 405 for a wrong method use the same format.
- Pagination: `?page=` starts at 1, `?perPage=` from 1 to 100 (50 by default). Going over
  the ceiling is an error, not a silent clamp. The total number of rows in the result set
  is `meta.total`.
- JSON keys and parameters are lowerCamelCase. Dates are RFC3339 UTC (the character list
  has no dates, the character card returns `creationDate` and `lastSeenAt`).
- Locale: `?locale=`, allowlist `enUS deDE esES esMX frFR koKR ruRU zhCN zhTW`,
  an omitted parameter defaults to `API_DEFAULT_LOCALE`. The response echoes it in
  `meta.locale`. Text and its localization are taken from their own source: for `acore_*`
  text the base columns (enUS) and the `*_locale` tables, for `aowow` text its loc columns
  `*_loc{0,2,3,4,6,8}` (enUS, frFR, deDE, zhCN, esES, ruRU) with a fallback to `loc0`; the
  koKR/esMX/zhTW columns do not exist in `aowow`, they read `loc0` (`discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`).
  The character list and the character card have no localizable fields: race, class, skill
  and talent tree names are Go dictionaries with a single variant; item names in the
  equipment are localized by `item_template_locale`; the `aowow` loc columns are empty on
  this server, so reference text (`aowow`) is answered in enUS for any locale.
- Fields that the database does not have are absent from the response entirely: quest
  completion dates, arena battle history, the guild bank, transmog, raid logs, gems inserted
  into sockets, equipment presets. The same rule applies to the blocks of the character
  card — `guild` is absent for a character without a guild, not `null`.
- Unknown query parameters are ignored; known but invalid ones give 400.
- Apart from the service routes, the catalogs and login, every route requires
  `Authorization: Bearer <token>` — see "Authorization" below.

## Authorization

A token is issued by `POST /api/v1/auth/token` from the login and password of a game account
from `acore_auth`. There are no passwords in the database: an account row has an SRP6 pair —
`salt` and `verifier = g^x mod N`, where `x = H(salt | H(NAME | ":" | PASSWORD))` and H is
SHA1. Login is checked by recomputing the verifier from the row's name, password and salt —
this is exactly what authserver does at registration (`internal/auth/srp6.go`, the breakdown
is in `discovery/endpoint/api/v1/auth/README.md`). Name and password are case-insensitive in
the process: the server builds the hash from the uppercase form of both halves.

Open routes are an allowlist, a new endpoint is closed until it is named in the same place
where it appears (`cmd/api/app.go`, `publicRoutes()`):

| route | why it is open |
| --- | --- |
| `GET /healthz`, `GET /readyz` | process probes, the orchestrator calls them |
| `GET /api/v1/catalog/*` | dictionaries of races, classes, gender, equipment slots and inventory types, the guild list |
| `POST /api/v1/auth/token` | login; it is also what issues the token |

An unaccepted request answers 401 in problem+json plus a `WWW-Authenticate` header — the
scheme plus an `error`, as in RFC 7235: `error="invalid_request"` when there is no token (or
a different scheme was sent), `error="invalid_token"` when a token was sent but is not
accepted (expired, foreign signature, foreign issuer, account deleted). The login route
answers with its own `error="invalid_request"` — there it is a name/password pair that did
not pass, not a token. `API_AUTH_ENABLED=false` turns authorization off entirely — that is
how the API is run locally and how its contract tests check it.

### `POST /api/v1/auth/token`

```bash
curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
     -H 'Content-Type: application/json' \
     -d '{"username":"TESTUSER","password":"passuser"}'
```

```json
{"data":{"token":"eyJhbGciOiJIUzI1NiIs...",
          "tokenType":"Bearer",
          "issuedAt":"2026-12-08T11:00:00Z",
          "expiresAt":"2026-12-08T12:00:00Z",
          "account":{"id":9001,"username":"TESTUSER","gmlevel":0,"gmlevelName":"Player",
                     "isBot":false,"locale":"enUS","expansion":2,
                     "expansionName":"WrathOfTheLichKing"}}}
```

- `400` — the body is not JSON, or `username`/`password` are empty, or the name is longer
  than 32 characters (`account.username`);
- `401` `Invalid username or password` — one wording for both an unknown name and a wrong
  password, and SRP6 is computed in both cases, so the answer cannot be told apart either by
  text or by timing;
- `403` — the account is locked (`account.locked`), banned (`account_banned`), the address is
  banned (`ip_banned`) or it is a bot account (`username LIKE 'rndbot%'`);
- `429` — the login rate limit is exceeded, `Retry-After` says how many seconds are left;
- `500` — the database did not answer; this is not "wrong password".

The order of checks: address ban → password → lock → bot → account ban. The answers about
locking and banning are only given after a correct password, so that enumerating the list of
names without passwords learns nothing.

### `GET /api/v1/auth/me`

The account card named by the token (`data` = the same `account` block, but read in full:
login does not include `joinDate`, `lastLoginDate` and `timePlayedSeconds`). The row is read
anew, so changed `gmlevel` and locale are visible without a new login. If the account was
deleted, the token signature is still valid, but the answer is 401: a new login is needed.

### The token

An HS256 JWT signed with the key `API_AUTH_SECRET`; inside are `sub` (the account id),
`username`, `gmlevel`, `isBot`, `iss`, `iat`/`nbf`/`exp`. The signature, the algorithm (only
`HS256`), the issuer and the lifetime are all checked. The server keeps no sessions: a token
cannot be revoked before `expiresAt`, so the lifetime is short (`API_AUTH_TOKEN_TTL`, 1 hour
by default). The access level is present in the token, but so far it does not affect access to
routes — endpoints are not yet separated by `gmlevel`.

The API counts the login rate itself, in the memory of its own process (counters per client
address and per account name): `account.failed_logins` and automatic locking are written by
authserver, while the database user has `SELECT` only. With two API instances behind a load
balancer a shared counter is needed (`limiter` has a redis driver).

### Settings

| variable | meaning |
| --- | --- |
| `API_AUTH_ENABLED` | `false` — the API is open (`true` by default) |
| `API_AUTH_SECRET` | the signing key, no shorter than 32 bytes; environment or `.env` only, there is no flag |
| `API_AUTH_TOKEN_TTL` | the token lifetime, from 1 minute to 24 hours (`1h` by default) |
| `API_AUTH_ISSUER` | the issuer in `iss` and the requirement when validating (`acore-api` by default) |
| `API_AUTH_REALM_ID` | the realm whose `account_access` grant is considered; `-1` = all realms |
| `API_AUTH_LOGIN_RATE` | the login rate as "limit-period" (`10-M` by default) |
| `API_TRUSTED_PROXIES` | addresses/networks whose `X-Forwarded-For` we trust; empty by default — we trust the connection address |


## Service routes

| route | meaning |
| --- | --- |
| `GET /healthz` | the process is alive; the database is not checked. `{"status":"ok"}` |
| `GET /readyz` | the process is ready; every request does a `PING` to the database. `{"status":"ok","db":{"ok":true,"latencyMs":1}}`, on database failure — 503 in problem+json |

## `GET /api/v1/characters`

The character list. The card:

| field | type | source |
| --- | --- | --- |
| `id` | int | `characters.guid` |
| `name` | string | `characters.name` |
| `level` | int | `characters.level` |
| `gender` / `genderName` | int / string | `characters.gender` + dictionary (0 `Male`, 1 `Female`) |
| `race` / `raceName` | int / string | `characters.race` + dictionary (`Human`, `Orc`, ...) |
| `faction` | string | derived from the race: `Alliance` or `Horde`, there is no such column in the database |
| `class` / `className` | int / string | `characters.class` + dictionary (`Warrior`, `DeathKnight`, ...) |
| `isBot` | bool | `acore_auth.account.username LIKE 'rndbot%'` |
| `guild` | object `{id, name}` | `guild_member` → `guild`; absent for those without a guild |

### Parameters

| parameter | values | default | error |
| --- | --- | --- | --- |
| `page` | integer ≥ 1 | 1 | 400 |
| `perPage` | integer 1..100 | 50 | 400 |
| `sort` | `id`, `name`, `level`, `gender`, `race`, `class`, `isBot`, `guildName` | `id` | 400 |
| `order` | `asc`, `desc` | `asc` | 400 |
| `locale` | the locale allowlist | `API_DEFAULT_LOCALE` | 400 |
| `race` | 1..21 | — | outside the range 400; inside the range with no characters (9, 12..21) — an empty list |
| `class` | 1..11 | — | outside the range 400; 10 is not used — an empty list |
| `gender` | 0 or 1 | — | anything else 400 |
| `faction` | `all`, `Alliance`, `Horde` (exact case, as in the `faction` field of the response) | `all` | anything else 400; a combination with no rows (`faction=Horde&race=4`) and NPC races — an empty list |
| `guildId` | integer > 0 | — | anything else 400; a nonexistent guild — an empty list |
| `guildName` | a non-empty string, a substring of the guild name, case-insensitive and accent-insensitive; `%`, `_` and `\` are part of the term | — | empty/whitespace — 400; no matches (including a term longer than 24 characters) — an empty list |
| `name` | a non-empty string, a substring of the name, case-insensitive; `%`, `_` and `\` are part of the term | — | empty/whitespace — 400; no matches (including a term longer than 12 characters) — an empty list |
| `isBot` | `all`, `true`, `false` | `all` | anything else 400 |

Sorting: the secondary key is `id` in the same direction, pages are stable. With
`guildName` those without a guild come first under `asc` and last under `desc` (the MySQL
NULL ordering). There is no sorting by `faction` — it is a derived field.

`faction` filters on the same derived field as the `faction` field of the card: it is a set of
races (Alliance — 1, 3, 4, 7, 11; Horde — 2, 5, 6, 8, 10), the values are case-exact, as in the
response. NPC races (9, 12..21) belong to no faction, so `faction=` never returns them,
`race=` only. Combined with `race` the filter composes as an ordinary intersection:
`faction=Horde&race=4` — an empty list, not 400, the same logic as `race=9`.

`name` and `guildName` are built the same way: a substring (`%term%`), LIKE special characters
from user input are escaped (`?name=%` and `?guildName=%` look for the `%` character, not for
"all rows"), both sides of `LIKE` are lowercased, so `?name=adn`, `?name=ADN` and `?name=AdN`
give the same result set. What differs are the columns, and the difference in their collations
is visible from the outside: `characters.name` is `utf8mb4_bin` (`varchar(12)`), `guild.name`
is `utf8mb4_unicode_ci` (`varchar(24)`). Searching by character name is therefore sensitive to
spelling: `LOWER` folds case (`É` and `é` are one spelling), but `é` is not equated with `e`,
and a name must be written in the search exactly as it is stored. Searching by guild is, on the
contrary, insensitive both to case and to accents: `cafe` finds the guild `Café`, and
`?guildName=dyn`, `?guildName=DYN` and `?guildName=Dyn` give one result set even without
`LOWER` — it is kept so that both search predicates are identical and the result does not
depend on which collation the comparison resolves to. A term longer than its column
(13 characters for a name, 25 for a guild) cannot match — that is an empty list.

The match is by substring, the `idx_name` index is not used with a leading `%`; at the volume
of a private server searching by names is a scan, speeding it up is a separate task. There is
no roster scan for guilds: the plan reads `guild` (there is no index on `guild.name` either, but
the table is small) and descends through `guildid_key`. A substring also finds too much —
`?guildName=of` is eight guilds at once; if exactly one is wanted, that is what `?guildId=` is
for, and characters without a guild are never found through `?guildName=` (their `g.name` is
`NULL`). `meta.total` describes exactly the same filtered result set as the page, filters
combine as usual (`?name=ke&guildName=restless&isBot=false`).

### Examples

```sh
curl 'http://127.0.0.1:8080/api/v1/characters'
curl 'http://127.0.0.1:8080/api/v1/characters?page=2&perPage=10'
curl 'http://127.0.0.1:8080/api/v1/characters?sort=level&order=desc&perPage=5'
curl 'http://127.0.0.1:8080/api/v1/characters?isBot=false&guildName=Restless%20Fools'
curl 'http://127.0.0.1:8080/api/v1/characters?race=4&class=11'
curl 'http://127.0.0.1:8080/api/v1/characters?faction=Horde&perPage=5'
curl 'http://127.0.0.1:8080/api/v1/characters?faction=Alliance&isBot=false'
curl 'http://127.0.0.1:8080/api/v1/characters?guildId=21&sort=guildName'
curl 'http://127.0.0.1:8080/api/v1/characters?name=ke&sort=name'
curl 'http://127.0.0.1:8080/api/v1/characters?name=ADNIN'
curl 'http://127.0.0.1:8080/api/v1/characters?name=a&isBot=false&perPage=10'
# one guild search line finds several guilds and their characters
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=dyn&sort=guildName'
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=restless&name=ke'
# %25 is the "%" character: it is searched as an ordinary character, so the list is empty
curl 'http://127.0.0.1:8080/api/v1/characters?name=%25'
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=%25'
```

The response (abbreviated):

```json
{
  "data": [
    {
      "id": 2507,
      "name": "Keles",
      "level": 31,
      "gender": 0,
      "genderName": "Male",
      "race": 10,
      "raceName": "BloodElf",
      "faction": "Horde",
      "class": 2,
      "className": "Paladin",
      "isBot": false,
      "guild": { "id": 21, "name": "Restless Fools" }
    }
  ],
  "meta": { "page": 1, "perPage": 50, "total": 58, "locale": "enUS", "sort": "id", "order": "asc" }
}
```

An error:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters?race=99'
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "parameter race must be a whole number from 1 to 21: \"99\"",
  "instance": "/api/v1/characters"
}
```

An empty search term (`?name=`, as with `?guildName=`) gives the same error form, `%20` is a space:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=%20'
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "parameter guildName cannot be empty",
  "instance": "/api/v1/characters"
}
```

## `GET /api/v1/characters/{id}` and `GET /api/v1/characters/by-name/{name}`

The character card: what the list already has, plus appearance, time, economy, PvP counters,
the achievements summary, the guild with a rank, arena teams and ratings, skills and talents
by build and by tree. The response is an object without `meta`: a single row has neither a
page nor a sort.

Seven separate queries instead of one joined query — the plan and the breakdown are in
`discovery/endpoint/api/v1/characters/07-card.sql`: the blocks have their own cardinality
(one-to-many), a joined query would multiply the database rows and force it to compute
`COUNT(DISTINCT)` over a group that is not required to be non-empty. Names and labels
(`raceName`, `categoryName`, `bracket`, `treeName`, `rankName`, `botTypeName`) are given by the
code in `internal/catalog`, only numbers are read from the `aowow` reference — the achievement
weight, the tree number and the talent price in points. The `aowow` dictionary is the only
usable achievements catalog on this server: `acore_world.achievement_criteria_*` are empty, and
`aowow_achievement` has not been migrated into them (`08-dictionaries.sql`, 4).

Talents are `talents.specs[]`: a build, the total number of points spent in it and the trees
those points were spent in. `spec` is a bit of the `character_talent.specMask` field: 1 for the
first build, 2 for the second. The server stores no names for builds, and `character_action`
numbers them from 0, which is why the bit is what is returned. The points are the sum of
`aowow_talents.rank` over the character's rows, split by the bits of `specMask` rather than by
its value: `character_talent` stores a spell once per character (`PRIMARY KEY (guid, spell)`),
and `specMask` is the set of builds where it is learned, so the value 3 means "in both builds",
not a third one (`discovery/endpoint/api/v1/characters/10-talent-points.sql`).
A tree in which a build spent not one point is dropped from the list, as is a build without
trees; unspent points are not returned — the whole of this database has one build, and there is
nothing to divide the remainder between. In the example above, Keles's second build (and his
whole Holy tree) is synthesized by the fixtures: in the production database `specMask` is 1
everywhere. 346 Zanlatha has one build — `{spec: 1, points: 71}` with `Frost 53` and
`Unholy 18`; the `Blood` tree is absent because it has no points in it.

About the builds themselves the card speaks through two top-level fields, not inside `talents`:
`hasSecondBuild` — `characters.talentGroupsCount > 1`, whether the second build is open (present
for every character, `false` is also an answer), and `activeSpec` — the build the character is
standing in (`characters.activeTalentGroup + 1`, the same bit numbering as `specs[].spec`). The
fields are not inside the block: the `characters` columns exist even for one who has learned not
a single talent, while such a character has no `talents` block. `activeSpec` is absent when there
is no second build: in this database all 2507 characters have `talentGroupsCount = 1` and
`activeTalentGroup = 0`, so the field would be a server constant rather than a property of the
character (`discovery/endpoint/api/v1/characters/11-active-spec.sql`). The second build can be
open and contain no points — then `activeSpec` names a build that is not in `specs`. Switching
builds does not relabel the rows: `specMask` is a set, so the build identifier is stable and "do
the builds swap places" — they do not.

A block is absent entirely when there is no data: `guild` for a character without a guild,
`achievements` with no `character_achievement` rows, `arena` when there are neither teams nor
ratings, `talents` when no talents are learned, `botType` when the account has no
`playerbots_account_type` row (regular players do not have one). The only `null` field is
`lastSeenAt`: `logout_time = 0` means "no record of logging out". `skills` is always present:
even a level 1 character has weapon and language rows. An unknown code stays in the response as
a code without a name — `CharacterCard` does the same.

Searching by name is a whole-string match (`LOWER(c.name) = LOWER(?);`), not a substring: `Keles`,
`kElEs` and `KELES` find the same character, whereas `?name=` in the list is a search and there a
substring is needed. The path segment is checked by the game's name rule: one to twelve Latin
letters (`varchar(12)`, the server keeps no list of literal names) — otherwise 400; an unknown
name made of allowed letters — 404. `?locale=` has no effect on the card (the dictionaries have a
single text variant), the parameter is accepted and ignored, as it is for the list.

### Examples

```sh
curl 'http://127.0.0.1:8080/api/v1/characters/2507'
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles'
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/keles'
# 506 Amaneia: a bot, with no guild, talents or arena
curl 'http://127.0.0.1:8080/api/v1/characters/506'
# 346 Zanlatha: three teams, he is the captain of two of them
curl 'http://127.0.0.1:8080/api/v1/characters/346'
# 112 Idonleron: a personal rating in 3v3 and 5v5 while having only a 5v5 team
curl 'http://127.0.0.1:8080/api/v1/characters/112'
# 9 Merinna: there is a rating, there is no team (the roster was disbanded)
curl 'http://127.0.0.1:8080/api/v1/characters/9'
```

The response for 2507 (abbreviated: of the 34 `skills` rows two are shown — the first row of the
block and the first row of the next category; the block is sorted by the reference category, and
within a category by skill id):

```json
{
  "data": {
    "id": 2507,
    "name": "Keles",
    "level": 31,
    "gender": 0,
    "genderName": "Male",
    "race": 10,
    "raceName": "BloodElf",
    "faction": "Horde",
    "class": 2,
    "className": "Paladin",
    "skin": 7,
    "face": 2,
    "hairStyle": 2,
    "hairColor": 7,
    "facialStyle": 1,
    "creationDate": "2026-03-26T14:28:44Z",
    "online": false,
    "lastSeenAt": "2026-05-01T14:24:08Z",
    "timePlayedSeconds": 187414,
    "levelTimeSeconds": 5521,
    "moneyCopper": 134289,
    "pvp": { "honorPoints": 815, "honorPointsToday": 393, "kills": 46, "killsToday": 17 },
    "achievements": { "count": 30, "points": 300 },
    "guild": { "id": 21, "name": "Restless Fools", "rank": 0, "rankName": "Guild Master", "isLeader": true },
    "skills": [
      { "skill": 43, "skillName": "Swords", "category": 6, "categoryName": "Weapons", "value": 150, "max": 155 },
      { "skill": 184, "skillName": "Retribution", "category": 7, "categoryName": "Class", "value": 155, "max": 155 }
    ],
    "talents": {
      "specs": [
        {
          "spec": 1,
          "points": 28,
          "trees": [
            { "tab": 0, "treeName": "Holy", "points": 7 },
            { "tab": 1, "treeName": "Protection", "points": 5 },
            { "tab": 2, "treeName": "Retribution", "points": 16 }
          ]
        },
        {
          "spec": 2,
          "points": 13,
          "trees": [
            { "tab": 0, "treeName": "Holy", "points": 10 },
            { "tab": 1, "treeName": "Protection", "points": 2 },
            { "tab": 2, "treeName": "Retribution", "points": 1 }
          ]
        }
      ]
    },
    "hasSecondBuild": true,
    "activeSpec": 2,
    "isBot": false
  }
}
```

Durations are seconds as the server stores them (`totaltime`, `leveltime`), money is copper,
`creationDate` is RFC3339 UTC (`creation_date` is read as `UNIX_TIMESTAMP`: a TIMESTAMP column
depends on the session time zone, and the service's DSN does not set one). There is no `arena` in
this example; for 346 Zanlatha it looks like this — `bracket` is a dictionary key for the `type`
code, not arithmetic (`type` 2/3/5 ↔ slot 0/1/2):

```json
{
  "arena": {
    "teams": [
      { "id": 35, "name": "Azeroth Athletes", "type": 2, "bracket": "2v2", "rating": 1614, "isCaptain": true },
      { "id": 11, "name": "Twix", "type": 3, "bracket": "3v3", "rating": 1276, "isCaptain": false },
      { "id": 49, "name": "Victorious", "type": 5, "bracket": "5v5", "rating": 1976, "isCaptain": true }
    ],
    "brackets": [
      { "slot": 0, "bracket": "2v2", "mmr": 1614, "maxMmr": 1614 },
      { "slot": 1, "bracket": "3v3", "mmr": 1276, "maxMmr": 1500 },
      { "slot": 2, "bracket": "5v5", "mmr": 1976, "maxMmr": 1976 }
    ]
  }
}
```

The personal rating `mmr` and the team rating `rating` are different columns that for these
rosters simply coincide in numbers: that is not a rule, and both halves of the block live
independently.

112 Idonleron has only a 5v5 team, while his personal ratings are in two brackets: the `brackets`
half does not depend on the `teams` half, and the database has both separately.
```json
{
  "arena": {
    "teams": [
      { "id": 140, "name": "A Team", "type": 5, "bracket": "5v5", "rating": 1218, "isCaptain": false }
    ],
    "brackets": [
      { "slot": 1, "bracket": "3v3", "mmr": 1684, "maxMmr": 1684 },
      { "slot": 2, "bracket": "5v5", "mmr": 1218, "maxMmr": 1500 }
    ]
  }
}
```

For 9 Merinna the team was disbanded and only the rating row is left of the character — there is
no `teams` in the block at all:

```json
{ "arena": { "brackets": [ { "slot": 0, "bracket": "2v2", "mmr": 1082, "maxMmr": 1500 } ] } }
```

Errors:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Nosuchchar'   # 404, a name made of allowed letters
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Kevin2'       # 400: a digit outside the name rule
curl 'http://127.0.0.1:8080/api/v1/characters/0'                    # 400: guids start at 1
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "a character name is one to twelve Latin letters: \"Kevin2\"",
  "instance": "/api/v1/characters/by-name/Kevin2"
}
```

The same form for `GET /api/v1/characters/0` — `a character id must be a whole number greater than
zero: "0"`, and for an unknown id: `Character with id 999999 not found`. The Cyrillic spelling of a
name (`Келес`) — 400: the column is a literal `varchar(12)` and the server stores no Cyrillic names.

## Equipment: `GET /api/v1/characters/{id}/equipment` and `GET /api/v1/characters/by-name/{name}/equipment`

The character's worn items: in `character_inventory` these are the rows with `bag = 0` and
`slot <= 19` (`bag` is the guid of the container holding the item; rows with `bag = 0` above slot
19 are the remaining bag slots, the cells of worn bags and the bank, and they are not part of the
response). One joined query; there is no pagination object — the worn area has no more than twenty
slots, the list is always complete and ordered by `slot`, and `meta` holds only `locale`. A
character with nothing worn gets `items: []`, not an absent field.

- The code and the dictionary key come in pairs: `quality`/`qualityName`, `invType`/`invTypeName`,
  `itemClass`/`itemClassName` and `itemSubclass`/`itemSubclassName` (the subclass is only
  meaningful inside a class). An unknown code stays in the response as a code without a name.
- The icon is `icon`, a lowercase file name without an extension (`aowow.dbc_itemdisplayinfo`);
  the file path is built by the front: `/images/wow/icons/{tiny,small,medium,large}/<icon>.jpg`.
- The item name is localized by `?locale=` through `item_template_locale` (for `enUS` the base
  column `item_template.name`). The `aowow` reference names (enchantment, suffix, set, socket
  bonus) are read from `name_loc*` by locale with a fallback to `loc0`; the cells are empty — the
  answer is enUS for any locale (Known data gaps). The keys of the Go dictionaries do not depend
  on the locale.
- Fields an item does not have are absent from the response: `durabilityCurrent`/`durabilityMax`
  as a pair and only on items that can wear out; `delay` and `damages` only on weapons (`delay`
  comes together with `damages`, on non-weapons it is the template's filler thousand);
  `containerSlots` only on bags; `armor` and `block` are always returned (zeros for the rest,
  `block` is non-zero only on shields); sockets, `socketBonus`, `enchant`, `randomProperty`, `set`
  on those that have them.
- `enchant` is the enchantment applied to the instance (the first group of
  `item_instance.enchantments`), `randomProperty` is the instance's random suffix
  (`randomPropertyId`). These are independent fields that can coexist on one item. Gems inserted
  into sockets are not returned — they sit in `enchantments` in the groups after the first
  (Known data gaps).
- The `{id}` and `{name}` rules and the 400/404 errors are the same as for the card.

```sh
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/2507/equipment'
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles/equipment?locale=ruRU'
```

The response `/api/v1/characters/2507/equipment` (abbreviated: 17 items, four are shown — the helm,
the belt with a suffix, the weapon and the bag):

```json
{
  "data": {
    "characterId": 2507,
    "characterName": "Keles",
    "items": [
      {
        "slot": 0, "slotName": "Head",
        "itemGuid": 6556266, "itemEntry": 4724,
        "name": "Humbert's Helm", "icon": "inv_helmet_20",
        "quality": 2, "qualityName": "Uncommon",
        "invType": 1, "invTypeName": "Head",
        "itemClass": 4, "itemClassName": "Armor",
        "itemSubclass": 2, "itemSubclassName": "LeatherArmor",
        "itemLevel": 30, "requiredLevel": 25,
        "durabilityCurrent": 39, "durabilityMax": 50,
        "armor": 76, "block": 0,
        "stats": [
          { "type": 7, "name": "Stamina", "value": 8 },
          { "type": 3, "name": "Agility", "value": 7 }
        ]
      },
      {
        "slot": 5, "slotName": "Waist",
        "itemGuid": 2479929, "itemEntry": 6594,
        "name": "Battleforge Girdle", "icon": "inv_belt_11",
        "quality": 2, "qualityName": "Uncommon",
        "invType": 6, "invTypeName": "Waist",
        "itemClass": 4, "itemClassName": "Armor",
        "itemSubclass": 3, "itemSubclassName": "MailArmor",
        "itemLevel": 28, "requiredLevel": 23,
        "durabilityCurrent": 27, "durabilityMax": 35,
        "armor": 108, "block": 0,
        "randomProperty": { "id": 1194, "name": "of the Bear" }
      },
      {
        "slot": 15, "slotName": "MainHand",
        "itemGuid": 10261993, "itemEntry": 13048,
        "name": "Looming Gavel", "icon": "inv_hammer_04",
        "quality": 3, "qualityName": "Rare",
        "invType": 13, "invTypeName": "Weapon",
        "itemClass": 2, "itemClassName": "Weapon",
        "itemSubclass": 4, "itemSubclassName": "OneHandMace",
        "itemLevel": 31, "requiredLevel": 26,
        "durabilityCurrent": 81, "durabilityMax": 90,
        "armor": 0, "block": 0,
        "delay": 2400,
        "damages": [ { "min": 33, "max": 62, "type": 0, "typeName": "Physical" } ],
        "stats": [
          { "type": 7, "name": "Stamina", "value": 6 },
          { "type": 3, "name": "Agility", "value": 3 }
        ]
      },
      {
        "slot": 19, "slotName": "Bag1",
        "itemGuid": 2565283, "itemEntry": 41600,
        "name": "Glacial Bag", "icon": "inv_misc_bag_enchantedrunecloth",
        "quality": 3, "qualityName": "Rare",
        "invType": 18, "invTypeName": "Bag",
        "itemClass": 1, "itemClassName": "Container",
        "itemSubclass": 0, "itemSubclassName": "Bag",
        "itemLevel": 80, "requiredLevel": 0,
        "armor": 0, "block": 0,
        "containerSlots": 22
      }
    ]
  },
  "meta": { "locale": "enUS" }
}
```

For an item that has sockets and the bonus for them (47 Adnin, chestpiece 43410), and for one with
an applied enchantment (2507, mail shirt 3733), these fields look like this:

```json
{
  "itemEntry": 43410,
  "sockets": [ { "color": 2, "colorName": "Red" }, { "color": 4, "colorName": "Yellow" } ],
  "socketBonus": { "id": 3310, "name": "+6 Intellect" }
}
```

```json
{
  "itemEntry": 3733,
  "enchant": { "id": 254, "name": "+25 Health" }
}
```

With `?locale=ruRU` item names are read from `item_template_locale` — 2507's helm becomes
`"Шлем Гумберта"`; the codes and the dictionaries do not change with the locale, and the `aowow`
reference names (suffix, enchantment, set) are taken from the loc columns with a fallback to
`loc0` — on this server they are empty, so the text is the same.

## Talents: `GET /api/v1/characters/{id}/talents` and `GET /api/v1/characters/by-name/{name}/talents`

Learned talents by build — more detailed than the `talents` block of the card, which stays a
summary of points. A `character_talent` row is one talent learned up to its highest rank:
`spellId` is the spell of that rank, `rank` is the learned rank, and the points on the talent are
equal to `rank` (the price of a rank is `aowow_talents.rank`, the same count as on the card,
`discovery/endpoint/api/v1/characters/10-talent-points.sql`; the build and tree totals match the
card — this is covered by an integration test).

- Builds are numbered by the bits of `specMask` (`spec: 1`, `spec: 2`), as in the block of the
  card; a row with bit 3 (for example Spiritual Focus) belongs to both builds and is returned in
  both. `hasSecondBuild` and `activeSpec` are the two talent-group columns of `characters`
  (`discovery/endpoint/api/v1/characters/11-active-spec.sql`), the rules are the same as on the
  card: `activeSpec` exists only with two groups and names the build in the same numbering.
- The trees of a build go by `tab` (0/1/2), the talents of a tree by grid position `(row, col)`.
  There are no tree names in the response: `tab` links the response to `/catalog/talent-trees`,
  and from that same reference the front takes the name, the icon and the rank descriptions by
  `talentId`.
- There is no pagination (a build holds no more than thirty talents), the order is fixed,
  `sort`/`order` are not accepted; `meta` is only `{locale}`.
- A character with no learned talents gets `specs: []`, not 404 and not an absent field: the
  character was found after all. This is a difference from the card, where the `talents` block is
  absent at zero rows.
- The `{id}` and `{name}` rules and the 400/404 answers are the same as for the card and the
  equipment.
- The response consists of ids and numbers — it contains no text (names and descriptions come from
  the tree reference), `?locale=` is validated and returned in `meta.locale`.

```sh
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/2507/talents'
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles/talents'
```

The response `/api/v1/characters/2507/talents` (abbreviated: build 1 is shown in full, of build 2
tree 0 and tree 2 are shown, tree 1 is omitted. The rows shared by both builds with bit 3 are
visible — Spiritual Focus 1432, Aura Mastery 1435 and Divine Favor 1433 in tree 0 — and the pair of
Blessing of Might: talent 1407 in build 1 is learned up to rank 5 (spell 20105), in build 2 up to
rank 1 (spell 20101); `activeSpec: 2` — the character stands in the second group):

```json
{
  "data": {
    "characterId": 2507,
    "characterName": "Keles",
    "class": 2,
    "className": "Paladin",
    "hasSecondBuild": true,
    "activeSpec": 2,
    "specs": [
      {
        "spec": 1,
        "active": false,
        "points": 28,
        "trees": [
          {
            "tab": 0,
            "points": 7,
            "talents": [
              { "talentId": 1432, "spellId": 20208, "rank": 5, "maxRank": 5 },
              { "talentId": 1435, "spellId": 31821, "rank": 1, "maxRank": 1 },
              { "talentId": 1433, "spellId": 20216, "rank": 1, "maxRank": 1 }
            ]
          },
          {
            "tab": 1,
            "points": 5,
            "talents": [
              { "talentId": 2185, "spellId": 20266, "rank": 5, "maxRank": 5 }
            ]
          },
          {
            "tab": 2,
            "points": 16,
            "talents": [
              { "talentId": 1407, "spellId": 20105, "rank": 5, "maxRank": 5 },
              { "talentId": 1631, "spellId": 25957, "rank": 2, "maxRank": 2 },
              { "talentId": 1464, "spellId": 20335, "rank": 1, "maxRank": 3 },
              { "talentId": 1401, "spellId": 20045, "rank": 2, "maxRank": 2 },
              { "talentId": 1633, "spellId": 26016, "rank": 2, "maxRank": 2 },
              { "talentId": 1481, "spellId": 20375, "rank": 1, "maxRank": 1 },
              { "talentId": 1634, "spellId": 26023, "rank": 2, "maxRank": 2 },
              { "talentId": 1755, "spellId": 31866, "rank": 1, "maxRank": 3 }
            ]
          }
        ]
      },
      {
        "spec": 2,
        "active": true,
        "points": 13,
        "trees": [
          {
            "tab": 0,
            "points": 10,
            "talents": [
              { "talentId": 1432, "spellId": 20208, "rank": 5, "maxRank": 5 },
              { "talentId": 1444, "spellId": 20239, "rank": 3, "maxRank": 3 },
              { "talentId": 1435, "spellId": 31821, "rank": 1, "maxRank": 1 },
              { "talentId": 1433, "spellId": 20216, "rank": 1, "maxRank": 1 }
            ]
          },
          {
            "tab": 2,
            "points": 1,
            "talents": [
              { "talentId": 1407, "spellId": 20101, "rank": 1, "maxRank": 5 }
            ]
          }
        ]
      }
    ]
  },
  "meta": { "locale": "enUS" }
}
```

For a character with no learned talents (506 Amaneia) and for a character with one group (346, one
build, `activeSpec` absent, 71 points) the response begins like this:

```json
{
  "data": {
    "characterId": 506,
    "characterName": "Amaneia",
    "class": 6,
    "className": "DeathKnight",
    "hasSecondBuild": false,
    "specs": []
  },
  "meta": { "locale": "enUS" }
}
```

## Catalogs: `GET /api/v1/catalog/{races,classes,genders,equipment-slots,inventory-types}`

The `internal/catalog` dictionaries for the select controls of the filter panel and for the labels
of responses: `value = code`, `label = name`. The data is static, the database is not queried —
these catalogs have no 500.

| route | entries | contents |
| --- | --- | --- |
| `GET /api/v1/catalog/races` | `{code, name, faction}` | 10 playable races, ids 1..11 without 9 |
| `GET /api/v1/catalog/classes` | `{code, name}` | 10 classes, ids 1..11 without 10 (not used in WotLK) |
| `GET /api/v1/catalog/genders` | `{code, name}` | 0 `Male`, 1 `Female` |
| `GET /api/v1/catalog/equipment-slots` | `{code, name}` | 20 slots of the worn area, codes 0..19 (`EQUIPMENT_SLOT_*`); the bag slots 20..22, bag cells and the bank are not equipment positions |
| `GET /api/v1/catalog/inventory-types` | `{code, name}` | 29 inventory types, codes 0..28 (`INVTYPE_*`), including ones defined by the engine but not found on the server (24 Ammo, 27 Quiver) |

- The order is ascending `code`; the list is always complete, there is no pagination.
- `meta` of the catalogs is `{total, locale}`: the number of entries and an echo of the locale.
- The only parameter is `locale` (an allowlist, otherwise 400). Entry names are dictionary keys in
  English: there are no localized tables of races/classes/genders in the database, and the locale
  does not affect the response.
- NPC races (9, 12..21) and the unused class 10 are not in the catalogs, but they remain valid
  values for the filters of the character list (an empty list).
- The slot and inventory-type dictionaries are the same ones that label `slotName` and `invTypeName`
  in the equipment response; the front needs the catalogs to build labels and filters from codes.
  The other equipment dictionaries (quality, subclass, stat, damage schools, socket colors) are not
  exposed outward as separate routes — their labels are already in the `/equipment` response.

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/races'
curl 'http://127.0.0.1:8080/api/v1/catalog/classes?locale=ruRU'
curl 'http://127.0.0.1:8080/api/v1/catalog/equipment-slots'
```

The response `/api/v1/catalog/races` (abbreviated):

```json
{
  "data": [
    { "code": 1, "name": "Human", "faction": "Alliance" },
    { "code": 4, "name": "NightElf", "faction": "Alliance" },
    { "code": 11, "name": "Draenei", "faction": "Alliance" }
  ],
  "meta": { "total": 10, "locale": "enUS" }
}
```

## The guild catalog: `GET /api/v1/catalog/guilds`

The complete list of guilds as `{id, name}` pairs — the autocomplete source for the filters of the
character list `?guildName=`/`?guildId=`. Unlike the race/class/gender dictionaries, this catalog
reads the `acore_characters.guild` table on every request, so it can also return 500 (the details
are only in the log).

- Entries are exactly `{id, name}`: `id` = `guild.guildid` (the value of `?guildId=`),
  `name` = `guild.name` (the value of `?guildName=`). The membership count, the faction, the crest
  and the founding date are deliberately absent here — they are fields of the future card
  `GET /api/v1/guilds/{id}`, as are `motd`/`info`.
- No filters and no pagination: on a private server this is tens to hundreds of rows, the front
  takes the whole list and searches on its own. `meta` is `{total, locale}`.
- The order is `guild.name` (`utf8mb4_unicode_ci`: case and accents do not matter), the secondary
  key is `guildid` (there is no UNIQUE index on the name).
- The only parameter is `locale` (an allowlist, otherwise 400). Guild names are not localizable
  anywhere, the locale is only validated and returned in `meta.locale`.

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/guilds'
```

The response (abbreviated):

```json
{
  "data": [
    { "id": 8, "name": "Apocalyptic Lament" },
    { "id": 6, "name": "Border Knights" },
    { "id": 21, "name": "Restless Fools" }
  ],
  "meta": { "total": 21, "locale": "enUS" }
}
```

## The talent tree catalog: `GET /api/v1/catalog/talent-trees`

Complete class talent trees from the `aowow` reference (`dbc_talent` — 892 nodes,
`dbc_talenttab` — 33 trees, the rank texts and icons — `dbc_spell`/`dbc_spellicon`, the
substitution data — the effect columns of `dbc_spell` plus `dbc_spellduration` and
`dbc_spellradius`): the material from which the front draws the talent calculator. Like the guild
catalog, it reads the database on every request — it can also give 500 (the details only in the
log). A public route: `/catalog/*` is in the allowlist, no token is needed
(`discovery/endpoint/api/v1/talents/02-tree-catalog.sql`).

- Without a filter — all 30 class trees (the three hunter pet trees with `classMask = 0` are
  excluded: there are no `character_talent` rows for them on the server); `?class=` — the three
  trees of a class. The filter range is the same as for the character list: outside 1..11 — 400, an
  id from the range with no trees (class 10 is not used in WotLK) — an empty list. Unknown parameters
  are ignored.
- The order of trees is `class`, then `tab` (not by `treeId`: for the paladin tab 0 is Holy (382)
  and tab 2 is Retribution (381)); nodes by grid position `(row, col)`. There is no pagination, the
  list is always complete (without a filter ~830 nodes and ~2,600 `spellData` entries, ~1.7 MB; one
  class — ~160 KB); `meta` is `{total, locale}`, as in the other catalogs.
- A node's `id` is `aowow_talents.id`, the same key as the `talentId` of the
  `/characters/{id}/talents` response — the responses are joined by it; there too the tree's `tab`
  matches the `tab` of this catalog.
- `requires` — the prerequisite node and the number of its ranks needed. `reqRank = 0` in the data
  happens on links to a single-rank talent, in the response that is `rank: 1`. For two nodes
  (1756→1409, 1993→1994) the link's target is not in the catalog — the front has to allow for this.
  There is no more than one prerequisite: the 3.3.5 DBC carried up to three pairs per talent, aowow
  kept the first one. The "N points into a tree" gate is a client rule, the database has no such data
  (Known data gaps).
- `ranks` — exactly `maxRank` entries numbered consecutively from 1 (in WotLK these are 1/2/3/5,
  there are no fours); `description` is the tooltip text as it is: the substitution codes (`$s1%`,
  `${0.36*$mw}`) are not expanded, the deterministic codes can be expanded from `spellData` (see
  below), multi-line texts arrive with line breaks. The name and the icon are the same for all ranks
  of one node — they live at the node level.
- `spellData` is a dictionary "spell id as a string → mechanics" for the descriptions of this tree.
  The keys are closed over the tokens: all of the tree's rank spells plus all ids that its
  descriptions name with a `$NNNN` token (`$67s1`, `$7001d`, `${$7001m1…}`); the closure is
  single-step — the descriptions of other spells are not returned, ids without a row in `dbc_spell`
  drop out of the response, and the front must tolerate an unexpanded token. The values are raw
  Spell.dbc columns with no offsets applied (`05-spelldata.sql`):
  `$sN`/`$oN` — the slot `effects[N-1]` regardless of its `effectId`, the number shown is
  `basePoints + 1` (it is stored one less; with `dieSides > 1` — a range up to
  `basePoints + dieSides`). An "empty" slot (`effectId 0`) has its own `basePoints`, and the client
  reads it: for 16 rank spells `$s2` lives in the empty slot 2, for 19 — `$s3`
  in slot 3 (Blessing of Sanctuary 20911, Heart of the Wild 17003).
  `$h`/`$bN` — also `procChance + 1` (101 is 100%); `$d`/`$D` — `durationMs` with no
  offset (milliseconds; `2147483647` is "until cancelled", negative ones are debuffs);
  `$aN` — `effects[N-1].radiusYards` (yards, the server resolves the radius id; an effect without a
  radius has no such field, `radiusMaxYards` only when the radius is a range);
  `$tN` — `periodeMs`, `$mN`/`$MN` — `miscValue`/`miscValueB`, `$xN` — `chainTarget`,
  `$n` — `procCharges`; `$NNNNsN`/`$NNNNd`/`$NNNNmN` — the same code from
  `spellData[NNNN]`. The `effects` array is always three slots in the order effect1..3:
  an empty slot keeps its place with `effectId 0`, but its `basePoints` also matters for
  `$sN`, and the order of `$s1`/`$s2` in the text does not have to
  match the order of the slots. The numbers of rank k are read from
  `spellData[ranks[k-1].spellId]` — each rank has its own spell with its own columns, the rank-spell
  ids do not come in a row (ranks 4 and 5 of Spiritual Focus are 20209 and 20208),
  only `ranks[]` gives the order. Not expandable: the formulas `${…}` — they are computed as
  arithmetic over these same codes and over the caster's stat variables (`$AP` — attack power,
  `$RAP` — ranged attack power, `$SPH` — spell damage and healing, `$mw`/`$MW` —
  main-hand weapon damage); these are live-session values, they are in neither the database nor the
  endpoints, the front substitutes its own stats or 0 ("a base with no equipment"), or it leaves the
  formula as is. Also left unexpanded are `$<name>`, `$?spellId[..]`
  and `$G…;` (Known data gaps).
- `icon` is the icon file name (as in the equipment); `image` is the stem of the tree's art files,
  `<className>_<tab + 1>`: the database has no such names, the server builds them from the class
  dictionary, and the front builds the paths
  `/images/wow/talents/{backgrounds,icons}/<image>.jpg` and
  `/images/wow/talents/trees/<image>.gif` from the stem (`03-tree-art.sql`).
- Texts are taken from the `aowow` loc columns by `?locale=` (`name_loc*`/`description_loc*`,
  a fallback to `loc0`; koKR/esMX/zhTW read `loc0`), but the localized cells on this server are
  empty — the response is the same for any locale (Known data gaps,
  `discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`).

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/talent-trees'
curl 'http://127.0.0.1:8080/api/v1/catalog/talent-trees?class=2'
```

The response `/api/v1/catalog/talent-trees?class=2` (abbreviated: three trees — Holy 382, Protection
383, Retribution 381, 26 nodes each; the first and third nodes of Holy are shown — the root node has
no `requires`, Divine Favor's prerequisite is "Illumination at 4 ranks",
the `$s1%` codes in the descriptions are not expanded; `spellData` — one of Holy's 88 entries, the
Divine Favor spell: the stored 99 is "100%" for `$s1` (the +1 rule),
`procChance` 100 with a ceiling of 101, `durationMs` -1 is an aura of the activatable type):

```json
{
  "data": [
    {
      "treeId": 382,
      "class": 2,
      "className": "Paladin",
      "tab": 0,
      "name": "Holy",
      "icon": "spell_holy_holybolt",
      "image": "paladin_1",
      "talents": [
        {
          "id": 1432,
          "name": "Spiritual Focus",
          "icon": "spell_arcane_blink",
          "row": 0,
          "col": 1,
          "maxRank": 5,
          "ranks": [
            {
              "rank": 1,
              "spellId": 20205,
              "description": "Reduces the pushback suffered from damaging attacks while casting Flash of Light and Holy Light by $s1%."
            }
          ]
        },
        {
          "id": 1433,
          "name": "Divine Favor",
          "icon": "spell_holy_heal",
          "row": 4,
          "col": 1,
          "maxRank": 1,
          "requires": [ { "talentId": 1461, "rank": 4 } ],
          "ranks": [
            {
              "rank": 1,
              "spellId": 20216,
              "description": "When activated, gives your next Flash of Light, Holy Light, or Holy Shock spell a $s1% critical effect chance."
            }
          ]
        }
      ],
      "spellData": {
        "20216": {
          "durationMs": -1,
          "procChance": 100,
          "procCharges": 1,
          "effects": [
            { "effectId": 6, "auraId": 107, "basePoints": 99, "dieSides": 1, "periodeMs": 0, "miscValue": 7, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 },
            { "effectId": 0, "auraId": 0, "basePoints": 0, "dieSides": 0, "periodeMs": 0, "miscValue": 0, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 },
            { "effectId": 0, "auraId": 0, "basePoints": 0, "dieSides": 0, "periodeMs": 0, "miscValue": 0, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 }
          ]
        }
      }
    }
  ],
  "meta": { "total": 3, "locale": "enUS" }
}
```

A node with a broken prerequisite link (the target 1409 is not in the catalog) and a multi-line
description look like this:

```json
{
  "id": 1756,
  "name": "Sanctified Retribution",
  "icon": "spell_holy_mindvision",
  "row": 4,
  "col": 2,
  "maxRank": 1,
  "requires": [ { "talentId": 1409, "rank": 1 } ],
  "ranks": [
    {
      "rank": 1,
      "spellId": 31869,
      "description": "Increases the damage caused by Retribution Aura by $s2% and all damage caused by friendly targets affected by any of your Auras is increased by $s1%."
    }
  ]
}
```

```json
{
  "rank": 1,
  "spellId": 20375,
  "description": "All melee attacks deal ${0.36*$mw} to ${0.36*$MW} additional Holy damage.  When used with attacks or abilities that strike a single target, this additional Holy damage will strike up to 2 additional targets.  Lasts $d.\n\nUnleashing this Seal's energy will judge an enemy, instantly causing ${0.19*$mw+0.08*$AP+0.13*$SPH} to ${0.19*$MW+0.08*$AP+0.13*$SPH} Holy damage."
}
```
