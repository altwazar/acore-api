-- GET /api/v1/catalog/guilds - the guild name directory (stage 6).
--
-- The endpoint feeds the front-end autocomplete of the character list's
-- ?guildName= filter, so it returns the whole guild table as {id, name} pairs:
-- no pagination, no filter, no LIMIT. The statements run on both the research
-- database and the test database; the counts below are the test database
-- fixtures (21 guilds, testdata/seed/03-guild.sql).

SET SESSION time_zone = '+00:00';
SET NAMES utf8mb4;

-- 1. Size of the answer. A private server holds tens to hundreds of guilds, one
-- SELECT over the PRIMARY reads them all; the seed answers 21.
SELECT COUNT(*) AS guilds FROM acore_characters.guild;

-- 2. Duplicates. guild.name has no UNIQUE index, so two guilds can share a name -
-- the ORDER BY needs the guildid tiebreaker to stay stable. The seed has none.
SELECT name, COUNT(*) AS n FROM acore_characters.guild GROUP BY name HAVING n > 1;

-- 3. The one order the endpoint serves: guild.name then guildid. guild.name is
-- varchar(24) utf8mb4_unicode_ci (checked in characters/06-guild-filter.sql), so
-- the order ignores case and folds diacritics; the seed names are all ASCII.
SELECT g.guildid AS id, g.name
  FROM acore_characters.guild AS g
 ORDER BY g.name, g.guildid;

-- 4. The order read by eye: the first three rows and the Restless/Restoration
-- pair, where the tiebreaker never fires (the names differ).
SELECT g.guildid AS id, g.name
  FROM acore_characters.guild AS g
 ORDER BY g.name, g.guildid
 LIMIT 3;

-- 5. The directory agrees with what the character list knows as guilds: the rows
-- the LEFT JOINs of characters/01-list.sql can put in a card are exactly these
-- guildids (a guild row without members still appears here, guild 21 "Restless
-- Fools" appears there through its 7 members).
SELECT COUNT(DISTINCT gm.guildid) AS guilds_with_members
  FROM acore_characters.guild_member AS gm;
