# acore-api

REST API поверх баз WotLK-сервера на [AzerothCore](https://github.com/azerothcore/azerothcore-wotlk).

Реализовано:

- служебные `GET /healthz` и `GET /readyz`;
- список персонажей `GET /api/v1/characters` — пагинация, фильтры (`guildId`, `guildName`,
  `name`, `race`, `class`, `gender`, `faction`, `isBot`), сортировка, параметр `locale`;
- карточка персонажа `GET /api/v1/characters/{id}` и `GET /api/v1/characters/by-name/{name}` —
  дата создания и последний вход, деньги и PvP-счётчики, ачивки, гильдия, арена, скиллы,
  очки талантов по веткам и сборкам, бот-флаги;
- экипировка `GET /api/v1/characters/{id}/equipment` и
  `GET /api/v1/characters/by-name/{name}/equipment` — надетые предметы (область слотов 0..19):
  имя с `?locale=`, иконка, прочность, брони/блок, урон и скорость оружия, характеристики,
  сокеты с бонусом, наложенное зачарование, случайный суффикс, сет;
- вход игровым аккаунтом `POST /api/v1/auth/token` (пароль проверяется пересчётом
  SRP6-верификатора) и карточка аккаунта владельца токена `GET /api/v1/auth/me`;
- таланты персонажа `GET /api/v1/characters/{id}/talents` и
  `GET /api/v1/characters/by-name/{name}/talents` — выученные таланты по сборкам
  (`specMask`), какая сборка активна, ранг и максимум каждого таланта, очки по веткам;
- справочники для фронта `GET /api/v1/catalog/{races,classes,genders,equipment-slots,
  inventory-types}` (словари), `GET /api/v1/catalog/guilds` (каталог гильдий из
  `acore_characters.guild`) и `GET /api/v1/catalog/talent-trees` — полные деревья
  талантов из справочной `aowow` (`dbc_talent`/`dbc_talenttab`): узлы с позициями,
  пререквизитами, текстами ранков и именами art-файлов; фильтруется по `?class=`.

Кроме служебных маршрутов, справочников и самого входа всё требует
`Authorization: Bearer <token>`; токен выдаёт вход и живёт он короткое время
(`API_AUTH_TOKEN_TTL`).

Контракт — `openapi.yaml` и `docs/api.md`; источники данных полей, SQL-доказательства,
планы запросов и фикстуры — `discovery/endpoint/api/v1/{characters,auth,equipment,talents}/` и
`testdata/seed/`.

## Запуск

```sh
make testdb              # MySQL 8.4 test database in podman (127.0.0.1:3307)
cp .env.example .env     # listen address, database access, API_AUTH_SECRET
make run                 # go run ./cmd/api
```

Без `.env` API слушает `127.0.0.1:8080`, но без `DB_HOST`, `DB_USER` и `DB_PASSWORD` не
стартует — доступ к базе обязателен. Локальная тест-БД из `make testdb` подходит под
значения из `.env.example` (`acore` / `acore`, порт 3307).

Авторизация включена по умолчанию, поэтому в `.env` нужен ещё и `API_AUTH_SECRET` — ключ,
которым подписываются токены; без него API падает на старте с подсказкой
(`openssl rand -base64 32`). Локально авторизацию можно выключить целиком:
`API_AUTH_ENABLED=false`.

Ответ сервиса:

```sh
curl http://127.0.0.1:8080/healthz   # {"status":"ok"} — the process is alive, the database is not checked
curl http://127.0.0.1:8080/readyz    # {"status":"ok","db":{"ok":true,"latencyMs":1}} — the database answers

# вход: фикстуры testdata/seed (TESTUSER / passuser, TESTGM / passgm)
curl -X POST http://127.0.0.1:8080/api/v1/auth/token \
     -H 'Content-Type: application/json' \
     -d '{"username":"TESTUSER","password":"passuser"}'

curl -H "Authorization: Bearer $TOKEN" \
     'http://127.0.0.1:8080/api/v1/characters?perPage=5&sort=level&order=desc'
```

`/readyz` каждый раз делает `PING` базе и отвечает 503 в `application/problem+json`, если
база не отвечает; процесс при этом остаётся запущенным. На старте API дополнительно
проверяет наличие всех пяти канонических схем и падает с внятной ошибкой, если какой-то
нет или сервер недоступен.

Ошибки защищённых маршрутов — 401 в `problem+json` с `WWW-Authenticate: Bearer`
(`error="invalid_request"` без токена, `error="invalid_token"` с непринятым); вход отвечает
401 на неверную пару имя/пароль, 403 на блокировку и баны, 429 с `Retry-After` на превышение
нормы попыток.

Проверка контракта против запущенного API:

```sh
./examples/curl.sh http://127.0.0.1:8080
```

## Конфигурация

Настройки читаются из `.env` и переменных окружения, флаги имеют приоритет над ними:
флаг > переменная окружения > `.env` > значение по умолчанию. Секреты (`DB_PASSWORD`,
`API_AUTH_SECRET`) живут только в `.env`, он в `.gitignore`; образец — `.env.example`.
Ни пароль базы, ни ключ подписи не являются флагами командной строки и не попадают в логи
и сообщения об ошибках.

| Флаг | Переменная | Умолчание | Назначение |
| --- | --- | --- | --- |
| `--host` | `API_HOST` | `127.0.0.1` | IP или хостнейм для слушания |
| `--port` | `API_PORT` | `8080` | TCP-порт |
| `--env-file` | — | `.env` | путь до файла `.env` |
| `--version` | — | — | версия собранного бинарника |
| `--db-host` | `DB_HOST` | — | адрес MySQL-сервера azerothcore, обязателен |
| `--db-port` | `DB_PORT` | `3306` | порт MySQL |
| `--db-user` | `DB_USER` | — | пользователь базы, обязателен |
| — | `DB_PASSWORD` | — | пароль пользователя, обязателен; только окружение или `.env` |
| — | `API_LOG_FORMAT` | `text` | формат access-лога: `text` или `json` |
| — | `API_DEV` | `false` | отладочные логи gin и debug-уровень |
| — | `API_DEFAULT_LOCALE` | `enUS` | значение `?locale=` по умолчанию |
| — | `API_TRUSTED_PROXIES` | — | адреса прокси, чьему `X-Forwarded-For` верим (IP и CIDRs); без них адрес клиента — соединение целиком |
| — | `API_AUTH_ENABLED` | `true` | требовать Bearer-токен на всех маршрутах, кроме публичных |
| — | `API_AUTH_SECRET` | — | ключ HS256 для подписи токенов, ≥32 байт; обязателен при включённой авторизации |
| — | `API_AUTH_TOKEN_TTL` | `1h` | срок жизни токена (от `1m` до `24h`), отозвать раньше нельзя |
| — | `API_AUTH_ISSUER` | `acore-api` | издатель в токене, требуется при проверке |
| — | `API_AUTH_REALM_ID` | `-1` | RealmId строки `account_access`, `-1` — любой realm |
| — | `API_AUTH_LOGIN_RATE` | `10-M` | норма попыток входа на адрес и на имя («лимит-период»: `S`, `M`, `H`, `D`) |

`--help` печатает это же описание с примерами прямо из бинарника.

Имена схем не настраиваются: `acore_auth`, `acore_characters`, `acore_playerbots`,
`acore_world`, `aowow` зашиты в код и SQL (`internal/platform/db.Schemas`). Строка
подключения строится без имени базы, пул соединений один на все пять схем, таблицы в SQL
указываются с именем схемы.

## Тест-БД

```sh
make testdb          # start the container (or reuse it) and wait until it is ready
make testdb-down     # stop it, the volume with the data is kept
make testdb-reset    # remove the container and the volume (structure + data)
make testdb-logs     # container logs
make seed            # load testdata/seed/*.sql (fixture rows, see testdata/seed/README.md)
make seed-gen        # regenerate those fixtures from the research database
./scripts/testdb.sh exec   # mysql shell inside the container
```

Контейнер `acore-api-testdb`, образ `mysql:8.4` (та же версия сервера, что на боевом
AzerothCore), адрес `127.0.0.1:3307`, том `acore-api-testdb-data-3307`. Из
`testdata/init/01-schemas.sql` создаются пять схем (charset/collation — как на боевом) и
пользователь `acore` только с `SELECT` — записи в тестах падают сами. На свежий том один
раз загружается структура из `db/schema/*.sql` — 693 таблицы, слепок боевой БД без
данных; при повторных `make testdb` она не трогается, сиды переживают перезапуск.

Фикстуры `testdata/seed/*.sql` — минимальная выборка из боевой базы, достаточная для полей и
фильтров списка персонажей, карточки, экипировки и талантов (40 аккаунтов, 58 персонажей из них 51 бот,
21 гильдия, 105 рангов, 48 членств, 985 талантов, из них 7 синтетических — вторая сборка у
2507, из-за которой его строка `characters` выгружена с `talentGroupsCount = 2` и
`activeTalentGroup = 1`; 919 надетых предметов всех 58 персонажей и их замыкание — 487 шаблонов
со всеми восемью локалями имён, иконки, зачарования, суффиксы и сеты из `aowow`; целая
таблица талантов `aowow_talents` и замыкание деревьев — 892 узла `dbc_talent`, 33 дерева
`dbc_talenttab`, 675 иконок `dbc_spellicon` и 2310 ранк-заклинаний `dbc_spell`). Получает их
`make seed-gen` из `testdata/seed/manifest.tsv` (тот же исследовательский доступ, пароль из
окружения); правила покрытия и отсутствие секретов — в `testdata/seed/README.md`, проверка —
`discovery/endpoint/api/v1/characters/04-verify-fixtures.sql`,
`discovery/endpoint/api/v1/equipment/05-verify-fixtures.sql` и
`discovery/endpoint/api/v1/talents/04-verify-fixtures.sql`. Аккаунты для входа
(`testdata/seed/15-account-auth.sql`) написаны руками: SRP6-пары вычислены для фикстур, и
`make seed-gen` их не трогает.

## Структура тест-БД и эталонный слепок

`db/schema/*.sql` — отнормализованный DDL-слепок боевой БД (только таблицы, без данных).
Это эталон: он не подгоняется под код, тесты или генераторы (см. AGENTS.md).

```sh
make dump-schema     # mysqldump --no-data боевой БД -> discovery/schema/ (не в git)
make schema          # discovery/schema -> db/schema ( qualified имена, CREATE DATABASE )
make verify-schema   # сверка тест-БД с боевой: diff DDL + fingerprint information_schema
```

Для `dump-schema`/`verify-schema` нужны `RESEARCH_DB_HOST/PORT/USER/PASSWORD` —
исследовательский доступ к боевому MySQL (только SELECT), пароль только из окружения.
Сверка сравнивает дампы, снятые одним и тем же клиентом (mysqldump 8.4 из образа
`mysql:8.4`), и отпечатки `information_schema` (колонки, индексы, движки, коллизии);
последний прогон — ноль расхождений на всех пяти схемах.

## Команды

| Команда | Что делает |
| --- | --- |
| `make run` | запуск API (`go run ./cmd/api`) |
| `make build` | сборка в `bin/api`, версия прошивается через `-ldflags` |
| `make vet`, `make lint` | `go vet` + `gofmt -l` + `go mod tidy -diff` (прямые импорты должны быть в direct-блоке) |
| `make test` | тесты, внешних зависимостей не требует |
| `make test-integration` | тесты против тест-БД (`make testdb`), переменные `TEST_DB_*` |
| `make fmt` | `gofmt -w .` |
| `make testdb` | тест-БД в podman, см. раздел «Тест-БД» |
| `make seed` | загрузка фикстур `testdata/seed/*.sql` в тест-БД |
| `make seed-gen` | перегенерация фикстур из боевой БД по `testdata/seed/manifest.tsv` |
| `make dump-schema` | слепок структуры боевой БД в `discovery/schema/` |
| `make schema` | нормализация слепка в `db/schema/` |
| `make verify-schema` | проверка структуры тест-БД против боевой |
| `make sqlc` | построить `db/sqlc` из слепка и перегенерировать `db/gen` |

## Структура проекта

```
cmd/api/main.go                  wire: флаги -> конфигурация -> база -> httpx
cmd/api/app.go                   команда urfave/cli, подключение пула, allowlist публичных
                                 маршрутов и остановка по сигналу
internal/config/                 флаги + .env + переменные окружения, валидация, DSN
                                 (http.go, db.go, auth.go), канонические имена схем
internal/catalog/                enum-словари: расы и фракции, классы, пол, локали, gmlevel,
                                 expansion, типы ботов, арена-брекеты, скилл-лайны и ветки
                                 талантов, слоты экипировки и типы инвентаря, качество и
                                 подклассы предметов, характеристики, школы урона, цвета
                                 сокетов (часть собрана из aowow-справочников)
internal/catalogapi/             HTTP-слой словарей: /api/v1/catalog/{races,classes,genders,
                                 equipment-slots,inventory-types}
internal/platform/db/            пул MySQL, ping, проверка наличия пяти схем
internal/platform/httpx/         движок gin, access-лог в slog, /healthz, /readyz,
                                 envelope {"data","meta"}, пагинация/сортировка/локаль,
                                 ошибки RFC 9457, остановка сервера
internal/characters/             GET /api/v1/characters и карточка: handler -> service -> repository
internal/equipment/              GET /api/v1/characters/{id}/equipment и by-name: тот же слой,
                                 один joined-запрос, словарь слотов и подписей предмета
internal/talents/                GET /api/v1/characters/{id}/talents и by-name: выученные
                                 таланты по сборкам (области specMask), та же пара запросов
internal/talenttrees/            GET /api/v1/catalog/talent-trees (читает aowow-справочник,
                                 это не словарь; фильтр ?class=)
internal/auth/                   srp6.go token.go repository.go service.go dto.go handler.go
                                 middleware.go limiter.go: вход, токены, публичные маршруты
internal/guilds/                 GET /api/v1/catalog/guilds (читает guild, это не словарь)
db/queries/characters/           SQL для sqlc: список (17 запросов: счётчик и страницы по сорту)
                                 и карточка (7)
db/queries/equipment/            снаряжение: надетые предметы по guid и по имени (3)
db/queries/talents/              выученные таланты по guid и по имени (3)
db/queries/talenttrees/          дерево талантов из aowow с текстами ранков (1)
db/queries/auth/                 строки аккаунта, банов и grants для входа и /auth/me (4)
db/queries/guilds/               список гильдий (1)
db/gen/                          сгенерированный sqlc-код (characters, equipment, auth,
                                 guilds, talents, talenttrees)
db/schema/                       эталонный DDL-слепок боевой БД (5 схем, только таблицы)
db/sqlc/                         подмножество слепка для парсера sqlc (не в git)
testdata/init/                   схемы и пользователь acore для свежего тома тест-БД
testdata/seed/                   фикстуры тест-БД (58 персонажей, 21 гильдия, 919 надетых
                                 предметов, справочник талантов целиком) + manifest.tsv
scripts/testdb.sh                podman-контейнер с MySQL 8.4 + загрузка db/schema
scripts/seed.sh                  загрузка фикстур в тест-БД
scripts/make-seed.sh             выгрузка фикстур из боевой БД (без секретов и хэшей)
scripts/gen-sqlc-schema.sh       подмножество db/schema для парсера sqlc (db/sqlc, не в git)
scripts/{dump,prep,verify}-schema.sh  слепок, нормализация и сверка структуры
discovery/endpoint/              SQL-доказательства по каждому endpoint-у (структура схем,
                                 откуда поля, план и стоимость запроса)
openapi.yaml  docs/api.md        контракт API и его человеческое описание
examples/curl.sh                 проверка контракта против запущенного API
sqlc.yaml                        конфигурация sqlc
```

Словари (`internal/catalog`), первая фича (`internal/characters`), карточка персонажа,
экипировка (`internal/equipment`), авторизация (`internal/auth`), каталог гильдий
(`internal/guilds`) и таланты (`internal/talents` вместе со справочником
`internal/talenttrees`) подключены; конвенции API
(envelope ответов, RFC 9457 для ошибок, пагинация, локали, allowlist публичных маршрутов)
закреплены в `AGENTS.md`. Следующие фичи (квесты, арена как отдельный endpoint, individual
progression) заводятся своим пакетом в `internal/` с теми же слоями.

## Тесты

```sh
make test               # unit and smoke tests, no external dependencies
make testdb && make test-integration
```

Покрыто: разрешение настроек из `.env`/окружения/флагов (включая `API_DEFAULT_LOCALE`,
`API_AUTH_*` и `API_TRUSTED_PROXIES`), сборка DSN и обязательные переменные; ответы
`/healthz` и `/readyz` (в том числе 503 и таймаут проверки); формат ошибок RFC 9457 на 404,
405 и после паники; envelope `{"data","meta"}`, пагинация, allowlist сортировки и локалей;
словари `internal/catalog` по измерениям discovery; параметры списка персонажей (диапазоны id,
три состояния `isBot` и `faction`, набор рас в SQL и в словаре сверяются тестом,
игнорирование неизвестных параметров), регистронезависимый поиск по
имени (`?name=`: обрезка, пустой термин как 400, `%` и `_` как обычные символы термина),
сборка карточки с фиктивной репозиторием и её блоки (арена, ачивки, скиллы, таланты по
сборкам); JSON-контракт handler-а (отсутствует `guild` у безгильдийных, 400 до обращения к
базе, 500 без подробностей); авторизация — SRP6 на векторах и на реальных верификаторах
фикстур, подписи и проверка токенов (чужой ключ, чужой издатель, подмена алгоритма, срок),
норма попыток входа и `Retry-After`, allowlist публичных маршрутов (в том числе путь с `..`,
который вылезает из публичного префикса), ответы 401/403/429 маршрута входа.
Интеграционные тесты `internal/platform/db`, `internal/characters`, `internal/equipment`,
`internal/auth` и `internal/guilds` проверяют подключение к MySQL 8.4 с пятью схемами, список
персонажей на сидах тест-БД (58 строк, фильтры, поиск по имени включая экранирование
джокеров, пагинация, каждый вариант сортировки), карточку целиком, экипировку на сидах
(набор полей предмета, локализация имён, сокеты с бонусами, сеты, суффиксы и зачарования),
строки аккаунта и банов и каталог гильдий — без `TEST_DB_HOST` они пропускаются.

## Лицензия

GPL-2.0-or-later, полный текст — `LICENSE`. Copyright (C) 2026 Denis Zhdanov.

Лицензия выбрана по материалу, а не по желанию:

- `db/schema/*.sql` — нормализованный слепок структуры баз AzerothCore (`acore_auth`,
  `acore_characters`, `acore_playerbots`, `acore_world`), а они распространяются под GPL-2.0;
  `testdata/seed/*.sql` — выгрузка строк из этих же схем и из справочной `aowow`;
- `db/gen/` — Go-код, который `make sqlc` генерирует из этого слепка;
- весь остальной код, `openapi.yaml` и документация написаны под работу с этим материалом,
  поэтому проект целиком живёт под одной лицензией, а не под двумя.

Материалы Blizzard Entertainment этой лицензией не лицензируются: имена и описания предметов,
спеллов и талантов, иконки и остальные игровые данные (`item_template_locale`, таблицы `aowow`
и `dbc_*`) принадлежат Blizzard. Репозиторий описывает инструмент поверх собственной базы
приватного сервера, и разворачивает её тот, кто имеет на это право. К проекту Blizzard
Entertainment и команда AzerothCore отношения не имеют.
