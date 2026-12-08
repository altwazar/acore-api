# Откуда берутся данные для `GET /api/v1/characters/{id}/equipment`

Этап 9: снаряжение персонажа по id и по имени. Файлы каталога замеряются на исследовательской
базе и работают на тест-БД (имена схем одинаковые); `05-verify-fixtures.sql` — только на
тест-БД, он проверяет сиды. Формат SQL тот же, что в остальных каталогах discovery:
`PREPARE` + `EXECUTE ... USING`, текст запроса совпадает с тем, что sqlc возьмёт из
`db/queries/equipment/equipment.sql`.

## Файлы

| файл | что проверяет |
|---|---|
| `01-sources.sql` | что значит «надето» в `character_inventory` (`bag = 0 AND slot <= 19`), нумерация слотов против типов предметов, каркас join-а `character_inventory → item_instance → item_template`, разбор `enchantments` (первая группа = зачарование предмета), качество данных ношеной области, `EXPLAIN` |
| `02-icon.sql` | почему иконку и имена зачарований/сетов/suffix даёт только `aowow` (DBC-зеркала `acore_world` пусты), таблица `dbc_itemdisplayinfo` и строчный регистр имени иконки, резолв `enchant`/`randomPropertyId`/`itemset` в справочниках `aowow`, локализация имени предмета через `item_template_locale` и пустые `name_loc2/3/8` в `aowow` |
| `03-stats.sql` | сколько пар `stat_type/stat_value` реально заполнены, вторая группа урона, `delay` только рядом с уроном, armor/block/ContainerSlots, распределения quality и socketColor, `socketBonus` в `aowow_itemenchantment`, словарь пар class/subclass на ношеной области |
| `04-dictionaries.sql` | матрица «слот ↔ InventoryType» на всем ростере, распределение `InventoryType` и class/subclass по всем шаблонам, доказательство, что локализованные колонки `aowow` есть в структуре, но пусты; на ссылки `aowow/includes/defines.php` оперирают словари `internal/catalog` |
| `05-verify-fixtures.sql` | сиды снаряжения: размеры новых таблиц, замкнутость `character_inventory.item → item_instance.guid → item_template.entry → displayid → dbc_itemdisplayinfo` и всех текстовых id в `aowow`, числа для интеграционных тестов |

## Что считается снаряжением

`character_inventory` хранит все предметы персонажа: надетые, содержимое сумок и банк
(`bag` — guid контейнера, `slot` — либо номер ячейки, либо `EQUIPMENT_SLOT_*`). Надетое — ровно
`bag = 0 AND slot <= 19`: 33434 строки из 67509 (у `bag = 0` всего 65368 строк — в них входят
и остальные сумки, и банк), слоты 0..19, у слотов 20..22 свои
сумки, 23..72 — ячейки сумок, 86..95 — банк (`01`, разделы 1-2). Матрица слотов совпала с
нумерацией движка (плеч=2, спина=14, правая рука=15, дальний бой=17, гербовая накидка=18,
сумка=19); у нескольких персонажей в слоте 16 стоит двуручное оружие или оружие в левой руке —
это данные движка, endpoint их отдаёт как есть.

## Состав ответа и его источники

Один joined-запрос (`01`, раздел 4): `character_inventory ⋈ item_instance ⋈ item_template` плюс
`LEFT JOIN` справочников. Ответ — объект `{characterId, characterName, items: [...]}` с
`meta.locale`; пагинации нет (максимум 19 строк). Маршруты закрытые, как у карточки; `?locale=`
влияет на имя предмета.

| поле | откуда |
|---|---|
| `slot`, `slotName` | `character_inventory.slot` + словарь `internal/catalog` (EQUIPMENT_SLOT_*, `04` §1) |
| `itemGuid`, `itemEntry` | `character_inventory.item`, `item_instance.itemEntry` |
| `name` | `COALESCE(NULLIF(item_template_locale.Name,''), item_template.name)`; ruRU покрывает 487/487 предметов сидов, enUS — базовая колонка (`02` §8) |
| `quality`, `qualityName` | `item_template.Quality` + словарь (ITEM_QUALITY_*, 0..7) |
| `invType`, `invTypeName` | `item_template.InventoryType` + словарь (INVTYPE_*, `04` §2) |
| `icon` | `LOWER(dbc_itemdisplayinfo.inventoryIcon1)` через `item_template.displayid`; в ношеной области иконка есть у 33434/33434 строк, на сидах 919/919; фронт грузит `/images/wow/icons/{tiny,small,medium,large}/<icon>.jpg` |
| `itemLevel`, `requiredLevel` | `item_template.ItemLevel`, `RequiredLevel` |
| `durabilityCurrent`, `durabilityMax` | `item_instance.durability`, `item_template.MaxDurability` |
| `armor`, `block` | `item_template.armor`, `block` (block > 0 только у щитов, `03` §3) |
| `damages[]` | группы `dmg_min1/dmg_max1/dmg_type1` и `dmg_min2/dmg_max2/dmg_type2` (больше групп в этой сборке нет); блок отсутствует, если урона нет; `delay` рядом с `damages` |
| `stats[]` | шесть непустых пар `stat_type/stat_value` + словарь ITEM_MOD_*; значения знаковые, types 3..48 (`03` §1) |
| `sockets` | `socketColor_1..3` (маски 1/2/4/8/14 → Meta/Red/Yellow/Blue/Prismatic) + `socketBonus` → `aowow_itemenchantment.name_loc0`; самих самоцветов в ответе нет |
| `enchant` | первый токен `item_instance.enchantments` (36 токенов, шесть групп по шесть чисел) → `aowow_itemenchantment.id`; 8177/8177 зачарованных строк резолвятся |
| `randomProperty` | `item_instance.randomPropertyId` → `aowow_itemrandomenchant.id`; 383/383 резолвятся; имя — suffix («of the Bear»), имена не склеиваются |
| `set` | `item_template.itemset` → `aowow_itemset.id`; 4480/4480 шаблонов резолвятся |
| `itemClass`, `itemClassName`, `itemSubclass`, `itemSubclassName` | `item_template.class/subclass` + словарь из defines.php (`03` §6, `04` §7): в `acore_world` этой сборки нет таблиц `item_class`/`item_subclass` |

`enchant` и `randomProperty` сосуществуют в 13 строках из 33434 — поля независимы, выбираем оба.

## Catalog-эндпоинты

`GET /api/v1/catalog/equipment-slots` (0..19, код + ключ Head..Bag1) и
`GET /api/v1/catalog/inventory-types` (0..28, INVTYPE_*). Словари stat type / quality /
socket color / damage type / class+subclass — внутренние `internal/catalog`, имена уходят в
ответ предмета; отдельные эндпоинты для них не заводится, фронт их читает из ключей ответа
(как `raceName` в карточке).

## Known data gaps

- дата/время получения предмета, история — в БД нет;
- содержимое сумок и банка — вне endpoint-а (решение этапа, см. выше);
- Presets снаряжения (`character_equipmentsets`) — таблица пуста на бою;
- какие самоцветы вставлены в сокеты — закодированы в `item_instance.enchantments` за первой
  группой, это состояние движка (см. `01` §6); в ответе только сами сокеты и socketBonus;
- имена зачарований, suffix-ов и сетов — только английский (`name_loc0`): колонки `name_loc2/3/8`
  в `aowow_itemenchantment`/`aowow_itemrandomenchant`/`aowow_itemset` существуют, но пусты на бою
  (`02` §8, `04` §8); `aowow_itemset_localization`-подобных таблиц в этой сборке aowow нет вовсе;
- текущее состояние привязки предмета (bind state) — битфлаг `item_instance.flags`, не разбирается;
- `item_set_names` в `acore_world` называет предметы сета по entry, а не сами сеты — не используется.

## Индексы и стоимость

`character_inventory` — UNIQUE `guid(guid,bag,slot)` и `idx_guid(guid)`; запрос читает диапазон
`guid = ? AND bag = 0 AND slot <= 19` covering index range scan (cost 20.7, rows 17 на Keles),
далее `item_instance` и все справочники — PRIMARY lookup по одной строке (`01` §3).
5000 исполнений prepared-запроса (весь ростер дважды) укладываются в шум пустой сессии (~570 мс
на соединение и клиент, разницы с холостой сессией нет): персонаж стоит доли миллисекунды.

## Сиды тест-БД

Для 58 зафиксированных персонажей: 919 надетых строк, 487 уникальных entry, максимум 19 строк
на персонажа; 100% замыкаются в `item_template`, у 100% есть display-строка с непустой иконкой;
73 зачарования, 4 randomProperty, 68 socketBonus-идов, 24 сета — все есть в `aowow`
(`05-verify-fixtures.sql`). Сиды добавляет `scripts/make-seed.sh`: `character_inventory`,
`item_instance`, подмножество колонок `item_template` + `item_template_locale` (487 entry),
`dbc_itemdisplayinfo`, `aowow_itemenchantment`, `aowow_itemrandomenchant`, `aowow_itemset`
по использованным id.
