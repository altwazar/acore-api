# Сиды тест-БД

Минимальный набор строк, который нужен, чтобы проверить `GET /api/v1/characters`, карточку
персонажа (`GET /api/v1/characters/{id}`, `GET /api/v1/characters/by-name/{name}`), снаряжение
(`GET /api/v1/characters/{id}/equipment`, `GET /api/v1/characters/by-name/{name}/equipment`)
и таланты (`GET /api/v1/characters/{id}/talents`, `GET /api/v1/catalog/talent-trees`): поля
карточки списка и карточки целиком, enum-ы, каждый фильтр и все блоки ответа — ачивки, скиллы,
арену, таланты, бот-флаги, надетые предметы со всеми полями ответа, полные деревья талантов со
справочной `aowow`. Это не срез боевого ростера и не фикстура для всех будущих endpoint-ов —
только перечисленное ниже. Загружаются `make seed` (после структуры из `db/schema`),
перегенерируются `make seed-gen`.

Аккаунты для входа (`15-account-auth.sql`) — единственное исключение: они не из боевой базы и
не генерируются `make seed-gen`, см. раздел «Фикстуры входа» ниже.

## Файлы

| файл | строк | таблица |
|---|---|---|
| `01-account.sql` | 40 | `acore_auth.account` |
| `02-characters.sql` | 58 | `acore_characters.characters` |
| `03-guild.sql` | 21 | `acore_characters.guild` |
| `04-guild-rank.sql` | 105 | `acore_characters.guild_rank` |
| `05-guild-member.sql` | 48 | `acore_characters.guild_member` |
| `06-character-talent.sql` | 985 | `acore_characters.character_talent` |
| `07-character-achievement.sql` | 1351 | `acore_characters.character_achievement` |
| `08-character-skills.sql` | 1926 | `acore_characters.character_skills` |
| `09-character-arena-stats.sql` | 28 | `acore_characters.character_arena_stats` |
| `10-arena-team.sql` | 15 | `acore_characters.arena_team` |
| `11-arena-team-member.sql` | 23 | `acore_characters.arena_team_member` |
| `12-playerbots-bot-type.sql` | 36 | `acore_playerbots.playerbots_account_type` |
| `13-aowow-achievement.sql` | 78 | `aowow.aowow_achievement` |
| `14-aowow-talent.sql` | 2358 | `aowow.aowow_talents` (вся таблица: цена ранка и позиции узла) |
| `15-account-auth.sql` | 10 + 5 + 3 + 2 | `acore_auth.account`, `account_access`, `account_banned`, `ip_banned` |
| `16-character-inventory.sql` | 919 | `acore_characters.character_inventory` |
| `17-item-instance.sql` | 919 | `acore_characters.item_instance` |
| `18-item-template.sql` | 487 | `acore_world.item_template` (подмножество колонок) |
| `19-item-template-locale.sql` | 3896 | `acore_world.item_template_locale` (487 записей × 8 локалей) |
| `20-dbc-itemdisplayinfo.sql` | 452 | `aowow.dbc_itemdisplayinfo` |
| `21-aowow-itemenchantment.sql` | 91 | `aowow.aowow_itemenchantment` |
| `22-aowow-itemrandomenchant.sql` | 4 | `aowow.aowow_itemrandomenchant` |
| `23-aowow-itemset.sql` | 12 | `aowow.aowow_itemset` |
| `24-aowow-talent-tree.sql` | 892 | `aowow.dbc_talent` (вся таблица: узлы деревьев, позиции, prereq, ранк-спеллы) |
| `25-aowow-talent-tab.sql` | 33 | `aowow.dbc_talenttab` (вся таблица: деревья, `classMask`, `tabNumber`, иконка) |
| `26-aowow-spell-icon.sql` | 675 | `aowow.dbc_spellicon` (иконки всех талантовых спеллов, только `id` и `iconPath`) |
| `27-aowow-spell-talent.sql` | 2695 | `aowow.dbc_spell` (ранк-спеллы талантов — 2310 — плюс замыкание по токенам `$NNNN` их описаний — ещё 385: `id`, все шесть `name_loc*`/`description_loc*` — их читает выбор локали, `iconId` и колонки эффекта для `spellData`; колонки — только читаемые endpoint-ом, остальные NOT NULL-колонки таблица отдаёт нулями, файл снимает `STRICT_TRANS_TABLES` на время загрузки) |
| `28-aowow-spellduration.sql` | 29 | `aowow.dbc_spellduration` (длительности `$d` для спеллов сида: `id`, `baseTime`) |
| `29-aowow-spellradius.sql` | 12 | `aowow.dbc_spellradius` (радиусы `$aN` для спеллов сида: `id`, `radiusMin`, `radiusMax`) |

Порядок важен из-за отсылочных полей: сначала `account` и `guild`, затем `characters`, справочники
`aowow`, строки персонажа, арена и бот-типы. Имена таблиц в файлах указаны полностью, вместе со
схемой, поэтому `scripts/seed.sh` работает без базы по умолчанию.

## Что обязана покрывать выборка

- **оба значения `isBot`**: 51 персонаж на аккаунтах `rndbot*` и 7 на обычных (`ALTWAZAR`,
  `IDIEALOT`, `AHBOT`, `ADMIN`); плюс аккаунт `ADMIN` без персонажей, чтобы проверить
  `INNER JOIN account` на пустом результате;
- **обе фракции**: расы 1, 3, 4, 7, 11 (Alliance) и 2, 5, 6, 8, 10 (Horde), всего 10 рас, минимум
  по одному персонажу на каждую;
- **все классы ростера**: коды 1..9 и 11, то есть 10 классов;
- **оба значения `gender`**: 0 и 1;
- **уровни 1 и 80** (границы) и ещё 21 промежуточный, всего 23 разных уровня;
- **гильдию и её отсутствие**: 48 членств и 10 персонажей без гильдии, иначе `LEFT JOIN` невозможно
  отличить от `INNER JOIN`;
- **смешанную гильдию**: `Restless Fools` (guildid 21) — боты и реальные игроки вместе; у
  остальных 20 гильдий по 2–3 бота;
- **ранги**: у всех 21 гильдий взяты все их строки `guild_rank` (105 строк), в членствах
  встречаются `rank` 0..4, и каждая строка `guild_member` находит себе `guild_rank` той же
  гильдии; у каждого `guild.leaderguid` персонаж тоже в выборке;
- **наличие и отсутствие талантов**: 985 строк `character_talent` у 50 персонажей, у 8 строк нет
  вовсе (15, 150, 328, 506, 2501..2505) — как на боевой базе у низкоуровневых. Семь строк у
  2507 помечены в файле как синтетические: на боевой базе у всех `specMask = 1` (одна сборка),
  а карточка считает очки по битам TAB_1 = 1 и TAB_2 = 2, поэтому вторая сборка и общий талант
  (`specMask = 3`) возможны только здесь. Из-за них у 2507 28 очков первой сборки и 13 второй
  вместо 22 по правилу уровня — это форма данных, а не билд персонажа
  (`discovery/endpoint/api/v1/characters/10-talent-points.sql`);
- **две группы талантов**: у 2507 `talentGroupsCount = 2` и `activeTalentGroup = 1` — единственное
  место, где `02-characters.sql` отдаёт не выгруженное значение, а выражение. На боевой базе у
  всех 2507 персонажей там 1 и 0, поэтому без этого поля `hasSecondBuild`/`activeSpec` карточки
  не чем было бы проверить; строки второй сборки у того же 2507 синтезированы по той же причине
  (`discovery/endpoint/api/v1/characters/11-active-spec.sql`);
- **ачивки и их отсутствие**: 1351 строка `character_achievement` у 55 персонажей, у 3 строк нет
  (2501 Auction, 2503 Testlure, 2505 Lurleen); каждый id ачивки находит строку
  `aowow_achievement` — из неё карточка берёт очки;
- **скиллы**: 1926 строк `character_skills`, 93 разных id; строк без персонажа нет, и у персонажей
  1 уровня скиллы есть — оружие и языки, поэтому блока «нет скиллов» в ответах не будет;
- **арену целиком**: 15 команд всех трёх брекетов (2×7, 3×3, 5×5), 23 членства у 17 персонажей,
  28 строк `character_arena_stats` у 18; 346 Zanlatha — капитан двух команд и член трёх;
  9 Merinna — рейтинг без команды (распущенная команда), этот блок обязан отдаваться и без
  команд; у каждого членства `personalRating` равен `matchMakerRating` строки своего брекета
  (брекет — таблица соответствий `type`↔`slot`, не `type - 2`);
- **бот-типы**: `playerbots_account_type` у 36 аккаунтов — 35 типа 1 (RNDbot) и 1 типа 2
  (AddClass, аккаунт 51 у 506 Amaneia); у 7 реальных игроков строки нет, и LEFT JOIN обязан
  оставить `botType` отсутствующим, а не `null`;
- **снаряжение всех 58 персонажей**: 919 надетых строк (`bag = 0 AND slot <= 19`) — у каждого
  персонажа сида что-то надето, пустой ответ `items: []` в интеграционных тестах не на чем
  проверять, поэтому он покрыт юнит-тестом; 487 разных `item_template` с заполненными колонками,
  которые читает endpoint; у каждой записи есть имя в каждой из восьми локалей `item_template_locale`
  (поэтому `?locale=` работает на сидах); у каждой надетой вещи разрешается иконка из
  `dbc_itemdisplayinfo`, и все id зачарований (`enchantments`, `socketBonus`), суффиксов
  (`randomPropertyId`) и сетов (`itemset`) находят строки в `aowow`;
- **поля ответа снаряжения**: 92 оружия с первой группой урона (вторую группу не носит никто —
  из 24 боевых шаблонов с `dmg_*2` ни один не надет, форму покрывает юнит-тест), 60 вещей с
  сокетами, у 58 из них заполнен `socketBonus`, 32 предмета из сетов (у 469 Elrothos их 7),
  4 инстанса с суффиксом (у 2507 Keles — «of the Bear» на поясе и плаще), 328 инстансов с
  наложенным зачарованием; 25 персонажей носят хотя бы одну вещь с сокетом (5 сокетов и 5
  бонусов у 47 Adnin).
- **талантовый справочник целиком**: `aowow_talents`, `dbc_talent` и `dbc_talenttab` выгружены
  полностью (2358 / 892 / 33 строки), поэтому `/catalog/talent-trees` отвечает все 30 классовых
  деревьев (829 узлов без трёх пет-деревьев охотника), а каждый выученный талант ростера
  находит строку `aowow_talents` с ценой ранка и позицией; у каждого ранк-спелла этих деревьев
  есть строка `dbc_spell` с описанием и иконка в `dbc_spellicon` (675 иконок, 2695 спеллов —
  2310 ранк-спеллов плюс 385 из замыкания по токенам `$NNNN`, `05-spelldata.sql`), а `spellData`
  резолвит свои `durationId`/`radiusId` по сидам 28/29 — замыкание проверяет
  `discovery/endpoint/api/v1/talents/04-verify-fixtures.sql`. Формы, которой
  на ростере нет, сид не изображает: `dbc_talent.reqRank = 0` у одноранговых целей и две битые
  ссылки prereq (1409, 1994) приехали как есть с боевой базы; многострочных описаний — 21.

## Фикстуры входа (`15-account-auth.sql`)

Файл написан руками и в `manifest.tsv` не перечислен: на боевой базе тестовых аккаунтов нет, а
копировать боевые строки означало бы закоммитить настоящие SRP6-хэши чужих паролей. id фикстур
начинаются с 9001 — выгруженные аккаунты занимают диапазон до 254, — и ни один персонаж сида
им не принадлежит; это проверяет
`discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql`.

Зачем нужен каждый аккаунт:

| id | имя | пароль | что проверяет |
|---|---|---|---|
| 9001 | `TESTUSER` | `passuser` | обычный игрок: строки `account_access` нет вовсе → `gmlevel` 0, `last_login` заполнен |
| 9002 | `TESTGM` | `passgm` | `gmlevel` 2 на `RealmID -1` (все реали), `last_login` NULL → поля в ответе нет, `locale` `ruRU` |
| 9003 | `TESTADMIN` | `passadmin` | `gmlevel` 3 |
| 9004 | `TESTREALM` | `passrealm` | granting только на `RealmID 1`: при `API_AUTH_REALM_ID=-1` уровень 0, при `1` — уровень 2 |
| 9005 | `TESTLOCKED` | `passlocked` | `locked = 1` → 403 |
| 9006 | `TESTBANNED` | `passbanned` | бессрочный бан (`bandate = unbandate = 0`) → 403 |
| 9007 | `TESTEXPIRED` | `passexpired` | бан в прошлом: строка есть, `unbandate` пройден → вход разрешён |
| 9008 | `RNDBOT9001` | `passbot` | правило бота `rndbot%` → 403 |
| 9009 | `TESTUNFLAG` | `passunflag` | `active = 0` при будущем `unbandate`: сервер решает по `unbandate`, поэтому бан действует |
| 9010 | `TESTMULTI` | хэш обнулён | две строки `account_access` (`RealmID -1` уровень 1 и `RealmID 4` уровень 3) — `MAX()` обязателен, join умножил бы строку; войти нельзя намеренно |

Плюс две строки `ip_banned` на адресах из TEST-NET-2 (RFC 5737): `198.51.100.7` забанен,
`198.51.100.8` забанен в прошлом.

Пары `salt`/`verifier` считает тот же код, что и API (`internal/auth/srp6.go`); программа,
которая их печатает, лежит в `discovery/endpoint/api/v1/auth/README.md`. Те же пары записаны
векторами в `internal/auth/srp6_test.go` и hex-константами в
`02-verify-auth-fixtures.sql`: если SRP6-код поменяется, перестанут сходиться и тест, и проверка
сида. Пароли фикстур открыты в этом файле и в комментарии самого сида — вход SRP6 не различает
регистр ни имени, ни пароля, так что `testuser`/`passuser` работает так же, как `TESTUSER`.

Списки членств в сидах частичные по замыслу: строки `arena_team_member` и `guild_member` есть
только для отобранных персонажей — полная замкнутость аренных составов потянула бы за собой
ещё ~90 персонажей. Замыкается только то, без чего карточка сломается: `captainGuid` каждой
экспортированной команды — тоже персонаж сида (шесть капитанов 29, 468, 469, 1737, 1775, 1866
добавлены в `manifest.tsv` ради этого).

## Как изменять выборку

1. Добавить нужную строку в `manifest.tsv` (`kind` = `character` или `account`, `id` из боевой
   базы; колонка `note` — только для ревью, скрипт её игнорирует).
2. `make seed-gen` — нужны `RESEARCH_DB_HOST`, `RESEARCH_DB_PORT`, `RESEARCH_DB_USER`,
   `RESEARCH_DB_PASSWORD` из окружения; в репозитории пароля нет.
3. Перезалить и проверить покрытие: `make testdb-reset && make testdb && make seed`, затем
   `discovery/endpoint/api/v1/characters/04-verify-fixtures.sql` (таблицы списка),
   `discovery/endpoint/api/v1/characters/09-verify-card-fixtures.sql` (таблицы карточки),
   `discovery/endpoint/api/v1/equipment/05-verify-fixtures.sql` (таблицы снаряжения) и
   `discovery/endpoint/api/v1/talents/04-verify-fixtures.sql` (таблицы талантов) — в них
   записаны ожидаемые числа строк, целостность замыкания и значения карточек для тестов.
4. Обновить ожидаемые числа там же и в этом файле, закоммитить `manifest.tsv` и `*.sql` одним
   коммитом.

Скрипт замыкает выборку сам: по id персонажей он добирает их аккаунты, гильдии целиком (сама
гильдия и все её ранги), членства, строки талантов, ачивок, скиллов и аренной статистики, команды
с капитанами и членствами, типы ботов и строки `aowow` под использованные ачивки и спеллы; для
снаряжения — надетые строки `character_inventory` и замыкание по ним: `item_instance`, колонки
`item_template`, которые читает endpoint, все локали имён этих предметов и `aowow`-строки иконок,
зачарований, суффиксов и сетов; для талантов — целиком `aowow_talents`, `dbc_talent` и
`dbc_talenttab` и замыкание по всем их спеллам: `dbc_spell` (колонки, которые читает endpoint,
плюс колонки эффектов `spellData`), `dbc_spellicon` и одношаговое замыкание по токенам `$NNNN`
описаний — `dbc_spellduration` и `dbc_spellradius` только по id из этих строк. Поэтому в `manifest.tsv` перечислены только персонажи и аккаунты
без персонажей. Вывод детерминированный: те же строки дают байт-в-байт те же файлы, и `git diff`
после `make seed-gen` показывает только реальные изменения.

## Секретов и персональных данных в сидах нет

Строки выгружает `scripts/make-seed.sh`, а не `mysqldump`, список колонок в нём явный:

- `account.salt` и `account.verifier` (хэши паролей) заменены константой `0x00…`, `session_key` и
  `totp_secret` не выгружаются;
- `email` и `reg_mail` — пустая строка, `last_ip` и `last_attempt_ip` — `127.0.0.1`;
- свободный текст игроков не выгружается: `guild.info`, `guild.motd`, `guild_member.pnote`,
  `guild_member.offnote`;
- состояние движка у персонажей (`exploredZones`, `equipmentCache`, `taximask`, `innTriggerId`) API
  не отдаётся: первые две колонки в список не входят, две последние получают константы `''` и `0`,
  потому что в схеме они `NOT NULL` без значения по умолчанию;
- из `aowow` для карточки выгружаются только числа (`aowow_achievement`: id и очки, `aowow_talents`:
  id, класс, ветка, позиции, спелл, ранг) — подписи карточки живут в словарях `internal/catalog`.
  Снаряжение и таланты берут из `aowow` и тексты: строку иконки (`dbc_itemdisplayinfo.inventoryIcon1`,
  `dbc_spellicon.iconPath`), имена зачарований, суффиксов и сетов и имена и описания ранк-спеллов
  талантов — все шесть loc-колонок этих текстов (`name_loc{0,2,3,4,6,8}`,
  `description_loc{0,2,3,4,6,8}`), потому что запрос выбирает колонку по локали с фолбэком на
  `loc0`; других источников иконок и текстов талантов на сервере нет
  (`discovery/endpoint/api/v1/equipment/02-icon.sql`,
  `discovery/endpoint/api/v1/talents/02-tree-catalog.sql`,
  `discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`); имена и описания содержат только
  игровые тексты (тултипы с кодами подстановки) и служебные пути иконок. Локализованные имена
  предметов (`item_template_locale.Name`) — игровые тексты из `acore_world`, в сидах они есть для
  всех восьми локалей, поэтому файлы сидов снаряжения не ASCII; loc-колонки `aowow` на сервере
  пусты или равны `loc0` (замер — discovery-файл локалей), поэтому в сидах они едут как есть
  (NULL/копии `loc0`) — честная фикстура под будущий импорт переводов; описания талантов
  многострочные приходят как есть (`\n` внутри значения), а `iconPath`
  содержит обратные слеши — `make-seed.sh` экранирует их для SQL-литералов;

Имена аккаунтов, гильдий и персонажей — игровые, из открытого ростера. Проверка «секретов нет» —
раздел `no secrets` в `04-verify-fixtures.sql`; там же проверяется, что все имена персонажей ASCII и
что хэши состоят из нулей.

Единственное исключение — `15-account-auth.sql`: его аккаунты выдуманы (TEST*, RNDBOT9001),
существуют только в тест-БД и не reachable на игровом сервере, а их SRP6-пары настоящие, потому
что без настоящих хэшей вход не проверить. Поэтому проверка нулевых хэшей в `04-verify-fixtures.sql`
покрывает аккаунты с id меньше 9000, а фикстуры входа проверяет отдельный файл —
`discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql`.

## Тайм-зона

`creation_date`, `logout_time`, `joindate`, `last_login` и остальные unix-колонки выгружаются и
загружаются с `SET SESSION time_zone = '+00:00'`, иначе `timestamp`-дефолты сдвигаются. Значения в
файлах совпадают с боевой базой, пересчёта нет. Карточка поэтому читает `creation_date` через
`UNIX_TIMESTAMP(...)` — DSN приложения часовой пояс не фиксирует.

## Загрузка

- `make testdb` — контейнер со схемами и структурой из `db/schema`;
- `make seed` — загрузка этих файлов пользователем root внутри контейнера (у пользователя `acore`
  только SELECT); `27-aowow-spell-talent.sql` на время своей загрузки снимает
  `STRICT_TRANS_TABLES`: у `dbc_spell` сотни NOT NULL-колонок без дефолта, выгружены только
  читаемые endpoint-ом, остальные должны грузиться нулями, а не отказом;
- повторная загрузка в ту же базу даёт duplicate key — нужен `make testdb-reset`;
- сами сиды читают `04-verify-fixtures.sql`, `09-verify-card-fixtures.sql` и тесты endpoint-ов.
