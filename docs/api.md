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
- Ключи JSON и параметры — lowerCamelCase. Даты — RFC3339 UTC (в списке персонажей дат нет).
- Локаль: `?locale=`, allowlist `enUS deDE esES esMX frFR koKR ruRU zhCN zhTW`,
  молчание параметра — `API_DEFAULT_LOCALE`. Ответ echoes в `meta.locale`. Для `enUS`
  читаются базовые колонки `acore_*`, для остальных — таблицы `*_locale` (в списке
  персонажей локализуемых полей пока нет).
- Полей, которых нет в базе, в ответе нет вовсе: дата сдачи квестов, история боёв арены,
  банк гильдии, трансмог, рейдовые логи. Это же правило к `guild` у персонажа без
  гильдии — поле отсутствует, а не `null`.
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
      "gender": 1,
      "genderName": "Female",
      "race": 4,
      "raceName": "NightElf",
      "faction": "Alliance",
      "class": 11,
      "className": "Druid",
      "isBot": false,
      "guild": { "id": 21, "name": "Restless Fools" }
    }
  ],
  "meta": { "page": 1, "perPage": 50, "total": 51, "locale": "enUS", "sort": "id", "order": "asc" }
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
