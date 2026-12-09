# Откуда берутся данные для талантов персонажа и справочника дерева

Этап 10: `GET /api/v1/characters/{id}/talents` (и by-name) — что персонаж взял в каждой из
двух сборок, и `GET /api/v1/catalog/talent-trees` — полное дерево класса для отрисовки.
Файлы каталога замеряются на исследовательской базе и работают на тест-БД (имена схем
одинаковые); `04-verify-fixtures.sql` — только на тест-БД, он проверяет сиды. Формат SQL
тот же, что в остальных каталогах discovery: `PREPARE` + `EXECUTE ... USING`, текст запроса
совпадает с тем, что sqlc берёт из `db/queries/talents/talents.sql` и
`db/queries/talenttrees/talenttrees.sql`.

## Файлы

| файл | что проверяет |
|---|---|
| `01-character-talents.sql` | что хранит `character_talent` (одна строка = взятый талант до старшего ранга, цена = `aowow_talents.rank`), резолв всех строк ростера в справочник, отсутствие пет-талантов и чужих классов, `max_rank` как `COUNT(*)` по id, форма запроса с `PREPARE`/`EXECUTE` на 2507/346/506, `EXPLAIN` и индексы |
| `02-tree-catalog.sql` | `dbc_talent`/`dbc_talenttab` как то же дерево, что и `aowow_talents` (ids, ранки, позиции совпадают); `classMask`/`tabNumber` и три пет-дерева; пререквизиты (137 внутри своей ветки, 2 висячие, `reqRank = 0` = одноранговый талант); покрытие имён/описаний/иконок в `dbc_spell`/`dbc_spellicon`; форма запроса справочника и его стоимость |
| `03-tree-art.sql` | имена файлов арта деревьев в статике acore-web (`<class>_<tab+1>`), несовпадение `textureFile` с ними, резолв всех 674 имён иконок в `static/images/wow/icons/large` |
| `04-verify-fixtures.sql` | сиды талантов: размеры новых таблиц, замкнутость `dbc_talent → dbc_spell → dbc_spellicon` и `character_talent → aowow_talents`, согласованность двух справочников, разбор 2507 по битам `specMask`, пустые случаи 506/2501, деревья класса 2, замкнутость токенов `$NNNN` и покрытие `spellData`-сидов (28/29) |
| `05-spelldata.sql` | алфавит кодов подстановки в 2243 описаниях ранков; `$sN` = слот эффекта и смещение «-1» в `basePoints`/`procChance`, `$sN` читается из слота и когда `effectId = 0` (16/19 ранк-спеллов); `$d` → `dbc_spellduration.baseTime` без смещения; `$aN` → `dbc_spellradius` (ярды); одношаговое замыкание токенов `$NNNN` (433 id, 385 вне ранк-спеллов) и размеры сидов после него |

## Что лежит в базе

`character_talent` — `(guid, spell, specMask)`, PRIMARY `(guid, spell)`: строка = взятый
талант, спелл старшего взятого ранга, цена строки — `aowow_talents.rank` этого спелла
(`01` §1; карточка считает так же, `characters/10-talent-points.sql`). Дерево, позиции,
ранги и пререквизиты живут в aowow: `aowow_talents` (2358 строк «id × ранг») и
`dbc_talent` (892 узла с `tabId`, `row/column`, `rank1..rank5`, `reqTalent/reqRank`) —
один и тот же Talent.dbc, ids/ранки/позиции совпадают полностью (`02` §1). Названия и
иконки деревьев — `dbc_talenttab` (33 строки, из них 3 пет-дерева с `classMask = 0`);
тексты и иконки узлов — `dbc_spell` + `dbc_spellicon` (DBC-зеркала `acore_world` пусты,
`spell_ranks` к талантам не относится — `characters/10-talent-points.sql` §2).

Пререквизиты: `reqTalent` у 139 узлов из 892, 137 внутри своей ветки, 2 висят (1756→1409,
1993→1994); `reqRank = 0` бывает только у ссылок на одноранговый талант, поэтому в ответе
нормализуется в 1. DBC 3.3.5 нёс три пары prerequisites, aowow хранит первую. Гейт
«N очков в ветку» в данных нет вовсе — правило клиента (`02` §3).

## Состав ответа character-эндпоинта

Два запроса, как у equipment: сначала владелец (`class`, `talentGroupsCount`,
`activeTalentGroup` — те же колонки, что у карточки), потом строки талантов
(`01` §4). Пагинации нет: максимум 30 строк на сборку. `specMask` разбирается в Go
по битам TAB_1 = 1 / TAB_2 = 2, строка с битом 3 попадает в обе сборки.

| поле | откуда |
|---|---|
| `characterId`, `characterName`, `class`, `className` | lookup персонажа + словарь классов |
| `hasSecondBuild`, `activeSpec` | `characters.talentGroupsCount > 1`, `activeTalentGroup + 1` (`characters/11-active-spec.sql`) |
| `specs[].spec` | номер сборки = бит `specMask` (1 или 2), как в блоке `talents` карточки |
| `specs[].points`, `trees[].points` | сумма `aowow_talents.rank` строк сборки/ветки; обязаны совпасть с блоком `talents` карточки |
| `trees[].tab` | `aowow_talents.tab` (0/1/2) |
| `talents[].talentId`, `rank` | `aowow_talents.id`, `rank` взятого спелла |
| `talents[].spellId` | `character_talent.spell` — спелл взятого ранга |
| `talents[].maxRank` | `COUNT(*)` строк id в `aowow_talents` (справочник сидируется целиком) |

## Справочник дерева

`GET /api/v1/catalog/talent-trees?class=` — публичный (префикс `/api/v1/catalog/` в
allowlist `publicRoutes()`), без пагинации: 3 дерева класса, максимум 30 узлов на дерево.
Один запрос (`02` §5), группировка дерева в Go. Пет-деревья исключены (`classMask = 0`).

| поле | откуда |
|---|---|
| `treeId`, `tab` | `dbc_talenttab.id`, `tabNumber` |
| `class`, `className` | бит `classMask` (одинарный у 30 строк) → код класса → словарь классов |
| `name`, `icon` | `dbc_talenttab.name_loc0`, `iconId → dbc_spellicon` (нижний регистр последней части пути) |
| `image` | не из БД: `<lower(className)>_<tab+1>` — имена файлов `static/images/wow/talents/*` (`03`) |
| `talents[].id/name/icon/row/col` | `dbc_talent.id/row/column` + `dbc_spell.name_loc0` (ранк-1) + `dbc_spellicon` |
| `talents[].requires[]` | `reqTalent/reqRank`, `reqRank = 0 → 1`; 2 узла ссылаются на несуществующий талант — отдаётся как есть |
| `talents[].maxRank`, `ranks[]` | заполненные `rank1..rank5`, текст — `description_loc0` каждого ранка (у 117 талантов тексты ранков различаются, имя и иконка — нет) |
| `spellData[spellId]` | `dbc_spell` (колонки `effect1..3*`, `procChance`, `procCharges`, `durationId`), `durationId → dbc_spellduration.baseTime`, `effectNRadiusId → dbc_spellradius.radiusMin/Max` — второй запрос `ListSpellData` по IN-списку id, которые собрал service (ранк-спеллы дерева + замыкание токенов `$NNNN`) |

Названия и описания только enUS: `name_loc8` пуст и в `dbc_spell`, и в `dbc_talenttab`,
`?locale=` на таланты не влияет. Описания — шаблоны тултипов с кодами `$s1%`,
`${0.36*$mw}`; числа не подставляются. Рядом дерево отдаёт `spellData` — сырые колонки
эффектов, из которых фронт раскрывает детерминированные коды сам: ключи — ранк-спеллы
дерева + одношаговое замыкание токенов `$NNNN` (`05` §5), значения — без применённых
смещений (`05` §2-4); числа ранга k фронт читает из `spellData[ranks[k-1].spellId]` —
id ранк-спеллов не идут подряд (у Spiritual Focus ранг 4 = 20209, ранг 5 = 20208).

## Catalog-словари

Имена деревьев уже в `internal/catalog` (этап 9) — справочник сверяет с БД 30 строк
`dbc_talenttab` с Go-словарём (отдельный интеграционный тест). Имена арта (`paladin_1`)
добавлены туда же как производное от словаря классов: `strings.ToLower(className)` +
`_` + (`tab`+1); фронт строит `/images/wow/talents/{backgrounds,icons,trees}/<image>.{jpg,jpg,gif}`
и `/images/wow/icons/large/<icon>.jpg` (montирование `/images/` уже есть в nginx acore-web).

## Known data gaps

- русские названия/описания талантов и деревьев — колонок с данными нет (`02` §2, §4);
- даты взятия талантов, история смены билдов — в БД не хранятся;
- пет-таланты (class 0, 115 строк справочника, 3 дерева ханта) — вне обоих эндпоинтов,
  на ростере таких строк `character_talent` нет (`01` §2);
- второй prerequisite у узлов (в DBC их три, aowow хранит первый) и гейт очков в ветку —
  данные не полные / не хранятся (`02` §3);
- 2 узла ссылаются на отсутствующий талант (1409, 1994) — `requires` отдаёт id без имени;
- `talentSpell`/`petCategory*` в `dbc_talent` — служебные колонки DBC, в ответ не идут;
- коды подстановки, которые нельзя раскрыть из базы: переменные статов заклинателя в
  формулах `${…}` (`$AP`, `$RAP`, `$SPH`, `$mw` — величины живой сессии, их нет ни в базе,
  ни в эндпоинтах; саму формулу фронт считает, подставив свои статы или 0), `$<имя>`,
  `$?spellId[..][..]`, `$G…;` (`05` §1) — `spellData` покрывает детерминированные
  семейства, `$sN` читается из слота `effects[N-1]` независимо от `effectId` (`05` §2),
  эти коды фронт оставляет как есть.

## Индексы и стоимость

Character-запрос: `character_talent` ref на PRIMARY (9..30 строк), `aowow_talents` ref на
индекс `spell`, подзапрос `max_rank` — индекс-скан PRIMARY (2358 строк) + hash-ключ,
короткая сортировка (`01` §5). Справочник: полный scan 33 + 892 строк hash join, под
миллисекунду (`02` §5); `spellData` — второй запрос, IN-список на PRIMARY `dbc_spell`
(до ~2 700 id) с тремя LEFT JOIN на таблицы в 121/35 строк — тоже под миллисекунду.
Без `?class=` это ~1,7 МБ JSON на ответ (~160 КБ на класс).

## Сиды тест-БД

`aowow_talents` whole (2358 строк вместо прежних 504: `max_rank` считает по всему id), плюс
новые `24-aowow-talent-tree.sql` (892), `25-aowow-talent-tab.sql` (33),
`26-aowow-spell-icon.sql` (675 = иконки 2310 ранк-спеллов ∪ иконки 33 деревьев),
`27-aowow-spell-talent.sql` (2695 строк `dbc_spell`: 2310 ранк-спеллов + 385 замыкания по
токенам `$NNNN`; `id, name_loc0, description_loc0, iconId` и колонки эффектов `spellData`),
`28-aowow-spellduration.sql` (29) и `29-aowow-spellradius.sql` (12) — только id, которые
называют эти спеллы (строк id 0 в обеих таблицах нет, `05` §3-4). Два технического решения
в `scripts/make-seed.sh`: файл `dbc_spell` вставляет
подмножество колонок и потому релаксирует `sql_mode` сессии загрузки (у таблицы ~140
NOT NULL-колонок без DEFAULT, на тест-БД такой INSERT даёт ERROR 1364 — проверено на
чистом mysql 8.4); тексты описаний многострочные (21 строка с CRLF), генератор распаковывает
batch-экранирование `mysqldump`-режима и нормализует CRLF в LF. Замыкание `$NNNN` генератор
считает тем же регулярным выражением, что и Go-сервис. Ожидания сидов —
`04-verify-fixtures.sql`.
