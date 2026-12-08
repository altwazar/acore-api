# acore-api

REST API поверх баз WotLK-сервера на [AzerothCore](https://github.com/azerothcore/azerothcore-wotlk).

Проект на этапе 5: репозиторий, конфигурация, HTTP-сервер, доступ к MySQL, служебные
`GET /healthz` / `GET /readyz` и список персонажей `GET /api/v1/characters` с пагинацией,
фильтрами (`guildId`, `guildName`, `name`, `race`, `class`, `gender`, `isBot`), сортировкой и
параметром `locale`. Контракт — `openapi.yaml` и `docs/api.md`; источники данных полей,
SQL и фикстуры — `discovery/endpoint/api/v1/characters/` и `testdata/seed/`.

## Запуск

```sh
make testdb              # MySQL 8.4 test database in podman (127.0.0.1:3307)
cp .env.example .env     # listen address and database access
make run                 # go run ./cmd/api
```

Без `.env` API слушает `127.0.0.1:8080`, но без `DB_HOST`, `DB_USER` и `DB_PASSWORD` не
стартует — доступ к базе обязателен. Локальная тест-БД из `make testdb` подходит под
значения из `.env.example` (`acore` / `acore`, порт 3307).

Ответ сервиса:

```sh
curl http://127.0.0.1:8080/healthz   # {"status":"ok"} — the process is alive, the database is not checked
curl http://127.0.0.1:8080/readyz    # {"status":"ok","db":{"ok":true,"latencyMs":1}} — the database answers
curl 'http://127.0.0.1:8080/api/v1/characters?perPage=5&sort=level&order=desc'
```

`/readyz` каждый раз делает `PING` базе и отвечает 503 в `application/problem+json`, если
база не отвечает; процесс при этом остаётся запущенным. На старте API дополнительно
проверяет наличие всех пяти канонических схем и падает с внятной ошибкой, если какой-то
нет или сервер недоступен.

Проверка контракта против запущенного API:

```sh
./examples/curl.sh http://127.0.0.1:8080
```

## Конфигурация

Настройки читаются из `.env` и переменных окружения, флаги имеют приоритет над ними:
флаг > переменная окружения > `.env` > значение по умолчанию. Секреты (`DB_PASSWORD`)
живут только в `.env`, он в `.gitignore`; образец — `.env.example`. Пароль не является
флагом командной строки и не попадает в логи и сообщения об ошибках.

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
фильтров списка персонажей и для карточки (40 аккаунтов, 58 персонажей, 21 гильдия, 105 рангов,
48 членств, 985 талантов, из них 7 синтетических — вторая сборка у 2507, из-за которой его
строка `characters` выгружена с `talentGroupsCount = 2` и `activeTalentGroup = 1`). Получает их
`make seed-gen` из `testdata/seed/manifest.tsv` (тот же исследовательский доступ, пароль из
окружения); правила покрытия и отсутствие секретов —
в `testdata/seed/README.md`, проверка — `discovery/endpoint/api/v1/characters/04-verify-fixtures.sql`.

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
| `make vet`, `make lint` | `go vet` + проверка `gofmt -l` |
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
cmd/api/app.go                   команда urfave/cli, подключение пула и остановка по сигналу
internal/config/                 флаги + .env + переменные окружения, валидация, DSN
internal/catalog/                enum-словари: расы и фракции, классы, полу, локали
internal/platform/db/            пул MySQL, ping, проверка наличия пяти схем
internal/platform/httpx/         движок gin, access-лог в slog, /healthz, /readyz,
                                 envelope {"data","meta"}, пагинация/сортировка/локаль,
                                 ошибки RFC 9457, остановка сервера
internal/characters/             GET /api/v1/characters: handler -> service -> repository
db/queries/characters/           SQL для sqlc (17 запросов: счётчик и страницы по сорту)
db/gen/characters/               сгенерированный sqlc-код
db/schema/                       эталонный DDL-слепок боевой БД (5 схем, только таблицы)
testdata/init/                   схемы и пользователь acore для свежего тома тест-БД
testdata/seed/                   фикстуры тест-БД (51 персонаж, 21 гильдия) + manifest.tsv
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

Каталог enum-справочников (`internal/catalog`) и первая фича (`internal/characters`)
подключены; конвенции API (envelope ответов, RFC 9457 для ошибок, пагинация, локали)
закреплены в `AGENTS.md`.

## Тесты

```sh
make test               # unit and smoke tests, no external dependencies
make testdb && make test-integration
```

Покрыто: разрешение настроек из `.env`/окружения/флагов (включая `API_DEFAULT_LOCALE`),
сборка DSN и обязательные переменные; ответы `/healthz` и `/readyz` (в том числе 503 и
таймаут проверки); формат ошибок RFC 9457 на 404, 405 и после паники; envelope
`{"data","meta"}`, пагинация, allowlist сортировки и локалей; словари `internal/catalog`
по измерениям discovery; параметры списка персонажей (диапазоны id, три состояния
`isBot`), регистронезависимый поиск по имени (`?name=`: обрезка, пустой термин как 400,
`%` и `_` как обычные символы термина) и сборка карточки с фиктивной репозиторием; JSON-контракт handler-а (отсутствует
`guild` у безгильдийных, 400 до обращения к базе, 500 без подробностей). Интеграционные
тесты `internal/platform/db` и `internal/characters` проверяют подключение к MySQL 8.4
с пятью схемами и список персонажей на сидах тест-БД (51 строка, фильтры, поиск по имени
включая экранирование джокеров, пагинация, каждый вариант сортировки) — без `TEST_DB_HOST`
они пропускаются.
