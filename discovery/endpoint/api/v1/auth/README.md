# Where the data of `POST /api/v1/auth/token` and `GET /api/v1/auth/me` comes from

Stage 10. This is where it is fixed how the API checks the password of a game account without any right
to write to `acore_auth`, and which account fields the endpoint serves. `01-accounts.sql` runs on the
research database (and on the test database too, the schemas have the same names),
`02-verify-auth-fixtures.sql` runs on the test database only, it checks the seed
`testdata/seed/15-account-auth.sql`.

## The tables and what the production database holds in them

| table | what it stores | rows on the research database |
|---|---|---|
| `acore_auth.account` | the name, the SRP6 pair (`salt`, `verifier`), `locked`, `failed_logins`, `expansion`, `locale`, `Flags`, `totaltime`, `joindate`, `last_login`, `session_key`, `totp_secret`, `email`, `last_ip` | 254, of which 250 look like `rndbot*`; there are four real accounts: `ALTWAZAR` (251), `IDIEALOT` (252), `AHBOT` (253), `ADMIN` (254) |
| `acore_auth.account_access` | the access level of an account on the realm (`id`, `gmlevel`, `RealmID`) | 2 rows, both `gmlevel = 3`, `RealmID = -1` — on 251 and 254 |
| `acore_auth.account_banned` | account bans (`bandate`, `unbandate`, `bannedby`, `banreason`, `active`) | 0 |
| `acore_auth.ip_banned` | address bans | 0 |
| `acore_auth.rbac_account_permissions` | the permissions for GM commands | 0 |
| `aowow.aowow_account` | bcrypt hashes of web accounts | `extId` is `NULL` everywhere, so it cannot be a source of sign-in |

`totp_secret`, `email`, `reg_mail`, `session_key`, `last_ip` are empty on the research database — but even
when filled they are never served: that is password material and personal data.

## How sign-in with a game password works

The database holds no password. It holds the SRP6 pair: `salt = s`, `verifier = v = g^x mod N`, where
`x = H(s | H(I | ":" | P))`, `I` is the account name in upper case and `P` is the password in upper case
too. The API does exactly what the authserver does at registration: it recomputes `v` from the name, the
password and the `salt` of the row, and compares it with the stored `verifier` (`internal/auth/srp6.go`).
That is the server half of `SRP6::CheckLogin` without exchanging intermediate values over the network — a
full SRP handshake over HTTP is not needed, because the token is handed out by the API anyway and the
player is not entering the world.

Where the upper case of both halves comes from. The server's registration path folds both strings to it
(`AccountMgr::CreateAccount` calls `Utf8ToUpperOnlyLatin` for the name and for the password before
`MakeRegistrationData`), so `verifier` always holds a hash of capital letters; a WoW client of this
generation authenticates without regard to case, and the `utf8mb4_unicode_ci` of `account.username` gives
the same for the name. When a player signs in, the authserver itself raises only the name to upper case
(`AuthSession.cpp`, `Utf8ToUpperOnlyLatin(Login)`) — the password reaches it already in the form the
client computed it. For the API this means: `v` has to be regenerated from the capitalized name and
password, which is what `PasswordMatches` does. An account whose hash was created outside
`account create` / `account set password` (by a script that does no folding, say) does not follow this
rule, and signing in through the API will not work for it — the research database has no such rows, every
hash there was created by the server.

Byte order is where this is most often got wrong. It was taken from the sources of the same revision as
the server (`acore_world.version` = `AzerothCore rev. be923cbc45c3+ 2026-11-20 (Playerbot branch)`):

- `BigNumber` keeps a number little-endian (`BigNumber.h`: "Stored as little endian") and `SetBigNum`
  reads the incoming bytes as little-endian — so the SHA1 digest that becomes `x` goes into the exponent
  as it is, with no reversal;
- `verifier` goes into the column little-endian too: `SRP6::CalculateVerifier` takes
  `verifier_.GetBytes()`, and `HexStrToByteArray` calls `GetBytes()` without a reversal;
- `N` is written in `SRP6.cpp` as `HexStrToByteArray<32>("894B…9BB7", true)` — with a reversal, which
  means the real `N` is `0x894B645E89E1535BBDAD5B8B290650530801B18EBFBF5E8FAB3C82872A3E9BB7`, `g = 7`, and
  the hash function is SHA1;
- the `salt` and `verifier` columns are declared `binary(32)`, so the comparison requires exactly 32/32
  bytes: a row of a different width is not checked at all.

The repository holds no finished reference pair "name + password → salt + verifier" taken from a live
server: the vectors of `srp6_test.go` are self-consistent (the pair is computed by this same code) and
they check the arithmetic, the boundaries and the case. The cross-check by hand, if it is ever needed: on
the realm run `account create apitest <pass>`, then
`SELECT HEX(salt), HEX(verifier) FROM acore_auth.account WHERE id = <id>` — the hex `verifier` must match
what `CalculateVerifier(APITEST, <pass>, salt)` prints.

The hashes of the seed fixtures are recomputed by a program on this same code. That program is not in the
repository (it was a one-off), here it is in full: save it as `/tmp/opencode/srpgen.go` and run
`go run /tmp/opencode/srpgen.go` from the repository root. The order of the rows, the salt markers and the
passwords must match `testdata/seed/15-account-auth.sql` and the table of vectors in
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

## The order of the checks and why it is this one

1. the client address and `ip_banned` — a banned address must not cost a password check at all;
2. finding the row and checking the password — the `locked`, "banned" and "bot" answers confirm that the
   account exists, which is why they are given only to someone who already knows the password. For an
   unknown name the same modular exponentiation runs over a dummy pair, so that "no such account" and
   "wrong password" differ neither in the answer text nor in time;
3. `locked`, the bot rule (`username LIKE 'rndbot%'`), `account_banned`.

`failed_logins` and the automatic block are written by the authserver, and the API's database user has
`SELECT` only, so the API cannot repeat the server's brute-force protection — it has its own attempt
counter instead (`internal/auth/limiter.go`, `github.com/ulule/limiter/v3`): by client address and by
account name, 429 with `Retry-After`. The counters live in the memory of the process; with several
instances of the API a shared store is needed (limiter has a redis driver).

## Access level

`gmlevel` comes out of `account_access` as `MAX(gmlevel)` over the rows with `RealmID IN (-1, <realm>)`:
`-1` means "every realm", and that is how the admins of this server are stored. The levels are
`AccountTypes` from `Common.h`: 0 Player, 1 Moderator, 2 GameMaster, 3 Administrator, 4 Console; the
dictionary is in `internal/catalog/access.go`. The seed selection shows that `MAX()` is required:
`TESTMULTI` has two granting rows (`RealmID -1` level 1 and `RealmID 4` level 3) and a join would have
multiplied the account row. `rbac_account_permissions` is empty and belongs to GM commands in the game,
not to HTTP access, so it does not take part in the endpoint; there is no separation of endpoints by
`gmlevel` at this stage — a token is needed everywhere except the probes, the login route and the
reference directories.

## Files

| file | what it checks |
|---|---|
| `01-accounts.sql` | the contents of `acore_auth` on the research database: the make-up of the accounts, the distribution of `gmlevel` and `RealmID`, the empty ban and RBAC tables, the width of `salt`/`verifier`, the values of `expansion` and `locale`, why `aowow_account` does not work for sign-in |
| `02-verify-auth-fixtures.sql` | the seed `15-account-auth.sql`: the make-up of the accounts 9001+, the width of the hashes, `gmlevel` for every fixture (including the `-1` and `RealmID` variants), the ban expressions (`account_banned`, `ip_banned`) and their boundaries |
