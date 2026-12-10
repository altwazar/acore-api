-- Talent tree art (stage 10): the image file names the catalog endpoint returns.
--
-- The web front-end loads tree art from the static tree that nginx mounts at /images/
-- (acore-web/deploy/nginx.conf), and aowow's own TalentCalc composes those names from the
-- class file name and the tree number: static/js/TalentCalc.js builds
-- g_file_classes[classId] + '_' + (tree + 1) for
--   images/wow/talents/backgrounds/<name>.jpg  (the tree backdrop),
--   images/wow/talents/icons/<name>.jpg        (the tree icon shown in the tab strip),
--   images/wow/talents/trees/<name>.gif        (the translucent node overlay).
-- So the API only has to return the stem "<classfile>_<tab+1>"; the front adds the
-- directory and the extension. This file checks that the database gives exactly the 30
-- stems the static tree holds.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/talents/03-tree-art.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The static tree (a file-system check, recorded here; re-run the ls):
--      static/images/wow/talents/backgrounds: 30 jpg  deathknight_1.jpg .. warrior_3.jpg
--      static/images/wow/talents/icons:       30 jpg  same stems
--      static/images/wow/talents/trees:       30 gif  same stems
--      static/images/wow/icons/{large,medium,small,tiny}: 6893 jpg spell icons (stage 9
--        equipment already serves from these; images/wow/icons/{size}/<icon>.jpg)
--      static/images/TalentCalc/arrows/: the connector pictures (down.png, left.png, ...)
--        the front composes itself - not the API's business
--      static/images/wow/hunterpettalents/{backgrounds,icons}_<n>.jpg - the three pet
--        trees, out of scope (08-dictionaries.sql 2, 02-tree-catalog.sql 2)
-- The stems are ten class words (deathknight, druid, hunter, mage, paladin, priest, rogue,
-- shaman, warlock, warrior) x _1.._3. That is exactly lower(catalog.ClassName(class)) +
-- '_' + (tabNumber + 1): internal/catalog/classes.go already spells the ten words
-- (DeathKnight -> deathknight), so the stem is built in Go, not read from the database.

-- 2. dbc_talenttab.textureFile is NOT that name: it stores the client texture base
-- ("PaladinHoly", a spell-style art atlas name), which matches no file in the static
-- tree - the catalog must not echo it.
SELECT id, tabNumber, classMask, name_loc0, textureFile
  FROM aowow.dbc_talenttab
 WHERE classMask <> 0
 ORDER BY classMask, tabNumber
 LIMIT 6;
-- research: Paladin Holy (classMask 2, tabNumber 0) carries "PaladinHoly"; the static
-- file for the same tree is paladin_1.jpg.

-- 3. The 30 class tab rows map 1:1 onto the class bits and the tab numbers, so the stems
-- the Go side builds are complete: classMask is a single bit (02-tree-catalog.sql 2),
-- LOG2(classMask) + 1 is the class code of classes.go, and tabNumber is 0..2.
SELECT COUNT(*) AS class_tabs,
       COUNT(DISTINCT CONCAT(LOG2(classMask) + 1, '-', tabNumber)) AS class_tab_pairs
  FROM aowow.dbc_talenttab
 WHERE classMask <> 0;
-- research: 30 rows, 30 distinct (class, tab) pairs - every class has tabs 0, 1 and 2,
-- nothing else exists (the pet tabs have classMask = 0 and are excluded).

-- 4. Spell icons: the union of the talent rank icons and the class tab icons, lowercased
-- last path part (the equipment rule, discovery/endpoint/api/v1/equipment/02-icon.sql 4).
-- The file-system check below was run against the static tree of acore-web; every name
-- exists as images/wow/icons/large/<name>.jpg.
SELECT LOWER(SUBSTRING_INDEX(si.iconPath, CHAR(92), -1)) AS icon
  FROM aowow.dbc_spell s
  INNER JOIN aowow.dbc_spellicon si ON si.id = s.iconId
 WHERE s.id IN (SELECT spell FROM aowow.aowow_talents)
GROUP BY 1
UNION
SELECT LOWER(SUBSTRING_INDEX(si.iconPath, CHAR(92), -1))
  FROM aowow.dbc_talenttab tt
  INNER JOIN aowow.dbc_spellicon si ON si.id = tt.iconId
 WHERE tt.classMask <> 0
 GROUP BY 1;
-- research: 674 names (668 spell icons + 6 tab icons that are not spell icons). Checked on
-- 2026-12-09 against static/images/wow/icons/large: 674 names, 0 missing. The same list
-- must stay resolvable after any future reference refresh - the fixtures carry exactly
-- the icon rows of these ids (04-verify-fixtures.sql).
