-- The texts of an item and its icon: where the endpoint reads each of them (stage 9).
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/equipment/02-icon.sql
--
-- Section 1 is the reason acore_world cannot give the icon; sections 2-4 fix the aowow table
-- that does and the exact form of the icon name; sections 5-7 check the three aowow reference
-- joins the endpoint makes for text (enchantment, random suffix, set); section 8 covers the
-- localized item name, which is NOT read from aowow.

SET NAMES utf8mb4;

-- 1. acore_world keeps item display data in DBC mirrors, and on this server they are empty.
SELECT 'itemdisplayinfo_dbc' AS table_, COUNT(*) AS rows_ FROM acore_world.itemdisplayinfo_dbc
UNION ALL SELECT 'spellitemenchantment_dbc', COUNT(*) FROM acore_world.spellitemenchantment_dbc
UNION ALL SELECT 'itemrandomproperties_dbc', COUNT(*) FROM acore_world.itemrandomproperties_dbc
UNION ALL SELECT 'itemrandomsuffix_dbc', COUNT(*) FROM acore_world.itemrandomsuffix_dbc;
-- 0 rows in all four: the TrinityCore/AzerothCore DBC importer was never run here, so the
-- server itself has no icon strings and no names for enchants, random properties or sets.
-- item_template only carries the keys - displayid, itemset, the enchant ids - which is why the
-- endpoint reads their text from the aowow reference (the task allows aowow for what comes from
-- the client: icons and client-side names).

-- 2. item_template.displayid is the key of ItemDisplayInfo, which aowow keeps as dbc_itemdisplayinfo.
SELECT COUNT(*) AS templates,
       COUNT(NULLIF(t.displayid, 0)) AS with_displayid,
       COUNT(d.id) AS resolved,
       COUNT(NULLIF(d.inventoryIcon1, '')) AS with_icon
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid;
-- 46098 templates, every one with a non-zero displayid, all resolved by dbc_itemdisplayinfo,
-- 46097 with a non-empty inventoryIcon1. The exception is entry 4574 "NPC Equip 4574", a
-- deprecated NPC dummy whose display row has an empty icon; it is worn by no one.

-- 3. The icon name. Aowow's own item table keys icons by aowow_icons.id (iconId, filled on
-- 46095 of 46096 rows), but the path through displayid is complete, so the endpoint uses only
-- dbc_itemdisplayinfo.inventoryIcon1.
-- The stored case is NOT stable - most rows are upper case:
SELECT COUNT(*) AS icons,
       SUM(inventoryIcon1 <> BINARY LOWER(inventoryIcon1)) AS not_lowercase
  FROM aowow.dbc_itemdisplayinfo
 WHERE inventoryIcon1 IS NOT NULL AND inventoryIcon1 <> '';
-- 42945 non-empty icon strings, 40739 of them not lowercase (INV_Robe_02, INV_Boots_01).
-- The static site serves the files lowercased - aowow's own PHP calls strtolower() on the
-- column before building image URLs - so the endpoint normalizes with LOWER() and returns
-- lower case names in every row.
SELECT id, inventoryIcon1, LOWER(inventoryIcon1) AS returned
  FROM aowow.dbc_itemdisplayinfo
 WHERE inventoryIcon1 IS NOT NULL AND inventoryIcon1 <> ''
 ORDER BY id LIMIT 3;
-- 220 INV_Robe_02 -> inv_robe_02, 222 INV_Boots_01 -> inv_boots_01, 224 INV_Jewelry_Ring_03
-- -> inv_jewelry_ring_03. The frontend loads
-- /images/wow/icons/{tiny,small,medium,large}/<name>.jpg (tiny is .gif), so the answer carries
-- the bare lower-case name, without path and extension.

-- Icon coverage over the worn area of the whole server:
SELECT COUNT(*) AS worn_rows, COUNT(d.id) AS with_display_row,
       COUNT(NULLIF(LOWER(d.inventoryIcon1), '')) AS with_icon,
       COUNT(DISTINCT LOWER(d.inventoryIcon1)) AS distinct_icons
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
 WHERE ci.bag = 0 AND ci.slot <= 19;
-- 33434 rows, 33434 with a display row, 33434 with an icon: everything actually worn on this
-- server is drawable. (The 58 characters of the seed fixture: 919 rows, 487 entries, 322
-- distinct icons, all with an icon - 05-verify-fixtures.sql repeats this over the fixtures.)

-- 4. The icon of an item depends only on itemEntry: the same entry always answers the same
-- display row, so the frontend can cache images per entry. Entries with more than one icon:
SELECT COUNT(*) AS entries_with_two_icons
  FROM (SELECT t.entry
          FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
          INNER JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
         WHERE ci.bag = 0 AND ci.slot <= 19
         GROUP BY t.entry
        HAVING COUNT(DISTINCT LOWER(d.inventoryIcon1)) > 1) AS x;
-- 0: one entry, one icon, everywhere.

-- 5. Enchantment name: aowow_itemenchantment.id is the spellitemenchantment id stored as the
-- first token of item_instance.enchantments (01-sources.sql, section 6).
SELECT ii.guid, ii.itemEntry,
       CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) AS enchant_id,
       e.name_loc0
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN aowow.aowow_itemenchantment AS e
          ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
 WHERE ci.bag = 0 AND ci.slot <= 19
 ORDER BY ci.item DESC
 LIMIT 3;
-- 10552577 31209 3012 "+50 Attack Power and +12 Critical Strike Rating", 10552572 31155 2661
-- "+6 All Stats", 10552505 27892 368 "+12 Agility".

SELECT COUNT(*) AS enchanted_rows, COUNT(e.id) AS resolved,
       COUNT(NULLIF(e.name_loc0, '')) AS named,
       COUNT(DISTINCT CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)) AS ids
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  LEFT JOIN aowow.aowow_itemenchantment AS e
         ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
 WHERE ci.bag = 0 AND ci.slot <= 19
   AND CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) <> 0;
-- 8177 rows, 124 distinct ids, all resolved, all named: no enchanted worn item loses its
-- enchantment name.

-- 6. Random suffix name: aowow_itemrandomenchant.id is item_instance.randomPropertyId (the id
-- of the ItemRandomProperties row; the separate itemrandomsuffix mirror is empty, section 1).
SELECT COUNT(*) AS suffix_rows, COUNT(r.id) AS resolved,
       COUNT(NULLIF(r.name_loc0, '')) AS named,
       COUNT(DISTINCT ii.randomPropertyId) AS ids
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
 WHERE ci.bag = 0 AND ci.slot <= 19 AND ii.randomPropertyId <> 0;
-- 383 rows, 183 distinct ids, all resolved, all named. Over the 58 seeded characters the four
-- suffix rows are:
SELECT ii.randomPropertyId, r.name_loc0, COUNT(*) AS rows_
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
 WHERE ci.guid IN (2, 3, 9, 13, 15, 20, 24, 27, 29, 47, 57, 77, 78, 83, 96, 104, 112, 116, 131,
                   132, 137, 146, 150, 151, 157, 165, 211, 233, 264, 282, 305, 317, 327, 328,
                   330, 346, 369, 377, 381, 392, 427, 437, 468, 469, 491, 506, 1502, 1588, 1737,
                   1775, 1866, 2501, 2503, 2504, 2505, 2506, 2507, 2508)
   AND ci.bag = 0 AND ci.slot <= 19 AND ii.randomPropertyId <> 0
 GROUP BY ii.randomPropertyId, r.name_loc0;
-- 847 'of the Eagle', 1185 'of the Bear', 1194 'of the Bear', 1607 'of Defense', one row each.
-- The name is the suffix ("of the Eagle"); the endpoint returns id and name as fields and does
-- not compose item names - how the client folds the suffix into the name (color, word order) is
-- the frontend's business, and the acore name column already carries the unsuffixed base.

-- 7. Set name: aowow_itemset.id is item_template.itemset.
SELECT COUNT(*) AS templates_with_set, COUNT(s.id) AS resolved
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
 WHERE t.itemset > 0;
-- 4480 templates with a set id, all 4480 resolved. Over the worn area the join answers 1166
-- rows over 75 distinct sets (01-sources.sql section 8). Sample names:
SELECT t.itemset, s.name_loc0
  FROM aowow.aowow_itemset AS s
  INNER JOIN acore_world.item_template AS t ON t.itemset = s.id
 WHERE s.id IN (41, 65, 81)
 GROUP BY t.itemset, s.name_loc0;
-- 41 Dal'Rend's Arms, 65 Spider's Kiss, 81 The Postmaster.

-- 8. Localization of the four texts: the item name is server-side and localized, the three
-- aowow names are not.
-- The name comes from acore_world.item_template_locale, one row per (entry, locale), and there
-- are NO enUS rows - enUS is the base item_template.name column:
SELECT locale, COUNT(*) AS rows_
  FROM acore_world.item_template_locale
 GROUP BY locale
 ORDER BY locale;
-- deDE 41794, esES 43098, esMX 43022, frFR 42544, koKR 43397, ruRU 43258, zhCN 42640, zhTW
-- 42917 - eight locales, no enUS among them, counts slightly different per locale.
-- Over the 919 worn rows of the 58 seeded characters: 919 rows answer a non-empty ruRU Name,
-- all 487 distinct entries have a ruRU row, and the same query with locale = 'enUS' resolves
-- nothing - which is why the endpoint writes COALESCE(NULLIF(l.Name, ''), t.name).
-- The pair, in the order the endpoint returns rows:
SELECT t.entry, t.name AS name_enus, l.Name AS name_ruru
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry AND l.locale = 'ruRU'
 WHERE ci.guid = 2507 AND ci.bag = 0 AND ci.slot <= 19
 ORDER BY ci.slot
 LIMIT 4;
-- 4724 Humbert's Helm / Шлем Гумберта, 30419 Brilliant Necklace / Сверкающее ожерелье, 4833
-- Glorious Shoulders / Славные наплечники, 24143 Initiate's Shirt / Рубашка новичка гильдии.
-- (Across the whole seed fixture the pair reaches, for example, 37849 Planetary Helm / Покров
-- Вселенной: translated names cover high-end items too.)
--
-- The aowow reference stores translations as name_loc0/2/3/4/6/8 columns inside each table
-- (the schema has no separate localization tables at all), and for the three tables the endpoint
-- reads those columns are empty:
SELECT (SELECT COUNT(NULLIF(name_loc2, '')) FROM aowow.aowow_itemenchantment) AS ench_loc2,
       (SELECT COUNT(NULLIF(name_loc3, '')) FROM aowow.aowow_itemenchantment) AS ench_loc3,
       (SELECT COUNT(NULLIF(name_loc8, '')) FROM aowow.aowow_itemenchantment) AS ench_loc8,
       (SELECT COUNT(NULLIF(name_loc2, '')) FROM aowow.aowow_itemrandomenchant) AS suffix_loc2,
       (SELECT COUNT(NULLIF(name_loc2, '')) FROM aowow.aowow_itemset) AS set_loc2,
       (SELECT COUNT(name_loc0) FROM aowow.aowow_itemenchantment) AS ench_loc0,
       (SELECT COUNT(name_loc0) FROM aowow.aowow_itemrandomenchant) AS suffix_loc0,
       (SELECT COUNT(name_loc0) FROM aowow.aowow_itemset) AS set_loc0;
-- 0 in every *_loc2/3/8 column, while name_loc0 is filled on all 2656 / 2107 / 793 rows: the
-- localized strings were never imported into this aowow database. So enchantment, suffix and
-- set names are English in every locale while the item name is translated - a data gap of the
-- reference, not a code decision, and it is recorded in the Known data gaps of openapi.yaml.
