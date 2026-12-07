-- GET /api/v1/characters - the list and its count (stage 5).
--
-- The FROM/WHERE shape is the one proven in discovery/endpoint/api/v1/characters/
-- (01-list.sql, 02-filters.sql): characters INNER JOIN account (isBot needs it),
-- LEFT JOIN guild_member and guild (without the LEFT JOINs the ~86% of characters
-- without a guild would drop out; guild_member.guid is UNIQUE so no LEFT JOIN
-- duplicates rows). Every filter value is a placeholder, never interpolated.
--
-- There is one SELECT per (sortable column x direction) on purpose: ORDER BY cannot
-- be parameterized with ? and the project forbids building SQL by concatenation, so
-- the repository switches over a fixed allowlist and calls one prepared query.
-- Every ordering ends with c.guid as the tiebreaker so that pages are stable; asc
-- and desc use the same secondary direction, which is also the InnoDB secondary
-- index order (characters.idx_name is (name) + the appended primary key).
--
-- sqlc.narg marks a filter as optional: NULL means "not filtered", exactly the
-- "(? IS NULL OR col = ?)" form measured in 02-filters.sql. The isBot parameter
-- compares the LIKE expression with a placeholder; sqlc types that placeholder as
-- a string, and MySQL coerces the '1'/'0' string to a number in that comparison -
-- the same numeric comparison the EXECUTE ... USING of 02-filters.sql performed
-- with its 0/1 user variables.
--
-- name_like is the ready LIKE pattern ('%term%', wildcards of the user term already
-- escaped by the repository), never the bare term: wrapping and escaping are SQL
-- concerns, so they live next to the operator that reads them. LOWER wraps both sides
-- because characters.name is varchar(12) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,
-- where a plain LIKE is case sensitive: '%adnin%' finds nothing, '%Adnin%' finds one
-- row (discovery/endpoint/api/v1/characters/05-name-filter.sql). Lowercasing both
-- operands makes the search insensitive whatever collation the comparison finally
-- resolves to; the explicit alternative, LIKE ? COLLATE utf8mb4_0900_ai_ci, also works
-- (an explicit COLLATE outranks the implicit _bin of the column) but names a collation
-- the server has to know, so LOWER is what ships. LOWER folds only what the utf8mb4
-- case map folds: 'E' becomes 'e' and 'É' becomes 'é', but 'é' stays distinct from 'e',
-- so a search has to spell a name the way the database stores it.
--
-- The pattern starts with % so the idx_name index cannot narrow the scan (EXPLAIN: LIKE
-- 'adinin%' is a range on idx_name, LOWER(c.name) LIKE '%...%' is not). A substring
-- search is not indexable by a B-tree in principle; on a private server's few thousand
-- rows the scan is cheap, and any optimization will be a separate stage that does not
-- touch the frozen db/schema.

-- name: CountCharacters :one
SELECT COUNT(*)
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)));

-- name: ListCharactersByIDAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByIDDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByNameAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.name, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByNameDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.name DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByLevelAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.level, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByLevelDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.level DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByGenderAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.gender, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByGenderDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.gender DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByRaceAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.race, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByRaceDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.race DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByClassAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.class, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByClassDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY c.class DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByIsBotAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY is_bot, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByIsBotDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY is_bot DESC, c.guid DESC
LIMIT ? OFFSET ?;

-- name: ListCharactersByGuildNameAsc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY g.name, c.guid
LIMIT ? OFFSET ?;

-- name: ListCharactersByGuildNameDesc :many
SELECT c.guid AS id, c.name, g.guildid AS guild_id, g.name AS guild_name,
       c.gender, c.race, c.class, c.level,
       (a.username LIKE 'rndbot%') AS is_bot
FROM acore_characters.characters AS c
INNER JOIN acore_auth.account AS a ON a.id = c.account
LEFT JOIN acore_characters.guild_member AS gm ON gm.guid = c.guid
LEFT JOIN acore_characters.guild AS g ON g.guildid = gm.guildid
WHERE (sqlc.narg(race) IS NULL OR c.race = sqlc.narg(race))
  AND (sqlc.narg(class) IS NULL OR c.class = sqlc.narg(class))
  AND (sqlc.narg(gender) IS NULL OR c.gender = sqlc.narg(gender))
  AND (sqlc.narg(guild_id) IS NULL OR gm.guildid = sqlc.narg(guild_id))
  AND (sqlc.narg(guild_name) IS NULL OR g.name = sqlc.narg(guild_name))
  AND (sqlc.narg(is_bot) IS NULL OR (a.username LIKE 'rndbot%') = sqlc.narg(is_bot))
  AND (sqlc.narg(name_like) IS NULL OR LOWER(c.name) LIKE LOWER(sqlc.narg(name_like)))
ORDER BY g.name DESC, c.guid DESC
LIMIT ? OFFSET ?;
