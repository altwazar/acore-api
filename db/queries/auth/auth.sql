-- POST /api/v1/auth/token and GET /api/v1/auth/me (stage 10).
--
-- The account data lives in acore_auth only (discovery/endpoint/api/v1/auth/README.md): account holds the
-- SRP6 pair (salt, verifier) that proves a password without storing it, account_access
-- holds the security level, account_banned and ip_banned the bans. Every query here is
-- a SELECT: the DB user of the API has SELECT only, so the API never writes
-- failed_logins, last_login or a ban - the login throttle is in the API process
-- (internal/auth/limiter.go).
--
-- The username comparison is case-insensitive on purpose: account.username is
-- varchar(32) utf8mb4_unicode_ci, so a client typing "testuser" finds the row stored as
-- "TESTUSER". The stored spelling is what the SRP6 check uses, and it is read back from
-- the row, never taken from the request.

-- name: AuthAccountByName :one
-- The login query: the row the password check needs, plus the account state that decides
-- whether a token may be issued at all.
--
-- gmlevel is a scalar subquery, not a join: account_access has one row per (id, RealmID),
-- so a join would multiply the account row when an account is granted on several realms.
-- MAX() over the matching rows is what the server does too (AccountMgr::GetSecurity reads
-- the realm row and falls back to level 0 when there is none). RealmID = -1 means "every
-- realm", which is how the production server grants its admins.
SELECT a.id,
       a.username,
       a.salt,
       a.verifier,
       a.locked,
       a.expansion,
       a.locale,
       (a.username LIKE 'rndbot%')                                   AS is_bot,
       (SELECT COALESCE(MAX(aa.gmlevel), 0)
          FROM acore_auth.account_access AS aa
         WHERE aa.id = a.id AND aa.RealmID IN (-1, sqlc.arg(realm_id))) AS gmlevel
FROM acore_auth.account AS a
WHERE a.username = sqlc.arg(username)
LIMIT 1;

-- name: AuthAccountByID :one
-- The card of the account the bearer token names: the same state as the login query
-- without the password material (salt, verifier), because /auth/me answers to a client
-- that is already logged in.
--
-- joindate and last_login are read as unix counters, not as the text of the TIMESTAMP
-- columns: the text form follows the server's session time zone, which the application
-- does not pin (the same reason the character card reads its counters as integers,
-- discovery/endpoint/api/v1/characters/07-card.sql 8.1). The service formats them as
-- RFC3339 UTC, and last_login = NULL becomes an absent field.
SELECT a.id,
       a.username,
       a.locked,
       UNIX_TIMESTAMP(a.joindate)    AS joindate,
       COALESCE(UNIX_TIMESTAMP(a.last_login), 0) AS last_login,
       a.totaltime,
       a.expansion,
       a.locale,
       (a.username LIKE 'rndbot%')                                   AS is_bot,
       (SELECT COALESCE(MAX(aa.gmlevel), 0)
          FROM acore_auth.account_access AS aa
         WHERE aa.id = a.id AND aa.RealmID IN (-1, sqlc.arg(realm_id))) AS gmlevel
FROM acore_auth.account AS a
WHERE a.id = sqlc.arg(id)
LIMIT 1;

-- name: AuthAccountBan :one
-- Is the account banned right now? The expression is the one the authserver uses
-- (LoginDatabase LOGIN_SEL_BANS): unbandate = bandate is a permanent ban, otherwise the
-- ban is active while unbandate is in the future. The `active` column is not consulted:
-- the server's own check ignores it, and a ban row whose active flag was not maintained
-- must not become a way in.
SELECT (ab.unbandate = ab.bandate OR ab.unbandate > UNIX_TIMESTAMP()) AS banned
FROM acore_auth.account_banned AS ab
WHERE ab.id = sqlc.arg(id)
ORDER BY ab.unbandate DESC
LIMIT 1;

-- name: AuthIPBan :one
-- Is the client address banned? Checked for every login attempt, before the account is
-- looked up, because ip_banned is what stops a brute-force source that cycles through
-- many accounts. Same active-ban expression as the account ban; ip_banned.ip is
-- varchar(32) holding the dotted address the server recorded.
SELECT (ib.unbandate = ib.bandate OR ib.unbandate > UNIX_TIMESTAMP()) AS banned
FROM acore_auth.ip_banned AS ib
WHERE ib.ip = sqlc.arg(ip)
ORDER BY ib.unbandate DESC
LIMIT 1;
