# AGENTS.md

## Обзор проекта

Проект предоставляет REST api (OpenAPI) на основе данных из базы сервера azerothcore. С поддержкой playerbots, individual progression.

Он должен предоставлять endpoint-ы для получения информации о персонажах, квестах, предметах, гильдиях, команд на аренах, ачивках и т.п.

API затем будет использован во фронтэнде и для служебных запросов.

## Стэк

go1.27.4 (планка `go` в go.mod, см. раздел про CI), gin v1.12.0, sqlc v1.31.1 (dev-зависимость, `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`),
`github.com/go-sql-driver/mysql` v1.11.0, `github.com/stretchr/testify` v1.12.1 (тесты),
`github.com/joho/godotenv` v1.5.1 (чтение .env), `github.com/ulule/limiter/v3` v3.11.2 (лимиты попыток входа),
`github.com/golang-jwt/jwt/v5` v5.4.0 (подпись и проверка Bearer-токенов, HS256), `log/slog` из стдиба (access-лог).
`github.com/urfave/cli/v3` v3.14.0 (для cli)

Другие библиотеки не добавлять без явного обсуждения. Прямые импорты должны быть в direct-блоке
go.mod - `make lint` проверяет это через `go mod tidy -diff`.

CORS и request-id сервис не реализует (ни middleware, ни зависимостей): по текущему решению это делает
то, что стоит перед API. В код не добавлять.

## Структура и слои

```
cmd/api/{main.go,app.go}    wire: config -> db -> auth -> catalog -> handlers -> gin
internal/config/             .env + валидация (http.go, db.go, auth.go), канонические имена схем
internal/platform/db/        пул go-sql-driver, ping, проверка наличия 5 схем, таймауты
internal/platform/httpx/     gin engine, middleware, envelope, problem+json, пагинация, locale, фильтры
internal/catalog/            enum-словари (перечень отсутствующих полей - "Known data gaps" в openapi.yaml)
                             + справочники, собранные из aowow (скилл-лайны, ветки талантов)
internal/catalogapi/         HTTP-слой словарей internal/catalog: /api/v1/catalog/{races,classes,genders,
                             equipment-slots,inventory-types}
internal/characters/         handler.go service.go repository.go dto.go *_test.go
internal/equipment/          снаряжение: надетые предметы (область bag=0, slot<=19), словари предмета
internal/talents/            таланты персонажа /api/v1/characters/{id}/talents (+by-name): сборки specMask
internal/auth/               srp6.go token.go repository.go service.go dto.go handler.go middleware.go limiter.go
internal/guilds/             справочник гильдий /api/v1/catalog/guilds (читает guild, это не словарь)
internal/talenttrees/        справочник деревьев талантов /api/v1/catalog/talent-trees (читает aowow
                             dbc_talent/dbc_talenttab, это не словарь; фильтр ?class=, публичный маршрут)
db/queries/<feature>/*.sql   SQL для sqlc (auth/, characters/, equipment/, guilds/, talents/, talenttrees/)
db/schema/*.sql              ЭТАЛОННЫЙ слепок структуры боевой БД (см. ниже), не править руками
db/gen/<feature>/            сгенерированный sqlc-код
db/sqlc/                     подмножество db/schema для парсера sqlc (scripts/gen-sqlc-schema.sh, в git не коммитится)
openapi.yaml  docs/api.md  examples/curl.sh
scripts/{dump,prep,verify}-schema.sh  scripts/{testdb.sh,seed.sh,make-seed.sh}
scripts/{ci-load-db.sh,ci-smoke.sh}  .github/workflows/{ci.yml,security.yml}
testdata/{init,seed}/*.sql  Makefile  sqlc.yaml
```

Пакеты по фичам, слои внутри фичи: `handler -> service -> repository (интерфейс) -> db/gen`.
Новая фича (арена, таланты, снаряжение, квесты, ачивки, individual progression) заводится своим
пакетом в `internal/` с теми же слоями и своим каталогом в `db/queries/` и `discovery/endpoint/`.

## Структура БД: db/schema заморожен

`db/schema/*.sql` (5 файлов, по одному на схему) - нормализованный mysqldump-слепок боевой
БД (693 таблицы, только таблицы, без данных): `CREATE DATABASE IF NOT EXISTS` с боевыми
charset/collation, все таблицы qualified (`<db>`.`<table>`), `AUTO_INCREMENT=` боевым
счётчикам. Сгенерирован `scripts/prep-schema.sh` из дампов `discovery/schema/` (сырьё, в git
не коммитится) и проверен `scripts/verify-schema.sh` - структура тест-БД побайтово совпадает
с боевой (diff дампов одним клиентом mysqldump 8.4 + fingerprint information_schema).

Правило: слепок заморожен - `db/schema/` больше никогда не править и не подгонять под код,
тесты или генераторы (в т.ч. под парсер sqlc: CHECK, generated columns, FULLTEXT - если
генератор спотыкается, обходить на уровне запросов/конфига sqlc, не структуры). Пересобирать
`db/schema/` только из свежего дампа боевой БД (`make dump-schema && make schema &&
make verify-schema`). Правки дампа в `prep-schema.sh` - только исключения для парсера, с комментарием.
Подмножество `db/sqlc/` для sqlc строит `scripts/gen-sqlc-schema.sh`: sqlc называет inline ENUM-типы
без имени схемы, а `updates`/`updates_include` есть в каждой схеме azerothcore, поэтому два файла
слепка в одном анализаторе сталкиваются на `updates_state`; эти сервисные таблицы в подмножество
не входят, остальное - побайтово слепок. `testdata/init/01-schemas.sql` создаёт схемы с теми же
charset/collation; том тест-БД первично загружает `db/schema/` (в сессии `+00:00`, иначе
timestamp-дефолты съедут).

## Конвенции API

- Успешный ответ: `{"data": ..., "meta": {...}}`; у списков `meta` = `{page, perPage, total, locale, sort, order}`.
- Ошибки: RFC 9457, `application/problem+json` (`type`, `title`, `status`, `detail`, `instance`).
  `detail` и `error_description` в `WWW-Authenticate` - на английском, это читает клиент API.
- Авторизация: Bearer-токен на всех маршрутах, кроме `GET /healthz`, `GET /readyz`, `/api/v1/catalog/*`
  и `POST /api/v1/auth/token` (аккаунты `acore_auth`, пароль проверяется пересчётом SRP6-верификатора).
  Allowlist публичных путей - `publicRoutes()` в `cmd/api/app.go`: новый эндпоинт закрыт, пока его
  не назвали там же, где он появляется. `salt`/`verifier`/`session_key`/`totp_secret`/почта наружу не отдаются.
- Пагинация: `?page=` (с 1) + `?perPage=` (макс 100) + `total` в ответе.
- Ключи JSON и имена query-параметров - lowerCamelCase (`guildId`, `itemEntry`, `?minLevel=80`).
- Даты/timestamps - RFC3339 UTC (`creation_date`/`logout_time` - unix, `0` -> `null`; `0000-00-00` -> `null`).
- Локаль: параметр `?locale=`, дефолт из `API_DEFAULT_LOCALE` (`enUS`); allowlist `enUS deDE esES esMX frFR koKR ruRU zhCN zhTW`
  (`internal/catalog.Locales`, список подтверждён в `acore_*` таблицах `*_locale`, см.
  `discovery/endpoint/api/v1/characters/08-dictionaries.sql`).
  Текст и его локализация берутся из одного источника: для текстов `acore_*` - базовые
  колонки (enUS) и таблицы `*_locale` (LEFT JOIN + COALESCE/NULLIF); для текстов `aowow` -
  собственные loc-колонки `*_loc{0,2,3,4,6,8}` = enUS, frFR, deDE, zhCN, esES, ruRU
  (позицию считает `catalog.AowowLocIndex`, в SQL - `ELT` + фолбэк `COALESCE(NULLIF(...,''), loc0)`);
  колонок koKR/esMX/zhTW в `aowow` нет, они читают `loc0`.
  Замеры покрытия и семантика суффиксов - `discovery/endpoint/api/v1/locales/01-aowow-locale-coverage.sql`
  (на этом сервере локализованные ячейки `aowow` пусты - ответ пока enUS при любой локали,
  механизм заложен под будущий импорт переводов).
- Списочные фильтры - только явно разрешённые (allowlist) поля, никаких «любая колонка».
  Неизвестный query-параметр не ошибка: он игнорируется, ответ остаётся отфильтрованным по известным
  (опечатка в имени фильтра не должна ломать клиент). Боты: `?isBot=all|true|false` (дефолт `all`),
  правило бота - `acore_auth.account.username LIKE 'rndbot%'`, в карточке персонажа поле `isBot`.
- Поля, которых нет в БД (дата сдачи квеста, история боёв арены, банк гильдии, трансмог, рейдовые логи) -
  в ответах отсутствуют вовсе, а не `null`; перечень - раздел "Known data gaps" в `openapi.yaml`.
- Справочники/enum-ы (`race`, `class`, слоты инвентаря, категории ачивок, состояние individual progression) -
  словари в `internal/catalog`, в ответ отдавать код из БД и человекочитаемый ключ (`race: 4`, `raceName: "NightElf"`).
- JSON-колонки БД (`*_settings`, `equipmentCache` и т.п.) разбирать в Go, наружу отдавать нормализованные структуры.

## Команды

- `make run` - запуск API (нужен `.env`), `make build` - сборка в `bin/`.
- `make vet`, `make lint` (go vet + `gofmt -l` + `go mod tidy -diff`), `make fmt` (gofmt -w),
  `make test` (юниты), `make test-integration` (нужен `TEST_DB_HOST`).
- `make testdb` - поднять тест-БД в podman (контейнер `acore-api-testdb`, mysql:8.4, `127.0.0.1:3307`,
  пользователь `acore`/`acore` только SELECT). На свежий том схемы из `testdata/init/` + структура из
  `db/schema/` (693 таблиц); при повторных запусках структура и сиды не трогаются.
  `make testdb-down` / `testdb-reset` - остановить / удалить вместе с томом, `make testdb-logs` - журнал,
  `./scripts/testdb.sh exec` - mysql-шелл. `make seed` - залить сиды из `testdata/seed/`,
  `make seed-gen` - перегенерировать их из боевой БД (`RESEARCH_DB_*`, пароль только из окружения).
- Структура БД: `make dump-schema` (сырой дамп боевой в `discovery/schema/`, переменные `RESEARCH_DB_*`
  из окружения), `make schema` (нормализация в `db/schema/`), `make verify-schema` (сверка тест-БД с боевой,
  расхождений быть не должно). `db/schema` заморожен - см. раздел "Структура БД".
- `make sqlc` - построить `db/sqlc` из слепка и перегенерировать `db/gen`.
- Проверка контракта против запущенного API: `./examples/curl.sh` (печатает ответы) и
  `make ci-smoke` (`scripts/ci-smoke.sh`, только проверки и падение при расхождении; `CI_API_URL`).
- CI-эквиваленты без podman (MySQL по TCP, адрес в `CI_DB_HOST`/`CI_DB_PORT`, пароль root
  только из окружения): `make ci-db` - init + `db/schema` + сиды в чистую базу,
  `make ci-integration` - интеграционные тесты с `-race`.

CI - GitHub Actions (`.github/workflows/`): `ci.yml` гоняет `make lint`, `go test -race`,
проверку что `db/gen` соответствует `db/queries` (`make sqlc` + `git diff`), и job
`integration` - MySQL 8.4 как service-контейнер, `make ci-db` -> `make ci-integration` ->
запуск `bin/api` и `make ci-smoke`. `security.yml` - `govulncheck` на push/PR и по расписанию.
`dump-schema`/`schema`/`verify-schema`/`seed-gen` в CI не запускаются: им нужен `$RESEARCH_DB_*`,
а этого в секретах GitHub нет.

Версия Go в CI - `env.GO_VERSION` (1.27.5) в обоих workflow, а не `go-version-file: go.mod`:
`go 1.27.4` в go.mod - нижняя граница, на которой код собирается (в go1.27.4 закрыт GO-2026-6859,
краш HTTP/1-сервера в `net/http`), а job-ы собирают, тестируют и сканируют на свежем патч-релизе
ветки 1.27: в стандартной библиотеке 1.27.4 ещё сидят GO-2026-7052 (`net/http/httputil`) и
GO-2026-7038 (`encoding/json`), обе достижимы от наших вызовов и обе закрыты в go1.27.5. Поднимать
границу в go.mod вместо этого нельзя, пока дистрибутив даёт `go1.27.4-X:...` со встроенным
`GOTOOLCHAIN=local` - он отказывает новой границе. Локальный toolchain тот же дистрибутивский: у
сборки с не-релизным номером версии `govulncheck` пропускает скан стандартной библиотеки и
недосчитывает находки, поэтому локальный зелёный скан не равен зелёному CI; чтобы прогнать его на
«чистом» релизе, нужен `GOTOOLCHAIN=go1.27.5`.

## Коммиты

`git commit` по-английски - и заголовок, и тело, conventional commits с областью:
`feat(characters): character card`, `fix(sqlc): qualified names in schemas`,
`docs: ...`, `chore: ...`. Один этап/фича - один-два коммита.

## Требования к коду

Комментарии должны быть на английском языке - в Go, shell-скриптах, Makefile, workflow-файлах
`.github/`, SQL, `.gitignore` и `.env.example`.

Язык вывода наружу и вывода процесса - английский; русский остаётся только в этом файле:

- Клиент API - по-английски: `detail` в `problem+json`, `error_description` в
  `WWW-Authenticate`, тексты `ParsePagination`/`ParseSort`/`ParseLocale` и других ошибок
  валидации, которые handler отдаёт в `detail`. `title` - стандартные reason-фразы HTTP.
  Это проверяют тесты (`NotRegexp` по `detail` и по challenge-константам); кириллица в
  `detail` не появляется ни как язык процесса, ни как данные игры (имена предметов и
  персонажей в ответы об ошибках не попадают).
- Процесс и разработчик - тоже по-английски: тексты `--help` и флагов cli, ошибки запуска и
  настройки, логи slog (вместе с ключами атрибутов: `error`, `query`, `addr`, `check`),
  сообщения shell-скриптов и Makefile, assert-тексты testify и skip-сообщения тестов.
  Аргумент один: help и stderr у бинаря один и тот же терминал, смешивать языки в нём
  нельзя. Внутреннюю ошибку Go тоже пишут по-английски - она читается в логе.
- Документация наружу (README, docs/api.md, описания в `openapi.yaml`) - по-английски: репозиторий
  публичный, его читает не только автор. Русская версия не держим, второй копии нет.
- Заметки процесса (`discovery/`, `testdata/seed/README.md`) - по-английски, как и весь текст
  репозитория. Русский только здесь, в `AGENTS.md`: это заметки о процессе и решениях автора,
  а не витрина. Примеры ответов в документации - в том языке,
  который отвечает сервер (дефолт `enUS`); значения-примеры из данных (`Келес`, `"Шлем Гумберта"`)
  приводятся как есть, кириллица в них - это данные, а не проза документа.

## Публичный репозиторий

Репозиторий опубликован как `github.com/altwazar/acore-api`, лицензия `GPL-2.0-or-later`
(файл `LICENSE`, раздел `License` в `README.md`) - она выбрана по материалу: `db/schema/` и
сиды выгружены из БД AzerothCore, а они GPL-2.0.

В файлы ничего про доступ к боевому серверу не пишется: в шапках `discovery/` боевая база
обозначена переменными `$RESEARCH_DB_HOST`/`$RESEARCH_DB_USER` (те же имена, что у
`scripts/dump-schema.sh`), пароль - только из окружения; сырые дампы боевой
(`discovery/schema/`), subset `db/sqlc/`, `tmp/` и `.env` - в `.gitignore`. Имена персонажей,
гильдий и аккаунтов в сидах (`testdata/seed/`) - настоящие, это решено сознательно: в игре они
публичные, а пароли, почты и адреса в сидах обнулены
(`testdata/seed/README.md`, "No secrets or personal data in the seeds").

Workflow в `.github/` - два файла: `ci.yml` и `security.yml` (что в них - в разделе «Команды»).
Новые действия, выкладывающие артефакты или трогающие секреты, не добавлять без обсуждения:
доступ `$RESEARCH_DB_*` в секретах GitHub нет и не будет.
