-- GET /api/v1/characters - the ?guildName= search filter (stage 8).
--
-- ?guildName= keeps its name and stops being the exact match 02-filters.sql measured: a UI
-- search box for a guild cannot expect the whole name to be typed correctly, so the match
-- becomes a substring, the same shape ?name= has (05-name-filter.sql). No second filter is
-- added beside it: guildId still selects one guild precisely, and a full name typed into
-- ?guildName= finds the rows the exact match found (measured in section 8: guild 21 gives 7
-- rows by 'Restless Fools' and by 'restless fools'). The other filters are
-- unchanged, and so is the FROM: guild_member and guild stay LEFT JOINs, and a guild-less
-- character simply never satisfies a LIKE on g.name (NULL LIKE ... is NULL, section 7).
--
-- The statements use PREPARE + EXECUTE ... USING on purpose: the text matches what sqlc
-- takes from db/queries/characters/characters.sql, and EXECUTE supplies the parameter
-- values, so the query runs exactly as the Go code will run it. The file works on both
-- the research database and the test database; the counts in section 8 are the test
-- database fixtures (51 characters, 21 guilds, 48 memberships).

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The column the filter reads, and why its search is not like the character one.
-- guild.name is varchar(24) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci; characters.name
-- is varchar(12) utf8mb4_bin. Two different lengths (a term longer than 24 can match nobody)
-- and two different ideas about case.
SELECT COLUMN_NAME, CHARACTER_MAXIMUM_LENGTH, CHARACTER_SET_NAME, COLLATION_NAME
  FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = 'acore_characters' AND TABLE_NAME = 'guild' AND COLUMN_NAME = 'name';

-- A plain LIKE on guild.name is already case insensitive, which the character column is not:
-- all three spellings find the same two guilds ('Dynasty of Winterwood', 'Endless Dynasty').
SELECT COUNT(*) AS like_lower FROM acore_characters.guild WHERE name LIKE '%dyn%';
SELECT COUNT(*) AS like_upper FROM acore_characters.guild WHERE name LIKE '%DYN%';
SELECT COUNT(*) AS like_mixed FROM acore_characters.guild WHERE name LIKE '%DyN%';
SELECT COUNT(*) AS lower_both FROM acore_characters.guild WHERE LOWER(name) LIKE LOWER('%DyN%');

-- 2. Diacritics: utf8mb4_unicode_ci is a UCA collation and compares at primary strength, so
-- an accented letter and its plain form are equal - in both directions. utf8mb4_bin, the
-- collation of characters.name, has no folding at all, and the connection default
-- utf8mb4_0900_ai_ci folds like any other UCA collation. The consequence for the API: the
-- guild search does not have to repeat the name the way the database stores it, while the
-- character search does (05-name-filter.sql, section 4).
SELECT ('é' COLLATE utf8mb4_unicode_ci) = ('e' COLLATE utf8mb4_unicode_ci) AS acollate_ci_folds;
SELECT ('é' COLLATE utf8mb4_bin) = ('e' COLLATE utf8mb4_bin) AS bin_folds;
SELECT ('Cafe' COLLATE utf8mb4_unicode_ci) LIKE ('%café%' COLLATE utf8mb4_unicode_ci) AS ci_like_accent;
SELECT ('Café' COLLATE utf8mb4_unicode_ci) LIKE ('%cafe%' COLLATE utf8mb4_unicode_ci) AS ci_like_accent_back;
SELECT ('Cafe' COLLATE utf8mb4_bin) LIKE ('%café%' COLLATE utf8mb4_bin) AS bin_like_accent;

-- The same folding through the path the Go code uses: a value with the column's collation
-- compared with a prepared statement parameter (the driver sends utf8mb4 text, the
-- connection collation is utf8mb4_0900_ai_ci). The extra row is a synthetic guild name -
-- the seed has ASCII names only - and it is still read as a column, so the comparison
-- resolves to the column's collation. 'cafe' finds 'Cafe with accent': accents are not
-- significant even when the term arrives as a parameter.
PREPARE guild_accent FROM
  'SELECT COUNT(*) AS hits
     FROM (SELECT name FROM acore_characters.guild
           UNION ALL
           SELECT _utf8mb4''Café Omega'' FROM DUAL) AS x
    WHERE LOWER(x.name) LIKE LOWER(?)';
SET @t_accent_lower = '%cafe%', @t_accent_upper = '%CAFÉ%';
EXECUTE guild_accent USING @t_accent_lower;
EXECUTE guild_accent USING @t_accent_upper;

-- 3. Why LOWER ships anyway, when the column is already insensitive. Both operands of the
-- comparison are lowered, so the result does not depend on which collation the comparison
-- resolves to: the column's utf8mb4_unicode_ci, the connection's utf8mb4_0900_ai_ci, or a
-- column some future server recreates in a _bin collation. It also makes the guild predicate
-- textually identical to the character predicate, and the escaping in Go (repository.likePattern)
-- is one helper for both searches rather than two.
PREPARE guild_collation FROM
  'SELECT COLLATION(g.name) AS column_side, COLLATION(LOWER(g.name)) AS lowered,
          COLLATION(?) AS parameter_side
     FROM acore_characters.guild AS g LIMIT 1';
SET @t_dyn = '%dyn%';
EXECUTE guild_collation USING @t_dyn;

-- The two collations differ in coercibility, not just in name: the column side is coercibility
-- 2, a parameter is 4, so the column wins and there is no "illegal mix of collations" error.
-- Every statement below runs that comparison and none of them fails.
SELECT 'no error: the prepared form below executes' AS note;

-- 4. Escaping works the same way as for ?name=: the Go side wraps the term in %...% and escapes
-- %, _ and backslash with MySQL's default escape character, which stands while NO_BACKSLASH_ESCAPES
-- is absent from sql_mode (measured on the test database, same server as 05-name-filter.sql).
-- No guild name contains % or _, so an escaped term finds nothing instead of the whole roster.
SELECT @@sql_mode, @@version;
SELECT COUNT(*) AS guilds FROM acore_characters.guild;

PREPARE guild_escaped FROM
  'SELECT COUNT(*) AS hits FROM acore_characters.guild WHERE LOWER(name) LIKE LOWER(?)';
SET @t_percent = '%\\%%', @t_underscore = '%\\_%', @t_backslash = '%\\\\%';
EXECUTE guild_escaped USING @t_percent;
EXECUTE guild_escaped USING @t_underscore;
EXECUTE guild_escaped USING @t_backslash;
-- the belt-and-braces form for a server that runs with NO_BACKSLASH_ESCAPES, not chosen for the
-- same reason as in 05: it would repeat in all seventeen queries
PREPARE guild_escaped_bang FROM
  'SELECT COUNT(*) AS hits FROM acore_characters.guild WHERE name LIKE ? ESCAPE ''!''';
SET @t_percent_bang = '%!%';
EXECUTE guild_escaped_bang USING @t_percent_bang;

-- 5. The final WHERE: eight guarded predicates, the guild search arriving as a finished LIKE
-- pattern (guild_name_like) exactly like name_like. This is the text sqlc generates for all
-- seventeen queries (1 count + 8 sortable fields x 2 directions); guild_name_like takes the
-- place guild_name had.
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
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))
       AND (? IS NULL OR LOWER(g.name) LIKE LOWER(?))
     ORDER BY c.name, c.guid
     LIMIT ? OFFSET ?';
-- the guild search alone: every other filter is off
SET @race = NULL, @class = NULL, @gender = NULL, @guildId = NULL, @isBot = NULL, @nameLike = NULL;
SET @off = 0, @perPage = 100;
SET @guildLike = '%dyn%';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike, @perPage, @off;
-- the same term typed in upper case: the selection cannot change
SET @guildLike = '%DYN%';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike, @perPage, @off;
SET @guildLike = '%restless fools%';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike, @perPage, @off;

-- meta.total of the same selection: the same FROM and WHERE, no ORDER BY, no page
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
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))
       AND (? IS NULL OR LOWER(g.name) LIKE LOWER(?))';
SET @guildLike = '%dyn%';
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;

-- a term longer than the column: varchar(24) stores no guild name of 25 characters, so there
-- is no match - an empty list, not an error (the same rule as a 13 character name term)
SET @guildLike = '%aaaaaaaaaaaaaaaaaaaaaaaaa%';
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @guildLike = '%zzz%';
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;

-- 6. Filters combine, and the guild search composes with the guildId it replaces nothing of:
-- guild 21 is both searched (by name) and pinned (by id).
PREPARE filtered_count_with_vars FROM
  'SELECT COUNT(*)
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     WHERE (? IS NULL OR c.race = ?)
       AND (? IS NULL OR c.class = ?)
       AND (? IS NULL OR c.gender = ?)
       AND (? IS NULL OR gm.guildid = ?)
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))
       AND (? IS NULL OR LOWER(g.name) LIKE LOWER(?))';
-- guildName=restless with isBot=true, then isBot=false: guild 21 mixes bots and players
SET @guildLike = '%restless%', @isBot = 1;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @isBot = 0;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @isBot = NULL;
-- guildName=dyn with isBot=false: every member of guilds 5 and 7 is a bot, so the selection is
-- empty while the request stays valid
SET @guildLike = '%dyn%';
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @guildLike = '%dyn%', @isBot = 1;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @isBot = NULL;
-- guildName=e with race=4 (the guild search combined with an ordinary value filter)
SET @guildLike = '%e%', @race = 4;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @race = NULL;
-- guildName=restless and name=ke: both LIKE predicates in one selection
SET @nameLike = '%ke%';
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @nameLike = NULL;
-- guildName=restless with guildId=21 (the same rows) and with guildId=5 (an empty intersection:
-- 'Dynasty of Winterwood' does not contain 'restless')
SET @guildId = 21;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @guildId = 5;
EXECUTE filtered_count_with_vars USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @isBot, @isBot, @nameLike, @nameLike, @guildLike, @guildLike;
SET @guildId = NULL;

-- 7. Index and plan. guild has PRIMARY(guildid) only - 02-filters.sql noted that guild.name has
-- no index - and a leading % makes any B-tree useless for a substring anyway. That costs nothing
-- here: MySQL reads the whole guild table (21 rows on the seed, a few thousand on a busy private
-- server) and then walks guildid_key and the PRIMARYs, so the plan starts from guild instead of
-- from the roster, and the character scan of the other filters never appears.
EXPLAIN SELECT c.guid
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
 WHERE LOWER(g.name) LIKE LOWER('%dyn%');
SHOW INDEX FROM acore_characters.guild;

-- The LEFT JOINs survive the filter: the plan reads guild first, but the row set is the same as
-- an INNER JOIN would give, because a character with no guild_member row has no g.name to match.
-- On the seed that is the difference between 51 characters and 48 members: a pattern that matches
-- every guild name still answers 48 rows, and the three guild-less characters are absent rather
-- than NULL - ?guildName= never returns a guild-less character.
SELECT COUNT(*) AS seed_characters FROM acore_characters.characters;
SELECT COUNT(*) AS members_match_any_guild
  FROM acore_characters.characters AS c
  INNER JOIN acore_auth.account AS a ON a.id = c.account
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
 WHERE LOWER(g.name) LIKE LOWER('%');

-- 8. The numbers the integration tests hold to, measured on the test database
-- (51 characters, 21 guilds, 48 memberships, 3 characters without a guild):
--   guildName=dyn             4  - guilds 5 'Dynasty of Winterwood' (2) and 7 'Endless Dynasty' (2)
--   guildName=DYN, guildName=Dyn  4  - the same selection in any case (the character search needs LOWER,
--                             the guild column is case insensitive by itself)
--   guildName=knight          4  - guilds 6 'Border Knights' (2) and 11 'Knights of Fury' (2): one
--                             term, two guilds, which a whole-word filter cannot express
--   guildName=restless fools  7  - guild 21, the same 7 rows the old exact guildName filter answered
--   guildName=RESTLESS FOOLS  7  - whole name, wrong case
--   guildName=restless        7  - the substring that found the same guild
--   guildName=e              40  - members of the guilds whose name carries the letter e
--   guildName=of             17  - eight guilds and no more: 'Brotherhood of Twilight', 'Coalition
--                             of Prodigies', 'Darkside of Initium', 'Dynasty of Winterwood',
--                             'Knights of Fury', 'Legion of the Dark', 'Order of Dusk',
--                             'Restoration of the Mind' - one short term, many guilds
--   guildName=zzz             0  - the term simply does not occur
--   guildName=%25 (%), _, \\  0  - the wildcards are escaped, they are searched as characters
--   a 25 character term   0  - longer than varchar(24): an empty list, not a 400
--   guildName=restless with isBot=true   2, with isBot=false  5 (2 + 5 = 7, the old split of guild 21)
--   guildName=dyn with isBot=false       0 (guilds 5 and 7 are all bots)
--   guildName=e with race=4              6
--   guildName=restless and name=ke       2 (Kealori 1588 and Keles 2507)
--   guildName=restless and guildId=21    7 (the same rows: name search and id filter agree)
--   guildName=restless and guildId=5     0 (an empty intersection)
--   guildName=of, sort=guildName, order=desc, perPage=10: page 1 is Restoration of the Mind (369,
--     13), Order of Dusk (437, 137), Legion of the Dark (116, 104, 15), Knights of Fury (377,
--     264), Dynasty of Winterwood (157); page 2 continues with Dynasty of Winterwood (57),
--     Darkside of Initium (427, 20), Coalition of Prodigies (233, 9), Brotherhood of Twilight
--     (24, 2) - guild names in the utf8mb4_unicode_ci order with c.guid as the tiebreaker, and
--     the two members of a guild are ordered by guid descending, total = 17 on every page.
PREPARE guild_page_desc FROM
  'SELECT c.guid AS id, c.name AS name, g.name AS guild_name
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     WHERE (? IS NULL OR LOWER(g.name) LIKE LOWER(?))
     ORDER BY g.name DESC, c.guid DESC
     LIMIT ? OFFSET ?';
SET @perPage = 10, @off = 0, @guildLike = '%of%';
EXECUTE guild_page_desc USING @guildLike, @guildLike, @perPage, @off;
SET @off = 10;
EXECUTE guild_page_desc USING @guildLike, @guildLike, @perPage, @off;

-- the two characters of guild 21 whose name carries 'ke': Kealori (1588, RNDBOT158) and
-- Keles (2507, ALTWAZAR), which is the ?guildName= + ?name= combination the tests hold to
PREPARE guild_and_name FROM
  'SELECT c.guid AS id, c.name AS name, a.username AS username
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     WHERE LOWER(g.name) LIKE LOWER(?) AND LOWER(c.name) LIKE LOWER(?)
     ORDER BY c.guid';
SET @guildLike = '%restless%', @nameLike = '%ke%';
EXECUTE guild_and_name USING @guildLike, @nameLike;

SELECT '@dyn' AS term, COUNT(*) AS hits FROM acore_characters.guild WHERE LOWER(name) LIKE LOWER('%dyn%');
SELECT '@knight' AS term, COUNT(*) AS hits FROM acore_characters.guild WHERE LOWER(name) LIKE LOWER('%knight%');
SELECT '@of' AS term, COUNT(*) AS hits FROM acore_characters.guild WHERE LOWER(name) LIKE LOWER('%of%');
SELECT g.guildid, g.name,
       COUNT(*) AS members,
       SUM(a.username LIKE 'rndbot%') AS bots
  FROM acore_characters.guild AS g
  JOIN acore_characters.guild_member AS gm ON gm.guildid = g.guildid
  JOIN acore_characters.characters AS c ON c.guid = gm.guid
  JOIN acore_auth.account AS a ON a.id = c.account
 WHERE LOWER(g.name) LIKE LOWER('%dyn%') OR LOWER(g.name) LIKE LOWER('%knight%')
 GROUP BY g.guildid, g.name
 ORDER BY g.guildid;
