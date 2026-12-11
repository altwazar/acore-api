# Where the data of the character talents and the talent tree catalog comes from

Stage 10: `GET /api/v1/characters/{id}/talents` (and by-name) — what the character took in each of the
two builds — and `GET /api/v1/catalog/talent-trees` — the full tree of a class for drawing. The files of
this directory are measured on the research database and work on the test database (the schema names are
the same); `04-verify-fixtures.sql` runs on the test database only, it checks the seeds. The SQL format
is the one the other discovery directories use: `PREPARE` + `EXECUTE ... USING`, the query text matches
what sqlc takes from `db/queries/talents/talents.sql` and `db/queries/talenttrees/talenttrees.sql`.

## Files

| file | what it checks |
|---|---|
| `01-character-talents.sql` | what `character_talent` stores (one row = a talent taken up to its highest rank, the cost = `aowow_talents.rank`), resolving every row of the roster against the reference, the absence of pet talents and of foreign classes, `max_rank` as `COUNT(*)` over id, the shape of the query with `PREPARE`/`EXECUTE` on 2507/346/506, `EXPLAIN` and indexes |
| `02-tree-catalog.sql` | `dbc_talent`/`dbc_talenttab` as the same tree as `aowow_talents` (ids, ranks, positions match); `classMask`/`tabNumber` and the three pet trees; prerequisites (137 inside their own branch, 2 dangling, `reqRank = 0` = a single-rank talent); coverage of names/descriptions/icons in `dbc_spell`/`dbc_spellicon`; the shape of the catalog query and its cost |
| `03-tree-art.sql` | the tree art file names in the acore-web static assets (`<class>_<tab+1>`), how `textureFile` differs from them, resolving all 674 icon names against `static/images/wow/icons/large` |
| `04-verify-fixtures.sql` | the talent seeds: sizes of the new tables, the closure `dbc_talent → dbc_spell → dbc_spellicon` and `character_talent → aowow_talents`, the two references agreeing, splitting 2507 by the bits of `specMask`, the empty cases 506/2501, the trees of class 2, the closure of the `$NNNN` tokens and the coverage of the `spellData` seeds (28/29) |
| `05-spelldata.sql` | the alphabet of substitution codes across 2243 rank descriptions; `$sN` = the effect slot and the "-1" offset in `basePoints`/`procChance`, `$sN` is read from the slot even when `effectId = 0` (16/19 rank spells); `$d` → `dbc_spellduration.baseTime` with no offset; `$aN` → `dbc_spellradius` (yards); the single-step closure of the `$NNNN` tokens (433 ids, 385 outside the rank spells) and the seed sizes after it |

## What the database holds

`character_talent` is `(guid, spell, specMask)` with PRIMARY `(guid, spell)`: a row = a talent taken, the
spell of the highest rank taken, and the cost of the row is `aowow_talents.rank` of that spell (`01` §1;
the card counts the same way, `characters/10-talent-points.sql`). The tree, the positions, the ranks and
the prerequisites live in aowow: `aowow_talents` (2358 rows of "id × rank") and `dbc_talent` (892 nodes
with `tabId`, `row/column`, `rank1..rank5`, `reqTalent/reqRank`) — the same Talent.dbc, and the
ids/ranks/positions match completely (`02` §1). The tree names and icons are in `dbc_talenttab` (33
rows, 3 of them pet trees with `classMask = 0`); the node texts and icons are in `dbc_spell` +
`dbc_spellicon` (the DBC mirrors of `acore_world` are empty, `spell_ranks` has nothing to do with talents
— `characters/10-talent-points.sql` §2).

Prerequisites: 139 of the 892 nodes have a `reqTalent`, 137 inside their own branch, 2 dangling
(1756→1409, 1993→1994); `reqRank = 0` happens only on references to a single-rank talent, which is why
the answer normalizes it to 1. The 3.3.5 DBC carried three prerequisite pairs, aowow stores the first
one. The "N points into the branch" gate is absent from the data altogether — it is a client rule (`02`
§3).

## The response of the character endpoint

Two queries, like equipment: first the owner (`class`, `talentGroupsCount`, `activeTalentGroup` — the
same columns as the card), then the talent rows (`01` §4). There is no pagination: at most 30 rows per
build. `specMask` is split into bits in Go, TAB_1 = 1 / TAB_2 = 2, and a row with bit 3 lands in both
builds.

| field | where it comes from |
|---|---|
| `characterId`, `characterName`, `class`, `className` | the character lookup + the class dictionary |
| `hasSecondBuild`, `activeSpec` | `characters.talentGroupsCount > 1`, `activeTalentGroup + 1` (`characters/11-active-spec.sql`) |
| `specs[].spec` | the build number = the bit of `specMask` (1 or 2), as in the `talents` block of the card |
| `specs[].points`, `trees[].points` | the sum of `aowow_talents.rank` of the build's/branch's rows; they must match the `talents` block of the card |
| `trees[].tab` | `aowow_talents.tab` (0/1/2) |
| `talents[].talentId`, `rank` | `aowow_talents.id`, the `rank` of the spell taken |
| `talents[].spellId` | `character_talent.spell` — the spell of the rank taken |
| `talents[].maxRank` | `COUNT(*)` of the id's rows in `aowow_talents` (the reference is seeded whole) |

## The tree catalog

`GET /api/v1/catalog/talent-trees?class=` is public (the `/api/v1/catalog/` prefix is in the
`publicRoutes()` allowlist), with no pagination: 3 trees per class, at most 30 nodes per tree. One query
(`02` §5), and the grouping into trees happens in Go. Pet trees are excluded (`classMask = 0`).

| field | where it comes from |
|---|---|
| `treeId`, `tab` | `dbc_talenttab.id`, `tabNumber` |
| `class`, `className` | the `classMask` bit (a single one in 30 rows) → the class code → the class dictionary |
| `name`, `icon` | `dbc_talenttab.name_loc0`, `iconId → dbc_spellicon` (the last path segment in lower case) |
| `image` | not from the database: `<lower(className)>_<tab+1>` — the file names in `static/images/wow/talents/*` (`03`) |
| `talents[].id/name/icon/row/col` | `dbc_talent.id/row/column` + `dbc_spell.name_loc0` (rank 1) + `dbc_spellicon` |
| `talents[].requires[]` | `reqTalent/reqRank`, `reqRank = 0 → 1`; 2 nodes refer to a talent that does not exist — served as it is |
| `talents[].maxRank`, `ranks[]` | the filled `rank1..rank5`, the text is the `description_loc0` of each rank (117 talents have differing rank texts, the name and the icon do not differ) |
| `spellData[spellId]` | `dbc_spell` (the `effect1..3*`, `procChance`, `procCharges`, `durationId` columns), `durationId → dbc_spellduration.baseTime`, `effectNRadiusId → dbc_spellradius.radiusMin/Max` — the second query of `ListSpellData` over an IN-list of the ids the service collected (the tree's rank spells + the closure of the `$NNNN` tokens) |

Names and descriptions are enUS only: `name_loc8` is empty in both `dbc_spell` and `dbc_talenttab`, and
`?locale=` does not affect talents. The descriptions are tooltip templates with codes like `$s1%`,
`${0.36*$mw}`; numbers are not substituted. Next to the tree the answer puts `spellData` — the raw
effect columns from which the front end expands the deterministic codes itself: the keys are the tree's
rank spells + the single-step closure of the `$NNNN` tokens (`05` §5), the values are without the
offsets applied (`05` §2-4); the rank-k numbers the front end reads from
`spellData[ranks[k-1].spellId]` — the rank spell ids do not run consecutively (Spiritual Focus rank 4 =
20209, rank 5 = 20208).

## Catalog dictionaries

The tree names were already in `internal/catalog` (stage 9) — the catalog cross-checks the 30 rows of
`dbc_talenttab` from the database against the Go dictionary (a separate integration test). The art names
(`paladin_1`) were added there as a derivative of the class dictionary: `strings.ToLower(className)` +
`_` + (`tab`+1); the front end builds
`/images/wow/talents/{backgrounds,icons,trees}/<image>.{jpg,jpg,gif}` and
`/images/wow/icons/large/<icon>.jpg` (the `/images/` mount already exists in the acore-web nginx).

## Known data gaps

- Russian names and descriptions of talents and trees — there are no columns holding that data (`02` §2, §4);
- the dates talents were taken, the history of build switching — not stored in the database;
- pet talents (class 0, 115 reference rows, 3 hunter trees) — outside both endpoints, and no such rows
  exist in `character_talent` on the roster (`01` §2);
- the second prerequisite of a node (the DBC has three, aowow stores the first) and the point gate into a
  branch — the data is incomplete / not stored (`02` §3);
- 2 nodes refer to a talent that is missing (1409, 1994) — `requires` serves the id with no name;
- `talentSpell`/`petCategory*` in `dbc_talent` — DBC bookkeeping columns, they do not go into the answer;
- the substitution codes that cannot be expanded from the database: the caster stat variables inside
  `${…}` formulas (`$AP`, `$RAP`, `$SPH`, `$mw` — values of a live session, they are in neither the
  database nor the endpoints; the front end computes the formula itself with its own stats or 0),
  `$<name>`, `$?spellId[..][..]`, `$G…;` (`05` §1) — `spellData` covers the deterministic families, `$sN`
  is read from the slot `effects[N-1]` regardless of `effectId` (`05` §2), and these codes the front end
  leaves as they are.

## Indexes and cost

The character query: `character_talent` ref on the PRIMARY (9..30 rows), `aowow_talents` ref on the
`spell` index, the `max_rank` subquery — an index scan of the PRIMARY (2358 rows) plus a hash key, a
short sort (`01` §5). The catalog: a full scan of 33 + 892 rows with a hash join, under a millisecond
(`02` §5); `spellData` is the second query, an IN-list on the PRIMARY of `dbc_spell` (up to ~2 700 ids)
with three LEFT JOIN onto tables of 121/35 rows — also under a millisecond. Without `?class=` this is
~1.7 MB of JSON per answer (~160 KB per class).

## Seeds of the test database

`aowow_talents` whole (2358 rows instead of the previous 504: `max_rank` counts over the whole id), plus
the new `24-aowow-talent-tree.sql` (892), `25-aowow-talent-tab.sql` (33), `26-aowow-spell-icon.sql` (675
= the icons of 2310 rank spells ∪ the icons of 33 trees), `27-aowow-spell-talent.sql` (2695 rows of
`dbc_spell`: 2310 rank spells + 385 from the closure of the `$NNNN` tokens; `id, name_loc0,
description_loc0, iconId` and the effect columns `spellData` reads), `28-aowow-spellduration.sql` (29)
and `29-aowow-spellradius.sql` (12) — only the ids those spells name (neither table has a row with id 0,
`05` §3-4). Two technical decisions live in `scripts/make-seed.sh`: the `dbc_spell` file inserts a subset
of the columns and therefore relaxes the `sql_mode` of the loading session (the table has ~140 NOT NULL
columns without a DEFAULT, and on the test database such an INSERT gives ERROR 1364 — checked on a clean
mysql 8.4); the description texts are multi-line (21 rows with CRLF), so the generator unpacks the batch
escaping of `mysqldump` mode and normalizes CRLF to LF. The generator computes the `$NNNN` closure with
the same regular expression as the Go service. The seed expectations are in `04-verify-fixtures.sql`.
