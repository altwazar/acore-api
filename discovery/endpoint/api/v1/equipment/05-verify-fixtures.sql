-- Equipment fixtures of testdata/seed - checks over the test database (stage 9).
--
-- Runs against the test database (the read only user is enough):
--
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/equipment/05-verify-fixtures.sql
--
-- The fixtures are 16-character-inventory.sql .. 23-aowow-itemset.sql of scripts/make-seed.sh:
-- the worn area (bag = 0 and slot <= 19) of the 58 manifest characters and its closure - the
-- item instances, the templates (column subset), all eight localized name locales, and the
-- aowow icons, enchantments, suffixes and sets those rows use. Every statement also runs on
-- the research database, but the expected numbers in the comments are the fixtures.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Size of the equipment fixtures. Expected on the test database:
--      character_inventory 919 (worn rows of all 58 characters), item_instance 919,
--      item_template 487 (distinct entries), item_template_locale 3896 (487 x 8 locales),
--      dbc_itemdisplayinfo 452 (displayids), aowow_itemenchantment 91 (73 instance
--      enchantments + 68 socket bonuses, deduplicated to 91), aowow_itemrandomenchant 4,
--      aowow_itemset 12
SELECT 'character_inventory' AS fixture_table, COUNT(*) AS rows_loaded FROM acore_characters.character_inventory
UNION ALL SELECT 'item_instance', COUNT(*) FROM acore_characters.item_instance
UNION ALL SELECT 'item_template', COUNT(*) FROM acore_world.item_template
UNION ALL SELECT 'item_template_locale', COUNT(*) FROM acore_world.item_template_locale
UNION ALL SELECT 'dbc_itemdisplayinfo', COUNT(*) FROM aowow.dbc_itemdisplayinfo
UNION ALL SELECT 'aowow_itemenchantment', COUNT(*) FROM aowow.aowow_itemenchantment
UNION ALL SELECT 'aowow_itemrandomenchant', COUNT(*) FROM aowow.aowow_itemrandomenchant
UNION ALL SELECT 'aowow_itemset', COUNT(*) FROM aowow.aowow_itemset;

-- 2. Referential integrity of the closure. Every count must be 0. These are the joins of
--    the endpoint query: a worn row that loses its instance or template drops out of the
--    answer entirely (INNER JOINs), and an unresolved icon/enchantment/suffix/set would
--    show as an item without that text, which the fixtures must not contain.
SELECT 'worn row without item_instance' AS check_name, COUNT(*) AS bad
  FROM acore_characters.character_inventory AS ci
  LEFT JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19 AND ii.guid IS NULL
UNION ALL
SELECT 'instance without item_template', COUNT(*)
  FROM acore_characters.item_instance AS ii
  LEFT JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory WHERE bag = 0 AND slot <= 19)
   AND t.entry IS NULL
UNION ALL
SELECT 'template without icon', COUNT(*)
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
 WHERE t.entry IN (SELECT ii.itemEntry FROM acore_characters.item_instance ii
                     WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory
                                        WHERE bag = 0 AND slot <= 19))
   AND LOWER(COALESCE(d.inventoryIcon1, '')) = ''
UNION ALL
SELECT 'instance enchantment unresolved', COUNT(*)
  FROM acore_characters.item_instance AS ii
  LEFT JOIN aowow.aowow_itemenchantment AS e
         ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
 WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory WHERE bag = 0 AND slot <= 19)
   AND CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) != 0 AND e.id IS NULL
UNION ALL
SELECT 'socket bonus unresolved', COUNT(*)
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.aowow_itemenchantment AS sb ON sb.id = t.socketBonus
 WHERE t.socketBonus != 0 AND sb.id IS NULL
   AND t.entry IN (SELECT ii.itemEntry FROM acore_characters.item_instance ii
                     WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory
                                        WHERE bag = 0 AND slot <= 19))
UNION ALL
SELECT 'random suffix unresolved', COUNT(*)
  FROM acore_characters.item_instance AS ii
  LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
 WHERE ii.randomPropertyId != 0 AND r.id IS NULL
   AND ii.guid IN (SELECT item FROM acore_characters.character_inventory WHERE bag = 0 AND slot <= 19)
UNION ALL
SELECT 'item set unresolved', COUNT(*)
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
 WHERE t.itemset != 0 AND s.id IS NULL
   AND t.entry IN (SELECT ii.itemEntry FROM acore_characters.item_instance ii
                     WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory
                                        WHERE bag = 0 AND slot <= 19))
UNION ALL
SELECT 'entry without ruRU name', COUNT(*)
  FROM acore_world.item_template AS t
  LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry AND l.locale = 'ruRU'
 WHERE t.entry IN (SELECT ii.itemEntry FROM acore_characters.item_instance ii
                     WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory
                                        WHERE bag = 0 AND slot <= 19))
   AND NULLIF(l.Name, '') IS NULL
UNION ALL
SELECT 'entry without any locale row', COUNT(*)
  FROM acore_world.item_template AS t
  LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry
 WHERE t.entry IN (SELECT ii.itemEntry FROM acore_characters.item_instance ii
                     WHERE ii.guid IN (SELECT item FROM acore_characters.character_inventory
                                        WHERE bag = 0 AND slot <= 19))
   AND l.ID IS NULL;

-- 3. Shape of the fixture worn area. All 58 characters wear something. Expected:
--      characters_with_gear 58
SELECT COUNT(DISTINCT ci.guid) AS characters_with_gear
  FROM acore_characters.character_inventory AS ci
 WHERE ci.bag = 0 AND ci.slot <= 19;

-- 4. Field coverage of the 919 worn rows - which response fields the fixtures can show.
--    Expected: weapons (first damage group) 92, socketed items 60, socket bonuses 58,
--    items in a set 32, suffixed instances 4, enchanted instances 328.
--    The second damage group is 0: none of the 487 worn templates carries one (the live
--    server has 24 such templates in the whole item_template, none worn here), so the
--    fixtures cannot show the shape and the unit test of internal/equipment covers it.
SELECT SUM(t.dmg_min1 != 0 OR t.dmg_max1 != 0)  AS weapons_g1,
       SUM(t.dmg_min2 != 0 OR t.dmg_max2 != 0)  AS weapons_g2,
       SUM(t.socketColor_1 != 0)                AS socketed,
       SUM(t.socketBonus != 0)                  AS socket_bonuses,
       SUM(t.itemset != 0)                      AS in_set,
       SUM(ii.randomPropertyId != 0)            AS suffixed,
       SUM(CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) != 0) AS enchanted
  FROM acore_characters.character_inventory AS ci
  JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19;

-- 5. Characters for integration probes: 2507 Keles is the by-name sample of the card tests
--    (17 worn rows, one suffix "of the Bear" x2 and applied enchantments, no sockets);
--    469 Elrothos carries 7 items of a set with 11 enchanted; 47 Adnin shows 5 socketed
--    items with socket bonuses. Expected (worn, set, socketed, bonus, enchanted, suffix):
--      2507 Keles      17  0 0 0 2 2
--      469 Elrothos    18  7 1 1 11 0
--      47 Adnin        18  0 5 5 9 0
SELECT c.guid, c.name, COUNT(*) AS worn,
       SUM(t.itemset != 0) AS set_items,
       SUM(t.socketColor_1 != 0 OR t.socketColor_2 != 0 OR t.socketColor_3 != 0) AS socketed,
       SUM(t.socketBonus != 0) AS socket_bonus,
       SUM(CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) != 0) AS enchanted,
       SUM(ii.randomPropertyId != 0) AS suffixed
  FROM acore_characters.character_inventory AS ci
  JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  JOIN acore_characters.characters AS c ON c.guid = ci.guid
 WHERE ci.bag = 0 AND ci.slot <= 19 AND c.guid IN (2507, 469, 47)
 GROUP BY c.guid, c.name
 ORDER BY c.guid;

-- 6. The endpoint query itself against the fixtures (the shape of ListEquipmentByGuid in
--    db/queries/equipment/equipment.sql, locale ruRU, guid 2507). Expected: 17 rows by
--    slot; slot 0 is entry 4724 "Шлем Гумберта" icon inv_helmet_20; slot 5 carries the
--    suffix 1194 "of the Bear"; slot 4 carries the applied enchantment 254 "+25 Health";
--    the bag in slot 19 (entry 41600 "Ледовая сумка") has no durability pair.
SELECT ci.slot, ci.item AS item_guid, ii.itemEntry,
       COALESCE(NULLIF(l.Name, ''), t.name)           AS name,
       t.Quality                                      AS quality,
       LOWER(COALESCE(d.inventoryIcon1, ''))          AS icon,
       t.ItemLevel                                    AS item_level,
       ii.durability, t.MaxDurability                 AS max_durability,
       t.armor, t.block, t.delay, t.ContainerSlots    AS container_slots,
       t.dmg_min1, t.dmg_max1, t.dmg_type1,
       t.stat_type1, t.stat_value1,
       t.socketColor_1, t.socketColor_2, t.socketColor_3,
       t.socketBonus, sb.name_loc0                    AS socket_bonus_name,
       CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) AS enchant_id,
       e.name_loc0                                    AS enchant_name,
       ii.randomPropertyId, r.name_loc0               AS prop_name,
       t.itemset, s.name_loc0                         AS set_name,
       t.`class`, t.subclass
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry AND l.locale = 'ruRU'
  LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
  LEFT JOIN aowow.aowow_itemenchantment AS e
         ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
  LEFT JOIN aowow.aowow_itemenchantment AS sb ON sb.id = t.socketBonus
  LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
  LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
 WHERE ci.guid = 2507 AND ci.bag = 0 AND ci.slot <= 19
 ORDER BY ci.slot;
