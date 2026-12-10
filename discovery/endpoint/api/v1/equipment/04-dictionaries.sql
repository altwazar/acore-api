-- The dictionaries the endpoint returns: the numbering of equipment slots, inventory types and
-- the small coded vocabularies, each pinned down by what the server data actually contains
-- (stage 9).
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/equipment/04-dictionaries.sql
--
-- The labels are constants of the client reference, aowow/includes/defines.php:
-- INVTYPE_* at lines 961-989, ITEM_MOD_* at 1493-1544, ITEM_CLASS_*/ITEM_SUBCLASS_* at
-- 1009-1124, ITEM_QUALITY_* at 1211-1218; the slot numbering is the engine's EQUIPMENT_SLOT_*
-- order, confirmed against the data in 01-sources.sql section 2.

SET NAMES utf8mb4;

-- 1. Equipment slots, 0..19 (the worn area), with the type of item each one takes. The left
-- column is the dictionary the frontend renders; the right side is measured - every slot holds
-- exactly the INVTYPE_* codes listed:
SELECT x.slot,
       GROUP_CONCAT(CONCAT(x.inv_type, ' (', x.rows_, ')') ORDER BY x.inv_type SEPARATOR ', ') AS inv_types_seen
  FROM (SELECT ci.slot, t.InventoryType AS inv_type, COUNT(*) AS rows_
          FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19
         GROUP BY ci.slot, t.InventoryType) AS x
 GROUP BY x.slot
 ORDER BY x.slot;
--  0: 1              10: 11             15: 13,17,21
--  1: 2              11: 11             16: 13,14,17,22,23
--  2: 3              12: 12             17: 15,25,26,28
--  3: 4              13: 12             18: 19
--  4: 5,20           14: 16             19: 18
--  5: 6              (the query stops at 19: slots 20..22 hold the three other bags - real
--  6: 7               rows, but beyond the engine's EQUIPMENT_SLOT_END, 01-sources.sql §2)
--  7: 8
--  8: 9
--  9: 10
-- Slot 16 also answers 17 (9 rows: a two-hander parked in the off-hand column) and 22
-- (6 rows: INVTYPE_WEAPONOFFHAND), and slot 17 holds relics (type 28) for the classes that
-- use them; the dictionary of slots names the slots, not the item types.
-- The names of the slots (EQUIPMENT_SLOT_* order of the engine, matches the pairs above):
--   0 Head, 1 Neck, 2 Shoulder, 3 Body (shirt), 4 Chest, 5 Waist, 6 Legs, 7 Feet, 8 Wrist,
--   9 Hands, 10 Finger 1, 11 Finger 2, 12 Trinket 1, 13 Trinket 2, 14 Back (cloak),
--   15 Main hand, 16 Off hand, 17 Ranged, 18 Tabard, 19 Bag 1.
-- Note the slot names and the INVTYPE names are different vocabularies: slot 14 is Back and
-- the cloak's inventory type is 16 (INVTYPE_CLOAK); the catalog endpoints expose both, keyed by
-- their own code.

-- 2. Inventory types over all templates - which of INVTYPE_* (0..28) the server's items use:
SELECT InventoryType, COUNT(*) AS templates
  FROM acore_world.item_template
 GROUP BY InventoryType
 ORDER BY InventoryType;
-- 0: 15528 (INVTYPE_NON_EQUIP), 1: 2351, 2: 891, 3: 2228, 4: 123, 5: 2025, 6: 1878, 7: 2527,
-- 8: 2000, 9: 1742, 10: 2398, 11: 1249, 12: 782, 13: 2231, 14: 688, 15: 305, 16: 1075,
-- 17: 2261, 18: 181, 19: 87, 20: 825, 21: 769, 22: 199, 23: 526, 24: 73, 25: 133, 26: 762,
-- 28: 261. Only 27 (INVTYPE_QUIVER) has no templates, and nothing above 28 exists.
-- Labels per defines.php: 0 NonEquip, 1 Head, 2 Neck, 3 Shoulder, 4 Body, 5 Chest, 6 Waist,
-- 7 Legs, 8 Feet, 9 Wrist, 10 Hands, 11 Finger, 12 Trinket, 13 OneHandedWeapon, 14 Shield,
-- 15 Ranged, 16 Cloak, 17 TwoHandedWeapon, 18 Bag, 19 Tabard, 20 Chest (robe),
-- 21 WeaponMainhand, 22 WeaponOffhand, 23 Holdable, 24 Ammo, 25 Thrown, 26 RangedRight
-- (bows/guns/crossbows - the "gun" slot of the old UI folded into Ranged today), 27 Quiver,
-- 28 Relic.

-- 3. Stat types: the measured set is a subset of the ITEM_MOD_* numbering (03-stats.sql,
-- section 1); the dictionary in internal/catalog carries all defined ids, 0 is reserved for
-- "pair empty". The holes (2, 8..11) are not defined by the engine and never appear in data,
-- so the dictionary is a map, not a dense array.

-- 4. Quality: measured 0..7 over templates (03-stats.sql section 4); ITEM_QUALITY_* numbering:
-- 0 Junk, 1 Common, 2 Uncommon, 3 Rare, 4 Epic, 5 Legendary, 6 Artifact, 7 Heirloom.

-- 5. Socket colors: measured masks are exactly 1,2,4,8,14 (03-stats.sql section 5). The mask
-- is 1 << colorId with colorId 0 Meta, 1 Red, 2 Yellow, 3 Blue (aowow Util::mask2bits +
-- Lang item 'socket' array); 14 (Red|Yellow|Blue) is printed as "Prismatic Socket". The
-- dictionary maps 1 -> Meta, 2 -> Red, 4 -> Yellow, 8 -> Blue, 14 -> Prismatic.

-- 6. Damage types: measured 0..6 (03-stats.sql section 2). SPELL_SCHOOL_* numbering:
-- 0 Physical, 1 Holy, 2 Fire, 3 Nature, 4 Frost, 5 Shadow, 6 Arcane.

-- 7. Item class/subclass: the vocabulary over all templates:
SELECT t.class, GROUP_CONCAT(DISTINCT t.subclass ORDER BY t.subclass) AS subclasses,
       COUNT(*) AS templates
  FROM acore_world.item_template AS t
 GROUP BY t.class
 ORDER BY t.class;
-- 0: 0..8 consumables (2413), 1: 0..8 containers (149), 2: 0..8,10,11,13..20 weapons (6651),
-- 3: 0..8 gems (677), 4: 0..4,6..10 armor (23578), 5: 0 (6), 6: 2,3 (74), 7: 0..15 trade
-- goods (934), 8: 0 (1), 9: 0..10 recipes (3066), 10: 0,7 (25), 11: 2,3 quivers (34),
-- 12: 0,3,8 quest (5166), 13: 0,1 keys (129), 15: 0..5,12 miscellaneous (2831),
-- 16: 1..9,11 glyphs (364); no class 14.
-- The worn subset is in 03-stats.sql section 6; the dictionary keys are ITEM_CLASS_* and the
-- per-class ITEM_SUBCLASS_* lists of defines.php.

-- 8. Locale columns of the aowow reference tables: they exist in the structure but carry no
-- data (02-icon.sql section 8 measures the emptiness; this query shows the columns are really
-- there, so the gap is data, not schema):
SELECT table_name, column_name
  FROM information_schema.columns
 WHERE table_schema = 'aowow'
   AND table_name IN ('aowow_itemenchantment', 'aowow_itemrandomenchant', 'aowow_itemset')
   AND column_name IN ('name_loc0', 'name_loc2', 'name_loc3', 'name_loc4', 'name_loc6', 'name_loc8')
 ORDER BY table_name, column_name;
-- Six columns per table; every *_loc0 filled (2656/2107/793 rows), every other column empty -
-- so enchantment, suffix and set names are returned from name_loc0 in every locale, while the
-- item name localizes through acore_world.item_template_locale (the server's own data).

-- 9. The locale codes themselves are the same allowlist the rest of the API uses
-- (internal/catalog.Locales: enUS deDE esES esMX frFR koKR ruRU zhCN zhTW); acore_world
-- item_template_locale covers all eight non-enUS locales (02-icon.sql section 8 counts each).
