# Where the data of `GET /api/v1/characters` comes from

Started at stage 4: this is where the character list endpoint reads its data out of the `acore_*`
schemas, together with the SQL queries that can be run against the database. Since stage 9 the
character card lives here as well (`GET /api/v1/characters/{id}` and `by-name/{name}`). `01`, `02`,
`05`, `06`, `12` run both on the research database and on the test database (the schema names are the
same there); `07` and `08` were measured on the research database but work on the test database too —
the `aowow` reference is in `db/schema` and the seeds supply the rows they need; `04` and
`09-verify-fixtures.sql` run on the test database only, they check the seeds.

The SQL format was chosen deliberately: `PREPARE` + `EXECUTE ... USING`. The query text then matches
one for one what sqlc takes out of `db/queries/*.sql` (parameters `?`), and `EXECUTE` supplies the
parameter values, so the query runs exactly as the future Go code will run it. This also settles the
question of concatenation: interpolating values into query text is not used in the project.

## Files

| file | what it checks |
|---|---|
| `01-list.sql` | which tables the list row is built from, pagination, the counter, faction, guild with rank, the query plan |
| `02-filters.sql` | the allowlist of filters `guildId`, `guildName`, `race`, `class`, `gender`, `isBot` and empty selections (since stage 8 `guildName` matches a substring rather than the whole value, see `06-guild-filter.sql`) |
| `03-spec.sql` | whether specialization could be added and what it costs (decision: not added to the endpoint) |
| `04-verify-fixtures.sql` | the `testdata/seed/` seeds cover the fields, the enum values and every filter |
| `05-name-filter.sql` | the `?name=` filter: why not a plain `LIKE`, `LOWER` vs `COLLATE`, escaping the wildcards, no index for `%…%`, and the filter counts on the seeds |
| `06-guild-filter.sql` | the `?guildName=` filter: how the collation of `guild.name` (`utf8mb4_unicode_ci`, `varchar(24)`) differs from `characters.name`, accent folding, choosing the collation in a "column vs parameter" comparison, the query plan through `guild` and the counts on the seeds |
| `07-card.sql` | the character card: lookup by guid and by name, the base/achievements/skills/talents/arena blocks, `UNIX_TIMESTAMP` for `creation_date`, block coverage across the roster, measurements and `EXPLAIN`, expectations for the test database |
| `08-dictionaries.sql` | the dictionaries of the card: the bracket table `type`↔`slot`, talent trees from `dbc_talenttab`, `aowow_skillline` against `dbc_skillline`, bot types, rank names — what the dictionaries in `internal/catalog` were assembled from |
| `09-verify-card-fixtures.sql` | the card seeds: sizes of the new tables, integrity of the closure (captains, memberships, aowow rows), the bracket table on the seeds, block coverage and the card values the integration tests read |
| `12-faction-filter.sql` | the `?faction=` filter: where the two race sets come from, why the predicate does not repeat the shape of `isBot` (an NPC race slips into Horde), the shape of the `CASE`, the number of combinations with `isBot`, `race` and the search filters, the query plan |

## The response and its sources

| response field | where it comes from |
|---|---|
| `id` | `acore_characters.characters.guid` |
| `name` | `characters.name` (collation `utf8mb4_bin`) |
| `level` | `characters.level` |
| `gender` | `characters.gender` + the `internal/catalog` dictionary (0 male, 1 female) |
| `race` | `characters.race` + the `internal/catalog` dictionary (`raceName`) |
| `class` | `characters.class` + the `internal/catalog` dictionary (`className`) |
| `faction` | derived from `race`, there is no such column |
| `guild.id` / `guild.name` | `guild_member` → `guild.guildid` / `guild.name` |
| `guild.rank` | `guild_rank.rname` through `guild_member.rank` (not needed in the list, checked for the guild endpoint) |
| `isBot` | `acore_auth.account.username LIKE 'rndbot%'`, a rule from the plan |

The skeleton is the same everywhere: `characters ⋈ account` is required (`isBot`), `guild_member` and
`guild` are `LEFT JOIN`, otherwise the 2162 characters out of 2507 without a guild would drop out of
the selection. `db/schema` freezes 693 tables, five of them are what this endpoint needs: `characters`,
`account`, `guild`, `guild_member`, `guild_rank`.

### Faction

`characters` has no faction column; it is derived from the race. The race reference
(`aowow.aowow_races`) holds 21 rows with ids 1..21, eleven of them are playable in WotLK (1..11), and
real characters carry only ten: 1, 2, 3, 4, 5, 6, 7, 8, 10, 11. The Alliance faction is races 1, 3, 4,
7, 11; the Horde is 2, 5, 6, 8, 10. This matches the game flag `side` and the data: 1239 Alliance
characters, 1268 Horde, no other race at all (`01-list.sql`, section 3). Races 9 (Goblin), 12 (Fel
Orc), 13..21 are NPCs: `side = 0`, `classMask = 0`, no character has them, which is why they are not in
the race dictionary and why filtering by one must answer an empty list.

Since the `?faction=` filter this section is also the rule of that filter. The predicate does not
repeat the shape of `isBot`: comparing a boolean expression against a parameter,
`(c.race IN (Alliance)) = ?`, would count any race outside the Alliance list as Horde — and NPC race 9
would match `faction=Horde` even though the dictionary gives it no faction at all
(`12-faction-filter.sql`, section 2). So the 17 queries carry a `CASE`: the flag parameter (`'1'`
Alliance, `'0'` Horde, `NULL` for no filter) picks the race set, the `CASE` has no `ELSE`, and a race
outside both sets matches neither value. The seed counts the integration tests rest on: `Alliance` →
22, `Horde` → 36 (58 together — no NPC race in the seeds), `Alliance + isBot=false` → 0 (all seven
players are Horde), `Horde + race=4` → 0, `guildName=e` splits into 17 + 23, `name=a` into 14 + 23.

### `isBot`

The rule from the plan (`account.username LIKE 'rndbot%'`) works on the real database: the bot
accounts are stored as `RNDBOT0..RNDBOT249`, and case does not matter thanks to the
`utf8mb4_unicode_ci` collation. The match is 2500 accounts and 2500 characters out of 2507; the
remaining 7 characters belong to real players (`ALTWAZAR`, `IDIEALOT`, `AHBOT`, `ADMIN`). There is no
`characters.account_id` column — the link goes through `characters.account` only.

### Guild

`characters` has no `guild` column. The only path: `guild_member.guid` (UNIQUE, so a character is in at
most one guild) → `guild_member.guildid = guild.guildid`. The guild leader is `guild.leaderguid`, the
ranks are `guild_rank` (`rid`, `rname`), and `guild_member.rank` refers to `rid`. This matters for the
filter: `guild.name` is `utf8mb4_unicode_ci` (`varchar(24)`) while `characters.name` is `utf8mb4_bin`
(`varchar(12)`), so searching a guild by name ignores case and accents, while searching a character by
name is sensitive to both (`06-guild-filter.sql`, sections 1-2).

## The character card (stage 9)

Two routes give one answer: `GET /api/v1/characters/{id}` and
`GET /api/v1/characters/by-name/{name}` (the name is validated in Go as `^[A-Za-z]{1,12}$` → 400, the
lookup is `LOWER(c.name) = LOWER(?)`, no match — 404 problem+json). The skeleton of the card is seven
prepared queries instead of one bloated one (timings and plans — `07-card.sql`, sections 9-10): the
base with the guild and the bot flag, achievements (count and points), skills, talent trees, teams,
bracket ratings. A block the character does not have is missing from the answer as a whole, not
`null`.

| block | where it comes from |
|---|---|
| appearance (`skin`, `face`, hairstyles) | `characters` columns, numbers only |
| `creationDate` | `UNIX_TIMESTAMP(c.creation_date)` → RFC3339 in Go: the production mysql session is in `+07` and the application DSN pins no offset, so reading TIMESTAMP directly is not possible |
| `online`, `lastSeenAt` | `characters.online`, `logout_time` (`0` → the block holds `null`, the roster has no zeros) |
| `timePlayedSeconds`, `levelTimeSeconds` | `characters.totaltime`, `leveltime` |
| `moneyCopper` | `characters.money` |
| `pvp.*` | `totalHonorPoints`, `todayHonorPoints`, `totalKills`, `todayKills` (the dead `arenaPoints`, `yesterday*` are not served) |
| `achievements.{count,points}` | `COUNT(*)` and `SUM(points)` through `LEFT JOIN aowow.aowow_achievement` |
| `guild` | the same skeleton as the list, plus `rankName` from `guild_rank.rname` and `isLeader` from `guild.leaderguid` |
| `arena.teams[]` | `arena_team_member` → `arena_team`, `isCaptain` from `captainGuid` |
| `arena.brackets[]` | `character_arena_stats.slot` 0/1/2 → the key `2v2`/`3v3`/`5v5` through a mapping table (not `slot + 2`, `08-dictionaries.sql`, section 1) |
| `skills[]` | every `character_skills`, names and categories come from the `internal/catalog` dictionary built on `aowow_skillline` |
| `talents.trees[]` | `character_talent` → `aowow_talents` by `spell`, the tree is (`class`, `tab`), branch names come from the dictionary built on `acore_world.dbc_talenttab` |
| `isBot`, `botType` | the `rndbot%` rule + `acore_playerbots.playerbots_account_type.account_type` (1 RNDbot, 2 AddClass) |

`?locale=` does not change the card: the dictionaries of the card (skills, branches, bracket keys) are
Go dictionaries built on `aowow`/`acore_world` with no translations (`name_loc8` is empty both in the
test database and on the production one), and guild and character names come from the game columns.
Pets, quests, known spells and detailed talents are separate future endpoints and are not part of the
card.

## Indexes and plan

Present: `characters PRIMARY(guid)`, `characters.idx_account(account)`, `idx_online`, `idx_name`;
`account PRIMARY(id)` and the UNIQUE `idx_username(username)`; `guild PRIMARY(guildid)`;
`guild_member` — the UNIQUE `guid_key(guid)` plus `guildid_key(guildid)` and
`guildid_rank_key(guildid,rank)`; `guild_rank PRIMARY(guildid,rid)` and `Idx_rid(rid)`. `guild.name`
has no index.

There are no indexes on `race`, `class`, `gender`, `level` or `guild.name`. That is why the race, class
and gender filters are a scan of `characters` over PRIMARY (2507 rows), which at a WotLK volume costs
2-3 ms; with tens of thousands of characters an index would be needed. The `guildId` filter goes
through `guildid_key` and therefore does not scan the roster at all; the guild name filter (the
`?guildName=` of stage 8 and its exact form in `02-filters.sql`) first reads `guild` linearly — there
is no index on `guild.name` and a leading `%` would make one useless anyway — and then descends through
`guildid_key` and PRIMARY, so a roster scan never appears in the plan (`06-guild-filter.sql`, section
7; the table has 21 rows, which stays a non-problem at thousands of guilds). The `LIMIT/OFFSET`
pagination is sorted by `c.guid`, which is the PRIMARY, so there is no sorting step; only a deep OFFSET
costs anything.

Measured on the research database with prepared queries: 20 executions of one form in one connection,
the server on the same machine, every measurement taken twice. `SELECT 1` measured the same way is 2 ms
per execution — that is the price of the connection and the round-trip, and everything else has to be
compared against that baseline:

| query | ms per execution |
|---|---|
| `SELECT 1` (baseline: round-trip) | 2 |
| page 20 (`OFFSET 100`) | 2 |
| page 50 (`OFFSET 100`) | 3 |
| page 50, the last one (`OFFSET 2450`) | 7-8 |
| a guild page of 21 | 2-3 |
| a page with `race=11` and bots only | 3 |
| a page of characters without a guild | 2 |
| `COUNT(*)` of the whole list | 4 |
| `COUNT(*)` with the `race` + `isBot` filters | 3-4 |
| `COUNT(*)` of the members of one guild | 2 |

Conclusion: the list and its counter each fit into one query; a materialized CTE or extra indexes are
not needed. The `EXPLAIN` of both forms is at the end of `01-list.sql`, the plans of the filters are in
the sections of `02-filters.sql` and `06-guild-filter.sql`.

## Filters (allowlist)

`?guildId=` (by `guild.guildid`), `?guildName=` (since stage 8 a substring match against `guild.name`,
before that an exact one, as in `02-filters.sql`), `?name=` (a substring match against
`characters.name`, stage 7), `?race=`, `?class=`, `?gender=` (the value is validated in Go and goes to
SQL as a `?` parameter), `?isBot=all|true|false` (`all` — no predicate at all),
`?faction=all|Alliance|Horde` (the same three states, but the predicate is a race set, see below). Filter
values are never interpolated into the query text. An empty result is ordinary: race 9 and `guildId=999`
must answer an empty list with `total = 0`, not an error.

### The name search `?name=`

This is the UI search field, so the match is a substring (`%term%`) and not an exact one: a user will
not remember a whole name. Everything specific about this filter grows out of the `utf8mb4_bin`
collation of `characters.name` (`05-name-filter.sql`, section 1): a plain `LIKE '%adnin%'` finds
nothing, while `LIKE '%Adnin%'` finds one row.

* **Case.** The queries use `LOWER(c.name) LIKE LOWER(?)`: `LOWER` keeps the collation of its argument,
  so the comparison can still resolve to `_bin` and remains case-insensitive anyway — both operands are
  lowered. The alternative `LIKE ? COLLATE utf8mb4_0900_ai_ci` works too (an explicit `COLLATE` has
  coercibility 0 and beats the implicit collation of the column; contrary to the assumption of stage 7
  no "illegal mix of collations" error appears), but it names a collation the server then has to know.
  Diacritics fold only inside the utf8mb4 case map: `É` → `é` works, `é` → `e` does not, so the search
  follows the spelling of the name as it is stored.
* **Wildcards.** Go wraps the term in `%…%` and escapes `%`, `_` and backslash with MySQL's default
  escape character. Without escaping `?name=%` would find the whole roster (58 rows on the seeds), with
  it — nothing. The default escape character works as long as `sql_mode` has no `NO_BACKSLASH_ESCAPES`
  (the test database does not have it, MySQL 8.4.13); the form with an explicit `ESCAPE '!'` is written
  in `05` as a fallback but did not go into the code — it would have to be repeated in all 17 queries,
  and the integration test with `name=%` catches a change of `sql_mode` on its own.
* **Shape of the predicate.**
  `(sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))` was added to all
  17 queries (1 counter + 8 sort fields × 2 directions) — like every other filter, the parameter is
  guarded by an `IS NULL` check, no text concatenation. `name_like` is already a finished LIKE pattern,
  not the term: wrapping and escaping sit next to the operator that reads them
  (`repository.likePattern`).
* **Index.** `idx_name` (name plus the PRIMARY `guid` appended to it) works only for a prefix `LIKE
  'adin%'`; a leading `%` makes the index useless and this is a scan of the research database's 2507
  rows. Speeding it up (a fulltext index or a prefix search) is a separate stage, `db/schema` is not
  edited.
* **Empty selections.** A term longer than 12 characters (`varchar(12)`) cannot match — that is an empty
  list, not a 400, the same logic as `race=9`. The seed counts the integration tests rest on: `a` → 37
  (33 bots and 4 players), `A` → the same 37, `ke` → 2, `adnin`/`ADNIN`/`AdNiN` → 1 (guid 47), `%` and
  `_` and backslash and `%a%` → 0.

### The guild search `?guildName=`

This is the same UI search field as `?name=`, only against `guild.name`, and since stage 8 it looks for
a substring even though the parameter is still called `guildName`: a user does not remember a whole
guild name either, and there is nothing to type a `guildId` into. The measurements are in
`06-guild-filter.sql`.

* **Collation.** `guild.name` is `varchar(24)` in `utf8mb4_unicode_ci`, so a plain `LIKE` against it is
  case-insensitive on its own: `'%dyn%'`, `'%DYN%'` and `'%DyN%'` all give two guilds. `LOWER(...)`
  around both operands was kept anyway: the predicate becomes textually identical to the one of
  `?name=`, one function does the escaping (`repository.likePattern`), and the result stops depending on
  which collation the comparison resolves to — the column has coercibility 2, the parameter from the
  driver (the connection collation `utf8mb4_0900_ai_ci`) has 4, so the column wins and no "illegal mix
  of collations" error appears.
* **Accents.** `utf8mb4_unicode_ci` compares by primary weight, so `cafe` finds `Café Omega` and the
  other way round — this was checked on the real path "column value against a prepared statement
  parameter" (section 2). The character name search has no such behaviour: that one is `utf8mb4_bin`.
* **Wildcards and empty selections.** The same `likePattern` applies: `?guildName=%`, `_` and backslash
  are searched as characters and give zero rows, and a term longer than `varchar(24)` cannot match — an
  empty list, not a 400, the same logic as `race=9` and the 13-character name term.
* **Guildless characters.** Their `g.name` is NULL, `NULL LIKE ...` is NULL, so `?guildName=` never
  answers characters without a guild: on the seeds that is 48 rows out of 58, and even the `%` pattern,
  which matches any guild name, does not change that number (section 7).
* **Plan.** `EXPLAIN` reads `guild` (ALL, 21 rows) → `guild_member` through `guildid_key` → PRIMARY
  `characters` → PRIMARY `account`: the optimizer reorders the `LEFT JOIN` itself so that the search
  starts from the small guild table, and a roster scan does not appear in the plan at all (section 7) —
  `guild.name` has no index and needs none.
* **Precision.** A substring also finds more than asked: `of` is eight guilds at once. When exactly one
  is wanted, `?guildId=` is what remains; the contract has no separate exact name filter, and typing the
  whole name (`?guildName=Restless Fools`) gives the same rows as the exact match of stage 4.
* **The seed counts the integration tests rest on.** `dyn` → 4 (guilds 5 and 7, two characters each),
  `DYN` → the same 4, `knight` → 4 (guilds 6 and 11), `restless fools` / `RESTLESS FOOLS` / `restless` →
  7 (guild 21), `e` → 40, `of` → 17, `zzz` → 0, a 25-character term → 0, `%`/`_`/backslash → 0.
  Combinations: `restless` + `isBot=true` → 2 and `isBot=false` → 5, `dyn` + `isBot=false` → 0 (guilds 5
  and 7 hold bots only), `e` + `race=4` → 6, `restless` + `name=ke` → 2 (Kealori 1588 and Keles 2507),
  `restless` + `guildId=21` → 7, `restless` + `guildId=5` → 0.

## Specialization: why the list has none

Two ways of deriving it were checked (`03-spec.sql`), both as research only:

1. **The dominant talent branch** (`character_talent ⋈ aowow.aowow_talents`, 1807 characters and 29 055
   talent rows). It needs the table `aowow.aowow_talents`, which is in none of the five schemas of the
   API: the reference would have to come from `internal/catalog`, not from the game database. Not
   everyone has talents: 700 characters (levels 1..55, of which 453 at level 1) have no talent rows at
   all. `specMask` equals 1 for every row, all 2507 characters have `talentGroupsCount = 1` and
   `activeTalentGroup = 0`, so the two specializations cannot be told apart through these fields.
2. **The DK marker auras** (`character_aura.spell` = 48263/48265/48266). One class only, and only those
   DKs whose aura is active right now: of 250 DKs the marker was found on 187, and it disagrees with the
   talent tree in 80 cases (107 matches). As a source of specialization it does not work.

The cost for the endpoint was measured with prepared queries (20 executions of a form in one connection,
`SELECT 1` = 2 ms): page 50 without specialization — 3 ms, the same page with a correlated subquery —
4 ms, with `LEFT JOIN LATERAL` — 4 ms, a separate query for the page's talents — 4 ms plus parsing in
Go. Computing specialization for all 2507 characters at once is 82 ms (81-87 across three runs). So at
the volume of this database the surcharge is nearly invisible, but neither of the two sources is an
exact value from the database. Decision: `GET /api/v1/characters` has no specialization field, the list
stays at `id, name, guild, gender, race, faction, isBot, level, class`. `03-spec.sql` is kept as the
evidence of the computation; if specialization is ever needed its place is in a separate character
endpoint, and the work starts with parsing the talent reference into `internal/catalog`.

## Seeds of the test database

`testdata/seed/` is the minimal set of rows dumped from the research database by `scripts/make-seed.sh`
following the committed `manifest.tsv`: 58 characters (51 bots, 7 real players), 40 accounts, 21 guilds,
105 ranks, 48 memberships, 978 talent rows, 1351 achievements, 1926 skills, 15 arena teams with 23
memberships, the bot types and the `aowow` reference rows. It covers every field of the list and of the
card, both factions, 10 races, 10 classes, both genders, levels 1 and 80, a guild of bots, a mixed
guild, characters without a guild and every shape of the card's blocks. The coverage and
no-secrets check is `04-verify-fixtures.sql` (the list) and `09-verify-card-fixtures.sql` (the card).
