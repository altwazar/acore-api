-- GET /api/v1/characters - filtered lists (stage 4 discovery).
--
-- The filter allowlist of the endpoint: guildId, guildName, race, class, gender, isBot.
-- No other column may be filtered on, and no filter may reach a column name chosen by the
-- client (AGENTS.md). Every value is a placeholder, never interpolated.
--
-- The same statements run against the research database and against the test database.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. ?guildId=4
-- Membership is the entry point, so the plan starts from guild_member.guildid_key (or
-- guildid_rank_key) instead of scanning characters. INNER JOIN is correct: a character that
-- belongs to a guild always has a guild_member row (guid is UNIQUE in guild_member, so a
-- character can be a member of at most one guild).
PREPARE characters_by_guild_id FROM
  'SELECT
      c.guid AS id, c.name AS name, g.guildid AS guild_id, g.name AS guild_name,
      c.gender AS gender, c.race AS race, c.class AS class, c.level AS level,
      a.username LIKE ''rndbot%'' AS is_bot
    FROM acore_characters.guild_member AS gm
    INNER JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    INNER JOIN acore_characters.characters AS c ON c.guid = gm.guid
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    WHERE gm.guildid = ?
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
SET @perPage = 20, @off = 0, @wantedGuildId = 4;
EXECUTE characters_by_guild_id USING @wantedGuildId, @perPage, @off;

-- 2. ?guildName=Restless Fools
-- guild.name is utf8mb4_unicode_ci, so equality and LIKE are case insensitive (the opposite of
-- characters.name, which is utf8mb4_bin). An exact match is the primary form; a prefix search
-- is possible with LIKE, it cannot use an index on the guild side but guild names are few.
PREPARE characters_by_guild_name FROM
  'SELECT
      c.guid AS id, c.name AS name, g.guildid AS guild_id, g.name AS guild_name,
      c.gender AS gender, c.race AS race, c.class AS class, c.level AS level,
      a.username LIKE ''rndbot%'' AS is_bot
    FROM acore_characters.guild AS g
    INNER JOIN acore_characters.guild_member AS gm ON gm.guildid = g.guildid
    INNER JOIN acore_characters.characters AS c ON c.guid = gm.guid
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    WHERE g.name = ?
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
SET @wantedGuildName = 'Restless Fools';
EXECUTE characters_by_guild_name USING @wantedGuildName, @perPage, @off;

-- 3. Every optional filter in one statement, NULL meaning "not filtered". This is the form the
-- repository can build once: each predicate is guarded by its own parameter, so the plan does
-- not depend on the combination and no string building is needed. Placeholders in a prepared
-- statement are positional, so a filter that appears twice in the text is supplied twice.
PREPARE characters_filtered FROM
  'SELECT
      c.guid AS id, c.name AS name, g.guildid AS guild_id, g.name AS guild_name,
      c.gender AS gender, c.race AS race, c.class AS class, c.level AS level,
      a.username LIKE ''rndbot%'' AS is_bot
    FROM acore_characters.characters AS c
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    WHERE (? IS NULL OR c.race = ?)
      AND (? IS NULL OR c.class = ?)
      AND (? IS NULL OR c.gender = ?)
      AND (? IS NULL OR gm.guildid = ?)
      AND (? IS NULL OR g.name = ?)
      AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
    ORDER BY c.guid
    LIMIT ? OFFSET ?';

-- race = 11 (Draenei), all other filters off
SET @race = 11, @class = NULL, @gender = NULL, @guildId = NULL, @guildName = NULL, @isBot = NULL;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @perPage, @off;

-- class = 6 (DeathKnight) and gender = 1 (female)
SET @race = NULL, @class = 6, @gender = 1;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @perPage, @off;

-- guildId = 21 (the only guild with both bots and players) and isBot = false
SET @race = NULL, @class = NULL, @gender = NULL, @guildId = 21, @isBot = 0;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @perPage, @off;

-- race = 10 (BloodElf) and class = 2 (Paladin), a combination no single filter can express
SET @race = 10, @class = 2, @gender = NULL, @guildId = NULL, @isBot = NULL;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @perPage, @off;

-- meta.total of a filtered list: the same FROM and WHERE, without ORDER BY and without the
-- page. guild_member.guid is UNIQUE, so neither LEFT JOIN can multiply the count.
PREPARE characters_filtered_count FROM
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
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot;

-- 4. isBot: the rule is a LIKE on the account name. account.username has a UNIQUE index and
-- utf8mb4_unicode_ci, so the prefix pattern is index range scans and case insensitive: the
-- research database stores the bot accounts as RNDBOT0..RNDBOT249 and the pattern matches them.
-- ?isBot=all is "no predicate at all", true/false compare the boolean expression with 1/0.
PREPARE characters_bots FROM
  'SELECT c.guid AS id, c.name AS name, a.username AS account_name,
          a.username LIKE ''rndbot%'' AS is_bot, c.level AS level
    FROM acore_auth.account AS a
    INNER JOIN acore_characters.characters AS c ON c.account = a.id
    WHERE (a.username LIKE ''rndbot%'') = ?
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
SET @playersOnly = 0;
EXECUTE characters_bots USING @playersOnly, @perPage, @off;

-- Negative cases the integration tests need: race 9 (Goblin, classMask 0 and side 0 in the game
-- data, no character has it) and guildId 999 (no such guild). Both must be an empty list, not an
-- error, with total = 0.
SET @race = 9, @class = NULL, @gender = NULL, @guildId = NULL, @guildName = NULL, @isBot = NULL;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @perPage, @off;
SET @wantedGuildId = 999;
EXECUTE characters_by_guild_id USING @wantedGuildId, @perPage, @off;

-- 5. A filter that is not in the allowlist but is needed to keep the list honest: guild less
-- characters are kept by the LEFT JOIN, an INNER JOIN would silently drop them. The research
-- database has 2507 characters and 345 memberships, so 2162 characters have no guild.
PREPARE characters_without_guild FROM
  'SELECT c.guid AS id, c.name AS name, c.level AS level
    FROM acore_characters.characters AS c
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    WHERE gm.guid IS NULL
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
EXECUTE characters_without_guild USING @perPage, @off;

-- Notes measured on the research database, see README.md for the fixture counts:
--   * race, class, gender, level have no secondary indexes: characters has PRIMARY (guid),
--     idx_account, idx_online, idx_name only. A filter on them is a primary key scan with a
--     filter step, which is fine for 2507 rows and would need a covering index at a larger size.
--   * guildId and guildName plans start from the guild side (guild PRIMARY, then
--     guild_member.guildid_key), so a guild page never scans the whole roster.
--   * one filtered page costs the same as an unfiltered one. Measured with prepared statements,
--     20 executions per shape in one connection, prepared SELECT 1 = 2 ms per round trip:
--     page of 50 with race=11 and isBot=true is 3 ms, page of one guild 2-3 ms, page of
--     characters without a guild 2 ms, the count of a filtered list 3-4 ms, an unfiltered page
--     of 50 is 3 ms.
