# API acore-api

Краткое описание маршрутов и их параметров. Формальный контракт — `openapi.yaml`,
проверка против запущенного сервиса — `examples/curl.sh`. Общие правила закреплены
в `AGENTS.md`.

## Общие правила

- Успешный ответ — `{"data": ..., "meta": {...}}`; у одиночных объектов `meta` нет.
- Ошибки — RFC 9457, `application/problem+json`: `type`, `title`, `status`, `detail`
  (объяснение по-английски, это текст контракта), `instance` (запрошенный путь). 404 на
  неизвестный путь и 405 на неверный метод — в том же формате.
- Пагинация: `?page=` с 1, `?perPage=` от 1 до 100 (по умолчанию 50). Потолок — ошибка,
  а не молчаливое ограничение. Всего строк выборки — `meta.total`.
- Ключи JSON и параметры — lowerCamelCase. Даты — RFC3339 UTC (в списке персонажей дат нет,
  карточка отдаёт `creationDate` и `lastSeenAt`).
- Локаль: `?locale=`, allowlist `enUS deDE esES esMX frFR koKR ruRU zhCN zhTW`,
  молчание параметра — `API_DEFAULT_LOCALE`. Ответ echoes в `meta.locale`. Текст и его
  локализация берутся из своего источника: для текстов `acore_*` — базовые колонки (enUS)
  и таблицы `*_locale`, для текстов `aowow` — его loc-колонки `*_loc{0,2,3,4,6,8}`
  (enUS, frFR, deDE, zhCN, esES, ruRU) с фолбэком на `loc0`; колонок koKR/esMX/zhTW в
  `aowow` нет, они читают `loc0` (`discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`).
  В списке персонажей и в карточке локализуемых полей нет: имена рас, классов, навыков и
  веток талантов — словари Go, у них одна варианта; имена предметов в экипировке
  локалируются `item_template_locale`; loc-колонки `aowow` на этом сервере пусты, поэтому
  справочные тексты (`aowow`) отвечаются на enUS при любой локали.
- Полей, которых нет в базе, в ответе нет вовсе: дата сдачи квестов, история боёв арены,
  банк гильдии, трансмог, рейдовые логи, вставленные в сокеты камни, пресеты экипировки.
  Это же правило к блокам карточки — `guild` у персонажа
  без гильдии отсутствует, а не `null`.
- Неизвестные query-параметры игнорируются; известные, но недопустимые — 400.
- Кроме служебных маршрутов, справочников и входа, все маршруты требуют
  `Authorization: Bearer <token>` — см. «Авторизацию» ниже.

## Авторизация

Токен выдаёт `POST /api/v1/auth/token` по логину и паролю игрового аккаунта из
`acore_auth`. Паролей в базе нет: у строки аккаунта есть SRP6-пара — `salt` и
`verifier = g^x mod N`, где `x = H(salt | H(ИМЯ | ":" | ПАРОЛЬ))`, H — SHA1. Вход проверяется
пересчётом верификатора по имени, паролю и соли строки — это ровно то, что делает authserver
при регистрации (`internal/auth/srp6.go`, разбор — `discovery/endpoint/api/v1/auth/README.md`).
Имя и пароль при этом не различают регистр: сервер создаёт хеш от заглавных букв обеих половин.

Открытые маршруты — allowlist, новый эндпоинт закрыт, пока его не назовут в том же месте,
где он появляется (`cmd/api/app.go`, `publicRoutes()`):

| маршрут | почему открыт |
| --- | --- |
| `GET /healthz`, `GET /readyz` | пробы процесса, их вызывает оркестратор |
| `GET /api/v1/catalog/*` | словари рас, классов, пола, слотов экипировки и типов инвентаря, список гильдий |
| `POST /api/v1/auth/token` | вход; он и выдаёт токен |

Непринятый запрос отвечает 401 в problem+json и заголовком `WWW-Authenticate` — схема плюс
`error`, как в RFC 7235: `error="invalid_request"`, когда токена нет (или прислана другая схема),
`error="invalid_token"`, когда токен прислан, но не принят (просрочен, чужая подпись, чужой
издатель, аккаунт удалён). Маршрут входа отвечает своим `error="invalid_request"` — там
непройденная пара имя/пароль, а не токен.
`API_AUTH_ENABLED=false` выключает авторизацию целиком — так запускают API локально и так его
проверяют тесты контракта.

### `POST /api/v1/auth/token`

```bash
curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
     -H 'Content-Type: application/json' \
     -d '{"username":"TESTUSER","password":"passuser"}'
```

```json
{"data":{"token":"eyJhbGciOiJIUzI1NiIs...",
          "tokenType":"Bearer",
          "issuedAt":"2026-12-08T11:00:00Z",
          "expiresAt":"2026-12-08T12:00:00Z",
          "account":{"id":9001,"username":"TESTUSER","gmlevel":0,"gmlevelName":"Player",
                     "isBot":false,"locale":"enUS","expansion":2,
                     "expansionName":"WrathOfTheLichKing"}}}
```

- `400` — тело не JSON, или `username`/`password` пустые, или имя длиннее 32 символов
  (`account.username`);
- `401` `Invalid username or password` — одна формулировка на неизвестное имя и на неверный
  пароль, и SRP6 считается в обоих случаях, так что ответ нельзя различить ни по тексту,
  ни по времени;
- `403` — аккаунт заблокирован (`account.locked`), забанен (`account_banned`), забанен адрес
  (`ip_banned`) или это бот-аккаунт (`username LIKE 'rndbot%'`);
- `429` — превышена норма попыток входа, `Retry-After` говорит, сколько секунд осталось;
- `500` — база не ответила; это не «неверный пароль».

Порядок проверок: бан адреса → пароль → блокировка → бот → бан аккаунта. Ответы про
блокировку и бан звучат только после верного пароля, чтобы перебор списка имён без паролей
ничего не узнавал.

### `GET /api/v1/auth/me`

Карточка аккаунта, названного токеном (`data` = тот же блок `account`, но прочитанный
целиком: у входа нет `joinDate`, `lastLoginDate` и `timePlayedSeconds`). Строка читается
заново, поэтому изменённые `gmlevel` и локаль видны без нового входа. Если аккаунт удалили,
подпись токена всё ещё верна, но ответ — 401: нужен новый вход.

### Токен

HS256 JWT на ключе `API_AUTH_SECRET`; внутри `sub` (id аккаунта), `username`, `gmlevel`,
`isBot`, `iss`, `iat`/`nbf`/`exp`. Проверяются подпись, алгоритм (только `HS256`), издатель и
срок. Сессий сервер не хранит: отозвать токен раньше `expiresAt` нельзя, поэтому срок короткий
(`API_AUTH_TOKEN_TTL`, по умолчанию 1 час). Уровень доступа в токене есть, но на доступ к
маршрутам пока не влияет — разделения эндпоинтов по `gmlevel` ещё нет.

Норму попыток входа API считает сам в памяти своего процесса (счётчики на адрес клиента и на
имя аккаунта): `account.failed_logins` и автоблокировку пишет authserver, а пользователь базы
имеет только `SELECT`. С двумя экземплярами API за балансировщиком нужен общий счётчик
(у `limiter` есть redis-драйвер).

### Настройки

| переменная | смысл |
| --- | --- |
| `API_AUTH_ENABLED` | `false` — API открыт (по умолчанию `true`) |
| `API_AUTH_SECRET` | ключ подписи, не короче 32 байт; только окружение или `.env`, флага нет |
| `API_AUTH_TOKEN_TTL` | срок токена, от 1 минуты до 24 часов (по умолчанию `1h`) |
| `API_AUTH_ISSUER` | издатель в `iss` и требование при проверке (по умолчанию `acore-api`) |
| `API_AUTH_REALM_ID` | реал, чей grant `account_access` учитываем; `-1` = все реали |
| `API_AUTH_LOGIN_RATE` | норма входа «лимит-период» (по умолчанию `10-M`) |
| `API_TRUSTED_PROXIES` | адреса/сети, чьему `X-Forwarded-For` верим; по умолчанию пусто — верим адресу соединения |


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
| `faction` | `all`, `Alliance`, `Horde` (регистр точный, как в поле `faction` ответа) | `all` | иначе 400; комбинация без строк (`faction=Horde&race=4`) и NPC-расы — пустой список |
| `guildId` | целое > 0 | — | иначе 400; несуществующая гильдия — пустой список |
| `guildName` | непустая строка, подстрока имени гильдии, регистронезависимо и безразлично к ударениям; `%`, `_` и `\` — часть термина | — | пустая/пробелы — 400; нет совпадений (в том числе термин длиннее 24 символов) — пустой список |
| `name` | непустая строка, подстрока имени, регистронезависимо; `%`, `_` и `\` — часть термина | — | пустая/пробелы — 400; нет совпадений (в том числе термин длиннее 12 символов) — пустой список |
| `isBot` | `all`, `true`, `false` | `all` | иначе 400 |

Сортировка: вторичный ключ — `id` в том же направлении, страницы стабильны. По
`guildName` безгильдийные идут первыми при `asc` и последними при `desc` (порядок NULL
в MySQL). По `faction` сортировки нет — это производное поле.

`faction` — фильтр по тому же производному полю, что поле `faction` карточки: это набор рас
(Alliance — 1, 3, 4, 7, 11; Horde — 2, 5, 6, 8, 10), значения регистра-точные, как в ответе.
NPC-расы (9, 12..21) не принадлежат ни одной фракции, поэтому `faction=` их не отдаёт никогда,
только `race=`. С `race` фильтр складывается как обычное пересечение: `faction=Horde&race=4` —
пустой список, а не 400, та же логика, что `race=9`.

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
curl 'http://127.0.0.1:8080/api/v1/characters?faction=Horde&perPage=5'
curl 'http://127.0.0.1:8080/api/v1/characters?faction=Alliance&isBot=false'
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
  "detail": "parameter race must be a whole number from 1 to 21: \"99\"",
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
  "detail": "parameter guildName cannot be empty",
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
  "detail": "a character name is one to twelve Latin letters: \"Kevin2\"",
  "instance": "/api/v1/characters/by-name/Kevin2"
}
```

Та же форма у `GET /api/v1/characters/0` — `a character id must be a whole number greater than
zero: "0"`, и у неизвестного id: `Character with id 999999 not found`. Нерусское
написание имени (`Келес`) — 400: буквальный `varchar(12)` латиницей, сервер таких имён не хранит.

## Экипировка: `GET /api/v1/characters/{id}/equipment` и `GET /api/v1/characters/by-name/{name}/equipment`

Надетые предметы персонажа: в `character_inventory` это строки `bag = 0` и `slot <= 19`
(`bag` — guid контейнера с предметом; строки с `bag = 0` выше слота 19 — остальные слоты сумок,
ячейки надетых сумок и банк, они в ответ не входят). Один joined-запрос; объекта пагинации нет —
в области экипировки не больше двадцати слотов, список всегда полный и упорядочен по `slot`,
в `meta` только `locale`. У персонажа без надетых вещей — `items: []`, а не отсутствующее поле.

- Код и ключ словаря идут парами: `quality`/`qualityName`, `invType`/`invTypeName`,
  `itemClass`/`itemClassName` и `itemSubclass`/`itemSubclassName` (subclass осмыслен только
  внутри class). Незнакомый код остаётся в ответе кодом без имени.
- Иконка — `icon`, имя файла в нижнем регистре без расширения (`aowow.dbc_itemdisplayinfo`);
  путь к файлу строит фронт: `/images/wow/icons/{tiny,small,medium,large}/<icon>.jpg`.
- Имя предмета локализуется `?locale=` через `item_template_locale` (для `enUS` — базовая
  колонка `item_template.name`). Справочные имена `aowow` (зачарование, суффикс, сет,
  бонус сокетов) читаются из `name_loc*` по локали с фолбэком на `loc0`; ячейки пусты —
  ответ enUS при любой локали (Known data gaps). Ключи словарей Go от локали не зависят.
- Полей, которых у предмета нет, в ответе нет: `durabilityCurrent`/`durabilityMax` — парой и
  только у вещей, которые могут носитьиться; `delay` и `damages` — только у оружия (`delay`
  идёт вместе с `damages`, у не-оружия это заполняющая тысяча шаблона); `containerSlots` —
  только у сумок; `armor` и `block` отдаются всегда (у остального — нули, `block` ненулевой
  только у щитов); сокеты, `socketBonus`, `enchant`, `randomProperty`, `set` — у тех, у кого
  они есть.
- `enchant` — зачарование, наложенное на экземпляр (первая группа `item_instance.enchantments`),
  `randomProperty` — случайный суффикс экземпляра (`randomPropertyId`). Это независимые поля,
  способные сосуществовать на одном предмете. Вставленные в сокеты камни не отдаются — они
  лежат в `enchantments` группами после первой (Known data gaps).
- Правила `{id}` и `{name}`, ошибки 400/404 — те же, что у карточки.

```sh
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/2507/equipment'
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles/equipment?locale=ruRU'
```

Ответ `/api/v1/characters/2507/equipment` (сокр.: 17 предметов, показаны четыре — шлем, пояс
с суффиксом, оружие и сумка):

```json
{
  "data": {
    "characterId": 2507,
    "characterName": "Keles",
    "items": [
      {
        "slot": 0, "slotName": "Head",
        "itemGuid": 6556266, "itemEntry": 4724,
        "name": "Humbert's Helm", "icon": "inv_helmet_20",
        "quality": 2, "qualityName": "Uncommon",
        "invType": 1, "invTypeName": "Head",
        "itemClass": 4, "itemClassName": "Armor",
        "itemSubclass": 2, "itemSubclassName": "LeatherArmor",
        "itemLevel": 30, "requiredLevel": 25,
        "durabilityCurrent": 39, "durabilityMax": 50,
        "armor": 76, "block": 0,
        "stats": [
          { "type": 7, "name": "Stamina", "value": 8 },
          { "type": 3, "name": "Agility", "value": 7 }
        ]
      },
      {
        "slot": 5, "slotName": "Waist",
        "itemGuid": 2479929, "itemEntry": 6594,
        "name": "Battleforge Girdle", "icon": "inv_belt_11",
        "quality": 2, "qualityName": "Uncommon",
        "invType": 6, "invTypeName": "Waist",
        "itemClass": 4, "itemClassName": "Armor",
        "itemSubclass": 3, "itemSubclassName": "MailArmor",
        "itemLevel": 28, "requiredLevel": 23,
        "durabilityCurrent": 27, "durabilityMax": 35,
        "armor": 108, "block": 0,
        "randomProperty": { "id": 1194, "name": "of the Bear" }
      },
      {
        "slot": 15, "slotName": "MainHand",
        "itemGuid": 10261993, "itemEntry": 13048,
        "name": "Looming Gavel", "icon": "inv_hammer_04",
        "quality": 3, "qualityName": "Rare",
        "invType": 13, "invTypeName": "Weapon",
        "itemClass": 2, "itemClassName": "Weapon",
        "itemSubclass": 4, "itemSubclassName": "OneHandMace",
        "itemLevel": 31, "requiredLevel": 26,
        "durabilityCurrent": 81, "durabilityMax": 90,
        "armor": 0, "block": 0,
        "delay": 2400,
        "damages": [ { "min": 33, "max": 62, "type": 0, "typeName": "Physical" } ],
        "stats": [
          { "type": 7, "name": "Stamina", "value": 6 },
          { "type": 3, "name": "Agility", "value": 3 }
        ]
      },
      {
        "slot": 19, "slotName": "Bag1",
        "itemGuid": 2565283, "itemEntry": 41600,
        "name": "Glacial Bag", "icon": "inv_misc_bag_enchantedrunecloth",
        "quality": 3, "qualityName": "Rare",
        "invType": 18, "invTypeName": "Bag",
        "itemClass": 1, "itemClassName": "Container",
        "itemSubclass": 0, "itemSubclassName": "Bag",
        "itemLevel": 80, "requiredLevel": 0,
        "armor": 0, "block": 0,
        "containerSlots": 22
      }
    ]
  },
  "meta": { "locale": "enUS" }
}
```

С предметом, у которого есть сокеты и бонус за них (47 Adnin, нагрудник 43410), и с наложенным
зачарованием (2507, кольчуга 3733) эти поля выглядят так:

```json
{
  "itemEntry": 43410,
  "sockets": [ { "color": 2, "colorName": "Red" }, { "color": 4, "colorName": "Yellow" } ],
  "socketBonus": { "id": 3310, "name": "+6 Intellect" }
}
```

```json
{
  "itemEntry": 3733,
  "enchant": { "id": 254, "name": "+25 Health" }
}
```

При `?locale=ruRU` имена предметов читаются из `item_template_locale` — шлем 2507 становится
`"Шлем Гумберта"`; коды и словари от локали не меняются, а справочные имена `aowow`
(суффикс, зачарование, сет) выбираются из loc-колонок с фолбэком на `loc0` — на этом
сервере они пусты, поэтому текст тот же.

## Таланты: `GET /api/v1/characters/{id}/talents` и `GET /api/v1/characters/by-name/{name}/talents`

Выученные таланты по сборкам — детальнее блока `talents` карточки, который остаётся
сводкой очков. Строка `character_talent` — один талант, выученный до своего высшего
ранга: `spellId` — заклинание этого ранга, `rank` — выученный ранг, и очки на таланте
равны `rank` (цена ранка — `aowow_talents.rank`, тот же счёт, что у карточки,
`discovery/endpoint/api/v1/characters/10-talent-points.sql`; суммы сборок и веток
совпадают с карточкой — это проверяет интеграционный тест).

- Сборки нумеруются битами `specMask` (`spec: 1`, `spec: 2`), как в блоке карточки;
  строка с битом 3 (например Spiritual Focus) принадлежит обеим сборкам и отдаётся
  в обеих. `hasSecondBuild` и `activeSpec` — две колонки талантовых групп `characters`
  (`discovery/endpoint/api/v1/characters/11-active-spec.sql`), правила те же, что у
  карточки: `activeSpec` есть только при двух группах и называет сборку в той же
  нумерации.
- Деревья сборки идут по `tab` (0/1/2), таланты дерева — по позиции сетки `(row, col)`.
  Имен деревьев в ответе нет: `tab` связывает ответ с `/catalog/talent-trees`, а по
  `talentId` из того же справочника фронт берёт имя, иконку и описания рангов.
- Пагинации нет (сборка вмещает не больше тридцати талантов), порядок фиксированный,
  `sort`/`order` не принимаются; `meta` — только `{locale}`.
- У персонажа без выученных талантов — `specs: []`, а не 404 и не отсутствующее поле:
  найден-то персонаж. Это отличие от карточки, где блок `talents` при нуле строк
  отсутствует.
- Правила `{id}` и `{name}`, ответы 400/404 — те же, что у карточки и экипировки.
- Ответ состоит из id и чисел — текстов в нём нет (имена и описания берёт справочник
  деревьев), `?locale=` проверяется и возвращается в `meta.locale`.

```sh
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/2507/talents'
curl -H "Authorization: Bearer $TOKEN" 'http://127.0.0.1:8080/api/v1/characters/by-name/Keles/talents'
```

Ответ `/api/v1/characters/2507/talents` (сокр.: у сборки 1 показано всё, у сборки 2 —
дерево 0 и дерево 2, дерево 1 опущено. Видны общие обеим сборкам записи с битом 3 —
Spiritual Focus 1432, Aura Mastery 1435 и Divine Favor 1433 в дереве 0, — и пара
Blessing of Might: талант 1407 в сборке 1 выучен до ранга 5 (spell 20105), в сборке 2 —
ранга 1 (spell 20101); `activeSpec: 2` — персонаж стоит во второй группе):

```json
{
  "data": {
    "characterId": 2507,
    "characterName": "Keles",
    "class": 2,
    "className": "Paladin",
    "hasSecondBuild": true,
    "activeSpec": 2,
    "specs": [
      {
        "spec": 1,
        "active": false,
        "points": 28,
        "trees": [
          {
            "tab": 0,
            "points": 7,
            "talents": [
              { "talentId": 1432, "spellId": 20208, "rank": 5, "maxRank": 5 },
              { "talentId": 1435, "spellId": 31821, "rank": 1, "maxRank": 1 },
              { "talentId": 1433, "spellId": 20216, "rank": 1, "maxRank": 1 }
            ]
          },
          {
            "tab": 1,
            "points": 5,
            "talents": [
              { "talentId": 2185, "spellId": 20266, "rank": 5, "maxRank": 5 }
            ]
          },
          {
            "tab": 2,
            "points": 16,
            "talents": [
              { "talentId": 1407, "spellId": 20105, "rank": 5, "maxRank": 5 },
              { "talentId": 1631, "spellId": 25957, "rank": 2, "maxRank": 2 },
              { "talentId": 1464, "spellId": 20335, "rank": 1, "maxRank": 3 },
              { "talentId": 1401, "spellId": 20045, "rank": 2, "maxRank": 2 },
              { "talentId": 1633, "spellId": 26016, "rank": 2, "maxRank": 2 },
              { "talentId": 1481, "spellId": 20375, "rank": 1, "maxRank": 1 },
              { "talentId": 1634, "spellId": 26023, "rank": 2, "maxRank": 2 },
              { "talentId": 1755, "spellId": 31866, "rank": 1, "maxRank": 3 }
            ]
          }
        ]
      },
      {
        "spec": 2,
        "active": true,
        "points": 13,
        "trees": [
          {
            "tab": 0,
            "points": 10,
            "talents": [
              { "talentId": 1432, "spellId": 20208, "rank": 5, "maxRank": 5 },
              { "talentId": 1444, "spellId": 20239, "rank": 3, "maxRank": 3 },
              { "talentId": 1435, "spellId": 31821, "rank": 1, "maxRank": 1 },
              { "talentId": 1433, "spellId": 20216, "rank": 1, "maxRank": 1 }
            ]
          },
          {
            "tab": 2,
            "points": 1,
            "talents": [
              { "talentId": 1407, "spellId": 20101, "rank": 1, "maxRank": 5 }
            ]
          }
        ]
      }
    ]
  },
  "meta": { "locale": "enUS" }
}
```

У персонажа без выученных талантов (506 Amaneia) и у персонажа с одной группой (346,
одна сборка, `activeSpec` отсутствует, 71 очко) ответ начинается так:

```json
{
  "data": {
    "characterId": 506,
    "characterName": "Amaneia",
    "class": 6,
    "className": "DeathKnight",
    "hasSecondBuild": false,
    "specs": []
  },
  "meta": { "locale": "enUS" }
}
```

## Справочники: `GET /api/v1/catalog/{races,classes,genders,equipment-slots,inventory-types}`

Словари `internal/catalog` для селектов панели фильтров и для подписей ответов:
`value = code`, `label = name`. Данные статичные, база не опрашивается — 500 у
справочников нет.

| маршрут | записи | содержимое |
| --- | --- | --- |
| `GET /api/v1/catalog/races` | `{code, name, faction}` | 10 играбельных рас, id 1..11 без 9 |
| `GET /api/v1/catalog/classes` | `{code, name}` | 10 классов, id 1..11 без 10 (в WotLK не используется) |
| `GET /api/v1/catalog/genders` | `{code, name}` | 0 `Male`, 1 `Female` |
| `GET /api/v1/catalog/equipment-slots` | `{code, name}` | 20 слотов области экипировки, коды 0..19 (`EQUIPMENT_SLOT_*`); слоты сумок 20..22, ячейки сумок и банк — не позиции экипировки |
| `GET /api/v1/catalog/inventory-types` | `{code, name}` | 29 типов инвентаря, коды 0..28 (`INVTYPE_*`), включая определённые движком, но не встречающиеся на сервере (24 Ammo, 27 Quiver) |

- Порядок — по возрастанию `code`; список всегда полный, пагинации нет.
- `meta` у справочников — `{total, locale}`: число записей и echo локали.
- Единственный параметр — `locale` (allowlist, иначе 400). Имена записей — ключи
  словаря на английском: локализованных таблиц рас/классов/пола в базе нет, локаль
  на ответ не влияет.
- NPC-расы (9, 12..21) и неиспользуемый класс 10 в справочники не входят, но
  фильтрами списка персонажей остаются валидными значениями (пустой список).
- Словари слотов и типов инвентаря — те же, что подписывают `slotName` и `invTypeName`
  ответа экипировки; справочники нужны фронту, чтобы строить подписи и фильтры по кодам.
  Остальные словари снаряжения (quality, subclass, stat, школы урона, цвета сокетов)
  наружу отдельными маршрутами не отдаются — их подписи уже в ответе `/equipment`.

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/races'
curl 'http://127.0.0.1:8080/api/v1/catalog/classes?locale=ruRU'
curl 'http://127.0.0.1:8080/api/v1/catalog/equipment-slots'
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

## Справочник деревьев талантов: `GET /api/v1/catalog/talent-trees`

Полные классовые деревья талантов из справочной `aowow` (`dbc_talent` — 892 узла,
`dbc_talenttab` — 33 дерева, тексты и иконки ранков — `dbc_spell`/`dbc_spellicon`,
данные подстановки — колонки эффектов `dbc_spell` плюс `dbc_spellduration` и
`dbc_spellradius`): материал, из которого фронт рисует калькулятор талантов. Как и
справочник гильдий, читает базу на каждый запрос — бывает и 500 (подробности только
в логе). Публичный маршрут: `/catalog/*` в allowlist, токен не нужен
(`discovery/endpoint/api/v1/talents/02-tree-catalog.sql`).

- Без фильтра — все 30 классовых деревьев (три дерева питомцев охотника с
  `classMask = 0` исключены: их строк `character_talent` на сервере нет);
  `?class=` — три дерева класса. Диапазон фильтра тот же, что у списка персонажей:
  вне 1..11 — 400, id из диапазона без деревьев (класс 10 в WotLK не используется) —
  пустой список. Неизвестные параметры игнорируются.
- Порядок деревьев — `class`, затем `tab` (не по `treeId`: у паладина tab 0 — Holy
  (382), а tab 2 — Retribution (381)); узлы — по позиции сетки `(row, col)`.
  Пагинации нет, список всегда полный (без фильтра ~830 узлов и ~2 600 записей
  `spellData`, ~1,7 МБ; класс — ~160 КБ); `meta` — `{total, locale}`, как у
  остальных справочников.
- `id` узла — `aowow_talents.id`, тот же ключ, что `talentId` ответа
  `/characters/{id}/talents`, — ответы соединяются по нему; там же `tab` дерева
  совпадает с `tab` этого справочника.
- `requires` — узел-пререквизит и нужное число его рангов. `reqRank = 0` в данных
  бывает у ссылок на одноранговый талант, в ответе это `rank: 1`. У двух узлов
  (1756→1409, 1993→1994) цель ссылки в справочник не входит — фронт должен это
  допускать. Пререквизитов не больше одного: DBC 3.3.5 нёс до трёх пар на талант,
  aowow сохранил первую. Гейт «N очков в ветку» — правило клиента, в базе таких
  данных нет (Known data gaps).
- `ranks` — ровно `maxRank` записей рядом с 1 (в WotLK это 1/2/3/5, четвёрок нет);
  `description` — текст тултипа как есть: коды подстановки (`$s1%`, `${0.36*$mw}`)
  не раскрыты, раскрыть детерминированные коды можно по `spellData` (см. ниже),
  многострочные тексты приходят с переносами. Имя и иконка у всех рангов одного
  узла одинаковые — они на уровне узла.
- `spellData` — словарь «id заклинания строкой → механика» для описаний этого дерева.
  Ключи замкнуты по токенам: все ранк-заклинания дерева плюс все id, которые его
  описания называют токеном `$NNNN` (`$67s1`, `$7001d`, `${$7001m1…}`); замыкание
  одношаговое — описания чужих заклинаний не отдаются, id без строки в `dbc_spell`
  из ответа выпадают, и фронт должен терпеть нераскрытый токен. Значения — сырые
  колонки Spell.dbc без применённых смещений (`05-spelldata.sql`):
  `$sN`/`$oN` — слот `effects[N-1]` независимо от его `effectId`, показываемое число
  это `basePoints + 1` (хранится на единицу меньше; при `dieSides > 1` — диапазон до
  `basePoints + dieSides`). У «пустого» слота (`effectId 0`) свой `basePoints`, и
  клиент его читает: у 16 ранк-спеллов `$s2` живёт в пустом слоте 2, у 19 — `$s3`
  в слоте 3 (Blessing of Sanctuary 20911, Heart of the Wild 17003).
  `$h`/`$bN` — тоже `procChance + 1` (101 — это 100%); `$d`/`$D` — `durationMs` без
  смещения (миллисекунды; `2147483647` — «до отмены», отрицательные — дебафы);
  `$aN` — `effects[N-1].radiusYards` (ярды, сервер резолвит id радиуса; у эффекта
  без радиуса поля нет, `radiusMaxYards` — только когда радиус диапазонный);
  `$tN` — `periodeMs`, `$mN`/`$MN` — `miscValue`/`miscValueB`, `$xN` — `chainTarget`,
  `$n` — `procCharges`; `$NNNNsN`/`$NNNNd`/`$NNNNmN` — тот же код из
  `spellData[NNNN]`. Массив `effects` всегда из трёх слотов в порядке effect1..3:
  пустой слот сохраняет место с `effectId 0`, но его `basePoints` тоже значим для
  `$sN`, порядок `$s1`/`$s2` в тексте не обязан
  совпадать с порядком слотов. Числа ранга k читаются из
  `spellData[ranks[k-1].spellId]` — у каждого ранга свой спелл со своими колонками,
  id ранк-спеллов не идут подряд (ранг 4 и 5 Spiritual Focus — 20209 и 20208),
  порядок даёт только `ranks[]`. Нераскрываемы: формулы `${…}` — они считаются
  арифметикой над этими же кодами и переменными статов заклинателя (`$AP` — сила
  атаки, `$RAP` — дальнего боя, `$SPH` — урон и лечение заклинаниями, `$mw`/`$MW` —
  урон основного оружия); это величины живой сессии, их нет ни в базе, ни в
  эндпоинтах, фронт подставляет свои статы или 0 («база без экипировки»), либо
  оставляет формулу как есть. Без расширения также `$<имя>`, `$?spellId[..]`
  и `$G…;` (Known data gaps).
- `icon` — имя файла иконки (как в экипировке); `image` — основа art-файлов дерева,
  `<className>_<tab + 1>`: в базе таких имён нет, их строит сервер по словарю
  классов, а фронт по основе строит пути
  `/images/wow/talents/{backgrounds,icons}/<image>.jpg` и
  `/images/wow/talents/trees/<image>.gif` (`03-tree-art.sql`).
- Тексты выбираются из loc-колонок `aowow` по `?locale=` (`name_loc*`/`description_loc*`,
  фолбэк на `loc0`; koKR/esMX/zhTW читают `loc0`), но локализованные ячейки на этом
  сервере пусты — ответ одинаков для любой локали (Known data gaps,
  `discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`).

```sh
curl 'http://127.0.0.1:8080/api/v1/catalog/talent-trees'
curl 'http://127.0.0.1:8080/api/v1/catalog/talent-trees?class=2'
```

Ответ `/api/v1/catalog/talent-trees?class=2` (сокр.: три дерева — Holy 382, Protection
383, Retribution 381, по 26 узлов; показаны первый и третий узлы Holy — у корневого
узла `requires` отсутствует, у Divine Favor пререквизит «Illumination в 4 рангах»,
в описаниях коды `$s1%` не раскрыты; `spellData` — одна из 88 записей Holy,
заклинание Divine Favor: хранимые 99 — это «100%» для `$s1` (правило +1),
`procChance` 100 с потолком 101, `durationMs` -1 — аура активационного типа):

```json
{
  "data": [
    {
      "treeId": 382,
      "class": 2,
      "className": "Paladin",
      "tab": 0,
      "name": "Holy",
      "icon": "spell_holy_holybolt",
      "image": "paladin_1",
      "talents": [
        {
          "id": 1432,
          "name": "Spiritual Focus",
          "icon": "spell_arcane_blink",
          "row": 0,
          "col": 1,
          "maxRank": 5,
          "ranks": [
            {
              "rank": 1,
              "spellId": 20205,
              "description": "Reduces the pushback suffered from damaging attacks while casting Flash of Light and Holy Light by $s1%."
            }
          ]
        },
        {
          "id": 1433,
          "name": "Divine Favor",
          "icon": "spell_holy_heal",
          "row": 4,
          "col": 1,
          "maxRank": 1,
          "requires": [ { "talentId": 1461, "rank": 4 } ],
          "ranks": [
            {
              "rank": 1,
              "spellId": 20216,
              "description": "When activated, gives your next Flash of Light, Holy Light, or Holy Shock spell a $s1% critical effect chance."
            }
          ]
        }
      ],
      "spellData": {
        "20216": {
          "durationMs": -1,
          "procChance": 100,
          "procCharges": 1,
          "effects": [
            { "effectId": 6, "auraId": 107, "basePoints": 99, "dieSides": 1, "periodeMs": 0, "miscValue": 7, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 },
            { "effectId": 0, "auraId": 0, "basePoints": 0, "dieSides": 0, "periodeMs": 0, "miscValue": 0, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 },
            { "effectId": 0, "auraId": 0, "basePoints": 0, "dieSides": 0, "periodeMs": 0, "miscValue": 0, "miscValueB": 0, "triggerSpellId": 0, "chainTarget": 0 }
          ]
        }
      }
    }
  ],
  "meta": { "total": 3, "locale": "enUS" }
}
```

Узел с битой ссылкой пререквизита (цели 1409 в справочнике нет) и многострочное
описание — такие:

```json
{
  "id": 1756,
  "name": "Sanctified Retribution",
  "icon": "spell_holy_mindvision",
  "row": 4,
  "col": 2,
  "maxRank": 1,
  "requires": [ { "talentId": 1409, "rank": 1 } ],
  "ranks": [
    {
      "rank": 1,
      "spellId": 31869,
      "description": "Increases the damage caused by Retribution Aura by $s2% and all damage caused by friendly targets affected by any of your Auras is increased by $s1%."
    }
  ]
}
```

```json
{
  "rank": 1,
  "spellId": 20375,
  "description": "All melee attacks deal ${0.36*$mw} to ${0.36*$MW} additional Holy damage.  When used with attacks or abilities that strike a single target, this additional Holy damage will strike up to 2 additional targets.  Lasts $d.\n\nUnleashing this Seal's energy will judge an enemy, instantly causing ${0.19*$mw+0.08*$AP+0.13*$SPH} to ${0.19*$MW+0.08*$AP+0.13*$SPH} Holy damage."
}
```
