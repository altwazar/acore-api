-- The numbers of an item: which stat columns of item_template are real on this server, their
-- ranges, and how the encoded dictionaries (stat type, damage type, quality, socket color)
-- distribute (stage 9).
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/equipment/03-stats.sql
--
-- The dictionary keys themselves are from aowow/includes/defines.php (ITEM_MOD_* and friends);
-- 04-dictionaries.sql pins them down. This file measures what the server actually contains, so
-- the response shape (how many stat pairs to read, whether to expose the second damage group,
-- where delay is meaningful) rests on counts, not on the column list.

SET NAMES utf8mb4;

-- 1. Stat columns. item_template has ten (stat_type_i, stat_value_i) pairs; the type is an
-- ITEM_MOD_* id and 0 means the pair is empty. Which types exist over all templates:
SELECT GROUP_CONCAT(DISTINCT st ORDER BY st SEPARATOR ',') AS stat_types_in_templates
  FROM (SELECT stat_type1 AS st FROM acore_world.item_template
        UNION SELECT stat_type2 FROM acore_world.item_template
        UNION SELECT stat_type3 FROM acore_world.item_template
        UNION SELECT stat_type4 FROM acore_world.item_template
        UNION SELECT stat_type5 FROM acore_world.item_template
        UNION SELECT stat_type6 FROM acore_world.item_template
        UNION SELECT stat_type7 FROM acore_world.item_template
        UNION SELECT stat_type8 FROM acore_world.item_template
        UNION SELECT stat_type9 FROM acore_world.item_template
        UNION SELECT stat_type10 FROM acore_world.item_template) AS x
 WHERE st <> 0;
-- 1,3,4,5,6,7,12,13,14,15,18,19,20,21,30,31,32,35,36,37,38,39,40,41,42,43,44,45,46,47,48.
-- All inside the ITEM_MOD_* numbering (defines.php lines 1493-1544), nothing above 48 (the
-- Cataclysm mods there are commented out) and no 2 or 8..11, which the engine never defined.

-- How many pairs are actually filled, over all templates and over the 33434 worn rows:
SELECT SUM(stat_type1 <> 0) AS p1, SUM(stat_type2 <> 0) AS p2, SUM(stat_type3 <> 0) AS p3,
       SUM(stat_type4 <> 0) AS p4, SUM(stat_type5 <> 0) AS p5, SUM(stat_type6 <> 0) AS p6,
       SUM(stat_type7 <> 0) AS p7, SUM(stat_type8 <> 0) AS p8, SUM(stat_type9 <> 0) AS p9,
       SUM(stat_type10 <> 0) AS p10
  FROM acore_world.item_template;
SELECT SUM(t.stat_type1 <> 0) AS p1, SUM(t.stat_type2 <> 0) AS p2, SUM(t.stat_type3 <> 0) AS p3,
       SUM(t.stat_type4 <> 0) AS p4, SUM(t.stat_type5 <> 0) AS p5, SUM(t.stat_type6 <> 0) AS p6,
       SUM(t.stat_type7 <> 0) AS p7, SUM(t.stat_type8 <> 0) AS p8, SUM(t.stat_type9 <> 0) AS p9,
       SUM(t.stat_type10 <> 0) AS p10
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19;
-- templates: 18233, 16136, 11625, 7499, 4132, 396, 7, 1, 0, 0 - pairs 9 and 10 are never
-- filled, pairs 7 and 8 only on test scraps; worn rows: 25266, 20630, 12763, 4164, 558, 42,
-- 0, 0, 0, 0. The endpoint reads all ten pairs and folds the non-zero ones into a `stats`
-- array: six pairs already cover every real item on this server, reading the last four costs
-- nothing and keeps the shape honest if the data changes.

-- The stat types actually worn (union over the filled pairs):
SELECT GROUP_CONCAT(DISTINCT st ORDER BY st SEPARATOR ',') AS worn_stat_types
  FROM (SELECT t.stat_type1 AS st FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type1 <> 0
        UNION ALL SELECT t.stat_type2 FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type2 <> 0
        UNION ALL SELECT t.stat_type3 FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type3 <> 0
        UNION ALL SELECT t.stat_type4 FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type4 <> 0
        UNION ALL SELECT t.stat_type5 FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type5 <> 0
        UNION ALL SELECT t.stat_type6 FROM acore_characters.character_inventory AS ci
          INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
          INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
         WHERE ci.bag = 0 AND ci.slot <= 19 AND t.stat_type6 <> 0) AS x;
-- 3,4,5,6,7 (the five attributes), 12,13,14,15 (defense/dodge/parry/block rating), 18,21
-- (spell hit/crit), 30,31,32,35,36,37 (haste/hit/crit/resilience/expertise), 38 (attack
-- power), 43 (mana per 5), 44 (armor penetration), 45 (spell power) - 21 types, a subset of
-- the dictionary.

-- Values can be negative (items with a downside) and large:
SELECT MIN(stat_value1) AS min_v, MAX(stat_value1) AS max_v
  FROM acore_world.item_template
 WHERE stat_type1 <> 0;
-- -25 .. 2500, so a stat carries a signed value.

-- 2. Damage. This build of item_template has two damage groups (dmg_min_i, dmg_max_i,
-- dmg_type_i) in the schema, not seven:
SELECT SUM(dmg_min1 <> 0 OR dmg_max1 <> 0) AS g1,
       SUM(dmg_min2 <> 0 OR dmg_max2 <> 0) AS g2
  FROM acore_world.item_template;
-- 5051 rows carry first-group damage; 24 also carry the second group - the bonus damage of a
-- few weapons (936 Midnight Mace: 45..84 Physical plus 1..10 Shadow; 1482 Shadowfang: 29..55
-- plus 4..8 Shadow). 5 worn instances use it, so the endpoint answers `damages` as an array of
-- one or two groups.

-- Damage type numbering (0 Physical, 1 Holy, 2 Fire, 3 Nature, 4 Frost, 5 Shadow, 6 Arcane) -
-- over templates that actually damage and over worn weapons:
SELECT dmg_type1, COUNT(*) AS templates
  FROM acore_world.item_template
 WHERE dmg_min1 <> 0 OR dmg_max1 <> 0
 GROUP BY dmg_type1
 ORDER BY dmg_type1;
SELECT t.dmg_type1, COUNT(*) AS worn_rows
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19 AND (t.dmg_min1 <> 0 OR t.dmg_max1 <> 0)
 GROUP BY t.dmg_type1
 ORDER BY t.dmg_type1;
-- templates: 0: 4760, 1: 11, 2: 89, 3: 45, 4: 33, 5: 71, 6: 42 - all seven types exist;
-- worn rows: 0: 3638, 1: 19, 2: 114, 3: 94, 4: 17, 5: 168, 6: 177 (4227 rows).

-- Weapon speed belongs next to damage: the delay column defaults to 1000 and non-weapons keep
-- that default, so on its own it says nothing (10301 templates have delay > 0 while only 5051
-- damage). Among damaging templates it is real - 0..4000 ms, 31 rows answer 0 (wand-like and
-- thrown oddities) - and over the worn rows 1300..4000:
SELECT MIN(delay) AS min_ms, MAX(delay) AS max_ms, SUM(delay = 0) AS zero_delay
  FROM acore_world.item_template
 WHERE dmg_min1 <> 0 OR dmg_max1 <> 0;
-- So the endpoint returns delay only together with the damages array, where it is meaningful.

-- 3. Armor, block, bag capacity:
SELECT COUNT(*) AS armor_rows FROM acore_world.item_template WHERE armor > 0;
SELECT COUNT(*) AS block_rows FROM acore_world.item_template WHERE block > 0;
SELECT InventoryType, COUNT(*) AS block_templates
  FROM acore_world.item_template WHERE block > 0 GROUP BY InventoryType;
SELECT MIN(ContainerSlots) AS min_cells, MAX(ContainerSlots) AS max_cells,
       COUNT(*) AS containers
  FROM acore_world.item_template WHERE ContainerSlots > 0;
-- armor > 0 on 17059 templates (armor pieces, shields, cloaks and a few rings); block > 0 on
-- 554 templates and they all have InventoryType 14 (shields), nowhere else; bags hold 1..36
-- cells over 176 container templates. The endpoint exposes armor/block always (0 where the
-- item has none) and containerSlots only for containers (a bag row is real gear: slot 19).

-- 4. Quality. The ITEM_QUALITY numbering (0 Junk .. 7 Heirloom) over templates and worn rows:
SELECT Quality, COUNT(*) AS templates FROM acore_world.item_template GROUP BY Quality ORDER BY Quality;
SELECT t.Quality, COUNT(*) AS worn_rows
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19
 GROUP BY t.Quality
 ORDER BY t.Quality;
-- templates: 0: 6944, 1: 11974, 2: 9331, 3: 6804, 4: 10908, 5: 55, 6: 20, 7: 62;
-- worn rows: 0: 906, 1: 2692, 2: 5204, 3: 22629, 4: 2003 - worn gear stops at Epic here (an
-- 80-level server without artifact/legendary gear equipped), but the dictionary covers 0..7
-- because the templates do.

-- 5. Sockets. socketColor_i is a color mask: 0 no socket, 1 Meta, 2 Red, 4 Yellow, 8 Blue, and
-- 14 = Red|Yellow|Blue, which the client calls a Prismatic socket (aowow prints mask 14 as
-- "Prismatic Socket", locale/enUS language file 'socket' array). Distribution over all
-- templates:
SELECT socketColor_1, COUNT(*) AS templates FROM acore_world.item_template GROUP BY socketColor_1 ORDER BY socketColor_1;
SELECT socketColor_2, COUNT(*) FROM acore_world.item_template GROUP BY socketColor_2 ORDER BY socketColor_2;
SELECT socketColor_3, COUNT(*) FROM acore_world.item_template GROUP BY socketColor_3 ORDER BY socketColor_3;
-- socketColor_1: 0: 40154, 1: 877, 2: 2217, 4: 1531, 8: 1315, 14: 4.
-- socketColor_2: 0: 42561, 1: 52, 2: 1035, 4: 1248, 8: 1201, 14: 1.
-- socketColor_3: 0: 45458, 1: 1, 2: 93, 4: 306, 8: 240 - no 14 in the third socket.
-- Five distinct masks in practice, exactly 1,2,4,8,14: the socket color dictionary has keys
-- 1 Meta, 2 Red, 4 Yellow, 8 Blue, 14 Prismatic.

-- socketBonus is a spellitemenchantment id again, named by the same aowow table:
SELECT COUNT(DISTINCT t.socketBonus) AS ids, COUNT(DISTINCT e.id) AS resolved
  FROM acore_world.item_template AS t
  LEFT JOIN aowow.aowow_itemenchantment AS e ON e.id = t.socketBonus
 WHERE t.socketBonus <> 0;
-- 158 ids, all 158 resolved. Sample of the smallest entries:
SELECT t.entry, t.socketBonus, e.name_loc0
  FROM acore_world.item_template AS t
  INNER JOIN aowow.aowow_itemenchantment AS e ON e.id = t.socketBonus
 WHERE t.socketBonus <> 0
 ORDER BY t.entry
 LIMIT 3;
-- 21846/21847/21848 with socketBonus 2895, "+4 Stamina". 68 distinct ids appear among the
-- entries worn by the 58 seeded characters.
-- What the gems in the sockets are stays unexposed: that is engine state inside
-- item_instance.enchantments beyond the first group (01-sources.sql, section 6) - the endpoint
-- returns the sockets themselves (colors + bonus text) and nothing about what is inserted.

-- 6. item_class / item_subclass vocabulary over the worn entries - the pairs the dictionary
-- must at least know (ITEM_CLASS_* / ITEM_SUBCLASS_* in defines.php lines 1009-1124):
SELECT t.class, t.subclass, COUNT(*) AS worn_rows
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
 WHERE ci.bag = 0 AND ci.slot <= 19
 GROUP BY t.class, t.subclass
 ORDER BY t.class, t.subclass;
-- 1/0 (containers, 2055), 2/0..8,10,13,15,16,18,19 (weapons: one- and two-hand axe, mace,
-- sword, bow, gun, staff, fist weapon, dagger, crossbow, wand), 4/0..4,6..10 (armor: misc,
-- cloth, leather, mail, plate, shields), 11/2,3 (quivers: arrows, bullets), 12/0 (a few quest
-- items left in the worn area). acore_world has no
-- item_class/item_subclass tables in this build - the names live in internal/catalog as a Go
-- dictionary keyed by the defines.php constants.

-- 7. Columns of item_template the endpoint does not read, for the record: Material (engine
-- ids for equip sound), sheath (how the weapon sits on the body), the Required* columns
-- (reputation/faction/spell gates), and bonding - the static bind intent; the current bind
-- state lives in the item_instance.flags bitfield and is not decoded (Known data gaps).
