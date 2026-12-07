-- GET /api/v1/catalog/guilds - the complete guild name list (stage 6).
--
-- The endpoint is a directory for the front-end's autocomplete of the character
-- list's ?guildName=/?guildId= filters, so the front never hardcodes the names.
-- There is deliberately no pagination, no filter and no LIMIT: the guild table of
-- a private server holds tens to hundreds of rows (the PRIMARY alone is read, no
-- joins), the front-end downloads the list once and filters it client side.
--
-- The order is guild.name then guildid. The ORDER BY cannot be a placeholder, but
-- unlike the character list there is exactly one order to serve, so one query is
-- enough and the repository needs no allowlist switch. guild.name is
-- varchar(24) utf8mb4_unicode_ci: the ordering ignores case and folds diacritics,
-- the same behaviour the ?guildName= search measured in
-- discovery/endpoint/api/v1/characters/06-guild-filter.sql. guildid is the
-- tiebreaker that keeps the order stable - the name has no UNIQUE index, so two
-- guilds may share one (discovery/endpoint/api/v1/catalog/guilds/01-list.sql).

-- name: ListGuildNames :many
SELECT g.guildid AS id, g.name
FROM acore_characters.guild AS g
ORDER BY g.name, g.guildid;
