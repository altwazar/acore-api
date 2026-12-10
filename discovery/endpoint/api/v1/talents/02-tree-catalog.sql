-- Talent tree catalog endpoint (stage 10): what GET /api/v1/catalog/talent-trees reads.
--
-- The character endpoint answers "what did this character take"; the catalog answers
-- "what could be taken at all": the full tree of a class - every node with its position,
-- its prerequisites, its max rank and the text of every rank - so the front can draw a
-- tree the character has not filled and grey out what the character cannot take next.
-- This file measures the four reference tables that carry it. It runs on the research
-- database; the numbers in the comments are the research database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/talents/02-tree-catalog.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. aowow.dbc_talent is the tree itself, one row per talent id (892), and it is the same
-- catalogue aowow_talents splits per rank: the same ids, the same spells per rank, the same
-- positions. The two spellings of the position columns (aowow_talents.row/col vs
-- dbc_talent.row/column) agree for every talent.
SELECT COUNT(*) AS dbc_rows, COUNT(DISTINCT id) AS ids FROM aowow.dbc_talent;
SELECT COUNT(*) AS ids_only_in_dbc_talent
  FROM aowow.dbc_talent d LEFT JOIN (SELECT DISTINCT id FROM aowow.aowow_talents) x ON x.id=d.id WHERE x.id IS NULL;
SELECT COUNT(*) AS ids_only_in_aowow_talents
  FROM (SELECT DISTINCT id FROM aowow.aowow_talents) x LEFT JOIN aowow.dbc_talent d ON d.id=x.id WHERE d.id IS NULL;
-- research: 892 rows / 892 ids; 0 ids on either side that the other table lacks.
SELECT COUNT(*) AS rank1_mismatch
  FROM aowow.dbc_talent d INNER JOIN aowow.aowow_talents a ON a.id = d.id AND a.`rank` = 1
 WHERE a.spell <> d.rank1;
SELECT COUNT(*) AS rank2_rows, COUNT(a.spell) AS rank2_agree
  FROM aowow.dbc_talent d LEFT JOIN aowow.aowow_talents a ON a.id = d.id AND a.`rank` = 2 AND a.spell = d.rank2
 WHERE d.rank2 <> 0;
-- research: 0 mismatches at rank 1 (892 rows), 698 of 698 at rank 2.
SELECT COUNT(*) AS layout_mismatch
  FROM aowow.dbc_talent d INNER JOIN aowow.aowow_talents a ON a.id = d.id AND a.`rank` = 1
 WHERE a.`row` <> d.`row` OR a.col <> d.`column`;
-- research: 0 - the position of a talent id does not depend on which table is asked.

-- The rank columns are filled head-first (rankN = 0 forces rankN+1 = 0), so maxRank is the
-- count of filled columns and equals COUNT(*) of the id's rows in aowow_talents - the
-- number the character endpoint computes (01-character-talents.sql, 3).
SELECT COUNT(*) AS rank_holes
  FROM aowow.dbc_talent
 WHERE (rank1 = 0 AND rank2 <> 0) OR (rank2 = 0 AND rank3 <> 0)
    OR (rank3 = 0 AND rank4 <> 0) OR (rank4 = 0 AND rank5 <> 0);
SELECT COUNT(*) AS maxrank_mismatch
  FROM aowow.dbc_talent d
  INNER JOIN (SELECT id, COUNT(*) AS ranks FROM aowow.aowow_talents GROUP BY id) x ON x.id = d.id
 WHERE (d.rank1 <> 0) + (d.rank2 <> 0) + (d.rank3 <> 0) + (d.rank4 <> 0) + (d.rank5 <> 0) <> x.ranks;
-- research: 0 holes, 0 mismatches. The max-rank distribution of the 892 ids: 194 one-rank,
-- 240 two, 303 three, 0 four, 155 five (a four-rank talent does not exist in WotLK).

-- 2. aowow.dbc_talenttab is the tree list: 33 rows, 30 of them the three trees of the ten
-- classes and 3 hunter pet families. classMask is a single class bit (POW(2, class-1)) or
-- 0 for the pet tabs, which carry creatureFamilyMask 1/2/4 instead; tabNumber is 0..2 and
-- equals aowow_talents.tab of the same class.
SELECT COUNT(*) AS tabs, SUM(classMask = 0) AS pet_tabs,
       SUM(classMask <> 0 AND (classMask & (classMask - 1)) <> 0) AS tabs_with_multi_bit_mask
  FROM aowow.dbc_talenttab;
SELECT COUNT(*) AS class_tab_pairs_missing
  FROM (SELECT class, tab FROM aowow.aowow_talents WHERE class <> 0 GROUP BY class, tab) x
  LEFT JOIN aowow.dbc_talenttab tt ON tt.classMask = POW(2, x.class - 1) AND tt.tabNumber = x.tab
 WHERE tt.id IS NULL;
-- research: 33 tabs, 3 pet tabs, 0 multi-bit masks; every (class, tab) pair of the
-- reference finds exactly one tab row. Pet tabs stay out of the endpoint: pet talents
-- never appear in character_talent (08-dictionaries.sql, 2).

-- Tree names are enUS-only here: name_loc0 is filled in all 33 rows and the localized
-- columns are empty, exactly like dbc_spell.name_loc8 for the talents themselves
-- (08-dictionaries.sql). ?locale= will not change the catalog.
SELECT SUM(name_loc0 IS NULL OR name_loc0 = '') AS tabs_without_name,
       SUM(name_loc8 IS NOT NULL AND name_loc8 <> '') AS tabs_with_russian
  FROM aowow.dbc_talenttab;
SELECT id, tabNumber, classMask, name_loc0, textureFile
  FROM aowow.dbc_talenttab ORDER BY classMask, tabNumber LIMIT 6;
-- research: 0 tabs without a name, 0 with a Russian name. textureFile ("PaladinHoly") is
-- a client texture base name, NOT the file name the web static uses - 03-tree-art.sql.

-- 3. Prerequisites: reqTalent/reqRank point at another node of the SAME tree. 139 of the
-- 892 nodes carry a prerequisite; 137 of those targets exist, all inside their own tab,
-- and two dangle (1756 Sanctified Retribution -> 1409, 1993 Merciless Combat -> 1994,
-- neither id in either catalogue - the DBC simply lost them). reqRank is 0, 1, 2 or 4.
SELECT COUNT(*) AS links, SUM(p.tabId <> d.tabId) AS cross_tree
  FROM aowow.dbc_talent d INNER JOIN aowow.dbc_talent p ON p.id = d.reqTalent WHERE d.reqTalent <> 0;
SELECT d.id, s.name_loc0 AS talent, d.reqTalent, d.reqRank
  FROM aowow.dbc_talent d LEFT JOIN aowow.dbc_spell s ON s.id = d.rank1
 WHERE d.reqTalent <> 0 AND NOT EXISTS (SELECT 1 FROM aowow.dbc_talent p WHERE p.id = d.reqTalent);
SELECT d.reqRank, COUNT(*) AS links,
       SUM((p.rank1 <> 0) + (p.rank2 <> 0) + (p.rank3 <> 0) + (p.rank4 <> 0) + (p.rank5 <> 0)) AS target_maxrank_sum
  FROM aowow.dbc_talent d INNER JOIN aowow.dbc_talent p ON p.id = d.reqTalent
 WHERE d.reqTalent <> 0 GROUP BY d.reqRank;
-- research: 137 links, 0 cross-tree; the two dangling rows above; reqRank 0 -> 73 links
-- with target_maxrank_sum 73, i.e. every reqRank 0 link points at a ONE-rank talent:
-- 0 means "rank 1 of it is enough" and the API normalizes it to 1. Non-zero examples are
-- the game's own: 182 Close Quarters Combat requires 166 Dual Wield Specialization rank 4,
-- 322 Power Infusion requires 317 Mental Strength rank 4, 121 Deep Wounds requires Impale.
-- One caveat the answer cannot fix: the 3.3.5 Talent.dbc carries THREE prereq pairs
-- (PrereqTalent_1..3, visible in the empty acore_world.talent_dbc mirror), and aowow
-- keeps only the first. A node with two gates shows one of them.

-- 4. Texts and icons come from dbc_spell / dbc_spellicon - the rank spells of dbc_talent
-- and the rank spells of aowow_talents are the same 2310 ids, all present in dbc_spell.
-- (892 dbc rows carry only 869 distinct rank1 values: 23 talents share their rank 1 spell
-- with another talent - harmless here, the node keeps its own id.)
SELECT COUNT(*) AS rank_spell_ids FROM (
  SELECT rank1 AS id FROM aowow.dbc_talent
  UNION SELECT rank2 FROM aowow.dbc_talent WHERE rank2 <> 0
  UNION SELECT rank3 FROM aowow.dbc_talent WHERE rank3 <> 0
  UNION SELECT rank4 FROM aowow.dbc_talent WHERE rank4 <> 0
  UNION SELECT rank5 FROM aowow.dbc_talent WHERE rank5 <> 0) x;
SELECT COUNT(*) AS rank_spell_names, COUNT(NULLIF(name_loc0, '')) AS with_name,
       COUNT(NULLIF(description_loc0, '')) AS with_description,
       SUM(description_loc0 LIKE '%$%') AS with_substitution_codes,
       SUM(description_loc0 LIKE '%\n%') AS with_newlines
  FROM aowow.dbc_spell WHERE id IN (SELECT spell FROM aowow.aowow_talents);
-- research: 2310 rank spell ids; all 2310 have a name and a description; 2267 of the 2310
-- carry substitution codes ($s1%, $23759s1%, ${0.36*$mw}) - the text is a tooltip
-- template, the numbers are NOT substituted, this is what the client renders; 21
-- descriptions contain newlines (multi-line tooltips) - they shape the fixture
-- generator (see testdata/seed/README.md) and are legal inside an SQL string literal.

-- The name and the icon of a node are constant across its ranks, the description is not -
-- so the node carries name/icon once and the catalog lists the per-rank texts.
SELECT SUM(dd > 1) AS talents_descriptions_vary, SUM(dn > 1) AS names_vary,
       SUM(di > 1) AS icons_vary, COUNT(*) AS talent_ids
  FROM (SELECT t.id, COUNT(DISTINCT s.description_loc0) AS dd, COUNT(DISTINCT s.name_loc0) AS dn,
               COUNT(DISTINCT s.iconId) AS di
          FROM aowow.aowow_talents t INNER JOIN aowow.dbc_spell s ON s.id = t.spell
         GROUP BY t.id) x;
-- research: 117 of 892 talents change text between ranks; 0 change name, 0 change icon.

-- Icons: dbc_spell.iconId -> dbc_spellicon.iconPath ("Interface\Icons\Spell_Holy_Power");
-- the file name the web static serves is the last path part, lowercased (the equipment
-- icon rule, discovery/endpoint/api/v1/equipment/02-icon.sql 4). CHAR(92) is the backslash
-- - a literal backslash in a LIKE pattern would need escaping, CHAR() avoids it.
SELECT COUNT(*) AS rank_spells_without_icon
  FROM aowow.dbc_spell s LEFT JOIN aowow.dbc_spellicon si ON si.id = s.iconId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents) AND si.id IS NULL;
SELECT COUNT(DISTINCT s.iconId) AS rank_spell_icons,
       COUNT(DISTINCT LOWER(SUBSTRING_INDEX(si.iconPath, CHAR(92), -1))) AS distinct_file_names
  FROM aowow.dbc_spell s INNER JOIN aowow.dbc_spellicon si ON si.id = s.iconId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents);
SELECT COUNT(*) AS tabs_without_icon
  FROM aowow.dbc_talenttab tt LEFT JOIN aowow.dbc_spellicon si ON si.id = tt.iconId WHERE si.id IS NULL;
SELECT LOWER(SUBSTRING_INDEX(si.iconPath, CHAR(92), -1)) AS icon
  FROM aowow.dbc_talenttab tt INNER JOIN aowow.dbc_spellicon si ON si.id = tt.iconId
 WHERE tt.classMask <> 0 ORDER BY tt.classMask, tt.tabNumber LIMIT 3;
-- research: 0 rank spells and 0 tabs without an icon; 668 distinct icon ids = 668 distinct
-- lowercased file names (no two paths collapse into one name); every one of them exists
-- under acore-web/static/images/wow/icons/large/ (03-tree-art.sql checks the file system).
-- All icon rows the fixtures must carry: rank-spell icons plus the tab icons, as a union -
-- 26 of the 33 tab icons are spell icons already in the 668, 7 are their own.
SELECT COUNT(DISTINCT icon_id) AS icons_for_fixtures FROM (
  SELECT s.iconId AS icon_id FROM aowow.dbc_spell s WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
  UNION SELECT iconId FROM aowow.dbc_talenttab) x;
-- research: 675. The fixtures close both sets: every spell the catalog names finds its
-- icon row, every tab row finds its icon row.

-- 5. The catalog query shape: one flat statement, one row per node, the five rank spells
-- and their descriptions folded onto the row by LEFT JOINs (rank1 is always filled, the
-- rest may be 0 - LEFT JOIN misses become the NULL the service reads as "no such rank").
-- The tree filter is the class bit; classMask = 0 (pet trees) is excluded on purpose.
PREPARE tree_nodes FROM
 'SELECT tt.id            AS tree_id,
         tt.classMask,
         tt.tabNumber,
         tt.name_loc0     AS tree_name,
         LOWER(SUBSTRING_INDEX(si0.iconPath, CHAR(92), -1)) AS tree_icon,
         d.id             AS talent_id,
         d.`row`          AS talent_row,
         d.`column`       AS talent_col,
         d.reqTalent,
         d.reqRank,
         s1.name_loc0     AS talent_name,
         LOWER(SUBSTRING_INDEX(si1.iconPath, CHAR(92), -1)) AS talent_icon,
         d.rank1, d.rank2, d.rank3, d.rank4, d.rank5,
         s2.description_loc0 AS description2,
         s3.description_loc0 AS description3,
         s4.description_loc0 AS description4,
         s5.description_loc0 AS description5
    FROM aowow.dbc_talent AS d
    INNER JOIN aowow.dbc_talenttab AS tt ON tt.id = d.tabId
    INNER JOIN aowow.dbc_spell AS s1 ON s1.id = d.rank1
    INNER JOIN aowow.dbc_spellicon AS si1 ON si1.id = s1.iconId
    INNER JOIN aowow.dbc_spellicon AS si0 ON si0.id = tt.iconId
    LEFT JOIN aowow.dbc_spell AS s2 ON s2.id = d.rank2 AND d.rank2 <> 0
    LEFT JOIN aowow.dbc_spell AS s3 ON s3.id = d.rank3 AND d.rank3 <> 0
    LEFT JOIN aowow.dbc_spell AS s4 ON s4.id = d.rank4 AND d.rank4 <> 0
    LEFT JOIN aowow.dbc_spell AS s5 ON s5.id = d.rank5 AND d.rank5 <> 0
   WHERE tt.classMask <> 0 AND (? = 0 OR tt.classMask = ?)
   ORDER BY tt.classMask, tt.tabNumber, d.`row`, d.`column`';
SET @class_mask = POW(2, 2 - 1);
EXECUTE tree_nodes USING @class_mask, @class_mask;
-- research, class 2 (Paladin): 78 rows = 3 trees x 26 nodes; classMask is decoded to the
-- class code in Go (it is a power of two), tree_name/tree_icon become the tree block, and
-- rank1..rank5 plus the description columns become the ranks array. The raw PREPARE takes
-- the filter twice; in db/queries/talenttrees/talenttrees.sql one sqlc parameter stands
-- for both places, and the final column list also reads s1.description_loc0 as
-- description1 - rank 1 has a text like every other rank.
SET @class_mask = 0;
EXECUTE tree_nodes USING @class_mask, @class_mask;
-- no filter: 829 rows (the 892 dbc rows minus the 63 nodes of the three pet trees), about
-- 300 KB of JSON - the front asks with ?class= in practice, the unfiltered answer is
-- allowed but large.
EXPLAIN
SELECT tt.id, d.id
  FROM aowow.dbc_talent AS d
  INNER JOIN aowow.dbc_talenttab AS tt ON tt.id = d.tabId
 WHERE tt.classMask <> 0 AND tt.classMask = POW(2, 1);
-- research: full scans with a hash join - dbc_talenttab has only its PRIMARY (33 rows)
-- and dbc_talent has only its PRIMARY too, no index on tabId (892 rows). The whole
-- catalog answers in well under a millisecond, there is nothing to index and the frozen
-- schema is not the place to add one.
