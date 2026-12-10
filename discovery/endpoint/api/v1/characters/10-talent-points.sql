-- The talents block as points per spec (the rework of stage 9's talent counters).
--
-- The card used to report how many talent spells the character knows per tree
-- (07-card.sql, 7). A tree counter is not a useful character summary: what a roster page
-- shows is how many points are invested in each tree, split by talent group (spec). This
-- file measures where those numbers come from, what the storage means, and what the new
-- query costs. It runs on both the research database and the test database (the schema
-- names are the same there); the numbers in the comments are labelled per database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/characters/10-talent-points.sql
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/characters/10-talent-points.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. What character_talent actually stores, and why the block cannot be computed without
-- the aowow reference. The table is (guid, spell, specMask): no tree, no rank.
SHOW CREATE TABLE acore_characters.character_talent;
SHOW CREATE TABLE aowow.aowow_talents;
-- character_talent has PRIMARY KEY (guid, spell): one spell is stored once per character and
-- specMask is the set of talent groups that know it. Aowow stores a talent rank as a separate
-- spell - its PRIMARY KEY is (id, rank), so a talent id appears once per rank (2358 rows,
-- 892 talent ids, 2310 distinct spells on the research database). So one row of
-- character_talent means "this rank is learned" and the points it costs is aowow_talents.rank
-- of that spell. The reference supplies both numbers the block needs: tab (which tree) and
-- rank (which cost).

-- 2. The aowow reference is the only usable talent catalogue on this server. The world
-- DBC copies that would normally answer the same questions are empty here.
SELECT 'talent_dbc' AS catalogue, COUNT(*) AS rows_loaded FROM acore_world.talent_dbc
UNION ALL SELECT 'talenttab_dbc', COUNT(*) FROM acore_world.talenttab_dbc
UNION ALL SELECT 'aowow_talents', COUNT(*) FROM aowow.aowow_talents
UNION ALL SELECT 'spell_ranks', COUNT(*) FROM acore_world.spell_ranks;
-- research: 0, 0, 2358, 3507. The fixtures load only the rows the seeded characters
-- reference plus the seven synthesized talent spells of 2507 (scripts/make-seed.sh),
-- 504 rows of aowow_talents.
--
-- spell_ranks looks like a rank source, but it is a WotLK upgrade chain table (4.3.x spell
-- ranks), not the talent tree: over the 29055 talent rows of the roster it resolves 1288,
-- and 2267 of the 2310 talent spells of aowow_talents are absent from it. It cannot be the
-- source of the numbers.
SELECT COUNT(*) AS talent_rows,
       SUM(sr.spell_id IS NULL) AS unresolved_in_spell_ranks
  FROM acore_characters.character_talent AS t
  LEFT JOIN acore_world.spell_ranks AS sr ON sr.spell_id = t.spell;
SELECT COUNT(*) AS talent_spells_absent_from_spell_ranks
  FROM (SELECT DISTINCT spell FROM aowow.aowow_talents) AS x
  LEFT JOIN acore_world.spell_ranks AS sr ON sr.spell_id = x.spell
 WHERE sr.spell_id IS NULL;
-- research: 29055 rows, 27767 of them unresolved in spell_ranks; 2267 reference spells are
-- not in spell_ranks at all. The fixtures export no world spell catalogues, hence the 0 row
-- counts above, which is one more reason the block reads aowow.
--
-- talenttab_dbc is also where the localized tree names would live (Name_Lang_ruRU), and it
-- is empty, so the tree names stay Go dictionaries (08-dictionaries.sql, 2) and ?locale=
-- still does not change the card.

-- 3. The engine semantics behind specMask (AzerothCore Player::PlayerTalentMap). The map is
-- keyed by spellId and each entry carries one specMask, matching the PRIMARY KEY (guid, spell)
-- of the table: learning a spell the other talent group already knows does `specMask |=
-- addSpecMask` instead of inserting an entry. So specMask is a set of groups, one row can
-- stand for both builds, and GROUP BY specMask would invent a third spec (mask 3 means "in
-- both", not "another one") - the split has to test the TAB_1 = 1 and TAB_2 = 2 bits. Two
-- builds cannot hold different ranks of one talent at the same rank number, because that would
-- be the same spell; the engine would flip the bit of one row. Different ranks are different
-- spells and are stored as two rows, which is exactly what the sums want.
--
-- The character's active group is not stored in a form the API could read: characters has
-- talentGroupsCount and activeTalentGroup columns, measured below.
SELECT MIN(talentGroupsCount) AS min_groups, MAX(talentGroupsCount) AS max_groups,
       MIN(activeTalentGroup) AS min_active, MAX(activeTalentGroup) AS max_active,
       SUM(talentGroupsCount > 1) AS characters_with_two_groups
  FROM acore_characters.characters;
-- research: groups 1..1, active 0..0, 0 characters with two groups. The server runs with a
-- single talent group, so the dual spec shapes below cannot be measured on real rows and are
-- carried by the fixtures instead.
--
-- character_action.spec (the action bar per group) is the other spec column and numbers
-- groups 0/1; the fixtures store 0 for all 14515 rows. The card's spec field is the 1-based
-- bit position of specMask (TAB_1 -> 1, TAB_2 -> 2) and the OpenAPI text says so, because
-- there is no name for a talent group anywhere in the database.

-- 4. What is actually in specMask today, and what the query does with any other value.
SELECT MIN(specMask) AS min_mask, MAX(specMask) AS max_mask,
       SUM(specMask = 1) AS mask_1, SUM(specMask = 2) AS mask_2,
       SUM(specMask = 3) AS mask_3, SUM(specMask > 3) AS mask_above_3
  FROM acore_characters.character_talent;
-- research: 29055 rows, all mask 1; no row uses a bit outside TAB_1/TAB_2. Test database
-- after the fixtures: 985 rows - 978 with mask 1, 4 with mask 2, 3 with mask 3, all of the
-- dual spec shape on the single character 2507 (section 9).
--
-- A hypothetical mask above 3 would join no spec and contribute no points, i.e. the row
-- would be dropped. On this roster the case cannot happen (measured above), which is why the
-- query does not add a fallback bucket for it.

-- 5. The points themselves: SUM(rank) over the character's rows against the level rule
-- (a character earns one talent point per level from level 10). This is the sanity check of
-- the storage model: SUM(rank) really is the number of spent points. level is an unsigned
-- column, so the comparison casts it - `level - 9` on a level 1 character aborts with
-- "BIGINT UNSIGNED value is out of range".
SELECT COUNT(*) AS characters_with_talents,
       SUM(spent = lvl - 9) AS spent_equals_level_rule,
       SUM(spent > lvl - 9) AS spent_more,
       SUM(spent < lvl - 9) AS spent_less,
       MIN(lvl) AS min_level
  FROM (
    SELECT c.guid, CAST(c.level AS SIGNED) AS lvl, (
             SELECT SUM(a.`rank`) FROM acore_characters.character_talent AS t
               LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
              WHERE t.guid = c.guid) AS spent
      FROM acore_characters.characters AS c
     WHERE EXISTS (SELECT 1 FROM acore_characters.character_talent AS t WHERE t.guid = c.guid)
  ) AS s;
-- research: 1807 characters with talent rows, 1805 exactly level-9, 0 more, 2 less, and the
-- youngest character with talents is level 10 - the model holds. The fixtures give 50 with
-- talent rows, 48 exactly level-9, 1 more (2507, synthetic, section 9) and 1 less (2508,
-- short in the real data too). The two short characters on the research server are 2507 Keles
-- and 2508 Delena (level 31, 21 points of 22): the server's own characters can be one point
-- short, so the block must report the stored points and never derive them from the level. That
-- is also why unspent points are not exposed: the split of a remainder between the two builds
-- is undefined, and on this roster every character has one build anyway.
--
-- A character with two builds stores two builds' worth of points, so `spent` is the sum over
-- both and would be about 2x(level-9). There is no such character on the server (section 3);
-- the fixtures add one - section 9 gives 34 points for the level 31 2507.
--
-- The same check one level down, per tree: no character spends more in a tree than the tree
-- itself holds, which is the second way SUM(rank) can go wrong (a rank row counted twice).
-- The capacity of a tree is the sum of the highest rank of its talents.
SELECT MAX(spent) AS max_tree_points,
       SUM(spent > capacity) AS trees_over_capacity
  FROM (
    SELECT t.guid, a.tab, SUM(a.`rank`) AS spent,
           (SELECT SUM(x.maxrank) FROM (
              SELECT a2.id, MAX(a2.`rank`) AS maxrank FROM aowow.aowow_talents AS a2
               WHERE a2.class = a.class AND a2.tab = a.tab GROUP BY a2.id) AS x) AS capacity
      FROM acore_characters.character_talent AS t
      INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell
     GROUP BY t.guid, a.tab, a.class
  ) AS s;
-- research: the deepest single tree is 61 points (Warlock Destruction), no tree is over its
-- capacity, and the deepest tree of the reference holds 75 (Warlock Destruction), Paladin
-- trees 74, 71 and 66. The highest total over all characters is 71, the level 80 rule exactly.

-- 6. The join is safe without a class condition. aowow_talents.spell is not unique: 27
-- spells belong to two or three talent ids, always with a different tab and rank (they are
-- class-0 rows of the reference, talents a player cannot learn). If a character row hit one
-- of them, the join would multiply it and multiply its points. Measured, none does, and no
-- joined row contradicts the character's class, so the query joins on spell alone.
SELECT COUNT(*) AS spells_in_several_talent_ids
  FROM aowow.aowow_talents GROUP BY spell HAVING COUNT(DISTINCT id) > 1;
SELECT COUNT(*) AS talent_rows_on_such_a_spell
  FROM acore_characters.character_talent AS t
  INNER JOIN (SELECT spell FROM aowow.aowow_talents GROUP BY spell HAVING COUNT(DISTINCT id) > 1) AS x
          ON x.spell = t.spell;
SELECT SUM(a.class <> c.class) AS class_mismatch, COUNT(*) AS joined_rows
  FROM acore_characters.character_talent AS t
  INNER JOIN acore_characters.characters AS c ON c.guid = t.guid
  INNER JOIN aowow.aowow_talents AS a ON a.spell = t.spell;
-- research: 27 such spells, 0 character rows on them (with 250 death knights holding 4743
-- talent rows), 0 class mismatches over 29055 joined rows. The same three statements on the
-- fixtures give 27, 0 and 0 - the fixtures add no spell outside the reference's class.
--
-- These are the checks to re-run if the numbers ever move: the query has no class guard, so a
-- future roster that stores those class-0 auras as talents would inflate points silently.

-- 7. The measured query. The block is one query per card, grouped by tree, with the two spec
-- sums as columns - the same shape the card already uses for the other blocks, and the split
-- by bit instead of by specMask value (section 3).
PREPARE character_talent_points FROM
  'SELECT a.tab,
          CAST(COALESCE(SUM(CASE WHEN t.specMask & 1 THEN a.`rank` END), 0) AS SIGNED) AS spec1_points,
          CAST(COALESCE(SUM(CASE WHEN t.specMask & 2 THEN a.`rank` END), 0) AS SIGNED) AS spec2_points
     FROM acore_characters.character_talent AS t
     LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
    WHERE t.guid = ?
    GROUP BY a.tab
    ORDER BY a.tab';
SET @g_leader = 2507, @g_dk = 346, @g_notalents = 506;
EXECUTE character_talent_points USING @g_leader;
EXECUTE character_talent_points USING @g_dk;
EXECUTE character_talent_points USING @g_notalents;
-- research: 2507 (Paladin) tab 1 - 5 points in spec 1, tab 2 - 16 in spec 1; 346 Zanlatha
-- (DeathKnight) tab 1 - 53, tab 2 - 18, all in spec 1; 506 - no rows, the block is absent.
-- The CAST is only so that sqlc can name the aggregate (SUM answers DECIMAL), the number is
-- the same without it - as for the achievement points in 07-card.sql, 5.
-- Test database after the fixtures: 2507 - tab 0 (Holy) 7 in spec 1 / 10 in spec 2,
-- tab 1 (Protection) 5 / 2, tab 2 (Retribution) 16 / 1, i.e. spec 1 = 28 points and
-- spec 2 = 13. 346 Zanlatha - tab 1 53 / 0, tab 2 18 / 0. 506 - no rows.
--
-- The LEFT JOIN keeps the old behaviour of the counter query for an unresolved spell: its tab
-- is NULL, its rank is NULL, and a NULL rank adds nothing to a sum, so such a row belongs to
-- no tree and carries no points. Measured, the roster has 0 unresolved talent rows (section 8)
-- and the fixtures have 0 (09-verify-card-fixtures.sql, 2), so nothing is hidden by this. A
-- tree in which one build has spent nothing answers 0 in that column: the service omits such
-- trees, and the block still carries the build, because a build that knows a spell of another
-- tree exists even with an empty tree here.

-- 8. Coverage over the roster: how many cards get the block, and how big it is.
SELECT COUNT(*) AS characters,
       SUM(EXISTS (SELECT 1 FROM acore_characters.character_talent AS t WHERE t.guid = c.guid)) AS with_talents,
       (SELECT COUNT(*) FROM acore_characters.character_talent AS t
          LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell WHERE a.id IS NULL) AS unresolved_rows,
       (SELECT COUNT(*) FROM (SELECT guid, spell FROM acore_characters.character_talent
                                GROUP BY guid, spell HAVING COUNT(*) > 1) AS d) AS same_spell_twice
  FROM acore_characters.characters AS c;
-- research: 2507 characters, 1807 with talent rows, 0 rows without a reference row, 0
-- characters storing one spell twice (that is the same-talent-different-rank case the engine
-- would keep as two rows; a character never learns two ranks as two rows on this roster).
-- The maximum trees per character is 3 and the maximum distinct spells 41, so the block is at
-- most three rows of the GROUP BY. On the fixtures: 58 characters, 50 with talent rows, 0
-- unresolved, 0 duplicates, at most 3 trees and 29 spells.
SELECT MAX(trees) AS max_trees, MAX(spells) AS max_spells FROM (
  SELECT t.guid, COUNT(DISTINCT a.tab) AS trees, COUNT(DISTINCT t.spell) AS spells
    FROM acore_characters.character_talent AS t
    LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
   GROUP BY t.guid) AS s;

-- 9. The fixture shape (test database): the dual spec case, because the roster has none.
-- 2507 Keles keeps its 9 real rows (21 points, Protection and Retribution only) and gains 7
-- synthesized ones: three spells with mask 3 - Holy talents of a tree its real build never
-- touches (20208 rank 5, 20216 rank 1, 31821 rank 1) - and four with mask 2, the second build
-- taking talents the first does not (20239 rank 3 in Holy, 20143 and 20096 rank 1 in
-- Protection) or taking the other rank of one it does (20101, rank 1 of the Blessing of Might
-- whose rank 5 the first build holds as 20105: one talent id, two spells, two rows).
-- scripts/make-seed.sh writes them and 06-character-talent.sql marks the block. The reference
-- export gains their aowow rows (504 instead of 501): the roster does not reference those
-- spells, so its selection would skip them.
SELECT specMask, COUNT(*) AS rows_seeded, COUNT(DISTINCT spell) AS spells
  FROM acore_characters.character_talent WHERE guid = 2507 GROUP BY specMask ORDER BY specMask;
SELECT a.tab, COUNT(*) AS rows_seeded, COALESCE(SUM(a.`rank`), 0) AS points
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE t.guid = 2507 GROUP BY a.tab ORDER BY a.tab;
-- test database: 16 spells - specMask 1 - 9 rows, specMask 2 - 4, specMask 3 - 3. By tree:
-- tab 0 (Holy) 4 rows / 10 points, tab 1 (Protection) 3 / 7, tab 2 (Retribution) 9 / 17.
-- character_talent is 985 rows in the fixtures, all of them resolving in the reference.
--
-- The synthesis puts 28 points in the first build of a level 31 character, which is not a
-- legal build (section 5's rule gives 22): these rows exist to make the three mask shapes
-- testable, not to describe the character (testdata/seed/README.md repeats this).

-- 10. Cost. 500 prepared executions in one connection, best of three runs, and the same
-- client running SELECT 1 500 times as the floor; research database.
PREPARE probe FROM 'SELECT 1';
--
--   form                     500 execs, s   per exec, ms   over the floor
--   probe (SELECT 1)         0.58           1.16           -
--   tree counters (the old)  0.63           1.25           0.09
--   points by spec, guid     0.66           1.31           0.15
--
-- The two CASE sums cost about 0.06 ms more than the counter the block had, on a query whose
-- time is the client round trip; the card as a whole stays at the 15-17 ms of 07-card.sql, 9.
-- The plan is unchanged: character_talent is `ref` on PRIMARY (guid), the reference is `ref`
-- on its spell index, and the GROUP BY sorts at most three rows ("Using temporary; Using
-- filesort").
EXPLAIN SELECT a.tab,
        CAST(COALESCE(SUM(CASE WHEN t.specMask & 1 THEN a.`rank` END), 0) AS SIGNED) AS spec1_points,
        CAST(COALESCE(SUM(CASE WHEN t.specMask & 2 THEN a.`rank` END), 0) AS SIGNED) AS spec2_points
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS a ON a.spell = t.spell
 WHERE t.guid = 2507
 GROUP BY a.tab
 ORDER BY a.tab;
