-- GET /api/v1/characters - the ?faction= filter.
--
-- The characters table has no faction column: the faction follows from the race (README.md,
-- "Faction"). The filter is the tri-state all|Alliance|Horde, the shape isBot established in
-- 02-filters.sql: "all" and an absent parameter mean no predicate at all, the two names are
-- one race set each. The API-side spelling is the faction field of the response, so a client
-- sends back what it read.
--
-- The statements use PREPARE + EXECUTE ... USING on purpose: the text matches what sqlc
-- takes from db/queries/characters/characters.sql, and EXECUTE supplies the parameter
-- values, so the query runs exactly as the Go code will run it. The file works on both
-- the research database and the test database (the schema names are the same there);
-- the counts in sections 5 and 7 are the test database fixtures. Section 1 reads
-- aowow.aowow_races, which carries rows only on the research database.

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. The two race sets and why they are these ten races. aowow.aowow_races has 21 rows with
-- id 1..21, the eleven playable WotLK races are 1..11 and carry side 1 (Alliance),
-- 2 (Horde) or 0 (NPC, classMask 0); the dictionary internal/catalog/races.go is built from
-- the same split and RacesByFaction reads it back. On the test database the table is empty -
-- the seed does not load it - so this SELECT answers rows only on the research database.
SELECT id, side, classMask, name_loc0
  FROM aowow.aowow_races
 WHERE id <= 11
 ORDER BY id;

-- The sets as the catalog and the queries spell them, and the races the roster actually
-- carries. Expected on the test database: races 1, 2, 3, 4, 5, 6, 7, 8, 10, 11 with counts
-- 1, 7, 2, 7, 2, 4, 2, 8, 15, 10; Alliance 22, Horde 36, total 58 - the seed carries no NPC
-- race, so the two sets partition the roster. The research database: 1239 Alliance and
-- 1268 Horde of 2507, other races zero (01-list.sql, section 3).
SELECT c.race, COUNT(*) AS characters
  FROM acore_characters.characters AS c
 GROUP BY c.race
 ORDER BY c.race;
SELECT SUM(c.race IN (1, 3, 4, 7, 11)) AS alliance,
       SUM(c.race IN (2, 5, 6, 8, 10)) AS horde,
       COUNT(*) AS total
  FROM acore_characters.characters AS c;

-- 2. Why the filter is not the isBot shape. The isBot predicate compares a boolean
-- expression with the parameter: (a.username LIKE 'rndbot%') = ?. The same shape over one
-- race set, (c.race IN (Alliance)) = ?, would answer Horde for every race outside the
-- Alliance set - an NPC race (9, 12..21) evaluates the IN to 0 and matches the Horde value,
-- even though the catalog gives it no faction at all. The response side would then carry a
-- card without a faction field inside a list filtered to a faction. Measured as an
-- expression: race 9 against the two values.
SELECT (9 IN (1, 3, 4, 7, 11)) = '1' AS race9_matches_alliance,
       (9 IN (1, 3, 4, 7, 11)) = '0' AS race9_matches_horde;

-- 3. The chosen shape: the CASE reads the parameter and picks the race set of that faction,
-- so a race outside both sets falls out of the CASE (no ELSE, so NULL, so the predicate is
-- not satisfied for either value). The parameter is the flag repository.nullFaction sends:
-- '1' Alliance, '0' Horde, NULL not filtering. The placeholder appears three times per
-- predicate (the IS NULL guard and the two branches) and EXECUTE is positional, so it is
-- supplied three times. The comparison with the string literals is deliberate: the driver
-- sends '1'/'0' as strings (the same as isBot) and the CASE compares text with text.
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
       AND (? IS NULL
            OR (CASE WHEN ? = ''1'' THEN c.race IN (1, 3, 4, 7, 11)
                     WHEN ? = ''0'' THEN c.race IN (2, 5, 6, 8, 10)
                    END))
       AND (? IS NULL OR gm.guildid = ?)
       AND (? IS NULL OR g.name = ?)
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))
     ORDER BY c.guid
     LIMIT ? OFFSET ?';
PREPARE characters_filtered_count FROM
  'SELECT COUNT(*)
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
     LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
     WHERE (? IS NULL OR c.race = ?)
       AND (? IS NULL OR c.class = ?)
       AND (? IS NULL OR c.gender = ?)
       AND (? IS NULL
            OR (CASE WHEN ? = ''1'' THEN c.race IN (1, 3, 4, 7, 11)
                     WHEN ? = ''0'' THEN c.race IN (2, 5, 6, 8, 10)
                    END))
       AND (? IS NULL OR gm.guildid = ?)
       AND (? IS NULL OR g.name = ?)
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)
       AND (? IS NULL OR LOWER(c.name) LIKE LOWER(?))';
SET @perPage = 20, @off = 0;
SET @race = NULL, @class = NULL, @gender = NULL, @guildId = NULL, @guildName = NULL,
    @isBot = NULL, @nameLike = NULL;

-- faction = Alliance: expected page and count 22
SET @faction = '1';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender,
  @faction, @faction, @faction, @guildId, @guildId, @guildName, @guildName,
  @isBot, @isBot, @nameLike, @nameLike, @perPage, @off;
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender,
  @faction, @faction, @faction, @guildId, @guildId, @guildName, @guildName,
  @isBot, @isBot, @nameLike, @nameLike;

-- faction = Horde: expected 36
SET @faction = '0';
EXECUTE characters_filtered USING @race, @race, @class, @class, @gender, @gender,
  @faction, @faction, @faction, @guildId, @guildId, @guildName, @guildName,
  @isBot, @isBot, @nameLike, @nameLike, @perPage, @off;
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender,
  @faction, @faction, @faction, @guildId, @guildId, @guildName, @guildName,
  @isBot, @isBot, @nameLike, @nameLike;

-- faction off ("all"): expected 58, the unfiltered list
SET @faction = NULL;
EXECUTE characters_filtered_count USING @race, @race, @class, @class, @gender, @gender,
  @faction, @faction, @faction, @guildId, @guildId, @guildName, @guildName,
  @isBot, @isBot, @nameLike, @nameLike;

-- 4. The predicate with the other filters. Every combination stays a plain intersection:
--   Alliance + isBot=true 22, Alliance + isBot=false 0 - all seven player characters are Horde
--   Horde + isBot=false    7, Horde + isBot=true 29
--   Alliance + race=4      7 (NightElf is Alliance: the filters agree)
--   Horde + race=4         0 (a valid empty selection, not an error, the rule of race=9)
--   Alliance + race=9      0 (an NPC race belongs to neither faction and the seed has none)
PREPARE characters_faction_bots FROM
  'SELECT COUNT(*) AS hits
     FROM acore_characters.characters AS c
     INNER JOIN acore_auth.account AS a ON a.id = c.account
     WHERE (CASE WHEN ? = ''1'' THEN c.race IN (1, 3, 4, 7, 11)
                 WHEN ? = ''0'' THEN c.race IN (2, 5, 6, 8, 10)
                END)
       AND (? IS NULL OR (a.username LIKE ''rndbot%'') = ?)';
SET @alliance = '1', @horde = '0';
SET @bot = '1';
EXECUTE characters_faction_bots USING @alliance, @alliance, @bot, @bot;
SET @bot = '0';
EXECUTE characters_faction_bots USING @alliance, @alliance, @bot, @bot;
EXECUTE characters_faction_bots USING @horde, @horde, @bot, @bot;
SET @bot = '1';
EXECUTE characters_faction_bots USING @horde, @horde, @bot, @bot;

PREPARE characters_faction_race FROM
  'SELECT COUNT(*) AS hits
     FROM acore_characters.characters AS c
     WHERE (CASE WHEN ? = ''1'' THEN c.race IN (1, 3, 4, 7, 11)
                 WHEN ? = ''0'' THEN c.race IN (2, 5, 6, 8, 10)
                END)
       AND (? IS NULL OR c.race = ?)';
SET @race4 = 4, @race9 = 9;
EXECUTE characters_faction_race USING @alliance, @alliance, @race4, @race4;
EXECUTE characters_faction_race USING @horde, @horde, @race4, @race4;
EXECUTE characters_faction_race USING @alliance, @alliance, @race9, @race9;

-- 5. The numbers the integration tests hold to, measured on the test database (58
-- characters from testdata/seed/), including the two searches:
--   faction=Alliance                              22
--   faction=Horde                                 36
--   faction=all / absent                          58
--   faction=Alliance with isBot=true              22
--   faction=Alliance with isBot=false              0
--   faction=Horde with isBot=false                 7
--   faction=Horde with race=4                      0
--   faction=Alliance with race=4                   7
--   faction=Alliance with race=9                   0
--   guildName=e (both factions)                   40, Alliance 17 + Horde 23
--   name=a (both factions)                        37, Alliance 14 + Horde 23
--   name=ke (both factions)                        2, Alliance 0  + Horde 2  (Kealori, Keles)
--   guildName=restless                             7, Alliance 0  + Horde 7  (guild 21 is Horde)
SELECT 'guildName=e' AS query, COUNT(*) AS hits FROM acore_characters.characters AS c
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
 WHERE LOWER(g.name) LIKE LOWER('%e%');
SELECT 'Alliance+guildName=e' AS query, COUNT(*) AS hits FROM acore_characters.characters AS c
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
 WHERE c.race IN (1, 3, 4, 7, 11) AND LOWER(g.name) LIKE LOWER('%e%');
SELECT 'Horde+guildName=e' AS query, COUNT(*) AS hits FROM acore_characters.characters AS c
  LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
  LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
 WHERE c.race IN (2, 5, 6, 8, 10) AND LOWER(g.name) LIKE LOWER('%e%');
SELECT 'Alliance+name=a' AS query, COUNT(*) AS hits FROM acore_characters.characters AS c
 WHERE c.race IN (1, 3, 4, 7, 11) AND LOWER(c.name) LIKE LOWER('%a%');
SELECT 'Horde+name=a' AS query, COUNT(*) AS hits FROM acore_characters.characters AS c
 WHERE c.race IN (2, 5, 6, 8, 10) AND LOWER(c.name) LIKE LOWER('%a%');

-- 6. Index and plan. characters has no index on race, exactly like the race/class/gender
-- filters (README.md, "Indexes and plan"): the predicate is a filter step on the PRIMARY scan,
-- the sorted page still reads PRIMARY in order and the count is a table scan. Measured on
-- the test database (the research database shows the same shapes at 2507 rows).
EXPLAIN FORMAT=TREE
  SELECT c.guid FROM acore_characters.characters AS c
   WHERE (CASE WHEN '1' = '1' THEN c.race IN (1, 3, 4, 7, 11)
               WHEN '1' = '0' THEN c.race IN (2, 5, 6, 8, 10) END)
   ORDER BY c.guid LIMIT 20 OFFSET 0;
EXPLAIN FORMAT=TREE
  SELECT COUNT(*) FROM acore_characters.characters AS c
   WHERE (CASE WHEN '0' = '1' THEN c.race IN (1, 3, 4, 7, 11)
               WHEN '0' = '0' THEN c.race IN (2, 5, 6, 8, 10) END);

-- 7. Consistency the Go tests keep: the two IN lists in the SQL of all seventeen queries
-- are the two sets of internal/catalog/races.go (TestFactionRaceSetsMatchTheCatalog reads
-- this file's predicates back and compares them with RacesByFaction), and every card of a
-- filtered page carries the faction field of the filtered value - the response derives it
-- from race with catalog.FactionOf, the SQL filter selects by the same split, so a page of
-- faction=Horde never answers a card whose faction field says Alliance.
