-- Locale coverage of the aowow reference schema (the other half of the locale rule:
-- text and its localization come from one source, so aowow texts localize through
-- aowow's own loc columns, not through the acore_* *_locale tables).
--
-- The file measures three things on the research database: the loc column set aowow
-- actually ships, which locale those columns are (the suffix numbering is not the
-- client's), and how much of it carries real translations today. The answer decides
-- the mechanism laid in catalog.AowowLocIndex + ELT(...)/COALESCE in the queries:
-- a column selection with a loc0 fallback. It runs on the research database; the
-- numbers in the comments are the research database.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. aowow localizes with per-column variants, suffix set {0,2,3,4,6,8} in all 52
-- tables that carry loc columns (name_loc*, description_loc*, details_loc*, ...).
-- The client's locale indices are 0=enUS 1=koKR 2=frFR 3=deDE 4=zhCN 5=zhTW 6=esES
-- 7=esMX 8=ruRU, and aowow keeps only the six languages of its own sites: the
-- suffixes 1 (koKR), 5 (zhTW) and 7 (esMX) do not exist anywhere in the schema.
SELECT COUNT(DISTINCT table_name) AS tables_with_loc_columns
  FROM information_schema.columns
 WHERE table_schema = 'aowow' AND column_name REGEXP '_loc[0-9]+$';
-- research: 52.

-- 2. The suffix IS the client index - proven on a quest whose six titles are readable:
SELECT id, name_loc0, name_loc2, name_loc3, name_loc4, name_loc6, name_loc8
  FROM aowow.aowow_quests WHERE id = 1000;
-- research: "The New Frontier" / "La nouvelle frontière" (fr) / "Die neue Grenze" (de)
-- / zhCN / "La nueva frontera" (esES) / "Новое пограничье" (ru). So the fixed ELT list
-- name_loc0, name_loc2, name_loc3, name_loc4, name_loc6, name_loc8 maps to
-- enUS, frFR, deDE, zhCN, esES, ruRU - catalog.AowowLocIndex returns the 1-based
-- POSITION inside that list, koKR/zhTW/esMX have no column and get position 1.

-- 3. What the API-read aowow tables carry today. A "differs" count of 0 means every
-- filled localized cell is a byte-for-byte copy of loc0 or empty - selecting the
-- column cannot change the answer yet.
SELECT COUNT(*) AS dbc_spell_rows FROM aowow.dbc_spell;
SELECT COUNT(*) AS dbc_spell_loc_differs FROM aowow.dbc_spell
 WHERE (name_loc2 IS NOT NULL AND name_loc2 <> '' AND name_loc2 <> name_loc0)
    OR (name_loc4 IS NOT NULL AND name_loc4 <> '' AND name_loc4 <> name_loc0)
    OR (name_loc8 IS NOT NULL AND name_loc8 <> '' AND name_loc8 <> name_loc0)
    OR (description_loc2 IS NOT NULL AND description_loc2 <> '' AND description_loc2 <> description_loc0)
    OR (description_loc8 IS NOT NULL AND description_loc8 <> '' AND description_loc8 <> description_loc0);
-- research: 49839 rows, 0 differ (all loc cells of all 49839 spells are empty; the
-- talent name/description the endpoints read come from these columns).

SELECT COUNT(*) AS dbc_talenttab_rows FROM aowow.dbc_talenttab;
SELECT COUNT(*) AS dbc_talenttab_loc_filled FROM aowow.dbc_talenttab
 WHERE (name_loc2 IS NOT NULL AND name_loc2 <> '')
    OR (name_loc8 IS NOT NULL AND name_loc8 <> '');
-- research: 33 rows, 0 filled - every tree name cell is NULL.

SELECT COUNT(*) AS itemenchant_loc_differs FROM aowow.aowow_itemenchantment
 WHERE (name_loc2 IS NOT NULL AND name_loc2 <> '' AND name_loc2 <> name_loc0)
    OR (name_loc8 IS NOT NULL AND name_loc8 <> '' AND name_loc8 <> name_loc0);
SELECT COUNT(*) AS itemrandomenchant_loc_differs FROM aowow.aowow_itemrandomenchant
 WHERE (name_loc2 IS NOT NULL AND name_loc2 <> '' AND name_loc2 <> name_loc0)
    OR (name_loc8 IS NOT NULL AND name_loc8 <> '' AND name_loc8 <> name_loc0);
SELECT COUNT(*) AS itemset_loc_differs FROM aowow.aowow_itemset
 WHERE (name_loc2 IS NOT NULL AND name_loc2 <> '' AND name_loc2 <> name_loc0)
    OR (bonusText_loc8 IS NOT NULL AND bonusText_loc8 <> '' AND bonusText_loc8 <> bonusText_loc0);
-- research: 0 / 0 / 0 (enchantment, suffix, set names and set bonus texts).

-- The site table aowow_spell (spell descriptions edited on aowow itself, not the
-- API's source) shows the same state: translations exist only as copies.
SELECT COUNT(*) AS aowow_spell_loc8_filled FROM aowow.aowow_spell
 WHERE name_loc8 IS NOT NULL AND name_loc8 <> '';
SELECT COUNT(*) AS aowow_spell_loc8_differs FROM aowow.aowow_spell
 WHERE name_loc8 IS NOT NULL AND name_loc8 <> '' AND name_loc8 <> name_loc0;
-- research: 4655 filled, 0 differ from loc0.

-- 4. The contrast that keeps the two halves of the rule apart: the acore_* *_locale
-- tables ARE rich on this server, so item names localize through item_template_locale
-- (already implemented) while every aowow text answers loc0 through the fallback.
SELECT COUNT(*) AS item_template_locale_rows FROM acore_world.item_template_locale;
SELECT COUNT(*) AS quest_template_locale_rows FROM acore_world.quest_template_locale;
SELECT COUNT(*) AS creature_template_locale_rows FROM acore_world.creature_template_locale;
-- research: 342670 / 70715 / 198335.

-- 5. Consequence for the code, as laid in catalog.AowowLocIndex and the queries
-- (db/queries/talents, db/queries/talenttrees, db/queries/equipment):
--   locale -> loc column: enUS loc0, frFR loc2, deDE loc3, zhCN loc4, esES loc6,
--   ruRU loc8; koKR, esMX, zhTW -> loc0 (no column exists).
--   SQL: COALESCE(NULLIF(ELT(?, name_loc0, name_loc2, name_loc3, name_loc4,
--   name_loc6, name_loc8), ''), name_loc0) - an empty or NULL localized cell falls
--   back to loc0, the same shape item_template_locale's LEFT JOIN + COALESCE/NULLIF
--   uses on the acore side. Today every aowow answer is the loc0 text for every
--   locale; when translations are imported, the selection starts working by itself.
