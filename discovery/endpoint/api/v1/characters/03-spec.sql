-- GET /api/v1/characters - can the endpoint also return the specialization? (stage 4 probe)
--
-- The probe runs against the research database: derivation A needs the aowow schema, which is a
-- research copy of the game data and is NOT one of the five schemas the API connects to. That is
-- what decides the answer, see README.md.
--
-- Conclusion in short: the specialization is not stored, it can be derived from spent talents at
-- a small cost, but the result cannot be named or localized from the API schemas and the two
-- available derivations disagree, so the field is not part of this endpoint.

SET NAMES utf8mb4;

-- 1. No column stores a specialization. Every "spec" column in the five API schemas is something
--    else:
SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME
  FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA IN ('acore_auth', 'acore_characters', 'acore_world', 'acore_playerbots')
   AND COLUMN_NAME LIKE '%spec%'
   AND TABLE_NAME NOT LIKE '%inspect%'
 ORDER BY TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME;
--   acore_characters.character_action.spec          index of the action bar, not a spec id
--   acore_characters.character_talent.specMask      talent group the talent belongs to
--   acore_characters.character_spell.specMask       same, for spells
--   acore_world.emotes_dbc / skill_*_template / quest_template_addon   unrelated
--   acore_playerbots.playerbots_enchants.spec       bot config
--   acore_playerbots.playerbots_bis_gear.spec_name  bot config, see section 6

-- 2. The engine stores two talent groups per character; this server uses exactly one of them, so
--    the "which group is active" flag carries no information about a current specialization.
SELECT COUNT(*)                                                    AS characters,
       SUM(talentGroupsCount > 1)                                  AS more_than_one_group,
       SUM(activeTalentGroup > 0)                                  AS active_group_not_zero
  FROM acore_characters.characters;
SELECT COUNT(*) AS character_action_rows_with_spec_gt_0
  FROM acore_characters.character_action WHERE spec > 0;
SELECT specMask, COUNT(*) AS rows_count
  FROM acore_characters.character_talent GROUP BY specMask;
-- research database: 2507 characters / 0 / 0, 0 action bar rows with spec > 0, and every talent
-- row has specMask = 1 (group 0 only)

-- 3. Derivation A, spent talents: the talent tree with most points is the specialization.
--    aowow.aowow_talents maps a talent spell to class and tab (0, 1, 2 = the three trees), and it
--    resolves every talent spell of every character:
SELECT COUNT(*)                       AS talent_rows,
       COUNT(DISTINCT t.guid)         AS characters_with_talents,
       SUM(tl.spell IS NULL)          AS unresolved_spells
  FROM acore_characters.character_talent AS t
  LEFT JOIN aowow.aowow_talents AS tl ON tl.spell = t.spell;

--    Characters without a single talent row have no specialization to derive, they are all below
--    level 10 (a level 1 character has no talents):
SELECT COUNT(*) AS characters_without_talent_rows
  FROM acore_characters.characters AS c
  LEFT JOIN acore_characters.character_talent AS t ON t.guid = c.guid
 WHERE t.guid IS NULL;
-- research database: 29055 talent rows for 1807 characters, 0 unresolved spells, 700 of the 2507
-- characters have no talent row at all

--    The derivation over the whole roster: exactly one dominant tab per character with talents,
--    and every class is represented. `rank`, `class` and `row`/`col` are keywords, quote them.
WITH spent AS (
  SELECT t.guid, tl.`class` AS class, tl.tab, SUM(tl.`rank`) AS points
    FROM acore_characters.character_talent AS t
    INNER JOIN aowow.aowow_talents AS tl ON tl.spell = t.spell
   GROUP BY t.guid, tl.`class`, tl.tab
), ranked AS (
  SELECT spent.*, ROW_NUMBER() OVER (PARTITION BY guid ORDER BY points DESC, tab) AS rn
    FROM spent
)
SELECT class,
       COUNT(*) AS characters, SUM(tab = 0) AS tab0, SUM(tab = 1) AS tab1, SUM(tab = 2) AS tab2
  FROM ranked WHERE rn = 1 GROUP BY class ORDER BY class;

--    The choice is never arbitrary: no character has two trees with the same number of points in
--    this database, so the dominant tree is unique for all 1807 characters with talents.
WITH spent AS (
  SELECT t.guid, tl.tab, SUM(tl.`rank`) AS points
    FROM acore_characters.character_talent AS t
    INNER JOIN aowow.aowow_talents AS tl ON tl.spell = t.spell
   GROUP BY t.guid, tl.tab
), tops AS (
  SELECT s.guid, COUNT(*) AS trees_at_the_top
    FROM spent AS s
    INNER JOIN (SELECT guid, MAX(points) AS best FROM spent GROUP BY guid) AS best ON best.guid = s.guid
                                            AND best.best = s.points
   GROUP BY s.guid
)
SELECT COUNT(*) AS characters_with_talents, SUM(trees_at_the_top > 1) AS tied_for_the_dominant_tree
  FROM tops;
-- research database: 1807 / 0, and the class distribution above covers all 10 playable classes

-- 4. Derivation B, auras: a death knight keeps its active specialization as a permanent aura, and
--    acore_characters.character_aura is one of the API schemas, so this needs no game data. It
--    covers one class only, and only part of it:
SELECT COUNT(*) AS death_knights
  FROM acore_characters.characters WHERE class = 6;
SELECT COUNT(DISTINCT guid) AS death_knights_with_a_spec_aura
  FROM acore_characters.character_aura WHERE spell IN (48263, 48265, 48266);
-- research database: 250 death knights, 187 of them carry one of the three marker auras

-- 5. The two derivations disagree, so neither can be published as a fact:
WITH aura AS (
  SELECT guid, CASE MIN(spell) WHEN 48263 THEN 0 WHEN 48265 THEN 1 WHEN 48266 THEN 2 END AS tab
    FROM acore_characters.character_aura WHERE spell IN (48263, 48265, 48266) GROUP BY guid
), tree AS (
  SELECT t.guid, tl.tab, SUM(tl.`rank`) AS points,
         ROW_NUMBER() OVER (PARTITION BY t.guid ORDER BY SUM(tl.`rank`) DESC, tl.tab) AS rn
    FROM acore_characters.character_talent AS t
    INNER JOIN aowow.aowow_talents AS tl ON tl.spell = t.spell
   GROUP BY t.guid, tl.tab
)
SELECT COUNT(*)                       AS death_knights_with_both,
       SUM(aura.tab = tree.tab)       AS agree,
       SUM(aura.tab <> tree.tab)      AS disagree
  FROM aura INNER JOIN tree ON tree.guid = aura.guid AND tree.rn = 1;
-- research database: 187 / 107 / 80, so almost half of the death knights disagree

-- 6. Names. Nothing inside the five API schemas maps class + tab to a specialization name:
--    acore_world.talent_dbc, the DBC table that would hold the tree names, is empty (0 rows), and
--    the only place inside the schemas where specs have names is bot configuration - the bot AI
--    names its gear sets and its weight scales by spec. Those names are English only and their
--    druid tab numbering does not match the talent trees (trees 0/1/2 against the bot specific
--    0/1/10/2), which alone is enough to not build a public field on top of them:
SELECT COUNT(*) AS talent_dbc_rows FROM acore_world.talent_dbc;
SELECT class, tab, MIN(class_name) AS class_name, MIN(spec_name) AS spec_name,
       COUNT(DISTINCT spec_name) AS spec_names
  FROM acore_playerbots.playerbots_bis_gear
 GROUP BY class, tab ORDER BY class, tab;
-- research database: 0 talent_dbc rows; the bot table names all 10 playable classes, druid has
-- "Feral Cat" on tab 1 and "Feral Bear" on tab 10, where the talent trees have one Feral tab

--    The tree names live in the game data copy: aowow.dbc_talenttab (33 rows, tabNumber 0/1/2 and
--    a classMask, no class column). acore_world.talent_dbc is the same table and it is empty, and
--    in the research copy only name_loc0 is filled, so even there the names are not localized:
SELECT tabNumber, name_loc0, name_loc2, name_loc3, name_loc4, name_loc6, name_loc8
  FROM aowow.dbc_talenttab
 WHERE classMask & 64
 ORDER BY tabNumber;
-- research database: Elemental / Enhancement / Restoration for the shaman, every name_locN
-- except name_loc0 is an empty string

--    aowow_talents itself has no name column, the closest thing is the first talent of a tree:
SELECT tl.`class` AS class, tl.tab AS tab, MIN(s.name_loc0) AS first_talent_of_the_tree
  FROM aowow.aowow_talents AS tl
  INNER JOIN aowow.aowow_spell AS s ON s.id = tl.spell
 WHERE tl.`class` = 6 AND tl.`row` = 0 AND tl.`col` = 0
 GROUP BY tl.`class`, tl.tab
 ORDER BY tl.tab;
-- research database: Butchery / Improved Icy Touch / Vicious Strikes, i.e. talent names, which is
-- how close the available data comes to a spec label

-- 7. Cost of adding the field, measured on the research database: prepared statements, 20
--    executions per shape in one connection. The prepared SELECT 1, i.e. one round trip with no
--    table, is 2 ms per execution, so the query itself costs the difference:
--      list page of 50 without specialization             3 ms per execution
--      list page of 50 + correlated scalar subquery       4 ms
--      list page of 50 + LEFT JOIN LATERAL                4 ms
--      talents of one page of 50 as a second query        4 ms
--      specialization of the whole roster (ad hoc)        82 ms (81-87 in three runs)
-- So the cost is not the problem at the size of this database: every shape of the derivation
-- stays one millisecond above the page without it, because MySQL materializes the page before it
-- evaluates the derivation. The shape that keeps scaling with the page size is the second query:
-- a correlated subquery is evaluated once per output row and the whole-roster derivation shows
-- what happens when the grouping has no page to stop it.
PREPARE list_with_spec_subquery FROM
  'SELECT c.guid AS id, c.name AS name, c.class AS class,
          (SELECT tl.tab
             FROM aowow.aowow_talents AS tl
            INNER JOIN acore_characters.character_talent AS t ON t.spell = tl.spell
            WHERE t.guid = c.guid
            GROUP BY tl.tab
            ORDER BY SUM(tl.`rank`) DESC, tl.tab
            LIMIT 1) AS spec_tab
     FROM acore_characters.characters AS c
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
SET @perPage = 50, @off = 0;
EXECUTE list_with_spec_subquery USING @perPage, @off;

-- The second query gets the page as a derived table: MySQL rejects LIMIT in an IN subquery
-- (ERROR 1235), so the page has to be materialized before it selects the talents.
PREPARE list_then_spec FROM
  'SELECT t.guid AS id, tl.tab AS spec_tab, SUM(tl.`rank`) AS points
     FROM (SELECT guid FROM acore_characters.characters ORDER BY guid LIMIT ? OFFSET ?) AS page
    INNER JOIN acore_characters.character_talent AS t ON t.guid = page.guid
    INNER JOIN aowow.aowow_talents AS tl ON tl.spell = t.spell
    GROUP BY t.guid, tl.tab
    ORDER BY t.guid, points DESC';
EXECUTE list_then_spec USING @perPage, @off;
-- The second shape returns up to three rows per character (one per tree), the service keeps the
-- first row of each guid, which is also the shape a unit test can run over a fixture without
-- game data.
