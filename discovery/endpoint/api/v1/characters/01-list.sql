-- GET /api/v1/characters - the base list query (stage 4 discovery).
--
-- Runs unchanged against the research database and against the test database: every table is
-- qualified by its schema and both database sets use the same schema names. Run it with the
-- read only user, prepared statements need no extra privilege:
--
--   mysql -h 127.0.0.1 -P 3307 -u acore -p < discovery/endpoint/api/v1/characters/01-list.sql
--
-- The endpoint fields and where they come from:
--   id        acore_characters.characters.guid
--   name      acore_characters.characters.name
--   guild     acore_characters.guild_member -> acore_characters.guild (characters has no
--             guild column, membership is only in guild_member, one row per character)
--   gender    acore_characters.characters.gender (0 male, 1 female)
--   race      acore_characters.characters.race (numeric code, the key is in internal/catalog)
--   faction   not stored anywhere, derived from race, see README.md
--   isBot     acore_auth.account.username LIKE 'rndbot%'
--   level     acore_characters.characters.level
--   class     acore_characters.characters.class (numeric code, the key is in internal/catalog)
--
-- The driving index scan is the primary key of characters, which is also the ORDER BY, and the
-- three other tables are reached by a single row index lookup per character: account PRIMARY,
-- guild_member guid_key, guild PRIMARY. The measured plan is at the end of this file.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- One page. LIMIT ? OFFSET ? works only in a prepared statement, a user variable cannot be
-- used inside LIMIT directly (ERROR 1064), which is also how sqlc sends the query.
PREPARE characters_list FROM
  'SELECT
      c.guid                        AS id,
      c.name                        AS name,
      g.guildid                     AS guild_id,
      g.name                        AS guild_name,
      c.gender                      AS gender,
      c.race                        AS race,
      c.class                       AS class,
      c.level                       AS level,
      a.username LIKE ''rndbot%''   AS is_bot
    FROM acore_characters.characters AS c
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    ORDER BY c.guid
    LIMIT ? OFFSET ?';

SET @page = 1, @perPage = 20;
SET @off = (@page - 1) * @perPage;
EXECUTE characters_list USING @perPage, @off;

-- meta.total: the LEFT JOINs cannot duplicate rows, guild_member.guid is UNIQUE, so a plain
-- COUNT(*) of the same FROM is the size of the unfiltered list.
PREPARE characters_count FROM
  'SELECT COUNT(*)
    FROM acore_characters.characters AS c
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid';
EXECUTE characters_count;

-- The same page with the faction column resolved in SQL. The Go implementation should resolve
-- it from the race code in internal/catalog instead of repeating the ids in every query; the
-- CASE is here to show that the field needs no extra join.
PREPARE characters_list_with_faction FROM
  'SELECT
      c.guid AS id,
      c.name AS name,
      g.guildid AS guild_id,
      g.name AS guild_name,
      c.gender AS gender,
      c.race AS race,
      CASE WHEN c.race IN (1, 3, 4, 7, 11) THEN ''Alliance'' ELSE ''Horde'' END AS faction,
      c.class AS class,
      c.level AS level,
      a.username LIKE ''rndbot%'' AS is_bot
    FROM acore_characters.characters AS c
    INNER JOIN acore_auth.account AS a ON a.id = c.account
    LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
EXECUTE characters_list_with_faction USING @perPage, @off;

-- Two more fields the guild tables can add without another join, kept here for reference:
-- the guild rank of the character and whether it leads the guild.
PREPARE characters_guild_detail FROM
  'SELECT c.guid AS id, gm.rank AS guild_rank, gr.rname AS guild_rank_name,
          (g.leaderguid = c.guid) AS is_guild_leader
    FROM acore_characters.characters AS c
    INNER JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
    INNER JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
    INNER JOIN acore_characters.guild_rank AS gr ON gr.guildid = gm.guildid AND gr.rid = gm.rank
    ORDER BY c.guid
    LIMIT ? OFFSET ?';
EXECUTE characters_guild_detail USING @perPage, @off;

-- Measured plan of the page on the research database (2507 characters, 254 accounts,
-- 345 memberships): no filesort and no temporary table, the driving index scan is the primary
-- key of characters, which is also the ORDER BY, so any page is read in index order.
--
--   -> Limit/Offset: 50/100 row(s)  (cost=1663 rows=50)
--       -> Nested loop left join  (cost=1663 rows=150)
--           -> Nested loop left join  (cost=1111 rows=150)
--               -> Nested loop inner join  (cost=558 rows=150)
--                   -> Index scan on c using PRIMARY  (cost=5.97 rows=150)
--                   -> Single-row index lookup on a using PRIMARY (id=c.`account`)
--               -> Single-row index lookup on gm using guid_key (guid=c.guid)
--           -> Single-row index lookup on g using PRIMARY (guildid=gm.guildid)
--
-- The count of the same list runs on its own, and the optimizer drives it from the other side:
-- it reads every account through the UNIQUE username index and reaches the characters through
-- idx_account, all of it covering indexes, so the count never touches the wide character rows.
--
--   -> Aggregate: count(0)  (cost=2033 rows=1)
--       -> Nested loop left join  (cost=1817 rows=2158)
--           -> Nested loop left join  (cost=1062 rows=2158)
--               -> Nested loop inner join  (cost=306 rows=2158)
--                   -> Covering index scan on a using idx_username  (cost=26.7 rows=254)
--                   -> Covering index lookup on c using idx_account (account=a.id)
--               -> Single-row index lookup on gm using guid_key (guid=c.guid)
--           -> Single-row covering index lookup on g using PRIMARY (guildid=gm.guildid)
--
-- Timing on the research database, prepared statements, 20 executions per shape in one
-- connection, every shape measured twice (the prepared SELECT 1 baseline, i.e. one round trip,
-- is 2 ms):
--   page of 20                         2 ms per execution
--   page of 50                         3 ms
--   page of 50, last page (offset 2450)         7-8 ms
--   count of the whole list            4 ms
-- So the list and its count cost one round trip each; the deep offset is the only shape that
-- reads a thousand rows before it answers, and it stays below 10 ms.
