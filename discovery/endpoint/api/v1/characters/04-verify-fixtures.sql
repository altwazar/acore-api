-- GET /api/v1/characters - checks over the fixtures in testdata/seed (stage 4).
--
-- Runs against the test database (the read only user is enough):
--
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/characters/04-verify-fixtures.sql
--
-- The same statements run against the research database: they are the same tables, only the
-- amounts differ (2507 characters, 254 accounts, 21 guilds, 345 memberships there, and every
-- integrity check below is also clean there).

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Size of the fixtures. Expected on the test database:
--      accounts 40, characters 58, guilds 21, guild_rank 105, guild_member 48, character_talent 985
--      (985 = 978 exported rows + the 7 synthesized in 06-character-talent.sql)
--    (the arena, achievement, skill and reference tables added with the card are counted
--    in 09-verify-card-fixtures.sql)
SELECT 'account' AS fixture_table, COUNT(*) AS rows_loaded FROM acore_auth.account
UNION ALL SELECT 'characters', COUNT(*) FROM acore_characters.characters
UNION ALL SELECT 'guild', COUNT(*) FROM acore_characters.guild
UNION ALL SELECT 'guild_rank', COUNT(*) FROM acore_characters.guild_rank
UNION ALL SELECT 'guild_member', COUNT(*) FROM acore_characters.guild_member
UNION ALL SELECT 'character_talent', COUNT(*) FROM acore_characters.character_talent;

-- 2. Referential integrity. Every value must be 0, otherwise a fixture is missing or the
--    selection in testdata/seed/manifest.tsv is not closed.
SELECT 'characters without an account' AS check_name, COUNT(*) AS bad
  FROM acore_characters.characters AS c
  LEFT JOIN acore_auth.account AS a ON a.id = c.account WHERE a.id IS NULL
UNION ALL
SELECT 'members without a character', COUNT(*)
  FROM acore_characters.guild_member AS gm
  LEFT JOIN acore_characters.characters AS c ON c.guid = gm.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'members without a guild', COUNT(*)
  FROM acore_characters.guild_member AS gm
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid WHERE g.guildid IS NULL
UNION ALL
SELECT 'members without a rank row', COUNT(*)
  FROM acore_characters.guild_member AS gm
  LEFT JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
  WHERE gr.rid IS NULL
UNION ALL
SELECT 'guilds without a leader row', COUNT(*)
  FROM acore_characters.guild AS g
  LEFT JOIN acore_characters.characters AS c ON c.guid = g.leaderguid WHERE c.guid IS NULL
UNION ALL
SELECT 'guilds with no member at all', COUNT(*)
  FROM acore_characters.guild AS g
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guildid = g.guildid WHERE gm.guildid IS NULL
UNION ALL
SELECT 'talent rows without a character', COUNT(*)
  FROM acore_characters.character_talent AS t
  LEFT JOIN acore_characters.characters AS c ON c.guid = t.guid WHERE c.guid IS NULL
UNION ALL
SELECT 'characters with a membership in two guilds', COUNT(*)
  FROM (SELECT guid FROM acore_characters.guild_member GROUP BY guid HAVING COUNT(*) > 1) AS duplicated;

-- 3. The endpoint fields the fixtures can prove, and the enum values the catalog has to cover.
--    Expected on the test database: 10 races, 10 classes, 2 genders, 23 levels between 1 and 80,
--    51 bots and 7 players, 10 characters without a guild.
SELECT COUNT(DISTINCT c.race) AS races,
       COUNT(DISTINCT c.class) AS classes,
       COUNT(DISTINCT c.gender) AS genders,
       COUNT(DISTINCT c.level) AS levels,
       MIN(c.level) AS min_level, MAX(c.level) AS max_level,
       SUM(a.username LIKE 'rndbot%') AS bots,
       SUM(NOT (a.username LIKE 'rndbot%')) AS players,
       SUM(gm.guid IS NULL) AS without_guild
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid;

--    The individual values, they are the list an integration test table is built from:
SELECT c.race AS race, COUNT(*) AS characters,
       SUM(c.race IN (1, 3, 4, 7, 11)) AS alliance, SUM(c.race NOT IN (1, 3, 4, 7, 11)) AS horde
  FROM acore_characters.characters AS c GROUP BY c.race ORDER BY c.race;
SELECT c.class AS class, COUNT(*) AS characters
  FROM acore_characters.characters AS c GROUP BY c.class ORDER BY c.class;
SELECT c.gender AS gender, COUNT(*) AS characters
  FROM acore_characters.characters AS c GROUP BY c.gender ORDER BY c.gender;
SELECT (a.username LIKE 'rndbot%') AS is_bot, COUNT(*) AS characters,
       MIN(c.level) AS min_level, MAX(c.level) AS max_level
  FROM acore_characters.characters AS c INNER JOIN acore_auth.account AS a ON a.id = c.account
 GROUP BY is_bot ORDER BY is_bot;

-- 4. The guild shapes the fixtures reproduce. On the research database 20 of the 21 guilds have
--    bot members only, one guild (21 "Restless Fools", 45 members) is mixed: 40 bots and the 5
--    characters of the real players. The fixtures keep all 21 guilds and all their rank rows, and
--    take 2 or 3 members out of each bot guild plus the whole mixed guild, so both a single guild
--    page and a mixed guild page are testable.
SELECT g.guildid, g.name AS guild_name,
       COUNT(gm.guid) AS members,
       SUM(a.username LIKE 'rndbot%') AS bot_members,
       SUM(NOT (a.username LIKE 'rndbot%')) AS player_members,
       (SELECT COUNT(*) FROM acore_characters.guild_rank AS gr WHERE gr.guildid = g.guildid) AS ranks
  FROM acore_characters.guild AS g
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guildid = g.guildid
  LEFT JOIN acore_characters.characters AS c ON c.guid = gm.guid
  LEFT JOIN acore_auth.account AS a ON a.id = c.account
 GROUP BY g.guildid, g.name ORDER BY g.guildid;
-- test database: guilds 1..20 have 2 bot members (guild 18 has 3), guild 21 has 2 bot members and
-- 5 player members, every guild has 5 rank rows

-- 5. Filters of 02-filters.sql have to return rows on the fixtures. Expected counts on the test
--    database are in the comments of each statement; anything else means the fixtures changed.
PREPARE count_filtered FROM
  'SELECT COUNT(*)
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    WHERE (? IS NULL OR c.race = ?)
      AND (? IS NULL OR c.class = ?)
      AND (? IS NULL OR c.gender = ?)
      AND (? IS NULL OR gm.guildid = ?)
      AND (? IS NULL OR g.name = ?)
      AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)';

-- every character (58), only bots (51), only players (7), race 11 (10), class 6 (6),
-- female (32), guild 21 (7), guild "Legion of the Dark" (3), guild 21 and players (5)
SET @race = NULL, @class = NULL, @gender = NULL, @guildId = NULL, @guildName = NULL, @isBot = NULL;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @isBot = 1;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @isBot = 0;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @isBot = NULL, @race = 11;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @race = NULL, @class = 6;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @class = NULL, @gender = 1;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @gender = NULL, @guildId = 21;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @guildId = NULL, @guildName = 'Legion of the Dark';
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @guildName = NULL, @guildId = 21, @isBot = 0;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;

-- 6. Empty results must also be reachable, they are the "list is empty, total is 0" case of the
--    endpoint: race 9 (Goblin, no character has it), race 12 (Fel Orc, unplayable), and guild 999
--    (does not exist). All three must be 0.
SET @guildId = NULL, @guildName = NULL, @isBot = NULL, @gender = NULL, @class = NULL, @race = 9;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SET @race = 12;
EXECUTE count_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId, @guildId,
  @guildName, @guildName, @isBot, @isBot;
SELECT COUNT(*) AS guild_999_members FROM acore_characters.guild_member WHERE guildid = 999;

-- 7. Nothing that looks like a secret or a personal value in the fixtures. Every count must be 0.
--    The salt and the verifier of the accounts are all zero bytes, the session key is NULL, the
--    mail addresses are empty, the two IP columns are the loopback address, the guild text fields
--    and the officer notes of the members are empty strings.
--
--    The zero-hash check covers the exported accounts only (ids below 9000). The auth fixtures of
--    testdata/seed/15-account-auth.sql start at 9001 and carry real SRP6 pairs on purpose: the
--    login endpoint cannot be checked against a zeroed hash. Their own check is
--    discovery/endpoint/api/v1/auth/02-verify-auth-fixtures.sql.
SELECT 'salt or verifier with a non zero byte' AS check_name, COUNT(*) AS bad
  FROM acore_auth.account
 WHERE id < 9000
   AND (HEX(salt) <> REPEAT('00', LENGTH(salt)) OR HEX(verifier) <> REPEAT('00', LENGTH(verifier)))
UNION ALL
SELECT 'account with a session key', COUNT(*) FROM acore_auth.account WHERE session_key IS NOT NULL
UNION ALL
SELECT 'account with a mail address', COUNT(*) FROM acore_auth.account
 WHERE email <> '' OR reg_mail <> ''
UNION ALL
SELECT 'account with an address other than 127.0.0.1', COUNT(*) FROM acore_auth.account
 WHERE last_ip <> '127.0.0.1' OR last_attempt_ip <> '127.0.0.1'
UNION ALL
SELECT 'guild with info or motd', COUNT(*) FROM acore_characters.guild
 WHERE info <> '' OR motd <> ''
UNION ALL
SELECT 'member with a note', COUNT(*) FROM acore_characters.guild_member
 WHERE pnote <> '' OR offnote <> ''
UNION ALL
SELECT 'character with a non ascii name', COUNT(*) FROM acore_characters.characters
 WHERE name REGEXP '[^ -~]';
