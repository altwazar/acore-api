-- Character talents endpoint (stage 10): what GET /api/v1/characters/{id}/talents reads.
--
-- The points-per-build rule of the card was measured in
-- discovery/endpoint/api/v1/characters/10-talent-points.sql and 11-active-spec.sql; this
-- file measures the per-talent detail on top of it: which spells make a build, their rank
-- and max rank, and the shape of the answer. It runs on the research database and, after
-- the stage 10 fixtures, on the test database too (the schema names are the same); the
-- numbers in the comments say which.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/talents/01-character-talents.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. One row of character_talent is one learned talent at its highest rank, not one point.
-- The engine keeps one entry per (guid, spell) - the PRIMARY KEY - and a talent learned to
-- rank 5 is stored once, as the rank 5 spell, so the points the row costs is
-- aowow_talents.rank (10-talent-points.sql, 1 and 3). That is why the detail rows below
-- carry a.`rank` and a per-talent block is at most 30 rows, not the ~70 points of a level
-- 80 character.
SELECT COUNT(*) AS talent_rows, SUM(a.`rank` > 1) AS rows_of_rank_above_1
  FROM acore_characters.character_talent AS t
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell;
-- research: 29055 rows, 21625 of them rank > 1. 346 Zanlatha (level 80): 26 rows, 71 points.

-- The row never names a talent twice: a character stores one spell per talent id, so the
-- detail block cannot show the same talentId with two ranks in one build.
SELECT COUNT(*) AS characters_with_two_ranks_of_one_talent
  FROM (SELECT t.guid, a.id
          FROM acore_characters.character_talent AS t
          INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
         GROUP BY t.guid, a.id
        HAVING COUNT(DISTINCT t.spell) > 1) AS x;
-- research: 0.

-- 2. Every roster row resolves in the reference, no row is a pet talent, and the reference
-- class always equals the character class (08-dictionaries.sql, 2 measured the same on the
-- card). So the endpoint can INNER JOIN the reference and filter nothing: pet talents
-- (aowow_talents.class = 0) simply never appear.
SELECT COUNT(*) AS unresolved
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE a.spell IS NULL;
SELECT SUM(a.class = 0) AS pet_rows, SUM(a.class <> c.class) AS class_mismatch
  FROM acore_characters.character_talent AS t
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
  INNER JOIN acore_characters.characters AS c ON c.guid = t.guid;
-- research: 0 unresolved, 0 pet rows, 0 class mismatches.

-- 3. maxRank is a property of the talent id, not of the character: every rank of the talent
-- is one row of aowow_talents (PRIMARY KEY (id, rank)), so COUNT(*) per id is the max rank.
-- It agrees with the number of filled rankN columns in dbc_talent (02-tree-catalog.sql, 1),
-- which is what the catalog endpoint will read.
SELECT id, COUNT(*) AS max_rank
  FROM aowow.aowow_talents
 GROUP BY id
 ORDER BY max_rank DESC
 LIMIT 1;
SELECT MIN(n) AS min_max_rank, MAX(n) AS max_max_rank, COUNT(*) AS talent_ids
  FROM (SELECT COUNT(*) AS n FROM aowow.aowow_talents GROUP BY id) AS x;
-- research: max 5; every talent id has 1..5 ranks, 892 ids.

-- 4. The endpoint query. Same join skeleton as the card's talent sums, one row per learned
-- spell instead of sums; ORDER BY tab, row, col, rank is the reading order of the tree
-- (aowow_talents names the columns row and col; dbc_talent names the same positions row
-- and column, see 02-tree-catalog.sql)
-- (top to bottom, left to right) so the service only has to group. maxRank comes from the
-- grouped subquery over the whole reference: with the stage 10 fixtures the reference is
-- complete (2358 rows), so maxRank is never cut short by fixture selection.
PREPARE talents_by_id FROM
 'SELECT t.spell,
         t.specMask,
         a.id                                        AS talent_id,
         a.tab,
         a.`row`                                     AS talent_row,
         a.col                                       AS talent_col,
         a.`rank`                                    AS talent_rank,
         m.max_rank                                  AS max_rank
    FROM acore_characters.character_talent AS t
    INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
    INNER JOIN (SELECT id, COUNT(*) AS max_rank FROM aowow.aowow_talents GROUP BY id) AS m
            ON m.id = a.id
   WHERE t.guid = ?
   ORDER BY a.tab, a.`row`, a.col, a.`rank`';
SET @guid = 2507;
EXECUTE talents_by_id USING @guid;
-- research 2507 Keles: 9 rows - 8 of tree 2 (Retribution) and 1 of tree 1 (Protection),
-- all specMask 1, e.g. (20266, 1, 2185, 2, 0, 0, 5, 5) Divine Strength 5/5. With the
-- fixtures the same character answers 16 rows over two builds (06-character-talent.sql).
SET @guid = 346;
EXECUTE talents_by_id USING @guid;
-- research 346 Zanlatha: 26 rows, 71 points, one build.
SET @guid = 506;
EXECUTE talents_by_id USING @guid;
-- 506 and 15 have no talent rows at all: the answer is an empty list, the endpoint must
-- still return the character (the owner lookup is a separate statement, like equipment).

-- The character lookup is the equipment pattern (db/queries/equipment/equipment.sql): the
-- owner is resolved first, a miss is 404, and its columns answer class/className and
-- hasSecondBuild/activeSpec - the same four columns the card reads
-- (11-active-spec.sql). The list can be empty only when the character exists.
PREPARE owner_by_name FROM
 'SELECT c.guid AS id, c.name, c.class, c.talentGroupsCount, c.activeTalentGroup
    FROM acore_characters.characters AS c
   WHERE LOWER(c.name) = LOWER(?)';
SET @name = 'Keles';
EXECUTE owner_by_name USING @name;
-- research: one row, class 2, groups 1, active 0 - hasSecondBuild false, activeSpec absent.

-- 5. Cost. A single character reads the PRIMARY (guid, spell) prefix of character_talent
-- and one PRIMARY lookup per row in the reference; the maxRank subquery groups the whole
-- reference (2358 rows, no index needed beyond a scan of the (id, rank) PRIMARY). The
-- block is at most 30 rows per build.
EXPLAIN
SELECT t.spell, t.specMask, a.id, a.tab, a.`row`, a.col, a.`rank`, m.max_rank
  FROM acore_characters.character_talent AS t
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
  INNER JOIN (SELECT id, COUNT(*) AS max_rank FROM aowow.aowow_talents GROUP BY id) AS m
          ON m.id = a.id
 WHERE t.guid = 2507
 ORDER BY a.tab, a.`row`, a.col, a.`rank`;
-- research: character_talent ref on PRIMARY (key_len 4, 9 rows); aowow_talents ref on the
-- spell index (1 row); the derived max_rank table is materialized by an index scan of the
-- (id, rank) PRIMARY (2358 rows) and joined through an auto key; the ORDER BY costs one
-- 9-row temporary sort. Whole statement: under a millisecond.
SHOW INDEX FROM aowow.aowow_talents;
-- research: PRIMARY (id, rank) and SECONDARY spell (spell). The join a.spell = t.spell is
-- a ref lookup on the spell index, the maxRank grouping reads PRIMARY.

-- 6. The two builds from specMask bits (10-talent-points.sql, 3): TAB_1 = 1, TAB_2 = 2,
-- mask 3 means "both builds know this spell", so one row can feed two builds and the
-- service copies it into both. The research database stores single-build characters only
-- (all 29055 rows have specMask = 1); the shapes with bits 2 and 3 are fixtures of 2507.
-- Expected on the test database after the stage 10 fixtures (06-character-talent.sql),
-- character 2507: nine rows with specMask 1 (the real build, 21 points), four rows with
-- specMask 2 (20239, 20101, 20096, 20143) and three rows with specMask 3 (20208, 20216,
-- 31821); the endpoint must answer build 1 = 28 points (21 real + 7 shared) and build 2 =
-- 13 points, the same numbers the card's talents block reports
-- (10-talent-points.sql, 6).
