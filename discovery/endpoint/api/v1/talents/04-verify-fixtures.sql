-- Talent fixtures of testdata/seed - checks over the test database (stage 10).
--
-- Runs against the test database (the read only user is enough):
--
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/talents/04-verify-fixtures.sql
--
-- The fixtures are 14-aowow-talent.sql grown to the whole rank reference plus the new
-- 24-aowow-talent-tree.sql (dbc_talent), 25-aowow-talent-tab.sql (dbc_talenttab),
-- 26-aowow-spell-icon.sql (dbc_spellicon) and 27-aowow-spell-talent.sql (dbc_spell) of
-- scripts/make-seed.sh. Every statement also runs on the research database; the expected
-- numbers in the comments are the fixtures.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Size of the talent fixtures. Expected on the test database:
--      aowow_talents 2358 (whole catalogue, 892 ids), dbc_talent 892, dbc_talenttab 33
--      (30 class trees + 3 pet trees), dbc_spellicon 675 (icons of the 2310 rank spells
--      plus the 33 tab icons), dbc_spell 2310 (the rank spells of the catalogue).
SELECT 'aowow_talents' AS fixture_table, COUNT(*) AS rows_loaded FROM aowow.aowow_talents
UNION ALL SELECT 'dbc_talent', COUNT(*) FROM aowow.dbc_talent
UNION ALL SELECT 'dbc_talenttab', COUNT(*) FROM aowow.dbc_talenttab
UNION ALL SELECT 'dbc_spellicon', COUNT(*) FROM aowow.dbc_spellicon
UNION ALL SELECT 'dbc_spell', COUNT(*) FROM aowow.dbc_spell;

-- 2. Referential closure of the reference itself. Every count must be 0. These are the
--    joins of both endpoint queries: a node that loses its spell or its tree drops out
--    of the catalog (INNER JOINs), a learned spell that loses its reference row drops
--    out of the character answer, and a spell without an icon row answers an empty icon.
SELECT 'dbc_talent without tab' AS check_name, COUNT(*) AS bad
  FROM aowow.dbc_talent d LEFT JOIN aowow.dbc_talenttab tt ON tt.id = d.tabId WHERE tt.id IS NULL
UNION ALL
SELECT 'dbc_talent rank spell without dbc_spell', COUNT(*)
  FROM aowow.dbc_talent d
  LEFT JOIN aowow.dbc_spell s1 ON s1.id = d.rank1
  LEFT JOIN aowow.dbc_spell s2 ON s2.id = d.rank2 AND d.rank2 <> 0
  LEFT JOIN aowow.dbc_spell s3 ON s3.id = d.rank3 AND d.rank3 <> 0
  LEFT JOIN aowow.dbc_spell s4 ON s4.id = d.rank4 AND d.rank4 <> 0
  LEFT JOIN aowow.dbc_spell s5 ON s5.id = d.rank5 AND d.rank5 <> 0
 WHERE s1.id IS NULL OR (d.rank2 <> 0 AND s2.id IS NULL) OR (d.rank3 <> 0 AND s3.id IS NULL)
    OR (d.rank4 <> 0 AND s4.id IS NULL) OR (d.rank5 <> 0 AND s5.id IS NULL)
UNION ALL
SELECT 'aowow_talents spell without dbc_talent row', COUNT(*)
  FROM aowow.aowow_talents a LEFT JOIN aowow.dbc_talent d ON d.id = a.id WHERE d.id IS NULL
UNION ALL
SELECT 'catalogue spell without dbc_spell row', COUNT(*)
  FROM (SELECT DISTINCT spell FROM aowow.aowow_talents) x
  LEFT JOIN aowow.dbc_spell s ON s.id = x.spell WHERE s.id IS NULL
UNION ALL
SELECT 'catalogue spell without its icon row', COUNT(*)
  FROM aowow.dbc_spell s LEFT JOIN aowow.dbc_spellicon si ON si.id = s.iconId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents) AND si.id IS NULL
UNION ALL
SELECT 'tab without its icon row', COUNT(*)
  FROM aowow.dbc_talenttab tt LEFT JOIN aowow.dbc_spellicon si ON si.id = tt.iconId WHERE si.id IS NULL
UNION ALL
SELECT 'learned spell outside the reference', COUNT(*)
  FROM acore_characters.character_talent t
  LEFT JOIN aowow.aowow_talents a ON a.spell = t.spell WHERE a.spell IS NULL
UNION ALL
SELECT 'rank spell without a name or description', COUNT(*)
  FROM aowow.dbc_spell WHERE id IN (SELECT spell FROM aowow.aowow_talents)
    AND (name_loc0 IS NULL OR name_loc0 = '' OR description_loc0 IS NULL OR description_loc0 = '');

-- 3. The two catalogues agree on the fixtures exactly as they do on the research base
--    (02-tree-catalog.sql, 1): same ids, same rank spells, same positions.
SELECT COUNT(*) AS rank1_mismatch
  FROM aowow.dbc_talent d INNER JOIN aowow.aowow_talents a ON a.id = d.id AND a.`rank` = 1
 WHERE a.spell <> d.rank1
UNION ALL
SELECT COUNT(*) AS layout_mismatch
  FROM aowow.dbc_talent d INNER JOIN aowow.aowow_talents a ON a.id = d.id AND a.`rank` = 1
 WHERE a.`row` <> d.`row` OR a.col <> d.`column`
UNION ALL
SELECT COUNT(*) AS maxrank_mismatch
  FROM aowow.dbc_talent d
  INNER JOIN (SELECT id, COUNT(*) AS ranks FROM aowow.aowow_talents GROUP BY id) x ON x.id = d.id
 WHERE (d.rank1 <> 0) + (d.rank2 <> 0) + (d.rank3 <> 0) + (d.rank4 <> 0) + (d.rank5 <> 0) <> x.ranks;
-- all 0.

-- 4. The roster never touches pet talents or foreign classes: the character endpoint can
--    INNER JOIN the reference without a class filter (01-character-talents.sql, 2).
SELECT SUM(a.class = 0) AS pet_rows, SUM(a.class <> c.class) AS class_mismatch,
       COUNT(*) AS talent_rows
  FROM acore_characters.character_talent t
  INNER JOIN aowow.aowow_talents a ON a.spell = t.spell
  INNER JOIN acore_characters.characters c ON c.guid = t.guid;
-- fixtures: 0 pet rows, 0 class mismatches, 985 rows (978 real + 7 synthesized).

-- 5. Character 2507 Keles, the dual-build fixture. The talents endpoint must reproduce
--    the numbers the card's talents block already reports (10-talent-points.sql, 6):
--    build 1 (TAB_1) 28 points over trees 0/1/2, build 2 (TAB_2) 13 points over the same
--    three trees; 16 stored rows, three of them specMask 3 (both builds), four specMask 2.
SELECT t.specMask, COUNT(*) AS rows_, CAST(SUM(a.`rank`) AS SIGNED) AS points
  FROM acore_characters.character_talent t
  INNER JOIN aowow.aowow_talents a ON a.spell = t.spell
 WHERE t.guid = 2507 GROUP BY t.specMask ORDER BY t.specMask;
-- fixtures: mask 1 -> 9 rows 21 points, mask 2 -> 4 rows 6 points, mask 3 -> 3 rows 7 points;
-- 21+7 = 28 for build 1, 6+7 = 13 for build 2.
SELECT c.talentGroupsCount, c.activeTalentGroup
  FROM acore_characters.characters c WHERE c.guid = 2507;
-- fixtures: 2 and 1 - the only character whose hasSecondBuild is true and whose
-- activeSpec is 2 (11-active-spec.sql, 6).
SELECT COUNT(DISTINCT a.id) AS learned_talent_ids, COUNT(DISTINCT a.tab) AS trees
  FROM acore_characters.character_talent t
  INNER JOIN aowow.aowow_talents a ON a.spell = t.spell
 WHERE t.guid = 2507;
-- fixtures: 16 stored rows answer 15 talent ids over 3 trees; one talent id (1407 Blessing
-- of Might) is learned by both builds at different ranks - two stored spells, 20101 in
-- build 2 rank 1 and 20105 in build 1 rank 5, the max_rank of both rows is 5.
SELECT t.spell, a.id AS talent_id, t.specMask, a.`rank`
  FROM acore_characters.character_talent t
  INNER JOIN aowow.aowow_talents a ON a.spell = t.spell
 WHERE t.guid = 2507 AND a.id = 1407;
-- fixtures: (20101, 1407, 2, 1) and (20105, 1407, 1, 5).

-- 6. The empty cases: 506 and 2501 exist and have no talent rows - the endpoint answers
--    the character with an empty list, only the owner lookup can 404.
SELECT c.guid, COUNT(t.spell) AS talent_rows
  FROM acore_characters.characters c
  LEFT JOIN acore_characters.character_talent t ON t.guid = c.guid
 WHERE c.guid IN (506, 2501) GROUP BY c.guid;
-- fixtures: both 0.

-- 7. The catalog shape on the fixtures. Class 2 (Paladin, classMask 2) answers 3 trees
--    of 26 nodes each; the class tab rows are 30 in the fixtures; the two dangling
--    prerequisites of the research base are kept as-is (02-tree-catalog.sql, 3) and no
--    roster row learned them (the nodes exist so the character query would join them,
--    but nobody learned those spells).
SELECT tt.id AS tree_id, tt.name_loc0 AS tree_name, COUNT(d.id) AS nodes
  FROM aowow.dbc_talenttab tt INNER JOIN aowow.dbc_talent d ON d.tabId = tt.id
 WHERE tt.classMask = 2 GROUP BY tt.id, tt.name_loc0 ORDER BY tt.tabNumber;
-- fixtures: 382 Holy 26, 383 Protection 26, 381 Retribution 26.
SELECT SUM(classMask = 0) AS pet_tabs, SUM(classMask <> 0) AS class_tabs
  FROM aowow.dbc_talenttab;
-- fixtures: 3 and 30.
SELECT COUNT(*) AS dangling_prereqs
  FROM aowow.dbc_talent d
 WHERE d.reqTalent <> 0 AND NOT EXISTS (SELECT 1 FROM aowow.dbc_talent p WHERE p.id = d.reqTalent);
-- fixtures: 2 - nodes 1756 and 1993, same as on the research base.
SELECT COUNT(*) AS nodes_without_text
  FROM aowow.dbc_talent d INNER JOIN aowow.dbc_spell s ON s.id = d.rank1
 WHERE s.name_loc0 IS NULL OR s.name_loc0 = '';
-- fixtures: 0 - every node of every tree carries a name and a description.

-- 8. Multi-line tooltip texts survived the fixture round trip: 21 catalogue spells of the
--    research base contain newlines (02-tree-catalog.sql, 4); the fixture stores them
--    with LF (the generator normalizes CRLF), and the loader must have kept the line
--    inside the literal.
SELECT COUNT(DISTINCT id) AS multiline_spell_names FROM aowow.dbc_spell
 WHERE id IN (SELECT spell FROM aowow.aowow_talents) AND description_loc0 LIKE '%\n%';
-- fixtures: 21, the same 21 spells as on the research base. The integration tests check
-- the fact ("a description answers with two lines") on one known spell rather than
-- freezing the count - the texts are reference data and may change on a refresh.

-- 9. The spellData fixtures (05-spelldata.sql). The spell fixture must be closed under the
-- spell-qualified tokens: every id a rank description references ($67s1, $7001d, ...) has
-- its own dbc_spell row in the fixtures. The query is the research closure of 05 §5 run
-- against the fixtures - on a complete fixture it can only report 0 missing.
WITH RECURSIVE refs AS (
  SELECT s.id AS sid, s.description_loc0 AS descr, 1 AS pos,
         REGEXP_SUBSTR(s.description_loc0, '\\$[0-9]+', 1, 1) AS tok
    FROM aowow.dbc_spell s
   WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
  UNION ALL
  SELECT sid, descr, pos + 1, REGEXP_SUBSTR(descr, '\\$[0-9]+', 1, pos + 1) FROM refs WHERE tok IS NOT NULL
)
SELECT COUNT(DISTINCT CAST(SUBSTRING(tok, 2) AS UNSIGNED)) AS ref_ids_missing
  FROM refs
 WHERE tok IS NOT NULL
   AND CAST(SUBSTRING(tok, 2) AS UNSIGNED) NOT IN (SELECT id FROM aowow.dbc_spell);
-- fixtures: 0. Sizes: 27-aowow-spell-talent.sql 2695 rows (2310 rank spells + 385 closure
-- spells, 05 §5), 28-aowow-spellduration.sql 29 rows, 29-aowow-spellradius.sql 12 rows -
-- the durationId/radiusId reads of 05 §3/§4 are LEFT JOINs because neither table has an
-- id 0 row, and both must find every id the seeded spells name.
SELECT COUNT(*) AS durations_without_row
  FROM aowow.dbc_spell s LEFT JOIN aowow.dbc_spellduration d ON d.id = s.durationId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents) AND s.durationId <> 0 AND d.id IS NULL;
SELECT COUNT(*) AS radii_without_row
  FROM aowow.dbc_spell s
  LEFT JOIN aowow.dbc_spellradius r1 ON r1.id = s.effect1RadiusId
  LEFT JOIN aowow.dbc_spellradius r2 ON r2.id = s.effect2RadiusId
  LEFT JOIN aowow.dbc_spellradius r3 ON r3.id = s.effect3RadiusId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
   AND ((s.effect1RadiusId <> 0 AND r1.id IS NULL)
     OR (s.effect2RadiusId <> 0 AND r2.id IS NULL)
     OR (s.effect3RadiusId <> 0 AND r3.id IS NULL));
-- fixtures: 0 and 0.

-- 10. A known probe of the substitution columns survives the round trip: Power Infusion
-- (10060, the tree-granted spell of the priest Discipline tree) stores the value-minus-one
-- its duration row - the front expands those, the API ships them raw (05 §2, §3).
SELECT s.id, s.effect1BasePoints, s.effect2BasePoints, d.baseTime AS durationMs
  FROM aowow.dbc_spell s LEFT JOIN aowow.dbc_spellduration d ON d.id = s.durationId
 WHERE s.id = 10060;
-- fixtures: 19 / -21 / 15000 - same as on the research base (05 §2, §3).
