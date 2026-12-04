# AGENTS.md

## Обзор проекта

Проект предоставляет REST api (OpenAPI) на основе данных из базы сервера azerothcore. С поддержкой playerbots, individual progression.

Он должен предоставлять endpoint-ы для получения информации о персонажах, квестах, предметах, гильдиях, команд на аренах, ачивках и т.п.

API затем будет использован во фронтэнде и для служебных запросов.

## Стэк

go1.27, gin v1.12.0, sqlc v1.31.1 (dev-зависимость, `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`),
`github.com/go-sql-driver/mysql` v1.11.0, `github.com/stretchr/testify` v1.12.1 (тесты),
`github.com/joho/godotenv` v1.5.1 (чтение .env), `github.com/ulule/limiter/v3` v3.11.2 (лимиты по IP),
`github.com/gin-contrib/requestid` v1.0.10, `github.com/gin-contrib/cors` v1.7.11, `log/slog` из стдиба (access-лог).
`https://github.com/urfave/cli` v3.14.0 (для cli)

Другие библиотеки не добавлять без явного обсуждения.

## Структура и слои

```
cmd/api/{main.go,app.go}    wire: config -> db -> catalog -> handlers -> gin
internal/config/             .env + валидация, канонические имена схем
internal/platform/db/        пул go-sql-driver, ping, проверка наличия 5 схем, таймауты
internal/platform/httpx/     gin engine, middleware, envelope, problem+json, пагинация, locale, фильтры
internal/catalog/            enum-словари (discovery/gaps.md §5) + кэш справочников из aowow
internal/characters/         handler.go service.go repository.go dto.go *_test.go
internal/{guilds,arena,talents,equipment,quests,achievements,progression}/
db/queries/*.sql             SQL для sqlc
db/schema/*.sql              нормализованные DDL (генерируются scripts/prep-schema.sh, не править руками)
db/gen/                      сгенерированный sqlc-код
openapi.yaml  docs/api.md  examples/curl.sh
scripts/{prep-schema.sh,testdb.sh,seed.sh}  testdata/{init,seed}/*.sql
Makefile  sqlc.yaml
```

Пакеты по фичам, слои внутри фичи: `handler -> service -> repository (интерфейс) -> db/gen`.

## Конвенции API

- Успешный ответ: `{"data": ..., "meta": {...}}`; у списков `meta` = `{page, perPage, total, locale, sort}`.
- Ошибки: RFC 9457, `application/problem+json` (`type`, `title`, `status`, `detail`, `instance`).
- Пагинация: `?page=` (с 1) + `?perPage=` (макс 100) + `total` в ответе.
- Ключи JSON и имена query-параметров - lowerCamelCase (`guildId`, `itemEntry`, `?minLevel=80`).
- Даты/timestamps - RFC3339 UTC (`creation_date`/`logout_time` - unix, `0` -> `null`; `0000-00-00` -> `null`).
- Локаль: параметр `?locale=`, дефолт из `API_DEFAULT_LOCALE` (`enUS`); allowlist `deDE esES esMX frFR koKR ruRU zhCN zhTW`
  (список подтверждён в `acore_*` таблицах `*_locale`, см. `discovery/README.md`).
  Для `enUS` - базовые колонки `acore_*`, для остальных - только таблицы `*_locale`, без fallback на `aowow`.
- Списочные фильтры - только явно разрешённые (allowlist) поля, никаких «любая колонка».
  Боты: `?isBot=all|true|false` (дефолт `all`), правило бота - `acore_auth.account.username LIKE 'rndbot%'`,
  в карточке персонажа поле `isBot`.
- Поля, которых нет в БД (дата сдачи квеста, история боёв арены, банк гильдии, трансмог, рейдовые логи) -
  в ответах отсутствуют вовсе, а не `null`; перечень - `discovery/gaps.md` и раздел "Known data gaps" в `openapi.yaml`.
- Справочники/enum-ы (`race`, `class`, слоты инвентаря, категории ачивок, состояние individual progression) -
  словари в `internal/catalog`, в ответ отдавать код из БД и человекочитаемый ключ (`race: 4`, `raceName: "NightElf"`).
- JSON-колонки БД (`*_settings`, `equipmentCache` и т.п.) разбирать в Go, наружу отдавать нормализованные структуры.

## Команды

- `make run` - запуск API (нужен `.env`), `make build` - сборка в `bin/`.
- `make vet`, `make lint` (go vet + gofmt -l проверка), `make test` (юниты), `make test-integration` (нужен `TEST_DB_HOST`).
- `make testdb` - поднять тест-БД в podman (контейнер `acore-api-testdb`, mysql:8.4, `127.0.0.1:3307`,
  пользователь `acore`/`acore` только SELECT). Сейчас это 5 пустых схем из `testdata/init/`, позже - таблицы из `db/schema/`.
  `make testdb-down` / `testdb-reset` - остановить / удалить вместе с томом, `make testdb-logs` - журнал,
  `./scripts/testdb.sh exec` - mysql-шелл. `make seed` - залить сиды из `testdata/seed/`.
- `make sqlc` - перегенерировать `db/gen`, `make schema` - пересобрать `db/schema/` из `discovery/schema/`.
- Проверка контракта против запущенного API: `./examples/curl.sh`.

CI нет, всё локально через Makefile.

## Коммиты

`git commit` по-английски - и заголовок, и тело, conventional commits с областью:
`feat(characters): character card`, `fix(sqlc): qualified names in schemas`,
`docs: ...`, `chore: ...`. Один этап/фича - один-два коммита.

## Требования к коду

Комментарии должны быть на английском языке - в Go, shell-скриптах, Makefile, SQL,
`.gitignore` и `.env.example`.

Вывод наружу (тексты `--help`, сообщения об ошибках, логи, сообщения скриптов) - по-русски,
на английский он не переводится.
