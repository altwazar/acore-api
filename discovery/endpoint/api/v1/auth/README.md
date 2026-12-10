# Откуда берутся данные для `POST /api/v1/auth/token` и `GET /api/v1/auth/me`

Этап 10. Здесь зафиксировано, как API проверяет пароль игрового аккаунта, не имея права ничего
писать в `acore_auth`, и какие поля аккаунта endpoint отдаёт. `01-accounts.sql` выполняется на
исследовательской базе (и на тест-БД тоже, схемы называются так же), `02-verify-auth-fixtures.sql`
— только на тест-БД, он проверяет сид `testdata/seed/15-account-auth.sql`.

## Таблицы и их содержимое на боевой базе

| таблица | что хранит | строк на исследовательской базе |
|---|---|---|
| `acore_auth.account` | имя, пара SRP6 (`salt`, `verifier`), `locked`, `failed_logins`, `expansion`, `locale`, `Flags`, `totaltime`, `joindate`, `last_login`, `session_key`, `totp_secret`, `email`, `last_ip` | 254, из них 250 вида `rndbot*`; реальных аккаунтов четыре: `ALTWAZAR` (251), `IDIEALOT` (252), `AHBOT` (253), `ADMIN` (254) |
| `acore_auth.account_access` | уровень доступа аккаунта на реале (`id`, `gmlevel`, `RealmID`) | 2 строки, обе `gmlevel = 3`, `RealmID = -1` — у 251 и 254 |
| `acore_auth.account_banned` | баны аккаунтов (`bandate`, `unbandate`, `bannedby`, `banreason`, `active`) | 0 |
| `acore_auth.ip_banned` | баны адресов | 0 |
| `acore_auth.rbac_account_permissions` | права GM-команд | 0 |
| `aowow.aowow_account` | bcrypt-хэши веб-аккаунтов | `extId` везде `NULL`, как источник входа не годится |

`totp_secret`, `email`, `reg_mail`, `session_key`, `last_ip` на исследовательской базе пустые —
но и заполненными они не отдаются наружу: это материал пароля и персональные данные.

## Как устроен вход по игровому паролю

В базе пароля нет. Есть SRP6-пара: `salt = s`, `verifier = v = g^x mod N`, где
`x = H(s | H(I | ":" | P))`, `I` — имя аккаунта в верхнем регистре, `P` — пароль тоже в верхнем
регистре. API делает ровно то, что делает authserver при регистрации: пересчитывает `v` по имени,
паролю и `salt` из строки и сравнивает с `verifier` (`internal/auth/srp6.go`). Это серверная
половина `SRP6::CheckLogin` без обмена промежуточными значениями по сети — полноценный
SRP-хендшейк через HTTP не нужен, потому что токен всё равно выдаёт API, а не игрок входит в мир.

Откуда верхний регистр в обеих частях. Registration-путь сервера приводит к нему обе строки
(`AccountMgr::CreateAccount` вызывает `Utf8ToUpperOnlyLatin` и для имени, и для пароля до
`MakeRegistrationData`), то есть в `verifier` всегда лежит хэш от заглавных букв; клиент WoW этого
поколения аутентифицируется без учёта регистра, и `utf8mb4_unicode_ci` у `account.username` даёт
то же для имени. Сам authserver при входе поднимает в верхний регистр только имя
(`AuthSession.cpp`, `Utf8ToUpperOnlyLatin(Login)`) — пароль к нему приходит уже в том виде, в каком
его посчитал клиент. Для API это означает: регенерировать `v` надо от заглавных имени и пароля,
как это делает `PasswordMatches`. Аккаунт, хэш которого создан вне `account create` /
`account set password` (например, скриптом, пароль не приводящим), этого правила не соблюдает, и
такой вход через API не пройдёт — на исследовательской базе таких строк нет, все хэши созданы
сервером.

Порядок байт — то, на чём чаще всего ошибаются. Взят из исходников той же ревизии, что и сервер
(`acore_world.version` = `AzerothCore rev. be923cbc45c3+ 2026-11-20 (Playerbot branch)`):

- `BigNumber` хранит число little-endian (`BigNumber.h`: «Stored as little endian»), а
  `SetBigNum` читает входящие байты как little-endian — значит SHA1-дайджест, из которого
  получается `x`, подаётся в степень как есть, без реверса;
- `verifier` кладётся в колонку тоже little-endian: `SRP6::CalculateVerifier` берёт
  `verifier_.GetBytes()` и `HexStrToByteArray` вызывает `GetBytes()` без реверса;
- `N` в `SRP6.cpp` записан как `HexStrToByteArray<32>("894B…9BB7", true)` — с реверсом, то есть
  настоящим `N` является `0x894B645E89E1535BBDAD5B8B290650530801B18EBFBF5E8FAB3C82872A3E9BB7`,
  `g = 7`, хеш-функция — SHA1;
- колонки `salt` и `verifier` объявлены как `binary(32)`, поэтому сравнение требует ровно
  32/32 байта: другой ширины строка не проверяется вовсе.

Готового эталона «имя + пароль → salt + verifier» с живого сервера в репозитории нет: векторы
`srp6_test.go` самосогласованы (пара считается этим же кодом) и проверяют арифметику, границы и
регистр. Кросс-проверка руками, если понадобится: на реале `account create apitest <pass>`,
затем `SELECT HEX(salt), HEX(verifier) FROM acore_auth.account WHERE id = <id>` —hex`verifier`
обязан совпасть с выводом `CalculateVerifier(APITEST, <pass>, salt)`.

Хэши фикстур сида пересчитываются программой на этом же коде. Она в репозиторий не добавлена
(одноразовая), вот она целиком: сохранить в `/tmp/opencode/srpgen.go` и выполнить
`go run /tmp/opencode/srpgen.go` из корня репозитория. Порядок строк, salt-маркеры и пароли
обязаны совпадать с `testdata/seed/15-account-auth.sql` и с таблицей векторов в
`internal/auth/srp6_test.go`.

```go
// Fixture hash generator: prints id, username, password, salt and verifier (hex) for the
// auth fixtures. Run from the repository root: go run /tmp/opencode/srpgen.go
package main

import (
	"fmt"
	"strings"

	"github.com/altwazar/acore-api/internal/auth"
)

func main() {
	rows := []struct {
		id       int
		username string
		password string
		marker   byte
	}{
		{9001, "TESTUSER", "passuser", 0x11},
		{9002, "TESTGM", "passgm", 0x12},
		{9003, "TESTADMIN", "passadmin", 0x13},
		{9004, "TESTREALM", "passrealm", 0x14},
		{9005, "TESTLOCKED", "passlocked", 0x15},
		{9006, "TESTBANNED", "passbanned", 0x16},
		{9007, "TESTEXPIRED", "passexpired", 0x17},
		{9008, "RNDBOT9001", "passbot", 0x18},
		{9009, "TESTUNFLAG", "passunflag", 0x19},
	}
	for _, r := range rows {
		salt := strings.Repeat(string([]byte{r.marker}), 32)
		// The server's registration path folds both halves before hashing
		// (AccountMgr::CreateAccount -> Utf8ToUpperOnlyLatin), so the fixture pair has to
		// be built the same way: this is what a realm would store for this password.
		v := auth.CalculateVerifier(
			auth.Utf8ToUpperOnlyLatin(r.username),
			auth.Utf8ToUpperOnlyLatin(r.password),
			[]byte(salt))
		fmt.Printf("%d\t%s\t%s\t%X\t%X\n", r.id, r.username, r.password, []byte(salt), v)
	}
}
```

## Порядок проверок и почему именно такой

1. адрес клиента и `ip_banned` — баненный адрес не должен вообще стоить проверки пароля;
2. поиск строки и проверка пароля — ответы `locked`, «бан», «бот» подтверждают, что аккаунт
   существует, поэтому они выдаются только тому, кто уже знает пароль. Для неизвестного имени
   выполняется та же модульная экспонента над фиктивной парой, чтобы «нет такого аккаунта» и
   «неверный пароль» не различались ни текстом ответа, ни временем;
3. `locked`, правило бота (`username LIKE 'rndbot%'`), `account_banned`.

`failed_logins` и автоблок пишет authserver, а пользователь БД у API только `SELECT`, так что
серверную защиту от перебора API повторять не может — вместо неё свой счётчик попыток
(`internal/auth/limiter.go`, `github.com/ulule/limiter/v3`): по адресу клиента и по имени
аккаунта, 429 с `Retry-After`. Счётчики живут в памяти процесса; при нескольких экземплярах API
нужен общий store (у limiter есть redis-драйвер).

## Уровень доступа

`gmlevel` берётся из `account_access` как `MAX(gmlevel)` по строкам `RealmID IN (-1, <realm>)`:
`-1` — «все реали», так и выдаются админы этого сервера. Уровни — `AccountTypes` из
`Common.h`: 0 Player, 1 Moderator, 2 GameMaster, 3 Administrator, 4 Console; словарь лежит в
`internal/catalog/access.go`. Выборка сида показывает, что `MAX()` обязателен: у `TESTMULTI`
две строки granting (`RealmID -1` уровень 1 и `RealmID 4` уровень 3), и join умножил бы строку
аккаунта. `rbac_account_permissions` пустая и относится к GM-командам в игре, а не к HTTP-доступу,
поэтому в endpoint не участвует; разделения endpoint-ов по `gmlevel` на этом этапе нет — токен
нужен везде, кроме служебных маршрутов, входа и справочников.

## Файлы

| файл | что проверяет |
|---|---|
| `01-accounts.sql` | содержимое `acore_auth` на исследовательской базе: состав аккаунтов, распределение `gmlevel` и `RealmID`, пустые таблицы банов и RBAC, ширина `salt`/`verifier`, значения `expansion` и `locale`, почему `aowow_account` не годится для входа |
| `02-verify-auth-fixtures.sql` | сид `15-account-auth.sql`: состав аккаунтов 9001+, ширина хэшей, `gmlevel` по каждому фикстуру (включая `-1` и `RealmID`-варианты), выражения банов (`account_banned`, `ip_banned`) и их границы |
