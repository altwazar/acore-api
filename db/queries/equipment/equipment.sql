-- GET /api/v1/characters/{id}/equipment and GET /api/v1/characters/by-name/{name}/equipment
-- (stage 9, discovery/endpoint/api/v1/equipment/). The three statements are the measured
-- shapes of 01-sources.sql: its PREPARE blocks are these queries, so the EXPLAIN (covering
-- index range scan on character_inventory's UNIQUE guid (guid, bag, slot), cost 20.7 for
-- 17 rows, every further join a PRIMARY lookup) and the timing recorded there apply as
-- written - one character is a fraction of a millisecond.
--
-- Two decisions from that file are load bearing here:
--
--   * "worn" is bag = 0 AND slot <= 19: bag is the guid of the container holding the item
--     and 0 means the character carries it, and above slot 19 the same bag = 0 rows are the
--     three other bag slots, the cells of the worn bags and the bank (01-sources.sql 1-2);
--
--   * the item text is localized by the server's own data only - item_template_locale has
--     no enUS rows (the enUS text is the base column), so the LEFT JOIN + COALESCE answers
--     t.name for enUS and the localized Name otherwise, with NULLIF keeping an empty
--     localized cell out of the way (02-icon.sql 8). The aowow reference names (enchant,
--     suffix, set, socket bonus) follow the same rule against their own source: ELT
--     selects name_loc{0,2,3,4,6,8} by catalog.AowowLocIndex and falls an empty cell back
--     to loc0 - those columns are empty on this server, so the loc0 text answers today
--     (discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql).
--
-- The reference joins are LEFT on purpose. The icon (dbc_itemdisplayinfo via displayid),
-- the enchantment name, the random suffix name and the set name live in the aowow
-- reference only - the DBC mirror tables of acore_world are empty on this server
-- (02-icon.sql 1) - and an id the reference does not know must still return the item
-- without that text, not drop the row. enchantments is the engine's 36-number state; the
-- first token is the applied enchantment id (01-sources.sql 6), read with
-- SUBSTRING_INDEX and cast so the join and the answer are plain integers.
--
-- All ten stat pairs are selected although only six are ever filled on this server
-- (03-stats.sql 1): the fold into the stats array happens in Go, and reading the last
-- four pairs costs nothing. Damage groups 1 and 2 are both read because 24 templates
-- carry the second group (03-stats.sql 2); the schema of this build has exactly two.
--
-- The two character lookups mirror the card routes (db/queries/characters/card.sql):
-- a miss is :one no-rows, i.e. 404, and the by-name route validates the name shape
-- before running, so LOWER = LOWER stays an index-friendly whole-name match.

-- name: GetEquipmentCharacterByID :one
SELECT c.guid AS id, c.name
  FROM acore_characters.characters AS c
 WHERE c.guid = ?;

-- name: GetEquipmentCharacterByName :one
SELECT c.guid AS id, c.name
  FROM acore_characters.characters AS c
 WHERE LOWER(c.name) = LOWER(?);

-- name: ListEquipmentByGuid :many
SELECT ci.slot,
       ci.item                                        AS item_guid,
       ii.itemEntry,
       COALESCE(NULLIF(l.Name, ''), t.name)           AS name,
       t.Quality                                      AS quality,
       t.InventoryType                                AS inv_type,
       LOWER(COALESCE(d.inventoryIcon1, ''))          AS icon,
       t.ItemLevel                                    AS item_level,
       t.RequiredLevel                                AS req_level,
       ii.durability                                  AS durability,
       t.MaxDurability                                AS max_durability,
       t.armor                                        AS armor,
       t.block                                        AS block,
       t.dmg_min1                                     AS dmg_min1,
       t.dmg_max1                                     AS dmg_max1,
       t.dmg_type1                                    AS dmg_type1,
       t.dmg_min2                                     AS dmg_min2,
       t.dmg_max2                                     AS dmg_max2,
       t.dmg_type2                                    AS dmg_type2,
       t.delay                                        AS delay,
       t.ContainerSlots                               AS container_slots,
       t.stat_type1                                   AS stat_type1,
       t.stat_value1                                  AS stat_value1,
       t.stat_type2                                   AS stat_type2,
       t.stat_value2                                  AS stat_value2,
       t.stat_type3                                   AS stat_type3,
       t.stat_value3                                  AS stat_value3,
       t.stat_type4                                   AS stat_type4,
       t.stat_value4                                  AS stat_value4,
       t.stat_type5                                   AS stat_type5,
       t.stat_value5                                  AS stat_value5,
       t.stat_type6                                   AS stat_type6,
       t.stat_value6                                  AS stat_value6,
       t.stat_type7                                   AS stat_type7,
       t.stat_value7                                  AS stat_value7,
       t.stat_type8                                   AS stat_type8,
       t.stat_value8                                  AS stat_value8,
       t.stat_type9                                   AS stat_type9,
       t.stat_value9                                  AS stat_value9,
       t.stat_type10                                  AS stat_type10,
       t.stat_value10                                 AS stat_value10,
       t.socketColor_1                                AS socket_color1,
       t.socketColor_2                                AS socket_color2,
       t.socketColor_3                                AS socket_color3,
       t.socketBonus                                  AS socket_bonus,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), sb.name_loc0, sb.name_loc2, sb.name_loc3,
                            sb.name_loc4, sb.name_loc6, sb.name_loc8), ''), sb.name_loc0) AS socket_bonus_name,
       CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED) AS enchant_id,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), e.name_loc0, e.name_loc2, e.name_loc3,
                            e.name_loc4, e.name_loc6, e.name_loc8), ''), e.name_loc0) AS enchant_name,
       ii.randomPropertyId                            AS random_property_id,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), r.name_loc0, r.name_loc2, r.name_loc3,
                            r.name_loc4, r.name_loc6, r.name_loc8), ''), r.name_loc0) AS prop_name,
       t.itemset                                      AS itemset,
       COALESCE(NULLIF(ELT(sqlc.arg(loc_index), s.name_loc0, s.name_loc2, s.name_loc3,
                            s.name_loc4, s.name_loc6, s.name_loc8), ''), s.name_loc0) AS set_name,
       t.`class`                                      AS item_class,
       t.subclass                                     AS item_subclass
  FROM acore_characters.character_inventory AS ci
  INNER JOIN acore_characters.item_instance AS ii ON ii.guid = ci.item
  INNER JOIN acore_world.item_template AS t ON t.entry = ii.itemEntry
  LEFT JOIN acore_world.item_template_locale AS l ON l.ID = t.entry AND l.locale = ?
  LEFT JOIN aowow.dbc_itemdisplayinfo AS d ON d.id = t.displayid
  LEFT JOIN aowow.aowow_itemenchantment AS e
         ON e.id = CAST(SUBSTRING_INDEX(ii.enchantments, ' ', 1) AS SIGNED)
  LEFT JOIN aowow.aowow_itemenchantment AS sb ON sb.id = t.socketBonus
  LEFT JOIN aowow.aowow_itemrandomenchant AS r ON r.id = ii.randomPropertyId
  LEFT JOIN aowow.aowow_itemset AS s ON s.id = t.itemset
 WHERE ci.guid = ? AND ci.bag = 0 AND ci.slot <= 19
 ORDER BY ci.slot;
