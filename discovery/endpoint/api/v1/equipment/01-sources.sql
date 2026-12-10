-- GET /api/v1/characters/{id}/equipment and .../by-name/{name}/equipment - which rows are
-- the equipment of a character and which columns carry its data (stage 9).
--
-- The file runs on both the research database and the test database (the schema names are
-- the same there); the counts quoted below are the research database, the fixture numbers
-- are in 05-verify-fixtures.sql.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/equipment/01-sources.sql
--
-- The statements use PREPARE + EXECUTE ... USING on purpose: the text matches what sqlc
-- takes from db/queries/equipment/equipment.sql (parameters `?`), and EXECUTE supplies the
-- parameter values, so the query runs exactly as the Go code will run it.

SET NAMES utf8mb4;

-- 1. What "equipped" means in character_inventory.
-- The table stores every item a character owns - worn gear, the contents of the backpack, the
-- bank - addressed by (bag, slot). bag is not a bag index for worn gear: it is the guid of the
-- container that holds the item, and 0 means "carried by the character". slot is the engine's
-- EQUIPMENT_SLOT_* numbering while bag = 0 and slot <= 19, and a cell number everywhere else.
PREPARE inventory_shape FROM
  'SELECT (ci.bag = 0) AS worn_area, COUNT(*) AS rows_,
          MIN(ci.slot) AS min_slot, MAX(ci.slot) AS max_slot,
          COUNT(DISTINCT ci.bag) AS containers
     FROM acore_characters.character_inventory AS ci
    WHERE ci.guid = ?
    GROUP BY (ci.bag = 0)
    ORDER BY (ci.bag = 0)';
SET @g_keles = 2507;
EXECUTE inventory_shape USING @g_keles;
-- worn_area = 1: 70 rows, slots 0..72, one container (bag = 0 itself) - the 17 worn slots, the
-- three other bag slots and the cells those bags offer; worn_area = 0: 182 rows over nine
-- containers, slots 0..21, the contents of the bags he wears.

-- Across the whole roster the same split: bag = 0 is the character and their worn area, every
-- other bag value is an item guid of a container.
SELECT (bag = 0) AS worn_area, COUNT(*) AS rows_, COUNT(DISTINCT guid) AS chars,
       MIN(slot) AS min_slot, MAX(slot) AS max_slot
  FROM acore_characters.character_inventory
 GROUP BY (bag = 0);
-- bag = 0: 65368 rows over 2507 characters, slots 0..95. Other bags: 2141 rows over 284
-- characters, slots 0..23 - the contents of a bag, which this endpoint does not read.

-- 2. The slot numbering of the worn area, measured against the item type standing in it.
-- The predicate below is the one the endpoint uses: bag = 0 AND slot <= 19.
PREPARE worn_slots FROM
  'SELECT ci.slot, COUNT(*) AS rows_,
          COUNT(DISTINCT t.InventoryType) AS inv_types,
          GROUP_CONCAT(DISTINCT t.InventoryType ORDER BY t.InventoryType) AS inv_type_codes
     FROM acore_characters.character_inventory AS ci
     INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
     INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
    WHERE ci.guid = ? AND ci.bag = 0 AND ci.slot <= 19
    GROUP BY ci.slot
    ORDER BY ci.slot';
EXECUTE worn_slots USING @g_keles;
-- 17 slots for Keles, one item each, and every slot holds the type its name says: 0 -> 1,
-- 1 -> 2, 2 -> 3, 3 -> 4, 4 -> 5, 5 -> 6, 6 -> 7, 7 -> 8, 8 -> 9, 9 -> 10, 10 and 11 -> 11,
-- 14 -> 16, 15 -> 13, 16 -> 14, 18 -> 19, 19 -> 18.

-- Across the whole roster, which item types stand in which slot. Only pairs with more than 50
-- rows are listed, so the shape of the numbering is visible without the noise of single slips:
SELECT x.slot, GROUP_CONCAT(CONCAT(x.inv_type, '=', x.rows_) ORDER BY x.inv_type SEPARATOR ' ') AS types
  FROM (SELECT ci.slot, t.InventoryType AS inv_type, COUNT(*) AS rows_
          FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19
         GROUP BY ci.slot, t.InventoryType
        HAVING rows_ > 50) AS x
 GROUP BY x.slot
 ORDER BY x.slot;
--  0: 1 (head)                11: 11 (finger)
--  1: 2 (neck)                12: 12 (trinket)
--  2: 3 (shoulder)            13: 12 (trinket)
--  3: 4 (shirt)               14: 16 (cloak)
--  4: 5 (chest), 20 (robe)    15: 13 (one-hand), 17 (two-hand), 21 (main hand)
--  5: 6 (waist)               16: 13, 14 (shield), 23 (holdable)
--  6: 7 (legs)                17: 15 (ranged), 25 (thrown), 26 (ranged right), 28 (relic)
--  7: 8 (feet)                18: 19 (tabard)
--  8: 9 (wrist)               19: 18 (bag)
--  9: 10 (hand)
-- 10: 11 (finger)
--
-- That is the engine's EQUIPMENT_SLOT_* order: BACK is 14, MAINHAND 15, OFFHAND 16, RANGED 17,
-- TABARD 18 and BAG1 19 - so the cloak sits in slot 14, not 17, and the tabard in 18, not 19.
-- Slot 15 also answers the two-handed type 17 because a character can carry a two-handed weapon
-- and an off-hand item at once in the database: the engine does not clear the second slot when
-- a two-hander is equipped. Slot 16 answers one-hand weapons too (a weapon held in the off hand).
--
-- Above 19 the same bag = 0 stops being gear: 19..22 are the four bag slots, the cells of those
-- bags follow at 23..72, and the bank bins of a character are at 86..95.
SELECT ci.slot, COUNT(*) AS rows_
  FROM acore_characters.character_inventory AS ci
 WHERE ci.bag = 0 AND ci.slot > 19
 GROUP BY ci.slot
 ORDER BY ci.slot;
-- 20..22 (the three other bag slots, 2055 rows each), 23..72 (the cells of the worn bags, from
-- 2487 rows at 23 down to 1 at 72), 86..95 (the bank, ~650 rows per bin, 7 in the last). 73..85
-- have no rows at all. So `slot <= 19` is the whole worn area and nothing else.

-- 3. One row per worn item: the join that answers the endpoint.
-- character_inventory only holds (guid, bag, slot, item); the item itself is item_instance (an
-- instance: guid, entry, durability, enchantments, randomPropertyId), and the static
-- description of the item - name, quality, stats, sockets, icon key - is item_template in
-- acore_world, looked up by itemEntry.
PREPARE equipment_one FROM
  'SELECT ci.slot, ci.item AS item_guid, ii.itemEntry, t.name, t.Quality AS quality,
          t.InventoryType AS inv_type, t.ItemLevel AS item_level, t.RequiredLevel AS req_level,
          ii.durability, t.MaxDurability AS max_durability
     FROM acore_characters.character_inventory AS ci
     INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
     INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
    WHERE ci.guid = ? AND ci.bag = 0 AND ci.slot <= 19
    ORDER BY ci.slot';
EXECUTE equipment_one USING @g_keles;

EXPLAIN FORMAT = TREE
SELECT ci.slot, ci.item, ii.itemEntry, t.name
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.guid = 2507 AND ci.bag = 0 AND ci.slot <= 19;
-- character_inventory is read through the UNIQUE index guid (guid, bag, slot): a covering index
-- range scan for 17 rows, then item_instance by PRIMARY (ci.item), then item_template by
-- PRIMARY (ii.itemEntry). cost=20.7 rows=17, no table scan and no filesort.

-- 4. The endpoint query with everything it reads (02 and 03 explain the text and icon joins).
-- The locale of the name is a parameter: item_template_locale has no enUS rows (the enUS text
-- is the base column), so for enUS the LEFT JOIN finds nothing and COALESCE answers t.name.
-- The reference is joined twice as an enchantment table: e for the enchantment applied to the
-- instance (first group of enchantments), sb for the socket bonus text of the template - the
-- socketBonus column of item_template is a spellitemenchantment id too (03-stats.sql section 5).
PREPARE equipment_full FROM
  'SELECT ci.slot, ci.item AS item_guid, ii.itemEntry,
          COALESCE(NULLIF(l.Name, ''''), t.name) AS name,
          t.Quality AS quality, t.InventoryType AS inv_type,
          LOWER(COALESCE(d.inventoryIcon1, '''')) AS icon,
          t.ItemLevel AS item_level, t.RequiredLevel AS req_level,
          ii.durability, t.MaxDurability AS max_durability,
          t.armor, t.block, t.dmg_min1, t.dmg_max1, t.dmg_type1,
          t.dmg_min2, t.dmg_max2, t.dmg_type2, t.delay, t.ContainerSlots AS container_slots,
          t.stat_type1, t.stat_value1, t.stat_type2, t.stat_value2, t.stat_type3, t.stat_value3,
          t.stat_type4, t.stat_value4, t.stat_type5, t.stat_value5, t.stat_type6, t.stat_value6,
          t.stat_type7, t.stat_value7, t.stat_type8, t.stat_value8, t.stat_type9, t.stat_value9,
          t.stat_type10, t.stat_value10,
          t.socketColor_1, t.socketColor_2, t.socketColor_3, t.socketBonus,
          sb.name_loc0 AS socket_bonus_name,
          CAST(SUBSTRING_INDEX(ii.enchantments, '' '', 1) AS SIGNED) AS enchant_id,
          e.name_loc0 AS enchant_name,
          ii.randomPropertyId, r.name_loc0 AS prop_name,
          t.itemset, s.name_loc0 AS set_name, t.`class`, t.subclass
     FROM acore_characters.character_inventory AS ci
     INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
     INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
     LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry AND l.locale = ?
     LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
     LEFT JOIN aowow.aowow_itemenchantment AS e
            ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, '' '', 1) AS SIGNED)
     LEFT JOIN aowow.aowow_itemenchantment AS sb ON sb.id = t.socketBonus
     LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
     LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
    WHERE ci.guid = ? AND ci.bag = 0 AND ci.slot <= 19
    ORDER BY ci.slot';
SET @loc_ruru = 'ruRU', @loc_enus = 'enUS';
EXECUTE equipment_full USING @loc_ruru, @g_keles;
EXECUTE equipment_full USING @loc_enus, @g_keles;
-- The same 17 rows in both locales: the ruRU names come from item_template_locale ("Шлем
-- Гумберта"), the enUS answer falls back to item_template.name ("Humbert's Helm"). The icons
-- are lowercase in the reference already (inv_helmet_20), the stat columns unpack into
-- {7:8, 3:7} for the helm, the weapon row carries dmg 33..62 at delay 2400 ms, the bag row
-- carries ContainerSlots 22. Measured on the research server: 5000 executions of the prepared
-- statement (the whole roster twice over, plus the guid numbers that answer nothing) land inside
-- the noise of an empty session - 570 ms of connection and client time either way - so one
-- character costs well under a millisecond: every join is a PRIMARY-key lookup.

-- 5. Data quality of the worn area on this server: can every worn item be described?
SELECT COUNT(*) AS worn_rows,
       COUNT(ii.guid) AS with_instance,
       COUNT(t.entry) AS with_template,
       COUNT(DISTINCT ii.itemEntry) AS distinct_entries
  FROM acore_characters.character_inventory AS ci
  LEFT JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  LEFT JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19;
-- 33434 rows, all 33434 have an item_instance row and a resolvable item_template entry, 3012
-- distinct entries. A dangling instance would drop the row from the endpoint answer (the joins
-- are INNER), which is what the numbers above say never happens here.

-- 6. The instance text that carries the enchantment, and why gems are not read from it.
-- item_instance.enchantments is a list of six-integer groups (effect id plus five values); the
-- first token of the first group is the enchantment of the item itself.
SELECT COUNT(*) AS worn_rows,
       COUNT(ii.enchantments) AS not_null,
       MIN(LENGTH(ii.enchantments) - LENGTH(REPLACE(ii.enchantments, ' ', '')) + 1) AS min_tokens,
       MAX(LENGTH(ii.enchantments) - LENGTH(REPLACE(ii.enchantments, ' ', '')) + 1) AS max_tokens
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19;
-- 33434 rows, all not null, and the token count is the same everywhere: 36 numbers followed by
-- a trailing space, i.e. six groups of six integers.

SELECT CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) AS enchant_id,
       COUNT(*) AS rows_
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19
 GROUP BY enchant_id
 ORDER BY rows_ DESC
 LIMIT 5;
-- 25257 of the 33434 rows answer 0 (no enchantment); the most frequent non-zero ids are 3832,
-- 3831, 3826, 3332 - weapon and armour enchants of spellitemenchantment.

-- Are the groups after the first one the socketed gems? Where a row has a non-zero token
-- outside the first group, the item has sockets and the ids belong to the gems, not to an item
-- enchantment. The gem list of a socket is not a column of the database - it is this text, and
-- its layout is engine state - so the endpoint reads the first group only and leaves the gems
-- out (Known data gaps).
SELECT COUNT(*) AS rows_with_other_effects
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19
   AND TRIM(REPLACE(ii.enchantments, CONCAT(SUBSTRING_INDEX(ii.enchantments, ' ', 1), ' '), ''))
       REGEXP '[1-9]';
-- 3147 rows of 33434.

-- The item enchantment and the random property of one instance almost never coexist (13 rows of
-- 33434 do carry both), so the endpoint answers the two fields independently:
SELECT SUM(CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) <> 0) AS enchanted,
       SUM(ii.randomPropertyId <> 0) AS with_property,
       SUM(CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) <> 0
           AND ii.randomPropertyId <> 0) AS n_both,
       COUNT(*) AS worn_rows
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19;
-- 8177 enchanted, 383 with a random property, 13 with both, 33434 rows.

-- 7. Random property: item_instance.randomPropertyId is the id of an ItemRandomProperties row,
-- which is what aowow keeps in aowow_itemrandomenchant (its name is the suffix of the item
-- name, "of the Bear"). 0 means the item is plain.
SELECT COUNT(DISTINCT ii.randomPropertyId) AS distinct_props
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
 WHERE ci.bag = 0 AND ci.slot <= 19 AND ii.randomPropertyId > 0;
-- 171 distinct ids over the 383 rows (the same property repeats across characters).

-- 8. Sets: does a worn set item have a name for its set id?
SELECT COUNT(*) AS rows_with_set, COUNT(DISTINCT t.itemset) AS distinct_sets,
       COUNT(s.id) AS rows_with_set_name
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
 WHERE ci.bag = 0 AND ci.slot <= 19 AND t.itemset > 0;
-- 1166 rows, 75 distinct sets, and every one of them has an aowow_itemset row. acore_world
-- itself has no name for a set id: its item_set_names table names the set ITEMS by entry, not
-- the sets, and it is not what the endpoint reads.
