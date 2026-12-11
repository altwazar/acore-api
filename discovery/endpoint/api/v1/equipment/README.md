# Where the data of `GET /api/v1/characters/{id}/equipment` comes from

Stage 9: a character's equipment by id and by name. The files of this directory are measured on the
research database and work on the test database (the schema names are the same);
`05-verify-fixtures.sql` runs on the test database only, it checks the seeds. The SQL format is the one
the other discovery directories use: `PREPARE` + `EXECUTE ... USING`, the query text matches what sqlc
takes from `db/queries/equipment/equipment.sql`.

## Files

| file | what it checks |
|---|---|
| `01-sources.sql` | what "equipped" means in `character_inventory` (`bag = 0 AND slot <= 19`), the slot numbering against the item types, the join skeleton `character_inventory → item_instance → item_template`, parsing `enchantments` (the first group = the item's enchantment), the data quality of the equipped region, `EXPLAIN` |
| `02-icon.sql` | why only `aowow` gives the icon and the names of enchantments/sets/suffixes (the DBC mirrors of `acore_world` are empty), the table `dbc_itemdisplayinfo` and the lower-case icon file name, resolving `enchant`/`randomPropertyId`/`itemset` in the `aowow` references, localizing the item name through `item_template_locale`, and the empty `name_loc2/3/8` in `aowow` |
| `03-stats.sql` | how many `stat_type/stat_value` pairs are actually filled, the second damage group, `delay` only next to damage, armor/block/ContainerSlots, the quality and socketColor distributions, `socketBonus` in `aowow_itemenchantment`, the dictionary of class/subclass pairs across the equipped region |
| `04-dictionaries.sql` | the "slot ↔ InventoryType" matrix across the whole roster, the distribution of `InventoryType` and class/subclass across every template, the proof that the localized `aowow` columns exist in the structure but are empty; the dictionaries in `internal/catalog` rely on the references in `aowow/includes/defines.php` |
| `05-verify-fixtures.sql` | the equipment seeds: sizes of the new tables, the closure `character_inventory.item → item_instance.guid → item_template.entry → displayid → dbc_itemdisplayinfo` and of every textual id into `aowow`, the numbers the integration tests read |

## What counts as equipment

`character_inventory` stores all of a character's items: the equipped ones, the content of the bags and
the bank (`bag` is the guid of the container, `slot` is either a cell number or an `EQUIPMENT_SLOT_*`).
What is equipped is exactly `bag = 0 AND slot <= 19`: 33434 rows out of 67509 (`bag = 0` has 65368 rows in
all — those include the other bags and the bank), slots 0..19, slots 20..22 are their own bags, 23..72 are
bag cells, 86..95 is the bank (`01`, sections 1-2). The slot matrix matched the engine's numbering
(shoulders=2, back=14, main hand=15, ranged=17, tabard=18, bag=19); a few characters have a two-handed
weapon or a weapon in the off hand in slot 16 — that is engine data and the endpoint serves it as it is.

## The response and its sources

One joined query (`01`, section 4): `character_inventory ⋈ item_instance ⋈ item_template` plus
`LEFT JOIN`s onto the references. The answer is the object
`{characterId, characterName, items: [...]}` with `meta.locale`; there is no pagination (19 rows at most).
The routes are protected, like the card's; `?locale=` affects the item name.

| field | where it comes from |
|---|---|
| `slot`, `slotName` | `character_inventory.slot` + the `internal/catalog` dictionary (EQUIPMENT_SLOT_*, `04` §1) |
| `itemGuid`, `itemEntry` | `character_inventory.item`, `item_instance.itemEntry` |
| `name` | `COALESCE(NULLIF(item_template_locale.Name,''), item_template.name)`; ruRU covers 487/487 of the seeded items, enUS is the base column (`02` §8) |
| `quality`, `qualityName` | `item_template.Quality` + the dictionary (ITEM_QUALITY_*, 0..7) |
| `invType`, `invTypeName` | `item_template.InventoryType` + the dictionary (INVTYPE_*, `04` §2) |
| `icon` | `LOWER(dbc_itemdisplayinfo.inventoryIcon1)` through `item_template.displayid`; in the equipped region the icon is present on 33434/33434 rows, on the seeds 919/919; the front end loads `/images/wow/icons/{tiny,small,medium,large}/<icon>.jpg` |
| `itemLevel`, `requiredLevel` | `item_template.ItemLevel`, `RequiredLevel` |
| `durabilityCurrent`, `durabilityMax` | `item_instance.durability`, `item_template.MaxDurability` |
| `armor`, `block` | `item_template.armor`, `block` (block > 0 only on shields, `03` §3) |
| `damages[]` | the groups `dmg_min1/dmg_max1/dmg_type1` and `dmg_min2/dmg_max2/dmg_type2` (this build has no further groups); the block is absent when there is no damage; `delay` sits next to `damages` |
| `stats[]` | the six non-empty `stat_type/stat_value` pairs + the ITEM_MOD_* dictionary; the values are signed, types 3..48 (`03` §1) |
| `sockets` | `socketColor_1..3` (the masks 1/2/4/8/14 → Meta/Red/Yellow/Blue/Prismatic) + `socketBonus` → `aowow_itemenchantment.name_loc0`; the gems themselves are not in the answer |
| `enchant` | the first token of `item_instance.enchantments` (36 tokens, six groups of six numbers) → `aowow_itemenchantment.id`; 8177/8177 enchanted rows resolve |
| `randomProperty` | `item_instance.randomPropertyId` → `aowow_itemrandomenchant.id`; 383/383 resolve; the name is the suffix ("of the Bear"), names are not concatenated |
| `set` | `item_template.itemset` → `aowow_itemset.id`; 4480/4480 templates resolve |
| `itemClass`, `itemClassName`, `itemSubclass`, `itemSubclassName` | `item_template.class/subclass` + the dictionary from defines.php (`03` §6, `04` §7): this build of `acore_world` has no `item_class`/`item_subclass` tables |

`enchant` and `randomProperty` coexist on 13 rows out of 33434 — the fields are independent, both are served.

## Catalog endpoints

`GET /api/v1/catalog/equipment-slots` (0..19, the code + the key Head..Bag1) and
`GET /api/v1/catalog/inventory-types` (0..28, INVTYPE_*). The stat type / quality / socket color / damage
type / class+subclass dictionaries are internal to `internal/catalog`, their names go into the item's
answer; no separate endpoint is created for them, the front end reads them out of the keys of the answer
(like `raceName` in the card).

## Known data gaps

- the date and time an item was obtained, its history — not in the database;
- the content of the bags and the bank — outside the endpoint (the decision of the stage, see above);
- the equipment presets (`character_equipmentsets`) — the table is empty on the production database;
- which gems are in the sockets — encoded in `item_instance.enchantments` after the first group, which is
  engine state (see `01` §6); the answer carries the sockets and the socketBonus only;
- the names of enchantments, suffixes and sets are English only (`name_loc0`): the `name_loc2/3/8` columns
  of `aowow_itemenchantment`/`aowow_itemrandomenchant`/`aowow_itemset` exist but are empty on the
  production database (`02` §8, `04` §8); this build of aowow has no `aowow_itemset_localization`-like
  tables at all;
- the current bind state of an item — the bit flag `item_instance.flags`, not parsed;
- `item_set_names` in `acore_world` names the items of a set by entry, not the sets themselves — not used.

## Indexes and cost

`character_inventory` — the UNIQUE `guid(guid,bag,slot)` and `idx_guid(guid)`; the query reads the range
`guid = ? AND bag = 0 AND slot <= 19` as a covering index range scan (cost 20.7, 17 rows on Keles), then
`item_instance` and every reference — a PRIMARY lookup of one row (`01` §3). 5000 executions of the
prepared query (the whole roster twice) stay inside the noise of an empty session (~570 ms for the
connection and the client, no difference from an idle session): one character costs a fraction of a
millisecond.

## Seeds of the test database

For the 58 fixed characters: 919 equipped rows, 487 unique entries, at most 19 rows per character; 100%
close into `item_template`, 100% have a display row with a non-empty icon; 73 enchantments, 4
randomProperty, 68 socketBonus ids, 24 sets — all of them present in `aowow` (`05-verify-fixtures.sql`).
The seeds are added by `scripts/make-seed.sh`: `character_inventory`, `item_instance`, a subset of the
`item_template` columns + `item_template_locale` (487 entries), `dbc_itemdisplayinfo`,
`aowow_itemenchantment`, `aowow_itemrandomenchant`, `aowow_itemset` for the ids that were used.
