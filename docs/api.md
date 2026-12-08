# API acore-api

Краткое описание маршрутов и их параметров. Формальный контракт — `openapi.yaml`,
проверка против запущенного сервиса — `examples/curl.sh`. Общие правила закреплены
в `AGENTS.md`.

## Общие правила

- Успешный ответ — `{"data": ..., "meta": {...}}`; у одиночных объектов `meta` нет.
- Ошибки — RFC 9457, `application/problem+json`: `type`, `title`, `status`, `detail`
  (объяснение по-русски), `instance` (запрошенный путь). 404 на неизвестный путь и 405
  на неверный метод — в том же формате.
- Пагинация: `?page=` с 1, `?perPage=` от 1 до 100 (по умолчанию 50). Потолок — ошибка,
  а не молчаливое ограничение. Всего строк выборки — `meta.total`.
- Ключи JSON и параметры — lowerCamelCase. Даты — RFC3339 UTC (в списке персонажей дат нет,
  карточка отдаёт `creationDate` и `lastSeenAt`).
- Локаль: `?locale=`, allowlist `enUS deDE esES esMX frFR koKR ruRU zhCN zhTW`,
  молчание параметра — `API_DEFAULT_LOCALE`. Ответ echoes в `meta.locale`. Для `enUS`
  читаются базовые колонки `acore_*`, для остальных — таблицы `*_locale` (в списке персонажей
  и в карточке локализуемых полей пока нет: имена рас, классов, навыков и веток талантов —
  словари Go, у них одна варианта).
- Полей, которых нет в базе, в ответе нет вовсе: дата сдачи квестов, история боёв арены,
  банк гильдии, трансмог, рейдовые логи. Это же правило к блокам карточки — `guild` у персонажа
  без гильдии отсутствует, а не `null`.
- Неизвестные query-параметры игнорируются; известные, но недопустимые — 400.

## Служебные маршруты

| маршрут | смысл |
| --- | --- |
| `GET /healthz` | процесс жив; база не проверяется. `{"status":"ok"}` |
| `GET /readyz` | процесс готов; каждый запрос делает `PING` базе. `{"status":"ok","db":{"ok":true,"latencyMs":1}}`, при отказе базы — 503 в problem+json |

## `GET /api/v1/characters`

Список персонажей. Карточка:

| поле | тип | откуда |
| --- | --- | --- |
| `id` | int | `characters.guid` |
| `name` | string | `characters.name` |
| `level` | int | `characters.level` |
| `gender` / `genderName` | int / string | `characters.gender` + словарь (0 `Male`, 1 `Female`) |
| `race` / `raceName` | int / string | `characters.race` + словарь (`Human`, `Orc`, ...) |
| `faction` | string | выводится из расы: `Alliance` или `Horde`, колонки в базе нет |
| `class` / `className` | int / string | `characters.class` + словарь (`Warrior`, `DeathKnight`, ...) |
| `isBot` | bool | `acore_auth.account.username LIKE 'rndbot%'` |
| `guild` | объект `{id, name}` | `guild_member` → `guild`; отсутствует у безгильдийных |

### Параметры

| параметр | значения | умолчание | ошибка |
| --- | --- | --- | --- |
| `page` | целое ≥ 1 | 1 | 400 |
| `perPage` | целое 1..100 | 50 | 400 |
| `sort` | `id`, `name`, `level`, `gender`, `race`, `class`, `isBot`, `guildName` | `id` | 400 |
| `order` | `asc`, `desc` | `asc` | 400 |
| `locale` | allowlist локалей | `API_DEFAULT_LOCALE` | 400 |
| `race` | 1..21 | — | вне диапазона 400; в диапазоне без персонажей (9, 12..21) — пустой список |
| `class` | 1..11 | — | вне диапазона 400; 10 не используется — пустой список |
| `gender` | 0 или 1 | — | иначе 400 |
| `guildId` | целое > 0 | — | иначе 400; несуществующая гильдия — пустой список |
| `guildName` | непустая строка, подстрока имени гильдии, регистронезависимо и безразлично к ударениям; `%`, `_` и `\` — часть термина | — | пустая/пробелы — 400; нет совпадений (в том числе термин длиннее 24 символов) — пустой список |
| `name` | непустая строка, подстрока имени, регистронезависимо; `%`, `_` и `\` — часть термина | — | пустая/пробелы — 400; нет совпадений (в том числе термин длиннее 12 символов) — пустой список |
| `isBot` | `all`, `true`, `false` | `all` | иначе 400 |

Сортировка: вторичный ключ — `id` в том же направлении, страницы стабильны. По
`guildName` безгильдийные идут первыми при `asc` и последними при `desc` (порядок NULL
в MySQL). По `faction` сортировки нет — это производное поле.

`name` и `guildName` устроены одинаково: подстрока (`%термин%`), спецсимволы LIKE из ввода
пользователя экранируются (`?name=%` и `?guildName=%` ищут символ `%`, а не «все строки»), к
нижнему регистру приводятся обе стороны `LIKE`, так что `?name=adn`, `?name=ADN` и `?name=AdN`
дают одну и ту же выборку. Разными остаются колонки, и различие их коллаций видно наружу:
`characters.name` — `utf8mb4_bin` (`varchar(12)`), `guild.name` — `utf8mb4_unicode_ci`
(`varchar(24)`). Поиск по имени персонажа потому чувствителен к написанию: `LOWER` складывает
регистр (`É` и `é` — одно написание), но `é` не приравнивается к `e`, и имя в поиске надо
писать так, как оно хранится. Поиск по гильдии, наоборот, нечувствителен и к регистру, и к
ударениям: `cafe` находит гильдию `Café`, а `?guildName=dyn`, `?guildName=DYN` и
`?guildName=Dyn` дают одну выборку и без `LOWER` — он оставлен, чтобы оба поисковых предиката
были одинаковыми и результат не зависел от того, в какую коллацию разрешится сравнение.
Термин длиннее своей колонки (13 символов для имени, 25 для гильдии) совпасть не может — это
пустой список.

Совпадение подстрочное, индекс `idx_name` при ведущем `%` не используется; на объёме приватки
поиск по именам — scan, ускорение — отдельная задача. По гильдии скана ростера нет: план читает
`guild` (индекса на `guild.name` тоже нет, но таблица маленькая) и спускается через
`guildid_key`. Подстрока находит и лишнее — `?guildName=of` это восемь гильдий сразу; если нужна
ровно одна, для этого `?guildId=`, а персонажи без гильдии через `?guildName=` не находятся никогда
(у них `g.name` — `NULL`). `meta.total` описывает ровно ту же отфильтрованную выборку, что и
страница, фильтры комбинируются как обычно (`?name=ke&guildName=restless&isBot=false`).

### Примеры

```sh
curl 'http://127.0.0.1:8080/api/v1/characters'
curl 'http://127.0.0.1:8080/api/v1/characters?page=2&perPage=10'
curl 'http://127.0.0.1:8080/api/v1/characters?sort=level&order=desc&perPage=5'
curl 'http://127.0.0.1:8080/api/v1/characters?isBot=false&guildName=Restless%20Fools'
curl 'http://127.0.0.1:8080/api/v1/characters?race=4&class=11'
curl 'http://127.0.0.1:8080/api/v1/characters?guildId=21&sort=guildName'
curl 'http://127.0.0.1:8080/api/v1/characters?name=ke&sort=name'
curl 'http://127.0.0.1:8080/api/v1/characters?name=ADNIN'
curl 'http://127.0.0.1:8080/api/v1/characters?name=a&isBot=false&perPage=10'
# одна строка поиска по гильдии находит несколько гильдий и их персонажей
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=dyn&sort=guildName'
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=restless&name=ke'
# %25 — это символ "%": он ищется как обычный символ, поэтому список пустой
curl 'http://127.0.0.1:8080/api/v1/characters?name=%25'
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=%25'
```

Ответ (сокращённо):

```json
{
  "data": [
    {
      "id": 2507,
      "name": "Keles",
      "level": 31,
      "gender": 0,
      "genderName": "Male",
      "race": 10,
      "raceName": "BloodElf",
      "faction": "Horde",
      "class": 2,
      "className": "Paladin",
      "isBot": false,
      "guild": { "id": 21, "name": "Restless Fools" }
    }
  ],
  "meta": { "page": 1, "perPage": 50, "total": 58, "locale": "enUS", "sort": "id", "order": "asc" }
}
```

Ошибка:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters?race=99'
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "параметр race должен быть целым от 1 до 21: \"99\"",
  "instance": "/api/v1/characters"
}
```

Пустой поисковый термин (`?name=`, как и `?guildName=`) — та же форма ошибки, `%20` это пробел:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters?guildName=%20'
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "параметр guildName не может быть пустым",
  "instance": "/api/v1/characters"
}
```

## `GET /api/v1/characters/{id}` и `GET /api/v1/characters/by-name/{name}`

Карточка персонажа: то, что уже есть в списке, плюс внешность, время, экономика, счётчики
PvP, сводка ачивок, гильдия с рангом, команды и рейтинги арены, навыки и таланты по сборкам
и веткам. Ответ — объект без `meta`: у единственной строки нет ни страницы, ни сортировки.

Семь отдельных запросов вместо одного joined-запроса — план и разбор в
`discovery/endpoint/api/v1/characters/07-card.sql`: у блоков своя кардинальность
(один-ко-многим), joined-запрос размножил бы строки базы и заставил бы считать `COUNT(DISTINCT)`
на группе, которая не обязана быть непустой. Имена и ярлыки (`raceName`, `categoryName`,
`bracket`, `treeName`, `rankName`, `botTypeName`) даёт код из `internal/catalog`, из справочника
`aowow` читаются только числа — вес ачивок, номер ветки и цена таланта в очках. Словарь
`aowow` — единственный пригодный каталог ачивок на этом сервере:
`acore_world.achievement_criteria_*` пусты, а `aowow_achievement` в неё не перенесены
(`08-dictionaries.sql`, 4).

Таланты — `talents.specs[]`: сборка, сумма потраченных в ней очков и ветки, в которые эти
очки потрачены. `spec` — бит поля `character_talent.specMask`: 1 у первой сборки, 2 у второй.
Имен у сборок сервер не хранит, а `character_action` нумерует их от 0, поэтому бит и отдаётся.
Очки — сумма `aowow_talents.rank` строк персонажа, разложенная по битам `specMask`, а не по
его значению: `character_talent` хранит заклинание один раз на персонажа
(`PRIMARY KEY (guid, spell)`), а `specMask` — это множество сборок, где оно изучено, так что
значение 3 означает «в обеих сборках», а не третью
(`discovery/endpoint/api/v1/characters/10-talent-points.sql`).
Ветка, в которой сборка не потратила ни очка, из списка убрана, как и сборка без деревьев;
непотраченные очки не отдаются — у всей этой базы одна сборка, и делить остаток между двумя
не по чему. В примере выше вторая сборка Keles (и вся его ветка Holy) синтезирована сидами:
на боевой базе `specMask` везде 1. У 346 Zanlatha сборки одна — `{spec: 1, points: 71}` с
`Frost 53` и `Unholy 18`; ветка `Blood` отсутствует, потому что очков в ней нет.

Про сами сборки карточка говорит двумя полями верхнего уровня, а не внутри `talents`:
`hasSecondBuild` — `characters.talentGroupsCount > 1`, открыта ли вторая сборка (есть у
каждого персонажа, `false` — тоже ответ), и `activeSpec` — сборка, в которой персонаж стоит
(`characters.activeTalentGroup + 1`, та же нумерация битом, что `specs[].spec`). Поля не
внутри блока: колонки `characters` есть и у того, кто не изучил ни одного таланта, а блок
`talents` у такого персонажа отсутствует. `activeSpec` отсутствует, когда второй сборки нет:
на этой базе у всех 2507 персонажей `talentGroupsCount = 1` и `activeTalentGroup = 0`, то есть
поле было бы константой сервера, а не свойством персонажа
(`discovery/endpoint/api/v1/characters/11-active-spec.sql`). Вторая сборка может быть открыта
и не содержать очков — тогда `activeSpec` называет сборку, которой нет в `specs`. Переключение
сборок строки не перемаркировывает: `specMask` — множество, поэтому идентификатор сборки
устойчив и «меняются ли сборки местами» — нет.

Блок отсутствует целиком, если данных нет: `guild` у персонажа без гильдии, `achievements`
без строк `character_achievement`, `arena` когда нет ни команд, ни рейтингов, `talents` когда
таланты не изучены, `botType` когда у аккаунта нет строки `playerbots_account_type` (у обычных
игроков её нет). Единственное `null`-поле — `lastSeenAt`: `logout_time = 0` означает «нет записи
о выходе». `skills` есть всегда: и у персонажа 1-го уровня есть строчки оружия и языков.
Незнакомый код остаётся в ответе кодом без имени — `CharacterCard` так же.

Поиск по имени — совпадение целиком (`LOWER(c.name) = LOWER(?);`), а не подстрока: `Keles`,
`kElEs` и `KELES` находят одного и того же персонажа, а `?name=` в списке — это поиск, там
подстрока нужна. Сегмент пути проверяется как игровое правило имени: одна-двенадцать латинских
букв (`varchar(12)`, буквальных имён сервер не хранит) — иначе 400; неизвестное имя из допустимых
букв — 404. `?locale=` на карточку не влияет (словари имеют одну варианту текста), параметр
принимается и игнорируется, как и у списка.

### Примеры

```sh
curl 'http://127.0.0.1:8080/api/v1/characters/2507'
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles'
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/keles'
# 506 Amaneia: бот, без гильдии, талантов и арены
curl 'http://127.0.0.1:8080/api/v1/characters/506'
# 346 Zanlatha: три команды, он капитан двух из них
curl 'http://127.0.0.1:8080/api/v1/characters/346'
# 112 Idonleron: личный рейтинг 3v3 и 5v5 при команде только 5v5
curl 'http://127.0.0.1:8080/api/v1/characters/112'
# 9 Merinna: рейтинг есть, команды нет (состав распущен)
curl 'http://127.0.0.1:8080/api/v1/characters/9'
```

Ответ для 2507 (сокращённо: из 34 строк `skills` показаны две — первая блока и первая
строка следующей категории; блок отсортирован по категории справочника, внутри категории
по id навыка):

```json
{
  "data": {
    "id": 2507,
    "name": "Keles",
    "level": 31,
    "gender": 0,
    "genderName": "Male",
    "race": 10,
    "raceName": "BloodElf",
    "faction": "Horde",
    "class": 2,
    "className": "Paladin",
    "skin": 7,
    "face": 2,
    "hairStyle": 2,
    "hairColor": 7,
    "facialStyle": 1,
    "creationDate": "2026-03-26T14:28:44Z",
    "online": false,
    "lastSeenAt": "2026-05-01T14:24:08Z",
    "timePlayedSeconds": 187414,
    "levelTimeSeconds": 5521,
    "moneyCopper": 134289,
    "pvp": { "honorPoints": 815, "honorPointsToday": 393, "kills": 46, "killsToday": 17 },
    "achievements": { "count": 30, "points": 300 },
    "guild": { "id": 21, "name": "Restless Fools", "rank": 0, "rankName": "Guild Master", "isLeader": true },
    "skills": [
      { "skill": 43, "skillName": "Swords", "category": 6, "categoryName": "Weapons", "value": 150, "max": 155 },
      { "skill": 184, "skillName": "Retribution", "category": 7, "categoryName": "Class", "value": 155, "max": 155 }
    ],
    "talents": {
      "specs": [
        {
          "spec": 1,
          "points": 28,
          "trees": [
            { "tab": 0, "treeName": "Holy", "points": 7 },
            { "tab": 1, "treeName": "Protection", "points": 5 },
            { "tab": 2, "treeName": "Retribution", "points": 16 }
          ]
        },
        {
          "spec": 2,
          "points": 13,
          "trees": [
            { "tab": 0, "treeName": "Holy", "points": 10 },
            { "tab": 1, "treeName": "Protection", "points": 2 },
            { "tab": 2, "treeName": "Retribution", "points": 1 }
          ]
        }
      ]
    },
    "hasSecondBuild": true,
    "activeSpec": 2,
    "isBot": false
  }
}
```

Длительности — секунды как их хранит сервер (`totaltime`, `leveltime`), деньги — медь,
`creationDate` — RFC3339 UTC (`creation_date` читается как `UNIX_TIMESTAMP`: TIMESTAMP-колонка
зависит от часовой сессии, а DSN сервиса её не задаёт). `arena` в этом примере нет; у 346
Zanlatha она выглядит так — `bracket` это ключ словаря для кода `type`, а не арифметика
(`type` 2/3/5 ↔ слот 0/1/2):

```json
{
  "arena": {
    "teams": [
      { "id": 35, "name": "Azeroth Athletes", "type": 2, "bracket": "2v2", "rating": 1614, "isCaptain": true },
      { "id": 11, "name": "Twix", "type": 3, "bracket": "3v3", "rating": 1276, "isCaptain": false },
      { "id": 49, "name": "Victorious", "type": 5, "bracket": "5v5", "rating": 1976, "isCaptain": true }
    ],
    "brackets": [
      { "slot": 0, "bracket": "2v2", "mmr": 1614, "maxMmr": 1614 },
      { "slot": 1, "bracket": "3v3", "mmr": 1276, "maxMmr": 1500 },
      { "slot": 2, "bracket": "5v5", "mmr": 1976, "maxMmr": 1976 }
    ]
  }
}
```

Личный рейтинг `mmr` и рейтинг команды `rating` — разные колонки, которые у этих составов
просто совпали числами: правилом это не является, и обе половины блока живут независимо.

У 112 Idonleron команда только 5v5, а личные рейтинги — в двух бригадах: половина `brackets`
не зависит от половины `teams`, в базе есть и то, и другое по отдельности.
```json
{
  "arena": {
    "teams": [
      { "id": 140, "name": "A Team", "type": 5, "bracket": "5v5", "rating": 1218, "isCaptain": false }
    ],
    "brackets": [
      { "slot": 1, "bracket": "3v3", "mmr": 1684, "maxMmr": 1684 },
      { "slot": 2, "bracket": "5v5", "mmr": 1218, "maxMmr": 1500 }
    ]
  }
}
```

У 9 Merinna команда распущена и от персонажа осталась только строка рейтинга — `teams`
в блоке нет вовсе:

```json
{ "arena": { "brackets": [ { "slot": 0, "bracket": "2v2", "mmr": 1082, "maxMmr": 1500 } ] } }
```

Ошибки:

```sh
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Nosuchchar'   # 404, имя из допустимых букв
curl 'http://127.0.0.1:8080/api/v1/characters/by-name/Kevin2'       # 400: цифра вне правила имени
curl 'http://127.0.0.1:8080/api/v1/characters/0'                    # 400: guid начинается с 1
```

```json
{
  "type": "about:blank",
  "title": "Bad Request",
  "status": 400,
  "detail": "имя персонажа должно состоять из одной-двенадцати латинских букв: \"Kevin2\"",
  "instance": "/api/v1/characters/by-name/Kevin2"
}
```

Та же форма у `GET /api/v1/characters/0` — `идентификатор персонажа должен быть целым больше
нуля: "0"`, и у неизвестного id: `Персонаж с идентификатором 999999 не найден`. Нерусское
написание имени (`Келес`) — 400: буквальный `varchar(12)` латиницей, сервер таких имён не хранит.

## Справочники: `GET /api/v1/catalog/{races,classes,genders}`

Словари рас, классов и пола (`internal/catalog`) для селектов панели фильтров:
`value = code`, `label = name`. Данные статичные, база не опрашивается — 500 у
справочников нет.

| маршрут | записи | содержимое |
| --- | --- | --- |
| `GET /api/v1/catalog/races` | `{code, name, faction}` | 10 играбельных рас, id 1..11 без 9 |
| `GET /api/v1/catalog/classes` | `{code, name}` | 10 классов, id 1..11 без 10 (в WotLK не используется) |
| `GET /api/v1/catalog/genders` | `{code, name}` | 0 `Male`, 1 `Female` |

- Порядок — по возрастанию `code`; список всегда полный, пагинации нет.
- `meta` у справочников — `{total, locale}`: число записей и echo локали.
- Единственный параметр — `locale` (allowlist, иначе 400). Имена записей — ключи
  словаря на английском: локализованных таблиц рас/классов/пола в базе нет, локаль
  на ответ не влияет.
- NPC-расы (9, 12..21) и неиспользуемый класс 10 в справочники не входят, но
  фильтрами списка персонажей остаются валидными значениями (пустой список).

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/races'
curl 'http://127.0.0.1:8080/api/v1/catalog/classes?locale=ruRU'
```

Ответ `/api/v1/catalog/races` (сокращённо):

```json
{
  "data": [
    { "code": 1, "name": "Human", "faction": "Alliance" },
    { "code": 4, "name": "NightElf", "faction": "Alliance" },
    { "code": 11, "name": "Draenei", "faction": "Alliance" }
  ],
  "meta": { "total": 10, "locale": "enUS" }
}
```

## Справочник гильдий: `GET /api/v1/catalog/guilds`

Полный список гильдий парами `{id, name}` — источник автодополнения для фильтров
списка персонажей `?guildName=`/`?guildId=`. В отличие от словарей рас/классов/пола
этот справочник читает таблицу `acore_characters.guild` на каждый запрос, поэтому
у него бывает и 500 (подробности — только в логе).

- Записи — ровно `{id, name}`: `id` = `guild.guildid` (значение `?guildId=`),
  `name` = `guild.name` (значение `?guildName=`). Численность, фракция, герб и
  дата основания здесь намеренно отсутствуют — это поля будущей карточки
  `GET /api/v1/guilds/{id}`, как и `motd`/`info`.
- Без фильтров и без пагинации: на приватном сервере это десятки-сотни строк,
  фронт забирает список целиком и ищет сам. `meta` — `{total, locale}`.
- Порядок — `guild.name` (`utf8mb4_unicode_ci`: регистр и ударения не важны),
  вторичный ключ — `guildid` (на имя нет UNIQUE-индекса).
- Единственный параметр — `locale` (allowlist, иначе 400). Имена гильдий нигде
  не локализуемы, локаль только проверяется и возвращается в `meta.locale`.

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/guilds'
```

Ответ (сокращённо):

```json
{
  "data": [
    { "id": 8, "name": "Apocalyptic Lament" },
    { "id": 6, "name": "Border Knights" },
    { "id": 21, "name": "Restless Fools" }
  ],
  "meta": { "total": 21, "locale": "enUS" }
}
```
