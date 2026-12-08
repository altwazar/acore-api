-- The auth fixtures of the test database (testdata/seed/15-account-auth.sql), stage 10.
--
-- Run against the test database only: it reads the seeded rows and states what the auth
-- endpoints and their tests expect from them. The query texts below are the query texts of
-- db/queries/auth/auth.sql (PREPARE + EXECUTE ... USING, the same form the rest of discovery/
-- uses), so the expectations were produced by the same SQL the Go code will send.
--
--   make testdb && make seed
--   ./scripts/testdb.sh exec < discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql
--
-- Every "bad" count below must be 0, every "rows" count is written next to it.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The fixture set itself: ten accounts, every one with a salt and a verifier of the width
--    the columns declare (binary(32)); the check that both widths are right must answer 10.
--    One account is the exception by design: 9010 (TESTMULTI) carries a zeroed verifier, it
--    exists only to hold two account_access rows, and no login can succeed for it.
SELECT COUNT(*)                                                     AS fixture_accounts,
       SUM(LENGTH(salt) = 32 AND LENGTH(verifier) = 32)             AS width_ok,
       SUM(HEX(verifier) = REPEAT('00', 32))                        AS zero_verifier
  FROM acore_auth.account
 WHERE id BETWEEN 9001 AND 9010;

-- 2. The SRP6 pairs of the fixtures, stated as hex and compared with the rows. A seed row and
--    these constants can only disagree if one of them was edited: all three lists come from the
--    same code - the program of README.md prints them, internal/auth/srp6_test.go holds them as
--    vectors and this file holds them as constants. Changing the SRP6 code therefore means
--    changing all three, and the check below is what notices a seed that was not updated.
--    The pairs are the folded ones: the verifier is built over the upper-cased name and password
--    the server's own registration path stores, so a fixture whose name is stored in upper case
--    has the same verifier a realm would write for that password.
--    TESTMULTI (9010) is not in the list: its verifier is zeroed on purpose.
SELECT 'fixture hash differs from the stated pair' AS check_name, COUNT(*) AS bad
  FROM acore_auth.account AS a
  JOIN (SELECT 'TESTUSER' AS username,
               '1111111111111111111111111111111111111111111111111111111111111111' AS want_salt,
               'DF13160FE529BDA8D35FB1E230499D7D051C579661F7A6ECD1DB180527CDBF29' AS want_verifier
        UNION ALL SELECT 'TESTGM',
               '1212121212121212121212121212121212121212121212121212121212121212',
               'CF28DF676C3D77DDBB242546F404592FED010DEAE3C6CC0582C282C4E56CE50B'
        UNION ALL SELECT 'TESTADMIN',
               '1313131313131313131313131313131313131313131313131313131313131313',
               '3B719792DE5105889719F4C234564433C76058E235DB626A3FFD4DEAAF1C3B24'
        UNION ALL SELECT 'TESTREALM',
               '1414141414141414141414141414141414141414141414141414141414141414',
               '553684860121D472A469F56F1252749D84AC4CFC332660F274933075DEF3680F'
        UNION ALL SELECT 'TESTLOCKED',
               '1515151515151515151515151515151515151515151515151515151515151515',
               'AA65C4E51F85294170B17CFEAB260F1FBA722F174E82CC6E76E6FBD644852F27'
        UNION ALL SELECT 'TESTBANNED',
               '1616161616161616161616161616161616161616161616161616161616161616',
               '69E33C62BDB1435DCD8108116B3A460B1262F30CEC16AFD4EB46D16777A7AE60'
        UNION ALL SELECT 'TESTEXPIRED',
               '1717171717171717171717171717171717171717171717171717171717171717',
               '489D442C377C5E971BEA133F52F82C9999E666ACF083FC75080635D99ECB897C'
        UNION ALL SELECT 'RNDBOT9001',
               '1818181818181818181818181818181818181818181818181818181818181818',
               'D60EEF05E9E04CD1BB565C0E5394C240A76F5B527EEC39A3DFF1B73FF6D2E57E'
        UNION ALL SELECT 'TESTUNFLAG',
               '1919191919191919191919191919191919191919191919191919191919191919',
               'CFEC6EBBA68234532FF2DFC2EDE290E2911578165DDE7E23934D1A59470EF755') AS want
    ON want.username = a.username COLLATE utf8mb4_unicode_ci
 WHERE a.id BETWEEN 9001 AND 9009
   AND (UPPER(HEX(a.salt)) <> want.want_salt OR UPPER(HEX(a.verifier)) <> want.want_verifier);

-- 3. The login query, prepared exactly as db/queries/auth/auth.sql writes it. The username is
--    compared case-insensitively, so three spellings of one name must find the same row, and
--    the row's own spelling (uppercase here) is the one the SRP6 check uses.
--
--    The statement returns salt and verifier as raw bytes, so read this file with
--    `mysql --binary-mode` (or pipe it through `tr -d '\000'`). The first EXECUTE below shows
--    that full row; the rest run the same query without the two binary columns, so that the
--    table of expectations stays readable - nothing else in it differs.
PREPARE login FROM
  'SELECT a.id, a.username, a.salt, a.verifier, a.locked, a.expansion, a.locale,
          (a.username LIKE ''rndbot%'') AS is_bot,
          (SELECT COALESCE(MAX(aa.gmlevel), 0)
             FROM acore_auth.account_access AS aa
            WHERE aa.id = a.id AND aa.RealmID IN (-1, ?)) AS gmlevel
     FROM acore_auth.account AS a
    WHERE a.username = ?
    LIMIT 1';
PREPARE login_state FROM
  'SELECT a.id, a.username, a.locked, a.expansion, a.locale,
          (a.username LIKE ''rndbot%'') AS is_bot,
          (SELECT COALESCE(MAX(aa.gmlevel), 0)
             FROM acore_auth.account_access AS aa
            WHERE aa.id = a.id AND aa.RealmID IN (-1, ?)) AS gmlevel
     FROM acore_auth.account AS a
    WHERE a.username = ?
    LIMIT 1';

SET @realm = -1;
SET @name = 'TESTUSER';
EXECUTE login USING @realm, @name;      -- the full row, with the two binary columns

--    name, realm, expected: is_bot, locked, gmlevel
SET @name = 'TESTUSER';
EXECUTE login_state USING @realm, @name;
SET @name = 'testuser';
EXECUTE login_state USING @realm, @name;
SET @name = 'tEsTuSeR';
EXECUTE login_state USING @realm, @name;
SET @name = 'RNDBOT9001';
EXECUTE login_state USING @realm, @name;   -- is_bot = 1
SET @name = 'TESTLOCKED';
EXECUTE login_state USING @realm, @name;   -- locked = 1
SET @name = 'TESTGM';
EXECUTE login_state USING @realm, @name;   -- gmlevel 2
SET @name = 'TESTADMIN';
EXECUTE login_state USING @realm, @name;   -- gmlevel 3

--    The realm half: TESTREALM is granted on RealmID 1 only, so with the default realm of the
--    API (-1) it reads as level 0, and as level 2 when the API is told about realm 1.
SET @name = 'TESTREALM';
SET @realm = -1;
EXECUTE login_state USING @realm, @name;   -- gmlevel 0
SET @realm = 1;
EXECUTE login_state USING @realm, @name;   -- gmlevel 2

--    TESTMULTI is granted twice (level 1 on every realm, level 3 on realm 4): MAX() answers 1
--    and 3, and the query still returns one row per EXECUTE.
SET @name = 'TESTMULTI';
SET @realm = -1;
EXECUTE login_state USING @realm, @name;   -- gmlevel 1
SET @realm = 4;
EXECUTE login_state USING @realm, @name;   -- gmlevel 3

--    A name that is not in the table must return no row at all - the login path then spends a
--    dummy SRP6 computation and answers the same 401 as for a wrong password.
SET @realm = -1;
SET @name = 'NOSUCHACCOUNT';
EXECUTE login_state USING @realm, @name;

DEALLOCATE PREPARE login;
DEALLOCATE PREPARE login_state;

-- 4. The card query: the counters are read as unix numbers, so a NULL last_login must come back
--    as 0 through COALESCE (the DTO then omits the field) and a real one must not depend on the
--    session time zone. The two fixtures below are the pair that shows both halves.
PREPARE card FROM
  'SELECT a.id, a.username, a.locked,
          UNIX_TIMESTAMP(a.joindate) AS joindate,
          COALESCE(UNIX_TIMESTAMP(a.last_login), 0) AS last_login,
          a.totaltime, a.expansion, a.locale,
          (a.username LIKE ''rndbot%'') AS is_bot,
          (SELECT COALESCE(MAX(aa.gmlevel), 0)
             FROM acore_auth.account_access AS aa
            WHERE aa.id = a.id AND aa.RealmID IN (-1, ?)) AS gmlevel
     FROM acore_auth.account AS a
    WHERE a.id = ?
    LIMIT 1';
SET @realm = -1;
SET @id = 9001;
EXECUTE card USING @realm, @id;         -- last_login is a real moment, totaltime 3600
SET @id = 9002;
EXECUTE card USING @realm, @id;         -- last_login NULL -> 0, locale ruRU
SET @id = 424242;
EXECUTE card USING @realm, @id;         -- no row: the token names an account that is gone
DEALLOCATE PREPARE card;

-- 5. The account ban expression. TESTBANNED is a permanent ban (bandate = unbandate = 0),
--    TESTUNFLAG has a future unbandate and active = 0 (the server decides by unbandate, so this
--    is banned), TESTEXPIRED has a past unbandate (not banned), and TESTUSER has no ban row at
--    all - which the repository reads as "not banned", not as an error.
PREPARE ban FROM
  'SELECT (ab.unbandate = ab.bandate OR ab.unbandate > UNIX_TIMESTAMP()) AS banned
     FROM acore_auth.account_banned AS ab
    WHERE ab.id = ?
    ORDER BY ab.unbandate DESC
    LIMIT 1';
SET @id = 9006;
EXECUTE ban USING @id;                  -- 1: permanent
SET @id = 9009;
EXECUTE ban USING @id;                  -- 1: active flag cleared, unbandate in the future
SET @id = 9007;
EXECUTE ban USING @id;                  -- 0: the ban is over
SET @id = 9001;
EXECUTE ban USING @id;                  -- no row at all
DEALLOCATE PREPARE ban;

-- 6. The address ban. 198.51.100.0/24 is TEST-NET-2 (RFC 5737), the addresses the fixtures use
--    for the login probe. The third one has no row, which is the state of every normal client.
PREPARE ipban FROM
  'SELECT (ib.unbandate = ib.bandate OR ib.unbandate > UNIX_TIMESTAMP()) AS banned
     FROM acore_auth.ip_banned AS ib
    WHERE ib.ip = ?
    ORDER BY ib.unbandate DESC
    LIMIT 1';
SET @ip = '198.51.100.7';
EXECUTE ipban USING @ip;                -- 1
SET @ip = '198.51.100.8';
EXECUTE ipban USING @ip;                -- 0: the ban is over
SET @ip = '198.51.100.9';
EXECUTE ipban USING @ip;                -- no row at all
DEALLOCATE PREPARE ipban;

-- 7. The fixtures do not disturb the character fixtures: no character belongs to a fixture
--    account, and the bot rule of the character list still counts the same accounts as before.
SELECT 'character owned by an auth fixture' AS check_name, COUNT(*) AS bad
  FROM acore_characters.characters AS c
  JOIN acore_auth.account AS a ON a.id = c.account
 WHERE a.id BETWEEN 9001 AND 9010;

SELECT COUNT(*)                                                     AS bot_accounts,
       SUM(username LIKE 'rndbot%')                                 AS bot_by_name,
       COUNT(*) - SUM(username LIKE 'rndbot%')                      AS not_bot
  FROM acore_auth.account;
