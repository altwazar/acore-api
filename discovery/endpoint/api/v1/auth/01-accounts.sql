-- What acore_auth actually holds, measured on the research database (stage 10).
--
-- The auth endpoints read this schema only: account (the SRP6 pair and the state that decides
-- whether a token may be issued), account_access (the security level), account_banned and
-- ip_banned (the bans). This file records what is in those tables on the live server, so that
-- the queries in db/queries/auth/auth.sql and the dictionary in internal/catalog can be checked
-- against the data rather than against the schema alone.
--
--   mysql -h "$RESEARCH_DB_HOST" -u "$RESEARCH_DB_USER" -p < discovery/endpoint/api/v1/auth/01-accounts.sql
--
-- Every statement is a SELECT: the research user has SELECT, PROCESS and SHOW DATABASES only,
-- and the API's own database user has SELECT only - which is why the login path cannot write
-- failed_logins, last_login or a ban (see README.md).

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. How many accounts are there, and how many of them are playerbots? The bot rule of this
--    server is the account name: rndbot% (AGENTS.md). The four that are not bots own the whole
--    real roster, and one of them (ADMIN, id 254) owns no character at all.
SELECT COUNT(*)                                                     AS accounts,
       SUM(username LIKE 'rndbot%')                                 AS bot_accounts,
       COUNT(*) - SUM(username LIKE 'rndbot%')                      AS other_accounts,
       MIN(id)                                                      AS min_id,
       MAX(id)                                                      AS max_id
  FROM acore_auth.account;

SELECT id, username, locked, failed_logins, expansion, Flags, locale, os, totaltime,
       UNIX_TIMESTAMP(last_login)                                  AS last_login_epoch
  FROM acore_auth.account
 WHERE username NOT LIKE 'rndbot%'
 ORDER BY id;

-- 2. The password material: salt and verifier are binary(32), never NULL, and an account can
--    have no hash at all (all zero bytes) - such an account cannot log in anywhere, which is
--    exactly the shape the character fixtures use. The widths are checked because the Go side
--    refuses a pair of any other length (internal/auth/srp6.go).
SELECT COUNT(*)                                                     AS accounts,
       SUM(salt IS NULL)                                            AS null_salt,
       SUM(verifier IS NULL)                                        AS null_verifier,
       COUNT(DISTINCT LENGTH(salt))                                 AS salt_lengths,
       COUNT(DISTINCT LENGTH(verifier))                             AS verifier_lengths,
       SUM(HEX(salt) = REPEAT('00', 32) AND HEX(verifier) = REPEAT('00', 32)) AS zero_hashed
  FROM acore_auth.account;

-- 3. The fields the API does not publish. Empty on this server, and password material or
--    personal data even when the game fills them: session_key is the session the authserver
--    hands to the worldserver, totp_secret is the 2FA seed, email/reg_mail and last_ip are
--    personal.
SELECT SUM(session_key IS NOT NULL)                                 AS with_session_key,
       SUM(totp_secret IS NOT NULL)                                 AS with_totp,
       SUM(email <> '')                                             AS with_email,
       SUM(reg_mail <> '')                                          AS with_reg_mail,
       COUNT(DISTINCT last_ip)                                      AS distinct_last_ip,
       SUM(online <> 0)                                             AS online_now
  FROM acore_auth.account;

-- 4. The security level: what values exist, and how the grant is addressed. RealmID = -1 means
--    "every realm", and this server grants its two elevated accounts that way, so an endpoint
--    that assumed a per-realm row would report everyone as level 0. An account with no
--    account_access row at all is the normal case: level 0 (AccountTypes::SEC_PLAYER).
SELECT aa.gmlevel, aa.RealmID, COUNT(*)                             AS grants,
       GROUP_CONCAT(aa.id ORDER BY aa.id)                           AS account_ids
  FROM acore_auth.account_access AS aa
 GROUP BY aa.gmlevel, aa.RealmID
 ORDER BY aa.gmlevel, aa.RealmID;

SELECT (SELECT COUNT(*) FROM acore_auth.account)                    AS accounts,
       (SELECT COUNT(DISTINCT id) FROM acore_auth.account_access)   AS granted_accounts;

--    MAX() over the matching rows, not a join: one account can be granted on several realms,
--    and a join would then return the account row more than once.
SELECT aa.id, COUNT(*)                                              AS grants,
       MAX(aa.gmlevel)                                              AS max_level,
       MIN(aa.gmlevel)                                              AS min_level
  FROM acore_auth.account_access AS aa
 GROUP BY aa.id
HAVING COUNT(*) > 1;

-- 5. RBAC is not part of this API's access model. rbac_* describes which GM commands an
--    in-game session may run; the tables are empty on this server, and the API has no
--    gmlevel-based endpoints yet (README.md).
SELECT (SELECT COUNT(*) FROM acore_auth.rbac_account_permissions)   AS account_permissions,
       (SELECT COUNT(*) FROM acore_auth.rbac_permissions)           AS permissions,
       (SELECT COUNT(*) FROM acore_auth.rbac_linked_permissions)    AS linked_permissions;

-- 6. Bans. Both tables are empty here, so the queries' expression for "banned right now" is
--    taken from the server itself (LoginDatabase LOGIN_SEL_BANS): unbandate = bandate is a
--    permanent ban, otherwise the ban holds while unbandate is in the future. The `active`
--    column is not part of that decision, so the fixtures of the test database include a row
--    with active = 0 and a future unbandate to keep the two readings apart.
SELECT COUNT(*)                                                     AS account_bans,
       SUM(unbandate = bandate)                                     AS permanent_bans,
       SUM(unbandate > UNIX_TIMESTAMP())                            AS live_bans,
       SUM(active = 0)                                              AS inactive_flags
  FROM acore_auth.account_banned;

SELECT COUNT(*)                                                     AS ip_bans,
       COUNT(DISTINCT LENGTH(ip))                                   AS ip_lengths
  FROM acore_auth.ip_banned;

-- 7. The two dictionaries the account card labels: expansion (ExpansionFlags) and locale. On a
--    WotLK server expansion is 2, and locale is the same four-letter code the character
--    endpoints use, so the catalog dictionary of the account is a separate small one.
SELECT expansion, COUNT(*)                                          AS accounts
  FROM acore_auth.account
 GROUP BY expansion
 ORDER BY expansion;

SELECT locale, COUNT(*)                                             AS accounts
  FROM acore_auth.account
 GROUP BY locale
 ORDER BY accounts DESC;

-- 8. aowow has its own account table with bcrypt hashes. It cannot be a login source: extId,
--    the column that would tie it to an acore_auth id, is empty on this server, and the two
--    sets of names do not overlap. Recorded so that nobody reaches for it later.
SELECT COUNT(*)                                                     AS aowow_accounts,
       SUM(extId IS NULL)                                           AS without_ext_id,
       SUM(LOWER(SUBSTRING_INDEX(email, '@', 1)) IN
           (SELECT LOWER(username) FROM acore_auth.account))        AS name_overlap
  FROM aowow.aowow_account;
