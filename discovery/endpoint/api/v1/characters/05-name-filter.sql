-- GET /api/v1/characters - the ?name= search filter (stage 7).
--
-- ?name= is a case-insensitive substring match on characters.name: it is the search box
-- of the UI, where a user cannot type a name exactly without remembering it whole. The
-- other filters (02-filters.sql) are unchanged and guildName stays an exact match.
--
-- The statements use PREPARE + EXECUTE ... USING on purpose: the text matches what sqlc
-- takes from db/queries/characters/characters.sql, and EXECUTE supplies the parameter
-- values, so the query runs exactly as the Go code will run it. The file works on both
-- the research database and the test database (the schema names are the same there);
-- the counts in section 8 are the test database fixtures.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The collation of the column, which is why the filter is not a plain LIKE.
-- characters.name is varchar(12) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin: case counts.
SELECT COLUMN_NAME, CHARACTER_MAXIMUM_LENGTH, CHARACTER_SET_NAME, COLLATION_NAME
  FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = 'acore_characters' AND TABLE_NAME = 'characters' AND COLUMN_NAME = 'name';

-- A plain LIKE on that column finds one spelling only: %adnin% is no row, %Adnin% is one.
SELECT COUNT(*) AS like_lower FROM acore_characters.characters WHERE name LIKE '%adnin%';
SELECT COUNT(*) AS like_upper FROM acore_characters.characters WHERE name LIKE '%Adnin%';

-- 2. LOWER around both sides of the LIKE. LOWER keeps the collation of its argument, so
-- the comparison may still resolve to _bin - and stay case insensitive, because both
-- operands were lowercased. Checked through a prepared statement parameter, which is how
-- the value travels from Go (go-sql-driver sends literals into the prepared statement
-- text, and the literal takes the collation of the connection).
PREPARE characters_by_name FROM
  'SELECT c.guid AS id, c.name AS name, c.level AS level
     FROM acore_characters.characters AS c
     WHERE LOWER(c.name) LIKE LOWER(?)
     ORDER BY c.guid
     LIMIT ? OFFSET ?';
SET @off = 0, @perPage = 20;
SET @t_lower = '%adnin%', @t_upper = '%ADNIN%', @t_mixed = '%aDnIn%';
EXECUTE characters_by_name USING @t_lower, @perPage, @off;
EXECUTE characters_by_name USING @t_upper, @perPage, @off;
EXECUTE characters_by_name USING @t_mixed, @perPage, @off;

-- 3. The alternative is an explicit COLLATE on the pattern, and it works too: an explicit
-- COLLATE has coercibility 0 and outranks the implicit _bin of the column, so there is no
-- "illegal mix of collations" error (the claim the stage 7 plan made is wrong). It was not
-- chosen because it names a collation the server must know - utf8mb4_0900_ai_ci exists in
-- MySQL 8 and not in 5.7 - while LOWER does not depend on the server's collation set.
SELECT COUNT(*) AS collate_ci FROM acore_characters.characters WHERE name LIKE '%aDnIn%' COLLATE utf8mb4_0900_ai_ci;

-- 4. Diacritics: LOWER folds what the utf8mb4 case map folds, nothing more. 'E' -> 'e'
-- and 'E with accent' -> 'e with accent' work even under utf8mb4_bin, but an accented e
-- never becomes a plain e, so ?name=The does not find a name spelled with an accent.
SELECT LOWER(_utf8mb4'É' COLLATE utf8mb4_bin) = _utf8mb4'é' COLLATE utf8mb4_bin AS lower_folds_accent;
SELECT LOWER(_utf8mb4'é') = _utf8mb4'e' COLLATE utf8mb4_bin AS lower_folds_accent_to_plain;

-- 5. Escaping the wildcards. The Go side (repository.likePattern) wraps the term in
-- %...% and escapes the LIKE special characters: % -> \%, _ -> \_, backslash -> double
-- backslash. The backslash is MySQL's default escape character and keeps working while
-- NO_BACKSLASH_ESCAPES is absent from the server's sql_mode, which is what the test
-- database runs with:
SELECT @@sql_mode;
SELECT @@version;

-- Without escaping, a % term would answer the whole roster and a _ term any single
-- character; escaped, neither finds anything, because no name contains % or _.
PREPARE characters_escaped FROM
  'SELECT COUNT(*) AS hits FROM acore_characters.characters AS c WHERE LOWER(c.name) LIKE LOWER(?)';
SET @term_percent = '%\\%%';
SET @term_underscore = '%\\_%';
SET @term_backslash = '%\\\\%';
SET @term_both = '%\\%a\\%%';
EXECUTE characters_escaped USING @term_percent;
EXECUTE characters_escaped USING @term_underscore;
EXECUTE characters_escaped USING @term_backslash;
EXECUTE characters_escaped USING @term_both;

-- The belt-and-braces form for a server that runs with NO_BACKSLASH_ESCAPES: an explicit
-- ESCAPE with a character that is not a backslash works under any sql_mode. Not chosen,
-- it would repeat in all seventeen queries; the integration test that asks for a bare %
-- answers zero rows, so a server that enables that mode fails a test instead of silently
-- widening results.
PREPARE characters_escaped_bang FROM
  'SELECT COUNT(*) AS hits FROM acore_characters.characters AS c WHERE LOWER(c.name) LIKE LOWER(?) ESCAPE ''!''';
SET @term_percent_bang = '%!%';
EXECUTE characters_escaped_bang USING @term_percent_bang;

-- 6. The final WHERE: seven guarded predicates, the name arriving as a finished LIKE
-- pattern (name_like), NULL meaning "not filtered". This is the text sqlc generates for
-- all seventeen queries (1 count + 8 sortable fields x 2 directions).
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
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))
     ORDER BY c.name, c.guid
     LIMIT ? OFFSET ?';
-- the search only: every other filter is off
SET @race = NULL, @class = NULL, @gender = NULL, @guildId = NULL, @guildName = NULL, @isBot = NULL;
SET @nameLike = '%a%';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @nameLike, @nameLike, @perPage, @off;

-- the search narrowed to bots
SET @isBot = 1;
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @nameLike, @nameLike, @perPage, @off;
SET @isBot = NULL;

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
       AND (? IS NULL OR g.name = ?)
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))';
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @nameLike, @nameLike;

-- a term longer than the column: varchar(12) stores no name of 13 characters, so there is
-- no match - an empty list, not an error (the same rule as race=9 or guildId=999)
SET @nameLike = '%aaaaaaaaaaaaa%';
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender, @guildId,
  @guildId, @guildName, @guildName, @isBot, @isBot, @nameLike, @nameLike;

-- 7. Index and plan. idx_name (name plus the appended PRIMARY guid) speeds up only a
-- prefix LIKE without a leading %; a substring search is not indexable by a B-tree in
-- principle, so LOWER(c.name) LIKE '%...%' is a scan. On this server's volume (2507
-- characters on the research database) the scan is cheap; speeding it up is a separate
-- stage, and db/schema is frozen.
EXPLAIN SELECT c.guid FROM acore_characters.characters AS c WHERE c.name LIKE 'adin%';
EXPLAIN SELECT c.guid FROM acore_characters.characters AS c WHERE LOWER(c.name) LIKE LOWER('%adnin%');

-- 8. The numbers the integration tests hold to, measured on the test database (51
-- characters from testdata/seed/):
--   name=a             31, of which 27 bots and 4 players (27 + 4 = 31, the search does
--                      not fight the isBot filter)
--   name=A             31 - the same selection typed in upper case
--   name=ke             2 - Kealori (1588) and Keles (2507)
--   name=adnin          1 - Adnin (guid 47); ADNIN and AdNiN find that same row
--   name=del            1 - Delena
--   name=zzz            0
--   name=% and name=_ and a backslash and %a%   all 0: the wildcards are escaped
--   a 13 character term 0
--   name=e with race=4      4   (the search combined with an ordinary filter)
--   name=a with guildId=21  5
--   name=a, sort=name, order=desc: Zanlatha, Yatarrin, Vahkon, Tatasia... - the byte
--     order of utf8mb4_bin, guid as the secondary key, total = 31 on every page
SELECT '@a' AS term, COUNT(*) AS hits FROM acore_characters.characters WHERE LOWER(name) LIKE LOWER('%a%');
SELECT '@A' AS term, COUNT(*) AS hits FROM acore_characters.characters WHERE LOWER(name) LIKE LOWER('%A%');
SELECT '@ke' AS term, COUNT(*) AS hits FROM acore_characters.characters WHERE LOWER(name) LIKE LOWER('%ke%');
SELECT '@adnin' AS term, COUNT(*) AS hits FROM acore_characters.characters WHERE LOWER(name) LIKE LOWER('%adnin%');
